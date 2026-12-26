// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mapi "go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/internal/x"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// TestCallbacks checks, in both modes, that single- and multi-instrument
// callbacks get Collect's context, record observations and join errors.
func TestCallbacks(t *testing.T) {
	forEachCallbackMode(t, func(t *testing.T) {
		reader := metric.NewManualReader()
		mp := metric.NewMeterProvider(metric.WithReader(reader))
		t.Cleanup(func() { _ = mp.Shutdown(t.Context()) })
		m := mp.Meter("test")

		type ctxKey struct{}
		errSingle := errors.New("single-instrument callback failed")
		errMulti := errors.New("multi-instrument callback failed")

		var gotSingleCtx, gotMultiCtx atomic.Value
		_, err := m.Int64ObservableCounter("single",
			mapi.WithInt64Callback(func(ctx context.Context, o mapi.Int64Observer) error {
				gotSingleCtx.Store(ctx.Value(ctxKey{}))
				o.Observe(10)
				return errSingle
			}))
		require.NoError(t, err)

		gauge, err := m.Int64ObservableGauge("multi")
		require.NoError(t, err)
		_, err = m.RegisterCallback(func(ctx context.Context, o mapi.Observer) error {
			gotMultiCtx.Store(ctx.Value(ctxKey{}))
			o.ObserveInt64(gauge, 42)
			return errMulti
		}, gauge)
		require.NoError(t, err)

		ctx := context.WithValue(t.Context(), ctxKey{}, "collect")
		var rm metricdata.ResourceMetrics
		err = reader.Collect(ctx, &rm)
		assert.ErrorIs(t, err, errSingle)
		assert.ErrorIs(t, err, errMulti)
		assert.Equal(t, "collect", gotSingleCtx.Load())
		assert.Equal(t, "collect", gotMultiCtx.Load())

		require.Len(t, rm.ScopeMetrics, 1)
		got := make(map[string]int64)
		for _, md := range rm.ScopeMetrics[0].Metrics {
			switch data := md.Data.(type) {
			case metricdata.Sum[int64]:
				got[md.Name] = data.DataPoints[0].Value
			case metricdata.Gauge[int64]:
				got[md.Name] = data.DataPoints[0].Value
			}
		}
		assert.Equal(t, int64(10), got["single"])
		assert.Equal(t, int64(42), got["multi"])
	})
}

// TestCallbacksRunAfterCancel checks in both modes that canceling Collect's
// context mid-collection doesn't skip the remaining callbacks.
func TestCallbacksRunAfterCancel(t *testing.T) {
	forEachCallbackMode(t, func(t *testing.T) {
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))

		reader := metric.NewManualReader()
		mp := metric.NewMeterProvider(metric.WithReader(reader))
		t.Cleanup(func() { _ = mp.Shutdown(t.Context()) })

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		const callbacks = 8
		for i := range callbacks {
			_, err := mp.Meter("test").Int64ObservableCounter(fmt.Sprintf("ctr%d", i),
				mapi.WithInt64Callback(func(_ context.Context, o mapi.Int64Observer) error {
					cancel()
					o.Observe(1)
					return nil
				}))
			require.NoError(t, err)
		}

		var rm metricdata.ResourceMetrics
		require.NoError(t, reader.Collect(ctx, &rm))
		require.Len(t, rm.ScopeMetrics, 1)
		assert.Len(t, rm.ScopeMetrics[0].Metrics, callbacks)
	})
}

// TestParallelCallbacksConcurrentSafe collects from two readers at once on the
// shared pool; each collection must see only its own observations and errors.
func TestParallelCallbacksConcurrentSafe(t *testing.T) {
	// Fewer workers than callbacks, so fallbacks run too.
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(2))
	t.Setenv("OTEL_GO_X_PARALLEL_CALLBACKS", "true")
	assertNoAdditionalWorkers(t)

	readerA := metric.NewManualReader()
	readerB := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(readerA), metric.WithReader(readerB))
	t.Cleanup(func() { _ = mp.Shutdown(t.Context()) })

	type roundKey struct{}
	type round struct {
		value int64
		err   error
	}
	const callbacks = 8
	for i := range callbacks {
		_, err := mp.Meter("test").Int64ObservableGauge(fmt.Sprintf("g%d", i),
			mapi.WithInt64Callback(func(ctx context.Context, o mapi.Int64Observer) error {
				r := ctx.Value(roundKey{}).(round)
				o.Observe(r.value)
				return r.err
			}))
		require.NoError(t, err)
	}

	collect := func(reader *metric.ManualReader, val int64, wantErr, otherErr error) {
		ctx := context.WithValue(t.Context(), roundKey{}, round{value: val, err: wantErr})
		var rm metricdata.ResourceMetrics
		err := reader.Collect(ctx, &rm)
		assert.ErrorIs(t, err, wantErr)
		assert.NotErrorIs(t, err, otherErr)

		if !assert.Len(t, rm.ScopeMetrics, 1) || !assert.Len(t, rm.ScopeMetrics[0].Metrics, callbacks) {
			return
		}
		for _, m := range rm.ScopeMetrics[0].Metrics {
			g, ok := m.Data.(metricdata.Gauge[int64])
			if assert.True(t, ok) && assert.Len(t, g.DataPoints, 1) {
				assert.Equal(t, val, g.DataPoints[0].Value, m.Name)
			}
		}
	}

	errA := errors.New("reader A")
	errB := errors.New("reader B")
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		<-start
		for range 10 {
			collect(readerA, 1, errA, errB)
			collect(readerA, 2, nil, errB)
		}
	})
	wg.Go(func() {
		<-start
		for range 10 {
			collect(readerB, 3, nil, errA)
			collect(readerB, 4, errB, errA)
		}
	})
	close(start)
	wg.Wait()
	require.NoError(t, mp.Shutdown(t.Context()))
}

// TestParallelCallbacksBlockedReaderDoesNotBlockOthers verifies that a reader
// holding the only worker and its fallback doesn't delay another reader.
func TestParallelCallbacksBlockedReaderDoesNotBlockOthers(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	t.Setenv("OTEL_GO_X_PARALLEL_CALLBACKS", "true")

	blocked := metric.NewManualReader()
	other := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(blocked), metric.WithReader(other))
	t.Cleanup(func() { _ = mp.Shutdown(t.Context()) })

	type blockKey struct{}
	held := make(chan struct{}, 2)
	release := make(chan struct{})
	// One callback holds the sole worker, the other holds blocked's fallback.
	for i := range 2 {
		_, err := mp.Meter("test").Int64ObservableCounter(fmt.Sprintf("ctr%d", i),
			mapi.WithInt64Callback(func(ctx context.Context, o mapi.Int64Observer) error {
				if ctx.Value(blockKey{}) != nil {
					held <- struct{}{}
					<-release
				}
				o.Observe(1)
				return nil
			}))
		require.NoError(t, err)
	}

	blockedDone := make(chan struct{})
	go func() {
		defer close(blockedDone)
		var rm metricdata.ResourceMetrics
		_ = blocked.Collect(context.WithValue(t.Context(), blockKey{}, true), &rm)
	}()
	t.Cleanup(func() {
		close(release)
		<-blockedDone
	})

	for range 2 {
		select {
		case <-held:
		case <-time.After(3 * time.Second):
			t.Fatal("blocked reader did not occupy both the worker and its fallback")
		}
	}

	var rm metricdata.ResourceMetrics
	done := make(chan error, 1)
	go func() { done <- other.Collect(t.Context(), &rm) }()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("a reader with blocked callbacks delayed another reader")
	}
	require.Len(t, rm.ScopeMetrics, 1)
	assert.Len(t, rm.ScopeMetrics[0].Metrics, 2)
}

// TestCallbackUnwind verifies that callback panics and runtime.Goexit propagate
// to the Collect caller in both modes, and subsequent collections still succeed.
func TestCallbackUnwind(t *testing.T) {
	const panicVal = "callback panic"
	cases := []struct {
		name        string
		unwind      func()
		assertFirst func(t *testing.T, collect func())
	}{
		{
			name:   "Panic",
			unwind: func() { panic(panicVal) },
			assertFirst: func(t *testing.T, collect func()) {
				assert.PanicsWithValue(t, panicVal, collect)
			},
		},
		{
			// Under panicnil=1, recover returns nil for panic(nil), as for Goexit.
			name:   "PanicNil",
			unwind: func() { panic(nil) },
			assertFirst: func(t *testing.T, collect func()) {
				t.Setenv("GODEBUG", "panicnil=1")
				assert.Panics(t, collect)
			},
		},
		{
			name:   "Goexit",
			unwind: runtime.Goexit,
			assertFirst: func(t *testing.T, collect func()) {
				assert.False(t, callCompleted(t, collect), "Goexit must end the collecting goroutine")
			},
		},
	}

	forEachCallbackMode(t, func(t *testing.T) {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))

				reader := metric.NewManualReader()
				mp := metric.NewMeterProvider(metric.WithReader(reader))
				t.Cleanup(func() { _ = mp.Shutdown(t.Context()) })

				var calls atomic.Int64
				_, err := mp.Meter("test").Int64ObservableCounter("ctr",
					mapi.WithInt64Callback(func(_ context.Context, o mapi.Int64Observer) error {
						if calls.Add(1) == 1 {
							tc.unwind()
						}
						o.Observe(1)
						return nil
					}))
				require.NoError(t, err)

				tc.assertFirst(t, func() {
					var rm metricdata.ResourceMetrics
					_ = reader.Collect(t.Context(), &rm)
				})

				var rm metricdata.ResourceMetrics
				require.NoError(t, reader.Collect(t.Context(), &rm))
				require.Len(t, rm.ScopeMetrics, 1)
				assert.Len(t, rm.ScopeMetrics[0].Metrics, 1)
			})
		}
	})
}

// TestParallelCallbacksGoexitMidBatch checks that a callback's runtime.Goexit
// frees its worker or fallback for the rest of the batch, and unwinds Collect
// only once every callback has returned.
func TestParallelCallbacksGoexitMidBatch(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	t.Setenv("OTEL_GO_X_PARALLEL_CALLBACKS", "true")
	assertNoAdditionalWorkers(t)

	reader := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(reader))
	t.Cleanup(func() { _ = mp.Shutdown(t.Context()) })

	const callbacks = 4
	var exiting sync.WaitGroup
	exiting.Add(callbacks - 1)
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock() // Frees the held callback if the test fails early.
	for i := range callbacks {
		_, err := mp.Meter("test").Int64ObservableCounter(fmt.Sprintf("ctr%d", i),
			mapi.WithInt64Callback(func(context.Context, mapi.Int64Observer) error {
				if i != 1 {
					exiting.Done()
					runtime.Goexit()
				}
				// Holds the worker or the fallback, so the rest need the other one.
				exiting.Wait()
				<-release
				return nil
			}))
		require.NoError(t, err)
	}

	returned := make(chan bool, 1)
	go func() {
		ok := false
		defer func() { returned <- ok }()
		var rm metricdata.ResourceMetrics
		_ = reader.Collect(t.Context(), &rm)
		ok = true
	}()
	// Collect either waits for the held callback or has already unwound.
	require.Eventually(t, func() bool {
		return len(returned) > 0 || countGoroutines(t, "sync.(*WaitGroup).Wait", "(*callbackBatch).wait") > 0
	}, 3*time.Second, time.Millisecond, "the other callbacks never finished")
	require.Empty(t, returned, "Collect must wait for every callback")

	unblock()
	select {
	case ok := <-returned:
		assert.False(t, ok, "Goexit must end the collecting goroutine")
	case <-time.After(3 * time.Second):
		t.Fatal("Collect did not unwind")
	}
}

// TestParallelCallbacksWorkerLifecycle checks that workers start on the first
// non-empty batch and Shutdown stops them, even if a PeriodicReader's final
// collection panics.
func TestParallelCallbacksWorkerLifecycle(t *testing.T) {
	t.Setenv("OTEL_GO_X_PARALLEL_CALLBACKS", "true")

	t.Run("EmptyBatch", func(t *testing.T) {
		reader := metric.NewManualReader()
		mp := metric.NewMeterProvider(metric.WithReader(reader))
		t.Cleanup(func() { _ = mp.Shutdown(t.Context()) })
		// Registered after Shutdown so it checks before Shutdown stops any workers.
		assertNoAdditionalWorkers(t)
		m := mp.Meter("test")

		ctr, err := m.Int64Counter("sync")
		require.NoError(t, err)
		ctr.Add(t.Context(), 1)

		gauge, err := m.Int64ObservableGauge("unregistered")
		require.NoError(t, err)
		reg, err := m.RegisterCallback(func(_ context.Context, o mapi.Observer) error {
			o.ObserveInt64(gauge, 1)
			return nil
		}, gauge)
		require.NoError(t, err)
		require.NoError(t, reg.Unregister())

		var rm metricdata.ResourceMetrics
		require.NoError(t, reader.Collect(t.Context(), &rm))
		runtime.Gosched()
	})

	t.Run("PanicInFinalCollect", func(t *testing.T) {
		assertNoAdditionalWorkers(t)
		const panicVal = "shutdown callback panic"
		reader := metric.NewPeriodicReader(nopExporter{}, metric.WithInterval(time.Hour))
		mp := metric.NewMeterProvider(metric.WithReader(reader))
		var calls atomic.Int64
		_, err := mp.Meter("test").Int64ObservableCounter("ctr",
			mapi.WithInt64Callback(func(_ context.Context, o mapi.Int64Observer) error {
				if calls.Add(1) > 1 {
					panic(panicVal)
				}
				o.Observe(1)
				return nil
			}))
		require.NoError(t, err)

		var rm metricdata.ResourceMetrics
		require.NoError(t, reader.Collect(t.Context(), &rm))
		// Eventually: an unscheduled worker has no frame yet. Absolute: a
		// baseline may still count another test's exiting workers.
		require.Eventually(t, func() bool {
			return countWorkers(t) >= runtime.GOMAXPROCS(0)
		}, time.Second, time.Millisecond, "a collection should start worker goroutines")

		assert.PanicsWithValue(t, panicVal, func() { _ = mp.Shutdown(t.Context()) })
	})
}

// TestShutdownDoesNotBlockOnInFlightCollect checks in both modes that Shutdown
// doesn't wait for an in-flight collection, which still finishes.
func TestShutdownDoesNotBlockOnInFlightCollect(t *testing.T) {
	forEachCallbackMode(t, func(t *testing.T) {
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
		assertNoAdditionalWorkers(t)

		reader := metric.NewManualReader()
		mp := metric.NewMeterProvider(metric.WithReader(reader))
		m := mp.Meter("test")

		const callbacks = 8
		inCallback := make(chan struct{}, callbacks)
		release := make(chan struct{})
		unblock := sync.OnceFunc(func() { close(release) })
		defer unblock() // Frees the callbacks if the test fails early.
		for i := range callbacks {
			_, err := m.Int64ObservableCounter(fmt.Sprintf("ctr%d", i),
				mapi.WithInt64Callback(func(_ context.Context, o mapi.Int64Observer) error {
					inCallback <- struct{}{}
					<-release
					o.Observe(1)
					return nil
				}))
			require.NoError(t, err)
		}

		var rm metricdata.ResourceMetrics
		collectDone := make(chan error, 1)
		go func() { collectDone <- reader.Collect(t.Context(), &rm) }()
		<-inCallback
		if x.ParallelCallbacks.Enabled() {
			<-inCallback // The worker is busy too, not just the fallback.
		}

		shutdownDone := make(chan error, 1)
		go func() {
			err := mp.Shutdown(t.Context())
			_ = mp.Shutdown(t.Context())
			shutdownDone <- err
		}()
		select {
		case err := <-shutdownDone:
			require.NoError(t, err)
		case <-time.After(3 * time.Second):
			t.Fatal("Shutdown blocked on an in-flight collection")
		}

		unblock()
		select {
		case err := <-collectDone:
			require.NoError(t, err)
		case <-time.After(3 * time.Second):
			t.Fatal("stopping the pool mid-batch left the collection unfinished")
		}
		require.Len(t, rm.ScopeMetrics, 1)
		assert.Len(t, rm.ScopeMetrics[0].Metrics, callbacks)
	})
}

// BenchmarkRunCallbacks compares the cost of a collection's callback phase with
// the parallel-callbacks feature disabled (sequential) versus enabled, across a
// range of registered callback counts.
func BenchmarkRunCallbacks(b *testing.B) {
	// Callback counts spanning the three regimes relative to the GOMAXPROCS-sized
	// pool:
	// * 2 is under-subscribed (fewer callbacks than typical cores, where
	// parallelism has least to gain and dispatch overhead is most visible)
	// * 8 is near a common core count (the break-even zone)
	// * 32 is over-subscribed (enough independent work that spreading it across workers should pay off).
	for _, n := range []int{2, 8, 32} {
		b.Run(fmt.Sprintf("Sequential/%d", n), func(b *testing.B) {
			b.Setenv("OTEL_GO_X_PARALLEL_CALLBACKS", "false")
			benchCollectCallbacks(b, n)
		})
		b.Run(fmt.Sprintf("Parallel/%d", n), func(b *testing.B) {
			b.Setenv("OTEL_GO_X_PARALLEL_CALLBACKS", "true")
			benchCollectCallbacks(b, n)
		})
	}
}

// benchCollectCallbacks registers n observable counters, each with a callback
// that does a non-trivial local workload, then benchmarks repeated collection.
// Whether callbacks run sequentially or in parallel is controlled by the
// OTEL_GO_X_PARALLEL_CALLBACKS environment variable, which callers set before
// invoking this helper.
func benchCollectCallbacks(b *testing.B, n int) {
	reader := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(reader))
	b.Cleanup(func() { _ = mp.Shutdown(b.Context()) })
	m := mp.Meter("bench")

	for i := range n {
		_, err := m.Int64ObservableCounter(
			fmt.Sprintf("ctr%d", i),
			mapi.WithInt64Callback(func(_ context.Context, o mapi.Int64Observer) error {
				// Simulate a non-trivial local observation workload so the
				// sequential and parallel paths are meaningfully comparable.
				// Observing acc uses the result, so the compiler cannot elide
				// the loop, and no sink shared across workers is needed.
				var acc int64
				for j := range 50_000 {
					acc += int64(j)
				}
				o.Observe(acc)
				return nil
			}),
		)
		require.NoError(b, err)
	}

	var rm metricdata.ResourceMetrics
	b.ReportAllocs()
	for b.Loop() {
		if err := reader.Collect(b.Context(), &rm); err != nil {
			b.Fatal(err)
		}
	}
}

func forEachCallbackMode(t *testing.T, fn func(t *testing.T)) {
	t.Helper()
	for _, tc := range []struct {
		name, env string
	}{
		{"Sequential", "false"},
		{"Parallel", "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Explicit in both modes, so an ambient value can't pick the path.
			t.Setenv("OTEL_GO_X_PARALLEL_CALLBACKS", tc.env)
			fn(t)
		})
	}
}

// callCompleted runs fn in a goroutine and reports whether it returned normally
// rather than unwinding via runtime.Goexit.
func callCompleted(t *testing.T, fn func()) bool {
	t.Helper()
	done := make(chan bool, 1)
	go func() {
		returned := false
		defer func() { done <- returned }()
		fn()
		returned = true
	}()
	select {
	case r := <-done:
		return r
	case <-time.After(3 * time.Second):
		t.Fatal("call hung")
		return false
	}
}

const poolWorkerFunc = "(*callbackPool).worker"

// assertNoAdditionalWorkers checks at cleanup that no workers were added since
// the call. It compares to a baseline, as other tests may leave pools running.
func assertNoAdditionalWorkers(t *testing.T) {
	t.Helper()
	base := countWorkers(t)
	t.Cleanup(func() {
		t.Helper()
		assert.Eventually(t, func() bool {
			return countWorkers(t) <= base
		}, time.Second, time.Millisecond, "worker goroutines added by this test must be stopped")
	})
}

// countWorkers counts goroutine stacks with a pool worker frame.
func countWorkers(t *testing.T) int {
	t.Helper()
	return countGoroutines(t, poolWorkerFunc)
}

// countGoroutines counts goroutines whose stack has all of frames.
func countGoroutines(t *testing.T, frames ...string) int {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, pprof.Lookup("goroutine").WriteTo(&buf, 2))
	n := 0
	for g := range strings.SplitSeq(buf.String(), "\n\n") {
		if !slices.ContainsFunc(frames, func(f string) bool { return !strings.Contains(g, f) }) {
			n++
		}
	}
	return n
}

type nopExporter struct{}

func (nopExporter) Temporality(k metric.InstrumentKind) metricdata.Temporality {
	return metric.DefaultTemporalitySelector(k)
}

func (nopExporter) Aggregation(k metric.InstrumentKind) metric.Aggregation {
	return metric.DefaultAggregationSelector(k)
}

func (nopExporter) Export(context.Context, *metricdata.ResourceMetrics) error { return nil }
func (nopExporter) ForceFlush(context.Context) error                          { return nil }
func (nopExporter) Shutdown(context.Context) error                            { return nil }
