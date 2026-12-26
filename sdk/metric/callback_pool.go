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
// callbacks across collections. Workers start lazily on the first non-empty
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

// runBatch runs every callback in cbs and multi on a worker or the collection's
// sequential fallback, then blocks until all have returned. A callback panic or
// runtime.Goexit is re-raised on the caller.
//
// Each iteration starts exactly one callback, on a worker (a send pairs with
// one receive) or on the fallback.
func (p *callbackPool) runBatch(ctx context.Context, cbs []func(context.Context) error, multi *list.List) error {
	if len(cbs)+multi.Len() == 0 {
		return nil
	}
	b := p.batches.Get().(*callbackBatch)
	defer p.batches.Put(b)

	p.ensureStarted()
	b.begin(ctx, cbs, multi)

	// fallback is one extra worker for this collection only, so one reader
	// can't block another when every worker is busy.
	var fallback chan struct{}
	for range b.cbs {
		// Prefer an idle worker, so the common path needs no fallback.
		select {
		case p.jobs <- b:
			continue
		default:
		}
		if fallback == nil {
			fallback = make(chan struct{}, 1)
		}
		// No ctx.Done case, as in sequential mode: callbacks get ctx and must
		// honor it, and this only waits on a worker or our own fallback.
		select {
		case p.jobs <- b:
			// A worker received b and will call b.runOne().
		case fallback <- struct{}{}:
			// Pass fallback by value so it doesn't escape to the heap on the fast path.
			go func(ch <-chan struct{}) {
				defer func() { <-ch }()
				b.runOne()
			}(fallback)
		}
	}
	return b.wait()
}

func (p *callbackPool) ensureStarted() {
	p.startOnce.Do(func() {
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
// flat view begin materializes from the pipeline's callbacks (left truncated
// by wait so appends reuse the backing array); next is the atomic cursor
// workers claim through.
type callbackBatch struct {
	cbs  []func(context.Context) error
	next atomic.Int32

	wg sync.WaitGroup

	// mu guards err, panicked, panicVal, and goexited. ctx and cbs are set by
	// begin, before runBatch hands b to any worker or fallback.
	mu       sync.Mutex
	err      error
	panicked bool
	panicVal any
	goexited bool
	ctx      context.Context
}

// begin loads cbs and multi for one collection under ctx; wait resets b for
// reuse.
func (b *callbackBatch) begin(ctx context.Context, cbs []func(context.Context) error, multi *list.List) {
	b.cbs = append(b.cbs, cbs...)
	for e := multi.Front(); e != nil; e = e.Next() {
		b.cbs = append(b.cbs, e.Value.(multiCallback))
	}
	b.ctx = ctx
	b.next.Store(-1)
	b.wg.Add(len(b.cbs))
}

// runOne claims the next callback via the atomic cursor and runs it, recording
// any returned error, panic, or runtime.Goexit into the batch.
func (b *callbackBatch) runOne() {
	defer b.wg.Done()
	i := b.next.Add(1)
	cb := b.cbs[i]
	// Capture panic or runtime.Goexit so wait re-raises it on the caller; an
	// unrecovered worker panic would otherwise crash the host.
	var (
		err                error
		returned, panicked bool
		panicVal           any
	)
	defer func() {
		if !returned && !panicked {
			b.mu.Lock()
			b.goexited = true
			b.mu.Unlock()
		}
	}()
	func() {
		defer func() {
			if !returned {
				panicVal = recover()
			}
		}()
		err = cb(b.ctx)
		returned = true
	}()
	// Only a recovered panic gets here without returning, even panic(nil) under
	// GODEBUG=panicnil=1, where recover returns nil just as for runtime.Goexit.
	panicked = !returned

	b.mu.Lock()
	defer b.mu.Unlock()
	if panicked && !b.panicked {
		b.panicked, b.panicVal = true, panicVal
	}
	if err != nil {
		b.err = errors.Join(b.err, err)
	}
}

// wait blocks until every submitted callback has returned, resets the batch,
// and re-raises any callback panic or runtime.Goexit on the caller.
//
// cbs is truncated rather than nil'd so its backing array survives for the
// next collection's appends.
func (b *callbackBatch) wait() error {
	b.wg.Wait()

	b.mu.Lock()
	panicked, panicVal, goexited, err := b.panicked, b.panicVal, b.goexited, b.err
	b.ctx, b.panicked, b.panicVal, b.goexited, b.err = nil, false, nil, false, nil
	// Clear before truncating so unregistered callbacks past a smaller
	// reuse's prefix don't stay reachable through the backing array.
	clear(b.cbs)
	b.cbs = b.cbs[:0]
	b.mu.Unlock()

	if panicked {
		panic(panicVal)
	}
	if goexited {
		runtime.Goexit()
	}
	return err
}
