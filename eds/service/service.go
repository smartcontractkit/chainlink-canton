package service

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"google.golang.org/grpc"

	chainsel "github.com/smartcontractkit/chain-selectors"
	"github.com/smartcontractkit/chainlink-common/pkg/beholder"
	"github.com/smartcontractkit/chainlink-deployments-framework/chain/canton"
	"github.com/smartcontractkit/chainlink-deployments-framework/chain/canton/provider"

	oapiCCIP "github.com/smartcontractkit/chainlink-canton/eds/api/ccip"
	oapiCCV "github.com/smartcontractkit/chainlink-canton/eds/api/ccv"
	oapiExecutor "github.com/smartcontractkit/chainlink-canton/eds/api/executor"
	oapiGlobal "github.com/smartcontractkit/chainlink-canton/eds/api/global"
	oapiTokenPool "github.com/smartcontractkit/chainlink-canton/eds/api/tokenpool"
	edsCommon "github.com/smartcontractkit/chainlink-canton/eds/common"
	"github.com/smartcontractkit/chainlink-canton/eds/config"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/ccip"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/ccv"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/executor"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/global"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/middleware"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/token_standard"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/tokenpool"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/api/tokenpool/factory"
	oapiTokenMetadataV1 "github.com/smartcontractkit/chainlink-canton/eds/internal/openapi/tokenMetadataV1"
	oapiTransferInstruction "github.com/smartcontractkit/chainlink-canton/eds/internal/openapi/transferInstructionV1"
	"github.com/smartcontractkit/chainlink-canton/eds/internal/store"
	"github.com/smartcontractkit/chainlink-canton/eds/monitoring"
)

func RunEDS(ctx context.Context, logger zerolog.Logger, cfg *config.Config) error {
	logger = logger.With().Str("component", "RunEDS").Logger()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	cfg, err := config.DefaultConfig().Merge(cfg)
	if err != nil {
		return fmt.Errorf("failed to merge config: %w", err)
	}

	// Validate config
	if err := cfg.Validate(); err != nil {
		return err
	}

	chainSelector, err := strconv.ParseUint(cfg.ChainSelector, 10, 64)
	if err != nil {
		return fmt.Errorf("failed to parse chain selector: %w", err)
	}
	chainDetails, err := chainsel.GetChainDetails(chainSelector)
	if err != nil {
		return fmt.Errorf("failed to get chain details: %w", err)
	}

	// Set up monitoring
	var metrics edsCommon.EDSMetricLabeler
	if cfg.Monitoring.Enabled {
		metrics, err = monitoring.InitBeholderMonitoring(beholder.Config{
			InsecureConnection:       cfg.Monitoring.Beholder.InsecureConnection,
			CACertFile:               cfg.Monitoring.Beholder.CACertFile,
			OtelExporterGRPCEndpoint: cfg.Monitoring.Beholder.OtelExporterGRPCEndpoint,
			OtelExporterHTTPEndpoint: cfg.Monitoring.Beholder.OtelExporterHTTPEndpoint,
			LogStreamingEnabled:      cfg.Monitoring.Beholder.LogStreamingEnabled,
			MetricReaderInterval:     time.Second * time.Duration(cfg.Monitoring.Beholder.MetricReaderInterval),
			TraceSampleRatio:         cfg.Monitoring.Beholder.TraceSampleRatio,
			TraceBatchTimeout:        time.Second * time.Duration(cfg.Monitoring.Beholder.TraceBatchTimeout),
		})
		if err != nil {
			return fmt.Errorf("failed to initialize Beholder monitoring: %w", err)
		}
	} else {
		metrics = monitoring.NoopEDSMetricLabeler{}
	}

	authProvider, err := cfg.Node.AuthConfig.NewProvider(ctx)
	if err != nil {
		return fmt.Errorf("auth config: %w", err)
	}
	chain, err := provider.NewRPCChainProvider(chainDetails.ChainSelector, provider.RPCChainProviderConfig{
		Participants: []provider.ParticipantConfig{
			{
				JSONLedgerAPIURL: "", // not used
				GRPCLedgerAPIURL: cfg.Node.URL,
				AdminAPIURL:      "", // not used
				ValidatorAPIURL:  "", // not used
				// The Ledger API delivers one transaction (or one active-contract entry)
				// per message, repeating a contract's payload for every representation
				// requested. Bound the accepted message size explicitly so every update
				// the participant can emit for our subscriptions is receivable; see
				// config.DefaultMaxGRPCRecvMsgSizeBytes for the derivation.
				DialOptions: []grpc.DialOption{
					grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(cfg.Node.MaxGRPCRecvMsgSizeBytes)),
				},
				UserID:       cfg.Node.AuthConfig.UserID,
				PartyID:      "party-id", // not used, will be taken from contract config instead
				AuthProvider: authProvider,
			},
		},
	}).Initialize(ctx)
	if err != nil {
		return fmt.Errorf("failed to initialize RPC chain: %w", err)
	}
	cantonChain := chain.(*canton.Chain)

	// Stores
	backfillWaitGroup := sync.WaitGroup{}
	activeContractStore := store.NewActiveContractStore(
		logger,
		cantonChain.Participants[0].LedgerServices.Update,
		cantonChain.Participants[0].LedgerServices.State,
		metrics.With("store", "ActiveContractStore"),
	)
	instrumentHoldingStore := store.NewInstrumentHoldingStore(
		logger,
		cantonChain.Participants[0].LedgerServices.Update,
		cantonChain.Participants[0].LedgerServices.State,
		metrics.With("store", "InstrumentHoldingStore"),
	)

	// Create HTTP Server
	router := gin.Default()
	router.Use(
		middleware.RequestMonitoringMiddleware(metrics),
		middleware.RequestSizeLimiterMiddleware(cfg.Server.MaxRequestSizeBytes),
	)

	// errChan carries fatal errors from the background services (stores, pool discovery,
	// HTTP server) to the selects below. It must be buffered so the FIRST fatal error
	// remains available until a select consumes it: a service failing while no select is
	// receiving (e.g. an oversized ledger update failing a store right after the
	// goroutines are started, before the startup select is reached) would otherwise have
	// its error dropped by the non-blocking send, leaving EDS hanging on startup (the
	// backfill wait never completes) or serving stale data without any fatal signal.
	errChan := make(chan error, 1)
	var globalAddressFilters []global.InstanceAddressFilter
	var poolDiscoveryService *PoolDiscoveryService

	if cfg.CCIPAPIConfig.Enabled {
		ccipAPIServer, err := ccip.NewServer(ctx, logger, activeContractStore, cantonChain.Participants[0].LedgerServices.InteractiveSubmission, cfg.CCIPAPIConfig, factory.WithMetrics(metrics))
		if err != nil {
			return fmt.Errorf("failed to create CCIP API: %w", err)
		}
		oapiCCIP.RegisterHandlers(router, ccipAPIServer)
		globalAddressFilters = append(globalAddressFilters, ccipAPIServer)
	}
	if cfg.CCVAPIConfig.Enabled {
		ccvAPIServer, err := ccv.NewServer(ctx, logger, activeContractStore, cfg.CCVAPIConfig)
		if err != nil {
			return fmt.Errorf("failed to create CCV API: %w", err)
		}
		oapiCCV.RegisterHandlers(router, ccvAPIServer)
		globalAddressFilters = append(globalAddressFilters, ccvAPIServer)
	}
	if cfg.ExecutorAPIConfig.Enabled {
		executorAPIServer, err := executor.NewServer(ctx, logger, activeContractStore, cfg.ExecutorAPIConfig)
		if err != nil {
			return fmt.Errorf("failed to create Executor API: %w", err)
		}
		oapiExecutor.RegisterHandlers(router, executorAPIServer)
		globalAddressFilters = append(globalAddressFilters, executorAPIServer)
	}
	if cfg.TokenPoolAPIConfig.Enabled {
		tokenPoolAPIServer, err := tokenpool.NewServer(ctx, logger, activeContractStore, instrumentHoldingStore, cfg.TokenPoolAPIConfig, factory.WithMetrics(metrics))
		if err != nil {
			return fmt.Errorf("failed to create TokenPool API: %w", err)
		}
		oapiTokenPool.RegisterHandlers(router, tokenPoolAPIServer)
		globalAddressFilters = append(globalAddressFilters, tokenPoolAPIServer)

		// Registry-observer party discovers pools that name it as an observer - it is never
		// a pool's owner party, which is separate and per-pool.
		if cfg.RegistryAPIConfig.Enabled {
			poolDiscoveryService = NewPoolDiscoveryService(logger, activeContractStore, tokenPoolAPIServer, cfg.RegistryAPIConfig)
		}

		// Run instrument holding store in the background
		// This should only be run if the TokenPool API is enabled, as it will fail if no filters are specified.
		backfillWaitGroup.Add(1)
		go func(errChan chan<- error) {
			logger.Info().Msg("starting instrument holding store")
			err := instrumentHoldingStore.Run(ctx, store.DefaultStreamConfig(), store.WithOnBackfillCompleted(func() {
				logger.Info().Msg("instrument holding store backfill completed")
				backfillWaitGroup.Done()
			}))
			if err != nil {
				reportServiceError(errChan, fmt.Errorf("failed to run instrument holding store: %w", err), "Instrument holding store", logger)
			}
		}(errChan)
	}
	if cfg.TokenStandardAPIConfig.Enabled {
		tokenStandardAPIServer, err := token_standard.NewServer(ctx, logger, activeContractStore, instrumentHoldingStore, cfg.TokenStandardAPIConfig)
		if err != nil {
			return fmt.Errorf("failed to create TokenStandard API: %w", err)
		}
		oapiTokenMetadataV1.RegisterHandlers(router, tokenStandardAPIServer)
		oapiTransferInstruction.RegisterHandlers(router, tokenStandardAPIServer)
		globalAddressFilters = append(globalAddressFilters, tokenStandardAPIServer)
	}

	// Global API
	// Passing all configured API implementations as filters, as the Global API should only return disclosures for
	// addresses that are already returned as part of the other API implementations.
	globalAPIServer, err := global.NewServer(ctx, logger, activeContractStore, cfg.GlobalAPIConfig, globalAddressFilters...)
	if err != nil {
		return fmt.Errorf("failed to create Global API: %w", err)
	}
	oapiGlobal.RegisterHandlers(router, globalAPIServer)

	// Run update store in the background
	backfillWaitGroup.Add(1)
	go func(errChan chan<- error) {
		logger.Info().Msg("starting active contract store")
		err := activeContractStore.Run(ctx, store.DefaultStreamConfig(), store.WithOnBackfillCompleted(func() {
			logger.Info().Msg("active contract store backfill completed")
			backfillWaitGroup.Done()

			// Start pool discovery after backfill completes
			if poolDiscoveryService != nil {
				go func() {
					logger.Info().Msg("starting pool discovery service")
					if err := poolDiscoveryService.Watch(ctx); err != nil {
						reportServiceError(errChan, fmt.Errorf("pool discovery service error: %w", err), "Pool discovery service", logger)
					}
				}()
			}
		}))
		if err != nil {
			reportServiceError(errChan, fmt.Errorf("failed to run active contract store: %w", err), "Active contract store", logger)
		}
	}(errChan)

	// Wait for backfill of all stores to be completed
	backfillCompleted := make(chan struct{})
	go func() {
		backfillWaitGroup.Wait()
		close(backfillCompleted)
	}()
	select {
	case <-backfillCompleted:
		logger.Info().Msg("all stores backfill completed, server is fully operational")
	case err := <-errChan:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}

	// MaxHeaderBytes bounds the request line and header size instead of Go's 1 MiB default,
	// so oversized request lines (e.g. huge HTTP method tokens) are rejected before any
	// middleware runs on them.
	const maxHeaderBytes = 64 * 1024

	s := &http.Server{
		Handler:        router,
		Addr:           fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port),
		ReadTimeout:    15 * time.Second,
		WriteTimeout:   15 * time.Second,
		IdleTimeout:    60 * time.Second,
		MaxHeaderBytes: maxHeaderBytes,
		BaseContext:    func(_ net.Listener) context.Context { return ctx },
	}

	// Run server in the background
	go func() {
		logger.Info().Msg("starting server")
		if serveErr := s.ListenAndServe(); serveErr != nil {
			reportServiceError(errChan, fmt.Errorf("failed to run server: %w", serveErr), "HTTP server", logger)
		}
	}()

	// RunEDS has two conditions under which it terminates:
	// 1. An unexpected error is returned by one of the background processes (active contract store, instrument holding store, or HTTP server)
	//    and sent on errChan, in which case it immediately closes the HTTP server and returns the error that lead to the shutdown.
	// 2. The provided context is cancelled by the caller, in which case we trigger a graceful shutdown of the HTTP server to wait for all
	//    in-flight requests to complete.
	select {
	case err := <-errChan:
		logger.Err(err).Msg("Unexpected error received. Shutting down immediately.")
		if closeErr := s.Close(); closeErr != nil {
			logger.Err(closeErr).Msg("Failed to close HTTP server.")
		}

		return fmt.Errorf("unexpected error received: %w", err)
	case <-ctx.Done():
		logger.Info().Msg("Context cancelled. Shutting down server gracefully with a timeout of 20s...")

		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), time.Second*20) // Higher than read & write timeouts to allow in-flight requests to complete
		defer shutdownCancel()

		if err := s.Shutdown(shutdownCtx); err != nil {
			logger.Warn().Err(err).Msg("Server shutdown encountered an error.")
			return fmt.Errorf("server shutdown: %w", err)
		}
		logger.Info().Msg("Server shutdown complete.")

		return ctx.Err()
	}
}

// reportServiceError reports a terminal error from a RunEDS background service. The send
// is non-blocking so a service never leaks a goroutine after RunEDS has returned; the
// error channel is buffered, so the first fatal error is reliably kept for RunEDS's
// selects even when it is raised while no select is receiving (the startup race), and
// only superseded errors are dropped with a warning.
func reportServiceError(errChan chan<- error, err error, component string, logger zerolog.Logger) {
	select {
	case errChan <- err:
	default:
		logger.Warn().Err(err).Msg(component + " encountered an error that could not be handled, likely due to a pending shutdown.")
	}
}
