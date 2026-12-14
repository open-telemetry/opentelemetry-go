// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package trace

import (
	"weak"

	"go.opentelemetry.io/otel/sdk/instrumentation"
)

const (
	minTracerCacheSweepInterval = 64
	tracerCacheSweepBatchSize   = 16
	tracerCacheScopeBlockSize   = 64
)

// tracerCache holds weak references to tracers. All access is protected by
// TracerProvider.mu. The scope queue lets each miss visit a bounded number of
// entries even when the map has a large capacity or many stale entries.
type tracerCache struct {
	entries         map[instrumentation.Scope]weak.Pointer[tracer]
	previousEntries map[instrumentation.Scope]weak.Pointer[tracer]
	scopes          *tracerScopeQueue

	missesUntilSweep int
	remaining        int
	peakSize         int
}

func (c *tracerCache) lookup(scope instrumentation.Scope) weak.Pointer[tracer] {
	ptr := c.entries[scope]
	if ptr == (weak.Pointer[tracer]{}) && c.previousEntries != nil {
		ptr = c.previousEntries[scope]
	}
	return ptr
}

func (c *tracerCache) store(scope instrumentation.Scope, t *tracer) {
	if c.entries == nil {
		c.entries = make(map[instrumentation.Scope]weak.Pointer[tracer])
		c.missesUntilSweep = minTracerCacheSweepInterval
	}
	c.maintain()

	ptr := weak.Make(t)
	// Leave existing scopes in their place in the queue, including when
	// replacing a collected tracer whose scope has yet to be swept.
	if _, exists := c.previousEntries[scope]; exists {
		c.previousEntries[scope] = ptr
		return
	}
	if _, exists := c.entries[scope]; !exists {
		// A small map can be swept in one batch without a separate queue.
		if c.scopes == nil && len(c.entries) == tracerCacheSweepBatchSize {
			c.scopes = new(tracerScopeQueue)
			for key := range c.entries {
				c.scopes.push(key)
			}
		}
		if c.scopes != nil {
			c.scopes.push(scope)
		}
	}
	c.entries[scope] = ptr
	c.peakSize = max(c.peakSize, len(c.entries))
}

func (c *tracerCache) maintain() {
	if c.remaining == 0 {
		c.missesUntilSweep--
		if c.missesUntilSweep != 0 {
			return
		}
		if c.scopes == nil {
			for scope, ptr := range c.entries {
				if ptr.Value() == nil {
					delete(c.entries, scope)
				}
			}
			c.missesUntilSweep = minTracerCacheSweepInterval
			return
		}
		c.remaining = len(c.entries)
	}

	// During a sweep, visit the scopes that were present when it started.
	// During a rebuild, visit the scopes that still belong to the old map.
	// New scopes and visited live scopes are appended after both prefixes.
	source := c.entries
	rebuilding := c.previousEntries != nil
	if rebuilding {
		source = c.previousEntries
	}
	batch := min(c.remaining, tracerCacheSweepBatchSize)
	for range batch {
		scope := c.scopes.pop()
		ptr := source[scope]
		if ptr.Value() == nil {
			delete(source, scope)
			continue
		}
		if rebuilding {
			c.entries[scope] = ptr
			delete(source, scope)
		}
		c.scopes.push(scope)
	}
	c.remaining -= batch
	if c.remaining > 0 {
		return
	}

	interval := max(minTracerCacheSweepInterval, len(c.entries))
	if rebuilding {
		c.previousEntries = nil
		c.peakSize = len(c.entries)
	} else if 4*interval < c.peakSize {
		// Rebuild below 25% occupancy and keep the small-cache floor.
		// Grow the replacement as entries move over, without a large up-front
		// allocation or a full copy under the provider mutex.
		c.previousEntries = c.entries
		c.entries = make(map[instrumentation.Scope]weak.Pointer[tracer])
		c.remaining = len(c.previousEntries)
		c.peakSize = 0
		if c.remaining > 0 {
			return
		}
		c.previousEntries = nil
	}
	c.missesUntilSweep = interval
}

// tracerScopeQueue stores scope keys in fixed-size blocks so growing or
// compacting the queue never requires copying all keys. It retains one spare
// block to reuse during a sweep.
type tracerScopeQueue struct {
	first, last, spare *tracerScopeBlock
	read               int
}

type tracerScopeBlock struct {
	scopes [tracerCacheScopeBlockSize]instrumentation.Scope
	next   *tracerScopeBlock
	count  int
}

func (q *tracerScopeQueue) push(scope instrumentation.Scope) {
	if q.last == nil || q.last.count == len(q.last.scopes) {
		block := q.spare
		if block == nil {
			block = new(tracerScopeBlock)
		}
		q.spare = nil
		if q.last == nil {
			q.first = block
		} else {
			q.last.next = block
		}
		q.last = block
	}
	q.last.scopes[q.last.count] = scope
	q.last.count++
}

func (q *tracerScopeQueue) pop() instrumentation.Scope {
	block := q.first
	scope := block.scopes[q.read]
	block.scopes[q.read] = instrumentation.Scope{}
	q.read++
	if q.read == block.count {
		q.first = block.next
		if q.first == nil {
			q.last = nil
		}
		q.read = 0
		block.next = nil
		block.count = 0
		q.spare = block
	}
	return scope
}
