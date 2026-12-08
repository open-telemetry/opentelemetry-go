// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"slices"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

const (
	metricFilterAccept = iota
	metricFilterDrop
	metricFilterAcceptPartial
)

const (
	metricFilterAttrAccept = iota
	metricFilterAttrDrop
)

type filterStorage uint8

const (
	filterInPlace filterStorage = iota
	filterSharedData
)

// These values must match AggregationKind in sdk/metric/x.
const (
	aggregationKindUnknown uint8 = iota
	aggregationKindSum
	aggregationKindGauge
	aggregationKindHistogram
	aggregationKindExponentialHistogram
	aggregationKindSummary
)

// metricFilter is an internal, private mirror of the experimental metricFilter
// interface from the 'x' package. It is duplicated here to avoid package
// import cycles and layer violations while leveraging Go's implicit interfaces.
type metricFilter interface {
	Experimental()
	TestMetric(scope instrumentation.Scope, name string, kind uint8, unit string) int
	TestAttributes(
		scope instrumentation.Scope,
		name string,
		kind uint8,
		unit string,
		attrs attribute.Set,
	) int
}

// filterScopeMetrics compacts scopes and metrics in-place. Shared data points
// are copied when kept. Empty scopes are dropped.
func filterScopeMetrics(
	sm []metricdata.ScopeMetrics,
	filter metricFilter,
	storage filterStorage,
) []metricdata.ScopeMetrics {
	i := 0
	for idx := range sm {
		sm[idx].Metrics = filterMetrics(sm[idx].Scope, sm[idx].Metrics, filter, storage)
		if len(sm[idx].Metrics) == 0 {
			continue
		}
		sm[i], sm[idx] = sm[idx], sm[i]
		i++
	}
	return sm[:i]
}

// filterMetrics filters metrics in-place via read/write-index compaction:
// kept metrics move to the front and the returned slice views only them.
// A metric left with zero data points after partial filtering is dropped.
func filterMetrics(
	scope instrumentation.Scope,
	metrics []metricdata.Metrics,
	filter metricFilter,
	storage filterStorage,
) []metricdata.Metrics {
	j := 0
	for i := range metrics {
		kind := aggregationKind(metrics[i].Data)
		switch filter.TestMetric(scope, metrics[i].Name, kind, metrics[i].Unit) {
		case metricFilterAccept:
			if storage == filterSharedData {
				metrics[i].Data = cloneAggregation(metrics[i].Data)
			}
		case metricFilterAcceptPartial:
			keep := func(attrs attribute.Set) bool {
				return filter.TestAttributes(
					scope,
					metrics[i].Name,
					kind,
					metrics[i].Unit,
					attrs,
				) == metricFilterAttrAccept
			}
			if storage == filterSharedData {
				metrics[i].Data = cloneMatchingAggregation(metrics[i].Data, keep)
			} else {
				metrics[i].Data = filterAggregationInPlace(metrics[i].Data, keep)
			}
			if dataPointCount(metrics[i].Data) == 0 {
				continue
			}
		default: // metricFilterDrop
			continue
		}
		metrics[j], metrics[i] = metrics[i], metrics[j]
		j++
	}
	if storage == filterSharedData {
		clear(metrics[j:])
	}
	return metrics[:j]
}

func aggregationKind(data metricdata.Aggregation) uint8 {
	switch data.(type) {
	case metricdata.Sum[int64], metricdata.Sum[float64]:
		return aggregationKindSum
	case metricdata.Gauge[int64], metricdata.Gauge[float64]:
		return aggregationKindGauge
	case metricdata.Histogram[int64], metricdata.Histogram[float64]:
		return aggregationKindHistogram
	case metricdata.ExponentialHistogram[int64], metricdata.ExponentialHistogram[float64]:
		return aggregationKindExponentialHistogram
	case metricdata.Summary:
		return aggregationKindSummary
	default:
		return aggregationKindUnknown
	}
}

// dataPointCount returns the number of data points in data. Needed after
// AcceptPartial filtering to drop metrics left with zero data points: the
// exported spec disallows emitting a metric with no data points.
func dataPointCount(data metricdata.Aggregation) int {
	switch d := data.(type) {
	case metricdata.Sum[int64]:
		return len(d.DataPoints)
	case metricdata.Sum[float64]:
		return len(d.DataPoints)
	case metricdata.Gauge[int64]:
		return len(d.DataPoints)
	case metricdata.Gauge[float64]:
		return len(d.DataPoints)
	case metricdata.Histogram[int64]:
		return len(d.DataPoints)
	case metricdata.Histogram[float64]:
		return len(d.DataPoints)
	case metricdata.ExponentialHistogram[int64]:
		return len(d.DataPoints)
	case metricdata.ExponentialHistogram[float64]:
		return len(d.DataPoints)
	case metricdata.Summary:
		return len(d.DataPoints)
	default:
		return 0
	}
}

func cloneAggregation(data metricdata.Aggregation) metricdata.Aggregation {
	switch d := data.(type) {
	case metricdata.Sum[int64]:
		d.DataPoints = clonePoints(d.DataPoints, clonePoint[int64])
		return d
	case metricdata.Sum[float64]:
		d.DataPoints = clonePoints(d.DataPoints, clonePoint[float64])
		return d
	case metricdata.Gauge[int64]:
		d.DataPoints = clonePoints(d.DataPoints, clonePoint[int64])
		return d
	case metricdata.Gauge[float64]:
		d.DataPoints = clonePoints(d.DataPoints, clonePoint[float64])
		return d
	case metricdata.Histogram[int64]:
		d.DataPoints = clonePoints(d.DataPoints, cloneHistogramPoint[int64])
		return d
	case metricdata.Histogram[float64]:
		d.DataPoints = clonePoints(d.DataPoints, cloneHistogramPoint[float64])
		return d
	case metricdata.ExponentialHistogram[int64]:
		d.DataPoints = clonePoints(d.DataPoints, cloneExponentialHistogramPoint[int64])
		return d
	case metricdata.ExponentialHistogram[float64]:
		d.DataPoints = clonePoints(d.DataPoints, cloneExponentialHistogramPoint[float64])
		return d
	case metricdata.Summary:
		d.DataPoints = clonePoints(d.DataPoints, cloneSummaryPoint)
		return d
	default:
		return data
	}
}

func cloneMatchingAggregation(data metricdata.Aggregation, keep func(attribute.Set) bool) metricdata.Aggregation {
	switch d := data.(type) {
	case metricdata.Sum[int64]:
		d.DataPoints = cloneMatchingDataPoints(d.DataPoints, keep)
		return d
	case metricdata.Sum[float64]:
		d.DataPoints = cloneMatchingDataPoints(d.DataPoints, keep)
		return d
	case metricdata.Gauge[int64]:
		d.DataPoints = cloneMatchingDataPoints(d.DataPoints, keep)
		return d
	case metricdata.Gauge[float64]:
		d.DataPoints = cloneMatchingDataPoints(d.DataPoints, keep)
		return d
	case metricdata.Histogram[int64]:
		d.DataPoints = cloneMatchingHistogramDataPoints(d.DataPoints, keep)
		return d
	case metricdata.Histogram[float64]:
		d.DataPoints = cloneMatchingHistogramDataPoints(d.DataPoints, keep)
		return d
	case metricdata.ExponentialHistogram[int64]:
		d.DataPoints = cloneMatchingExponentialHistogramDataPoints(d.DataPoints, keep)
		return d
	case metricdata.ExponentialHistogram[float64]:
		d.DataPoints = cloneMatchingExponentialHistogramDataPoints(d.DataPoints, keep)
		return d
	case metricdata.Summary:
		d.DataPoints = cloneMatchingSummaryDataPoints(d.DataPoints, keep)
		return d
	default:
		return data
	}
}

func filterAggregationInPlace(data metricdata.Aggregation, keep func(attribute.Set) bool) metricdata.Aggregation {
	switch d := data.(type) {
	case metricdata.Sum[int64]:
		d.DataPoints = filterDataPoints(d.DataPoints, keep)
		return d
	case metricdata.Sum[float64]:
		d.DataPoints = filterDataPoints(d.DataPoints, keep)
		return d
	case metricdata.Gauge[int64]:
		d.DataPoints = filterDataPoints(d.DataPoints, keep)
		return d
	case metricdata.Gauge[float64]:
		d.DataPoints = filterDataPoints(d.DataPoints, keep)
		return d
	case metricdata.Histogram[int64]:
		d.DataPoints = filterHistogramDataPoints(d.DataPoints, keep)
		return d
	case metricdata.Histogram[float64]:
		d.DataPoints = filterHistogramDataPoints(d.DataPoints, keep)
		return d
	case metricdata.ExponentialHistogram[int64]:
		d.DataPoints = filterExponentialHistogramDataPoints(d.DataPoints, keep)
		return d
	case metricdata.ExponentialHistogram[float64]:
		d.DataPoints = filterExponentialHistogramDataPoints(d.DataPoints, keep)
		return d
	case metricdata.Summary:
		d.DataPoints = filterSummaryDataPoints(d.DataPoints, keep)
		return d
	default:
		return data
	}
}

func cloneExemplars[N int64 | float64](src []metricdata.Exemplar[N]) []metricdata.Exemplar[N] {
	out := slices.Clone(src)
	for i := range out {
		out[i].FilteredAttributes = slices.Clone(out[i].FilteredAttributes)
		out[i].SpanID = slices.Clone(out[i].SpanID)
		out[i].TraceID = slices.Clone(out[i].TraceID)
	}
	return out
}

func clonePoint[N int64 | float64](p metricdata.DataPoint[N]) metricdata.DataPoint[N] {
	p.Exemplars = cloneExemplars(p.Exemplars)
	return p
}

func cloneHistogramPoint[N int64 | float64](p metricdata.HistogramDataPoint[N]) metricdata.HistogramDataPoint[N] {
	p.Bounds = slices.Clone(p.Bounds)
	p.BucketCounts = slices.Clone(p.BucketCounts)
	p.Exemplars = cloneExemplars(p.Exemplars)
	return p
}

func cloneExponentialHistogramPoint[N int64 | float64](
	p metricdata.ExponentialHistogramDataPoint[N],
) metricdata.ExponentialHistogramDataPoint[N] {
	p.PositiveBucket.Counts = slices.Clone(p.PositiveBucket.Counts)
	p.NegativeBucket.Counts = slices.Clone(p.NegativeBucket.Counts)
	p.Exemplars = cloneExemplars(p.Exemplars)
	return p
}

func cloneSummaryPoint(p metricdata.SummaryDataPoint) metricdata.SummaryDataPoint {
	p.QuantileValues = slices.Clone(p.QuantileValues)
	return p
}

func clonePoints[P any](pts []P, clone func(P) P) []P {
	if pts == nil {
		return nil
	}
	out := make([]P, len(pts))
	for i := range pts {
		out[i] = clone(pts[i])
	}
	return out
}

func cloneMatchingDataPoints[N int64 | float64](
	pts []metricdata.DataPoint[N],
	keep func(attribute.Set) bool,
) []metricdata.DataPoint[N] {
	var kept []metricdata.DataPoint[N]
	for _, point := range pts {
		if keep(point.Attributes) {
			kept = append(kept, clonePoint(point))
		}
	}
	return kept
}

func filterDataPoints[N int64 | float64](
	pts []metricdata.DataPoint[N],
	keep func(attribute.Set) bool,
) []metricdata.DataPoint[N] {
	j := 0
	for i := range pts {
		if keep(pts[i].Attributes) {
			pts[j], pts[i] = pts[i], pts[j]
			j++
		}
	}
	return pts[:j]
}

func cloneMatchingHistogramDataPoints[N int64 | float64](
	pts []metricdata.HistogramDataPoint[N],
	keep func(attribute.Set) bool,
) []metricdata.HistogramDataPoint[N] {
	var kept []metricdata.HistogramDataPoint[N]
	for _, point := range pts {
		if keep(point.Attributes) {
			kept = append(kept, cloneHistogramPoint(point))
		}
	}
	return kept
}

func filterHistogramDataPoints[N int64 | float64](
	pts []metricdata.HistogramDataPoint[N],
	keep func(attribute.Set) bool,
) []metricdata.HistogramDataPoint[N] {
	j := 0
	for i := range pts {
		if keep(pts[i].Attributes) {
			pts[j], pts[i] = pts[i], pts[j]
			j++
		}
	}
	return pts[:j]
}

func cloneMatchingExponentialHistogramDataPoints[N int64 | float64](
	pts []metricdata.ExponentialHistogramDataPoint[N],
	keep func(attribute.Set) bool,
) []metricdata.ExponentialHistogramDataPoint[N] {
	var kept []metricdata.ExponentialHistogramDataPoint[N]
	for _, point := range pts {
		if keep(point.Attributes) {
			kept = append(kept, cloneExponentialHistogramPoint(point))
		}
	}
	return kept
}

func filterExponentialHistogramDataPoints[N int64 | float64](
	pts []metricdata.ExponentialHistogramDataPoint[N],
	keep func(attribute.Set) bool,
) []metricdata.ExponentialHistogramDataPoint[N] {
	j := 0
	for i := range pts {
		if keep(pts[i].Attributes) {
			pts[j], pts[i] = pts[i], pts[j]
			j++
		}
	}
	return pts[:j]
}

func cloneMatchingSummaryDataPoints(
	pts []metricdata.SummaryDataPoint,
	keep func(attribute.Set) bool,
) []metricdata.SummaryDataPoint {
	var kept []metricdata.SummaryDataPoint
	for _, point := range pts {
		if keep(point.Attributes) {
			kept = append(kept, cloneSummaryPoint(point))
		}
	}
	return kept
}

func filterSummaryDataPoints(
	pts []metricdata.SummaryDataPoint,
	keep func(attribute.Set) bool,
) []metricdata.SummaryDataPoint {
	j := 0
	for i := range pts {
		if keep(pts[i].Attributes) {
			pts[j], pts[i] = pts[i], pts[j]
			j++
		}
	}
	return pts[:j]
}
