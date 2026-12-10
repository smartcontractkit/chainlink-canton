package sequences

import (
	"encoding/hex"
	"testing"

	tokenadaptersfinality "github.com/smartcontractkit/chainlink-ccip/deployment/finality"
	"github.com/smartcontractkit/chainlink-deployments-framework/datastore"
	"github.com/smartcontractkit/go-daml/pkg/types"
	"github.com/stretchr/testify/require"

	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/burnminttokenpool"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/ccipcodec"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/chainlink/chainlinkapi"
)

// burnMintEncoder is the same MCMS encoder burn_mint_token_pool.ApplyChainUpdates uses.
var burnMintEncoder = burnminttokenpool.NewContract("", "CCIP.BurnMintTokenPoolV2", "BurnMintTokenPool").Encoder()

// TestBuildLaneFinalityUpdatesCanonicalSelector ensures the MCMS operation data carries the
// canonical digits-only Numeric text. Ledger JSON serializes scale-0 Numerics with a trailing dot
// ("123."); reusing that text in the operation data makes the on-ledger MCMS codec fail to decode
// the exercise (DA.Text.parseNumeric rejects "12.") with E_INVALID_PARAMS at timelock execute time.
func TestBuildLaneFinalityUpdatesCanonicalSelector(t *testing.T) {
	t.Parallel()

	const selector = uint64(16015286601757825753)
	inboundLimiter := chainlinkapi.RawInstanceAddress{Unpack: "rate-limiter-inbound@party"}
	customLimiter := chainlinkapi.RawInstanceAddress{Unpack: "rate-limiter-inbound-custom@party"}
	outboundLimiter := chainlinkapi.RawInstanceAddress{Unpack: "rate-limiter-outbound@party"}
	configs := map[types.NUMERIC]tokenPoolChainUpdate{
		// Ledger-style map key with trailing dot, as returned by the bindings from the ACS.
		types.NUMERIC("16015286601757825753."): {
			RemotePools:        []types.TEXT{"0000000000000000000000005185b41f1588fc8c541360709c992794925d484c"},
			RemoteTokenAddress: "000000000000000000000000eee6675b20fe5950eb51361b93021d076289f612",
			FinalityConfig:     ccipcodec.FinalityConfig{WaitForFinality: &types.UNIT{}},
			InboundRateLimiter: inboundLimiter,
			InboundCustomBlockConfirmationsRateLimiter: customLimiter,
			OutboundRateLimiter:                        outboundLimiter,
		},
	}
	newFinality := ccipcodec.FinalityConfig{BlockDepth: new(types.INT64)}
	*newFinality.BlockDepth = 1

	updates, skipped, err := buildLaneFinalityUpdates(configs, []uint64{selector}, newFinality)
	require.NoError(t, err)
	require.Empty(t, skipped)
	require.Len(t, updates, 1)
	require.Equal(t, types.NUMERIC("16015286601757825753"), updates[0].remoteChainSelectorKey,
		"selector text must not carry the ledger's trailing dot")

	// Encode through the same MCMS encoder the exercise op uses and verify the operation data
	// contains only the canonical selector text.
	chainUpdates := make([]burnminttokenpool.ChainUpdate, 0, len(updates))
	for _, update := range updates {
		chainUpdates = append(chainUpdates, burnminttokenpool.ChainUpdate{
			RemoteChainSelector: update.remoteChainSelectorKey,
			RemotePools:         update.remotePools,
			RemoteTokenAddress:  update.remoteTokenAddress,
			InboundCCVs:         update.inboundCCVs,
			OutboundCCVs:        update.outboundCCVs,
			FinalityConfig:      update.finalityConfig,
			InboundRateLimiter:  update.inboundRateLimiter,
			InboundCustomBlockConfirmationsRateLimiter: update.inboundCustomBlockConfirmationsRateLimiter,
			OutboundRateLimiter:                        update.outboundRateLimiter,
		})
	}
	encoded, err := burnMintEncoder.ApplyChainUpdates(burnminttokenpool.ApplyChainUpdates{
		RemoteChainSelectorsToRemove: laneSelectorKeys(updates),
		ChainsToAdd:                  chainUpdates,
	})
	require.NoError(t, err)

	data, err := hex.DecodeString(encoded.OperationData)
	require.NoError(t, err)
	require.NotEmpty(t, data)
	require.Contains(t, string(data), "16015286601757825753")
	require.NotContains(t, string(data), "16015286601757825753.",
		"operation data must not contain a trailing-dot Numeric text")
}

// TestValidateCantonFinalityConfig covers the single-mode validation.
func TestValidateCantonFinalityConfig(t *testing.T) {
	t.Parallel()

	require.NoError(t, ValidateCantonFinalityConfig(tokenadaptersfinality.Config{WaitForFinality: true}))
	require.NoError(t, ValidateCantonFinalityConfig(tokenadaptersfinality.Config{WaitForSafe: true}))
	require.NoError(t, ValidateCantonFinalityConfig(tokenadaptersfinality.Config{BlockDepth: 1}))
	require.Error(t, ValidateCantonFinalityConfig(tokenadaptersfinality.Config{}))
	require.Error(t, ValidateCantonFinalityConfig(tokenadaptersfinality.Config{WaitForFinality: true, WaitForSafe: true}))
}

// TestResolveCantonTokenPoolTypeFromRef covers logical and canonical pool type names.
func TestResolveCantonTokenPoolTypeFromRef(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		want string
	}{
		{"BurnMintTokenPool", "BurnMintTokenPool"},
		{"CantonBurnMintTokenPool", "BurnMintTokenPool"},
		{"LockReleaseTokenPool", "LockReleaseTokenPool"},
		{"CantonLockReleaseTokenPool", "LockReleaseTokenPool"},
		{"RegistryBurnMintTokenPool", "RegistryBurnMintTokenPool"},
		{"CantonRegistryBurnMintTokenPool", "RegistryBurnMintTokenPool"},
	} {
		got, err := ResolveCantonTokenPoolTypeFromRef(datastore.ContractType(tc.name))
		require.NoError(t, err)
		require.Equal(t, tc.want, got.String())
	}
	_, err := ResolveCantonTokenPoolTypeFromRef(datastore.ContractType("NotAPool"))
	require.Error(t, err)
}
