// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestFinishExemplarReentrantRecord(t *testing.T) {
	t.Run("Int64", testFinishExemplarReentrantRecord[int64])
	t.Run("Float64", testFinishExemplarReentrantRecord[float64])
}

func TestFinishExemplarCollectionExcludesNewSamples(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		entered, release, nextFilter := make(chan struct{}), make(chan struct{}), make(chan struct{})
		agg := Builder[int64]{
			ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
				return NewFilteredExemplarReservoir[int64](func(ctx context.Context) bool {
					if ctx.Value(finishExemplarNestedRecordKey{}) != nil {
						close(nextFilter)
					} else {
						close(entered)
						<-release
					}
					return true
				}, exemplar.NewFixedSizeReservoir(2))
			},
		}.FinishSum(false)
		measured := make(chan struct{})
		go func() {
			agg.Measure(t.Context(), 7, alice)
			close(measured)
		}()
		<-entered
		var data metricdata.Aggregation
		collected := make(chan struct{})
		go func() {
			agg.ComputeAggregation(&data)
			close(collected)
		}()
		synctest.Wait()
		nextMeasured := make(chan struct{})
		go func() {
			ctx := context.WithValue(t.Context(), finishExemplarNestedRecordKey{}, true)
			agg.Measure(ctx, 3, alice)
			close(nextMeasured)
		}()
		<-nextFilter
		synctest.Wait()
		close(release)
		<-measured
		<-collected
		<-nextMeasured
		assertFinishExemplarSnapshot(t, data, int64(7), 1, int64(7))
		agg.ComputeAggregation(&data)
		points := data.(metricdata.Sum[int64]).DataPoints
		require.Len(t, points, 1)
		assert.Equal(t, int64(10), points[0].Value)
		var values []int64
		for _, sample := range points[0].Exemplars {
			values = append(values, sample.Value)
		}
		assert.Equal(t, []int64{3}, values)
	})
}

type finishExemplarNestedRecordKey struct{}

func testFinishExemplarReentrantRecord[N int64 | float64](t *testing.T) {
	for _, kind := range []string{"Histogram", "Sum", "LastValue"} {
		for _, temporality := range []metricdata.Temporality{metricdata.CumulativeTemporality, metricdata.DeltaTemporality} {
			for _, callback := range []string{"Filter", "Offer", "Collect"} {
				for _, state := range []string{"Active", "Finished", "Overflow"} {
					t.Run(kind+"/"+temporality.String()+"/"+callback+"/"+state, func(t *testing.T) {
						synctest.Test(t, func(t *testing.T) {
							testFinishExemplarCallback[N](t, kind, temporality, callback, state)
						})
					})
				}
			}
		}
	}
}

func testFinishExemplarCallback[N int64 | float64](
	t *testing.T,
	kind string,
	temporality metricdata.Temporality,
	callback, state string,
) {
	entered, release := make(chan struct{}), make(chan struct{})
	var measure Measure[N]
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
		ctx := context.WithValue(t.Context(), finishExemplarNestedRecordKey{}, true)
		measure(ctx, N(3), alice)
	}
	b := Builder[N]{
		Temporality: temporality,
		ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[N] {
			r := &finishExemplarCallbackReservoir{}
			if callback == "Offer" {
				r.offer = record
			}
			if callback == "Collect" {
				r.collect = record
			}
			return NewFilteredExemplarReservoir[N](func(ctx context.Context) bool {
				if ctx.Value(finishExemplarNestedRecordKey{}) != nil {
					return false
				}
				if callback == "Filter" {
					record()
				}
				return true
			}, r)
		},
	}
	if state == "Overflow" {
		b.AggregationLimit = 1
	}
	var finish func(attribute.Distinct, time.Time)
	var compute ComputeAggregation
	switch kind {
	case "Histogram":
		agg := b.FinishExplicitBucketHistogram(finishHistogramBounds, false, false)
		measure, compute, finish = agg.Measure, agg.ComputeAggregation, agg.Finish
	case "Sum":
		agg := b.FinishSum(false)
		measure, compute, finish = agg.Measure, agg.ComputeAggregation, agg.Finish
	case "LastValue":
		agg := b.FinishLastValue()
		measure, compute, finish = agg.Measure, agg.ComputeAggregation, agg.Finish
	}
	measured := make(chan struct{})
	go func() {
		measure(t.Context(), N(7), alice)
		close(measured)
	}()
	if callback == "Collect" {
		<-measured
	} else {
		<-entered
	}
	if state == "Finished" {
		finish(alice.Equivalent(), time.Now())
	}
	var data metricdata.Aggregation
	collected := make(chan struct{})
	go func() {
		compute(&data)
		close(collected)
	}()
	if callback != "Collect" {
		// Collection must reach its wait for the outer callback before
		// that callback attempts a nested recording.
		synctest.Wait()
		close(release)
	}
	<-measured
	<-collected
	require.True(t, called)
	assertFinishExemplarSnapshot(t, data, N(7), 1, N(7))
	compute(&data)
	value, count := N(3), uint64(1)
	if temporality == metricdata.CumulativeTemporality && state != "Finished" {
		count = 2
		if kind != "LastValue" {
			value = 10
		}
	}
	var samples []N
	if temporality == metricdata.CumulativeTemporality && state != "Finished" {
		samples = []N{7}
	}
	assertFinishExemplarSnapshot(t, data, value, count, samples...)
}

func assertFinishExemplarSnapshot[N int64 | float64](
	t *testing.T,
	data metricdata.Aggregation,
	value N,
	count uint64,
	samples ...N,
) {
	t.Helper()
	var exemplars []metricdata.Exemplar[N]
	switch data := data.(type) {
	case metricdata.Histogram[N]:
		require.Len(t, data.DataPoints, 1)
		assert.Equal(t, value, data.DataPoints[0].Sum)
		assert.Equal(t, count, data.DataPoints[0].Count)
		exemplars = data.DataPoints[0].Exemplars
	case metricdata.Sum[N]:
		require.Len(t, data.DataPoints, 1)
		assert.Equal(t, value, data.DataPoints[0].Value)
		exemplars = data.DataPoints[0].Exemplars
	case metricdata.Gauge[N]:
		require.Len(t, data.DataPoints, 1)
		assert.Equal(t, value, data.DataPoints[0].Value)
		exemplars = data.DataPoints[0].Exemplars
	default:
		t.Fatalf("unexpected aggregation %T", data)
	}
	var values []N
	for _, sample := range exemplars {
		values = append(values, sample.Value)
	}
	assert.ElementsMatch(t, samples, values)
}

type finishExemplarCallbackReservoir struct {
	offer, collect func()
	sample         []exemplar.Exemplar
}

func (r *finishExemplarCallbackReservoir) Offer(
	_ context.Context,
	at time.Time,
	value exemplar.Value,
	attrs []attribute.KeyValue,
) {
	if r.offer != nil {
		r.offer()
	}
	r.sample = []exemplar.Exemplar{{Time: at, Value: value, FilteredAttributes: attrs}}
}

func (r *finishExemplarCallbackReservoir) Collect(dest *[]exemplar.Exemplar) {
	if r.collect != nil {
		r.collect()
	}
	*dest = append((*dest)[:0], r.sample...)
}
