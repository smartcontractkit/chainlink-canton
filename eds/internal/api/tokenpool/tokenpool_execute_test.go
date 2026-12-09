package tokenpool

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"testing"

	apiv2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/smartcontractkit/chainlink-ccv/protocol"
	"github.com/smartcontractkit/go-daml/pkg/types"

	"github.com/smartcontractkit/chainlink-canton/contracts/v2"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/burnminttokenpool"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/ccipcodec"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/lockreleasetokenpool"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/chainlink/chainlinkapi"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/splice/splice_api_token_holding_v1"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/splice/splice_api_token_metadata_v1"
	oapiCommon "github.com/smartcontractkit/chainlink-canton/eds/api/common"
	oapiTokenPool "github.com/smartcontractkit/chainlink-canton/eds/api/tokenpool"
	"github.com/smartcontractkit/chainlink-canton/eds/config"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/mocks"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/testhelpers"
)

func TestServer_PostTokenPoolExecute_LockRelease(t *testing.T) {
	t.Parallel()

	tokenPoolAddress := contracts.NewRawInstanceAddress("lockReleasePool1", "poolOwner")
	outboundRL := contracts.NewRawInstanceAddress("outboundRL", "owner")
	inboundRL := contracts.NewRawInstanceAddress("inboundRL", "owner")
	inboundCustomRL := contracts.NewRawInstanceAddress("inboundCustomRL", "owner")
	inboundCCV1 := contracts.NewRawInstanceAddress("inboundCCV1", "owner")

	instrumentId := splice_api_token_holding_v1.InstrumentId{
		Admin: "tokenAdmin",
		Id:    "TestToken",
	}
	encodedInstrumentId := contracts.EncodeInstrumentID(instrumentId)

	lockReleaseTokenPool := lockreleasetokenpool.LockReleaseTokenPool{
		InstanceId:   types.TEXT(tokenPoolAddress.InstanceID()),
		PoolOwner:    types.PARTY(tokenPoolAddress.Owner()),
		CcipOwner:    "ccipOwner",
		InstrumentId: instrumentId,
		Decimals:     18,
		RemoteChainConfigs: map[types.NUMERIC]lockreleasetokenpool.RemoteChainConfig{
			"123": {
				FinalityConfig:     ccipcodec.FinalityConfig{WaitForFinality: new(types.UNIT)},
				InboundRateLimiter: inboundRL.Binding(),
				InboundCustomBlockConfirmationsRateLimiter: inboundCustomRL.Binding(),
				OutboundRateLimiter:                        outboundRL.Binding(),
				InboundCCVs:                                []chainlinkapi.RawInstanceAddress{inboundCCV1.Binding()},
			},
		},
		TokenTransferFeeConfigs: nil,
		PoolReceiveContext:      splice_api_token_metadata_v1.ChoiceContext{},
		TransferTimeout:         lockreleasetokenpool.TransferTimeout{Indefinite: new(types.UNIT)},
		Deps:                    lockreleasetokenpool.LockReleaseTokenPoolDeps{},
	}

	tokenPoolActiveContract := &apiv2.ActiveContract{CreatedEvent: &apiv2.CreatedEvent{
		ContractId: "lockReleaseContractId",
		TemplateId: &apiv2.Identifier{
			PackageId:  "package1",
			ModuleName: "CCIP.LockReleaseTokenPoolV2",
			EntityName: "LockReleaseTokenPool",
		},
		CreateArguments: bindings.MarshalTemplateToRecord(lockReleaseTokenPool),
	}}

	inboundRateLimiterContract := &apiv2.ActiveContract{CreatedEvent: &apiv2.CreatedEvent{
		ContractId: "inboundRateLimiterContractId",
		TemplateId: &apiv2.Identifier{
			PackageId:  "package2",
			ModuleName: "CCIP.RateLimiterV2",
			EntityName: "RateLimiter",
		},
	}}

	inboundCustomRateLimiterContract := &apiv2.ActiveContract{CreatedEvent: &apiv2.CreatedEvent{
		ContractId: "inboundCustomRateLimiterContractId",
		TemplateId: &apiv2.Identifier{
			PackageId:  "package2",
			ModuleName: "CCIP.RateLimiterV2",
			EntityName: "RateLimiter",
		},
	}}

	holdingContract := newHoldingContract("holdingContractId", types.PARTY(tokenPoolAddress.Owner()), instrumentId, "100", nil)

	cfg := config.TokenPoolAPIConfig{
		TokenPools: map[string]config.TokenPool{
			"LRPool": {
				Type:      config.TokenPoolTypeLockRelease,
				PoolOwner: tokenPoolAddress.Owner(),
				ContractIdentifier: config.ContractIdentifier{
					InstanceAddress: tokenPoolAddress.InstanceAddress(),
				},
			},
		},
	}

	// Create a valid encoded message with TokenTransfer and WaitForFinality
	validMessage := protocol.Message{
		SourceChainSelector: protocol.ChainSelector(123),
		DestChainSelector:   protocol.ChainSelector(456),
		Finality:            protocol.FinalityWaitForFinality,
		TokenTransfer: &protocol.TokenTransfer{
			Amount:                 big.NewInt(100),
			DestTokenAddress:       encodedInstrumentId[:],
			DestTokenAddressLength: 32,
		},
	}
	validEncodedMessageBytes, err := validMessage.Encode()
	require.NoError(t, err)
	validEncodedMessage := hex.EncodeToString(validEncodedMessageBytes)

	// Create a valid encoded message with CustomBlockConfirmations finality
	customFinalityMessage := protocol.Message{
		SourceChainSelector: protocol.ChainSelector(123),
		DestChainSelector:   protocol.ChainSelector(456),
		Finality:            5, // custom block confirmations
		TokenTransfer: &protocol.TokenTransfer{
			Amount:                 big.NewInt(100),
			DestTokenAddress:       encodedInstrumentId[:],
			DestTokenAddressLength: 32,
		},
	}
	customFinalityEncodedBytes, err := customFinalityMessage.Encode()
	require.NoError(t, err)
	customFinalityEncodedMessage := hex.EncodeToString(customFinalityEncodedBytes)

	// Create a message without token transfer
	noTokenMessage := protocol.Message{
		SourceChainSelector: protocol.ChainSelector(123),
		DestChainSelector:   protocol.ChainSelector(456),
	}
	noTokenEncodedBytes, err := noTokenMessage.Encode()
	require.NoError(t, err)
	noTokenEncodedMessage := hex.EncodeToString(noTokenEncodedBytes)

	setupWithCfg := func(t *testing.T, poolCfg config.TokenPoolAPIConfig) (*mocks.MockActiveContractStore, *mocks.MockInstrumentHoldingStore, oapiTokenPool.ClientWithResponsesInterface) {
		t.Helper()
		mockACS := mocks.NewMockActiveContractStore(t)
		mockACS.EXPECT().RegisterTemplates(mock.Anything).Maybe()
		mockIHS := mocks.NewMockInstrumentHoldingStore(t)
		mockIHS.EXPECT().RegisterParty(mock.Anything).Maybe()
		server, err := NewServer(t.Context(), zerolog.Nop(), mockACS, mockIHS, poolCfg)
		require.NoError(t, err)
		client := makeClient(t, server)

		return mockACS, mockIHS, client
	}
	setup := func(t *testing.T) (*mocks.MockActiveContractStore, *mocks.MockInstrumentHoldingStore, oapiTokenPool.ClientWithResponsesInterface) {
		t.Helper()

		return setupWithCfg(t, cfg)
	}

	t.Run("Success - WaitForFinality", func(t *testing.T) {
		t.Parallel()
		mockACS, mockIHS, client := setup(t)

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(inboundRateLimiterContract, true)
		mockIHS.EXPECT().GetHolding(types.PARTY(tokenPoolAddress.Owner()), instrumentId).Return([]*apiv2.ActiveContract{holdingContract}, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: validEncodedMessage,
		})
		require.NoError(t, err)
		require.Equalf(t, http.StatusOK, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		require.Equal(t, "lockReleaseContractId", resp.JSON200.ContractId)
		require.Equal(t, tokenPoolAddress.InstanceAddress().Hex(), resp.JSON200.InstanceAddress)
		require.Equal(t, tokenPoolAddress.String(), resp.JSON200.RawInstanceAddress)
		require.NotNil(t, resp.JSON200.ContextData)
		require.Len(t, resp.JSON200.RequiredCCVs, 1)
		// Disclosed contracts: holding + token pool + rate limiter
		require.ElementsMatch(t, []oapiCommon.DisclosedContract{
			{
				ContractId: "holdingContractId",
				TemplateId: "package3:Splice.Token:Holding",
			},
			{
				ContractId: "lockReleaseContractId",
				TemplateId: "package1:CCIP.LockReleaseTokenPoolV2:LockReleaseTokenPool",
			},
			{
				ContractId: "inboundRateLimiterContractId",
				TemplateId: "package2:CCIP.RateLimiterV2:RateLimiter",
			},
		}, resp.JSON200.DisclosedContracts)
	})

	t.Run("Success - CustomBlockConfirmations", func(t *testing.T) {
		t.Parallel()
		mockACS, mockIHS, client := setup(t)

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundCustomRL.InstanceAddress()).Return(inboundCustomRateLimiterContract, true)
		mockIHS.EXPECT().GetHolding(types.PARTY(tokenPoolAddress.Owner()), instrumentId).Return([]*apiv2.ActiveContract{holdingContract}, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: customFinalityEncodedMessage,
		})
		require.NoError(t, err)
		require.Equalf(t, http.StatusOK, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		require.Equal(t, "lockReleaseContractId", resp.JSON200.ContractId)
		require.Equal(t, tokenPoolAddress.InstanceAddress().Hex(), resp.JSON200.InstanceAddress)
		require.Equal(t, tokenPoolAddress.String(), resp.JSON200.RawInstanceAddress)
		require.NotNil(t, resp.JSON200.ContextData)
		// Disclosed contracts: holding + token pool + custom rate limiter
		require.ElementsMatch(t, []oapiCommon.DisclosedContract{
			{
				ContractId: "holdingContractId",
				TemplateId: "package3:Splice.Token:Holding",
			},
			{
				ContractId: "lockReleaseContractId",
				TemplateId: "package1:CCIP.LockReleaseTokenPoolV2:LockReleaseTokenPool",
			},
			{
				ContractId: "inboundCustomRateLimiterContractId",
				TemplateId: "package2:CCIP.RateLimiterV2:RateLimiter",
			},
		}, resp.JSON200.DisclosedContracts)
	})

	t.Run("Success - filters out locked holdings", func(t *testing.T) {
		t.Parallel()
		mockACS, mockIHS, client := setup(t)

		unlockedContract := newHoldingContract("unlockedContractId", types.PARTY(tokenPoolAddress.Owner()), instrumentId, "100", nil)
		lockedContract := newHoldingContract("lockedContractId", types.PARTY(tokenPoolAddress.Owner()), instrumentId, "100", &splice_api_token_holding_v1.Lock{
			Holders: []types.PARTY{types.PARTY(tokenPoolAddress.Owner())},
		})

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(inboundRateLimiterContract, true)
		mockIHS.EXPECT().GetHolding(types.PARTY(tokenPoolAddress.Owner()), instrumentId).Return([]*apiv2.ActiveContract{lockedContract, unlockedContract}, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: validEncodedMessage,
		})
		require.NoError(t, err)
		require.Equalf(t, http.StatusOK, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		// Disclosed contracts: only the unlocked holding + token pool + rate limiter.
		require.ElementsMatch(t, []oapiCommon.DisclosedContract{
			{
				ContractId: "unlockedContractId",
				TemplateId: "package3:Splice.Token:Holding",
			},
			{
				ContractId: "lockReleaseContractId",
				TemplateId: "package1:CCIP.LockReleaseTokenPoolV2:LockReleaseTokenPool",
			},
			{
				ContractId: "inboundRateLimiterContractId",
				TemplateId: "package2:CCIP.RateLimiterV2:RateLimiter",
			},
		}, resp.JSON200.DisclosedContracts)
		// The locked holding must not appear in the token-pool-holdings context either.
		require.Equal(t, []types.CONTRACT_ID{"unlockedContractId"}, tokenPoolHoldingsFromContextData(t, resp.JSON200.ContextData))
	})

	t.Run("Failure - all holdings locked", func(t *testing.T) {
		t.Parallel()
		mockACS, mockIHS, client := setup(t)

		lockedContract := newHoldingContract("lockedContractId", types.PARTY(tokenPoolAddress.Owner()), instrumentId, "100", &splice_api_token_holding_v1.Lock{
			Holders: []types.PARTY{types.PARTY(tokenPoolAddress.Owner())},
		})

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(inboundRateLimiterContract, true)
		mockIHS.EXPECT().GetHolding(types.PARTY(tokenPoolAddress.Owner()), instrumentId).Return([]*apiv2.ActiveContract{lockedContract}, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: validEncodedMessage,
		})
		require.NoError(t, err)
		// With every holding locked there is nothing spendable to fulfill the release with,
		// so the request fails fast instead of handing the pool inputs the token would reject.
		require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
	})

	t.Run("Success - filters out locked holdings", func(t *testing.T) {
		t.Parallel()
		mockACS, mockIHS, client := setup(t)

		unlockedContract := newHoldingContract("unlockedContractId", types.PARTY(tokenPoolAddress.Owner()), instrumentId, "100", nil)
		lockedContract := newHoldingContract("lockedContractId", types.PARTY(tokenPoolAddress.Owner()), instrumentId, "100", &splice_api_token_holding_v1.Lock{
			Holders: []types.PARTY{types.PARTY(tokenPoolAddress.Owner())},
		})

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(inboundRateLimiterContract, true)
		mockIHS.EXPECT().GetHolding(types.PARTY(tokenPoolAddress.Owner()), instrumentId).Return([]*apiv2.ActiveContract{lockedContract, unlockedContract}, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: validEncodedMessage,
		})
		require.NoError(t, err)
		require.Equalf(t, http.StatusOK, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		// Disclosed contracts: only the unlocked holding + token pool + rate limiter.
		require.ElementsMatch(t, []oapiCommon.DisclosedContract{
			{
				ContractId: "unlockedContractId",
				TemplateId: "package3:Splice.Token:Holding",
			},
			{
				ContractId: "lockReleaseContractId",
				TemplateId: "package1:CCIP.LockReleaseTokenPoolV2:LockReleaseTokenPool",
			},
			{
				ContractId: "inboundRateLimiterContractId",
				TemplateId: "package2:CCIP.RateLimiterV2:RateLimiter",
			},
		}, resp.JSON200.DisclosedContracts)
		// The locked holding must not appear in the token-pool-holdings context either.
		require.Equal(t, []types.CONTRACT_ID{"unlockedContractId"}, tokenPoolHoldingsFromContextData(t, resp.JSON200.ContextData))
	})

	t.Run("Failure - all holdings locked", func(t *testing.T) {
		t.Parallel()
		mockACS, mockIHS, client := setup(t)

		lockedContract := newHoldingContract("lockedContractId", types.PARTY(tokenPoolAddress.Owner()), instrumentId, "100", &splice_api_token_holding_v1.Lock{
			Holders: []types.PARTY{types.PARTY(tokenPoolAddress.Owner())},
		})

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(inboundRateLimiterContract, true)
		mockIHS.EXPECT().GetHolding(types.PARTY(tokenPoolAddress.Owner()), instrumentId).Return([]*apiv2.ActiveContract{lockedContract}, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: validEncodedMessage,
		})
		require.NoError(t, err)
		require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
	})

	t.Run("Success - RawInstanceAddress", func(t *testing.T) {
		t.Parallel()
		mockACS, mockIHS, client := setup(t)

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(inboundRateLimiterContract, true)
		mockIHS.EXPECT().GetHolding(types.PARTY(tokenPoolAddress.Owner()), instrumentId).Return([]*apiv2.ActiveContract{holdingContract}, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.String(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: validEncodedMessage,
		})
		require.NoError(t, err)
		require.Equalf(t, http.StatusOK, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		require.Equal(t, "lockReleaseContractId", resp.JSON200.ContractId)
		require.Equal(t, tokenPoolAddress.InstanceAddress().Hex(), resp.JSON200.InstanceAddress)
		require.Equal(t, tokenPoolAddress.String(), resp.JSON200.RawInstanceAddress)
		require.ElementsMatch(t, []oapiCommon.DisclosedContract{
			{
				ContractId: "holdingContractId",
				TemplateId: "package3:Splice.Token:Holding",
			},
			{
				ContractId: "lockReleaseContractId",
				TemplateId: "package1:CCIP.LockReleaseTokenPoolV2:LockReleaseTokenPool",
			},
			{
				ContractId: "inboundRateLimiterContractId",
				TemplateId: "package2:CCIP.RateLimiterV2:RateLimiter",
			},
		}, resp.JSON200.DisclosedContracts)
	})

	t.Run("Success - bounded selection covers the transfer amount", func(t *testing.T) {
		t.Parallel()
		mockACS, mockIHS, client := setup(t)

		// 150 holdings of 1 each; the message transfers 100 holding units (with the pool's 18
		// decimals assumed for the remote amount and no extra data, the on-chain release
		// consumes amount / 10^10 units), so only the 100 smallest holdings may be returned.
		holdings := make([]*apiv2.ActiveContract, 0, 150)
		for i := range 150 {
			holdings = append(holdings, newHoldingContract(fmt.Sprintf("holding-%04d", i), types.PARTY(tokenPoolAddress.Owner()), instrumentId, "1", nil))
		}

		message := protocol.Message{
			SourceChainSelector: protocol.ChainSelector(123),
			DestChainSelector:   protocol.ChainSelector(456),
			Finality:            protocol.FinalityWaitForFinality,
			TokenTransfer: &protocol.TokenTransfer{
				Amount:                 new(big.Int).Mul(big.NewInt(100), new(big.Int).Exp(big.NewInt(10), big.NewInt(10), nil)),
				DestTokenAddress:       encodedInstrumentId[:],
				DestTokenAddressLength: 32,
			},
		}
		messageBytes, err := message.Encode()
		require.NoError(t, err)

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(inboundRateLimiterContract, true)
		mockIHS.EXPECT().GetHolding(types.PARTY(tokenPoolAddress.Owner()), instrumentId).Return(holdings, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: hex.EncodeToString(messageBytes),
		})
		require.NoError(t, err)
		require.Equalf(t, http.StatusOK, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		// Exactly the bounded subset: 100 holdings + token pool + rate limiter.
		require.Len(t, resp.JSON200.DisclosedContracts, 102)
		holdingCids := tokenPoolHoldingsFromContextData(t, resp.JSON200.ContextData)
		require.Len(t, holdingCids, 100)
		require.Contains(t, holdingCids, types.CONTRACT_ID("holding-0000"))
		require.Contains(t, holdingCids, types.CONTRACT_ID("holding-0099"))
		require.NotContains(t, holdingCids, types.CONTRACT_ID("holding-0100"))
	})

	t.Run("Failure - holdings cannot cover the transfer amount within the limit", func(t *testing.T) {
		t.Parallel()
		cappedCfg := config.TokenPoolAPIConfig{
			TokenPools: map[string]config.TokenPool{
				"LRPool": {
					Type:      config.TokenPoolTypeLockRelease,
					PoolOwner: tokenPoolAddress.Owner(),
					ContractIdentifier: config.ContractIdentifier{
						InstanceAddress: tokenPoolAddress.InstanceAddress(),
					},
					MaxHoldings: 100,
				},
			},
		}
		mockACS, mockIHS, client := setupWithCfg(t, cappedCfg)

		// 150 holdings of 1 each cannot cover 150 holding units (message amount 150 * 10^10
		// at the pool's 18 decimals) within the 100-holding limit.
		holdings := make([]*apiv2.ActiveContract, 0, 150)
		for i := range 150 {
			holdings = append(holdings, newHoldingContract(fmt.Sprintf("holding-%04d", i), types.PARTY(tokenPoolAddress.Owner()), instrumentId, "1", nil))
		}

		message := protocol.Message{
			SourceChainSelector: protocol.ChainSelector(123),
			DestChainSelector:   protocol.ChainSelector(456),
			Finality:            protocol.FinalityWaitForFinality,
			TokenTransfer: &protocol.TokenTransfer{
				Amount:                 new(big.Int).Mul(big.NewInt(150), new(big.Int).Exp(big.NewInt(10), big.NewInt(10), nil)),
				DestTokenAddress:       encodedInstrumentId[:],
				DestTokenAddressLength: 32,
			},
		}
		messageBytes, err := message.Encode()
		require.NoError(t, err)

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(inboundRateLimiterContract, true)
		mockIHS.EXPECT().GetHolding(types.PARTY(tokenPoolAddress.Owner()), instrumentId).Return(holdings, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: hex.EncodeToString(messageBytes),
		})
		require.NoError(t, err)
		require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		require.Equal(t, "internal server error", resp.JSON500.Error)
	})

	t.Run("Failure - holdings cannot cover the transfer amount with unlimited holdings", func(t *testing.T) {
		t.Parallel()
		mockACS, mockIHS, client := setup(t)

		// 150 holdings of 1 each cannot cover 200 holding units (message amount 200 * 10^10 at
		// the pool's 18 decimals) even with no holding limit.
		holdings := make([]*apiv2.ActiveContract, 0, 150)
		for i := range 150 {
			holdings = append(holdings, newHoldingContract(fmt.Sprintf("holding-%04d", i), types.PARTY(tokenPoolAddress.Owner()), instrumentId, "1", nil))
		}

		message := protocol.Message{
			SourceChainSelector: protocol.ChainSelector(123),
			DestChainSelector:   protocol.ChainSelector(456),
			Finality:            protocol.FinalityWaitForFinality,
			TokenTransfer: &protocol.TokenTransfer{
				Amount:                 new(big.Int).Mul(big.NewInt(200), new(big.Int).Exp(big.NewInt(10), big.NewInt(10), nil)),
				DestTokenAddress:       encodedInstrumentId[:],
				DestTokenAddressLength: 32,
			},
		}
		messageBytes, err := message.Encode()
		require.NoError(t, err)

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(inboundRateLimiterContract, true)
		mockIHS.EXPECT().GetHolding(types.PARTY(tokenPoolAddress.Owner()), instrumentId).Return(holdings, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: hex.EncodeToString(messageBytes),
		})
		require.NoError(t, err)
		require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		require.Equal(t, "internal server error", resp.JSON500.Error)
	})

	t.Run("Failure cases", func(t *testing.T) {
		t.Parallel()

		t.Run("Invalid request", func(t *testing.T) {
			t.Parallel()
			_, _, client := setup(t)

			resp, err := client.PostTokenPoolExecuteWithBodyWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), "application/json", testhelpers.MakeOversizedRequest(RequestSizeLimit))
			require.NoError(t, err)
			require.Equalf(t, http.StatusBadRequest, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		})

		t.Run("Oversized request", func(t *testing.T) {
			t.Parallel()
			_, _, client := setup(t)

			resp, err := client.PostTokenPoolExecuteWithBodyWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), "application/json", testhelpers.MakeOversizedRequest(RequestSizeLimit+1))
			require.NoError(t, err)
			require.Equalf(t, http.StatusRequestEntityTooLarge, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
			require.Contains(t, string(resp.Body), "request body too large")
		})

		t.Run("Invalid address", func(t *testing.T) {
			t.Parallel()
			_, _, client := setup(t)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), "invalidAddress", oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: validEncodedMessage,
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusBadRequest, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		})

		t.Run("Unknown address", func(t *testing.T) {
			t.Parallel()
			_, _, client := setup(t)

			unknownAddress := contracts.NewRawInstanceAddress("unknown", "owner")
			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), unknownAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: validEncodedMessage,
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusNotFound, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
			require.Contains(t, string(resp.Body), "token pool address not found")
		})

		t.Run("Token pool not found in store", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(nil, false)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: validEncodedMessage,
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		})

		t.Run("Invalid message hex", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: "invalidhex",
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusBadRequest, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
			require.Contains(t, string(resp.Body), "invalid encoded message")
		})

		t.Run("Invalid message encoding", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: "0x1234",
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusBadRequest, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
			require.Contains(t, string(resp.Body), "invalid encoded message")
		})

		t.Run("No token transfer in message", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: noTokenEncodedMessage,
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusBadRequest, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
			require.Contains(t, string(resp.Body), "message does not contain a token transfer")
		})
		t.Run("Wrong token in message", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)

			instrumentId := contracts.EncodeInstrumentID(splice_api_token_holding_v1.InstrumentId{
				Admin: "wrongAdmin",
				Id:    "WrongID",
			})
			unsupportedMessage := protocol.Message{
				SourceChainSelector: protocol.ChainSelector(999),
				DestChainSelector:   protocol.ChainSelector(456),
				TokenTransfer: &protocol.TokenTransfer{
					Amount:                 big.NewInt(100),
					DestTokenAddress:       instrumentId[:],
					DestTokenAddressLength: 32,
				},
			}
			unsupportedBytes, err := unsupportedMessage.Encode()
			require.NoError(t, err)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: hex.EncodeToString(unsupportedBytes),
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusBadRequest, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
			require.Contains(t, string(resp.Body), "wrong pool for Message.TokenTransfer")
		})
		t.Run("Unsupported source chain selector", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)

			// Source chain selector 999 is not configured
			unsupportedMessage := protocol.Message{
				SourceChainSelector: protocol.ChainSelector(999),
				DestChainSelector:   protocol.ChainSelector(456),
				TokenTransfer: &protocol.TokenTransfer{
					Amount:                 big.NewInt(100),
					DestTokenAddress:       encodedInstrumentId[:],
					DestTokenAddressLength: 32,
				},
			}
			unsupportedBytes, err := unsupportedMessage.Encode()
			require.NoError(t, err)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: hex.EncodeToString(unsupportedBytes),
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusBadRequest, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
			require.Contains(t, string(resp.Body), "unsupported source chain selector")
		})

		t.Run("Inbound rate limiter not found (WaitForFinality)", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
			mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(nil, false)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: validEncodedMessage,
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		})

		t.Run("Inbound custom rate limiter not found (CustomBlockConfirmations)", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
			mockACS.EXPECT().Get(inboundCustomRL.InstanceAddress()).Return(nil, false)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: customFinalityEncodedMessage,
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		})

		t.Run("Holdings not found", func(t *testing.T) {
			t.Parallel()
			mockACS, mockIHS, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
			mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(inboundRateLimiterContract, true)
			mockIHS.EXPECT().GetHolding(types.PARTY(tokenPoolAddress.Owner()), instrumentId).Return(nil, false)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: validEncodedMessage,
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		})

		t.Run("Token pool not returned from store (nil create arguments)", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(&apiv2.ActiveContract{CreatedEvent: &apiv2.CreatedEvent{
				ContractId:      "lockReleaseContractId",
				CreateArguments: nil,
			}}, true)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: validEncodedMessage,
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		})
	})
}

func TestServer_PostTokenPoolExecute_BurnMint(t *testing.T) {
	t.Parallel()

	tokenPoolAddress := contracts.NewRawInstanceAddress("burnMintPool1", "poolOwner")
	outboundRL := contracts.NewRawInstanceAddress("outboundRL", "owner")
	inboundRL := contracts.NewRawInstanceAddress("inboundRL", "owner")
	inboundCustomRL := contracts.NewRawInstanceAddress("inboundCustomRL", "owner")
	inboundCCV1 := contracts.NewRawInstanceAddress("inboundCCV1", "owner")

	instrumentId := splice_api_token_holding_v1.InstrumentId{
		Admin: "tokenAdmin",
		Id:    "TestToken",
	}
	encodedInstrumentId := contracts.EncodeInstrumentID(instrumentId)

	burnMintPool := burnminttokenpool.BurnMintTokenPool{
		InstanceId:   types.TEXT(tokenPoolAddress.InstanceID()),
		PoolOwner:    types.PARTY(tokenPoolAddress.Owner()),
		CcipOwner:    "ccipOwner",
		InstrumentId: instrumentId,
		Decimals:     18,
		RemoteChainConfigs: map[types.NUMERIC]burnminttokenpool.RemoteChainConfig{
			"123": {
				FinalityConfig:     ccipcodec.FinalityConfig{WaitForFinality: new(types.UNIT)},
				InboundRateLimiter: inboundRL.Binding(),
				InboundCustomBlockConfirmationsRateLimiter: inboundCustomRL.Binding(),
				OutboundRateLimiter:                        outboundRL.Binding(),
				InboundCCVs:                                []chainlinkapi.RawInstanceAddress{inboundCCV1.Binding()},
			},
		},
		TransferTimeout: burnminttokenpool.TransferTimeout{Indefinite: new(types.UNIT)},
	}

	tokenPoolActiveContract := &apiv2.ActiveContract{CreatedEvent: &apiv2.CreatedEvent{
		ContractId: "burnMintContractId",
		TemplateId: &apiv2.Identifier{
			PackageId:  "package1",
			ModuleName: "CCIP.BurnMintTokenPoolV2",
			EntityName: "BurnMintTokenPool",
		},
		CreateArguments: bindings.MarshalTemplateToRecord(burnMintPool),
	}}

	inboundRateLimiterContract := &apiv2.ActiveContract{CreatedEvent: &apiv2.CreatedEvent{
		ContractId: "inboundRateLimiterContractId",
		TemplateId: &apiv2.Identifier{
			PackageId:  "package2",
			ModuleName: "CCIP.RateLimiterV2",
			EntityName: "RateLimiter",
		},
	}}

	inboundCustomRateLimiterContract := &apiv2.ActiveContract{CreatedEvent: &apiv2.CreatedEvent{
		ContractId: "inboundCustomRateLimiterContractId",
		TemplateId: &apiv2.Identifier{
			PackageId:  "package2",
			ModuleName: "CCIP.RateLimiterV2",
			EntityName: "RateLimiter",
		},
	}}

	cfg := config.TokenPoolAPIConfig{
		TokenPools: map[string]config.TokenPool{
			"BMPool": {
				Type:      config.TokenPoolTypeBurnMint,
				PoolOwner: tokenPoolAddress.Owner(),
				ContractIdentifier: config.ContractIdentifier{
					InstanceAddress: tokenPoolAddress.InstanceAddress(),
				},
			},
		},
	}

	// Create a valid encoded message with TokenTransfer and WaitForFinality
	validMessage := protocol.Message{
		SourceChainSelector: protocol.ChainSelector(123),
		DestChainSelector:   protocol.ChainSelector(456),
		Finality:            protocol.FinalityWaitForFinality,
		TokenTransfer: &protocol.TokenTransfer{
			Amount:                 big.NewInt(100),
			DestTokenAddress:       encodedInstrumentId[:],
			DestTokenAddressLength: 32,
		},
	}
	validEncodedMessageBytes, err := validMessage.Encode()
	require.NoError(t, err)
	validEncodedMessage := hex.EncodeToString(validEncodedMessageBytes)

	// Custom block confirmations finality
	customFinalityMessage := protocol.Message{
		SourceChainSelector: protocol.ChainSelector(123),
		DestChainSelector:   protocol.ChainSelector(456),
		Finality:            5,
		TokenTransfer: &protocol.TokenTransfer{
			Amount:                 big.NewInt(100),
			DestTokenAddress:       encodedInstrumentId[:],
			DestTokenAddressLength: 32,
		},
	}
	customFinalityEncodedBytes, err := customFinalityMessage.Encode()
	require.NoError(t, err)
	customFinalityEncodedMessage := hex.EncodeToString(customFinalityEncodedBytes)

	setup := func(t *testing.T) (*mocks.MockActiveContractStore, *mocks.MockInstrumentHoldingStore, oapiTokenPool.ClientWithResponsesInterface) {
		t.Helper()
		mockACS := mocks.NewMockActiveContractStore(t)
		mockACS.EXPECT().RegisterTemplates(mock.Anything).Maybe()
		mockIHS := mocks.NewMockInstrumentHoldingStore(t)
		mockIHS.EXPECT().RegisterParty(mock.Anything).Maybe()
		server, err := NewServer(t.Context(), zerolog.Nop(), mockACS, mockIHS, cfg)
		require.NoError(t, err)
		client := makeClient(t, server)

		return mockACS, mockIHS, client
	}

	t.Run("Success - WaitForFinality", func(t *testing.T) {
		t.Parallel()
		mockACS, _, client := setup(t)

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(inboundRateLimiterContract, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: validEncodedMessage,
		})
		require.NoError(t, err)
		require.Equalf(t, http.StatusOK, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		require.Equal(t, "burnMintContractId", resp.JSON200.ContractId)
		require.Equal(t, tokenPoolAddress.InstanceAddress().Hex(), resp.JSON200.InstanceAddress)
		require.Equal(t, tokenPoolAddress.String(), resp.JSON200.RawInstanceAddress)
		require.NotNil(t, resp.JSON200.ContextData)
		require.Len(t, resp.JSON200.RequiredCCVs, 1)
		// Disclosed contracts: token pool + rate limiter
		require.ElementsMatch(t, []oapiCommon.DisclosedContract{
			{
				ContractId: "burnMintContractId",
				TemplateId: "package1:CCIP.BurnMintTokenPoolV2:BurnMintTokenPool",
			},
			{
				ContractId: "inboundRateLimiterContractId",
				TemplateId: "package2:CCIP.RateLimiterV2:RateLimiter",
			},
		}, resp.JSON200.DisclosedContracts)
	})

	t.Run("Success - CustomBlockConfirmations", func(t *testing.T) {
		t.Parallel()
		mockACS, _, client := setup(t)

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundCustomRL.InstanceAddress()).Return(inboundCustomRateLimiterContract, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: customFinalityEncodedMessage,
		})
		require.NoError(t, err)
		require.Equalf(t, http.StatusOK, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		require.Equal(t, "burnMintContractId", resp.JSON200.ContractId)
		require.Equal(t, tokenPoolAddress.InstanceAddress().Hex(), resp.JSON200.InstanceAddress)
		require.Equal(t, tokenPoolAddress.String(), resp.JSON200.RawInstanceAddress)
		require.NotNil(t, resp.JSON200.ContextData)
		require.ElementsMatch(t, []oapiCommon.DisclosedContract{
			{
				ContractId: "burnMintContractId",
				TemplateId: "package1:CCIP.BurnMintTokenPoolV2:BurnMintTokenPool",
			},
			{
				ContractId: "inboundCustomRateLimiterContractId",
				TemplateId: "package2:CCIP.RateLimiterV2:RateLimiter",
			},
		}, resp.JSON200.DisclosedContracts)
	})

	t.Run("Success - RawInstanceAddress", func(t *testing.T) {
		t.Parallel()
		mockACS, _, client := setup(t)

		mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
		mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(inboundRateLimiterContract, true)

		resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.String(), oapiTokenPool.TokenPoolExecuteRequest{
			EncodedMessage: validEncodedMessage,
		})
		require.NoError(t, err)
		require.Equalf(t, http.StatusOK, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		require.Equal(t, "burnMintContractId", resp.JSON200.ContractId)
		require.ElementsMatch(t, []oapiCommon.DisclosedContract{
			{
				ContractId: "burnMintContractId",
				TemplateId: "package1:CCIP.BurnMintTokenPoolV2:BurnMintTokenPool",
			},
			{
				ContractId: "inboundRateLimiterContractId",
				TemplateId: "package2:CCIP.RateLimiterV2:RateLimiter",
			},
		}, resp.JSON200.DisclosedContracts)
	})

	t.Run("Failure cases", func(t *testing.T) {
		t.Parallel()

		t.Run("Wrong token in message", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)

			instrumentId := contracts.EncodeInstrumentID(splice_api_token_holding_v1.InstrumentId{
				Admin: "wrongAdmin",
				Id:    "WrongID",
			})
			unsupportedMessage := protocol.Message{
				SourceChainSelector: protocol.ChainSelector(999),
				DestChainSelector:   protocol.ChainSelector(456),
				TokenTransfer: &protocol.TokenTransfer{
					Amount:                 big.NewInt(100),
					DestTokenAddress:       instrumentId[:],
					DestTokenAddressLength: 32,
				},
			}
			unsupportedBytes, err := unsupportedMessage.Encode()
			require.NoError(t, err)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: hex.EncodeToString(unsupportedBytes),
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusBadRequest, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
			require.Contains(t, string(resp.Body), "wrong pool for Message.TokenTransfer")
		})
		t.Run("Unsupported source chain selector", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)

			unsupportedMessage := protocol.Message{
				SourceChainSelector: protocol.ChainSelector(999),
				DestChainSelector:   protocol.ChainSelector(456),
				TokenTransfer: &protocol.TokenTransfer{
					Amount:                 big.NewInt(100),
					DestTokenAddress:       encodedInstrumentId[:],
					DestTokenAddressLength: 32,
				},
			}
			unsupportedBytes, err := unsupportedMessage.Encode()
			require.NoError(t, err)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: hex.EncodeToString(unsupportedBytes),
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusBadRequest, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
			require.Contains(t, string(resp.Body), "unsupported source chain selector")
		})

		t.Run("Inbound rate limiter not found (WaitForFinality)", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
			mockACS.EXPECT().Get(inboundRL.InstanceAddress()).Return(nil, false)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: validEncodedMessage,
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		})

		t.Run("Inbound custom rate limiter not found (CustomBlockConfirmations)", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(tokenPoolActiveContract, true)
			mockACS.EXPECT().Get(inboundCustomRL.InstanceAddress()).Return(nil, false)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: customFinalityEncodedMessage,
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		})

		t.Run("Token pool not returned from store (nil create arguments)", func(t *testing.T) {
			t.Parallel()
			mockACS, _, client := setup(t)

			mockACS.EXPECT().Get(tokenPoolAddress.InstanceAddress()).Return(&apiv2.ActiveContract{CreatedEvent: &apiv2.CreatedEvent{
				ContractId:      "burnMintContractId",
				CreateArguments: nil,
			}}, true)

			resp, err := client.PostTokenPoolExecuteWithResponse(t.Context(), tokenPoolAddress.InstanceAddress().Hex(), oapiTokenPool.TokenPoolExecuteRequest{
				EncodedMessage: validEncodedMessage,
			})
			require.NoError(t, err)
			require.Equalf(t, http.StatusInternalServerError, resp.StatusCode(), "unexpected response code, response: %s", string(resp.Body))
		})
	})
}
