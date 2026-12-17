// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"fmt"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
)

// seededReservoir returns a fixed set of samples. Collect is what the benchmark
// measures; Offer is not part of the timed work.
type seededReservoir struct {
	samples []exemplar.Exemplar
}

func (r *seededReservoir) Offer(context.Context, time.Time, exemplar.Value, []attribute.KeyValue) {
}

func (r *seededReservoir) Collect(dest *[]exemplar.Exemplar) {
	*dest = append((*dest)[:0], r.samples...)
}

func BenchmarkFilteredReservoirCollect(b *testing.B) {
	for _, n := range []int{1, 8, 20, 64} {
		samples := make([]exemplar.Exemplar, n)
		base := time.Unix(1_700_000_000, 0).UTC()
		for i := range samples {
			samples[i] = exemplar.Exemplar{
				Time:    base.Add(time.Duration(i) * time.Millisecond),
				Value:   exemplar.NewValue[int64](int64(i)),
				TraceID: []byte{byte(i), 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
				SpanID:  []byte{byte(i), 1, 2, 3, 4, 5, 6, 7},
				FilteredAttributes: []attribute.KeyValue{
					attribute.String("http.route", "/v1/items"),
					attribute.Int("attempt", i),
				},
			}
		}
		inner := &seededReservoir{samples: samples}

		b.Run(fmt.Sprintf("populated/%d", n), func(b *testing.B) {
			reservoirs := make([]FilteredExemplarReservoir[int64], b.N)
			for i := range reservoirs {
				reservoirs[i] = NewFilteredExemplarReservoir[int64](exemplar.AlwaysOnFilter, inner)
			}
			dest := make([]exemplar.Exemplar, 0, n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				dest = dest[:0]
				reservoirs[i].Collect(&dest)
			}
		})

		b.Run(fmt.Sprintf("idle/%d", n), func(b *testing.B) {
			res := NewFilteredExemplarReservoir[int64](exemplar.AlwaysOnFilter, inner)
			dest := make([]exemplar.Exemplar, 0, n)
			res.Collect(&dest)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				dest = dest[:0]
				res.Collect(&dest)
			}
		})
	}
}
