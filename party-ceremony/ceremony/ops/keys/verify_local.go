package keys

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"

	cryptov30 "github.com/digital-asset/dazl-client/v8/go/api/com/digitalasset/canton/crypto/v30"
	"google.golang.org/protobuf/proto"

	"github.com/smartcontractkit/chainlink-canton/party-ceremony/internal/client"
	"github.com/smartcontractkit/chainlink-canton/party-ceremony/internal/helpers"
)

// ErrForeignKey is returned when a key report for the local participant names
// a key the local vault does not hold. Key reports come from the shared
// reports, so a cached one is not proof the participant generated the key.
var ErrForeignKey = errors.New("key report names a key this node does not hold")

// VerifyLocalKey confirms the local vault holds the signing key with the given
// fingerprint and usage. When keyB64 is set, it must also be that key.
func VerifyLocalKey(ctx context.Context, c client.CantonClient, keyB64, fingerprint string, usage cryptov30.SigningKeyUsage) error {
	if keyB64 != "" {
		raw, err := base64.StdEncoding.DecodeString(keyB64)
		if err != nil {
			return fmt.Errorf("%w: decoding key %s: %w", ErrForeignKey, fingerprint, err)
		}
		var pk cryptov30.SigningPublicKey
		if err := proto.Unmarshal(raw, &pk); err != nil {
			return fmt.Errorf("%w: unmarshalling key %s: %w", ErrForeignKey, fingerprint, err)
		}
		fp, err := helpers.GetPublicKeyFingerprint(pk.GetPublicKey())
		if err != nil {
			return fmt.Errorf("%w: fingerprinting key %s: %w", ErrForeignKey, fingerprint, err)
		}
		if fp != fingerprint {
			return fmt.Errorf("%w: key has fingerprint %s, report says %s", ErrForeignKey, fp, fingerprint)
		}
	}

	held, err := c.HasSigningKey(ctx, fingerprint, usage)
	if err != nil {
		return fmt.Errorf("checking vault for key %s: %w", fingerprint, err)
	}
	if !held {
		return fmt.Errorf("%w: no %s key %s in the vault", ErrForeignKey, usage, fingerprint)
	}

	return nil
}

// VerifyLocal confirms the local vault holds both keys in the report. Call it
// when the local node is the participant the report is for.
func (o CreateMemberKeyOutput) VerifyLocal(ctx context.Context, c client.CantonClient) error {
	if err := VerifyLocalKey(ctx, c, o.SigningKeyB64, o.NamespaceFingerprint,
		cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_NAMESPACE); err != nil {
		return err
	}

	return VerifyLocalKey(ctx, c, o.DamlKeyB64, o.DamlKeyFingerprint,
		cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_PROTOCOL)
}

// VerifyLocal confirms the local vault holds the rotated keys and the old keys
// they replace, and that the old DAML key is one of the party's current
// signing keys. Call it when the local node is the rotation target.
func (o GenerateRotatedKeyOutput) VerifyLocal(
	ctx context.Context,
	c client.CantonClient,
	oldNamespaceFingerprint string,
	currentSigningKeysB64 []string,
) error {
	if o.NewNamespaceFingerprint != "" {
		if err := VerifyLocalKey(ctx, c, o.NewNamespaceKeyB64, o.NewNamespaceFingerprint,
			cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_NAMESPACE); err != nil {
			return err
		}
		if err := VerifyLocalKey(ctx, c, "", oldNamespaceFingerprint,
			cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_NAMESPACE); err != nil {
			return fmt.Errorf("old namespace key: %w", err)
		}
	}
	if o.NewDamlKeyFingerprint != "" {
		if err := VerifyLocalKey(ctx, c, o.NewDamlKeyB64, o.NewDamlKeyFingerprint,
			cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_PROTOCOL); err != nil {
			return err
		}
		if err := VerifyLocalKey(ctx, c, o.OldDamlKeyB64, o.OldDamlKeyFingerprint,
			cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_PROTOCOL); err != nil {
			return fmt.Errorf("old DAML key: %w", err)
		}
		if !slices.Contains(currentSigningKeysB64, o.OldDamlKeyB64) {
			return fmt.Errorf("%w: old DAML key %s is not one of the party's current signing keys",
				ErrForeignKey, o.OldDamlKeyFingerprint)
		}
	}

	return nil
}

// VerifyLocal confirms the local vault holds the resolved protocol key. Call
// it when the local node is the participant the report is for.
func (o ResolveProtocolSigningKeyOutput) VerifyLocal(ctx context.Context, c client.CantonClient) error {
	return VerifyLocalKey(ctx, c, o.KeyB64, o.KeyFingerprint,
		cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_PROTOCOL)
}
