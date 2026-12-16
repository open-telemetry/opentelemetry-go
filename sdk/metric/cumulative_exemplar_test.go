// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/trace"
)

func TestSynchronousCumulativeExemplarsNotReexported(t *testing.T) {
	t.Run("Deduplicated", func(t *testing.T) {
		t.Setenv("OTEL_GO_X_CUMULATIVE_EXEMPLAR_DEDUPLICATION", "true")
		// Later collections omit exemplars recorded before the previous one.
		testSynchronousCumulativeExemplars(t, nil, nil)
	})
	t.Run("DefaultReexports", func(t *testing.T) {
		// Reservoirs keep stored exemplars, so each one is attached again
		// until a new measurement overwrites its slot.
		testSynchronousCumulativeExemplars(t, []float64{1}, []float64{2})
	})
}

// testSynchronousCumulativeExemplars records one measurement, collects three
// times, then records a second measurement and collects twice more.
//
// idleAfterFirst is the exemplar values expected on collections that record
// nothing after the first measurement. idleAfterSecond is the same expectation
// after the second measurement. Reservoir Collect keeps stored exemplars, so
// the default is to report them again.
func testSynchronousCumulativeExemplars(t *testing.T, idleAfterFirst, idleAfterSecond []float64) {
	t.Helper()

	reservoir := func(Aggregation) exemplar.ReservoirProvider {
		return exemplar.FixedSizeReservoirProvider(4)
	}
	view := func(name string, agg Aggregation) View {
		stream := Stream{ExemplarReservoirProviderSelector: reservoir}
		if agg != nil {
			stream.Aggregation = agg
		}
		return NewView(Instrument{Name: name}, stream)
	}

	reader := NewManualReader()
	provider := NewMeterProvider(
		WithReader(reader),
		WithView(
			view("counter", nil),
			view("histogram", nil),
			view("gauge", nil),
			view("expo", AggregationBase2ExponentialHistogram{MaxSize: 160, MaxScale: 20}),
			view("expo-locked", AggregationBase2ExponentialHistogram{MaxSize: 2, MaxScale: 20}),
		),
	)
	t.Cleanup(func() {
		require.NoError(t, provider.Shutdown(t.Context()))
	})

	meter := provider.Meter("cumulative-exemplars")
	counter, err := meter.Int64Counter("counter")
	require.NoError(t, err)
	histogram, err := meter.Float64Histogram("histogram")
	require.NoError(t, err)
	gauge, err := meter.Float64Gauge("gauge")
	require.NoError(t, err)
	expo, err := meter.Int64Histogram("expo")
	require.NoError(t, err)
	expoLocked, err := meter.Int64Histogram("expo-locked")
	require.NoError(t, err)

	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1},
		SpanID:     trace.SpanID{1},
		TraceFlags: trace.FlagsSampled,
	})
	ctx := trace.ContextWithSpanContext(t.Context(), sc)

	record := func(v int64) {
		t.Helper()
		counter.Add(ctx, v)
		histogram.Record(ctx, float64(v))
		gauge.Record(ctx, float64(v))
		expo.Record(ctx, v)
		expoLocked.Record(ctx, v)
	}
	collect := func() map[string][]float64 {
		t.Helper()
		// collectExemplarsAfter keeps an exemplar whose timestamp is not
		// strictly before the previous collection time. Back-to-back
		// time.Now calls can return the same instant, so wait until the
		// clock moves before collecting.
		mark := time.Now()
		deadline := mark.Add(time.Second)
		for !time.Now().After(mark) {
			if time.Now().After(deadline) {
				t.Fatal("clock did not advance")
			}
			time.Sleep(time.Millisecond)
		}

		var rm metricdata.ResourceMetrics
		require.NoError(t, reader.Collect(t.Context(), &rm))
		return exemplarValues(t, &rm)
	}

	record(1)
	first := collect()
	assertExemplarValues(t, first, 1)

	second := collect()
	assertExemplarValues(t, second, idleAfterFirst...)

	third := collect()
	assertExemplarValues(t, third, idleAfterFirst...)

	// A new measurement is sampled into the reservoir. Fixed-size reservoirs
	// restart their sample index on Collect, so this offer overwrites the
	// previous exemplar rather than appending to it.
	record(2)
	fourth := collect()
	assertExemplarValues(t, fourth, 2)

	fifth := collect()
	assertExemplarValues(t, fifth, idleAfterSecond...)
}

func assertExemplarValues(t *testing.T, got map[string][]float64, want ...float64) {
	t.Helper()
	for _, name := range []string{"counter", "histogram", "gauge", "expo", "expo-locked"} {
		if len(want) == 0 {
			assert.Empty(t, got[name], name)
			continue
		}
		assert.Equal(t, want, got[name], name)
	}
}

func exemplarValues(t *testing.T, rm *metricdata.ResourceMetrics) map[string][]float64 {
	t.Helper()
	require.Len(t, rm.ScopeMetrics, 1)
	out := make(map[string][]float64, len(rm.ScopeMetrics[0].Metrics))
	for _, m := range rm.ScopeMetrics[0].Metrics {
		var values []float64
		switch data := m.Data.(type) {
		case metricdata.Sum[int64]:
			values = dataPointExemplarValues(t, m.Name, data.DataPoints)
		case metricdata.Sum[float64]:
			values = dataPointExemplarValues(t, m.Name, data.DataPoints)
		case metricdata.Histogram[int64]:
			values = histogramExemplarValues(t, m.Name, data.DataPoints)
		case metricdata.Histogram[float64]:
			values = histogramExemplarValues(t, m.Name, data.DataPoints)
		case metricdata.Gauge[int64]:
			values = dataPointExemplarValues(t, m.Name, data.DataPoints)
		case metricdata.Gauge[float64]:
			values = dataPointExemplarValues(t, m.Name, data.DataPoints)
		case metricdata.ExponentialHistogram[int64]:
			values = exponentialHistogramExemplarValues(t, m.Name, data.DataPoints)
		case metricdata.ExponentialHistogram[float64]:
			values = exponentialHistogramExemplarValues(t, m.Name, data.DataPoints)
		default:
			t.Fatalf("metric %s has unexpected aggregation %T", m.Name, m.Data)
		}
		out[m.Name] = values
	}
	for _, name := range []string{"counter", "histogram", "gauge", "expo", "expo-locked"} {
		_, ok := out[name]
		require.Truef(t, ok, "missing metric %s", name)
	}
	return out
}

func dataPointExemplarValues[N int64 | float64](t *testing.T, name string, points []metricdata.DataPoint[N]) []float64 {
	t.Helper()
	require.Lenf(t, points, 1, "metric %s", name)
	return exemplarFloats(points[0].Exemplars)
}

func histogramExemplarValues[N int64 | float64](
	t *testing.T,
	name string,
	points []metricdata.HistogramDataPoint[N],
) []float64 {
	t.Helper()
	require.Lenf(t, points, 1, "metric %s", name)
	return exemplarFloats(points[0].Exemplars)
}

func exponentialHistogramExemplarValues[N int64 | float64](
	t *testing.T,
	name string,
	points []metricdata.ExponentialHistogramDataPoint[N],
) []float64 {
	t.Helper()
	require.Lenf(t, points, 1, "metric %s", name)
	return exemplarFloats(points[0].Exemplars)
}

func exemplarFloats[N int64 | float64](exemplars []metricdata.Exemplar[N]) []float64 {
	values := make([]float64, len(exemplars))
	for i, e := range exemplars {
		values[i] = float64(e.Value)
	}
	return values
}
