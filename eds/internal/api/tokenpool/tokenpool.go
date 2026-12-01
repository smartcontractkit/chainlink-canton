package tokenpool

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	apiv2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"

	"github.com/smartcontractkit/chainlink-ccv/protocol"
	"github.com/smartcontractkit/go-daml/pkg/types"

	"github.com/smartcontractkit/chainlink-canton/contracts/v2"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/burnminttokenpool"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/core"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/lockreleasetokenpool"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/ratelimiter"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/splice/splice_api_token_holding_v1"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/splice/splice_api_token_metadata_v1"
	oapiCommon "github.com/smartcontractkit/chainlink-canton/eds/api/common"
	oapiTokenPool "github.com/smartcontractkit/chainlink-canton/eds/api/tokenpool"
	"github.com/smartcontractkit/chainlink-canton/eds/config"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/converters"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/global"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/tokenpool/factory"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/store"
)

type ContractConfig struct {
	Type  config.TokenPoolType
	Owner types.PARTY
	// maxHoldings caps the number of holdings returned per response; <= 0 means
	// config.DefaultTokenPoolMaxHoldings.
	maxHoldings       int
	disclosureFactory factory.DisclosureFactory
	preapproval       preapprovalFactory
}

// maxHoldingsOrDefault resolves the configured holdings cap, falling back to the default when
// unset.
func (cfg ContractConfig) maxHoldingsOrDefault() int {
	if cfg.maxHoldings > 0 {
		return cfg.maxHoldings
	}

	return config.DefaultTokenPoolMaxHoldings
}

type Server struct {
	logger                 zerolog.Logger
	activeContractStore    store.ActiveContractStoreInterface
	instrumentHoldingStore store.InstrumentHoldingStoreInterface
	// factoryOpts are applied to every disclosure factory this server creates.
	factoryOpts []factory.Option

	mux             sync.RWMutex
	contractConfigs map[contracts.InstanceAddress]ContractConfig
}

var _ oapiTokenPool.ServerInterface = &Server{}

func NewServer(
	ctx context.Context,
	logger zerolog.Logger,
	activeContractStore store.ActiveContractStoreInterface,
	instrumentHoldingStore store.InstrumentHoldingStoreInterface,
	cfg config.TokenPoolAPIConfig,
	factoryOpts ...factory.Option,
) (*Server, error) {
	s := &Server{
		logger:                 logger.With().Str("component", "TokenPoolAPI").Logger(),
		activeContractStore:    activeContractStore,
		instrumentHoldingStore: instrumentHoldingStore,
		factoryOpts:            factoryOpts,
		contractConfigs:        make(map[contracts.InstanceAddress]ContractConfig),
	}
	for _, tokenPool := range cfg.TokenPools {
		contractConfig := ContractConfig{
			Type:        tokenPool.Type,
			Owner:       types.PARTY(tokenPool.PoolOwner),
			maxHoldings: tokenPool.MaxHoldings,
		}
		s.activeContractStore.RegisterTemplates(store.RegisteredTemplate{
			TemplateID: contracts.TemplateIDFromBinding(ratelimiter.RateLimiter{}),
			PartyID:    tokenPool.PartyID,
		})
		s.instrumentHoldingStore.RegisterParty(tokenPool.PoolOwner)
		s.activeContractStore.RegisterTemplates(store.RegisteredTemplate{
			TemplateID: contracts.TemplateIDFromBinding(core.TokenConfig{}),
			PartyID:    tokenPool.PartyID,
		})
		switch tokenPool.Type {
		case config.TokenPoolTypeLockRelease:
			s.activeContractStore.RegisterTemplates(store.RegisteredTemplate{
				TemplateID: contracts.TemplateIDFromBinding(lockreleasetokenpool.LockReleaseTokenPool{}),
				PartyID:    tokenPool.PartyID,
			})
			// If the TransferFactory is configured, this will make this API automatically retrieve the necessary
			// ContractIds, Context, and disclosures from the instrument's TransferFactory.
			// If not enabled, users will have to get these information from the TransferFactory API themselves.
			if tokenPool.Factory != nil {
				disclosureFactory, err := factory.NewTransferFactory(ctx, types.PARTY(tokenPool.PoolOwner), activeContractStore, *tokenPool.Factory, s.factoryOpts...)
				if err != nil {
					return nil, fmt.Errorf("failed to get transfer factory for token pool with address %s: %w", tokenPool.InstanceAddress, err)
				}
				contractConfig.disclosureFactory = disclosureFactory
			}
		case config.TokenPoolTypeBurnMint:
			s.activeContractStore.RegisterTemplates(store.RegisteredTemplate{
				TemplateID: contracts.TemplateIDFromBinding(burnminttokenpool.BurnMintTokenPool{}),
				PartyID:    tokenPool.PartyID,
			})
			if tokenPool.Factory != nil {
				disclosureFactory, err := factory.NewBurnMintFactory(ctx, types.PARTY(tokenPool.PoolOwner), activeContractStore, *tokenPool.Factory, s.factoryOpts...)
				if err != nil {
					return nil, fmt.Errorf("failed to get burn mint factory for token pool with address %s: %w", tokenPool.InstanceAddress, err)
				}
				contractConfig.disclosureFactory = disclosureFactory
			}
		default:
			return nil, fmt.Errorf("unsupported token pool type: %s", tokenPool.Type)
		}

		// If the TransferPreapproval is configured, this will make the API keep track of and return the given pre-approval
		if tokenPool.TransferPreapproval != nil {
			preapprovalFactoryFunc, err := getPreapprovalFactory(activeContractStore, tokenPool.TransferPreapproval.ContextKey, contractConfig.Owner, *tokenPool.TransferPreapproval)
			if err != nil {
				return nil, fmt.Errorf("failed to get preapproval factory for token pool with address %s: %w", tokenPool.InstanceAddress, err)
			}
			contractConfig.preapproval = preapprovalFactoryFunc
		}

		s.contractConfigs[tokenPool.InstanceAddress] = contractConfig
	}

	return s, nil
}

func (s *Server) PostTokenPoolSend(c *gin.Context, address string) {
	var req oapiTokenPool.TokenPoolSendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, oapiCommon.ErrorResponse{Error: "request body too large"})
			return
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: err.Error()})

		return
	}
	instanceAddress, err := converters.ResolveAddress(address)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: err.Error()})
		return
	}
	s.mux.RLock()
	cfg, ok := s.contractConfigs[instanceAddress]
	s.mux.RUnlock()
	if !ok {
		c.AbortWithStatusJSON(http.StatusNotFound, oapiCommon.ErrorResponse{Error: "token pool address not found"})
		return
	}
	activeTokenPoolContract, ok := s.activeContractStore.Get(instanceAddress)
	if !ok {
		s.logger.Error().Stringer("address", instanceAddress).Msg("active token pool contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	destinationChainSelector, err := strconv.ParseUint(req.Message.DestinationChainSelector, 10, 64)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "invalid destination chain selector"})
		return
	}
	if req.Message.TokenTransfer == nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "message does not contain a token transfer"})
		return
	}

	switch cfg.Type {
	case config.TokenPoolTypeLockRelease:
		s.lockReleaseTokenPoolSend(c, cfg, instanceAddress, activeTokenPoolContract, destinationChainSelector, req.Message)
		return
	case config.TokenPoolTypeBurnMint:
		s.burnMintTokenPoolSend(c, cfg, instanceAddress, activeTokenPoolContract, destinationChainSelector, req.Message)
		return
	default:
		s.logger.Error().Stringer("address", instanceAddress).Msgf("unknown token pool type: %s", cfg.Type)
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}
}

func (s *Server) lockReleaseTokenPoolSend(
	c *gin.Context,
	cfg ContractConfig,
	instanceAddress contracts.InstanceAddress,
	activeTokenPoolContract *apiv2.ActiveContract,
	destinationChainSelector uint64,
	message oapiCommon.Message,
) {
	lockReleaseTokenPool, err := ParseLockReleaseTokenPool(activeTokenPoolContract.CreatedEvent)
	if err != nil {
		s.logger.Err(err).Stringer("address", instanceAddress).Msg("failed to parse lock release token pool contract")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	// Validate that the message's token is for this pool
	if message.TokenTransfer.Token.Id != string(lockReleaseTokenPool.InstrumentId.Id) || message.TokenTransfer.Token.Admin != string(lockReleaseTokenPool.InstrumentId.Admin) {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "wrong pool for Message.TokenTransfer"})
		return
	}

	remoteChainConfig, ok := lockReleaseTokenPool.RemoteChainConfigs[destinationChainSelector]
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("unsupported destination chain selector: %v", destinationChainSelector)})
		return
	}

	rateLimiter, ok := s.activeContractStore.Get(remoteChainConfig.OutboundRateLimiter)
	if !ok {
		s.logger.Error().Uint64("destinationChainSelector", destinationChainSelector).Stringer("poolAddress", instanceAddress).Stringer("rateLimiterAddress", remoteChainConfig.OutboundRateLimiter).Msg("outbound active rate limiter not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	requiredCCVs := make([]oapiCommon.RawOrHashedAddress, len(remoteChainConfig.OutboundCCVs))
	for i, v := range remoteChainConfig.OutboundCCVs {
		requiredCCVs[i] = converters.RawInstanceAddressAsRawOrHashedAddress(v)
	}

	// Add Token Pool holdings to choiceContext - not currently used by the Token Pool, but may be required in the future
	holdings, ok := s.instrumentHoldingStore.GetHolding(cfg.Owner, lockReleaseTokenPool.InstrumentId)
	if !ok {
		// If the LnR Token Pool hasn't been seeded with liquidity it might not have any holdings during the first send.
		// Logging as a warning but otherwise continuing - this should not happen during normal operation.
		s.logger.Warn().Str("owner", string(cfg.Owner)).Any("instrumentId", lockReleaseTokenPool.InstrumentId).Msg("no holdings found for lock release token pool during send")
	}
	holdings = s.filterLockedHoldings(holdings)
	holdings = s.selectSmallestHoldings(holdings, cfg.maxHoldingsOrDefault())
	tokenPoolHoldings := make([]splice_api_token_metadata_v1.AnyValue, len(holdings))
	disclosedHoldings := make([]oapiCommon.DisclosedContract, len(holdings))
	for i, holding := range holdings {
		tokenPoolHoldings[i] = splice_api_token_metadata_v1.AnyValue{AVContractId: new(types.CONTRACT_ID(holding.GetCreatedEvent().GetContractId()))}
		disclosedHoldings[i] = converters.ActiveContractToDisclosedContract(holding)
	}

	// The ChoiceContext that will be passed to the Token Pool
	choiceContext := splice_api_token_metadata_v1.ChoiceContext{Values: map[string]splice_api_token_metadata_v1.AnyValue{
		string(ratelimiter.RateLimiterContextKey):                {AVContractId: new(types.CONTRACT_ID(rateLimiter.GetCreatedEvent().GetContractId()))},
		string(lockreleasetokenpool.TokenPoolHoldingsContextKey): {AVList: new(tokenPoolHoldings)},
	}}

	// The ChoiceContext that will be passed to the TransferFactory by the Token Pool
	transferFactoryContext := splice_api_token_metadata_v1.ChoiceContext{
		Values: make(map[string]splice_api_token_metadata_v1.AnyValue),
	}
	var factoryDisclosures []oapiCommon.DisclosedContract
	// Get ExtraArgs and TransferFactory from Token Standard API (if enabled).
	// The pool's poolReceiveMetadata rides along so the token-standard backend
	// returns the context matching the transfer mode (a named receiver label
	// yields the two-step context, "" the direct/preapproved one).
	if cfg.disclosureFactory != nil {
		transferFactory, transferContext, disclosedFactoryContracts, err := cfg.disclosureFactory.GetSendDisclosures(c, message, lockReleaseTokenPool.PoolReceiveMetadata.Values)
		if err != nil {
			s.logger.Error().Err(err).Msg("transfer factory returned an error")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}
		choiceContext.Values[string(lockreleasetokenpool.TransferFactoryContextKey)] = splice_api_token_metadata_v1.AnyValue{
			AVContractId: new(transferFactory),
		}
		transferFactoryContext.Values = transferContext.Values
		factoryDisclosures = append(factoryDisclosures, disclosedFactoryContracts...)
	}

	// Get TransferPreapproval (if enabled)
	if cfg.preapproval != nil {
		contextKey, activeTransferPreapproval, err := cfg.preapproval(c)
		if err != nil {
			s.logger.Err(err).Msg("failed to get transfer preapproval")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}

		transferFactoryContext.Values[contextKey] = splice_api_token_metadata_v1.AnyValue{
			AVContractId: new(types.CONTRACT_ID(activeTransferPreapproval.GetCreatedEvent().GetContractId())),
		}
		factoryDisclosures = append(factoryDisclosures, converters.ActiveContractToDisclosedContract(activeTransferPreapproval))
	}

	// If the TransferFactory context contains any values, set it as part of the choiceContext
	if len(transferFactoryContext.Values) > 0 {
		choiceContext.Values[string(lockreleasetokenpool.TransferFactoryExtraArgsContextValuesContextKey)] = splice_api_token_metadata_v1.AnyValue{
			AVMap: new(transferFactoryContext.Values),
		}
	}

	contextData, err := converters.SerializeChoiceContext(choiceContext)
	if err != nil {
		s.logger.Err(err).Msg("failed to serialize CCIP context")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	resp := &oapiTokenPool.TokenPoolSendResponse{
		ContractId:         activeTokenPoolContract.GetCreatedEvent().GetContractId(),
		InstanceAddress:    lockReleaseTokenPool.Address.InstanceAddress().Hex(),
		RawInstanceAddress: lockReleaseTokenPool.Address.String(),
		RequiredCCVs:       requiredCCVs,
		ContextData:        contextData,
		DisclosedContracts: slices.Concat(
			disclosedHoldings,
			factoryDisclosures,
			[]oapiCommon.DisclosedContract{
				converters.ActiveContractToDisclosedContract(activeTokenPoolContract),
				converters.ActiveContractToDisclosedContract(rateLimiter),
			},
		),
	}

	c.JSON(http.StatusOK, resp)
}

func (s *Server) burnMintTokenPoolSend(
	c *gin.Context,
	cfg ContractConfig,
	instanceAddress contracts.InstanceAddress,
	activeTokenPoolContract *apiv2.ActiveContract,
	destinationChainSelector uint64,
	message oapiCommon.Message,
) {
	burnMintTokenPool, err := ParseBurnMintTokenPool(activeTokenPoolContract.CreatedEvent)
	if err != nil {
		s.logger.Err(err).Stringer("address", instanceAddress).Msg("failed to parse burn mint token pool contract")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	// Validate that the message's token is for this pool
	if message.TokenTransfer.Token.Id != string(burnMintTokenPool.InstrumentId.Id) || message.TokenTransfer.Token.Admin != string(burnMintTokenPool.InstrumentId.Admin) {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "wrong pool for Message.TokenTransfer: " + message.TokenTransfer.Token.Id + " " + message.TokenTransfer.Token.Admin + " " + string(burnMintTokenPool.InstrumentId.Id) + " " + string(burnMintTokenPool.InstrumentId.Admin)})
		return
	}

	remoteChainConfig, ok := burnMintTokenPool.RemoteChainConfigs[destinationChainSelector]
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("unsupported destination chain selector: %v", destinationChainSelector)})
		return
	}

	rateLimiter, ok := s.activeContractStore.Get(remoteChainConfig.OutboundRateLimiter)
	if !ok {
		s.logger.Error().Uint64("destinationChainSelector", destinationChainSelector).Stringer("poolAddress", instanceAddress).Stringer("rateLimiterAddress", remoteChainConfig.OutboundRateLimiter).Msg("outbound active rate limiter not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	requiredCCVs := make([]oapiCommon.RawOrHashedAddress, len(remoteChainConfig.OutboundCCVs))
	for i, v := range remoteChainConfig.OutboundCCVs {
		requiredCCVs[i] = converters.RawInstanceAddressAsRawOrHashedAddress(v)
	}

	// The ChoiceContext that will be passed to the Token Pool
	choiceContext := splice_api_token_metadata_v1.ChoiceContext{Values: map[string]splice_api_token_metadata_v1.AnyValue{
		string(ratelimiter.RateLimiterContextKey): {AVContractId: new(types.CONTRACT_ID(rateLimiter.GetCreatedEvent().GetContractId()))},
	}}

	// The ChoiceContext that will be passed to the BurnMintFactory by the Token Pool
	burnMintFactoryContext := splice_api_token_metadata_v1.ChoiceContext{
		Values: make(map[string]splice_api_token_metadata_v1.AnyValue),
	}

	// Get BurnMintFactory (if enabled)
	var factoryDisclosures []oapiCommon.DisclosedContract
	if cfg.disclosureFactory != nil {
		factoryId, factoryCtx, disclosedFactoryContracts, err := cfg.disclosureFactory.GetSendDisclosures(c, message, nil)
		if err != nil {
			s.logger.Error().Err(err).Msg("burn mint factory returned an error")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}
		choiceContext.Values[string(burnminttokenpool.BurnMintFactoryContextKey)] = splice_api_token_metadata_v1.AnyValue{
			AVContractId: new(factoryId),
		}
		factoryDisclosures = append(factoryDisclosures, disclosedFactoryContracts...)
		// Merge factory-returned context (e.g. issuer credentials) into the extra-args context
		maps.Copy(burnMintFactoryContext.Values, factoryCtx.Values)
	}

	// Get TransferPreapproval (if enabled)
	if cfg.preapproval != nil {
		contextKey, activeTransferPreapproval, err := cfg.preapproval(c)
		if err != nil {
			s.logger.Err(err).Msg("failed to get transfer preapproval")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}

		burnMintFactoryContext.Values[contextKey] = splice_api_token_metadata_v1.AnyValue{
			AVContractId: new(types.CONTRACT_ID(activeTransferPreapproval.GetCreatedEvent().GetContractId())),
		}
		factoryDisclosures = append(factoryDisclosures, converters.ActiveContractToDisclosedContract(activeTransferPreapproval))
	}

	// If the BurnMintFactory context contains any values, set it as part of the choiceContext
	if len(burnMintFactoryContext.Values) > 0 {
		choiceContext.Values[string(burnminttokenpool.BurnMintFactoryExtraArgsContextValuesContextKey)] = splice_api_token_metadata_v1.AnyValue{
			AVMap: new(burnMintFactoryContext.Values),
		}
	}

	contextData, err := converters.SerializeChoiceContext(choiceContext)
	if err != nil {
		s.logger.Err(err).Msg("failed to serialize CCIP context")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	resp := &oapiTokenPool.TokenPoolSendResponse{
		ContractId:         activeTokenPoolContract.GetCreatedEvent().GetContractId(),
		InstanceAddress:    burnMintTokenPool.Address.InstanceAddress().Hex(),
		RawInstanceAddress: burnMintTokenPool.Address.String(),
		RequiredCCVs:       requiredCCVs,
		ContextData:        contextData,
		DisclosedContracts: append(
			factoryDisclosures,
			converters.ActiveContractToDisclosedContract(activeTokenPoolContract),
			converters.ActiveContractToDisclosedContract(rateLimiter),
		),
	}

	c.JSON(http.StatusOK, resp)
}

func (s *Server) PostTokenPoolExecute(c *gin.Context, address string) {
	var req oapiTokenPool.TokenPoolExecuteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, oapiCommon.ErrorResponse{Error: "request body too large"})
			return
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: err.Error()})

		return
	}
	instanceAddress, err := converters.ResolveAddress(address)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: err.Error()})
		return
	}
	s.mux.RLock()
	cfg, ok := s.contractConfigs[instanceAddress]
	s.mux.RUnlock()
	if !ok {
		c.AbortWithStatusJSON(http.StatusNotFound, oapiCommon.ErrorResponse{Error: "token pool address not found"})
		return
	}
	activeTokenPoolContract, ok := s.activeContractStore.Get(instanceAddress)
	if !ok {
		s.logger.Error().Stringer("address", instanceAddress).Msg("active token pool contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	// Parse the encoded message
	messageBytes, err := hex.DecodeString(strings.TrimPrefix(req.EncodedMessage, "0x"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("invalid encoded message: %s", err.Error())})
		return
	}
	message, err := protocol.DecodeMessage(messageBytes)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("invalid encoded message: %s", err.Error())})
		return
	}
	sourceChainSelector := uint64(message.SourceChainSelector)
	if message.TokenTransfer == nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "message does not contain a token transfer"})
		return
	}

	switch cfg.Type {
	case config.TokenPoolTypeLockRelease:
		s.lockReleaseTokenPoolExecute(c, cfg, instanceAddress, activeTokenPoolContract, sourceChainSelector, message, types.PARTY(req.Receiver))
		return
	case config.TokenPoolTypeBurnMint:
		s.burnMintTokenPoolExecute(c, cfg, instanceAddress, activeTokenPoolContract, sourceChainSelector, message, types.PARTY(req.Receiver))
		return
	default:
		s.logger.Error().Stringer("address", instanceAddress).Msgf("unknown token pool type: %s", cfg.Type)
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}
}

func (s *Server) lockReleaseTokenPoolExecute(
	c *gin.Context,
	cfg ContractConfig,
	instanceAddress contracts.InstanceAddress,
	activeTokenPoolContract *apiv2.ActiveContract,
	sourceChainSelector uint64,
	message *protocol.Message,
	receiver types.PARTY,
) {
	lockReleaseTokenPool, err := ParseLockReleaseTokenPool(activeTokenPoolContract.CreatedEvent)
	if err != nil {
		s.logger.Err(err).Stringer("address", instanceAddress).Msg("failed to parse lock release token pool contract")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	// Validate that the message's token is for this pool
	messageInstrumentId := contracts.BytesToEncodedInstrumentID(message.TokenTransfer.DestTokenAddress)
	poolInstrumentId := contracts.EncodeInstrumentID(lockReleaseTokenPool.InstrumentId)
	if messageInstrumentId != poolInstrumentId {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "wrong pool for Message.TokenTransfer"})
		return
	}

	remoteChainConfig, ok := lockReleaseTokenPool.RemoteChainConfigs[sourceChainSelector]
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("unsupported source chain selector: %v", sourceChainSelector)})
		return
	}

	var rateLimiter *apiv2.ActiveContract
	if message.Finality == protocol.FinalityWaitForFinality {
		rateLimiter, ok = s.activeContractStore.Get(remoteChainConfig.InboundRateLimiter)
		if !ok {
			s.logger.Error().Uint64("sourceChainSelector", sourceChainSelector).Stringer("poolAddress", instanceAddress).Stringer("rateLimiterAddress", remoteChainConfig.InboundRateLimiter).Msg("inbound active rate limiter not found")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}
	} else {
		rateLimiter, ok = s.activeContractStore.Get(remoteChainConfig.InboundCustomBlockConfirmationsRateLimiter)
		if !ok {
			s.logger.Error().Uint64("sourceChainSelector", sourceChainSelector).Stringer("poolAddress", instanceAddress).Stringer("rateLimiterAddress", remoteChainConfig.InboundCustomBlockConfirmationsRateLimiter).Msg("custom inbound active rate limiter not found")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}
	}

	requiredCCVs := make([]oapiCommon.RawOrHashedAddress, len(remoteChainConfig.InboundCCVs))
	for i, v := range remoteChainConfig.InboundCCVs {
		requiredCCVs[i] = converters.RawInstanceAddressAsRawOrHashedAddress(v)
	}

	holdings, ok := s.instrumentHoldingStore.GetHolding(cfg.Owner, lockReleaseTokenPool.InstrumentId)
	if ok {
		holdings = s.filterLockedHoldings(holdings)
		if len(holdings) == 0 {
			s.logger.Error().Str("owner", string(cfg.Owner)).Any("instrumentId", lockReleaseTokenPool.InstrumentId).Msg("no unlocked holdings found for lock release token pool (store)")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "no unlocked holdings found for lock release token pool"})
			return
		}
	}

	// The on-chain release consumes pool holdings worth the message amount, scaled by the pool's
	// assumed remote decimals (see LockReleaseTokenPoolV2.Decimals) and expressed at CIP-56's
	// fixed 10 decimals. Select a bounded, amount-covering subset instead of passing every
	// holding, so the number of transfer inputs cannot be inflated by dust.
	sourceDecimals, sourceDecimalsValid := messageSourceDecimals(message.TokenTransfer.ExtraData, int64(lockReleaseTokenPool.Decimals))
	if !sourceDecimalsValid {
		s.logger.Warn().Str("owner", string(cfg.Owner)).Any("instrumentId", lockReleaseTokenPool.InstrumentId).Msg("invalid source pool decimals in message extra data; falling back to pool decimals for holdings selection")
	}
	targetAmount := transferTargetAmount(message.TokenTransfer.Amount, int64(lockReleaseTokenPool.Decimals), sourceDecimals)

	var (
		inputHoldingCids  []types.CONTRACT_ID
		tokenPoolHoldings []splice_api_token_metadata_v1.AnyValue
		disclosedHoldings []oapiCommon.DisclosedContract
	)
	if ok {
		selected, err := s.selectHoldingsForAmount(holdings, targetAmount, cfg.maxHoldingsOrDefault())
		if err != nil {
			s.logger.Error().Str("owner", string(cfg.Owner)).Any("instrumentId", lockReleaseTokenPool.InstrumentId).Str("receiver", string(receiver)).Err(err).Msg("critical: failed to select pool holdings for release; the pool cannot fulfill this transfer until its liquidity is consolidated or increased")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}
		inputHoldingCids = make([]types.CONTRACT_ID, len(selected))
		tokenPoolHoldings = make([]splice_api_token_metadata_v1.AnyValue, len(selected))
		disclosedHoldings = make([]oapiCommon.DisclosedContract, len(selected))
		for i, holding := range selected {
			inputHoldingCids[i] = types.CONTRACT_ID(holding.GetCreatedEvent().GetContractId())
			tokenPoolHoldings[i] = splice_api_token_metadata_v1.AnyValue{AVContractId: new(types.CONTRACT_ID(holding.GetCreatedEvent().GetContractId()))}
			disclosedHoldings[i] = converters.ActiveContractToDisclosedContract(holding)
		}
	} else {
		// Store can't see third-party pool owners' holdings — fall back to the
		// bridge API's public disclosure.
		s.logger.Warn().Str("owner", string(cfg.Owner)).Any("instrumentId", lockReleaseTokenPool.InstrumentId).Msg("no holdings in store for lock release token pool; falling back to bridge API disclosure")
		disclosedHoldings, err = bridgeDisclosedHoldings(cfg.disclosureFactory, cfg.Owner, lockReleaseTokenPool.InstrumentId)
		if err != nil || len(disclosedHoldings) == 0 {
			s.logger.Error().Str("owner", string(cfg.Owner)).Any("instrumentId", lockReleaseTokenPool.InstrumentId).Err(err).Msg("no holdings found for lock release token pool (store + bridge API)")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "no holdings found for lock release token pool"})
			return
		}
		inputHoldingCids = make([]types.CONTRACT_ID, len(disclosedHoldings))
		tokenPoolHoldings = make([]splice_api_token_metadata_v1.AnyValue, len(disclosedHoldings))
		for i, h := range disclosedHoldings {
			inputHoldingCids[i] = types.CONTRACT_ID(h.ContractId)
			tokenPoolHoldings[i] = splice_api_token_metadata_v1.AnyValue{AVContractId: new(types.CONTRACT_ID(h.ContractId))}
		}
	}

	// The ChoiceContext that will be passed to the Token Pool
	choiceContext := splice_api_token_metadata_v1.ChoiceContext{Values: map[string]splice_api_token_metadata_v1.AnyValue{
		string(ratelimiter.RateLimiterContextKey):                {AVContractId: new(types.CONTRACT_ID(rateLimiter.GetCreatedEvent().GetContractId()))},
		string(lockreleasetokenpool.TokenPoolHoldingsContextKey): {AVList: new(tokenPoolHoldings)},
	}}

	// The ChoiceContext that will be passed to the TransferFactory by the Token Pool
	transferFactoryContext := splice_api_token_metadata_v1.ChoiceContext{
		Values: make(map[string]splice_api_token_metadata_v1.AnyValue),
	}
	var factoryDisclosures []oapiCommon.DisclosedContract
	// Get ExtraArgs and TransferFactory from Token Standard API (if enabled)
	if cfg.disclosureFactory != nil {
		transferFactory, transferContext, disclosedFactoryContracts, err := cfg.disclosureFactory.GetExecuteDisclosures(c, message, lockReleaseTokenPool.InstrumentId, inputHoldingCids, receiver)
		if err != nil {
			s.logger.Error().Err(err).Msg("transfer factory returned an error")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}
		choiceContext.Values[string(lockreleasetokenpool.TransferFactoryContextKey)] = splice_api_token_metadata_v1.AnyValue{
			AVContractId: new(transferFactory),
		}
		transferFactoryContext.Values = transferContext.Values
		factoryDisclosures = append(factoryDisclosures, disclosedFactoryContracts...)
	}

	// If the TransferFactory context contains any values, set it as part of the choiceContext
	if len(transferFactoryContext.Values) > 0 {
		choiceContext.Values[string(lockreleasetokenpool.TransferFactoryExtraArgsContextValuesContextKey)] = splice_api_token_metadata_v1.AnyValue{
			AVMap: new(transferFactoryContext.Values),
		}
	}

	contextData, err := converters.SerializeChoiceContext(choiceContext)
	if err != nil {
		s.logger.Err(err).Msg("failed to serialize CCIP context")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	resp := &oapiTokenPool.TokenPoolExecuteResponse{
		ContractId:         activeTokenPoolContract.GetCreatedEvent().GetContractId(),
		InstanceAddress:    lockReleaseTokenPool.Address.InstanceAddress().Hex(),
		RawInstanceAddress: lockReleaseTokenPool.Address.String(),
		RequiredCCVs:       requiredCCVs,
		ContextData:        contextData,
		DisclosedContracts: slices.Concat(
			disclosedHoldings,
			factoryDisclosures,
			[]oapiCommon.DisclosedContract{
				converters.ActiveContractToDisclosedContract(activeTokenPoolContract),
				converters.ActiveContractToDisclosedContract(rateLimiter),
			},
		),
	}

	c.JSON(http.StatusOK, resp)
}

func (s *Server) burnMintTokenPoolExecute(
	c *gin.Context,
	cfg ContractConfig,
	instanceAddress contracts.InstanceAddress,
	activeTokenPoolContract *apiv2.ActiveContract,
	sourceChainSelector uint64,
	message *protocol.Message,
	receiver types.PARTY,
) {
	burnMintTokenPool, err := ParseBurnMintTokenPool(activeTokenPoolContract.CreatedEvent)
	if err != nil {
		s.logger.Err(err).Stringer("address", instanceAddress).Msg("failed to parse burn mint token pool contract")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	// Validate that the message's token is for this pool
	messageInstrumentId := contracts.BytesToEncodedInstrumentID(message.TokenTransfer.DestTokenAddress)
	poolInstrumentId := contracts.EncodeInstrumentID(burnMintTokenPool.InstrumentId)
	if messageInstrumentId != poolInstrumentId {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "wrong pool for Message.TokenTransfer"})
		return
	}

	remoteChainConfig, ok := burnMintTokenPool.RemoteChainConfigs[sourceChainSelector]
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("unsupported source chain selector: %v", sourceChainSelector)})
		return
	}

	var rateLimiter *apiv2.ActiveContract
	if message.Finality == protocol.FinalityWaitForFinality {
		rateLimiter, ok = s.activeContractStore.Get(remoteChainConfig.InboundRateLimiter)
		if !ok {
			s.logger.Error().Uint64("sourceChainSelector", sourceChainSelector).Stringer("poolAddress", instanceAddress).Stringer("rateLimiterAddress", remoteChainConfig.InboundRateLimiter).Msg("inbound active rate limiter not found")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}
	} else {
		rateLimiter, ok = s.activeContractStore.Get(remoteChainConfig.InboundCustomBlockConfirmationsRateLimiter)
		if !ok {
			s.logger.Error().Uint64("sourceChainSelector", sourceChainSelector).Stringer("poolAddress", instanceAddress).Stringer("rateLimiterAddress", remoteChainConfig.InboundCustomBlockConfirmationsRateLimiter).Msg("custom inbound active rate limiter not found")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}
	}

	requiredCCVs := make([]oapiCommon.RawOrHashedAddress, len(remoteChainConfig.InboundCCVs))
	for i, v := range remoteChainConfig.InboundCCVs {
		requiredCCVs[i] = converters.RawInstanceAddressAsRawOrHashedAddress(v)
	}

	// The ChoiceContext that will be passed to the Token Pool
	choiceContext := splice_api_token_metadata_v1.ChoiceContext{Values: map[string]splice_api_token_metadata_v1.AnyValue{
		string(ratelimiter.RateLimiterContextKey): {AVContractId: new(types.CONTRACT_ID(rateLimiter.GetCreatedEvent().GetContractId()))},
	}}

	// The ChoiceContext that will be passed to the BurnMintFactory by the Token Pool
	burnMintFactoryContext := splice_api_token_metadata_v1.ChoiceContext{
		Values: make(map[string]splice_api_token_metadata_v1.AnyValue),
	}

	// Get BurnMintFactory (if enabled)
	var factoryDisclosures []oapiCommon.DisclosedContract
	if cfg.disclosureFactory != nil {
		factoryId, factoryCtx, disclosedFactoryContracts, err := cfg.disclosureFactory.GetExecuteDisclosures(c, message, burnMintTokenPool.InstrumentId, nil, receiver)
		if err != nil {
			s.logger.Error().Err(err).Msg("burn mint factory returned an error")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}
		choiceContext.Values[string(burnminttokenpool.BurnMintFactoryContextKey)] = splice_api_token_metadata_v1.AnyValue{
			AVContractId: new(factoryId),
		}
		factoryDisclosures = append(factoryDisclosures, disclosedFactoryContracts...)
		// Merge factory-returned context (e.g. issuer credentials) into the extra-args context
		maps.Copy(burnMintFactoryContext.Values, factoryCtx.Values)
	}

	// If the BurnMintFactory context contains any values, set it as part of the choiceContext
	if len(burnMintFactoryContext.Values) > 0 {
		choiceContext.Values[string(burnminttokenpool.BurnMintFactoryExtraArgsContextValuesContextKey)] = splice_api_token_metadata_v1.AnyValue{
			AVMap: new(burnMintFactoryContext.Values),
		}
	}

	contextData, err := converters.SerializeChoiceContext(choiceContext)
	if err != nil {
		s.logger.Err(err).Msg("failed to serialize CCIP context")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	resp := &oapiTokenPool.TokenPoolExecuteResponse{
		ContractId:         activeTokenPoolContract.GetCreatedEvent().GetContractId(),
		InstanceAddress:    burnMintTokenPool.Address.InstanceAddress().Hex(),
		RawInstanceAddress: burnMintTokenPool.Address.String(),
		RequiredCCVs:       requiredCCVs,
		ContextData:        contextData,
		DisclosedContracts: slices.Concat(
			factoryDisclosures,
			[]oapiCommon.DisclosedContract{
				converters.ActiveContractToDisclosedContract(activeTokenPoolContract),
				converters.ActiveContractToDisclosedContract(rateLimiter),
			},
		),
	}

	c.JSON(http.StatusOK, resp)
}

var _ global.InstanceAddressFilter = &Server{}

// FilterContracts returns the sub-set of addresses that are tracked by the Token Pool API Server.
// This includes token pools themselves, and their rate limiters.
func (s *Server) FilterContracts(addresses []contracts.InstanceAddress) []contracts.InstanceAddress {
	if len(addresses) == 0 {
		return nil
	}

	// Reconstruct all contracts + rate limiters
	s.mux.RLock()
	contractConfigs := maps.Clone(s.contractConfigs)
	s.mux.RUnlock()

	var allContracts = make(map[contracts.InstanceAddress]bool, len(contractConfigs)*2)
	for poolAddress, contractConfig := range contractConfigs {
		allContracts[poolAddress] = true
		activeContract, ok := s.activeContractStore.Get(poolAddress)
		if !ok {
			s.logger.Error().Stringer("address", poolAddress).Msg("active token pool contract not found while filtering contracts")
			continue
		}
		switch contractConfig.Type {
		case config.TokenPoolTypeLockRelease:
			lockReleaseTokenPool, err := ParseLockReleaseTokenPool(activeContract.CreatedEvent)
			if err != nil {
				s.logger.Err(err).Stringer("address", poolAddress).Msg("failed to parse lock release token pool contract while filtering contracts")
				continue
			}
			for _, remoteChainConfig := range lockReleaseTokenPool.RemoteChainConfigs {
				allContracts[remoteChainConfig.OutboundRateLimiter] = true
				allContracts[remoteChainConfig.InboundRateLimiter] = true
				allContracts[remoteChainConfig.InboundCustomBlockConfirmationsRateLimiter] = true
			}
		case config.TokenPoolTypeBurnMint:
			burnMintTokenPool, err := ParseBurnMintTokenPool(activeContract.CreatedEvent)
			if err != nil {
				s.logger.Err(err).Stringer("address", poolAddress).Msg("failed to parse burn mint token pool contract while filtering contracts")
				continue
			}
			for _, remoteChainConfig := range burnMintTokenPool.RemoteChainConfigs {
				allContracts[remoteChainConfig.OutboundRateLimiter] = true
				allContracts[remoteChainConfig.InboundRateLimiter] = true
				allContracts[remoteChainConfig.InboundCustomBlockConfirmationsRateLimiter] = true
			}
		default:
			continue
		}
	}

	// Filter requested contracts
	var out []contracts.InstanceAddress
	for _, address := range addresses {
		if allContracts[address] {
			out = append(out, address)
		}
	}

	return out
}

// RegisterDiscoveredPool builds a ContractConfig for poolConfig and adds it to contractConfigs,
// making the pool servable by PostTokenPoolSend/PostTokenPoolExecute without a restart. Always
// overwrites any existing entry for the same address - the caller (PoolDiscoveryService) is
// responsible for only calling this for a genuinely new-or-newer pool, since InstanceIds aren't
// guaranteed unique and a later-created pool should win over an earlier one at the same address.
func (s *Server) RegisterDiscoveredPool(ctx context.Context, poolConfig config.TokenPool) error {
	s.mux.Lock()
	defer s.mux.Unlock()

	contractConfig := ContractConfig{
		Type:        poolConfig.Type,
		Owner:       types.PARTY(poolConfig.PoolOwner),
		maxHoldings: poolConfig.MaxHoldings,
	}

	// Discovered pools: registry_api.token_standard_url is the shared bare host;
	// scope the transfer API base per pool by its instrument admin.
	if poolConfig.Type == config.TokenPoolTypeLockRelease && poolConfig.Factory != nil && poolConfig.Factory.TokenStandardURL != nil {
		active, ok := s.activeContractStore.Get(poolConfig.InstanceAddress)
		if !ok {
			return fmt.Errorf("discovered pool %s not in store; cannot scope transfer factory URL", poolConfig.InstanceAddress)
		}
		pool, err := ParseLockReleaseTokenPool(active.GetCreatedEvent())
		if err != nil {
			return fmt.Errorf("failed to parse discovered pool %s for transfer factory URL scoping: %w", poolConfig.InstanceAddress, err)
		}
		scoped := factory.RegistrarScopedURL(*poolConfig.Factory.TokenStandardURL, pool.InstrumentId.Admin)
		poolConfig.Factory.TokenStandardURL = &scoped
	}

	// Handle factory if configured — burn-mint pools use a BurnMintFactory,
	// lock-release pools a TransferFactory.
	if poolConfig.Factory != nil {
		var disclosureFactory factory.DisclosureFactory
		var err error
		switch poolConfig.Type {
		case config.TokenPoolTypeBurnMint:
			disclosureFactory, err = factory.NewBurnMintFactory(ctx, types.PARTY(poolConfig.PoolOwner), s.activeContractStore, *poolConfig.Factory, s.factoryOpts...)
		case config.TokenPoolTypeLockRelease:
			disclosureFactory, err = factory.NewTransferFactory(ctx, types.PARTY(poolConfig.PoolOwner), s.activeContractStore, *poolConfig.Factory, s.factoryOpts...)
		}
		if err != nil {
			return fmt.Errorf("failed to get %s factory for token pool with address %s: %w", poolConfig.Type, poolConfig.InstanceAddress, err)
		}
		contractConfig.disclosureFactory = disclosureFactory
	}

	// Handle transfer preapproval if configured
	if poolConfig.TransferPreapproval != nil {
		preapprovalFactoryFunc, err := getPreapprovalFactory(s.activeContractStore, poolConfig.TransferPreapproval.ContextKey, contractConfig.Owner, *poolConfig.TransferPreapproval)
		if err != nil {
			return fmt.Errorf("failed to get preapproval factory for token pool with address %s: %w", poolConfig.InstanceAddress, err)
		}
		contractConfig.preapproval = preapprovalFactoryFunc
	}

	s.contractConfigs[poolConfig.InstanceAddress] = contractConfig
	s.logger.Info().Stringer("address", poolConfig.InstanceAddress).Str("type", string(poolConfig.Type)).Msg("dynamically registered discovered token pool")

	return nil
}

// filterLockedHoldings inspects the HoldingV1 interface view of each holding and drops the ones
// carrying a lock, leaving only unlocked holdings. Locked holdings (e.g. a LockedAmulet created by
// a pending, unaccepted two-step transfer) must never be handed to the pool as transfer inputs or
// disclosed as spendable holdings: the token rejects them, which would stall every release for the
// pool until the lock is gone. Holdings without a parseable HoldingV1 interface view cannot be
// inspected and are excluded as well.
func (s *Server) filterLockedHoldings(holdings []*apiv2.ActiveContract) []*apiv2.ActiveContract {
	unlocked := make([]*apiv2.ActiveContract, 0, len(holdings))
	for _, holding := range holdings {
		contractId := holding.GetCreatedEvent().GetContractId()
		holdingViews, err := store.GetHoldingViews(holding.GetCreatedEvent())
		if err != nil || len(holdingViews) == 0 {
			s.logger.Warn().Str("contractId", contractId).Err(err).Msg("failed to inspect HoldingV1 view of holding; excluding it from pool holdings")
			continue
		}
		if holdingViews[0].Lock != nil {
			s.logger.Debug().Str("contractId", contractId).Msg("holding is locked; excluding it from pool holdings")
			continue
		}
		unlocked = append(unlocked, holding)
	}

	return unlocked
}

// bridgeDisclosedHoldings fetches the owner's disclosed holdings via the
// factory's bridge-API integration, when available.
func bridgeDisclosedHoldings(df factory.DisclosureFactory, owner types.PARTY, instrumentId splice_api_token_holding_v1.InstrumentId) ([]oapiCommon.DisclosedContract, error) {
	bf, ok := df.(factory.BridgeHoldingsDisclosureFactory)
	if !ok {
		return nil, fmt.Errorf("disclosure factory does not support bridge holdings lookup")
	}

	return bf.GetBridgeHoldings(context.Background(), owner, instrumentId)
}
