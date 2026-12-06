package ceremony_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cryptov30 "github.com/digital-asset/dazl-client/v8/go/api/com/digitalasset/canton/crypto/v30"
	protov30 "github.com/digital-asset/dazl-client/v8/go/api/com/digitalasset/canton/protocol/v30"
	versionv1 "github.com/digital-asset/dazl-client/v8/go/api/com/digitalasset/canton/version/v1"
	"github.com/smartcontractkit/chainlink-deployments-framework/operations"
	"github.com/smartcontractkit/chainlink-deployments-framework/pkg/logger"
	"google.golang.org/protobuf/proto"

	"github.com/smartcontractkit/chainlink-canton/party-ceremony/ceremony"
	"github.com/smartcontractkit/chainlink-canton/party-ceremony/ceremony/ops/topology"
	"github.com/smartcontractkit/chainlink-canton/party-ceremony/internal/client"
)

// ── Minimal mock Canton client for signing tests ────────────────────────────

type signTestClient struct {
	participantID string
	signCalled    bool
}

func (m *signTestClient) GetParticipantUID(context.Context) (string, error) {
	return m.participantID, nil
}

func (m *signTestClient) GetParticipantID(context.Context) (string, error) {
	return m.participantID, nil
}

func (m *signTestClient) SignTransactions(_ context.Context, txs []*protov30.SignedTopologyTransaction, _ string) ([]*protov30.SignedTopologyTransaction, error) {
	m.signCalled = true
	result := make([]*protov30.SignedTopologyTransaction, len(txs))
	for i, tx := range txs {
		result[i] = &protov30.SignedTopologyTransaction{
			Transaction: tx.GetTransaction(),
			Signatures: append(tx.GetSignatures(), &cryptov30.Signature{
				SignedBy:  m.participantID,
				Signature: []byte("fake-sig"),
			}),
		}
	}

	return result, nil
}

// Unused interface methods — required to satisfy client.CantonClient.
var errNotImplemented = errors.New("not implemented")

func (m *signTestClient) GenerateSigningKey(context.Context, string, []cryptov30.SigningKeyUsage) (*cryptov30.SigningPublicKey, error) {
	return nil, errNotImplemented
}
func (m *signTestClient) RegisterKmsSigningKey(context.Context, string, string, []cryptov30.SigningKeyUsage) (*cryptov30.SigningPublicKey, error) {
	return nil, errNotImplemented
}
func (m *signTestClient) LookupKmsSigningKey(context.Context, string, []cryptov30.SigningKeyUsage) (*cryptov30.SigningPublicKey, error) {
	return nil, errNotImplemented
}

func (m *signTestClient) HasSigningKey(context.Context, string, cryptov30.SigningKeyUsage) (bool, error) {
	return true, nil
}
func (m *signTestClient) GetNamespaceFingerprint(context.Context, string, string, []string) (string, error) {
	return "", nil
}
func (m *signTestClient) GetNamespaceKeyName(context.Context, string, []string) (string, error) {
	return "", nil
}
func (m *signTestClient) GetProtocolKeyFingerprint(context.Context, []string) (string, string, error) {
	return "", "", nil
}
func (m *signTestClient) Authorize(context.Context, uint32, *protov30.TopologyMapping, string, bool, ...string) (*protov30.SignedTopologyTransaction, error) {
	return nil, errNotImplemented
}
func (m *signTestClient) AddTransactions(context.Context, []*protov30.SignedTopologyTransaction, string) error {
	return nil
}
func (m *signTestClient) DNSExists(context.Context, string, string) (bool, error) { return false, nil }
func (m *signTestClient) NSDExists(context.Context, string, string) (bool, error) { return false, nil }
func (m *signTestClient) P2PExists(context.Context, string, string) (bool, error) { return false, nil }
func (m *signTestClient) GetDNS(context.Context, string, string) (*client.DNSState, error) {
	return nil, errNotImplemented
}
func (m *signTestClient) GetP2P(context.Context, string, string) (*client.P2PState, error) {
	return nil, errNotImplemented
}
func (m *signTestClient) ListDecentralizedNamespaces(context.Context, string) ([]*client.DNSState, error) {
	return nil, nil
}
func (m *signTestClient) UploadDar(context.Context, []byte) (string, error) { return "", nil }
func (m *signTestClient) ExportAcs(_ context.Context, _ []string, _ string, _ int64) ([]byte, error) {
	return nil, nil
}
func (m *signTestClient) ImportAcs(_ context.Context, _ []byte, _ string) error    { return nil }
func (m *signTestClient) DisconnectSynchronizer(_ context.Context, _ string) error { return nil }
func (m *signTestClient) ReconnectSynchronizer(_ context.Context, _ string) error  { return nil }
func (m *signTestClient) ListConnectedSynchronizers(_ context.Context) ([]client.SynchronizerInfo, error) {
	return nil, nil
}
func (m *signTestClient) ClearPartyOnboardingFlag(_ context.Context, _ string, _ string, _ int64) (bool, error) {
	return true, nil
}
func (m *signTestClient) LookupOffsetByTime(_ context.Context, _ int64) (int64, error) {
	return 0, nil
}

// ── Test helpers ─────────────────────────────────────────────────────────────

func buildTestDNSTx(t *testing.T) string {
	t.Helper()
	mapping := &protov30.TopologyMapping{
		Mapping: &protov30.TopologyMapping_DecentralizedNamespaceDefinition{
			DecentralizedNamespaceDefinition: &protov30.DecentralizedNamespaceDefinition{
				DecentralizedNamespace: "test-ns",
				Threshold:              2,
				Owners:                 []string{"fp-a", "fp-b"},
			},
		},
	}
	innerTx := &protov30.TopologyTransaction{
		Operation: protov30.Enums_TOPOLOGY_CHANGE_OP_ADD_REPLACE,
		Serial:    1,
		Mapping:   mapping,
	}
	innerBytes, _ := proto.Marshal(innerTx)
	// Canton wraps the transaction in its versioned envelope.
	versionedBytes, _ := proto.Marshal(&versionv1.UntypedVersionedMessage{
		Wrapper: &versionv1.UntypedVersionedMessage_Data{Data: innerBytes},
		Version: 30,
	})
	stx := &protov30.SignedTopologyTransaction{
		Transaction: versionedBytes,
		Proposal:    true,
	}
	stxBytes, _ := proto.Marshal(stx)
	txB64 := base64.StdEncoding.EncodeToString(stxBytes)

	return txB64
}

// txHash matches the hex hash the create-proposal operations record.
func txHash(txB64 string) string {
	raw, _ := base64.StdEncoding.DecodeString(txB64)

	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

// testExpectedDNS is the definition buildTestDNSTx encodes.
func testExpectedDNS() *topology.ExpectedDNS {
	return &topology.ExpectedDNS{
		Namespace: "test-ns",
		Owners:    []string{"fp-b", "fp-a"},
		Threshold: 2,
		Serial:    1,
	}
}

// ── Tests ────────────────────────────────────────────────────────────────────

func TestSignDNSProposalOp_ConfirmRejected(t *testing.T) {
	t.Parallel()

	txB64 := buildTestDNSTx(t)
	mockClient := &signTestClient{participantID: "p1"}
	deps := ceremony.CantonDeps{
		Client:    mockClient,
		Logger:    logger.Nop(),
		Confirmer: ceremony.AlwaysRejectConfirmer{},
	}
	bundle := operations.NewBundle(t.Context, logger.Nop(), operations.NewMemoryReporter())

	input := topology.SignDNSProposalInput{
		ParticipantID:      "p1",
		ProposalHashSHA256: txHash(txB64),
		DNSTxB64:           txB64,
		SynchronizerID:     "global",
		Expected:           testExpectedDNS(),
	}

	_, err := operations.ExecuteOperation(bundle, topology.SignDNSProposalOp, deps, input)
	require.Error(t, err)
	assert.Contains(t, err.Error(), ceremony.ErrUserRejected.Error())
	assert.False(t, mockClient.signCalled, "SignTransactions must NOT be called when user rejects")
}

func TestSignDNSProposalOp_ConfirmAccepted(t *testing.T) {
	t.Parallel()

	txB64 := buildTestDNSTx(t)
	mockClient := &signTestClient{participantID: "p1"}
	deps := ceremony.CantonDeps{
		Client:    mockClient,
		Logger:    logger.Nop(),
		Confirmer: ceremony.NoOpConfirmer{},
	}
	bundle := operations.NewBundle(t.Context, logger.Nop(), operations.NewMemoryReporter())

	input := topology.SignDNSProposalInput{
		ParticipantID:      "p1",
		ProposalHashSHA256: txHash(txB64),
		DNSTxB64:           txB64,
		SynchronizerID:     "global",
		Expected:           testExpectedDNS(),
	}

	out, err := operations.ExecuteOperation(bundle, topology.SignDNSProposalOp, deps, input)
	require.NoError(t, err)
	assert.True(t, mockClient.signCalled, "SignTransactions must be called when user accepts")
	assert.Equal(t, "p1", out.Output.ParticipantID)
}

func TestSignDNSProposalOp_NilConfirmerSkipsPrompt(t *testing.T) {
	t.Parallel()

	txB64 := buildTestDNSTx(t)
	mockClient := &signTestClient{participantID: "p1"}
	deps := ceremony.CantonDeps{
		Client: mockClient,
		Logger: logger.Nop(),
		// Confirmer is nil — should skip confirmation
	}
	bundle := operations.NewBundle(t.Context, logger.Nop(), operations.NewMemoryReporter())

	input := topology.SignDNSProposalInput{
		ParticipantID:      "p1",
		ProposalHashSHA256: txHash(txB64),
		DNSTxB64:           txB64,
		SynchronizerID:     "global",
		Expected:           testExpectedDNS(),
	}

	_, err := operations.ExecuteOperation(bundle, topology.SignDNSProposalOp, deps, input)
	require.NoError(t, err)
	assert.True(t, mockClient.signCalled)
}

func TestSignDNSProposalOp_RefusesAProposalThatIsNotTheExpectedDefinition(t *testing.T) {
	t.Parallel()

	cases := map[string]func(*topology.ExpectedDNS){
		"lower threshold":  func(e *topology.ExpectedDNS) { e.Threshold = 3 },
		"different owners": func(e *topology.ExpectedDNS) { e.Owners = []string{"fp-a", "fp-c"} },
		"missing owner":    func(e *topology.ExpectedDNS) { e.Owners = []string{"fp-a"} },
		"other namespace":  func(e *topology.ExpectedDNS) { e.Namespace = "other-ns" },
		"different serial": func(e *topology.ExpectedDNS) { e.Serial = 2 },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			txB64 := buildTestDNSTx(t)
			expected := testExpectedDNS()
			change(expected)
			mockClient := &signTestClient{participantID: "p1"}
			deps := ceremony.CantonDeps{Client: mockClient, Logger: logger.Nop()}
			bundle := operations.NewBundle(t.Context, logger.Nop(), operations.NewMemoryReporter())

			_, err := operations.ExecuteOperation(bundle, topology.SignDNSProposalOp, deps, topology.SignDNSProposalInput{
				ParticipantID:      "p1",
				ProposalHashSHA256: txHash(txB64),
				DNSTxB64:           txB64,
				SynchronizerID:     "global",
				Expected:           expected,
			})
			require.True(t, topology.IsDNSProposalMismatch(err), "got %v", err)
			assert.False(t, mockClient.signCalled, "a mismatching proposal must not be signed")
		})
	}
}

func TestSignDNSProposalOp_RefusesAHashThatIsNotTheProposals(t *testing.T) {
	t.Parallel()

	txB64 := buildTestDNSTx(t)
	mockClient := &signTestClient{participantID: "p1"}
	deps := ceremony.CantonDeps{Client: mockClient, Logger: logger.Nop()}
	bundle := operations.NewBundle(t.Context, logger.Nop(), operations.NewMemoryReporter())

	_, err := operations.ExecuteOperation(bundle, topology.SignDNSProposalOp, deps, topology.SignDNSProposalInput{
		ParticipantID:      "p1",
		ProposalHashSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("other"))),
		DNSTxB64:           txB64,
		SynchronizerID:     "global",
		Expected:           testExpectedDNS(),
	})
	require.True(t, topology.IsDNSProposalMismatch(err), "got %v", err)
	assert.False(t, mockClient.signCalled)
}

func TestSignDNSProposalOp_RequiresTheExpectedDefinition(t *testing.T) {
	t.Parallel()

	txB64 := buildTestDNSTx(t)
	mockClient := &signTestClient{participantID: "p1"}
	deps := ceremony.CantonDeps{Client: mockClient, Logger: logger.Nop()}
	bundle := operations.NewBundle(t.Context, logger.Nop(), operations.NewMemoryReporter())

	_, err := operations.ExecuteOperation(bundle, topology.SignDNSProposalOp, deps, topology.SignDNSProposalInput{
		ParticipantID:      "p1",
		ProposalHashSHA256: txHash(txB64),
		DNSTxB64:           txB64,
		SynchronizerID:     "global",
	})
	require.ErrorContains(t, err, "expected definition is required")
	assert.False(t, mockClient.signCalled)
}
