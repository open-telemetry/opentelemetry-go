// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"container/list"
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
)

// callbackPool is a shared set of worker goroutines that execute observable
// callbacks across collections. Workers start lazily on the first dispatched
// batch, so a provider that is never collected has none running. The
// MeterProvider owns one pool and shares it across its pipelines; workers
// run until MeterProvider.Shutdown tears them down.
type callbackPool struct {
	jobs      chan *callbackBatch
	done      <-chan struct{}
	cancel    context.CancelFunc
	workers   int
	startOnce sync.Once
	// batches recycles callbackBatch values across collections so runBatch
	// doesn't allocate one per call.
	batches sync.Pool
}

func newCallbackPool(workers int) *callbackPool {
	ctx, cancel := context.WithCancel(context.Background())
	p := &callbackPool{
		jobs:    make(chan *callbackBatch),
		done:    ctx.Done(),
		cancel:  cancel,
		workers: workers,
	}
	p.batches.New = func() any { return &callbackBatch{} }
	return p
}

// runBatch dispatches every callback in cbs to a worker, then blocks until
// all have returned. A callback panic or runtime.Goexit is re-raised on the
// caller.
//
// Each send on p.jobs pairs atomically with one worker receive, and runOne
// claims an index via the batch's atomic cursor, so one iteration executes
// exactly one callback. If the pool is stopped mid-dispatch, remaining
// iterations run inline on the caller through the same runOne path, as in
// sequential mode.
func (p *callbackPool) runBatch(ctx context.Context, cbs *list.List) error {
	b := p.batches.Get().(*callbackBatch)
	defer func() {
		// An inline callback's runtime.Goexit skips wait while workers may
		// still hold b; leave such a batch to the GC.
		if b.drained() {
			p.batches.Put(b)
		}
	}()

	p.ensureStarted()

	for e := cbs.Front(); e != nil; e = e.Next() {
		b.cbs = append(b.cbs, e.Value.(func(context.Context) error))
	}
	b.ctx = ctx
	b.next.Store(-1)
	b.wg.Add(len(b.cbs))
	for range b.cbs {
		select {
		case p.jobs <- b:
			// A worker received b and will call b.runOne().
		case <-p.done:
			b.runOne()
		}
	}
	return b.wait()
}

func (p *callbackPool) ensureStarted() {
	p.startOnce.Do(func() {
		// Skip if stop ran before any batch arrived; runBatch's done-channel
		// select then runs the callbacks inline on the caller.
		select {
		case <-p.done:
			return
		default:
		}
		for range p.workers {
			go p.worker()
		}
	})
}

// worker is a named method so tests can count live workers by a stable symbol
// in a goroutine profile.
func (p *callbackPool) worker() {
	stopped := false
	// Replace this worker if a callback unwinds it via runtime.Goexit, so the
	// pool never runs out.
	defer func() {
		if !stopped {
			go p.worker()
		}
	}()
	for {
		select {
		case b := <-p.jobs:
			b.runOne()
		case <-p.done:
			stopped = true
			return
		}
	}
}

// stop signals the workers to exit. It never waits on them or on an in-flight
// collection: Shutdown must preserve the sequential default's non-blocking
// behavior. Idempotent and nil-safe.
func (p *callbackPool) stop() {
	if p != nil {
		p.cancel()
	}
}

// callbackBatch is one collection's work and accounting on a shared pool,
// reused across collections to avoid per-collection allocations. cbs is the
// flat view runBatch materializes from its list.List source (left truncated
// by wait so appends reuse the backing array); next is the atomic cursor
// workers claim through.
type callbackBatch struct {
	cbs  []func(context.Context) error
	next atomic.Int32

	wg sync.WaitGroup

	// mu guards err, panicVal, and goexited. ctx and cbs are published by
	// runBatch, which happens-before any worker's receive through the
	// unbuffered jobs channel.
	mu       sync.Mutex
	err      error
	panicVal any
	goexited bool
	ctx      context.Context
}

// runOne claims the next callback via the atomic cursor and runs it, recording
// any returned error, panic, or runtime.Goexit into the batch.
func (b *callbackBatch) runOne() {
	defer b.wg.Done()
	i := b.next.Add(1)
	cb := b.cbs[i]
	completedNormally := false
	// Capture panic or runtime.Goexit so wait re-raises it on the caller; an
	// unrecovered worker panic would otherwise crash the host.
	defer func() {
		r := recover()
		if completedNormally {
			return
		}
		b.mu.Lock()
		if r == nil {
			b.goexited = true
		} else if b.panicVal == nil {
			b.panicVal = r
		}
		b.mu.Unlock()
	}()
	e := cb(b.ctx)
	completedNormally = true
	if e != nil {
		b.mu.Lock()
		b.err = errors.Join(b.err, e)
		b.mu.Unlock()
	}
}

// drained reports whether b holds no callbacks. runBatch fills b.cbs and only
// wait empties it, after every callback has returned, so a drained batch is
// safe to reuse.
func (b *callbackBatch) drained() bool {
	return len(b.cbs) == 0
}

// wait blocks until every submitted callback has returned, resets the batch,
// and re-raises any callback panic or runtime.Goexit on the caller.
//
// cbs is truncated rather than nil'd so its backing array survives for the
// next collection's appends.
func (b *callbackBatch) wait() error {
	b.wg.Wait()

	b.mu.Lock()
	panicVal, goexited, err := b.panicVal, b.goexited, b.err
	b.ctx, b.panicVal, b.goexited, b.err = nil, nil, false, nil
	// Clear before truncating so unregistered callbacks past a smaller
	// reuse's prefix don't stay reachable through the backing array.
	clear(b.cbs)
	b.cbs = b.cbs[:0]
	b.mu.Unlock()

	if panicVal != nil {
		panic(panicVal)
	}
	if goexited {
		runtime.Goexit()
	}
	return err
}
