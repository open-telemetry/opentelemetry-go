// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/internal/reservoir"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestConcurrentSafeFilteredReservoir(t *testing.T) {
	for _, tc := range []struct {
		desc                 string
		reservoir            exemplar.Reservoir
		expectConcurrentSafe bool
	}{
		{
			desc:                 "concurrent safe",
			reservoir:            &concurrentSafeReservoir{},
			expectConcurrentSafe: true,
		},
		{
			desc:                 "not concurrent safe",
			reservoir:            &notConcurrentSafeReservoir{},
			expectConcurrentSafe: false,
		},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			reservoir := NewFilteredExemplarReservoir[int64](exemplar.AlwaysOnFilter, tc.reservoir)
			var wg sync.WaitGroup
			for range 5 {
				wg.Go(func() {
					reservoir.Offer(t.Context(), 25, lazyFilteredAttributes{})
				})
			}
			wg.Wait()
			into := []exemplar.Exemplar{}
			reservoir.Collect(&into)
			assert.Len(t, into, 1)
			assert.Equal(t, reservoir.(*filteredExemplarReservoir[int64]).concurrentSafe, tc.expectConcurrentSafe)
		})
	}
}

func TestFilteredExemplarReservoir_Offer(t *testing.T) {
	orig := attribute.NewSet(attribute.String("k1", "v1"), attribute.String("k2", "v2"))
	for _, tc := range []struct {
		desc           string
		filter         exemplar.Filter
		attrFilter     attribute.Filter
		wantOffered    bool
		wantAttributes []attribute.KeyValue
	}{
		{
			desc:           "sampled with dropped attributes",
			filter:         exemplar.AlwaysOnFilter,
			attrFilter:     func(kv attribute.KeyValue) bool { return kv.Key == "k1" },
			wantOffered:    true,
			wantAttributes: []attribute.KeyValue{attribute.String("k2", "v2")},
		},
		{
			desc:           "sampled with no dropped attributes",
			filter:         exemplar.AlwaysOnFilter,
			attrFilter:     nil,
			wantOffered:    true,
			wantAttributes: nil,
		},
		{
			desc:           "not sampled",
			filter:         exemplar.AlwaysOffFilter,
			attrFilter:     nil,
			wantOffered:    false,
			wantAttributes: nil,
		},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			mockRes := &notConcurrentSafeReservoir{}
			res := NewFilteredExemplarReservoir[int64](tc.filter, mockRes)
			lazy := newLazyFilteredAttributes(orig, tc.attrFilter)
			res.Offer(t.Context(), 10, lazy)
			assert.Equal(t, tc.wantOffered, mockRes.offered)
			assert.Equal(t, tc.wantAttributes, mockRes.ex.FilteredAttributes)
		})
	}
}

func TestAggregators_OfferToReservoir(t *testing.T) {
	DropReservoir[int64](attribute.NewSet()).Offer(t.Context(), 1, lazyFilteredAttributes{})

	mockRes := &notConcurrentSafeReservoir{}
	newRes := func(attribute.Set) FilteredExemplarReservoir[int64] {
		return NewFilteredExemplarReservoir[int64](exemplar.AlwaysOnFilter, mockRes)
	}
	ctx := t.Context()
	lazy := newLazyFilteredAttributes(attribute.NewSet(attribute.String("k", "v")), nil)

	for _, tc := range []struct {
		desc    string
		measure func()
	}{
		{
			desc:    "DeltaSum",
			measure: func() { newDeltaSum[int64](true, 10, newRes).measure(ctx, 10, lazy) },
		},
		{
			desc:    "DeltaLastValue",
			measure: func() { newDeltaLastValue[int64](10, newRes).measure(ctx, 10, lazy) },
		},
		{
			desc:    "DeltaHistogram",
			measure: func() { newDeltaHistogram[int64]([]float64{1, 10}, false, false, 10, newRes).measure(ctx, 10, lazy) },
		},
		{
			desc: "CumulativeHistogram",
			measure: func() {
				newCumulativeHistogram[int64]([]float64{1, 10}, false, false, 10, newRes).measure(ctx, 10, lazy)
			},
		},
		{
			desc: "DeltaExpoHistogram",
			measure: func() {
				newDeltaExpoHistogram[int64](160, 20, false, false, 2, newRes).measure(ctx, 10, lazy)
			},
		},
		{
			desc: "CumulativeExpoHistogram",
			measure: func() {
				measure, _ := newCumulativeExpoHistogram[int64](160, 20, false, false, 2, newRes)
				measure(ctx, 10, lazy)
			},
		},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			mockRes.offered = false
			tc.measure()
			assert.True(t, mockRes.offered)
		})
	}
}

type notConcurrentSafeReservoir struct {
	offered bool
	ex      exemplar.Exemplar
}

func (r *notConcurrentSafeReservoir) Offer(
	_ context.Context,
	t time.Time,
	val exemplar.Value,
	attr []attribute.KeyValue,
) {
	r.offered = true
	r.ex = exemplar.Exemplar{
		FilteredAttributes: attr,
		Time:               t,
		Value:              val,
	}
}

func (r *notConcurrentSafeReservoir) Collect(dest *[]exemplar.Exemplar) {
	*dest = make([]exemplar.Exemplar, 1)
	(*dest)[0].FilteredAttributes = r.ex.FilteredAttributes
	(*dest)[0].Time = r.ex.Time
	(*dest)[0].Value = r.ex.Value
	*dest = (*dest)[:1]
}

type concurrentSafeReservoir struct {
	base notConcurrentSafeReservoir
	sync.Mutex
	reservoir.ConcurrentSafe
}

func (r *concurrentSafeReservoir) Offer(
	ctx context.Context,
	t time.Time,
	val exemplar.Value,
	attr []attribute.KeyValue,
) {
	r.Lock()
	defer r.Unlock()
	r.base.Offer(ctx, t, val, attr)
}

func (r *concurrentSafeReservoir) Collect(dest *[]exemplar.Exemplar) {
	r.Lock()
	defer r.Unlock()
	r.base.Collect(dest)
}

// pausingReservoir stores one exemplar. The first Offer waits until release is
// closed, after the caller has been told that the offer has captured its
// timestamp and entered the reservoir.
type pausingReservoir struct {
	reservoir.ConcurrentSafe

	mu      sync.Mutex
	stored  []exemplar.Exemplar
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (r *pausingReservoir) Offer(_ context.Context, t time.Time, val exemplar.Value, attr []attribute.KeyValue) {
	if r.release != nil {
		r.once.Do(func() {
			close(r.entered)
			<-r.release
		})
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stored = []exemplar.Exemplar{{
		FilteredAttributes: append([]attribute.KeyValue(nil), attr...),
		Time:               t,
		Value:              val,
	}}
}

func (r *pausingReservoir) Collect(dest *[]exemplar.Exemplar) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]exemplar.Exemplar, len(r.stored))
	copy(out, r.stored)
	*dest = out
}

func TestFilteredReservoirEmptySnapshotResetsExported(t *testing.T) {
	samples := []exemplar.Exemplar{{
		Time:  time.Unix(1, 0),
		Value: exemplar.NewValue[int64](1),
	}}
	inner := &seededReservoir{samples: samples}
	res := NewFilteredExemplarReservoir[int64](exemplar.AlwaysOnFilter, inner).(*filteredExemplarReservoir[int64])

	var dest []exemplar.Exemplar
	res.Collect(&dest)
	require.Len(t, dest, 1)

	inner.samples = nil
	res.Collect(&dest)
	require.Empty(t, dest)
	require.Nil(t, res.exported)

	inner.samples = samples
	res.Collect(&dest)
	require.Len(t, dest, 1)
}

func TestFilteredReservoirDoesNotDropExemplarOfferedAcrossCollection(t *testing.T) {
	inner := &pausingReservoir{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	res := NewFilteredExemplarReservoir[int64](exemplar.AlwaysOnFilter, inner)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		res.Offer(t.Context(), 7, lazyFilteredAttributes{})
	}()
	<-inner.entered

	// The offer has already captured its timestamp and is paused before the
	// sample is stored. This collection must not record that sample as exported.
	var missed []exemplar.Exemplar
	res.Collect(&missed)
	assert.Empty(t, missed)

	close(inner.release)
	wg.Wait()

	var exported []exemplar.Exemplar
	res.Collect(&exported)
	require.Len(t, exported, 1)
	assert.Equal(t, int64(7), exported[0].Value.Int64())

	// The reservoir still holds the sample, and its timestamp is before this
	// collection. It was exported once and must not be returned again.
	var again []exemplar.Exemplar
	res.Collect(&again)
	assert.Empty(t, again)
	var held []exemplar.Exemplar
	inner.Collect(&held)
	require.Len(t, held, 1)
}

func TestCumulativeSumExportsExemplarOfferedAcrossCollectionOnce(t *testing.T) {
	inner := &pausingReservoir{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	measure, compute := Builder[int64]{
		Temporality: metricdata.CumulativeTemporality,
		ReservoirFunc: func(attribute.Set) FilteredExemplarReservoir[int64] {
			return NewFilteredExemplarReservoir[int64](exemplar.AlwaysOnFilter, inner)
		},
	}.Sum(true)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		measure(t.Context(), 7, attribute.NewSet())
	}()
	<-inner.entered

	exemplars := func() []metricdata.Exemplar[int64] {
		t.Helper()
		var dest metricdata.Aggregation
		require.Equal(t, 1, compute(&dest))
		sum, ok := dest.(metricdata.Sum[int64])
		require.True(t, ok)
		require.Len(t, sum.DataPoints, 1)
		return sum.DataPoints[0].Exemplars
	}

	assert.Empty(t, exemplars())
	close(inner.release)
	wg.Wait()

	got := exemplars()
	require.Len(t, got, 1)
	assert.Equal(t, int64(7), got[0].Value)
	assert.Empty(t, exemplars())
}

func TestFilteredReservoirDistinguishesFilteredAttributeIdentity(t *testing.T) {
	ts := time.Unix(1, 0)
	val := exemplar.NewValue[int64](1)

	for _, tc := range []struct {
		desc   string
		first  []attribute.KeyValue
		second []attribute.KeyValue
	}{
		{
			desc:   "int vs string value",
			first:  []attribute.KeyValue{attribute.Int64("id", 1)},
			second: []attribute.KeyValue{attribute.String("id", "1")},
		},
		{
			desc:   "equals sign in key vs value",
			first:  []attribute.KeyValue{attribute.String("a=b", "c")},
			second: []attribute.KeyValue{attribute.String("a", "b=c")},
		},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			inner := &notConcurrentSafeReservoir{}
			res := NewFilteredExemplarReservoir[int64](exemplar.AlwaysOnFilter, inner)

			inner.Offer(t.Context(), ts, val, tc.first)
			var dest []exemplar.Exemplar
			res.Collect(&dest)
			require.Len(t, dest, 1)
			assert.Equal(t, tc.first, dest[0].FilteredAttributes)

			inner.Offer(t.Context(), ts, val, tc.second)
			res.Collect(&dest)
			require.Len(t, dest, 1)
			assert.Equal(t, tc.second, dest[0].FilteredAttributes)

			// An unchanged third collection is still suppressed.
			res.Collect(&dest)
			assert.Empty(t, dest)
		})
	}
}
