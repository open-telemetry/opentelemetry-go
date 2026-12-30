// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	metricapi "go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestViewMatchesScopeAttributes(t *testing.T) {
	internal := attribute.String("audience", "internal")
	public := attribute.String("audience", "public")
	view := metric.NewView(metric.Instrument{
		Scope: instrumentation.Scope{Attributes: attribute.NewSet(internal)},
	}, metric.Stream{Aggregation: metric.AggregationDrop{}})
	reader := metric.NewManualReader()
	provider := metric.NewMeterProvider(metric.WithReader(reader), metric.WithView(view))
	defer func() { require.NoError(t, provider.Shutdown(t.Context())) }()

	for _, attr := range []attribute.KeyValue{internal, public} {
		meter := provider.Meter("client", metricapi.WithInstrumentationAttributes(attr))
		counter, err := meter.Int64Counter("requests")
		require.NoError(t, err)
		counter.Add(t.Context(), 1)
	}

	var got metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &got))
	require.Len(t, got.ScopeMetrics, 1)
	require.Equal(t, attribute.NewSet(public), got.ScopeMetrics[0].Scope.Attributes)
	require.Len(t, got.ScopeMetrics[0].Metrics, 1)
	require.Equal(t, int64(1), got.ScopeMetrics[0].Metrics[0].Data.(metricdata.Sum[int64]).DataPoints[0].Value)
}
