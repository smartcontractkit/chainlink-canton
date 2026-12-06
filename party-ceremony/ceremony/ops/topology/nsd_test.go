package topology

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cryptov30 "github.com/digital-asset/dazl-client/v8/go/api/com/digitalasset/canton/crypto/v30"
	"github.com/smartcontractkit/chainlink-deployments-framework/operations"
	"github.com/smartcontractkit/chainlink-deployments-framework/operations/optest"
	"github.com/smartcontractkit/chainlink-deployments-framework/pkg/logger"
	"google.golang.org/protobuf/proto"

	"github.com/smartcontractkit/chainlink-canton/party-ceremony/ceremony"
	"github.com/smartcontractkit/chainlink-canton/party-ceremony/internal/helpers"
)

// nsdKey returns a namespace key and its Canton fingerprint.
func nsdKey(t *testing.T, seed byte) (string, string) {
	t.Helper()

	raw := make([]byte, 32)
	raw[0] = seed
	keyBytes, err := proto.Marshal(&cryptov30.SigningPublicKey{
		PublicKey: raw,
		KeySpec:   cryptov30.SigningKeySpec_SIGNING_KEY_SPEC_EC_CURVE25519,
	})
	require.NoError(t, err)
	fingerprint, err := helpers.GetPublicKeyFingerprint(raw)
	require.NoError(t, err)

	return base64.StdEncoding.EncodeToString(keyBytes), fingerprint
}

func TestProposeNamespaceDelegationOp_AuthorizesTheKeysOwnNamespace(t *testing.T) {
	t.Parallel()

	keyB64, fingerprint := nsdKey(t, 1)
	mockClient := &p2pMockClient{uid: "p1"}
	deps := ceremony.CantonDeps{Client: mockClient, Logger: logger.Nop()}

	_, err := operations.ExecuteOperation(optest.NewBundle(t), ProposeNamespaceDelegationOp, deps, ProposeNSDInput{
		ParticipantID:  "p1",
		SigningKeyB64:  keyB64,
		Namespace:      fingerprint,
		SynchronizerID: "global",
	})
	require.NoError(t, err)
	assert.Equal(t, fingerprint, mockClient.mapping.GetNamespaceDelegation().GetNamespace())
}

func TestProposeNamespaceDelegationOp_RefusesANamespaceThatIsNotTheKeys(t *testing.T) {
	t.Parallel()

	attackerKeyB64, _ := nsdKey(t, 1)
	_, victimNamespace := nsdKey(t, 2)
	mockClient := &p2pMockClient{uid: "p1"}
	deps := ceremony.CantonDeps{Client: mockClient, Logger: logger.Nop()}

	_, err := operations.ExecuteOperation(optest.NewBundle(t), ProposeNamespaceDelegationOp, deps, ProposeNSDInput{
		ParticipantID:  "p1",
		SigningKeyB64:  attackerKeyB64,
		Namespace:      victimNamespace,
		SynchronizerID: "global",
	})
	require.ErrorContains(t, err, "is not the key's own fingerprint")
	assert.Nil(t, mockClient.mapping, "Authorize must not be called")
}

func TestProposeNamespaceDelegationOp_RefusesAStepForAnotherParticipant(t *testing.T) {
	t.Parallel()

	keyB64, fingerprint := nsdKey(t, 1)
	mockClient := &p2pMockClient{uid: "p2"}
	deps := ceremony.CantonDeps{Client: mockClient, Logger: logger.Nop()}

	_, err := operations.ExecuteOperation(optest.NewBundle(t), ProposeNamespaceDelegationOp, deps, ProposeNSDInput{
		ParticipantID:  "p1",
		SigningKeyB64:  keyB64,
		Namespace:      fingerprint,
		SynchronizerID: "global",
	})
	require.ErrorContains(t, err, "step belongs to p1, connected to p2")
	assert.Nil(t, mockClient.mapping, "Authorize must not be called")
}
