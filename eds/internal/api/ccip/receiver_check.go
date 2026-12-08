package ccip

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	apiv2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2"
	interactivev2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2/interactive"

	oapiCCIP "github.com/smartcontractkit/chainlink-canton/eds/api/ccip"
	oapiCommon "github.com/smartcontractkit/chainlink-canton/eds/api/common"
	"github.com/smartcontractkit/chainlink-canton/eds/config"
)

// Canton error id embedded in gRPC error messages returned by
// InteractiveSubmission.GetPreferredPackages. Used to distinguish the reasons
// for a failed vetting resolution.
const (
	// errPackageNamesNotFound indicates that a required package name is not uploaded on the
	// EDS node's own participant, i.e. an EDS configuration problem rather than a problem
	// with the checked receiver. The check is reported as unavailable instead of failed.
	errPackageNamesNotFound = "PACKAGE_NAMES_NOT_FOUND"
)

const (
	// maxReceiverPartyIDLength matches Canton's PartyIdString limit of 255 characters:
	// https://github.com/digital-asset/canton/blob/3694e3fb1cbb003008975ad4084381003e6e1af9/community/daml-lf/ledger-api-value-proto/src/main/protobuf/com/daml/ledger/api/v2/value.proto#L24
	// It also bounds the receiver check cache key size.
	maxReceiverPartyIDLength = 255

	// maxReceiverCheckCacheEntries bounds the result cache cardinality. With keys of at
	// most maxReceiverPartyIDLength bytes, this caps the cache's worst-case memory usage.
	// When the cache is full, expired entries are dropped; if it is still full, new
	// results are simply not memoized (the cache is a performance optimization only).
	maxReceiverCheckCacheEntries = 10_000

	// receiverPartyIDPattern matches the Canton party ID format used throughout CCIP:
	// a hint, followed by the `1220`-prefixed 64-hex-char fingerprint, e.g.
	// `some-party::1220131b86f50178e6f7aabe62ef79e79b4964a526a1c557776409f448cbcd2406ce`.
	receiverPartyIDPattern = `^[\w.-]+::1220[0-9a-fA-F]{64}$`
)

var receiverPartyIDRegex = regexp.MustCompile(receiverPartyIDPattern)

// validateReceiverPartyID checks that the given receiver is a syntactically valid
// Canton party ID. Invalid parties are rejected before reaching the Ledger API or
// the result cache.
func validateReceiverPartyID(receiver string) error {
	if len(receiver) > maxReceiverPartyIDLength {
		return fmt.Errorf("invalid receiver party ID: exceeds %d characters", maxReceiverPartyIDLength)
	}
	if !receiverPartyIDRegex.MatchString(receiver) {
		return fmt.Errorf("invalid receiver party ID: must match format %q (hint::1220<64-hex-fingerprint>)", receiverPartyIDPattern)
	}

	return nil
}

// receiverChecker implements the best-effort receiver vetting check: it verifies
// that a version of every RequiredPackageName exists that is vetted by all
// participants hosting either the receiver party or the CCIP owner party — the
// exact vetting constraint of a message submission whose informees are the
// receiver and the CCIP contracts' owner. Senders on other chains can use this
// to warn before sending to a receiver that would be unable to execute the
// message (potentially sticking funds).
//
// Including the CCIP owner party makes the verdict independent of which EDS
// instance serves the check: the intersection is computed across all of the
// CCIP owner's hosting participants, so per-validator vetting differences
// (e.g. during an upgrade) are accounted for.
//
// Results are memoized per receiver party for ResultCacheTTL, as the check reaches
// out to the EDS node's participant (unlike most EDS endpoints, which only serve
// in-memory data) and is therefore comparatively expensive.
//
// Call chain: PostCCIPReceiverCheck (HTTP handler)
//
//	-> check          (cache lookup; on miss: performCheck, then memoize)
//	  -> performCheck   (combined GetPreferredPackages call + error triage)
//	    -> getPreferredPackages    (thin gRPC wrapper)
//	    -> checkPerPackage         (fallback: one call per package name)
//	      -> getPreferredPackages
//	with response building via receiverCheckInvalid / packageReferences.
type receiverChecker struct {
	logger                zerolog.Logger
	interactiveSubmission interactivev2.InteractiveSubmissionServiceClient
	requiredPackageNames  []string
	// ccipOwner is the party owning the CCIP contracts; its hosting participants'
	// vetting state is checked alongside the receiver's, mirroring the
	// submission-time informee set.
	ccipOwner      string
	synchronizerID string
	cacheTTL       time.Duration

	mu    sync.Mutex
	cache map[string]cachedReceiverCheckResult
}

// cachedReceiverCheckResult is a memoized check response and the time it was fetched.
type cachedReceiverCheckResult struct {
	resp      *oapiCCIP.CCIPReceiverCheckResponse
	fetchedAt time.Time
}

// newReceiverChecker builds the checker for the given config, defaulting the cache
// TTL when unset.
func newReceiverChecker(
	logger zerolog.Logger,
	interactiveSubmission interactivev2.InteractiveSubmissionServiceClient,
	ccipOwner string,
	cfg config.ReceiverCheckConfig,
) *receiverChecker {
	cacheTTL := cfg.ResultCacheTTL
	if cacheTTL <= 0 {
		cacheTTL = config.DefaultReceiverCheckResultCacheTTL
	}

	return &receiverChecker{
		logger:                logger.With().Str("component", "CCIPAPIReceiverCheck").Logger(),
		interactiveSubmission: interactiveSubmission,
		requiredPackageNames:  cfg.RequiredPackageNames,
		ccipOwner:             ccipOwner,
		synchronizerID:        cfg.SynchronizerID,
		cacheTTL:              cacheTTL,
		cache:                 make(map[string]cachedReceiverCheckResult),
	}
}

// check performs the receiver vetting check for the given receiver party.
//
// It returns a response for every definitive check outcome (both valid and invalid
// receivers), and an error only when the check could not be performed at all
// (e.g. the EDS node's participant is unreachable or misconfigured). Callers
// should treat errors as "check unavailable" rather than "check failed".
func (r *receiverChecker) check(ctx context.Context, receiver string) (*oapiCCIP.CCIPReceiverCheckResponse, error) {
	r.mu.Lock()
	cached, ok := r.cache[receiver]
	r.mu.Unlock()
	if ok && time.Since(cached.fetchedAt) < r.cacheTTL {
		return cached.resp, nil
	}

	resp, err := r.performCheck(ctx, receiver)
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	if len(r.cache) >= maxReceiverCheckCacheEntries {
		r.evictExpiredLocked()
	}
	// Skip memoization rather than grow unboundedly; the cache is only an optimization.
	if len(r.cache) < maxReceiverCheckCacheEntries {
		r.cache[receiver] = cachedReceiverCheckResult{resp: resp, fetchedAt: time.Now()}
	}
	r.mu.Unlock()

	return resp, nil
}

// evictExpiredLocked drops expired cache entries. The caller must hold r.mu.
func (r *receiverChecker) evictExpiredLocked() {
	now := time.Now()
	for receiver, cached := range r.cache {
		if now.Sub(cached.fetchedAt) >= r.cacheTTL {
			delete(r.cache, receiver)
		}
	}
}

// performCheck runs the actual vetting check against the Ledger API, bypassing the cache.
//
// A single combined GetPreferredPackages call covers all required package names, each
// required for both the receiver and the CCIP owner party:
//   - success: a version of each required package is vetted by all participants hosting
//     either party, i.e. the receiver can interact with the CCIP contracts
//   - FailedPrecondition: at least one package name has no commonly-vetted version;
//     checkPerPackage re-runs per name to identify exactly which ones are missing
//   - NotFound: the receiver party is unknown to the synchronizer(s), or (distinguishable
//     by error id) a configured package name is not uploaded on the EDS node's own
//     participant, which is a configuration error on EDS's side
//
// See check for the error vs response contract.
func (r *receiverChecker) performCheck(ctx context.Context, receiver string) (*oapiCCIP.CCIPReceiverCheckResponse, error) {
	requirements := make([]*interactivev2.PackageVettingRequirement, len(r.requiredPackageNames))
	for i, name := range r.requiredPackageNames {
		requirements[i] = &interactivev2.PackageVettingRequirement{
			Parties:     []string{receiver, r.ccipOwner},
			PackageName: name,
		}
	}

	// Fast path: a single call covering all required package names.
	refs, err := r.getPreferredPackages(ctx, requirements)
	switch {
	case err == nil:
		return &oapiCCIP.CCIPReceiverCheckResponse{
			Valid:    true,
			Packages: packageReferences(refs),
		}, nil

	case status.Code(err) == codes.FailedPrecondition:
		// At least one package name is not sufficiently vetted. Resolve each
		// package name individually to report exactly which ones are missing.
		return r.checkPerPackage(ctx, receiver)

	case status.Code(err) == codes.NotFound:
		// A NotFound either means the receiver party is unknown (a definitive
		// check failure) or a configured package name is not uploaded on the
		// EDS node's own participant (an EDS configuration problem: the check
		// is unavailable rather than failed).
		if strings.Contains(err.Error(), errPackageNamesNotFound) {
			return nil, fmt.Errorf("receiver check is misconfigured: %w", err)
		}

		return receiverCheckInvalid(nil,
			fmt.Sprintf("receiver party %q could not be resolved: %s", receiver, status.Convert(err).Message()),
		), nil

	default:
		return nil, fmt.Errorf("failed to resolve preferred packages for receiver %q: %w", receiver, err)
	}
}

// checkPerPackage resolves each required package name individually and reports the
// names that could not be resolved as missing.
func (r *receiverChecker) checkPerPackage(ctx context.Context, receiver string) (*oapiCCIP.CCIPReceiverCheckResponse, error) {
	var (
		resolved []*apiv2.PackageReference
		missing  []string
	)
	for _, name := range r.requiredPackageNames {
		refs, err := r.getPreferredPackages(ctx, []*interactivev2.PackageVettingRequirement{{
			Parties:     []string{receiver, r.ccipOwner},
			PackageName: name,
		}})
		switch {
		case err == nil:
			resolved = append(resolved, refs...)
		case status.Code(err) == codes.FailedPrecondition:
			missing = append(missing, name)
		default:
			// Non-vetting errors (e.g. connectivity) prevent a trustworthy verdict.
			return nil, fmt.Errorf("failed to resolve preferred package %q for receiver %q: %w", name, receiver, err)
		}
	}

	resp := receiverCheckInvalid(missing, fmt.Sprintf(
		"no vetted version of required packages [%s] is shared by the participants hosting the receiver party %q and the CCIP owner party",
		strings.Join(missing, ", "), receiver,
	))
	resp.Packages = packageReferences(resolved)

	return resp, nil
}

// getPreferredPackages resolves the preferred (highest-versioned, commonly-vetted)
// package for each vetting requirement via the Ledger API, returning the resolved
// package references.
func (r *receiverChecker) getPreferredPackages(
	ctx context.Context,
	requirements []*interactivev2.PackageVettingRequirement,
) ([]*apiv2.PackageReference, error) {
	// SynchronizerId is optional: when unset, the vetting states of all
	// synchronizers the EDS node is connected to are considered.
	resp, err := r.interactiveSubmission.GetPreferredPackages(ctx, &interactivev2.GetPreferredPackagesRequest{
		PackageVettingRequirements: requirements,
		SynchronizerId:             r.synchronizerID,
	})
	if err != nil {
		return nil, err
	}

	return resp.GetPackageReferences(), nil
}

// receiverCheckInvalid builds a `valid: false` response with the given reason,
// omitting missingPackages when empty (e.g. when the receiver party itself could
// not be resolved and vetting could not be evaluated at all).
func receiverCheckInvalid(
	missingPackages []string,
	reason string,
) *oapiCCIP.CCIPReceiverCheckResponse {
	resp := &oapiCCIP.CCIPReceiverCheckResponse{
		Valid:  false,
		Reason: &reason,
	}
	if len(missingPackages) > 0 {
		resp.MissingPackages = &missingPackages
	}

	return resp
}

// packageReferences converts Ledger API package references to the API response's
// name+version form, returning nil for empty input (omitted in the JSON response).
func packageReferences(refs []*apiv2.PackageReference) *[]oapiCCIP.PackageReference {
	if len(refs) == 0 {
		return nil
	}

	out := make([]oapiCCIP.PackageReference, len(refs))
	for i, ref := range refs {
		out[i] = oapiCCIP.PackageReference{
			Name:    ref.GetPackageName(),
			Version: ref.GetPackageVersion(),
		}
	}

	return &out
}

// PostCCIPReceiverCheck (POST /ccip/v1/global/message/receiverCheck) performs a
// best-effort check that the given message receiver's hosting participants have
// vetted the configured required packages.
func (s Server) PostCCIPReceiverCheck(c *gin.Context) {
	if s.receiverCheck == nil {
		c.AbortWithStatusJSON(http.StatusNotFound, oapiCommon.ErrorResponse{Error: "receiver check not configured"})
		return
	}

	var req oapiCCIP.CCIPReceiverCheckRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: err.Error()})
		return
	}
	if err := validateReceiverPartyID(req.Receiver); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: err.Error()})
		return
	}

	resp, err := s.receiverCheck.check(c.Request.Context(), req.Receiver)
	if err != nil {
		s.logger.Err(err).Str("receiver", req.Receiver).Msg("receiver check could not be performed")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "receiver check unavailable"})
		return
	}

	if !resp.Valid {
		s.logger.Info().Str("receiver", req.Receiver).Str("reason", deref(resp.Reason)).Msg("receiver check failed")
	}

	c.JSON(http.StatusOK, resp)
}

// deref returns the pointed-to string, or "" for a nil pointer; used for logging
// optional response fields.
func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
