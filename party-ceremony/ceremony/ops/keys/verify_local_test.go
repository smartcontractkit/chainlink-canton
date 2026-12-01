package keys_test

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/require"

	cryptov30 "github.com/digital-asset/dazl-client/v8/go/api/com/digitalasset/canton/crypto/v30"
	"google.golang.org/protobuf/proto"

	"github.com/smartcontractkit/chainlink-canton/party-ceremony/ceremony/ops/keys"
	"github.com/smartcontractkit/chainlink-canton/party-ceremony/internal/client"
	"github.com/smartcontractkit/chainlink-canton/party-ceremony/internal/helpers"
)

// vaultClient holds the keys in held; every other client method is unused.
type vaultClient struct {
	client.CantonClient
	held map[string]cryptov30.SigningKeyUsage
}

func (v vaultClient) HasSigningKey(_ context.Context, fingerprint string, usage cryptov30.SigningKeyUsage) (bool, error) {
	u, ok := v.held[fingerprint]

	return ok && u == usage, nil
}

func testKey(t *testing.T, seed byte) (string, string) {
	t.Helper()

	raw := make([]byte, 32)
	raw[0] = seed
	keyBytes, err := proto.Marshal(&cryptov30.SigningPublicKey{PublicKey: raw})
	require.NoError(t, err)
	fingerprint, err := helpers.GetPublicKeyFingerprint(raw)
	require.NoError(t, err)

	return base64.StdEncoding.EncodeToString(keyBytes), fingerprint
}

func TestCreateMemberKeyOutput_VerifyLocal(t *testing.T) {
	t.Parallel()

	nsB64, nsFP := testKey(t, 1)
	damlB64, damlFP := testKey(t, 2)
	foreignB64, foreignFP := testKey(t, 3)
	own := vaultClient{held: map[string]cryptov30.SigningKeyUsage{
		nsFP:   cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_NAMESPACE,
		damlFP: cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_PROTOCOL,
	}}

	cases := map[string]struct {
		out     keys.CreateMemberKeyOutput
		wantErr bool
	}{
		"own keys": {
			out: keys.CreateMemberKeyOutput{SigningKeyB64: nsB64, NamespaceFingerprint: nsFP, DamlKeyB64: damlB64, DamlKeyFingerprint: damlFP},
		},
		"foreign namespace key": {
			out:     keys.CreateMemberKeyOutput{SigningKeyB64: foreignB64, NamespaceFingerprint: foreignFP, DamlKeyB64: damlB64, DamlKeyFingerprint: damlFP},
			wantErr: true,
		},
		"foreign DAML key": {
			out:     keys.CreateMemberKeyOutput{SigningKeyB64: nsB64, NamespaceFingerprint: nsFP, DamlKeyB64: foreignB64, DamlKeyFingerprint: foreignFP},
			wantErr: true,
		},
		"fingerprint is not the key's": {
			out:     keys.CreateMemberKeyOutput{SigningKeyB64: foreignB64, NamespaceFingerprint: nsFP, DamlKeyB64: damlB64, DamlKeyFingerprint: damlFP},
			wantErr: true,
		},
		"own key with the wrong usage": {
			out:     keys.CreateMemberKeyOutput{SigningKeyB64: damlB64, NamespaceFingerprint: damlFP, DamlKeyB64: damlB64, DamlKeyFingerprint: damlFP},
			wantErr: true,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := tc.out.VerifyLocal(t.Context(), own)
			if tc.wantErr {
				require.ErrorIs(t, err, keys.ErrForeignKey)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestGenerateRotatedKeyOutput_VerifyLocal(t *testing.T) {
	t.Parallel()

	_, oldNSFP := testKey(t, 1)
	newNSB64, newNSFP := testKey(t, 2)
	oldDamlB64, oldDamlFP := testKey(t, 3)
	newDamlB64, newDamlFP := testKey(t, 4)
	own := vaultClient{held: map[string]cryptov30.SigningKeyUsage{
		oldNSFP:   cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_NAMESPACE,
		newNSFP:   cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_NAMESPACE,
		oldDamlFP: cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_PROTOCOL,
		newDamlFP: cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_PROTOCOL,
	}}
	rotated := keys.GenerateRotatedKeyOutput{
		NewNamespaceKeyB64: newNSB64, NewNamespaceFingerprint: newNSFP,
		NewDamlKeyB64: newDamlB64, NewDamlKeyFingerprint: newDamlFP,
		OldDamlKeyB64: oldDamlB64, OldDamlKeyFingerprint: oldDamlFP,
	}
	current := []string{oldDamlB64, "other-member-key"}

	require.NoError(t, rotated.VerifyLocal(t.Context(), own, oldNSFP, current))

	_, foreignFP := testKey(t, 9)
	require.ErrorIs(t, rotated.VerifyLocal(t.Context(), own, foreignFP, current), keys.ErrForeignKey,
		"the old namespace key must be this node's")
	require.ErrorIs(t, rotated.VerifyLocal(t.Context(), own, oldNSFP, []string{"other-member-key"}), keys.ErrForeignKey,
		"the old DAML key must be one of the party's current signing keys")

	withoutNewNS := own
	withoutNewNS.held = map[string]cryptov30.SigningKeyUsage{
		oldNSFP:   cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_NAMESPACE,
		oldDamlFP: cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_PROTOCOL,
		newDamlFP: cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_PROTOCOL,
	}
	require.ErrorIs(t, rotated.VerifyLocal(t.Context(), withoutNewNS, oldNSFP, current), keys.ErrForeignKey,
		"the new namespace key must be in this node's vault")
}
