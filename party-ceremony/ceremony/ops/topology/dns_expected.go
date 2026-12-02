package topology

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/smartcontractkit/chainlink-canton/party-ceremony/internal/client"

	protov30 "github.com/digital-asset/dazl-client/v8/go/api/com/digitalasset/canton/protocol/v30"
	versionv1 "github.com/digital-asset/dazl-client/v8/go/api/com/digitalasset/canton/version/v1"
	"google.golang.org/protobuf/proto"
)

// ErrDNSProposalMismatch is returned when a DNS proposal is not the definition the ceremony expects.
var ErrDNSProposalMismatch = errors.New("DNS proposal does not match the ceremony")

// IsDNSProposalMismatch reports whether err is an [ErrDNSProposalMismatch].
// Errors returned by operations.ExecuteOperation keep only their message, so
// errors.Is alone does not find it there.
func IsDNSProposalMismatch(err error) bool {
	return err != nil && (errors.Is(err, ErrDNSProposalMismatch) ||
		strings.Contains(err.Error(), ErrDNSProposalMismatch.Error()))
}

// ExpectedDNS is the DecentralizedNamespaceDefinition a ceremony computed
// itself. The proposal bytes come from the shared reports, so a signer checks
// them against this instead of signing whatever the reports hold.
type ExpectedDNS struct {
	Namespace string
	// Owners is compared as a set.
	Owners    []string
	Threshold int
	Serial    uint32
	// CurrentOwners and CurrentThreshold are the active definition an update
	// (Serial > 1) replaces. The signer compares them with its own node, since
	// the ceremony read them into the shared reports too.
	CurrentOwners    []string
	CurrentThreshold int
}

// errDNSSerialNotCurrent means the signer's node is not at the serial the
// update replaces: either the update is already active and no longer needs
// this signature, or the node has not caught up yet. The signer does not sign
// and the ceremony treats it as pending.
var errDNSSerialNotCurrent = errors.New("decentralized namespace is not at the serial this update replaces")

// CheckCurrent compares the definition an update replaces with active, the
// definition the signer's own node reports. It returns an error wrapping
// [ErrDNSProposalMismatch] when they differ.
func (e *ExpectedDNS) CheckCurrent(active *client.DNSState) error {
	if int64(active.Serial)+1 != int64(e.Serial) {
		return fmt.Errorf("%w: node is at serial %d, proposal is serial %d", errDNSSerialNotCurrent, active.Serial, e.Serial)
	}
	if int(active.Threshold) != e.CurrentThreshold {
		return fmt.Errorf("%w: node has threshold %d, ceremony read %d",
			ErrDNSProposalMismatch, active.Threshold, e.CurrentThreshold)
	}
	if !sameSet(active.Owners, e.CurrentOwners) {
		return fmt.Errorf("%w: node has owners %v, ceremony read %v",
			ErrDNSProposalMismatch, active.Owners, e.CurrentOwners)
	}

	return nil
}

// CheckActive returns an error wrapping [ErrDNSProposalMismatch] unless active
// is exactly the expected definition. Ceremonies call it after submission.
func (e *ExpectedDNS) CheckActive(active *client.DNSState) error {
	if active.DecentralizedNamespace != e.Namespace {
		return fmt.Errorf("%w: active namespace %s, want %s",
			ErrDNSProposalMismatch, active.DecentralizedNamespace, e.Namespace)
	}
	if int(active.Threshold) != e.Threshold {
		return fmt.Errorf("%w: active threshold %d, want %d", ErrDNSProposalMismatch, active.Threshold, e.Threshold)
	}
	if !sameSet(active.Owners, e.Owners) {
		return fmt.Errorf("%w: active owners %v, want %v", ErrDNSProposalMismatch, active.Owners, e.Owners)
	}

	return nil
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)

	return slices.Equal(a, b)
}

// Check returns an error wrapping [ErrDNSProposalMismatch] unless dnsTxB64
// hashes to proposalHash and is exactly the expected definition.
func (e *ExpectedDNS) Check(dnsTxB64, proposalHash string) error {
	txBytes, err := base64.StdEncoding.DecodeString(dnsTxB64)
	if err != nil {
		return fmt.Errorf("%w: decoding proposal: %w", ErrDNSProposalMismatch, err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(txBytes)); got != proposalHash {
		return fmt.Errorf("%w: proposal hashes to %s, given %s", ErrDNSProposalMismatch, got, proposalHash)
	}

	var stx protov30.SignedTopologyTransaction
	if err := proto.Unmarshal(txBytes, &stx); err != nil {
		return fmt.Errorf("%w: unmarshalling proposal: %w", ErrDNSProposalMismatch, err)
	}
	// Canton stores the transaction inside its versioned envelope.
	var versioned versionv1.UntypedVersionedMessage
	if err := proto.Unmarshal(stx.GetTransaction(), &versioned); err != nil {
		return fmt.Errorf("%w: unmarshalling versioned topology transaction: %w", ErrDNSProposalMismatch, err)
	}
	if len(versioned.GetData()) == 0 {
		return fmt.Errorf("%w: topology transaction is not in a versioned envelope", ErrDNSProposalMismatch)
	}
	var tx protov30.TopologyTransaction
	if err := proto.Unmarshal(versioned.GetData(), &tx); err != nil {
		return fmt.Errorf("%w: unmarshalling topology transaction: %w", ErrDNSProposalMismatch, err)
	}

	if op := tx.GetOperation(); op != protov30.Enums_TOPOLOGY_CHANGE_OP_ADD_REPLACE {
		return fmt.Errorf("%w: operation %s, want %s",
			ErrDNSProposalMismatch, op, protov30.Enums_TOPOLOGY_CHANGE_OP_ADD_REPLACE)
	}
	if tx.GetSerial() != e.Serial {
		return fmt.Errorf("%w: serial %d, want %d", ErrDNSProposalMismatch, tx.GetSerial(), e.Serial)
	}
	dns := tx.GetMapping().GetDecentralizedNamespaceDefinition()
	if dns == nil {
		return fmt.Errorf("%w: mapping is not a DecentralizedNamespaceDefinition", ErrDNSProposalMismatch)
	}
	if dns.GetDecentralizedNamespace() != e.Namespace {
		return fmt.Errorf("%w: namespace %s, want %s",
			ErrDNSProposalMismatch, dns.GetDecentralizedNamespace(), e.Namespace)
	}
	if int(dns.GetThreshold()) != e.Threshold {
		return fmt.Errorf("%w: threshold %d, want %d", ErrDNSProposalMismatch, dns.GetThreshold(), e.Threshold)
	}
	if !sameSet(dns.GetOwners(), e.Owners) {
		return fmt.Errorf("%w: owners %v, want %v", ErrDNSProposalMismatch, dns.GetOwners(), e.Owners)
	}

	return nil
}
