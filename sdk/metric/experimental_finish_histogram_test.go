// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	api "go.opentelemetry.io/otel/metric"
	metricx "go.opentelemetry.io/otel/metric/x"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

type experimentalHistogram[N int64 | float64] interface {
	Record(context.Context, N, ...api.RecordOption)
	metricx.Finisher
}

func createExperimentalHistogram[N int64 | float64](
	t *testing.T,
	meter api.Meter,
	name string,
	opts ...api.HistogramOption,
) (experimentalHistogram[N], error) {
	t.Helper()
	var instrument any
	var err error
	switch any(N(0)).(type) {
	case int64:
		options := make([]api.Int64HistogramOption, len(opts))
		for i, opt := range opts {
			options[i] = opt
		}
		instrument, err = meter.Int64Histogram(name, options...)
	case float64:
		options := make([]api.Float64HistogramOption, len(opts))
		for i, opt := range opts {
			options[i] = opt
		}
		instrument, err = meter.Float64Histogram(name, options...)
	}
	histogram, ok := instrument.(experimentalHistogram[N])
	require.True(t, ok)
	return histogram, err
}

func TestExperimentalHistogramFinishConstruction(t *testing.T) {
	t.Run("Int64", testExperimentalHistogramFinishConstruction[int64])
	t.Run("Float64", testExperimentalHistogramFinishConstruction[float64])
}

func testExperimentalHistogramFinishConstruction[N int64 | float64](t *testing.T) {
	t.Run("MetadataAttributesAndShutdown", func(t *testing.T) {
		reader := NewManualReader()
		provider := NewMeterProvider(WithReader(reader), testFinishOption(true))
		meter := provider.Meter("test")
		opts := []api.HistogramOption{
			api.WithDescription("Entity duration"),
			api.WithUnit("s"),
			metricx.WithDefaultAttributes("entity"),
		}
		histogram, err := createExperimentalHistogram[N](t, meter, "duration", opts...)
		require.NoError(t, err)
		again, err := createExperimentalHistogram[N](t, meter, "duration", opts...)
		require.NoError(t, err)
		assert.Same(t, histogram, again)
		attrs := []attribute.KeyValue{attribute.String("zone", "east"), attribute.String("entity", "one")}
		record := func() { histogram.Record(t.Context(), 3, api.WithAttributes(attrs...)) }
		record()
		histogram.Finish(t.Context(), attrs...)
		var rm metricdata.ResourceMetrics
		require.NoError(t, reader.Collect(t.Context(), &rm))
		require.Len(t, rm.ScopeMetrics, 1)
		require.Len(t, rm.ScopeMetrics[0].Metrics, 1)
		data := rm.ScopeMetrics[0].Metrics[0]
		assert.Equal(t, "Entity duration", data.Description)
		assert.Equal(t, "s", data.Unit)
		points := data.Data.(metricdata.Histogram[N]).DataPoints
		require.Len(t, points, 1)
		assert.Equal(t, attribute.NewSet(attribute.String("entity", "one")), points[0].Attributes)
		require.NoError(t, reader.Collect(t.Context(), &rm))
		assert.Empty(t, rm.ScopeMetrics)
		record()
		require.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context())))
		record()
		histogram.Finish(t.Context(), attrs...)
		require.NoError(t, provider.pipes[0].produce(t.Context(), &rm))
		assert.Empty(t, rm.ScopeMetrics, "shutdown must stop and clear Histogram aggregation")
	})
	for _, tc := range []struct {
		name    string
		advice  []float64
		want    []float64
		invalid bool
	}{
		{name: "ReaderDefault", want: []float64{7}},
		{name: "InstrumentAdvice", advice: []float64{1, 5}, want: []float64{1, 5}},
		{name: "EmptyAdvice", advice: []float64{}, want: []float64{}},
		{name: "InvalidAdvice", advice: []float64{5, 1}, want: []float64{7}, invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader := NewManualReader(
				WithAggregationSelector(
					func(InstrumentKind) Aggregation { return AggregationExplicitBucketHistogram{Boundaries: []float64{7}} },
				),
			)
			provider := NewMeterProvider(WithReader(reader), testFinishOption(true))
			t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
			var opts []api.HistogramOption
			if tc.advice != nil {
				opts = append(opts, api.WithExplicitBucketBoundaries(tc.advice...))
			}
			histogram, err := createExperimentalHistogram[N](t, provider.Meter("test"), "duration", opts...)
			if tc.invalid {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			histogram.Record(t.Context(), 3)
			histogram.Finish(t.Context())
			var rm metricdata.ResourceMetrics
			require.NoError(t, reader.Collect(t.Context(), &rm))
			require.Len(t, rm.ScopeMetrics, 1)
			require.Len(t, rm.ScopeMetrics[0].Metrics, 1)
			points := rm.ScopeMetrics[0].Metrics[0].Data.(metricdata.Histogram[N]).DataPoints
			require.Len(t, points, 1)
			assert.Equal(t, tc.want, points[0].Bounds)
			assert.Equal(t, uint64(1), points[0].Count)
			require.NoError(t, reader.Collect(t.Context(), &rm))
			assert.Empty(t, rm.ScopeMetrics)
		})
	}
	t.Run("Errors", func(t *testing.T) {
		reader := NewManualReader()
		provider := NewMeterProvider(
			WithReader(reader),
			testFinishOption(true),
			WithView(NewView(Instrument{Name: "duration"}, Stream{Aggregation: testUnknownAggregation{}})),
		)
		t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
		_, err := createExperimentalHistogram[N](t, provider.Meter("test"), "invalid name")
		assert.ErrorIs(t, err, ErrInstrumentName)
		histogram, err := createExperimentalHistogram[N](t, provider.Meter("test"), "duration")
		assert.ErrorIs(t, err, errUnknownAggregation)
		assert.NotPanics(t, func() { histogram.Finish(t.Context()) })
	})
	t.Run("OptIn", func(t *testing.T) {
		reader := NewManualReader()
		provider := NewMeterProvider(WithReader(reader), testFinishOption(true))
		t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
		histogram, err := createExperimentalHistogram[N](t, provider.Meter("test"), "duration", metricx.WithOptIn())
		require.NoError(t, err)
		histogram.Record(t.Context(), 3)
		histogram.Finish(t.Context())
		var rm metricdata.ResourceMetrics
		require.NoError(t, reader.Collect(t.Context(), &rm))
		assert.Empty(t, rm.ScopeMetrics)
	})
}
