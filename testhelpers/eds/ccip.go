package eds

import (
	"context"
	"fmt"
	"net/http"
	"time"

	apiv2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2"

	"github.com/smartcontractkit/go-daml/pkg/types"

	"github.com/smartcontractkit/chainlink-canton/contracts/v2"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/splice/splice_api_token_metadata_v1"
	oapiCCIP "github.com/smartcontractkit/chainlink-canton/eds/api/ccip"
	oapiCommon "github.com/smartcontractkit/chainlink-canton/eds/api/common"
)

type PerPartyRouterFactoryDisclosure struct {
	ContractId         string
	Address            contracts.RawInstanceAddress
	DisclosedContracts []*apiv2.DisclosedContract
}

func GetPerPartyRouterFactoryDisclosure(
	ctx context.Context,
	ccipAPIClient oapiCCIP.ClientWithResponsesInterface,
	partyId string,
) (*PerPartyRouterFactoryDisclosure, error) {
	resp, err := postPerPartyRouterFactoryWithRetry(ctx, ccipAPIClient, partyId)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d; response: %s", resp.StatusCode(), string(resp.Body))
	}

	var disclosedContracts []*apiv2.DisclosedContract
	for _, contract := range resp.JSON200.DisclosedContracts {
		disclosedContract, err := DisclosedContractToProto(contract)
		if err != nil {
			return nil, err
		}
		disclosedContracts = append(disclosedContracts, disclosedContract)
	}

	address, err := contracts.RawInstanceAddressFromString(resp.JSON200.RawInstanceAddress)
	if err != nil {
		return nil, fmt.Errorf("failed to parse PerPartyRouterFactory address: %w", err)
	}

	return &PerPartyRouterFactoryDisclosure{
		ContractId:         resp.JSON200.ContractId,
		Address:            address,
		DisclosedContracts: disclosedContracts,
	}, nil
}

type TokenSenderReceiverDisclosure struct {
	ContractId         string
	Address            contracts.RawInstanceAddress
	DisclosedContracts []*apiv2.DisclosedContract
}

// GetTokenSenderReceiverDisclosure fetches the GlobalTokenSenderReceiver
// contract's static disclosure for SDK bootstrap. The blob is created once and
// never consumed, so it can be cached.
func GetTokenSenderReceiverDisclosure(
	ctx context.Context,
	ccipAPIClient oapiCCIP.ClientWithResponsesInterface,
) (*TokenSenderReceiverDisclosure, error) {
	resp, err := ccipAPIClient.GetTokenSenderReceiverWithResponse(ctx)
	if err != nil {
		return nil, fmt.Errorf("error calling GetTokenSenderReceiver: %w", err)
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d; response: %s", resp.StatusCode(), string(resp.Body))
	}

	var disclosedContracts []*apiv2.DisclosedContract
	for _, contract := range resp.JSON200.DisclosedContracts {
		disclosedContract, err := DisclosedContractToProto(contract)
		if err != nil {
			return nil, err
		}
		disclosedContracts = append(disclosedContracts, disclosedContract)
	}

	globalTokenSenderReceiverAddress, err := contracts.RawInstanceAddressFromString(resp.JSON200.RawInstanceAddress)
	if err != nil {
		return nil, fmt.Errorf("failed to parse GlobalTokenSenderReceiver address: %w", err)
	}

	return &TokenSenderReceiverDisclosure{
		ContractId:         resp.JSON200.ContractId,
		Address:            globalTokenSenderReceiverAddress,
		DisclosedContracts: disclosedContracts,
	}, nil
}

func postPerPartyRouterFactoryWithRetry(
	ctx context.Context,
	ccipAPIClient oapiCCIP.ClientWithResponsesInterface,
	partyId string,
) (*oapiCCIP.PostPerPartyRouterFactoryResponse, error) {
	const (
		retryDelay   = 200 * time.Millisecond
		retryTimeout = 10 * time.Second
	)

	request := oapiCCIP.CCIPPerPartyRouterFactoryRequest{
		PartyID: partyId, // Unused for now
	}
	deadline := time.Now().Add(retryTimeout)
	var lastResp *oapiCCIP.PostPerPartyRouterFactoryResponse
	var lastErr error

	for {
		resp, err := ccipAPIClient.PostPerPartyRouterFactoryWithResponse(ctx, request)
		if err == nil && resp.StatusCode() == http.StatusOK {
			return resp, nil
		}
		if err == nil && resp.StatusCode() < http.StatusInternalServerError {
			return resp, nil
		}
		lastResp = resp
		lastErr = err

		if time.Now().After(deadline) {
			if lastErr != nil {
				return nil, fmt.Errorf("failed to get per party router factory: %w", lastErr)
			}

			return lastResp, nil
		}

		timer := time.NewTimer(retryDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, fmt.Errorf("failed to get per party router factory: %w", ctx.Err())
		case <-timer.C:
		}
	}
}

func GetTokenPoolForToken(ctx context.Context, ccipAPIClient oapiCCIP.ClientWithResponsesInterface, token contracts.EncodedInstrumentID) (contracts.RawInstanceAddress, error) {
	resp, err := ccipAPIClient.GetTokenAdminRegistryTokenWithResponse(ctx, token.String())
	if err != nil {
		return contracts.RawInstanceAddress(""), fmt.Errorf("failed to get token pool for token: %w", err)
	}
	if resp.StatusCode() != http.StatusOK {
		return contracts.RawInstanceAddress(""), fmt.Errorf("unexpected status code: %d; response: %s", resp.StatusCode(), string(resp.Body))
	}

	tokenPoolAddress, err := contracts.RawInstanceAddressFromString(resp.JSON200.RawInstanceAddress)
	if err != nil {
		return contracts.RawInstanceAddress(""), fmt.Errorf("failed to parse token pool address: %w", err)
	}

	return tokenPoolAddress, nil
}

type CCIPExecuteDisclosure struct {
	ChoiceContext      splice_api_token_metadata_v1.ChoiceContext
	DisclosedContracts []*apiv2.DisclosedContract
	TokenPool          *contracts.RawInstanceAddress
}

func GetCCIPExecuteDisclosure(
	ctx context.Context,
	ccipAPIClient oapiCCIP.ClientWithResponsesInterface,
	encodedMessageHex string,
	receiver types.PARTY,
) (*CCIPExecuteDisclosure, error) {
	resp, err := ccipAPIClient.PostCCIPExecuteWithResponse(ctx, oapiCCIP.CCIPExecuteRequest{
		EncodedMessage: encodedMessageHex,
		Receiver:       string(receiver),
	})
	if err != nil {
		return nil, fmt.Errorf("error calling CCIPExecute: %w", err)
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d; response: %s", resp.StatusCode(), string(resp.Body))
	}

	var disclosedContracts []*apiv2.DisclosedContract
	for _, contract := range resp.JSON200.DisclosedContracts {
		disclosedContract, err := DisclosedContractToProto(contract)
		if err != nil {
			return nil, err
		}
		disclosedContracts = append(disclosedContracts, disclosedContract)
	}

	choiceContext, err := contracts.ChoiceContextFromData(resp.JSON200.ContextData)
	if err != nil {
		return nil, fmt.Errorf("failed to convert choice context: %w", err)
	}

	var tokenPool *contracts.RawInstanceAddress
	if resp.JSON200.TokenPool != nil {
		tp, err := contracts.RawInstanceAddressFromString(*resp.JSON200.TokenPool)
		if err != nil {
			return nil, fmt.Errorf("received invalid token pool raw instance address: %w", err)
		}
		tokenPool = &tp
	}

	return &CCIPExecuteDisclosure{
		ChoiceContext:      choiceContext,
		DisclosedContracts: disclosedContracts,
		TokenPool:          tokenPool,
	}, nil
}

type CCIPSendDisclosure struct {
	ChoiceContext      splice_api_token_metadata_v1.ChoiceContext
	DisclosedContracts []*apiv2.DisclosedContract
	CCVs               []string
	Executor           *string
	FeeTokenConfigCid  string
	// FeeTokenTransferFactoryCid is the fee token's transfer factory contract ID, empty if no
	// transfer factory is configured for the fee token on EDS.
	FeeTokenTransferFactoryCid string
	// FeeTokenTransferFactoryContext is the choice context returned by the fee token's transfer
	// factory, to be passed as the context of the fee token's ExtraArgs.
	FeeTokenTransferFactoryContext splice_api_token_metadata_v1.ChoiceContext
}

func GetCCIPSendDisclosure(
	ctx context.Context,
	ccipAPIClient oapiCCIP.ClientWithResponsesInterface,
	message oapiCommon.Message,
	senderRequiredCCVs []string,
	tokenPoolRequiredCCVs []string,
) (*CCIPSendDisclosure, error) {
	senderCCVs := make([]oapiCommon.RawOrHashedAddress, len(senderRequiredCCVs))
	for i, v := range senderRequiredCCVs {
		_ = senderCCVs[i].FromRawInstanceAddress(v)
	}
	tokenPoolCCVs := make([]oapiCommon.RawOrHashedAddress, len(tokenPoolRequiredCCVs))
	for i, v := range tokenPoolRequiredCCVs {
		_ = tokenPoolCCVs[i].FromRawInstanceAddress(v)
	}

	resp, err := ccipAPIClient.PostCCIPSendWithResponse(ctx, oapiCCIP.CCIPSendRequest{
		Message:               message,
		SenderRequiredCCVs:    &senderCCVs,
		TokenPoolRequiredCCVs: &tokenPoolCCVs,
	})
	if err != nil {
		return nil, fmt.Errorf("error calling CCIPSend: %w", err)
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d; response: %s", resp.StatusCode(), string(resp.Body))
	}

	var disclosedContracts []*apiv2.DisclosedContract
	for _, contract := range resp.JSON200.DisclosedContracts {
		disclosedContract, err := DisclosedContractToProto(contract)
		if err != nil {
			return nil, err
		}
		disclosedContracts = append(disclosedContracts, disclosedContract)
	}

	choiceContext, err := contracts.ChoiceContextFromData(resp.JSON200.ContextData)
	if err != nil {
		return nil, fmt.Errorf("failed to convert choice context: %w", err)
	}

	ccvs := make([]string, len(resp.JSON200.Ccvs))
	for i, ccv := range resp.JSON200.Ccvs {
		ccvs[i], _ = ccv.AsRawInstanceAddress()
	}

	var executor *string
	if resp.JSON200.Executor != nil {
		executorAddr, _ := resp.JSON200.Executor.AsRawInstanceAddress()
		executor = &executorAddr
	}

	var feeTokenTransferFactoryContext splice_api_token_metadata_v1.ChoiceContext
	if resp.JSON200.FeeTokenTransferFactoryContext != nil {
		feeTokenTransferFactoryContext, err = contracts.ChoiceContextFromData(*resp.JSON200.FeeTokenTransferFactoryContext)
		if err != nil {
			return nil, fmt.Errorf("failed to convert fee token transfer factory context: %w", err)
		}
	}

	var feeTokenTransferFactoryCid string
	if resp.JSON200.FeeTokenTransferFactoryCid != nil {
		feeTokenTransferFactoryCid = *resp.JSON200.FeeTokenTransferFactoryCid
	}

	return &CCIPSendDisclosure{
		ChoiceContext:                  choiceContext,
		DisclosedContracts:             disclosedContracts,
		CCVs:                           ccvs,
		Executor:                       executor,
		FeeTokenConfigCid:              resp.JSON200.FeeTokenConfigCid,
		FeeTokenTransferFactoryCid:     feeTokenTransferFactoryCid,
		FeeTokenTransferFactoryContext: feeTokenTransferFactoryContext,
	}, nil
}

// CheckReceiverVetting calls the CCIP API's receiver vetting check for the given
// receiver party. It fails the test on request errors, unexpected status codes,
// and unmarshalling failures; a 200 response is returned as-is, with Valid
// indicating the vetting check's verdict.
func CheckReceiverVetting(
	ctx context.Context,
	ccipAPIClient oapiCCIP.ClientWithResponsesInterface,
	receiverPartyId string,
) (*oapiCCIP.CCIPReceiverCheckResponse, error) {
	resp, err := ccipAPIClient.PostCCIPReceiverCheckWithResponse(ctx, oapiCCIP.CCIPReceiverCheckRequest{
		Receiver: receiverPartyId,
	})
	if err != nil {
		return nil, fmt.Errorf("error calling PostCCIPReceiverCheck: %w", err)
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d; response: %s", resp.StatusCode(), string(resp.Body))
	}

	return resp.JSON200, nil
}
