// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package finish

import "time"

// SnapshotLifecycle bounds Finish timestamps by the collections that observe
// them. Its zero value is ready for use and must not be copied after first use.
// Measurements use the embedded Lifecycle's admission protocol.
type SnapshotLifecycle struct {
	Lifecycle
	collected time.Time // Protected by control.
}

// Finish marks an active lifetime for retirement, without allowing a delayed
// request to move its end before an already collected point.
func (l *SnapshotLifecycle) Finish(at time.Time) bool {
	l.control.Lock()
	defer l.control.Unlock()
	if !l.state.CompareAndSwap(uint32(lifecycleActive), uint32(lifecycleFinishPending)) {
		return false
	}
	if at.Before(l.collected) {
		at = l.collected
	}
	l.finished = at
	return true
}

// SnapshotCollection describes an exclusive numeric snapshot. Complete must be
// called exactly once, before invoking user callbacks that may record again.
type SnapshotCollection struct {
	Collection
	preserveFinish bool
}

// Complete reopens admission or retires the lifetime. A Finish later than a
// cumulative snapshot remains pending for a subsequent collection.
func (c SnapshotCollection) Complete() {
	if c.preserveFinish {
		c.lifecycle.state.Store(uint32(c.restore))
		c.lifecycle.control.Unlock()
		return
	}
	c.Collection.Complete()
}

// BeginCumulativeCollection closes admission until the numeric snapshot is
// complete. A Finish after at remains pending, so the snapshot cannot extend
// past its collection boundary.
func (l *SnapshotLifecycle) BeginCumulativeCollection(at time.Time) (SnapshotCollection, bool) {
	collection, ok := l.Lifecycle.BeginCumulativeCollection(at)
	if !ok {
		return SnapshotCollection{}, false
	}
	future := collection.time.After(at)
	if future {
		collection.time = at
		collection.retire = false
	}
	l.collected = collection.time
	return SnapshotCollection{Collection: collection, preserveFinish: future}, true
}

// BeginDeltaCollection closes admission until the numeric snapshot is complete.
// The snapshot ends no later than at, which is the next delta interval's start.
func (l *SnapshotLifecycle) BeginDeltaCollection(at time.Time) (SnapshotCollection, bool) {
	collection, ok := l.Lifecycle.BeginDeltaCollection(at)
	if !ok {
		return SnapshotCollection{}, false
	}
	if collection.time.After(at) {
		collection.time = at
	}
	l.collected = collection.time
	return SnapshotCollection{Collection: collection}, true
}
