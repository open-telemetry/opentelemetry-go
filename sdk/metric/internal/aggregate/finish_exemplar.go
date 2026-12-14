// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"context"
	"sync"
	"time"

	"go.opentelemetry.io/otel/sdk/metric/internal/finish"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// finishExemplarReservoir separates numeric admission from user callbacks. Each
// offer joins an epoch before releasing numeric admission. Collection switches
// epochs and reopens numeric admission before waiting for earlier callbacks, so
// those callbacks can synchronously record another measurement.
type finishExemplarReservoir[N int64 | float64] struct {
	reservoir FilteredExemplarReservoir[N]
	offers    *finishExemplarOffers
}

type finishExemplarOffers struct {
	// The point's numeric lifecycle protects hot. Its collection semaphore
	// prevents reuse of a cold epoch until all its offers have completed.
	hot    uint32
	epochs [2]finishExemplarEpoch
}

type finishExemplarEpoch struct {
	lifecycle finish.Lifecycle
	// Collection blocks the next epoch's sampled offers, but leaves its
	// filters runnable so rejected nested records do not wait on collection.
	samples sync.Cond
	mu      sync.Mutex
	blocked bool
}

func newFinishExemplarReservoir[N int64 | float64](r FilteredExemplarReservoir[N]) finishExemplarReservoir[N] {
	result := finishExemplarReservoir[N]{reservoir: r}
	if _, drop := r.(*dropRes[N]); !drop {
		result.offers = new(finishExemplarOffers)
		for i := range result.offers.epochs {
			result.offers.epochs[i].samples.L = &result.offers.epochs[i].mu
		}
	}
	return result
}

func (r *finishExemplarReservoir[N]) offer(
	ctx context.Context,
	value N,
	lazy lazyFilteredAttributes,
	measurement finish.Measurement,
) {
	if r.offers == nil {
		measurement.Release()
		return
	}
	// An epoch cannot be retired while numeric admission is held.
	epoch := &r.offers.epochs[r.offers.hot]
	offer, _ := epoch.lifecycle.AcquireMeasurement()
	measurement.Release()
	defer offer.Release()
	if filtered, ok := r.reservoir.(*filteredExemplarReservoir[N]); ok {
		if filtered.filter(ctx) {
			epoch.waitForSamples()
			filtered.offer(ctx, value, lazy)
		}
		return
	}
	epoch.waitForSamples()
	r.reservoir.Offer(ctx, value, lazy)
}

func (e *finishExemplarEpoch) waitForSamples() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for e.blocked {
		e.samples.Wait()
	}
}

func (e *finishExemplarEpoch) blockSamples() {
	e.mu.Lock()
	e.blocked = true
	e.mu.Unlock()
}

func (e *finishExemplarEpoch) unblockSamples() {
	e.mu.Lock()
	e.blocked = false
	e.samples.Broadcast()
	e.mu.Unlock()
}

func (r *finishExemplarReservoir[N]) collect(dest *[]metricdata.Exemplar[N], collection finish.Collection) {
	var cold *finish.Lifecycle
	if r.offers != nil {
		cold = &r.offers.epochs[r.offers.hot].lifecycle
		r.offers.hot ^= 1
		// New numeric measurements can proceed, but their samples belong to
		// the next snapshot. Do not mix them into the current reservoir read.
		next := &r.offers.epochs[r.offers.hot]
		next.blockSamples()
		defer next.unblockSamples()
	}
	collection.Complete()
	if cold != nil {
		// No new offers can join cold. Keep numeric admission and filters
		// open while waiting, including when a callback calls Record itself.
		if drained, ok := cold.BeginCumulativeCollection(time.Time{}); ok {
			drained.Complete()
		}
	}
	// Keep one reservoir for the lifetime: Collect preserves its samples.
	// Its existing wrapper serializes custom Offer and Collect callbacks.
	collectExemplars(dest, r.reservoir.Collect)
}

// shutdown follows retirement of the point's numeric lifecycle, so no new
// offers can be admitted. Retire retains cancellation while draining callbacks.
func (r *finishExemplarReservoir[N]) shutdown(ctx context.Context) error {
	if r.offers != nil {
		for i := range r.offers.epochs {
			if err := r.offers.epochs[i].lifecycle.Retire(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}
