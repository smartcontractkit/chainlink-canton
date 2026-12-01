package topology

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"

	protov30 "github.com/digital-asset/dazl-client/v8/go/api/com/digitalasset/canton/protocol/v30"
	"google.golang.org/protobuf/proto"
)

// ErrDNSProposalMismatch is returned when a DNS proposal is not the definition the ceremony expects.
var ErrDNSProposalMismatch = errors.New("DNS proposal does not match the ceremony")

// ExpectedDNS is the DecentralizedNamespaceDefinition a ceremony computed
// itself. The proposal bytes come from the shared reports, so a signer checks
// them against this instead of signing whatever the reports hold.
type ExpectedDNS struct {
	Namespace string
	// Owners is compared as a set.
	Owners    []string
	Threshold int
	Serial    uint32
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
	var tx protov30.TopologyTransaction
	if err := proto.Unmarshal(stx.GetTransaction(), &tx); err != nil {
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
	got, want := slices.Clone(dns.GetOwners()), slices.Clone(e.Owners)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		return fmt.Errorf("%w: owners %v, want %v", ErrDNSProposalMismatch, got, want)
	}

	return nil
}
