package ccip

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	apiv2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2"
	interactivev2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2/interactive"

	oapiCCIP "github.com/smartcontractkit/chainlink-canton/eds/api/ccip"
	"github.com/smartcontractkit/chainlink-canton/eds/config"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/mocks"
)

const (
	receiverParty  = "receiver::1220131b86f50178e6f7aabe62ef79e79b4964a526a1c557776409f448cbcd2406ce"
	ccipOwnerParty = "ccipOwner::1220131b86f50178e6f7aabe62ef79e79b4964a526a1c557776409f448cbcd2406ce"
	pkgCore        = "ccip-core-v2"
	pkgRuntime     = "ccip-runtime-v2"
)

func newReceiverCheckClient(t *testing.T, mockInteractive *mocks.MockInteractiveSubmissionServiceClient) oapiCCIP.ClientWithResponsesInterface {
	t.Helper()

	mockActiveContractStore := mocks.NewMockActiveContractStore(t)
	mockActiveContractStore.EXPECT().RegisterTemplates(mock.Anything)

	server, err := NewServer(t.Context(), zerolog.Nop(), mockActiveContractStore, mockInteractive, config.CCIPAPIConfig{
		CcipOwner: ccipOwnerParty,
		ReceiverCheck: &config.ReceiverCheckConfig{
			RequiredPackageNames: []string{pkgCore, pkgRuntime},
		},
	})
	require.NoError(t, err)

	return makeClient(t, server)
}

func TestServer_PostCCIPReceiverCheck(t *testing.T) {
	t.Parallel()

	t.Run("not configured returns 404", func(t *testing.T) {
		t.Parallel()

		mockActiveContractStore := mocks.NewMockActiveContractStore(t)
		mockActiveContractStore.EXPECT().RegisterTemplates(mock.Anything)
		server, err := NewServer(t.Context(), zerolog.Nop(), mockActiveContractStore, nil, config.CCIPAPIConfig{})
		require.NoError(t, err)
		client := makeClient(t, server)

		resp, err := client.PostCCIPReceiverCheckWithResponse(t.Context(), oapiCCIP.CCIPReceiverCheckRequest{Receiver: receiverParty})
		require.NoError(t, err)
		require.Equalf(t, http.StatusNotFound, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
	})

	t.Run("configured without client returns error", func(t *testing.T) {
		t.Parallel()

		// NewServer fails before registering any templates.
		mockActiveContractStore := mocks.NewMockActiveContractStore(t)
		_, err := NewServer(t.Context(), zerolog.Nop(), mockActiveContractStore, nil, config.CCIPAPIConfig{
			ReceiverCheck: &config.ReceiverCheckConfig{
				RequiredPackageNames: []string{pkgCore, pkgRuntime},
			},
		})
		require.ErrorContains(t, err, "no interactive submission client")
	})

	t.Run("valid receiver", func(t *testing.T) {
		t.Parallel()

		mockInteractive := mocks.NewMockInteractiveSubmissionServiceClient(t)
		client := newReceiverCheckClient(t, mockInteractive)

		mockInteractive.EXPECT().GetPreferredPackages(mock.Anything, mock.Anything).Return(
			&interactivev2.GetPreferredPackagesResponse{PackageReferences: []*apiv2.PackageReference{
				{PackageName: pkgCore, PackageVersion: "2.1.0"},
				{PackageName: pkgRuntime, PackageVersion: "2.1.1"},
			}}, nil,
		).Once()

		resp, err := client.PostCCIPReceiverCheckWithResponse(t.Context(), oapiCCIP.CCIPReceiverCheckRequest{Receiver: receiverParty})
		require.NoError(t, err)
		require.Equalf(t, http.StatusOK, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))

		require.True(t, resp.JSON200.Valid)
		require.Nil(t, resp.JSON200.MissingPackages)
		require.Nil(t, resp.JSON200.Reason)
		require.Equal(t, &[]oapiCCIP.PackageReference{
			{Name: pkgCore, Version: "2.1.0"},
			{Name: pkgRuntime, Version: "2.1.1"},
		}, resp.JSON200.Packages)
	})

	t.Run("missing packages are reported per package name", func(t *testing.T) {
		t.Parallel()

		mockInteractive := mocks.NewMockInteractiveSubmissionServiceClient(t)
		client := newReceiverCheckClient(t, mockInteractive)

		// The combined call fails; per-package calls resolve the individual results.
		mockInteractive.EXPECT().GetPreferredPackages(mock.Anything, reqFor(receiverParty, pkgCore, pkgRuntime)).Return(
			nil, status.Error(codes.FailedPrecondition, "No synchronizer satisfies the vetting requirements"),
		).Once()
		mockInteractive.EXPECT().GetPreferredPackages(mock.Anything, reqFor(receiverParty, pkgCore)).Return(
			&interactivev2.GetPreferredPackagesResponse{PackageReferences: []*apiv2.PackageReference{
				{PackageName: pkgCore, PackageVersion: "2.1.0"},
			}}, nil,
		).Once()
		mockInteractive.EXPECT().GetPreferredPackages(mock.Anything, reqFor(receiverParty, pkgRuntime)).Return(
			nil, status.Error(codes.FailedPrecondition, "no vetted package candidate"),
		).Once()

		resp, err := client.PostCCIPReceiverCheckWithResponse(t.Context(), oapiCCIP.CCIPReceiverCheckRequest{Receiver: receiverParty})
		require.NoError(t, err)
		require.Equalf(t, http.StatusOK, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))

		require.False(t, resp.JSON200.Valid)
		require.Equal(t, &[]string{pkgRuntime}, resp.JSON200.MissingPackages)
		require.Equal(t, &[]oapiCCIP.PackageReference{{Name: pkgCore, Version: "2.1.0"}}, resp.JSON200.Packages)
		require.Contains(t, *resp.JSON200.Reason, pkgRuntime)
	})

	t.Run("unknown receiver party is invalid", func(t *testing.T) {
		t.Parallel()

		mockInteractive := mocks.NewMockInteractiveSubmissionServiceClient(t)
		client := newReceiverCheckClient(t, mockInteractive)

		unknownParty := "unknown-receiver::1220131b86f50178e6f7aabe62ef79e79b4964a526a1c557776409f448cbcd2406ce"
		mockInteractive.EXPECT().GetPreferredPackages(mock.Anything, mock.Anything).Return(
			nil, status.Error(codes.NotFound, "UNKNOWN_INFORMEES(11,ccb9df0f): The participant is not connected to any synchronizer where the given informees are known."),
		).Once()

		resp, err := client.PostCCIPReceiverCheckWithResponse(t.Context(), oapiCCIP.CCIPReceiverCheckRequest{Receiver: unknownParty})
		require.NoError(t, err)
		require.Equalf(t, http.StatusOK, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))

		require.False(t, resp.JSON200.Valid)
		require.Nil(t, resp.JSON200.MissingPackages)
		require.Contains(t, *resp.JSON200.Reason, "UNKNOWN_INFORMEES")
		require.Nil(t, resp.JSON200.Packages)
	})

	t.Run("invalid receiver parties return 400", func(t *testing.T) {
		t.Parallel()

		for name, party := range map[string]string{
			"empty":               "",
			"no fingerprint":      "just-a-hint",
			"short fingerprint":   "some-party::1220dead",
			"non-hex fingerprint": "some-party::1220zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz",
			"missing prefix":      "some-party::131b86f50178e6f7aabe62ef79e79b4964a526a1c557776409f448cbcd2406cezz",
			"too long":            fmt.Sprintf("some-party-%s::1220%s", strings.Repeat("x", 200), strings.Repeat("a", 64)),
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()

				mockInteractive := mocks.NewMockInteractiveSubmissionServiceClient(t)
				client := newReceiverCheckClient(t, mockInteractive)

				resp, err := client.PostCCIPReceiverCheckWithResponse(t.Context(), oapiCCIP.CCIPReceiverCheckRequest{Receiver: party})
				require.NoError(t, err)
				require.Equalf(t, http.StatusBadRequest, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
			})
		}
	})

	t.Run("unknown package name is an EDS configuration error", func(t *testing.T) {
		t.Parallel()

		mockInteractive := mocks.NewMockInteractiveSubmissionServiceClient(t)
		client := newReceiverCheckClient(t, mockInteractive)

		mockInteractive.EXPECT().GetPreferredPackages(mock.Anything, mock.Anything).Return(
			nil, status.Error(codes.NotFound, "PACKAGE_NAMES_NOT_FOUND(11,8fe804e6): The following package names do not match upgradable packages uploaded on this participant: [no-such-package]."),
		).Once()

		resp, err := client.PostCCIPReceiverCheckWithResponse(t.Context(), oapiCCIP.CCIPReceiverCheckRequest{Receiver: receiverParty})
		require.NoError(t, err)
		require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
	})

	t.Run("transient errors are unavailable, not failed", func(t *testing.T) {
		t.Parallel()

		mockInteractive := mocks.NewMockInteractiveSubmissionServiceClient(t)
		client := newReceiverCheckClient(t, mockInteractive)

		mockInteractive.EXPECT().GetPreferredPackages(mock.Anything, mock.Anything).Return(
			nil, status.Error(codes.Unavailable, "connection refused"),
		).Once()

		resp, err := client.PostCCIPReceiverCheckWithResponse(t.Context(), oapiCCIP.CCIPReceiverCheckRequest{Receiver: receiverParty})
		require.NoError(t, err)
		require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
	})

	t.Run("missing receiver returns 400", func(t *testing.T) {
		t.Parallel()

		mockInteractive := mocks.NewMockInteractiveSubmissionServiceClient(t)
		client := newReceiverCheckClient(t, mockInteractive)

		resp, err := client.PostCCIPReceiverCheckWithResponse(t.Context(), oapiCCIP.CCIPReceiverCheckRequest{})
		require.NoError(t, err)
		require.Equalf(t, http.StatusBadRequest, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
	})

	t.Run("results are memoized per receiver", func(t *testing.T) {
		t.Parallel()

		mockInteractive := mocks.NewMockInteractiveSubmissionServiceClient(t)
		client := newReceiverCheckClient(t, mockInteractive)

		otherParty := "other::1220131b86f50178e6f7aabe62ef79e79b4964a526a1c557776409f448cbcd2406ce"
		mockInteractive.EXPECT().GetPreferredPackages(mock.Anything, reqFor(receiverParty, pkgCore, pkgRuntime)).Return(
			&interactivev2.GetPreferredPackagesResponse{PackageReferences: []*apiv2.PackageReference{
				{PackageName: pkgCore, PackageVersion: "2.1.0"},
				{PackageName: pkgRuntime, PackageVersion: "2.1.1"},
			}}, nil,
		).Once()
		mockInteractive.EXPECT().GetPreferredPackages(mock.Anything, reqFor(otherParty, pkgCore, pkgRuntime)).Return(
			nil, status.Error(codes.NotFound, "UNKNOWN_INFORMEES(11,ccb9df0f): unknown informees"),
		).Once()

		for range 2 {
			resp, err := client.PostCCIPReceiverCheckWithResponse(t.Context(), oapiCCIP.CCIPReceiverCheckRequest{Receiver: receiverParty})
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, resp.StatusCode())
			require.True(t, resp.JSON200.Valid)
		}
		// Invalid results are memoized as well.
		for range 2 {
			resp, err := client.PostCCIPReceiverCheckWithResponse(t.Context(), oapiCCIP.CCIPReceiverCheckRequest{Receiver: otherParty})
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, resp.StatusCode())
			require.False(t, resp.JSON200.Valid)
		}
	})

	t.Run("cache does not grow beyond its entry limit", func(t *testing.T) {
		t.Parallel()

		mockInteractive := mocks.NewMockInteractiveSubmissionServiceClient(t)
		mockActiveContractStore := mocks.NewMockActiveContractStore(t)
		mockActiveContractStore.EXPECT().RegisterTemplates(mock.Anything)
		server, err := NewServer(t.Context(), zerolog.Nop(), mockActiveContractStore, mockInteractive, config.CCIPAPIConfig{
			CcipOwner: ccipOwnerParty,
			ReceiverCheck: &config.ReceiverCheckConfig{
				RequiredPackageNames: []string{pkgCore},
				ResultCacheTTL:       time.Minute,
			},
		})
		require.NoError(t, err)

		// Resolve more distinct parties than the cache can hold; every resolution
		// hits the mock once, and the cache stays bounded.
		partyIdx := 0
		nextParty := func() string {
			partyIdx++

			return fmt.Sprintf("party-%d::1220%s", partyIdx, strings.Repeat("ab", 32))
		}
		mockInteractive.EXPECT().GetPreferredPackages(mock.Anything, mock.Anything).
			Return(&interactivev2.GetPreferredPackagesResponse{PackageReferences: []*apiv2.PackageReference{
				{PackageName: pkgCore, PackageVersion: "2.1.0"},
			}}, nil).
			Times(maxReceiverCheckCacheEntries + 10)

		for range maxReceiverCheckCacheEntries + 10 {
			resp, err := server.receiverCheck.check(t.Context(), nextParty())
			require.NoError(t, err)
			require.True(t, resp.Valid)
		}
		require.Len(t, server.receiverCheck.cache, maxReceiverCheckCacheEntries)
	})
}

// reqFor returns a mock argument matcher for a GetPreferredPackagesRequest with
// vetting requirements for the given party (plus the CCIP owner party, which the
// checker always includes) and the given required package names.
func reqFor(party string, packageNames ...string) any {
	return mock.MatchedBy(func(req *interactivev2.GetPreferredPackagesRequest) bool {
		if len(req.GetPackageVettingRequirements()) != len(packageNames) {
			return false
		}
		for i, name := range packageNames {
			reqmt := req.GetPackageVettingRequirements()[i]
			if reqmt.GetPackageName() != name {
				return false
			}
			if !slices.Equal(reqmt.GetParties(), []string{party, ccipOwnerParty}) {
				return false
			}
		}

		return true
	})
}
