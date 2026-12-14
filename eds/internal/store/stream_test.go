package store

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"time"

	apiv2 "github.com/digital-asset/dazl-client/v8/go/api/com/daml/ledger/api/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/smartcontractkit/chainlink-canton/eds/monitoring"
)

// fakeUpdateService fakes apiv2.UpdateServiceClient; only GetUpdates is wired.
type fakeUpdateService struct {
	getUpdates func(ctx context.Context, in *apiv2.GetUpdatesRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetUpdatesResponse], error)
}

func (f *fakeUpdateService) GetUpdates(ctx context.Context, in *apiv2.GetUpdatesRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetUpdatesResponse], error) {
	return f.getUpdates(ctx, in, opts...)
}

func (f *fakeUpdateService) GetUpdateByOffset(ctx context.Context, in *apiv2.GetUpdateByOffsetRequest, opts ...grpc.CallOption) (*apiv2.GetUpdateResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeUpdateService) GetUpdateById(ctx context.Context, in *apiv2.GetUpdateByIdRequest, opts ...grpc.CallOption) (*apiv2.GetUpdateResponse, error) {
	return nil, errors.New("not implemented")
}

// fakeStream fakes grpc.ServerStreamingClient with a canned Recv.
type fakeStream struct {
	grpc.ClientStream // embedded to satisfy the interface; unused by the stream code
	recv              func() (*apiv2.GetUpdatesResponse, error)
}

func (f *fakeStream) Recv() (*apiv2.GetUpdatesResponse, error) { return f.recv() }

func (f *fakeStream) CloseSend() error { return nil }

// A stream that immediately fails like the production 404 (Unimplemented on Recv)
// must fail closed after MaxEmptyReconnects incarnations instead of looping forever.
func TestStreamFailsClosedAfterEmptyReconnects(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	svc := &fakeUpdateService{getUpdates: func(ctx context.Context, in *apiv2.GetUpdatesRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetUpdatesResponse], error) {
		calls.Add(1)
		return &fakeStream{recv: func() (*apiv2.GetUpdatesResponse, error) {
			return nil, status.Error(codes.Unimplemented, `unexpected HTTP status code received from server: 404 (Not Found)`)
		}}, nil
	}}
	s := &BackfilledStream{logger: zerolog.Nop(), metrics: monitoring.NoopEDSMetricLabeler{}, updateService: svc}

	cfg := DefaultStreamConfig()
	cfg.MaxEmptyReconnects = 3
	cfg.MaxDisconnected = 0 // isolate the empty-reconnect counter

	err := s.stream(context.Background(), 0, FiltersByParty{}, cfg, nil, nil, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "without becoming live")
	assert.Equal(t, int32(3), calls.Load(), "must stop after exactly MaxEmptyReconnects reconnects")
}

// Receiving updates resets the budget: ten incarnations that each deliver one
// update must never trip it, even though MaxEmptyReconnects is 3.
func TestStreamBudgetResetsOnUpdates(t *testing.T) {
	t.Parallel()
	var served atomic.Int32
	svc := &fakeUpdateService{getUpdates: func(ctx context.Context, in *apiv2.GetUpdatesRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetUpdatesResponse], error) {
		if served.Load() >= 10 {
			// Participant stops accepting streams: the connect retry loop then
			// runs until the test context expires, so the served count is exact.
			return nil, status.Error(codes.Unavailable, "participant down")
		}
		served.Add(1)
		first := true

		return &fakeStream{recv: func() (*apiv2.GetUpdatesResponse, error) {
			if first {
				first = false
				return &apiv2.GetUpdatesResponse{Update: &apiv2.GetUpdatesResponse_Transaction{Transaction: &apiv2.Transaction{Offset: 1}}}, nil
			}

			return nil, io.EOF
		}}, nil
	}}
	s := &BackfilledStream{logger: zerolog.Nop(), metrics: monitoring.NoopEDSMetricLabeler{}, updateService: svc}

	cfg := DefaultStreamConfig()
	cfg.MaxEmptyReconnects = 3
	cfg.MaxDisconnected = 0 // keep the connect retry loop running until the context expires

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	err := s.stream(ctx, 0, FiltersByParty{}, cfg, nil, nil, nil)
	require.Error(t, err)
	require.ErrorIs(t, err, context.DeadlineExceeded) // stopped by the test, not by the budget
	assert.Equal(t, int32(10), served.Load(), "budget must reset on every update")
}

// Reconnects that stay open longer than the liveness grace must not drain
// the empty-reconnect budget, even without any updates: the stream was
// demonstrably live. This is what keeps quiet ledgers (e.g. reconnects on
// token rotation) from tripping the fail-closed policy.
func TestStreamBudgetResetsOnQuietLiveStreams(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	svc := &fakeUpdateService{getUpdates: func(ctx context.Context, in *apiv2.GetUpdatesRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetUpdatesResponse], error) {
		calls.Add(1)
		return &fakeStream{recv: func() (*apiv2.GetUpdatesResponse, error) {
			// Stay open (and quiet) beyond the liveness grace, then the
			// server closes the stream.
			time.Sleep(200 * time.Millisecond)
			return nil, io.EOF
		}}, nil
	}}
	s := &BackfilledStream{logger: zerolog.Nop(), metrics: monitoring.NoopEDSMetricLabeler{}, updateService: svc}

	cfg := DefaultStreamConfig()
	cfg.MaxEmptyReconnects = 3
	cfg.MaxDisconnected = 0 // keep the connect retry loop running until the context expires
	cfg.BackoffMin = time.Millisecond
	cfg.BackoffMax = 5 * time.Millisecond
	cfg.LivenessGrace = 100 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := s.stream(ctx, 0, FiltersByParty{}, cfg, nil, nil, nil)
	require.ErrorIs(t, err, context.DeadlineExceeded) // stopped by the test, not by the budget
	assert.GreaterOrEqual(t, calls.Load(), int32(4), "budget must reset when incarnations survive the liveness grace")
}

// A participant that refuses all connections must fail closed after
// MaxDisconnected of retrying, not retry forever.
func TestStreamFailsClosedAfterDisconnected(t *testing.T) {
	t.Parallel()
	svc := &fakeUpdateService{getUpdates: func(ctx context.Context, in *apiv2.GetUpdatesRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetUpdatesResponse], error) {
		return nil, status.Error(codes.Unavailable, "connection refused")
	}}
	s := &BackfilledStream{logger: zerolog.Nop(), metrics: monitoring.NoopEDSMetricLabeler{}, updateService: svc}

	cfg := DefaultStreamConfig()
	cfg.MaxEmptyReconnects = 0 // isolate the disconnect timer
	cfg.MaxDisconnected = 50 * time.Millisecond
	cfg.BackoffMin = time.Millisecond
	cfg.BackoffMax = 5 * time.Millisecond

	start := time.Now()
	err := s.stream(context.Background(), 0, FiltersByParty{}, cfg, nil, nil, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disconnected for")
	assert.LessOrEqual(t, time.Since(start), 5*time.Second, "must not retry forever")
}

// countingMetrics counts uptime increments on top of the noop labeler.
type countingMetrics struct {
	monitoring.NoopEDSMetricLabeler
	uptime atomic.Int64
}

func (m *countingMetrics) IncrementStoreSubscriptionUptime(ctx context.Context) { m.uptime.Add(1) }

// A live but quiet stream (no updates at all) must still increase the uptime
// metric once it has survived the liveness grace.
func TestStreamUptimeIncrementsOnQuietLiveStream(t *testing.T) {
	t.Parallel()
	svc := &fakeUpdateService{getUpdates: func(ctx context.Context, in *apiv2.GetUpdatesRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetUpdatesResponse], error) {
		return &fakeStream{recv: func() (*apiv2.GetUpdatesResponse, error) {
			// Stream stays open and quiet until the context is cancelled.
			<-ctx.Done()
			return nil, ctx.Err()
		}}, nil
	}}
	metrics := &countingMetrics{}
	s := &BackfilledStream{logger: zerolog.Nop(), metrics: metrics, updateService: svc}

	cfg := DefaultStreamConfig()
	cfg.LivenessGrace = 100 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()

	err := s.stream(ctx, 0, FiltersByParty{}, cfg, nil, nil, nil)
	require.ErrorIs(t, err, context.DeadlineExceeded) // stopped by the test
	assert.GreaterOrEqual(t, metrics.uptime.Load(), int64(2), "quiet live stream must count uptime")
}

// A stream that is rejected immediately after creation (like the production
// 404) must never increase the uptime metric: it never survives the liveness
// grace, and the reconnect backoff keeps most time outside incarnations.
func TestStreamUptimeNotIncrementedByInstantlyRejectedStream(t *testing.T) {
	t.Parallel()
	svc := &fakeUpdateService{getUpdates: func(ctx context.Context, in *apiv2.GetUpdatesRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetUpdatesResponse], error) {
		return &fakeStream{recv: func() (*apiv2.GetUpdatesResponse, error) {
			return nil, status.Error(codes.Unimplemented, `unexpected HTTP status code received from server: 404 (Not Found)`)
		}}, nil
	}}
	metrics := &countingMetrics{}
	s := &BackfilledStream{logger: zerolog.Nop(), metrics: metrics, updateService: svc}

	cfg := DefaultStreamConfig()
	cfg.MaxEmptyReconnects = 0 // never fail closed, keep reconnecting until the test stops
	cfg.MaxDisconnected = 0
	cfg.BackoffMin = time.Millisecond
	cfg.BackoffMax = 5 * time.Millisecond
	cfg.LivenessGrace = time.Second

	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	err := s.stream(ctx, 0, FiltersByParty{}, cfg, nil, nil, nil)
	require.ErrorIs(t, err, context.DeadlineExceeded) // stopped by the test
	assert.Zero(t, metrics.uptime.Load(), "instantly rejected streams must not count uptime")
}

// errTooLargeRecv mirrors gRPC's receive-overflow error, the signature of an update that
// cannot be received at the configured limit.
var errTooLargeRecv = status.Error(codes.ResourceExhausted, "grpc: received message larger than max (5242880 vs. 4194304)")

// A first update too large to receive cannot be skipped (the Ledger API has no smaller
// representation of an update), so the stream must fail immediately with an actionable
// error instead of spending the reconnect budget on a retry that cannot succeed.
func TestStreamFailsImmediatelyOnOversizedUpdate(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	svc := &fakeUpdateService{getUpdates: func(ctx context.Context, in *apiv2.GetUpdatesRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetUpdatesResponse], error) {
		calls.Add(1)
		return &fakeStream{recv: func() (*apiv2.GetUpdatesResponse, error) {
			return nil, errTooLargeRecv
		}}, nil
	}}
	s := &BackfilledStream{logger: zerolog.Nop(), metrics: monitoring.NoopEDSMetricLabeler{}, updateService: svc}

	cfg := DefaultStreamConfig()
	cfg.MaxEmptyReconnects = 3
	cfg.MaxDisconnected = 0 // isolate the empty-reconnect counter
	cfg.BackoffMin = time.Millisecond
	cfg.BackoffMax = 5 * time.Millisecond

	err := s.stream(context.Background(), 0, FiltersByParty{}, cfg, nil, nil, nil)
	require.Error(t, err)
	require.ErrorIs(t, err, errTooLargeRecv)
	assert.Contains(t, err.Error(), "exceeds the configured gRPC receive limit")
	assert.Contains(t, err.Error(), "increase node.max_grpc_recv_msg_size_bytes", "the failure must name the configuration knob")
	assert.Equal(t, int32(1), calls.Load(), "the overflow is not retryable: no reconnect may be attempted")
}

// A delayed overflow is worse than an immediate one: once the incarnation is live (here via
// the liveness grace, equivalently via earlier updates), a reconnect would reset the
// budget and retry the same offset indefinitely, leaving the store stale. The stream must
// therefore fail immediately instead of reconnecting.
func TestStreamFailsImmediatelyOnDelayedOversizedUpdate(t *testing.T) {
	t.Parallel()

	const livenessGrace = 100 * time.Millisecond

	var calls atomic.Int32
	svc := &fakeUpdateService{getUpdates: func(ctx context.Context, in *apiv2.GetUpdatesRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetUpdatesResponse], error) {
		calls.Add(1)
		return &fakeStream{recv: func() (*apiv2.GetUpdatesResponse, error) {
			// Stay open past the liveness grace (so the incarnation becomes live),
			// then deliver the oversized update.
			time.Sleep(3 * livenessGrace)
			return nil, errTooLargeRecv
		}}, nil
	}}
	s := &BackfilledStream{logger: zerolog.Nop(), metrics: monitoring.NoopEDSMetricLabeler{}, updateService: svc}

	cfg := DefaultStreamConfig()
	cfg.MaxEmptyReconnects = 3
	cfg.MaxDisconnected = 0
	cfg.BackoffMin = time.Millisecond
	cfg.BackoffMax = 5 * time.Millisecond
	cfg.LivenessGrace = livenessGrace

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := s.stream(ctx, 0, FiltersByParty{}, cfg, nil, nil, nil)
	require.Error(t, err)
	require.NotErrorIs(t, err, context.DeadlineExceeded, "must not retry until the test timeout")
	require.ErrorIs(t, err, errTooLargeRecv)
	assert.Contains(t, err.Error(), "exceeds the configured gRPC receive limit")
	assert.Equal(t, int32(1), calls.Load(), "the live incarnation must fail closed instead of reconnecting forever")
}

// fakeStateService fakes apiv2.StateServiceClient; only GetActiveContracts is wired.
type fakeStateService struct {
	apiv2.StateServiceClient
	getActiveContracts func(ctx context.Context, in *apiv2.GetActiveContractsRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetActiveContractsResponse], error)
}

func (f *fakeStateService) GetActiveContracts(ctx context.Context, in *apiv2.GetActiveContractsRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetActiveContractsResponse], error) {
	return f.getActiveContracts(ctx, in, opts...)
}

// fakeACSStream fakes grpc.ServerStreamingClient for the ACS response type.
type fakeACSStream struct {
	grpc.ClientStream
	recv func() (*apiv2.GetActiveContractsResponse, error)
}

func (f *fakeACSStream) Recv() (*apiv2.GetActiveContractsResponse, error) { return f.recv() }

func (f *fakeACSStream) CloseSend() error { return nil }

// An oversized contract in the ACS snapshot cannot be skipped (the Ledger API has no
// smaller representation of an active contract), so backfill must fail - loudly, with the
// configuration knob that fixes it.
func TestBackfillFailsClosedOnOversizedContract(t *testing.T) {
	t.Parallel()

	svc := &fakeStateService{getActiveContracts: func(ctx context.Context, in *apiv2.GetActiveContractsRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[apiv2.GetActiveContractsResponse], error) {
		return &fakeACSStream{recv: func() (*apiv2.GetActiveContractsResponse, error) {
			return nil, errTooLargeRecv
		}}, nil
	}}
	s := &BackfilledStream{logger: zerolog.Nop(), metrics: monitoring.NoopEDSMetricLabeler{}, stateService: svc}

	err := s.backfill(context.Background(), 10, FiltersByParty{}, func(ctx context.Context, activeContract *apiv2.ActiveContract) error {
		return nil
	})
	require.Error(t, err)
	require.ErrorIs(t, err, errTooLargeRecv)
	require.Contains(t, err.Error(), "increase node.max_grpc_recv_msg_size_bytes", "the failure must name the configuration knob")
}
