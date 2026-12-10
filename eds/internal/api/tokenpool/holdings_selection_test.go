package tokenpool

import (
	"fmt"
	"math/big"
	"testing"

	apiv2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/splice/splice_api_token_holding_v1"
)

func TestSelectHoldingsForAmount(t *testing.T) {
	t.Parallel()

	instrumentId := splice_api_token_holding_v1.InstrumentId{Admin: "tokenAdmin", Id: "TestToken"}
	s := &Server{logger: zerolog.Nop()}
	mk := func(id, amount string) *apiv2.ActiveContract {
		return newHoldingContract(id, "poolOwner", instrumentId, amount, nil)
	}
	ids := func(holdings []*apiv2.ActiveContract) []string {
		return holdingContractIds(holdings)
	}

	t.Run("smallest first to minimize dust", func(t *testing.T) {
		t.Parallel()
		holdings := []*apiv2.ActiveContract{mk("h5", "5"), mk("h1", "1"), mk("h3", "3")}
		selected, err := s.selectHoldingsForAmount(holdings, big.NewRat(4, 1), 100)
		require.NoError(t, err)
		require.Equal(t, []string{"h1", "h3"}, ids(selected))
	})

	t.Run("includes a larger holding when the smaller ones do not suffice", func(t *testing.T) {
		t.Parallel()
		holdings := []*apiv2.ActiveContract{mk("h10", "10"), mk("h1", "1"), mk("h2", "2")}
		selected, err := s.selectHoldingsForAmount(holdings, big.NewRat(4, 1), 100)
		require.NoError(t, err)
		require.Equal(t, []string{"h1", "h2", "h10"}, ids(selected))
	})

	t.Run("returns all holdings in ascending order when everything is needed", func(t *testing.T) {
		t.Parallel()
		holdings := []*apiv2.ActiveContract{mk("h5", "5"), mk("h1", "1"), mk("h3", "3")}
		selected, err := s.selectHoldingsForAmount(holdings, big.NewRat(9, 1), 100)
		require.NoError(t, err)
		require.Equal(t, []string{"h1", "h3", "h5"}, ids(selected))
	})

	t.Run("deterministic order for equal amounts", func(t *testing.T) {
		t.Parallel()
		holdings := []*apiv2.ActiveContract{mk("hb", "2"), mk("ha", "2")}
		selected, err := s.selectHoldingsForAmount(holdings, big.NewRat(4, 1), 100)
		require.NoError(t, err)
		require.Equal(t, []string{"ha", "hb"}, ids(selected))
	})

	t.Run("falls back to the largest holdings when the smallest ones exceed the limit", func(t *testing.T) {
		t.Parallel()
		holdings := make([]*apiv2.ActiveContract, 0, 121)
		for i := range 120 {
			holdings = append(holdings, mk(fmt.Sprintf("holding-%04d", i), "1"))
		}
		holdings = append(holdings, mk("bigHolding", "100"))

		selected, err := s.selectHoldingsForAmount(holdings, big.NewRat(50, 1), 10)
		require.NoError(t, err)
		// Smallest-first would need 50 inputs (> limit of 10); the single 100 holding covers it.
		require.Equal(t, []string{"bigHolding"}, ids(selected))
	})

	t.Run("fulfills at the limit with the largest holdings or fails critically", func(t *testing.T) {
		t.Parallel()
		holdings := make([]*apiv2.ActiveContract, 0, 150)
		for i := range 150 {
			holdings = append(holdings, mk(fmt.Sprintf("holding-%04d", i), "1"))
		}

		// Target 100: the 100 smallest cover it within the limit.
		selected, err := s.selectHoldingsForAmount(holdings, big.NewRat(100, 1), 100)
		require.NoError(t, err)
		require.Len(t, selected, 100)
		require.Equal(t, "holding-0000", selected[0].GetCreatedEvent().GetContractId())
		require.Equal(t, "holding-0099", selected[99].GetCreatedEvent().GetContractId())

		// Target 101: even the 100 largest = 100 < 101, and more inputs are not allowed.
		_, err = s.selectHoldingsForAmount(holdings, big.NewRat(101, 1), 100)
		require.Error(t, err)
		require.ErrorContains(t, err, "cannot fulfill the transfer amount")
	})

	t.Run("zero target selects nothing", func(t *testing.T) {
		t.Parallel()
		holdings := []*apiv2.ActiveContract{mk("h1", "1")}
		selected, err := s.selectHoldingsForAmount(holdings, big.NewRat(0, 1), 100)
		require.NoError(t, err)
		require.Empty(t, selected)
	})

	t.Run("skips holdings with unparseable amounts", func(t *testing.T) {
		t.Parallel()
		holdings := []*apiv2.ActiveContract{mk("bad", "abc"), mk("negative", "-5"), mk("h2", "2")}
		selected, err := s.selectHoldingsForAmount(holdings, big.NewRat(2, 1), 100)
		require.NoError(t, err)
		require.Equal(t, []string{"h2"}, ids(selected))
	})
}

func TestSelectSmallestHoldings(t *testing.T) {
	t.Parallel()

	instrumentId := splice_api_token_holding_v1.InstrumentId{Admin: "tokenAdmin", Id: "TestToken"}
	s := &Server{logger: zerolog.Nop()}
	mk := func(id, amount string) *apiv2.ActiveContract {
		return newHoldingContract(id, "poolOwner", instrumentId, amount, nil)
	}

	t.Run("returns the smallest holdings up to the limit", func(t *testing.T) {
		t.Parallel()
		holdings := []*apiv2.ActiveContract{mk("h5", "5"), mk("h1", "1"), mk("h3", "3")}
		selected := s.selectSmallestHoldings(holdings, 2)
		require.Equal(t, []string{"h1", "h3"}, holdingContractIds(selected))
	})

	t.Run("returns all holdings when below the limit", func(t *testing.T) {
		t.Parallel()
		holdings := []*apiv2.ActiveContract{mk("h5", "5"), mk("h1", "1"), mk("h3", "3")}
		selected := s.selectSmallestHoldings(holdings, 100)
		require.Equal(t, []string{"h1", "h3", "h5"}, holdingContractIds(selected))
	})

	t.Run("skips holdings with unparseable amounts", func(t *testing.T) {
		t.Parallel()
		holdings := []*apiv2.ActiveContract{mk("bad", "abc"), mk("h1", "1")}
		selected := s.selectSmallestHoldings(holdings, 100)
		require.Equal(t, []string{"h1"}, holdingContractIds(selected))
	})
}

func TestTransferTargetAmount(t *testing.T) {
	t.Parallel()

	tenPow := func(n int64) *big.Int {
		return new(big.Int).Exp(big.NewInt(10), big.NewInt(n), nil)
	}

	// Matches the integration test cases (pool decimals 10):
	// 50_000_000_000 source smallest @ 10 source decimals -> 5 holding units,
	// 7_000_000_000_000_000_000 @ 18 source decimals -> 7 holding units.
	require.Equal(t, "5", transferTargetAmount(big.NewInt(50_000_000_000), 10, 10).RatString())
	require.Equal(t, "7", transferTargetAmount(new(big.Int).Mul(big.NewInt(7), tenPow(18)), 10, 18).RatString())

	// Pool decimals other than 10 scale the holding units (Daml note on LockReleaseTokenPoolV2.Decimals):
	// a pool assuming 8 remote decimals mints 0.01 holding units per remote 1.0, a pool assuming
	// 12 decimals mints 100.
	require.Equal(t, "1/100", transferTargetAmount(tenPow(8), 8, 8).RatString())
	require.Equal(t, "100", transferTargetAmount(tenPow(12), 12, 12).RatString())

	// The test pool is configured with 18 decimals: 100 smallest units -> 100/10^10 holding units.
	require.Equal(t, "1/100000000", transferTargetAmount(big.NewInt(100), 18, 18).RatString())

	// Scaling down truncates at the raw Numeric-0 granularity, exactly like the on-chain
	// conversion: 10^18+1 @ source 18, pool 10 consumes exactly 1 holding unit - a pool with
	// exactly sufficient liquidity must satisfy the selection.
	require.Equal(t, "1", transferTargetAmount(new(big.Int).Add(tenPow(18), big.NewInt(1)), 10, 18).RatString())
	require.Equal(t, "3/10", transferTargetAmount(new(big.Int).Mul(big.NewInt(3), tenPow(17)), 10, 18).RatString())
	// An amount that rounds down to zero local units aborts on-chain; the selection covers it
	// with nothing.
	require.Equal(t, "0", transferTargetAmount(big.NewInt(5), 10, 18).RatString())

	require.Nil(t, transferTargetAmount(nil, 10, 10))
	require.Nil(t, transferTargetAmount(big.NewInt(-1), 10, 10))
	require.Nil(t, transferTargetAmount(big.NewInt(0), 10, 10))
}

func TestMessageSourceDecimals(t *testing.T) {
	t.Parallel()

	uint256Bytes := func(v int64) []byte {
		return new(big.Int).SetInt64(v).FillBytes(make([]byte, 32))
	}

	sourceDecimals, ok := messageSourceDecimals(nil, 10)
	require.True(t, ok)
	require.Equal(t, int64(10), sourceDecimals)

	sourceDecimals, ok = messageSourceDecimals(uint256Bytes(18), 10)
	require.True(t, ok)
	require.Equal(t, int64(18), sourceDecimals)

	// Out of range (the on-chain decoder rejects these too): fall back to pool decimals.
	_, ok = messageSourceDecimals(uint256Bytes(300), 10)
	require.False(t, ok)

	sourceDecimals, ok = messageSourceDecimals(make([]byte, 32), 10)
	require.True(t, ok)
	require.Equal(t, int64(0), sourceDecimals)

	// Wrong byte length: the on-chain decoder requires exactly 32 bytes.
	_, ok = messageSourceDecimals([]byte{18}, 10)
	require.False(t, ok)
}

func holdingContractIds(holdings []*apiv2.ActiveContract) []string {
	out := make([]string, len(holdings))
	for i, h := range holdings {
		out[i] = h.GetCreatedEvent().GetContractId()
	}

	return out
}
