package monitoring

import (
	"fmt"

	"github.com/smartcontractkit/chainlink-common/pkg/beholder"
	"github.com/smartcontractkit/chainlink-common/pkg/metrics"
)

// metricCardinalityLimit caps the number of attribute sets the OpenTelemetry SDK retains
// per instrument. EDS only exposes a small set of instruments with bounded label dimensions,
// so a tight limit is sufficient headroom while ensuring label-space growth (e.g. from a
// client-controlled label) cannot grow memory and export size without bound.
//
// Any measurements for new attributes once the limit has been reached will be aggregated into
// a single aggregate for the "otel.metric.overflow" attribute. Operators should monitor for
// this condition and investigate the source of high-cardinality metrics if it occurs.
const metricCardinalityLimit = 1000

// InitBeholderMonitoring initialized a labeler using the given Beholder config.
func InitBeholderMonitoring(config beholder.Config) (*EDSMetricLabeler, error) {
	// All histogram buckets must be defined at time of creation.
	config.MetricViews = MetricViews()
	config.MetricCardinalityLimit = metricCardinalityLimit

	client, err := beholder.NewClient(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create beholder client: %w", err)
	}

	beholder.SetClient(client)
	beholder.SetGlobalOtelProviders()

	edsMetrics, err := InitMetrics()
	if err != nil {
		return nil, fmt.Errorf("failed to initialize EDS metrics: %w", err)
	}

	return NewEDSMetricLabeler(metrics.NewLabeler(), edsMetrics), nil
}
