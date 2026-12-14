// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdkmetricx "go.opentelemetry.io/otel/sdk/metric/x"
)

// WithFinish changes Histogram recording even when the application never calls
// Finish. Exercise reentrant callbacks through that provider-wide opt-in.
func TestHistogramFinishExemplarReentrantRecord(t *testing.T) {
	for _, aggregation := range []string{"Histogram", "Sum"} {
		for _, temporality := range []metricdata.Temporality{metricdata.CumulativeTemporality, metricdata.DeltaTemporality} {
			for _, callback := range []string{"Filter", "Offer", "Collect"} {
				t.Run(aggregation+"/"+temporality.String()+"/"+callback, func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) {
						testHistogramFinishExemplarReentrantRecord(t, aggregation, temporality, callback)
					})
				})
			}
		}
	}
}

type nestedExemplarRecordKey struct{}

func testHistogramFinishExemplarReentrantRecord(
	t *testing.T,
	aggregation string,
	temporality metricdata.Temporality,
	callback string,
) {
	entered, release := make(chan struct{}), make(chan struct{})
	var histogram histogramRecorder[int64]
	called := false
	record := func() {
		if called {
			return
		}
		called = true
		if callback != "Collect" {
			close(entered)
			<-release
		}
		histogram.Record(context.WithValue(t.Context(), nestedExemplarRecordKey{}, true), 3)
	}
	reader := sdkmetric.NewManualReader(sdkmetric.WithTemporalitySelector(
		func(sdkmetric.InstrumentKind) metricdata.Temporality { return temporality },
	))
	stream := sdkmetric.Stream{
		ExemplarReservoirProviderSelector: func(sdkmetric.Aggregation) exemplar.ReservoirProvider {
			return func(attribute.Set) exemplar.Reservoir {
				r := &reentrantFinishReservoir{Reservoir: exemplar.NewFixedSizeReservoir(1)}
				if callback == "Offer" {
					r.offer = record
				}
				if callback == "Collect" {
					r.collect = record
				}
				return r
			}
		},
	}
	if aggregation == "Sum" {
		stream.Aggregation = sdkmetric.AggregationSum{}
	}
	provider := sdkmetric.NewMeterProvider(
		sdkmetricx.WithFinish(),
		sdkmetric.WithReader(reader),
		sdkmetric.WithView(sdkmetric.NewView(sdkmetric.Instrument{Name: "duration"}, stream)),
		sdkmetric.WithExemplarFilter(func(ctx context.Context) bool {
			if ctx.Value(nestedExemplarRecordKey{}) != nil {
				return false
			}
			if callback == "Filter" {
				record()
			}
			return true
		}),
	)
	defer func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) }()
	histogram = newFinishHistogram[int64](t, provider.Meter("test"), "duration")
	measured := make(chan struct{})
	go func() {
		histogram.Record(t.Context(), 7)
		close(measured)
	}()
	if callback == "Collect" {
		<-measured
	} else {
		<-entered
	}
	var data metricdata.ResourceMetrics
	var err error
	collected := make(chan struct{})
	go func() {
		err = reader.Collect(t.Context(), &data)
		close(collected)
	}()
	if callback != "Collect" {
		synctest.Wait()
		close(release)
	}
	<-measured
	<-collected
	require.NoError(t, err)
	require.True(t, called)
	require.Len(t, data.ScopeMetrics, 1)
	require.Len(t, data.ScopeMetrics[0].Metrics, 1)
	switch data := data.ScopeMetrics[0].Metrics[0].Data.(type) {
	case metricdata.Histogram[int64]:
		require.Len(t, data.DataPoints, 1)
		assert.Equal(t, int64(7), data.DataPoints[0].Sum)
		assert.Equal(t, uint64(1), data.DataPoints[0].Count)
		require.Len(t, data.DataPoints[0].Exemplars, 1)
		assert.Equal(t, int64(7), data.DataPoints[0].Exemplars[0].Value)
	case metricdata.Sum[int64]:
		require.Len(t, data.DataPoints, 1)
		assert.Equal(t, int64(7), data.DataPoints[0].Value)
		require.Len(t, data.DataPoints[0].Exemplars, 1)
		assert.Equal(t, int64(7), data.DataPoints[0].Exemplars[0].Value)
	default:
		t.Fatalf("unexpected aggregation %T", data)
	}
}

type reentrantFinishReservoir struct {
	exemplar.Reservoir
	offer, collect func()
}

func (r *reentrantFinishReservoir) Offer(
	ctx context.Context,
	at time.Time,
	value exemplar.Value,
	attrs []attribute.KeyValue,
) {
	if r.offer != nil {
		r.offer()
	}
	r.Reservoir.Offer(ctx, at, value, attrs)
}

func (r *reentrantFinishReservoir) Collect(dest *[]exemplar.Exemplar) {
	if r.collect != nil {
		r.collect()
	}
	r.Reservoir.Collect(dest)
}
