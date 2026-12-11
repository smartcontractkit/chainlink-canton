package tokenpool

import (
	"fmt"
	"math/big"
	"slices"
	"strings"

	apiv2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2"

	"github.com/smartcontractkit/chainlink-canton/eds/internal/store"
)

// holdingAmount pairs a holding contract with its parsed HoldingV1 amount (in the instrument's
// human decimals, e.g. "100.00" -> 100).
type holdingAmount struct {
	holding *apiv2.ActiveContract
	amount  *big.Rat
}

// parseHoldingAmount parses the amount of a holding's HoldingV1 interface view.
func parseHoldingAmount(holding *apiv2.ActiveContract) (*big.Rat, error) {
	holdingViews, err := store.GetHoldingViews(holding.GetCreatedEvent())
	if err != nil {
		return nil, err
	}
	if len(holdingViews) == 0 {
		return nil, fmt.Errorf("no HoldingV1 interface view")
	}
	amount, ok := new(big.Rat).SetString(strings.TrimSpace(string(holdingViews[0].Amount)))
	if !ok || amount.Sign() < 0 {
		return nil, fmt.Errorf("invalid holding amount %q", holdingViews[0].Amount)
	}

	return amount, nil
}

// parseHoldingAmounts parses every holding's amount, skipping (and logging) holdings that cannot
// be parsed - they can never be used as transfer inputs.
func (s *Server) parseHoldingAmounts(holdings []*apiv2.ActiveContract, context string) []holdingAmount {
	rows := make([]holdingAmount, 0, len(holdings))
	for _, holding := range holdings {
		amount, err := parseHoldingAmount(holding)
		if err != nil {
			s.logger.Warn().Str("context", context).Str("contractId", holding.GetCreatedEvent().GetContractId()).Err(err).Msg("failed to parse holding amount; excluding holding from selection")
			continue
		}
		rows = append(rows, holdingAmount{holding: holding, amount: amount})
	}

	return rows
}

// sortHoldingsByAmount sorts by amount, breaking ties by contract id for deterministic output.
func sortHoldingsByAmount(rows []holdingAmount, ascending bool) {
	slices.SortFunc(rows, func(a, b holdingAmount) int {
		c := a.amount.Cmp(b.amount)
		if c == 0 {
			c = strings.Compare(a.holding.GetCreatedEvent().GetContractId(), b.holding.GetCreatedEvent().GetContractId())
		}
		if ascending {
			return c
		}

		return -c
	})
}

func holdingContracts(rows []holdingAmount) []*apiv2.ActiveContract {
	out := make([]*apiv2.ActiveContract, len(rows))
	for i, row := range rows {
		out[i] = row.holding
	}

	return out
}

// selectSmallestHoldings returns the smallest holdings (ascending, deterministic), capped at
// maxHoldings when positive; maxHoldings <= 0 means unlimited. Used on the send path, where no
// amount needs to be covered but the response must stay bounded.
func (s *Server) selectSmallestHoldings(holdings []*apiv2.ActiveContract, maxHoldings int) []*apiv2.ActiveContract {
	rows := s.parseHoldingAmounts(holdings, "send")
	sortHoldingsByAmount(rows, true)
	if maxHoldings > 0 && len(rows) > maxHoldings {
		s.logger.Warn().Int("holdings", len(rows)).Int("maxHoldings", maxHoldings).Msg("token pool has more holdings than the configured maximum; returning only the smallest holdings")
		rows = rows[:maxHoldings]
	}

	return holdingContracts(rows)
}

// selectHoldingsForAmount picks a set of holdings whose amounts cover target (in the instrument's
// human decimals). It first accumulates the smallest holdings, minimizing the dust transferred out
// of the pool. Under a positive maxHoldings cap, when that needs more than maxHoldings inputs, it
// retries largest-first so the transfer is fulfilled with as few inputs as possible; if even the
// maxHoldings largest holdings do not cover target, it returns an error: the pool's liquidity is
// too fragmented (or too small) to fulfill the transfer within the input limit, which EDS cannot
// self-heal. maxHoldings <= 0 means unlimited: the smallest-first pass covers the target with no
// input cap, and an error means the pool's total liquidity is too small.
func (s *Server) selectHoldingsForAmount(holdings []*apiv2.ActiveContract, target *big.Rat, maxHoldings int) ([]*apiv2.ActiveContract, error) {
	if target == nil || target.Sign() <= 0 {
		return []*apiv2.ActiveContract{}, nil
	}

	rows := s.parseHoldingAmounts(holdings, "execute")

	// Smallest first, to minimize dust.
	sortHoldingsByAmount(rows, true)
	sum := new(big.Rat)
	picked := 0
	for _, row := range rows {
		sum.Add(sum, row.amount)
		picked++
		if sum.Cmp(target) >= 0 {
			if maxHoldings <= 0 || picked <= maxHoldings {
				return holdingContracts(rows[:picked]), nil
			}

			break
		}
	}

	// Unlimited: the smallest-first pass ran through the whole pool without covering the target,
	// so no subset can either.
	if maxHoldings <= 0 {
		return nil, fmt.Errorf("token pool holdings cannot fulfill the transfer amount %s (total available: %s across %d holdings); the pool's liquidity must be increased by the operator", target.RatString(), sum.RatString(), len(rows))
	}

	// The smallest holdings did not cover the target within the input limit: take the largest
	// holdings instead, fulfilling the transfer with as few inputs as possible.
	sortHoldingsByAmount(rows, false)
	sum = new(big.Rat)
	for i, row := range rows {
		if i >= maxHoldings {
			break
		}
		sum.Add(sum, row.amount)
		if sum.Cmp(target) >= 0 {
			return holdingContracts(rows[:i+1]), nil
		}
	}

	total := new(big.Rat)
	for _, row := range rows {
		total.Add(total, row.amount)
	}

	return nil, fmt.Errorf("token pool holdings cannot fulfill the transfer amount %s within the %d holding limit (total available: %s across %d holdings); the pool's liquidity must be consolidated or increased by the operator", target.RatString(), maxHoldings, total.RatString(), len(rows))
}

// transferTargetAmount converts the CCIP message amount (source smallest units) into the amount
// of holding units the on-chain release consumes from the pool, mirroring
// Uint256.calculateLocalAmountFromDecimalTextChecked: the pool scales the source amount by
// 10^(poolDecimals-sourceDecimals) - truncating any remainder when scaling down - and emits a raw
// Numeric-0 count, which the Token Standard interprets at CIP-56's fixed 10 decimals. The result
// matches the on-chain consumption exactly, so a pool with exactly sufficient liquidity still
// satisfies the selection.
func transferTargetAmount(amount *big.Int, poolDecimals, sourceDecimals int64) *big.Rat {
	if amount == nil || amount.Sign() <= 0 {
		return nil
	}
	// Raw Numeric-0 count the pool consumes: amount * 10^(pool-source). Exact when scaling up
	// or unchanged; truncated when scaling down, like the on-chain divideDecimalByPow10.
	localAmount := new(big.Int).Set(amount)
	if exp := poolDecimals - sourceDecimals; exp != 0 {
		pow := new(big.Int).Exp(big.NewInt(10), big.NewInt(absInt64(exp)), nil)
		if exp > 0 {
			localAmount.Mul(localAmount, pow)
		} else {
			localAmount.Quo(localAmount, pow) // integer division truncates
		}
	}
	// The Token Standard's Decimal is fixed at 10 decimals (CIP-56): raw counts are instrument
	// human units divided by 10^10.
	return new(big.Rat).SetFrac(localAmount, new(big.Int).Exp(big.NewInt(10), big.NewInt(10), nil))
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}

	return v
}

// messageSourceDecimals decodes the source pool decimals from the message's extra data, mirroring
// the pool's parseSourcePoolDecimals: the extra data carries the source decimals as a 32-byte
// big-endian uint256; when absent it defaults to the pool's own decimals. The second return value
// reports whether the extra data was well-formed (false means it was present but unusable and the
// pool decimals were used instead).
func messageSourceDecimals(extraData []byte, poolDecimals int64) (int64, bool) {
	if len(extraData) == 0 {
		return poolDecimals, true
	}
	if len(extraData) != 32 {
		return poolDecimals, false
	}
	decoded := new(big.Int).SetBytes(extraData)
	if !decoded.IsInt64() || decoded.Int64() < 0 || decoded.Int64() > 255 {
		return poolDecimals, false
	}

	return decoded.Int64(), true
}
