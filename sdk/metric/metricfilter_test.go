// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

type testAggregationMetricFilter struct {
	ReaderOption
	testMetric func(instrumentation.Scope, string, uint8, string) int
	testAttrs  func(instrumentation.Scope, string, uint8, string, attribute.Set) int
}

func (testAggregationMetricFilter) Experimental() {}

func (f testAggregationMetricFilter) TestMetric(
	scope instrumentation.Scope,
	name string,
	kind uint8,
	unit string,
) int {
	return f.testMetric(scope, name, kind, unit)
}

func (f testAggregationMetricFilter) TestAttributes(
	scope instrumentation.Scope,
	name string,
	kind uint8,
	unit string,
	attrs attribute.Set,
) int {
	return f.testAttrs(scope, name, kind, unit, attrs)
}

func TestFilterScopeMetrics(t *testing.T) {
	keep := attribute.NewSet(attribute.String("keep", "true"))
	drop := attribute.NewSet(attribute.String("drop", "true"))

	metrics := func(name string) []metricdata.Metrics {
		return []metricdata.Metrics{{
			Name: name,
			Data: metricdata.Sum[int64]{
				DataPoints: []metricdata.DataPoint[int64]{
					{Attributes: keep, Value: 1},
					{Attributes: drop, Value: 2},
				},
			},
		}}
	}

	tests := []struct {
		name         string
		scopeMetrics []metricdata.ScopeMetrics
		filter       testAggregationMetricFilter
		assert       func(*testing.T, []metricdata.ScopeMetrics)
	}{
		{
			name: "Accept",
			scopeMetrics: []metricdata.ScopeMetrics{{
				Metrics: metrics("metric"),
			}},
			filter: testAggregationMetricFilter{
				testMetric: func(instrumentation.Scope, string, uint8, string) int {
					return metricFilterAccept
				},
			},
			assert: func(t *testing.T, got []metricdata.ScopeMetrics) {
				require.Len(t, got, 1)
				require.Len(t, got[0].Metrics, 1)
				assert.Equal(t, 2, dataPointCount(got[0].Metrics[0].Data))
			},
		},
		{
			name: "Drop",
			scopeMetrics: []metricdata.ScopeMetrics{{
				Metrics: metrics("metric"),
			}},
			filter: testAggregationMetricFilter{
				testMetric: func(instrumentation.Scope, string, uint8, string) int {
					return metricFilterDrop
				},
			},
			assert: func(t *testing.T, got []metricdata.ScopeMetrics) {
				assert.Empty(t, got)
			},
		},
		{
			name: "AcceptPartial",
			scopeMetrics: []metricdata.ScopeMetrics{{
				Metrics: metrics("metric"),
			}},
			filter: testAggregationMetricFilter{
				testMetric: func(instrumentation.Scope, string, uint8, string) int {
					return metricFilterAcceptPartial
				},
				testAttrs: func(_ instrumentation.Scope, _ string, _ uint8, _ string, attrs attribute.Set) int {
					if attrs.Equals(&drop) {
						return metricFilterAttrDrop
					}
					return metricFilterAttrAccept
				},
			},
			assert: func(t *testing.T, got []metricdata.ScopeMetrics) {
				require.Len(t, got, 1)
				require.Len(t, got[0].Metrics, 1)
				assert.Equal(t, 1, dataPointCount(got[0].Metrics[0].Data))
			},
		},
		{
			name: "AcceptPartial drops all data points",
			scopeMetrics: []metricdata.ScopeMetrics{{
				Metrics: metrics("metric"),
			}},
			filter: testAggregationMetricFilter{
				testMetric: func(instrumentation.Scope, string, uint8, string) int {
					return metricFilterAcceptPartial
				},
				testAttrs: func(instrumentation.Scope, string, uint8, string, attribute.Set) int {
					return metricFilterAttrDrop
				},
			},
			assert: func(t *testing.T, got []metricdata.ScopeMetrics) {
				assert.Empty(t, got)
			},
		},
		{
			name: "Drop empty scope",
			scopeMetrics: []metricdata.ScopeMetrics{
				{Scope: instrumentation.Scope{Name: "drop"}, Metrics: metrics("drop")},
				{Scope: instrumentation.Scope{Name: "keep"}, Metrics: metrics("keep")},
			},
			filter: testAggregationMetricFilter{
				testMetric: func(_ instrumentation.Scope, name string, _ uint8, _ string) int {
					if name == "drop" {
						return metricFilterDrop
					}
					return metricFilterAccept
				},
			},
			assert: func(t *testing.T, got []metricdata.ScopeMetrics) {
				require.Len(t, got, 1)
				require.Len(t, got[0].Metrics, 1)
				assert.Equal(t, "keep", got[0].Scope.Name)
				assert.Equal(t, 2, dataPointCount(got[0].Metrics[0].Data))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := filterScopeMetrics(tt.scopeMetrics, tt.filter, filterInPlace)
			tt.assert(t, got)
		})
	}
}

func TestFilterScopeMetricsAcceptPartialAggregations(t *testing.T) {
	keep := attribute.NewSet(attribute.String("keep", "true"))
	drop := attribute.NewSet(attribute.String("drop", "true"))
	filter := testAggregationMetricFilter{
		testMetric: func(instrumentation.Scope, string, uint8, string) int {
			return metricFilterAcceptPartial
		},
		testAttrs: func(_ instrumentation.Scope, _ string, _ uint8, _ string, attrs attribute.Set) int {
			if attrs.Equals(&drop) {
				return metricFilterAttrDrop
			}
			return metricFilterAttrAccept
		},
	}

	tests := []struct {
		name    string
		newData func() metricdata.Aggregation
		want    metricdata.Aggregation
	}{
		{
			name: "Sum int64",
			newData: func() metricdata.Aggregation {
				return metricdata.Sum[int64]{
					DataPoints: []metricdata.DataPoint[int64]{{Attributes: drop}, {Attributes: keep}},
				}
			},
			want: metricdata.Sum[int64]{DataPoints: []metricdata.DataPoint[int64]{{Attributes: keep}}},
		},
		{
			name: "Sum float64",
			newData: func() metricdata.Aggregation {
				return metricdata.Sum[float64]{
					DataPoints: []metricdata.DataPoint[float64]{{Attributes: drop}, {Attributes: keep}},
				}
			},
			want: metricdata.Sum[float64]{DataPoints: []metricdata.DataPoint[float64]{{Attributes: keep}}},
		},
		{
			name: "Gauge int64",
			newData: func() metricdata.Aggregation {
				return metricdata.Gauge[int64]{
					DataPoints: []metricdata.DataPoint[int64]{{Attributes: drop}, {Attributes: keep}},
				}
			},
			want: metricdata.Gauge[int64]{DataPoints: []metricdata.DataPoint[int64]{{Attributes: keep}}},
		},
		{
			name: "Gauge float64",
			newData: func() metricdata.Aggregation {
				return metricdata.Gauge[float64]{
					DataPoints: []metricdata.DataPoint[float64]{{Attributes: drop}, {Attributes: keep}},
				}
			},
			want: metricdata.Gauge[float64]{DataPoints: []metricdata.DataPoint[float64]{{Attributes: keep}}},
		},
		{
			name: "Histogram int64",
			newData: func() metricdata.Aggregation {
				return metricdata.Histogram[int64]{
					DataPoints: []metricdata.HistogramDataPoint[int64]{{Attributes: drop}, {Attributes: keep}},
				}
			},
			want: metricdata.Histogram[int64]{DataPoints: []metricdata.HistogramDataPoint[int64]{{Attributes: keep}}},
		},
		{
			name: "Histogram float64",
			newData: func() metricdata.Aggregation {
				return metricdata.Histogram[float64]{
					DataPoints: []metricdata.HistogramDataPoint[float64]{{Attributes: drop}, {Attributes: keep}},
				}
			},
			want: metricdata.Histogram[float64]{
				DataPoints: []metricdata.HistogramDataPoint[float64]{{Attributes: keep}},
			},
		},
		{
			name: "ExponentialHistogram int64",
			newData: func() metricdata.Aggregation {
				return metricdata.ExponentialHistogram[int64]{
					DataPoints: []metricdata.ExponentialHistogramDataPoint[int64]{
						{Attributes: drop},
						{Attributes: keep},
					},
				}
			},
			want: metricdata.ExponentialHistogram[int64]{
				DataPoints: []metricdata.ExponentialHistogramDataPoint[int64]{{Attributes: keep}},
			},
		},
		{
			name: "ExponentialHistogram float64",
			newData: func() metricdata.Aggregation {
				return metricdata.ExponentialHistogram[float64]{
					DataPoints: []metricdata.ExponentialHistogramDataPoint[float64]{
						{Attributes: drop},
						{Attributes: keep},
					},
				}
			},
			want: metricdata.ExponentialHistogram[float64]{
				DataPoints: []metricdata.ExponentialHistogramDataPoint[float64]{{Attributes: keep}},
			},
		},
		{
			name: "Summary",
			newData: func() metricdata.Aggregation {
				return metricdata.Summary{
					DataPoints: []metricdata.SummaryDataPoint{{Attributes: drop}, {Attributes: keep}},
				}
			},
			want: metricdata.Summary{DataPoints: []metricdata.SummaryDataPoint{{Attributes: keep}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shared := tt.newData()
			got := filterScopeMetrics([]metricdata.ScopeMetrics{{
				Metrics: []metricdata.Metrics{{Name: "metric", Data: shared}},
			}}, filter, filterSharedData)
			require.Len(t, got, 1)
			require.Len(t, got[0].Metrics, 1)
			assert.Equal(t, tt.want, got[0].Metrics[0].Data)
			assert.Equal(t, tt.newData(), shared)

			got = filterScopeMetrics([]metricdata.ScopeMetrics{{
				Metrics: []metricdata.Metrics{{Name: "metric", Data: tt.newData()}},
			}}, filter, filterInPlace)
			require.Len(t, got, 1)
			require.Len(t, got[0].Metrics, 1)
			assert.Equal(t, tt.want, got[0].Metrics[0].Data)
		})
	}
}

func TestFilterAcceptSharedExponentialHistogramBuckets(t *testing.T) {
	point := metricdata.ExponentialHistogramDataPoint[float64]{
		Count:          5,
		PositiveBucket: metricdata.ExponentialBucket{Counts: []uint64{3}},
		NegativeBucket: metricdata.ExponentialBucket{Counts: []uint64{2}},
	}
	hist := metricdata.ExponentialHistogram[float64]{
		DataPoints: []metricdata.ExponentialHistogramDataPoint[float64]{point},
	}
	filter := testAggregationMetricFilter{
		testMetric: func(instrumentation.Scope, string, uint8, string) int { return metricFilterAccept },
	}
	got := filterScopeMetrics(
		[]metricdata.ScopeMetrics{{Metrics: []metricdata.Metrics{{Data: hist}}}},
		filter,
		filterSharedData,
	)
	require.Len(t, got, 1)
	require.Len(t, got[0].Metrics, 1)
	cloned := got[0].Metrics[0].Data.(metricdata.ExponentialHistogram[float64])
	require.Equal(t, hist, cloned)
	cloned.DataPoints[0].PositiveBucket.Counts[0]++
	cloned.DataPoints[0].NegativeBucket.Counts[0]++
	assert.Equal(t, []uint64{3}, hist.DataPoints[0].PositiveBucket.Counts)
	assert.Equal(t, []uint64{2}, hist.DataPoints[0].NegativeBucket.Counts)
}

func TestFilterSharedHistogramOwnsNestedSlices(t *testing.T) {
	keep := attribute.NewSet(attribute.Bool("keep", true))
	for _, tc := range []struct {
		name   string
		result int
	}{{"Accept", metricFilterAccept}, {"AcceptPartial", metricFilterAcceptPartial}} {
		t.Run(tc.name, func(t *testing.T) {
			point := metricdata.HistogramDataPoint[int64]{
				Attributes: keep, Bounds: []float64{10}, BucketCounts: []uint64{1, 0},
				Exemplars: []metricdata.Exemplar[int64]{{SpanID: []byte{1}}},
			}
			hist := metricdata.Histogram[int64]{DataPoints: []metricdata.HistogramDataPoint[int64]{{}, point}}
			filter := testAggregationMetricFilter{
				testMetric: func(instrumentation.Scope, string, uint8, string) int { return tc.result },
				testAttrs: func(_ instrumentation.Scope, _ string, _ uint8, _ string, attrs attribute.Set) int {
					if attrs.Equals(&keep) {
						return metricFilterAttrAccept
					}
					return metricFilterAttrDrop
				},
			}
			got := filterScopeMetrics(
				[]metricdata.ScopeMetrics{{Metrics: []metricdata.Metrics{{Data: hist}}}},
				filter,
				filterSharedData,
			)
			require.Len(t, got, 1)
			pts := got[0].Metrics[0].Data.(metricdata.Histogram[int64]).DataPoints
			if tc.result == metricFilterAccept {
				require.Len(t, pts, 2)
			} else {
				require.Len(t, pts, 1)
			}
			kept := pts[len(pts)-1]
			kept.Bounds[0] = 20
			kept.BucketCounts[0] = 2
			kept.Exemplars[0].SpanID[0] = 2
			assert.Equal(t, []float64{10}, point.Bounds)
			assert.Equal(t, []uint64{1, 0}, point.BucketCounts)
			assert.Equal(t, []byte{1}, point.Exemplars[0].SpanID)
		})
	}
}

func TestFilterHistogramDataPointsPreservesStorage(t *testing.T) {
	drop := attribute.NewSet(attribute.String("id", "drop"))
	keep1 := attribute.NewSet(attribute.String("id", "keep1"))
	keep2 := attribute.NewSet(attribute.String("id", "keep2"))

	points := []metricdata.HistogramDataPoint[int64]{
		{Attributes: drop, BucketCounts: []uint64{1, 0}},
		{Attributes: keep1, BucketCounts: []uint64{2, 0}},
		{Attributes: keep2, BucketCounts: []uint64{0, 3}},
	}

	filtered := filterHistogramDataPoints(points, func(attrs attribute.Set) bool {
		return !attrs.Equals(&drop)
	})

	require.Len(t, filtered, 2)
	assert.Equal(t, keep1, filtered[0].Attributes)
	assert.Equal(t, keep2, filtered[1].Attributes)
	assert.Equal(t, []uint64{2, 0}, filtered[0].BucketCounts)
	assert.Equal(t, []uint64{0, 3}, filtered[1].BucketCounts)

	// Simulate collection reusing storage beyond the filtered slice.
	reused := filtered[:len(points)]
	reused[2].BucketCounts[0] = 99
	reused[2].BucketCounts[1] = 99

	assert.Equal(t, []uint64{2, 0}, filtered[0].BucketCounts)
	assert.Equal(t, []uint64{0, 3}, filtered[1].BucketCounts)
}

// testMetricFilterOption is a fake ReaderOption that also satisfies the
// internal metricFilter interface. It lets stable-package tests exercise the
// MetricFilter plumbing without importing the experimental x package.
type testMetricFilterOption struct {
	ReaderOption
	testMetric     func(instrumentation.Scope, string, uint8, string) int
	testAttributes func(instrumentation.Scope, string, uint8, string, attribute.Set) int
}

func (testMetricFilterOption) Experimental() {}

func (o testMetricFilterOption) TestMetric(
	scope instrumentation.Scope,
	name string,
	kind uint8,
	unit string,
) int {
	return o.testMetric(scope, name, kind, unit)
}

func (o testMetricFilterOption) TestAttributes(
	scope instrumentation.Scope,
	name string,
	kind uint8,
	unit string,
	attrs attribute.Set,
) int {
	return o.testAttributes(scope, name, kind, unit, attrs)
}

// testExporter is a minimal Exporter for tests that need a PeriodicReader.
type testExporter struct{}

func (testExporter) Temporality(InstrumentKind) metricdata.Temporality {
	return metricdata.CumulativeTemporality
}

func (testExporter) Aggregation(InstrumentKind) Aggregation { return AggregationDefault{} }

func (testExporter) Export(context.Context, *metricdata.ResourceMetrics) error {
	return nil
}
func (testExporter) ForceFlush(context.Context) error { return nil }
func (testExporter) Shutdown(context.Context) error   { return nil }

// experimentalReaderOption embeds ReaderOption and only implements
// Experimental(). It is used to verify that experimental reader options do not
// panic when the embedded option interface is never applied.
type experimentalReaderOption struct{ ReaderOption }

func (experimentalReaderOption) Experimental() {}

func sumDataPointCount(rm *metricdata.ResourceMetrics, name string) int {
	m := findMetricByName(rm, name)
	if m == nil {
		return 0
	}
	sum, ok := m.Data.(metricdata.Sum[int64])
	if !ok {
		return -1
	}
	return len(sum.DataPoints)
}
