package topology

import (
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/Masterminds/semver/v3"

	"github.com/smartcontractkit/chainlink-canton/party-ceremony/ceremony"
	"github.com/smartcontractkit/chainlink-canton/party-ceremony/ceremony/ops/keys"
	"github.com/smartcontractkit/chainlink-canton/party-ceremony/internal/client"
	"github.com/smartcontractkit/chainlink-canton/party-ceremony/internal/helpers"

	cryptov30 "github.com/digital-asset/dazl-client/v8/go/api/com/digitalasset/canton/crypto/v30"
	protov30 "github.com/digital-asset/dazl-client/v8/go/api/com/digitalasset/canton/protocol/v30"
	"github.com/smartcontractkit/chainlink-deployments-framework/operations"
	"google.golang.org/protobuf/proto"
)

// ProposeNamespaceDelegationOp publishes a namespace delegation for the
// participant's namespace key to the synchronizer.
//
// Canton equivalent:
//
//	participant1.topology.namespace_delegations.propose_delegation(
//	    namespace, nsKey, DelegationRestriction.CanSignAllMappings, store = synchronizerId)
var ProposeNamespaceDelegationOp = operations.NewOperation(
	"canton-ceremony/topology/propose-nsd",
	semver.MustParse("1.0.0"),
	"Publish namespace delegation to the synchronizer",
	func(b operations.Bundle, deps ceremony.CantonDeps, in ProposeNSDInput) (ProposeNSDOutput, error) {
		if in.Namespace == "" {
			return ProposeNSDOutput{}, operations.NewUnrecoverableError(
				errors.New("propose-nsd: namespace is required"),
			)
		}

		if in.SigningKeyB64 == "" {
			return ProposeNSDOutput{}, operations.NewUnrecoverableError(
				errors.New("propose-nsd: signing_key_b64 is required"),
			)
		}

		ctx := b.GetContext()

		// The key and namespace come from the shared reports, so bind them to
		// this node before it fully authorizes anything.
		pid, err := deps.Client.GetParticipantUID(ctx)
		if err != nil {
			return ProposeNSDOutput{}, fmt.Errorf("fetching participant UID: %w", err)
		}
		if in.ParticipantID != pid {
			return ProposeNSDOutput{}, operations.NewUnrecoverableError(
				fmt.Errorf("propose-nsd: step belongs to %s, connected to %s", in.ParticipantID, pid),
			)
		}

		keyBytes, err := base64.StdEncoding.DecodeString(in.SigningKeyB64)
		if err != nil {
			return ProposeNSDOutput{}, operations.NewUnrecoverableError(
				fmt.Errorf("decoding signing key proto: %w", err),
			)
		}
		var pk cryptov30.SigningPublicKey
		if err := proto.Unmarshal(keyBytes, &pk); err != nil {
			return ProposeNSDOutput{}, operations.NewUnrecoverableError(
				fmt.Errorf("unmarshalling signing key proto: %w", err),
			)
		}

		// Only a self-signed root delegation: the namespace must be the key's own.
		fingerprint, err := helpers.GetPublicKeyFingerprint(pk.GetPublicKey())
		if err != nil {
			return ProposeNSDOutput{}, operations.NewUnrecoverableError(
				fmt.Errorf("computing signing key fingerprint: %w", err),
			)
		}
		if fingerprint != in.Namespace {
			return ProposeNSDOutput{}, operations.NewUnrecoverableError(
				fmt.Errorf("propose-nsd: namespace %s is not the key's own fingerprint %s", in.Namespace, fingerprint),
			)
		}
		// Also covers a delegation someone else already published for this
		// key: "already exists" below must not count as this node's own.
		if err := keys.VerifyLocalKey(ctx, deps.Client, "", fingerprint,
			cryptov30.SigningKeyUsage_SIGNING_KEY_USAGE_NAMESPACE); err != nil {
			return ProposeNSDOutput{}, operations.NewUnrecoverableError(fmt.Errorf("propose-nsd: %w", err))
		}

		// Build NamespaceDelegation mapping with CanSignAllMappings restriction.
		mapping := &protov30.TopologyMapping{
			Mapping: &protov30.TopologyMapping_NamespaceDelegation{
				NamespaceDelegation: &protov30.NamespaceDelegation{
					Namespace: in.Namespace,
					TargetKey: &pk,
					Restriction: &protov30.NamespaceDelegation_CanSignAllMappings_{
						CanSignAllMappings: &protov30.NamespaceDelegation_CanSignAllMappings{},
					},
				},
			},
		}

		_, err = deps.Client.Authorize(ctx, 1, mapping, in.SynchronizerID, true)
		if err != nil {
			if client.IsTopologyMappingAlreadyExists(err) {
				deps.Logger.Infow("Namespace delegation already exists",
					"participant", in.ParticipantID, "namespace", in.Namespace)
			} else {
				return ProposeNSDOutput{}, fmt.Errorf("proposing namespace delegation: %w", err)
			}
		} else {
			deps.Logger.Infow("Namespace delegation proposed",
				"participant", in.ParticipantID, "namespace", in.Namespace)
		}

		return ProposeNSDOutput{
			ParticipantID:      in.ParticipantID,
			DelegationProposed: true,
		}, nil
	},
)
