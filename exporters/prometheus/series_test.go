// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package prometheus

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/prometheus/internal/observ"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestIndependentViewsScrape(t *testing.T) {
	for _, tc := range []struct {
		name  string
		attrs []attribute.KeyValue
		want  int
	}{
		{"overlapping labels", []attribute.KeyValue{attribute.String("a", "1")}, 1},
		{"distinct labels", []attribute.KeyValue{attribute.String("a", "1"), attribute.String("b", "2")}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reg := prometheus.NewRegistry()
			exp, err := New(WithRegisterer(reg), WithoutTargetInfo())
			require.NoError(t, err)
			mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(exp), sdkmetric.WithView(
				sdkmetric.NewView(sdkmetric.Instrument{Name: "x"}, sdkmetric.Stream{Aggregation: sdkmetric.AggregationSum{}}),
				sdkmetric.NewView(sdkmetric.Instrument{Name: "x"}, sdkmetric.Stream{AttributeFilter: attribute.NewAllowKeysFilter("a")}),
			))
			t.Cleanup(func() { require.NoError(t, mp.Shutdown(t.Context())) })
			c, err := mp.Meter("m").Int64Counter("x")
			require.NoError(t, err)
			c.Add(t.Context(), 1, metric.WithAttributes(tc.attrs...))
			families, err := reg.Gather()
			require.NoError(t, err)
			require.Len(t, families, 1)
			require.Len(t, families[0].Metric, tc.want)
		})
	}
}

func TestSeriesTracker(t *testing.T) {
	series := make(seriesTracker)
	require.True(t, series.accept("x", []string{"a", "b"}, []string{"1", "2"}))
	require.False(t, series.accept("x", []string{"b", "a"}, []string{"2", "1"}))
	require.True(t, series.accept("x", []string{"a", "b"}, []string{"1", "3"}))
	require.True(t, series.accept("y", []string{"a", "b"}, []string{"1", "2"}))
	require.True(t, series.accept("x", []string{"a\"b"}, []string{"c"}))
	require.True(t, series.accept("x", []string{"a"}, []string{"b\"c"}))
	var disabled seriesTracker
	require.True(t, disabled.accept("x", nil, nil))
}

func TestIndependentViewsDuplicateDropReportsObservabilityError(t *testing.T) {
	originalMP := otel.GetMeterProvider()
	defer otel.SetMeterProvider(originalMP)

	// Create ManualReader before enabling observability so it does not
	// record its own collection metrics into the test MeterProvider.
	reader := sdkmetric.NewManualReader()
	observMP := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { require.NoError(t, observMP.Shutdown(t.Context())) })
	otel.SetMeterProvider(observMP)

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

	reg := prometheus.NewRegistry()
	exp, err := New(WithRegisterer(reg), WithoutTargetInfo())
	require.NoError(t, err)
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(exp), sdkmetric.WithView(
		sdkmetric.NewView(sdkmetric.Instrument{Name: "x"}, sdkmetric.Stream{Aggregation: sdkmetric.AggregationSum{}}),
		sdkmetric.NewView(sdkmetric.Instrument{Name: "x"}, sdkmetric.Stream{AttributeFilter: attribute.NewAllowKeysFilter("a")}),
	))
	t.Cleanup(func() { require.NoError(t, mp.Shutdown(t.Context())) })

	c, err := mp.Meter("m").Int64Counter("x")
	require.NoError(t, err)
	c.Add(t.Context(), 1, metric.WithAttributes(attribute.String("a", "1")))

	families, err := reg.Gather()
	require.NoError(t, err)
	require.Len(t, families, 1)
	require.Len(t, families[0].Metric, 1)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &rm))

	var values []int64
	for _, sm := range rm.ScopeMetrics {
		if sm.Scope.Name != observ.ScopeName {
			continue
		}
		for _, m := range sm.Metrics {
			if m.Name != "otel.sdk.exporter.metric_data_point.exported" {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			require.True(t, ok)
			for _, dp := range sum.DataPoints {
				values = append(values, dp.Value)
			}
		}
	}
	require.ElementsMatch(t, []int64{1, 1}, values)
}
