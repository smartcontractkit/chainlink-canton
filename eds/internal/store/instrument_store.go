package store

import (
	"context"
	"fmt"
	"sync"

	apiv2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2"
	"github.com/rs/zerolog"
	"golang.org/x/exp/maps"
	"google.golang.org/protobuf/proto"

	"github.com/smartcontractkit/go-daml/pkg/service/ledger"
	"github.com/smartcontractkit/go-daml/pkg/types"

	"github.com/smartcontractkit/chainlink-canton/contracts/v2/bindings/generated/splice/splice_api_token_holding_v1"
)

type InstrumentHoldingStore struct {
	logger zerolog.Logger

	stream  *BackfilledStream
	filters FiltersByParty

	mux sync.RWMutex
	// InstrumentId -> Party -> ContractId -> Holding
	holdings        map[splice_api_token_holding_v1.InstrumentId]map[types.PARTY]map[types.CONTRACT_ID]*apiv2.ActiveContract
	activeContracts map[types.CONTRACT_ID]splice_api_token_holding_v1.HoldingView
}

func NewInstrumentHoldingStore(
	logger zerolog.Logger,
	updateService apiv2.UpdateServiceClient,
	stateService apiv2.StateServiceClient,
	metrics Metrics,
) *InstrumentHoldingStore {
	logger = logger.With().Str("component", "InstrumentHoldingStore").Logger()
	s := &InstrumentHoldingStore{
		logger: zerolog.Logger{},
		stream: &BackfilledStream{
			logger:        logger,
			metrics:       metrics,
			updateService: updateService,
			stateService:  stateService,
		},
		filters: make(FiltersByParty),
		mux:     sync.RWMutex{},
	}

	return s
}

func (s *InstrumentHoldingStore) RegisterParty(parties ...string) {
	for _, party := range parties {
		s.filters[party] = &apiv2.Filters{
			Cumulative: []*apiv2.CumulativeFilter{
				{
					IdentifierFilter: &apiv2.CumulativeFilter_InterfaceFilter{InterfaceFilter: &apiv2.InterfaceFilter{
						InterfaceId: &apiv2.Identifier{
							PackageId:  "#splice-api-token-holding-v1",
							ModuleName: "Splice.Api.Token.HoldingV1",
							EntityName: "Holding",
						},
						IncludeInterfaceView:    true,
						IncludeCreatedEventBlob: true,
					}},
				},
			},
		}
	}
}

func (s *InstrumentHoldingStore) Run(ctx context.Context, streamConfig StreamConfig, opts ...RunOption) error {
	options := &runOptions{}
	for _, opt := range opts {
		opt(options)
	}

	s.mux.Lock()
	s.holdings = make(map[splice_api_token_holding_v1.InstrumentId]map[types.PARTY]map[types.CONTRACT_ID]*apiv2.ActiveContract)
	s.activeContracts = make(map[types.CONTRACT_ID]splice_api_token_holding_v1.HoldingView)
	s.mux.Unlock()

	// This store finds a pool's holdings by watching a specific owner party (RegisterParty).
	// If no pool owner has been registered, there's nothing to watch for - and the ledger
	// rejects a stream with an empty party filter anyway - so just skip it. This is normal for
	// pool types that don't need holdings (e.g. burn/mint pools mint/burn, they don't hold).
	if len(s.filters) == 0 {
		s.logger.Info().Msg("no parties registered, instrument holding store will not stream")
		if options.onBackfillCompleted != nil {
			options.onBackfillCompleted()
		}

		return nil
	}

	return s.stream.Run(ctx, s.filters, streamConfig, s.onActiveContract, s.onCreatedEvent, s.onArchivedEvent, nil, options.onBackfillCompleted)
}

func (s *InstrumentHoldingStore) GetHolding(party types.PARTY, instrumentId splice_api_token_holding_v1.InstrumentId) ([]*apiv2.ActiveContract, bool) {
	s.mux.RLock()
	defer s.mux.RUnlock()

	instrumentHoldings, ok := s.holdings[instrumentId]
	if !ok {
		return nil, false
	}
	partyHoldings, ok := instrumentHoldings[party]
	if !ok {
		return nil, false
	}
	holdings := maps.Values(partyHoldings)

	// Clone all holdings before returning them
	out := make([]*apiv2.ActiveContract, len(holdings))
	for i, holding := range holdings {
		out[i] = proto.CloneOf(holding)
	}

	return out, true
}

func (s *InstrumentHoldingStore) ListHoldings(instrumentId splice_api_token_holding_v1.InstrumentId) ([]*apiv2.ActiveContract, error) {
	s.mux.RLock()
	defer s.mux.RUnlock()

	instrumentHoldings, ok := s.holdings[instrumentId]
	if !ok {
		return []*apiv2.ActiveContract{}, nil
	}

	holdings := make([]*apiv2.ActiveContract, 0)
	for _, partyHoldings := range instrumentHoldings {
		for _, holding := range partyHoldings {
			holdings = append(holdings, proto.CloneOf(holding)) // Clone each holding before adding to the list
		}
	}

	return holdings, nil
}

func (s *InstrumentHoldingStore) onActiveContract(ctx context.Context, activeContract *apiv2.ActiveContract) error {
	holdingViews, err := GetHoldingViews(activeContract.GetCreatedEvent())
	if err != nil {
		s.logger.Err(err).Str("contractID", activeContract.GetCreatedEvent().GetContractId()).Msg("Failed to get HoldingViews for active contract in onActiveContract handler")
		return fmt.Errorf("failed to get HoldingViews for contract %q: %w", activeContract.GetCreatedEvent().GetContractId(), err)
	}

	s.mux.Lock()
	for _, view := range holdingViews {
		instrumentHoldings := s.holdings[view.InstrumentId]
		if instrumentHoldings == nil {
			instrumentHoldings = make(map[types.PARTY]map[types.CONTRACT_ID]*apiv2.ActiveContract)
		}

		partyHoldings := instrumentHoldings[view.Owner]
		if partyHoldings == nil {
			partyHoldings = make(map[types.CONTRACT_ID]*apiv2.ActiveContract)
		}

		s.activeContracts[types.CONTRACT_ID(activeContract.GetCreatedEvent().GetContractId())] = view
		partyHoldings[types.CONTRACT_ID(activeContract.GetCreatedEvent().GetContractId())] = proto.CloneOf(activeContract) // Create a copy of the ActiveContract
		instrumentHoldings[view.Owner] = partyHoldings
		s.holdings[view.InstrumentId] = instrumentHoldings
	}
	s.mux.Unlock()

	return nil
}

func (s *InstrumentHoldingStore) onCreatedEvent(ctx context.Context, transaction *apiv2.Transaction, createdEvent *apiv2.CreatedEvent) error {
	holdingViews, err := GetHoldingViews(createdEvent)
	if err != nil {
		s.logger.Debug().Err(err).Str("contractID", createdEvent.GetContractId()).Msg("Failed to get HoldingViews for active contract in onCreatedEvent handler")
		return fmt.Errorf("failed to get HoldingViews for contract %q: %w", createdEvent.GetContractId(), err)
	}

	s.mux.Lock()
	for _, view := range holdingViews {
		instrumentHoldings := s.holdings[view.InstrumentId]
		if instrumentHoldings == nil {
			instrumentHoldings = make(map[types.PARTY]map[types.CONTRACT_ID]*apiv2.ActiveContract)
		}

		partyHoldings := instrumentHoldings[view.Owner]
		if partyHoldings == nil {
			partyHoldings = make(map[types.CONTRACT_ID]*apiv2.ActiveContract)
		}

		s.activeContracts[types.CONTRACT_ID(createdEvent.GetContractId())] = view
		partyHoldings[types.CONTRACT_ID(createdEvent.GetContractId())] = &apiv2.ActiveContract{
			CreatedEvent:        proto.CloneOf(createdEvent), // Create a copy of the CreatedEvent
			SynchronizerId:      transaction.GetSynchronizerId(),
			ReassignmentCounter: 0,
		}
		instrumentHoldings[view.Owner] = partyHoldings
		s.holdings[view.InstrumentId] = instrumentHoldings
	}
	s.mux.Unlock()

	return nil
}

func (s *InstrumentHoldingStore) onArchivedEvent(ctx context.Context, _ *apiv2.Transaction, archivedEvent *apiv2.ArchivedEvent) error {
	s.mux.Lock()
	defer s.mux.Unlock()

	holdingView, ok := s.activeContracts[types.CONTRACT_ID(archivedEvent.GetContractId())]
	if !ok {
		return fmt.Errorf("archived event for contract %v with no active contract record", archivedEvent.GetContractId())
	}
	instrumentHoldings, ok := s.holdings[holdingView.InstrumentId]
	if !ok {
		return fmt.Errorf("archived event for contract %v with no holdings for instrument %v for owner %v", archivedEvent.GetContractId(), holdingView.InstrumentId, holdingView.Owner)
	}
	partyHoldings, ok := instrumentHoldings[holdingView.Owner]
	if !ok {
		return fmt.Errorf("archived event for contract %v with no holdings for owner %v", archivedEvent.GetContractId(), holdingView.Owner)
	}
	delete(s.activeContracts, types.CONTRACT_ID(archivedEvent.GetContractId()))
	delete(partyHoldings, types.CONTRACT_ID(archivedEvent.GetContractId()))
	instrumentHoldings[holdingView.Owner] = partyHoldings
	s.holdings[holdingView.InstrumentId] = instrumentHoldings

	return nil
}

// GetHoldingViews parses the Splice.Api.Token.HoldingV1.Holding interface views of a created event.
// It returns no views when the contract does not implement the Holding interface.
func GetHoldingViews(createdEvent *apiv2.CreatedEvent) ([]splice_api_token_holding_v1.HoldingView, error) {
	var holdingViews []splice_api_token_holding_v1.HoldingView
	for _, interfaceView := range createdEvent.GetInterfaceViews() {
		// PackageId seems to be the hashed package ID, not the human-readable one.
		// We probably shouldn't check against a specific hash, so we ignore that part of the interface ID.
		if interfaceView.GetInterfaceId().GetModuleName() == "Splice.Api.Token.HoldingV1" &&
			interfaceView.GetInterfaceId().GetEntityName() == "Holding" {
			var holdingView splice_api_token_holding_v1.HoldingView
			if err := ledger.RecordToStruct(interfaceView.GetViewValue(), &holdingView); err != nil {
				return nil, fmt.Errorf("failed to parse HoldingView: %w", err)
			}
			holdingViews = append(holdingViews, holdingView)
		}
	}

	return holdingViews, nil
}
