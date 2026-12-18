// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/internal/reservoir"
)

// FilteredExemplarReservoir wraps a [exemplar.Reservoir] with a filter.
type FilteredExemplarReservoir[N int64 | float64] interface {
	// Offer accepts the parameters associated with a measurement. The
	// parameters will be stored as an exemplar if the filter decides to
	// sample the measurement.
	//
	// The passed ctx needs to contain any baggage or span that were active
	// when the measurement was made. This information may be used by the
	// Reservoir in making a sampling decision.
	//
	// The lazy parameter provides filtered attribute details when sampled,
	// allowing dropped attributes to be computed only if the measurement is sampled.
	Offer(ctx context.Context, val N, lazy lazyFilteredAttributes)
	// Collect returns held exemplars that this reservoir has not already
	// exported. The returned samples are recorded, so a later call omits
	// them even if the underlying reservoir still stores them.
	Collect(dest *[]exemplar.Exemplar)
}

// filteredExemplarReservoir handles the pre-sampled exemplar of measurements made.
type filteredExemplarReservoir[N int64 | float64] struct {
	filter    exemplar.Filter
	reservoir exemplar.Reservoir
	// The exemplar.Reservoir is not required to be concurrent safe, but
	// implementations can indicate that they are concurrent-safe by embedding
	// reservoir.ConcurrentSafe in order to improve performance.
	reservoirMux   sync.Mutex
	concurrentSafe bool
	// exported is the set of samples returned by the previous Collect. Dedup
	// uses this identity, not the exemplar timestamp: an offer can take its
	// timestamp and then pause until after Collect has copied the reservoir.
	exported map[exportedKey]struct{}
}

// exportedKey identifies a sample that a collection already returned.
// The timestamp is the Unix instant, matching time.Time.Equal, so a new offer
// that reuses a reservoir slot stays distinct even when its timestamp is older
// than the collection that missed it.
type exportedKey struct {
	unixNano int64
	val      exemplar.Value
	traceID  [16]byte
	spanID   [8]byte
	attrs    string
}

// NewFilteredExemplarReservoir creates a [FilteredExemplarReservoir] which only offers values
// that are allowed by the filter.
func NewFilteredExemplarReservoir[N int64 | float64](
	f exemplar.Filter,
	r exemplar.Reservoir,
) FilteredExemplarReservoir[N] {
	_, concurrentSafe := r.(reservoir.ConcurrentSafe)
	return &filteredExemplarReservoir[N]{
		filter:         f,
		reservoir:      r,
		concurrentSafe: concurrentSafe,
	}
}

func (f *filteredExemplarReservoir[N]) Offer(ctx context.Context, val N, lazy lazyFilteredAttributes) {
	if f.filter(ctx) {
		// only record the current time if we are sampling this measurement.
		ts := time.Now()
		attr := lazy.Dropped()
		if !f.concurrentSafe {
			f.reservoirMux.Lock()
			defer f.reservoirMux.Unlock()
		}
		f.reservoir.Offer(ctx, ts, exemplar.NewValue(val), attr)
	}
}

func (f *filteredExemplarReservoir[N]) Collect(dest *[]exemplar.Exemplar) {
	if !f.concurrentSafe {
		f.reservoirMux.Lock()
		defer f.reservoirMux.Unlock()
	}
	f.reservoir.Collect(dest)
	if len(*dest) == 0 {
		f.exported = nil
		return
	}

	prior := f.exported
	next := make(map[exportedKey]struct{}, len(*dest))
	n := 0
	for _, e := range *dest {
		id := snapshotKey(e)
		next[id] = struct{}{}
		if _, seen := prior[id]; seen {
			continue
		}
		(*dest)[n] = e
		n++
	}
	*dest = (*dest)[:n]
	f.exported = next
}

func snapshotKey(e exemplar.Exemplar) exportedKey {
	var id exportedKey
	id.unixNano = e.Time.UnixNano()
	id.val = e.Value
	copy(id.traceID[:], e.TraceID)
	copy(id.spanID[:], e.SpanID)
	id.attrs = exportedAttrs(e.FilteredAttributes)
	return id
}

func exportedAttrs(kvs []attribute.KeyValue) string {
	if len(kvs) == 0 {
		return ""
	}
	emitted := make([]string, len(kvs))
	n := 0
	for i, kv := range kvs {
		emitted[i] = kv.Value.Emit()
		n += len(kv.Key) + len(emitted[i]) + 2
	}
	var b strings.Builder
	b.Grow(n)
	for i, kv := range kvs {
		b.WriteString(string(kv.Key))
		b.WriteByte('=')
		b.WriteString(emitted[i])
		b.WriteByte(0)
	}
	return b.String()
}
