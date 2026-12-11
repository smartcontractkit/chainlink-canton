package sourcereader

// Duplicated from github.com/smartcontractkit/chainlink-canton/deployment/utils/operations/contract
// (only the WithoutCreatedEventBlob variant is needed here) to keep this module free of
// root-module dependencies.

import (
	"context"
	"errors"
	"fmt"
	"io"

	apiv2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2"
	"github.com/smartcontractkit/go-daml/pkg/types"

	"github.com/smartcontractkit/chainlink-canton/contracts/v2"
)

// filtersByPartyForTemplate builds a FiltersByParty map with the same template filter on each party.
// GetActiveContracts returns the union of active contracts visible to any listed party.
func filtersByPartyForTemplate(parties []string, packageID, moduleName, entityName string, includeCreatedEventBlob bool) map[string]*apiv2.Filters {
	templateFilters := &apiv2.Filters{
		Cumulative: []*apiv2.CumulativeFilter{
			{
				IdentifierFilter: &apiv2.CumulativeFilter_TemplateFilter{
					TemplateFilter: &apiv2.TemplateFilter{
						TemplateId: &apiv2.Identifier{
							PackageId:  packageID,
							ModuleName: moduleName,
							EntityName: entityName,
						},
						IncludeCreatedEventBlob: includeCreatedEventBlob,
					},
				},
			},
		},
	}
	filtersByParty := make(map[string]*apiv2.Filters, len(parties))
	for _, party := range parties {
		filtersByParty[party] = templateFilters
	}

	return filtersByParty
}

// findActiveContractByInstanceAddressWithoutCreatedEventBlob resolves a contract by Canton instance
// address (hex of instanceId bytes) without requesting the raw CreatedEventBlob, roughly halving the
// response size for large contracts. Use it when the result is only inspected (create arguments,
// signatories) and never submitted for an exercise: submissions need the blob to build explicit
// disclosures.
//
// It queries the ACS at ledger end, filtering by template and by every party in parties. A match is
// accepted when the created event's instanceId and sole signatory produce the same InstanceAddress
// as the target. Returns an error when parties is empty, when no contract matches, or when more
// than one distinct contract matches the same instance address.
func findActiveContractByInstanceAddressWithoutCreatedEventBlob(ctx context.Context, stateService apiv2.StateServiceClient, parties []string, templateId string, instanceAddress contracts.InstanceAddress) (*apiv2.ActiveContract, error) {
	if len(parties) == 0 {
		return nil, fmt.Errorf("at least one query party is required")
	}

	ledgerEndResp, err := stateService.GetLedgerEnd(ctx, &apiv2.GetLedgerEndRequest{})
	if err != nil {
		return nil, fmt.Errorf("failed to get ledger end: %w", err)
	}

	// Parse template ID to get package ID, module name, and entity name
	packageID, moduleName, entityName, err := contracts.ParseTemplateIDFromString(templateId)
	if err != nil {
		return nil, fmt.Errorf("failed to parse template ID: %w", err)
	}

	activeContractsResp, err := stateService.GetActiveContracts(ctx, &apiv2.GetActiveContractsRequest{
		ActiveAtOffset: ledgerEndResp.GetOffset(),
		EventFormat: &apiv2.EventFormat{
			FiltersByParty: filtersByPartyForTemplate(parties, packageID, moduleName, entityName, false),
			Verbose:        true,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get active contracts: %w", err)
	}
	defer activeContractsResp.CloseSend()

	var activeContract *apiv2.ActiveContract
	seenContractIDs := make(map[string]struct{})
	for {
		activeContractResp, err := activeContractsResp.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}

			return nil, fmt.Errorf("failed to receive active contracts: %w", err)
		}

		if c, ok := activeContractResp.GetContractEntry().(*apiv2.GetActiveContractsResponse_ActiveContract); ok {
			contractID := c.ActiveContract.GetCreatedEvent().GetContractId()
			if _, seen := seenContractIDs[contractID]; seen {
				continue
			}
			createArguments := c.ActiveContract.GetCreatedEvent().GetCreateArguments()
			if createArguments == nil {
				continue
			}

			var contractInstanceId string
			for _, field := range createArguments.GetFields() {
				if field.GetLabel() == "instanceId" {
					contractInstanceId = field.GetValue().GetText()
					break
				}
			}
			if contractInstanceId == "" {
				continue
			}

			// Get signatory of contract and compute instance address, then compare with the provided instance address
			instanceID := contracts.InstanceID(contractInstanceId)
			signatories := c.ActiveContract.GetCreatedEvent().GetSignatories()
			if len(signatories) != 1 {
				continue
			}
			gotAddress := instanceID.RawInstanceAddress(types.PARTY(signatories[0])).InstanceAddress()

			if instanceAddress != gotAddress {
				continue
			}

			if activeContract != nil {
				return nil, fmt.Errorf("multiple active contracts found for InstanceAddress %s", instanceAddress.String())
			}
			seenContractIDs[contractID] = struct{}{}
			activeContract = c.ActiveContract
		}
	}

	if activeContract == nil {
		return nil, fmt.Errorf("no active contract found for InstanceAddress %s", instanceAddress.String())
	}

	return activeContract, nil
}
