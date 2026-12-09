// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package observ_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace/internal/observ"
	mapi "go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/otelconv"
)

const ID = 0

var Scope = instrumentation.Scope{
	Name:      observ.ScopeName,
	Version:   observ.Version,
	SchemaURL: observ.SchemaURL,
}

type errMeterProvider struct {
	mapi.MeterProvider

	err error
}

func (m *errMeterProvider) Meter(string, ...mapi.MeterOption) mapi.Meter {
	return &errMeter{err: m.err}
}

type errMeter struct {
	mapi.Meter

	err error
}

func (m *errMeter) Int64UpDownCounter(string, ...mapi.Int64UpDownCounterOption) (mapi.Int64UpDownCounter, error) {
	return nil, m.err
}

func (m *errMeter) Int64Counter(string, ...mapi.Int64CounterOption) (mapi.Int64Counter, error) {
	return nil, m.err
}

func (m *errMeter) Float64Histogram(string, ...mapi.Float64HistogramOption) (mapi.Float64Histogram, error) {
	return nil, m.err
}

type histogramMeterProvider struct {
	noop.MeterProvider
	histogramConfig *mapi.Float64HistogramConfig
}

func (m *histogramMeterProvider) Meter(string, ...mapi.MeterOption) mapi.Meter {
	return &histogramMeter{histogramConfig: m.histogramConfig}
}

type histogramMeter struct {
	noop.Meter
	histogramConfig *mapi.Float64HistogramConfig
}

func (m *histogramMeter) Float64Histogram(
	_ string,
	opts ...mapi.Float64HistogramOption,
) (mapi.Float64Histogram, error) {
	*m.histogramConfig = mapi.NewFloat64HistogramConfig(opts...)
	return noop.Float64Histogram{}, nil
}

func TestNewInstrumentationDurationHistogramAdvice(t *testing.T) {
	orig := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(orig) })
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

	var config mapi.Float64HistogramConfig
	otel.SetMeterProvider(&histogramMeterProvider{histogramConfig: &config})
	inst, err := observ.NewInstrumentation(ID)
	require.NoError(t, err)
	require.NotNil(t, inst)

	assert.Equal(t, otelconv.SDKExporterOperationDuration{}.Description(), config.Description())
	assert.Equal(t, "s", config.Unit())
	require.NotNil(t, config.ExplicitBucketBoundaries(), "single-bucket advice must be explicit")
	assert.Empty(t, config.ExplicitBucketBoundaries())
}

func TestNewInstrumentationObservabilityErrors(t *testing.T) {
	orig := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(orig) })
	mp := &errMeterProvider{err: assert.AnError}
	otel.SetMeterProvider(mp)

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

	_, err := observ.NewInstrumentation(ID)
	require.ErrorIs(t, err, assert.AnError, "new instrument errors")

	assert.ErrorContains(t, err, "inflight metric")
	assert.ErrorContains(t, err, "span exported metric")
	assert.ErrorContains(t, err, "operation duration metric")
}

func TestNewInstrumentationObservabilityDisabled(t *testing.T) {
	// Do not set OTEL_GO_X_OBSERVABILITY.
	got, err := observ.NewInstrumentation(ID)
	assert.NoError(t, err)
	assert.Nil(t, got)
}

func setup(t *testing.T) (*observ.Instrumentation, func() metricdata.ScopeMetrics) {
	t.Helper()

	original := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(original) })

	// Create ManualReader before enabling observability so it does not
	// record its own collection metrics into mp.
	r := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(r))
	otel.SetMeterProvider(mp)

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

	inst, err := observ.NewInstrumentation(ID)
	require.NoError(t, err)
	require.NotNil(t, inst)

	return inst, func() metricdata.ScopeMetrics {
		var rm metricdata.ResourceMetrics
		require.NoError(t, r.Collect(t.Context(), &rm))

		require.Len(t, rm.ScopeMetrics, 1)
		return rm.ScopeMetrics[0]
	}
}

func set(err error) attribute.Set {
	attrs := []attribute.KeyValue{
		semconv.OTelComponentName(observ.ComponentName(ID)),
		semconv.OTelComponentTypeKey.String(observ.ComponentType),
	}
	if err != nil {
		attrs = append(attrs, semconv.ErrorType(err))
	}
	return attribute.NewSet(attrs...)
}

func spanInflight() metricdata.Metrics {
	return metricdata.Metrics{
		Name:        otelconv.SDKExporterSpanInflight{}.Name(),
		Description: otelconv.SDKExporterSpanInflight{}.Description(),
		Unit:        otelconv.SDKExporterSpanInflight{}.Unit(),
		Data: metricdata.Sum[int64]{
			Temporality: metricdata.CumulativeTemporality,
			DataPoints: []metricdata.DataPoint[int64]{
				{Attributes: set(nil), Value: 0},
			},
		},
	}
}

func spanExported(success, total int64, err error) metricdata.Metrics {
	dp := []metricdata.DataPoint[int64]{
		{Attributes: set(nil), Value: success},
	}
	if err != nil {
		dp = append(dp, metricdata.DataPoint[int64]{
			Attributes: set(err),
			Value:      total - success,
		})
	}
	return metricdata.Metrics{
		Name:        otelconv.SDKExporterSpanExported{}.Name(),
		Description: otelconv.SDKExporterSpanExported{}.Description(),
		Unit:        otelconv.SDKExporterSpanExported{}.Unit(),
		Data: metricdata.Sum[int64]{
			Temporality: metricdata.CumulativeTemporality,
			IsMonotonic: true,
			DataPoints:  dp,
		},
	}
}

func operationDuration(err error) metricdata.Metrics {
	return metricdata.Metrics{
		Name:        otelconv.SDKExporterOperationDuration{}.Name(),
		Description: otelconv.SDKExporterOperationDuration{}.Description(),
		Unit:        otelconv.SDKExporterOperationDuration{}.Unit(),
		Data: metricdata.Histogram[float64]{
			Temporality: metricdata.CumulativeTemporality,
			DataPoints: []metricdata.HistogramDataPoint[float64]{
				{Attributes: set(err)},
			},
		},
	}
}

func assertMetrics(t *testing.T, got metricdata.ScopeMetrics, spans, success int64, err error) {
	t.Helper()

	assert.Equal(t, Scope, got.Scope, "unexpected scope")

	m := got.Metrics
	require.Len(t, m, 3, "expected 3 metrics")

	o := metricdatatest.IgnoreTimestamp()
	want := spanInflight()
	metricdatatest.AssertEqual(t, want, m[0], o)

	want = spanExported(success, spans, err)
	metricdatatest.AssertEqual(t, want, m[1], o)

	want = operationDuration(err)
	metricdatatest.AssertEqual(t, want, m[2], o, metricdatatest.IgnoreValue())
}

func TestInstrumentationExportSpans(t *testing.T) {
	inst, collect := setup(t)

	const n = 10
	inst.ExportSpans(t.Context(), n).End(n, nil)

	assertMetrics(t, collect(), n, n, nil)
}

func TestInstrumentationExportSpansAllErrored(t *testing.T) {
	inst, collect := setup(t)

	const n = 10
	const success = 0
	inst.ExportSpans(t.Context(), n).End(success, assert.AnError)

	assertMetrics(t, collect(), n, success, assert.AnError)
}

func TestInstrumentationExportSpansPartialErrored(t *testing.T) {
	inst, collect := setup(t)

	const n = 10
	const success = 5
	inst.ExportSpans(t.Context(), n).End(success, assert.AnError)

	assertMetrics(t, collect(), n, success, assert.AnError)
}

func TestExportSpansErrorTypeRecorded(t *testing.T) {
	exportedSpansName := otelconv.SDKExporterSpanExported{}.Name()
	opDurationName := otelconv.SDKExporterOperationDuration{}.Name()
	inflightSpansName := otelconv.SDKExporterSpanInflight{}.Name()

	tests := []struct {
		name              string
		drop              string
		errorOnExported   bool
		errorOnOpDuration bool
	}{
		{
			name:              "drop exportedSpans: opDuration still records error.type",
			drop:              exportedSpansName,
			errorOnOpDuration: true,
		},
		{
			name:            "drop opDuration: exportedSpans still records error.type",
			drop:            opDurationName,
			errorOnExported: true,
		},
		{
			name:              "drop inflightSpans: error.type still on exported and opDuration",
			drop:              inflightSpansName,
			errorOnExported:   true,
			errorOnOpDuration: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original := otel.GetMeterProvider()
			t.Cleanup(func() { otel.SetMeterProvider(original) })

			// Create ManualReader before enabling observability so it does not
			// record its own collection metrics into mp.
			r := metric.NewManualReader()
			mp := metric.NewMeterProvider(
				metric.WithReader(r),
				metric.WithView(metric.NewView(
					metric.Instrument{Name: tt.drop},
					metric.Stream{Aggregation: metric.AggregationDrop{}},
				)),
			)
			otel.SetMeterProvider(mp)

			t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

			inst, err := observ.NewInstrumentation(ID)
			require.NoError(t, err)
			require.NotNil(t, inst)

			const n = 10
			inst.ExportSpans(t.Context(), n).End(0, assert.AnError)

			var rm metricdata.ResourceMetrics
			require.NoError(t, r.Collect(t.Context(), &rm))
			require.Len(t, rm.ScopeMetrics, 1)
			got := rm.ScopeMetrics[0]

			assert.Equal(t, Scope, got.Scope, "unexpected scope")

			o := metricdatatest.IgnoreTimestamp()
			seen := make(map[string]bool, 2)
			for _, m := range got.Metrics {
				seen[m.Name] = true
				switch m.Name {
				case exportedSpansName:
					var exportedErr error
					if tt.errorOnExported {
						exportedErr = assert.AnError
					}
					metricdatatest.AssertEqual(t, spanExported(0, n, exportedErr), m, o)
				case opDurationName:
					var opErr error
					if tt.errorOnOpDuration {
						opErr = assert.AnError
					}
					metricdatatest.AssertEqual(
						t, operationDuration(opErr), m, o, metricdatatest.IgnoreValue(),
					)
				case inflightSpansName:
					metricdatatest.AssertEqual(t, spanInflight(), m, o)
				}
			}
			// Verify the dropped instrument is absent and the other two are present.
			assert.False(t, seen[tt.drop], "expected %q to be absent", tt.drop)
			for _, name := range []string{exportedSpansName, opDurationName, inflightSpansName} {
				if name == tt.drop {
					continue
				}
				assert.True(t, seen[name], "expected %q to be present", name)
			}
		})
	}
}

func BenchmarkInstrumentationExportSpans(b *testing.B) {
	setup := func(b *testing.B) *observ.Instrumentation {
		b.Helper()
		b.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
		inst, err := observ.NewInstrumentation(ID)
		if err != nil {
			b.Fatalf("failed to create instrumentation: %v", err)
		}
		return inst
	}

	const nSpans = 10
	err := errors.New("benchmark error")
	run := func(n int64, err error) func(*testing.B) {
		return func(b *testing.B) {
			inst := setup(b)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				inst.ExportSpans(b.Context(), nSpans).End(n, err)
			}
		}
	}

	b.Run("NoError", run(nSpans, nil))
	b.Run("PartialError", run(4, err))
	b.Run("FullError", run(0, err))
}
