package ccip

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"golang.org/x/exp/maps"

	interactivev2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2/interactive"

	"github.com/smartcontractkit/chainlink-ccv/protocol"
	"github.com/smartcontractkit/go-daml/pkg/types"

	"github.com/smartcontractkit/chainlink-canton/contracts/v2"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/ccipapi"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/ccipruntime"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/core"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/ccip/globaltokensenderreceiver"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/splice/splice_api_token_holding_v1"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/splice/splice_api_token_metadata_v1"
	oapiCCIP "github.com/smartcontractkit/chainlink-canton/eds/api/ccip"
	oapiCommon "github.com/smartcontractkit/chainlink-canton/eds/api/common"
	"github.com/smartcontractkit/chainlink-canton/eds/config"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/converters"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/global"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/parse"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/tokenpool/factory"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/store"
)

// MaxNumCCVs is a sane limit on the maximum number of CCVs requestable by a client.
// This is a defense-in-depth measure to prevent abuse of the API.
const MaxNumCCVs = 64

type Server struct {
	logger              zerolog.Logger
	activeContractStore store.ActiveContractStoreInterface

	// interactiveSubmission is the EDS node's participant client used by the
	// receiver check to resolve package vetting requirements. Only required
	// when the receiver check is configured.
	interactiveSubmission interactivev2.InteractiveSubmissionServiceClient
	// receiverCheck is nil when the receiver check endpoint is not configured.
	receiverCheck *receiverChecker

	perPartyRouterFactory contracts.InstanceAddress
	onRamp                contracts.InstanceAddress
	offRamp               contracts.InstanceAddress
	globalConfig          contracts.InstanceAddress
	tokenAdminRegistry    contracts.InstanceAddress
	rmnRemote             contracts.InstanceAddress
	feeQuoter             contracts.InstanceAddress
	// optional: only enable lookups for the GlobalTokenSenderReceiver if set
	globalTokenSenderReceiver *contracts.InstanceAddress

	// ccipOwner is the party that owns the CCIP contracts and receives the fees paid in the fee token.
	ccipOwner types.PARTY
	// feeTokenFactories are the transfer factories of the configured fee tokens.
	feeTokenFactories map[splice_api_token_holding_v1.InstrumentId]feeTokenFactory
}

// feeTokenFactory bundles a fee token's configured instrument identity with its transfer factory.
type feeTokenFactory struct {
	feeToken config.FeeToken
	factory.FeeTokenDisclosureFactory
}

var _ oapiCCIP.ServerInterface = &Server{}

func NewServer(
	ctx context.Context,
	logger zerolog.Logger,
	activeContractStore store.ActiveContractStoreInterface,
	interactiveSubmission interactivev2.InteractiveSubmissionServiceClient,
	cfg config.CCIPAPIConfig,
	factoryOpts ...factory.Option,
) (*Server, error) {
	s := &Server{
		logger:                    logger.With().Str("component", "CCIPAPI").Logger(),
		activeContractStore:       activeContractStore,
		interactiveSubmission:     interactiveSubmission,
		perPartyRouterFactory:     cfg.PerPartyRouterFactory.InstanceAddress,
		onRamp:                    cfg.OnRamp.InstanceAddress,
		offRamp:                   cfg.OffRamp.InstanceAddress,
		globalConfig:              cfg.GlobalConfig.InstanceAddress,
		tokenAdminRegistry:        cfg.TokenAdminRegistry.InstanceAddress,
		rmnRemote:                 cfg.RMNRemote.InstanceAddress,
		feeQuoter:                 cfg.FeeQuoter.InstanceAddress,
		globalTokenSenderReceiver: nil,
		ccipOwner:                 types.PARTY(cfg.CcipOwner),
		feeTokenFactories:         make(map[splice_api_token_holding_v1.InstrumentId]feeTokenFactory, len(cfg.FeeTokens)),
	}

	// If ReceiverCheck is set in the config, enable the receiver check endpoint
	if cfg.ReceiverCheck != nil {
		if interactiveSubmission == nil {
			return nil, fmt.Errorf("receiver check configured but no interactive submission client provided")
		}
		s.receiverCheck = newReceiverChecker(logger, interactiveSubmission, cfg.CcipOwner, *cfg.ReceiverCheck)
	}

	// If GlobalTokenSenderReceiver is set in the config, enable the API endpoint and register its template
	if cfg.GlobalTokenSenderReceiver != (config.ContractIdentifier{}) {
		s.globalTokenSenderReceiver = &cfg.GlobalTokenSenderReceiver.InstanceAddress
		s.activeContractStore.RegisterTemplates(store.RegisteredTemplate{
			TemplateID: contracts.TemplateIDFromBinding(globaltokensenderreceiver.GlobalTokenSenderReceiver{}),
			PartyID:    cfg.GlobalTokenSenderReceiver.PartyID,
		})
	}

	s.activeContractStore.RegisterTemplates(
		[]store.RegisteredTemplate{
			{
				TemplateID: contracts.TemplateIDFromBinding(ccipruntime.PerPartyRouterFactory{}),
				PartyID:    cfg.OnRamp.PartyID,
			}, {
				TemplateID: contracts.TemplateIDFromBinding(ccipruntime.OnRamp{}),
				PartyID:    cfg.OnRamp.PartyID,
			}, {
				TemplateID: contracts.TemplateIDFromBinding(ccipruntime.OffRamp{}),
				PartyID:    cfg.OffRamp.PartyID,
			}, {
				TemplateID: contracts.TemplateIDFromBinding(core.GlobalConfig{}),
				PartyID:    cfg.GlobalConfig.PartyID,
			}, {
				TemplateID: contracts.TemplateIDFromBinding(core.TokenAdminRegistry{}),
				PartyID:    cfg.TokenAdminRegistry.PartyID,
			}, {
				TemplateID: contracts.TemplateIDFromBinding(core.TokenConfig{}),
				PartyID:    cfg.TokenAdminRegistry.PartyID,
			}, {
				TemplateID: contracts.TemplateIDFromBinding(core.RMNRemote{}),
				PartyID:    cfg.RMNRemote.PartyID,
			}, {
				TemplateID: contracts.TemplateIDFromBinding(core.FeeQuoter{}),
				PartyID:    cfg.FeeQuoter.PartyID,
			},
		}...,
	)

	// Set up the transfer factories of the configured fee tokens, so that the send API can
	// return the fee token's transfer factory disclosures.
	for _, feeToken := range cfg.FeeTokens {
		if feeToken.Factory == nil {
			continue
		}
		disclosureFactory, err := factory.NewTransferFactory(ctx, s.ccipOwner, activeContractStore, *feeToken.Factory, factoryOpts...)
		if err != nil {
			return nil, fmt.Errorf("failed to create transfer factory for fee token %s@%s: %w", feeToken.TokenId, feeToken.Admin, err)
		}
		if disclosureFactory != nil {
			s.feeTokenFactories[splice_api_token_holding_v1.InstrumentId{
				Admin: types.PARTY(feeToken.Admin),
				Id:    types.TEXT(feeToken.TokenId),
			}] = feeTokenFactory{
				feeToken:                  feeToken,
				FeeTokenDisclosureFactory: disclosureFactory,
			}
		}
	}

	return s, nil
}

func (s Server) PostPerPartyRouterFactory(c *gin.Context) {
	var req oapiCCIP.CCIPPerPartyRouterFactoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, oapiCommon.ErrorResponse{Error: "request body too large"})
			return
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: err.Error()})

		return
	}

	activePerPartyRouterFactoryContract, ok := s.activeContractStore.Get(s.perPartyRouterFactory)
	if !ok {
		s.logger.Error().Stringer("address", s.perPartyRouterFactory).Msg("active per-party router factory contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	parsedPerPartyRouterFactory, err := ParsePerPartyRouterFactory(activePerPartyRouterFactoryContract.GetCreatedEvent())
	if err != nil {
		s.logger.Err(err).Stringer("address", s.perPartyRouterFactory).Msg("failed to parse per-party router factory contract")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	resp := &oapiCCIP.CCIPPerPartyRouterFactoryResponse{
		ContractId:         activePerPartyRouterFactoryContract.GetCreatedEvent().GetContractId(),
		InstanceAddress:    parsedPerPartyRouterFactory.Address.InstanceAddress().Hex(),
		RawInstanceAddress: parsedPerPartyRouterFactory.Address.String(),
		DisclosedContracts: []oapiCommon.DisclosedContract{
			converters.ActiveContractToDisclosedContract(activePerPartyRouterFactoryContract),
		},
	}
	c.JSON(http.StatusOK, resp)
}

// GetTokenSenderReceiver (GET /ccip/v1/global/tokenSenderReceiver)
func (s Server) GetTokenSenderReceiver(c *gin.Context) {
	if s.globalTokenSenderReceiver == nil {
		c.AbortWithStatusJSON(http.StatusNotFound, oapiCommon.ErrorResponse{Error: "globalTokenSenderReceiver not configured"})
		return
	}

	activeGlobalTokenSenderReceiverContract, ok := s.activeContractStore.Get(*s.globalTokenSenderReceiver)
	if !ok {
		s.logger.Error().Stringer("address", s.globalTokenSenderReceiver).Msg("active globalTokenSenderReceiver contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	parsedGlobalTokenSenderReceiver, err := ParseGlobalTokenSenderReceiver(activeGlobalTokenSenderReceiverContract.GetCreatedEvent())
	if err != nil {
		s.logger.Err(err).Stringer("address", s.globalTokenSenderReceiver).Msg("failed to parse globalTokenSenderReceiver contract")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	resp := &oapiCCIP.GlobalTokenSenderReceiverResponse{
		ContractId:         activeGlobalTokenSenderReceiverContract.GetCreatedEvent().GetContractId(),
		InstanceAddress:    parsedGlobalTokenSenderReceiver.Address.InstanceAddress().Hex(),
		RawInstanceAddress: parsedGlobalTokenSenderReceiver.Address.String(),
		DisclosedContracts: []oapiCommon.DisclosedContract{
			converters.ActiveContractToDisclosedContract(activeGlobalTokenSenderReceiverContract),
		},
	}
	c.JSON(http.StatusOK, resp)
}

func (s Server) GetTokenAdminRegistryToken(c *gin.Context, instrumentId oapiCommon.HashedInstrumentId) {
	encodedInstrumentId := contracts.HexToEncodedInstrumentID(instrumentId)

	if (encodedInstrumentId == contracts.EncodedInstrumentID{}) {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "invalid instrumentId"})
		return
	}

	activeTokenAdminRegistryContract, ok := s.activeContractStore.Get(s.tokenAdminRegistry)
	if !ok {
		s.logger.Error().Stringer("address", s.tokenAdminRegistry).Msg("active tokenAdminRegistry contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}
	parsedTokenAdminRegistry, err := ParseTokenAdminRegistry(activeTokenAdminRegistryContract.GetCreatedEvent())
	if err != nil {
		s.logger.Err(err).Stringer("address", s.tokenAdminRegistry).Msg("failed to parse token admin registry contract")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	// Calculate the InstanceID of the TokenConfig
	tokenConfigInstanceAddress := contracts.InstanceID(hex.EncodeToString(encodedInstrumentId.Bytes())).RawInstanceAddress(types.PARTY(parsedTokenAdminRegistry.Address.Owner())).InstanceAddress()
	activeTokenConfigContract, ok := s.activeContractStore.Get(tokenConfigInstanceAddress)
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("no token config registered for token: %s", encodedInstrumentId.Hex())})
		return
	}
	parsedTokenConfig, err := ParseTokenConfig(activeTokenConfigContract.GetCreatedEvent())
	if err != nil {
		s.logger.Err(err).Str("instrumentId", encodedInstrumentId.Hex()).Msg("failed to parse token config contract")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	if parsedTokenConfig.Pool == nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("no token pool registered for token: %s", encodedInstrumentId.Hex())})
		return
	}
	tokenPoolRawInstanceAddress := oapiCommon.RawInstanceAddress(contracts.InstanceID(parsedTokenConfig.Pool.PoolInstanceId).RawInstanceAddress(parsedTokenConfig.Pool.PoolOwner))

	resp := &oapiCCIP.LookupTokenPoolResponse{
		RawInstanceAddress: tokenPoolRawInstanceAddress,
	}
	c.JSON(http.StatusOK, resp)
}

func (s Server) PostCCIPSend(c *gin.Context) {
	// Parse and validate request
	var req oapiCCIP.CCIPSendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, oapiCommon.ErrorResponse{Error: "request body too large"})
			return
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: err.Error()})

		return
	}
	if err := parse.ValidateMessage(req.Message); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("invalid message: %s", err.Error())})
		return
	}
	if req.SenderRequiredCCVs != nil && len(*req.SenderRequiredCCVs) > MaxNumCCVs {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("sender required CCVs exceeds maximum value: %d", MaxNumCCVs)})
		return
	}
	if req.TokenPoolRequiredCCVs != nil && len(*req.TokenPoolRequiredCCVs) > MaxNumCCVs {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("token pool required CCVs exceeds maximum value: %d", MaxNumCCVs)})
		return
	}

	destinationChainSelector, err := strconv.ParseUint(req.Message.DestinationChainSelector, 10, 64)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "invalid destination chain selector"})
		return
	}
	payload, err := hex.DecodeString(strings.TrimPrefix(req.Message.Payload, "0x"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "invalid payload"})
		return
	}

	activeOnRampContract, ok := s.activeContractStore.Get(s.onRamp)
	if !ok {
		s.logger.Error().Stringer("address", s.onRamp).Msg("active onRamp contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})

		return
	}
	activeGlobalConfigContract, ok := s.activeContractStore.Get(s.globalConfig)
	if !ok {
		s.logger.Error().Stringer("address", s.globalConfig).Msg("active globalConfig contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})

		return
	}
	activeTokenAdminRegistryContract, ok := s.activeContractStore.Get(s.tokenAdminRegistry)
	if !ok {
		s.logger.Error().Stringer("address", s.tokenAdminRegistry).Msg("active tokenAdminRegistry contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})

		return
	}
	activeRMNRemoteContract, ok := s.activeContractStore.Get(s.rmnRemote)
	if !ok {
		s.logger.Error().Stringer("address", s.rmnRemote).Msg("active rmnRemote contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})

		return
	}
	activeFeeQuoterContract, ok := s.activeContractStore.Get(s.feeQuoter)
	if !ok {
		s.logger.Error().Stringer("address", s.feeQuoter).Msg("active feeQuoter contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})

		return
	}

	// Determine CCVs
	// Parse GlobalConfig to determine the lane-mandated CCVs and default CCVs for the destination chain
	parsedGlobalConfig, err := ParseGlobalConfig(activeGlobalConfigContract.GetCreatedEvent())
	if err != nil {
		s.logger.Err(err).Msg("failed to parse global config contract")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})

		return
	}
	destChainConfig, ok := parsedGlobalConfig.DestChainConfigs[destinationChainSelector]
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "unsupported destination chain selector"})
		return
	}
	if !destChainConfig.IsEnabled {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "destination chain is disabled"})
		return
	}
	// Lane mandated CCVs are always required
	resolvedCCVs := make(map[contracts.InstanceAddress]oapiCommon.RawOrHashedAddress, len(destChainConfig.LaneMandatedCCVs))
	for _, laneMandatedCCV := range destChainConfig.LaneMandatedCCVs {
		resolvedCCVs[laneMandatedCCV.InstanceAddress()] = converters.RawInstanceAddressAsRawOrHashedAddress(laneMandatedCCV)
	}
	addDefaults := false

	// Same pure token transfer handling as on EVM
	isTokenOnlyTransfer := len(payload) == 0 &&
		req.Message.TokenTransfer != nil &&
		req.Message.GasLimit == 0
	// If the message isn't a pure token transfer, add the sender-required CCVs
	if !isTokenOnlyTransfer {
		if req.SenderRequiredCCVs == nil || len(*req.SenderRequiredCCVs) == 0 {
			// If no CCVs are specified, use defaults
			addDefaults = true
		} else {
			for _, address := range *req.SenderRequiredCCVs {
				if converters.RawOrHashedAddressAsString(address) == "default-ccvs" {
					addDefaults = true
					continue
				}
				instanceAddress, err := converters.ResolveRawOrHashedAddress(address)
				if err != nil {
					c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("invalid sender required CCV address: %v", err)})
					return
				}
				resolvedCCVs[instanceAddress] = address
			}
		}
	}
	// If the message contains a token transfer, add the pool-required CCVs
	if req.Message.TokenTransfer != nil {
		if req.TokenPoolRequiredCCVs == nil || len(*req.TokenPoolRequiredCCVs) == 0 {
			// If no CCVs are specified, use defaults
			addDefaults = true
		} else {
			for _, address := range *req.TokenPoolRequiredCCVs {
				if converters.RawOrHashedAddressAsString(address) == "default-ccvs" {
					addDefaults = true
					continue
				}
				instanceAddress, err := converters.ResolveRawOrHashedAddress(address)
				if err != nil {
					c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("invalid token pool required CCV address: %v", err)})
					return
				}
				resolvedCCVs[instanceAddress] = address
			}
		}
	}
	if addDefaults {
		for _, defaultCCV := range destChainConfig.DefaultCCVs {
			resolvedCCVs[defaultCCV.InstanceAddress()] = converters.RawInstanceAddressAsRawOrHashedAddress(defaultCCV)
		}
	}

	// Validate that resolvedCCVs is non-zero - every message must be validated by at least one ccv
	if len(resolvedCCVs) == 0 {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "no CCVs specified and no defaults available for destination chain, every message must be validated by at least one CCV"})
		return
	}

	// Determine Executor
	var executor *oapiCommon.RawOrHashedAddress
	switch req.Message.Executor.Type {
	case oapiCommon.NoExecutor:
		// No Executor
	case oapiCommon.Empty:
		// Default Executor
		// If set to none, the default executor is the no-exec executor
		if destChainConfig.DefaultExecutor != nil {
			executor = new(converters.RawInstanceAddressAsRawOrHashedAddress(*destChainConfig.DefaultExecutor))
		}
	case oapiCommon.WithAddress:
		// Use the specified executor
		executor = req.Message.Executor.Address
	}

	choiceContext := splice_api_token_metadata_v1.ChoiceContext{
		Values: map[string]splice_api_token_metadata_v1.AnyValue{
			string(ccipruntime.OnRampContextKey): {
				AVContractId: new(types.CONTRACT_ID(activeOnRampContract.GetCreatedEvent().GetContractId())),
			},
			string(ccipapi.GlobalConfigContextKey): {
				AVContractId: new(types.CONTRACT_ID(activeGlobalConfigContract.GetCreatedEvent().GetContractId())),
			},
			string(ccipapi.TokenAdminRegistryContextKey): {
				AVContractId: new(types.CONTRACT_ID(activeTokenAdminRegistryContract.GetCreatedEvent().GetContractId())),
			},
			string(ccipapi.RmnRemoteContextKey): {
				AVContractId: new(types.CONTRACT_ID(activeRMNRemoteContract.GetCreatedEvent().GetContractId())),
			},
			string(ccipapi.FeeQuoterContextKey): {
				AVContractId: new(types.CONTRACT_ID(activeFeeQuoterContract.GetCreatedEvent().GetContractId())),
			},
		},
	}
	disclosedContracts := []oapiCommon.DisclosedContract{
		converters.ActiveContractToDisclosedContract(activeOnRampContract),
		converters.ActiveContractToDisclosedContract(activeGlobalConfigContract),
		converters.ActiveContractToDisclosedContract(activeTokenAdminRegistryContract),
		converters.ActiveContractToDisclosedContract(activeRMNRemoteContract),
		converters.ActiveContractToDisclosedContract(activeFeeQuoterContract),
	}

	var feeTokenConfigCid string

	parsedTokenAdminRegistry, err := ParseTokenAdminRegistry(activeTokenAdminRegistryContract.GetCreatedEvent())
	if err != nil {
		s.logger.Err(err).Msg("failed to parse token admin registry contract")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	if req.Message.FeeToken.Admin == "" || req.Message.FeeToken.Id == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: "invalid fee token"})
		return
	}
	feeTokenInstrumentId := splice_api_token_holding_v1.InstrumentId{
		Admin: types.PARTY(req.Message.FeeToken.Admin),
		Id:    types.TEXT(req.Message.FeeToken.Id),
	}
	encodedFeeInstrumentId := contracts.EncodeInstrumentID(feeTokenInstrumentId)
	feeTokenConfigInstanceAddress := contracts.InstanceID(hex.EncodeToString(encodedFeeInstrumentId.Bytes())).
		RawInstanceAddress(types.PARTY(parsedTokenAdminRegistry.Address.Owner())).
		InstanceAddress()
	activeFeeTokenConfigContract, ok := s.activeContractStore.Get(feeTokenConfigInstanceAddress)
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("no token config registered for fee token: %s", encodedFeeInstrumentId.Hex())})
		return
	}
	feeTokenConfigCid = activeFeeTokenConfigContract.GetCreatedEvent().GetContractId()
	disclosedContracts = append(disclosedContracts, converters.ActiveContractToDisclosedContract(activeFeeTokenConfigContract))

	// If a transfer factory is configured for the fee token, fetch the factory disclosures
	// from it so clients don't have to query the TransferFactory API themselves.
	var feeTokenTransferFactoryCid *string
	var feeTokenTransferFactoryContext *map[string]any
	factoryCid, factoryContextData, factoryDisclosures, err := s.feeTokenFactoryDisclosures(c, feeTokenInstrumentId, req.Message.Sender)
	if err != nil {
		s.logger.Err(err).Str("feeTokenId", req.Message.FeeToken.Id).Msg("failed to get fee token transfer factory disclosures")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}
	if factoryCid != nil {
		feeTokenTransferFactoryCid = factoryCid
		feeTokenTransferFactoryContext = factoryContextData
		disclosedContracts = append(disclosedContracts, factoryDisclosures...)
	}

	// If the message contains a token transfer, look up the token pool on the TAR and return the TokenConfig
	if req.Message.TokenTransfer != nil {
		// Calculate the InstanceID of the TokenConfig
		encodedInstrumentId := contracts.EncodeInstrumentID(splice_api_token_holding_v1.InstrumentId{
			Admin: types.PARTY(req.Message.TokenTransfer.Token.Admin),
			Id:    types.TEXT(req.Message.TokenTransfer.Token.Id),
		})
		tokenConfigInstanceAddress := contracts.InstanceID(hex.EncodeToString(encodedInstrumentId.Bytes())).RawInstanceAddress(types.PARTY(parsedTokenAdminRegistry.Address.Owner())).InstanceAddress()
		activeTokenConfigContract, ok := s.activeContractStore.Get(tokenConfigInstanceAddress)
		if !ok {
			c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("no token config registered for token: %s", encodedInstrumentId.Hex())})
			return
		}
		parsedTokenConfig, err := ParseTokenConfig(activeTokenConfigContract.GetCreatedEvent())
		if err != nil {
			s.logger.Err(err).Str("instrumentId", encodedInstrumentId.Hex()).Msg("failed to parse token config contract")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}

		if parsedTokenConfig.Pool == nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("no token pool registered for token: %s", encodedInstrumentId.Hex())})
			return
		}
		choiceContext.Values[string(ccipapi.TokenConfigContextKey)] = splice_api_token_metadata_v1.AnyValue{
			AVContractId: new(types.CONTRACT_ID(activeTokenConfigContract.GetCreatedEvent().GetContractId())),
		}
		disclosedContracts = append(disclosedContracts, converters.ActiveContractToDisclosedContract(activeTokenConfigContract))
	}

	contextData, err := converters.SerializeChoiceContext(choiceContext)
	if err != nil {
		s.logger.Err(err).Msg("failed to serialize CCIP context")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	resp := &oapiCCIP.CCIPSendResponse{
		Ccvs:                           maps.Values(resolvedCCVs),
		ContextData:                    contextData,
		Executor:                       executor,
		DisclosedContracts:             disclosedContracts,
		FeeTokenConfigCid:              feeTokenConfigCid,
		FeeTokenTransferFactoryCid:     feeTokenTransferFactoryCid,
		FeeTokenTransferFactoryContext: feeTokenTransferFactoryContext,
	}
	c.JSON(http.StatusOK, resp)
}

// feeTokenFactoryDisclosures resolves the transfer factory disclosures of the given fee token
// via its configured transfer factory. Returns nils if no transfer factory is configured for
// the fee token.
func (s Server) feeTokenFactoryDisclosures(ctx context.Context, feeToken splice_api_token_holding_v1.InstrumentId, sender string) (*string, *map[string]any, []oapiCommon.DisclosedContract, error) {
	configured, ok := s.feeTokenFactories[feeToken]
	if !ok {
		return nil, nil, nil, nil
	}

	factoryCid, factoryContext, factoryDisclosures, err := configured.GetFeeTokenDisclosures(
		ctx,
		feeToken,
		types.PARTY(sender),
		s.ccipOwner,
	)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to get fee token transfer factory disclosures: %w", err)
	}

	serializedFactoryContext, err := converters.SerializeChoiceContext(factoryContext)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to serialize fee token transfer factory context: %w", err)
	}

	factoryCidString := string(factoryCid)

	return &factoryCidString, &serializedFactoryContext, factoryDisclosures, nil
}

func (s Server) PostCCIPExecute(c *gin.Context) {
	var req oapiCCIP.CCIPExecuteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, oapiCommon.ErrorResponse{Error: "request body too large"})
			return
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: err.Error()})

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

	// Get contracts
	activeOffRampContract, ok := s.activeContractStore.Get(s.offRamp)
	if !ok {
		s.logger.Error().Stringer("address", s.offRamp).Msg("active offRamp contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}
	activeGlobalConfigContract, ok := s.activeContractStore.Get(s.globalConfig)
	if !ok {
		s.logger.Error().Stringer("address", s.globalConfig).Msg("active globalConfig contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}
	activeTokenAdminRegistryContract, ok := s.activeContractStore.Get(s.tokenAdminRegistry)
	if !ok {
		s.logger.Error().Stringer("address", s.tokenAdminRegistry).Msg("active tokenAdminRegistry contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}
	activeRMNRemoteContract, ok := s.activeContractStore.Get(s.rmnRemote)
	if !ok {
		s.logger.Error().Stringer("address", s.rmnRemote).Msg("active rmnRemote contract not found")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	choiceContext := splice_api_token_metadata_v1.ChoiceContext{
		Values: map[string]splice_api_token_metadata_v1.AnyValue{
			string(ccipruntime.OffRampContextKey): {
				AVContractId: new(types.CONTRACT_ID(activeOffRampContract.GetCreatedEvent().GetContractId())),
			},
			string(ccipapi.GlobalConfigContextKey): {
				AVContractId: new(types.CONTRACT_ID(activeGlobalConfigContract.GetCreatedEvent().GetContractId())),
			},
			string(ccipapi.TokenAdminRegistryContextKey): {
				AVContractId: new(types.CONTRACT_ID(activeTokenAdminRegistryContract.GetCreatedEvent().GetContractId())),
			},
			string(ccipapi.RmnRemoteContextKey): {
				AVContractId: new(types.CONTRACT_ID(activeRMNRemoteContract.GetCreatedEvent().GetContractId())),
			},
		},
	}
	disclosedContracts := []oapiCommon.DisclosedContract{
		converters.ActiveContractToDisclosedContract(activeOffRampContract),
		converters.ActiveContractToDisclosedContract(activeGlobalConfigContract),
		converters.ActiveContractToDisclosedContract(activeTokenAdminRegistryContract),
		converters.ActiveContractToDisclosedContract(activeRMNRemoteContract),
	}

	var tokenPool *oapiCommon.RawInstanceAddress
	if message.TokenTransfer != nil {
		destTokenAddress := contracts.BytesToEncodedInstrumentID(message.TokenTransfer.DestTokenAddress)

		parsedTokenAdminRegistry, err := ParseTokenAdminRegistry(activeTokenAdminRegistryContract.GetCreatedEvent())
		if err != nil {
			s.logger.Err(err).Msg("failed to parse token admin registry contract")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}

		// Calculate the InstanceID of the TokenConfig
		tokenConfigInstanceAddress := contracts.InstanceID(hex.EncodeToString(destTokenAddress.Bytes())).RawInstanceAddress(types.PARTY(parsedTokenAdminRegistry.Address.Owner())).InstanceAddress()
		activeTokenConfigContract, ok := s.activeContractStore.Get(tokenConfigInstanceAddress)
		if !ok {
			c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("no token config registered for token: %s", destTokenAddress.Hex())})
			return
		}
		parsedTokenConfig, err := ParseTokenConfig(activeTokenConfigContract.GetCreatedEvent())
		if err != nil {
			s.logger.Err(err).Str("instrumentId", destTokenAddress.Hex()).Msg("failed to parse token config contract")
			c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
			return
		}

		if parsedTokenConfig.Pool == nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, oapiCommon.ErrorResponse{Error: fmt.Sprintf("no token pool registered for token: %s", destTokenAddress.Hex())})
			return
		}
		tokenPool = new(oapiCommon.RawInstanceAddress(contracts.InstanceID(parsedTokenConfig.Pool.PoolInstanceId).RawInstanceAddress(parsedTokenConfig.Pool.PoolOwner)))
		choiceContext.Values[string(ccipapi.TokenConfigContextKey)] = splice_api_token_metadata_v1.AnyValue{
			AVContractId: new(types.CONTRACT_ID(activeTokenConfigContract.GetCreatedEvent().GetContractId())),
		}
		disclosedContracts = append(disclosedContracts, converters.ActiveContractToDisclosedContract(activeTokenConfigContract))
	}

	contextData, err := converters.SerializeChoiceContext(choiceContext)
	if err != nil {
		s.logger.Err(err).Msg("failed to serialize CCIP context")
		c.AbortWithStatusJSON(http.StatusInternalServerError, oapiCommon.ErrorResponse{Error: "internal server error"})
		return
	}

	resp := &oapiCCIP.CCIPExecuteResponse{
		ContextData:        contextData,
		DisclosedContracts: disclosedContracts,
		TokenPool:          tokenPool,
	}
	c.JSON(http.StatusOK, resp)
}

var _ global.InstanceAddressFilter = &Server{}

// FilterContracts returns the sub-set of contracts that are tracked by the CCIP API Server
func (s Server) FilterContracts(addresses []contracts.InstanceAddress) []contracts.InstanceAddress {
	var out []contracts.InstanceAddress
	for _, address := range addresses {
		switch address {
		case s.perPartyRouterFactory,
			s.onRamp,
			s.offRamp,
			s.globalConfig,
			s.tokenAdminRegistry,
			s.rmnRemote,
			s.feeQuoter:
			out = append(out, address)
		default:
			if s.globalTokenSenderReceiver != nil && address == *s.globalTokenSenderReceiver {
				out = append(out, address)
			}
		}
	}

	return out
}
