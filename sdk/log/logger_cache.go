// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"weak"

	"go.opentelemetry.io/otel/sdk/instrumentation"
)

const (
	minLoggerCacheSweepInterval = 64
	loggerCacheSweepBatchSize   = 16
	loggerCacheScopeBlockSize   = 64
)

// loggerCache holds weak references to loggers. All access is protected by
// LoggerProvider.loggersMu. The scope queue lets each miss visit a bounded number of
// entries even when the map has a large capacity or many stale entries.
type loggerCache struct {
	entries         map[instrumentation.Scope]weak.Pointer[logger]
	previousEntries map[instrumentation.Scope]weak.Pointer[logger]
	scopes          *loggerScopeQueue

	missesUntilSweep int
	remaining        int
	peakSize         int
}

func (c *loggerCache) lookup(scope instrumentation.Scope) weak.Pointer[logger] {
	ptr := c.entries[scope]
	if ptr == (weak.Pointer[logger]{}) && c.previousEntries != nil {
		ptr = c.previousEntries[scope]
	}
	return ptr
}

func (c *loggerCache) store(scope instrumentation.Scope, l *logger) {
	if c.entries == nil {
		c.entries = make(map[instrumentation.Scope]weak.Pointer[logger])
		c.missesUntilSweep = minLoggerCacheSweepInterval
	}
	c.maintain()

	ptr := weak.Make(l)
	// Leave existing scopes in their place in the queue, including when
	// replacing a collected logger whose scope has yet to be swept.
	if _, exists := c.previousEntries[scope]; exists {
		c.previousEntries[scope] = ptr
		return
	}
	if _, exists := c.entries[scope]; !exists {
		// A small map can be swept in one batch without a separate queue.
		if c.scopes == nil && len(c.entries) == loggerCacheSweepBatchSize {
			c.scopes = new(loggerScopeQueue)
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

func (c *loggerCache) maintain() {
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
			c.missesUntilSweep = minLoggerCacheSweepInterval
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
	batch := min(c.remaining, loggerCacheSweepBatchSize)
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

	interval := max(minLoggerCacheSweepInterval, len(c.entries))
	if rebuilding {
		c.previousEntries = nil
		c.peakSize = len(c.entries)
	} else if 4*interval < c.peakSize {
		// Rebuild below 25% occupancy and keep the small-cache floor.
		// Grow the replacement as entries move over, without a large up-front
		// allocation or a full copy under the provider mutex.
		c.previousEntries = c.entries
		c.entries = make(map[instrumentation.Scope]weak.Pointer[logger])
		c.remaining = len(c.previousEntries)
		c.peakSize = 0
		if c.remaining > 0 {
			return
		}
		c.previousEntries = nil
	}
	c.missesUntilSweep = interval
}

// loggerScopeQueue stores scope keys in fixed-size blocks so growing or
// compacting the queue never requires copying all keys. It retains one spare
// block to reuse during a sweep.
type loggerScopeQueue struct {
	first, last, spare *loggerScopeBlock
	read               int
}

type loggerScopeBlock struct {
	scopes [loggerCacheScopeBlockSize]instrumentation.Scope
	next   *loggerScopeBlock
	count  int
}

func (q *loggerScopeQueue) push(scope instrumentation.Scope) {
	if q.last == nil || q.last.count == len(q.last.scopes) {
		block := q.spare
		if block == nil {
			block = new(loggerScopeBlock)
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

func (q *loggerScopeQueue) pop() instrumentation.Scope {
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
