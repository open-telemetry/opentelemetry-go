// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"sync"
	"time"

	"go.opentelemetry.io/otel/sdk/internal/x"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// synchronousCumulativeExemplarSince is the cutoff for exemplars exported by a
// synchronous cumulative aggregation. Reservoir Collect keeps stored exemplars
// and only resets sampling state, so the same exemplar is attached to every
// later collection unless it is filtered here.
//
// A zero time exports every stored exemplar. That is the default. When
// OTEL_GO_X_CUMULATIVE_EXEMPLAR_DEDUPLICATION is enabled, exemplars recorded
// before lastCollect are omitted, matching precomputed cumulative aggregations.
func synchronousCumulativeExemplarSince(lastCollect time.Time) time.Time {
	if !x.CumulativeExemplarDeduplication.Enabled() {
		return time.Time{}
	}
	return lastCollect
}

var exemplarPool = sync.Pool{
	New: func() any { return new([]exemplar.Exemplar) },
}

func collectExemplars[N int64 | float64](out *[]metricdata.Exemplar[N], f func(*[]exemplar.Exemplar)) {
	collectExemplarsAfter[N](out, time.Time{}, f)
}

func collectExemplarsAfter[N int64 | float64](
	out *[]metricdata.Exemplar[N],
	startTime time.Time,
	f func(*[]exemplar.Exemplar),
) {
	dest := exemplarPool.Get().(*[]exemplar.Exemplar)
	defer func() {
		clear(*dest) // Erase elements to let GC collect objects.
		*dest = (*dest)[:0]
		exemplarPool.Put(dest)
	}()

	*dest = reset(*dest, len(*out), cap(*out))

	f(dest)

	*out = reset(*out, len(*dest), cap(*dest))
	i := 0
	for _, e := range *dest {
		if !startTime.IsZero() && e.Time.Before(startTime) {
			continue
		}
		(*out)[i].FilteredAttributes = e.FilteredAttributes
		(*out)[i].Time = e.Time
		(*out)[i].SpanID = e.SpanID
		(*out)[i].TraceID = e.TraceID

		switch e.Value.Type() {
		case exemplar.Int64ValueType:
			(*out)[i].Value = N(e.Value.Int64())
		case exemplar.Float64ValueType:
			(*out)[i].Value = N(e.Value.Float64())
		}
		i++
	}
	*out = (*out)[:i]
}
