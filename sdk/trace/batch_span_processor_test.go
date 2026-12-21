// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package trace

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest"
	"go.opentelemetry.io/otel/sdk/trace/internal/env"
	"go.opentelemetry.io/otel/sdk/trace/internal/observ"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/otelconv"
	"go.opentelemetry.io/otel/trace"
)

const componentID = 0

type testBatchExporter struct {
	mu            sync.Mutex
	spans         []ReadOnlySpan
	sizes         []int
	batchCount    int
	shutdownCount int
	errors        []error
	droppedCount  int
	idx           int
	err           error
}

func (t *testBatchExporter) ExportSpans(ctx context.Context, spans []ReadOnlySpan) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.idx < len(t.errors) {
		t.droppedCount += len(spans)
		err := t.errors[t.idx]
		t.idx++
		return err
	}

	select {
	case <-ctx.Done():
		t.err = ctx.Err()
		return ctx.Err()
	default:
	}

	t.spans = append(t.spans, spans...)
	t.sizes = append(t.sizes, len(spans))
	t.batchCount++
	return nil
}

func (t *testBatchExporter) Shutdown(context.Context) error {
	t.shutdownCount++
	return nil
}

func (t *testBatchExporter) len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.spans)
}

func (t *testBatchExporter) getBatchCount() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.batchCount
}

var _ SpanExporter = (*testBatchExporter)(nil)

func TestNewBatchSpanProcessorWithNilExporter(t *testing.T) {
	tp := basicTracerProvider(t)
	bsp := NewBatchSpanProcessor(nil)
	tp.RegisterSpanProcessor(bsp)
	tr := tp.Tracer("NilExporter")

	_, span := tr.Start(t.Context(), "foo")
	span.End()

	// These should not panic.
	bsp.OnStart(t.Context(), span.(ReadWriteSpan))
	bsp.OnEnd(span.(ReadOnlySpan))
	if err := bsp.ForceFlush(t.Context()); err != nil {
		t.Errorf("failed to ForceFlush the BatchSpanProcessor: %v", err)
	}
	if err := bsp.Shutdown(t.Context()); err != nil {
		t.Errorf("failed to Shutdown the BatchSpanProcessor: %v", err)
	}
}

type testOption struct {
	name           string
	o              []BatchSpanProcessorOption
	wantNumSpans   int
	wantBatchCount int
	genNumSpans    int
	parallel       bool
	envs           map[string]string
}

func TestNewBatchSpanProcessorWithOptions(t *testing.T) {
	schDelay := 200 * time.Millisecond
	options := []testOption{
		{
			name:           "default BatchSpanProcessorOptions",
			wantNumSpans:   2053,
			wantBatchCount: 4,
			genNumSpans:    2053,
		},
		{
			name: "non-default BatchTimeout",
			o: []BatchSpanProcessorOption{
				WithBatchTimeout(schDelay),
			},
			wantNumSpans:   2053,
			wantBatchCount: 4,
			genNumSpans:    2053,
		},
		{
			name: "non-default MaxQueueSize and BatchTimeout",
			o: []BatchSpanProcessorOption{
				WithBatchTimeout(schDelay),
				WithMaxQueueSize(200),
			},
			wantNumSpans:   205,
			wantBatchCount: 1,
			genNumSpans:    205,
		},
		{
			name: "non-default MaxQueueSize, BatchTimeout and MaxExportBatchSize",
			o: []BatchSpanProcessorOption{
				WithBatchTimeout(schDelay),
				WithMaxQueueSize(205),
				WithMaxExportBatchSize(20),
			},
			wantNumSpans:   210,
			wantBatchCount: 11,
			genNumSpans:    210,
		},
		{
			name: "blocking option",
			o: []BatchSpanProcessorOption{
				WithBatchTimeout(schDelay),
				WithMaxQueueSize(200),
				WithMaxExportBatchSize(20),
			},
			wantNumSpans:   205,
			wantBatchCount: 11,
			genNumSpans:    205,
		},
		{
			name: "parallel span generation",
			o: []BatchSpanProcessorOption{
				WithBatchTimeout(schDelay),
				WithMaxQueueSize(200),
			},
			wantNumSpans:   205,
			wantBatchCount: 1,
			genNumSpans:    205,
			parallel:       true,
		},
		{
			name: "parallel span blocking",
			o: []BatchSpanProcessorOption{
				WithBatchTimeout(schDelay),
				WithMaxExportBatchSize(200),
			},
			wantNumSpans:   2000,
			wantBatchCount: 10,
			genNumSpans:    2000,
			parallel:       true,
		},
	}
	for _, option := range options {
		t.Run(option.name, func(t *testing.T) {
			te := testBatchExporter{}
			tp := basicTracerProvider(t)
			ssp := createAndRegisterBatchSP(option, &te)
			if ssp == nil {
				t.Fatalf("%s: Error creating new instance of BatchSpanProcessor\n", option.name)
			}
			tp.RegisterSpanProcessor(ssp)
			tr := tp.Tracer("BatchSpanProcessorWithOptions")

			if option.parallel {
				generateSpanParallel(t, tr, option)
			} else {
				generateSpan(t, tr, option)
			}

			tp.UnregisterSpanProcessor(ssp)

			gotNumOfSpans := te.len()
			if option.wantNumSpans > 0 && option.wantNumSpans != gotNumOfSpans {
				t.Errorf("number of exported span: got %+v, want %+v\n",
					gotNumOfSpans, option.wantNumSpans)
			}

			gotBatchCount := te.getBatchCount()
			if option.wantBatchCount > 0 && gotBatchCount < option.wantBatchCount {
				t.Errorf("number batches: got %+v, want >= %+v\n",
					gotBatchCount, option.wantBatchCount)
				t.Errorf("Batches %v\n", te.sizes)
			}
		})
	}
}

func TestNewBatchSpanProcessorInvalidEnvSizes(t *testing.T) {
	for _, test := range []struct {
		name, queue, batch string
		options            []BatchSpanProcessorOption
		wantQueue          int
		wantBatch          int
	}{
		{name: "negative queue", queue: "-1", wantQueue: DefaultMaxQueueSize, wantBatch: DefaultMaxExportBatchSize},
		{name: "zero queue", queue: "0", wantQueue: DefaultMaxQueueSize, wantBatch: DefaultMaxExportBatchSize},
		{name: "negative batch", batch: "-1", wantQueue: DefaultMaxQueueSize, wantBatch: DefaultMaxExportBatchSize},
		{name: "zero batch", batch: "0", wantQueue: DefaultMaxQueueSize, wantBatch: DefaultMaxExportBatchSize},
		{name: "both invalid", queue: "-1", batch: "0", wantQueue: DefaultMaxQueueSize, wantBatch: DefaultMaxExportBatchSize},
		{name: "fallback batch fits queue", queue: "2", batch: "-1", wantQueue: 2, wantBatch: 2},
		{name: "valid batch with fallback queue", queue: "-1", batch: "1024", wantQueue: DefaultMaxQueueSize, wantBatch: 1024},
		{name: "smallest valid sizes", queue: "1", batch: "1", wantQueue: 1, wantBatch: 1},
		{
			name: "options take precedence", queue: "-1", batch: "-1",
			options:   []BatchSpanProcessorOption{WithMaxQueueSize(7), WithMaxExportBatchSize(3)},
			wantQueue: 7, wantBatch: 3,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(env.BatchSpanProcessorMaxQueueSizeKey, test.queue)
			t.Setenv(env.BatchSpanProcessorMaxExportBatchSizeKey, test.batch)
			var processor SpanProcessor
			require.NotPanics(t, func() {
				processor = NewBatchSpanProcessor(&testBatchExporter{}, test.options...)
			})
			t.Cleanup(func() {
				//nolint:usetesting // required to avoid getting a canceled context at cleanup.
				assert.NoError(t, processor.Shutdown(context.Background()))
			})
			bsp := processor.(*batchSpanProcessor)
			assert.Equal(t, test.wantQueue, bsp.o.MaxQueueSize)
			assert.Equal(t, test.wantBatch, bsp.o.MaxExportBatchSize)
		})
	}
}

func TestNewBatchSpanProcessorNegativeOptionSizes(t *testing.T) {
	for _, test := range []struct {
		name, queue, batch string
		options            []BatchSpanProcessorOption
		wantQueue          int
		wantBatch          int
	}{
		{
			name:      "negative queue uses default",
			options:   []BatchSpanProcessorOption{WithMaxQueueSize(-1)},
			wantQueue: DefaultMaxQueueSize, wantBatch: DefaultMaxExportBatchSize,
		},
		{
			name: "negative queue uses environment", queue: "100",
			options:   []BatchSpanProcessorOption{WithMaxQueueSize(-1)},
			wantQueue: 100, wantBatch: 100,
		},
		{
			name:      "negative batch uses default",
			options:   []BatchSpanProcessorOption{WithMaxExportBatchSize(-1)},
			wantQueue: DefaultMaxQueueSize, wantBatch: DefaultMaxExportBatchSize,
		},
		{
			name: "negative batch uses environment", batch: "64",
			options:   []BatchSpanProcessorOption{WithMaxExportBatchSize(-1)},
			wantQueue: DefaultMaxQueueSize, wantBatch: 64,
		},
		{
			name: "both negative use environment", queue: "100", batch: "64",
			options:   []BatchSpanProcessorOption{WithMaxQueueSize(-1), WithMaxExportBatchSize(-1)},
			wantQueue: 100, wantBatch: 64,
		},
		{
			name: "negative overrides earlier option", queue: "100",
			options:   []BatchSpanProcessorOption{WithMaxQueueSize(7), WithMaxQueueSize(-1)},
			wantQueue: 100, wantBatch: 100,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(env.BatchSpanProcessorMaxQueueSizeKey, test.queue)
			t.Setenv(env.BatchSpanProcessorMaxExportBatchSizeKey, test.batch)
			var processor SpanProcessor
			require.NotPanics(t, func() {
				processor = NewBatchSpanProcessor(&testBatchExporter{}, test.options...)
			})
			t.Cleanup(func() {
				//nolint:usetesting // required to avoid getting a canceled context at cleanup.
				assert.NoError(t, processor.Shutdown(context.Background()))
			})
			bsp := processor.(*batchSpanProcessor)
			assert.Equal(t, test.wantQueue, bsp.o.MaxQueueSize)
			assert.Equal(t, test.wantBatch, bsp.o.MaxExportBatchSize)
		})
	}
}

// gatedExporter blocks each export until release is closed.
type gatedExporter struct {
	started chan struct{}
	release chan struct{}

	mu    sync.Mutex
	names []string
}

func newGatedExporter() *gatedExporter {
	return &gatedExporter{started: make(chan struct{}, 16), release: make(chan struct{})}
}

func (e *gatedExporter) ExportSpans(ctx context.Context, spans []ReadOnlySpan) error {
	e.mu.Lock()
	for _, s := range spans {
		e.names = append(e.names, s.Name())
	}
	e.mu.Unlock()
	e.started <- struct{}{}
	select {
	case <-e.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (*gatedExporter) Shutdown(context.Context) error { return nil }

func (e *gatedExporter) exported() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.names...)
}

// newZeroQueueBSP returns a processor with an unbuffered queue that exports
// each span as soon as its worker receives it.
func newZeroQueueBSP(
	t *testing.T,
	e SpanExporter,
	opts ...BatchSpanProcessorOption,
) (*batchSpanProcessor, trace.Tracer) {
	opts = append([]BatchSpanProcessorOption{WithMaxQueueSize(0), WithMaxExportBatchSize(1)}, opts...)
	bsp := NewBatchSpanProcessor(e, opts...).(*batchSpanProcessor)
	tp := basicTracerProvider(t)
	tp.RegisterSpanProcessor(bsp)
	return bsp, tp.Tracer("zero queue")
}

func TestBatchSpanProcessorZeroQueueBlocking(t *testing.T) {
	e := newGatedExporter()
	bsp, tr := newZeroQueueBSP(t, e, WithBlocking())

	// With an unbuffered queue, End returns only after the worker has
	// received the span. The worker then blocks exporting it.
	_, span := tr.Start(t.Context(), "first")
	span.End()
	<-e.started

	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_, span := tr.Start(t.Context(), "second")
		span.End()
	}()
	assert.Never(t, func() bool {
		select {
		case <-ended:
			return true
		default:
			return false
		}
	}, 100*time.Millisecond, 10*time.Millisecond, "End returned while the worker could not receive the span")

	close(e.release)
	<-ended
	require.NoError(t, bsp.ForceFlush(t.Context()))
	assert.Equal(t, []string{"first", "second"}, e.exported())
	assert.Equal(t, uint32(0), bsp.dropped.Load())
}

func TestBatchSpanProcessorZeroQueueNonBlocking(t *testing.T) {
	e := newGatedExporter()
	bsp, tr := newZeroQueueBSP(t, e)

	// A span is only accepted while the worker is waiting to receive it.
	// Retry until the worker is ready instead of assuming it already is.
	require.Eventually(t, func() bool {
		before := bsp.dropped.Load()
		_, span := tr.Start(t.Context(), "first")
		span.End()
		return bsp.dropped.Load() == before
	}, 5*time.Second, time.Millisecond)
	// The worker is now blocked exporting "first" and cannot receive.
	<-e.started

	before := bsp.dropped.Load()
	_, span := tr.Start(t.Context(), "second")
	span.End()
	assert.Equal(t, before+1, bsp.dropped.Load(), "span ended while the worker is busy")

	close(e.release)
	require.NoError(t, bsp.ForceFlush(t.Context()))
	assert.Equal(t, []string{"first"}, e.exported(), "ForceFlush does not recover dropped spans")
}

func TestNewBatchSpanProcessorWithEnvOptions(t *testing.T) {
	options := []testOption{
		{
			name:           "BatchSpanProcessorEnvOptions - Basic",
			wantNumSpans:   2053,
			wantBatchCount: 1,
			genNumSpans:    2053,
			envs: map[string]string{
				env.BatchSpanProcessorMaxQueueSizeKey:       "5000",
				env.BatchSpanProcessorMaxExportBatchSizeKey: "5000",
			},
		},
		{
			name:           "BatchSpanProcessorEnvOptions - A lager max export batch size than queue size",
			wantNumSpans:   2053,
			wantBatchCount: 4,
			genNumSpans:    2053,
			envs: map[string]string{
				env.BatchSpanProcessorMaxQueueSizeKey:       "5000",
				env.BatchSpanProcessorMaxExportBatchSizeKey: "10000",
			},
		},
		{
			name:           "BatchSpanProcessorEnvOptions - A lage max export batch size with a small queue size",
			wantNumSpans:   2053,
			wantBatchCount: 42,
			genNumSpans:    2053,
			envs: map[string]string{
				env.BatchSpanProcessorMaxQueueSizeKey:       "50",
				env.BatchSpanProcessorMaxExportBatchSizeKey: "10000",
			},
		},
	}

	for _, option := range options {
		t.Run(option.name, func(t *testing.T) {
			for k, v := range option.envs {
				t.Setenv(k, v)
			}

			te := testBatchExporter{}
			tp := basicTracerProvider(t)
			ssp := createAndRegisterBatchSP(option, &te)
			if ssp == nil {
				t.Fatalf("%s: Error creating new instance of BatchSpanProcessor\n", option.name)
			}
			tp.RegisterSpanProcessor(ssp)
			tr := tp.Tracer("BatchSpanProcessorWithOptions")

			if option.parallel {
				generateSpanParallel(t, tr, option)
			} else {
				generateSpan(t, tr, option)
			}

			tp.UnregisterSpanProcessor(ssp)

			gotNumOfSpans := te.len()
			if option.wantNumSpans > 0 && option.wantNumSpans != gotNumOfSpans {
				t.Errorf("number of exported span: got %+v, want %+v\n",
					gotNumOfSpans, option.wantNumSpans)
			}

			gotBatchCount := te.getBatchCount()
			if option.wantBatchCount > 0 && gotBatchCount < option.wantBatchCount {
				t.Errorf("number batches: got %+v, want >= %+v\n",
					gotBatchCount, option.wantBatchCount)
				t.Errorf("Batches %v\n", te.sizes)
			}
		})
	}
}

type stuckExporter struct {
	testBatchExporter
}

// ExportSpans waits for ctx to expire and returns that error.
func (e *stuckExporter) ExportSpans(ctx context.Context, _ []ReadOnlySpan) error {
	<-ctx.Done()
	e.err = ctx.Err()
	return ctx.Err()
}

func TestBatchSpanProcessorExportTimeout(t *testing.T) {
	exp := new(stuckExporter)
	bsp := NewBatchSpanProcessor(
		exp,
		// Set a non-zero export timeout so a deadline is set.
		WithExportTimeout(1*time.Microsecond),
		WithBlocking(),
	)
	tp := basicTracerProvider(t)
	tp.RegisterSpanProcessor(bsp)

	tr := tp.Tracer("BatchSpanProcessorExportTimeout")
	generateSpan(t, tr, testOption{genNumSpans: 1})
	tp.UnregisterSpanProcessor(bsp)

	if !errors.Is(exp.err, context.DeadlineExceeded) {
		t.Errorf("context deadline error not returned: got %+v", exp.err)
	}
}

func createAndRegisterBatchSP(option testOption, te *testBatchExporter) SpanProcessor {
	// Always use blocking queue to avoid flaky tests.
	options := append(option.o, WithBlocking())
	return NewBatchSpanProcessor(te, options...)
}

func generateSpan(t *testing.T, tr trace.Tracer, option testOption) {
	sc := getSpanContext()

	for i := 0; i < option.genNumSpans; i++ {
		tid := sc.TraceID()
		binary.BigEndian.PutUint64(tid[0:8], uint64(i+1))
		newSc := sc.WithTraceID(tid)
		ctx := trace.ContextWithRemoteSpanContext(t.Context(), newSc)
		_, span := tr.Start(ctx, option.name)
		span.End()
	}
}

func generateSpanParallel(t *testing.T, tr trace.Tracer, option testOption) {
	sc := getSpanContext()

	wg := &sync.WaitGroup{}
	for i := 0; i < option.genNumSpans; i++ {
		tid := sc.TraceID()
		binary.BigEndian.PutUint64(tid[0:8], uint64(i+1))

		wg.Add(1)
		go func(sc trace.SpanContext) {
			ctx := trace.ContextWithRemoteSpanContext(t.Context(), sc)
			_, span := tr.Start(ctx, option.name)
			span.End()
			wg.Done()
		}(sc.WithTraceID(tid))
	}
	wg.Wait()
}

func getSpanContext() trace.SpanContext {
	tid, _ := trace.TraceIDFromHex("01020304050607080102040810203040")
	sid, _ := trace.SpanIDFromHex("0102040810203040")
	return trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     sid,
		TraceFlags: 0x1,
	})
}

func TestBatchSpanProcessorShutdown(t *testing.T) {
	var bp testBatchExporter
	bsp := NewBatchSpanProcessor(&bp)

	err := bsp.Shutdown(t.Context())
	if err != nil {
		t.Error("Error shutting the BatchSpanProcessor down\n")
	}
	assert.Equal(t, 1, bp.shutdownCount, "shutdown from span exporter not called")

	// Multiple call to Shutdown() should not panic.
	err = bsp.Shutdown(t.Context())
	if err != nil {
		t.Error("Error shutting the BatchSpanProcessor down\n")
	}
	assert.Equal(t, 1, bp.shutdownCount)
}

// TestBatchSpanProcessorShutdownErrorPropagated verifies that an error
// returned by SpanExporter.Shutdown is propagated to the caller of
// BatchSpanProcessor.Shutdown. Regression test for #6878.
func TestBatchSpanProcessorShutdownErrorPropagated(t *testing.T) {
	wantErr := errors.New("exporter shutdown failed")
	exporter := &errorShutdownExporter{err: wantErr}
	bsp := NewBatchSpanProcessor(exporter)

	err := bsp.Shutdown(t.Context())
	assert.ErrorIs(t, err, wantErr)
}

// errorShutdownExporter is a SpanExporter whose Shutdown always returns err.
type errorShutdownExporter struct {
	err error
}

func (*errorShutdownExporter) ExportSpans(context.Context, []ReadOnlySpan) error { return nil }
func (e *errorShutdownExporter) Shutdown(context.Context) error                  { return e.err }

func TestBatchSpanProcessorPostShutdown(t *testing.T) {
	tp := basicTracerProvider(t)
	be := testBatchExporter{}
	bsp := NewBatchSpanProcessor(&be)

	tp.RegisterSpanProcessor(bsp)
	tr := tp.Tracer("Normal")

	generateSpanParallel(t, tr, testOption{
		o: []BatchSpanProcessorOption{
			WithMaxExportBatchSize(50),
		},
		genNumSpans: 60,
	})

	require.NoError(t, bsp.Shutdown(t.Context()), "shutting down BatchSpanProcessor")
	lenJustAfterShutdown := be.len()

	_, span := tr.Start(t.Context(), "foo")
	span.End()
	assert.NoError(t, bsp.ForceFlush(t.Context()), "force flushing BatchSpanProcessor")

	assert.Equal(t, lenJustAfterShutdown, be.len(), "OnEnd and ForceFlush should have no effect after Shutdown")
}

func TestBatchSpanProcessorBlockingOnEndDrainsOnHealthyShutdown(t *testing.T) {
	for _, tc := range []struct {
		name      string
		queueSize int
	}{
		{name: "Queue0", queueSize: 0},
		{name: "Queue1", queueSize: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				exporter := newControlledExporter()
				bsp := NewBatchSpanProcessor(
					exporter,
					WithBlocking(),
					WithBatchTimeout(time.Hour),
					WithExportTimeout(0),
					WithMaxQueueSize(tc.queueSize),
					WithMaxExportBatchSize(1),
				)
				var wg sync.WaitGroup
				defer func() {
					exporter.releaseExports()
					//nolint:usetesting // required to avoid getting a canceled context at cleanup.
					assert.NoError(t, bsp.Shutdown(context.Background()))
					<-exporter.shutdownDone
					wg.Wait()
				}()

				tr := basicTracerProvider(t).Tracer(t.Name())
				const totalSpans = 6
				wantNames := make([]string, totalSpans)
				spans := make([]ReadOnlySpan, totalSpans)
				for i := range totalSpans {
					name := fmt.Sprintf("span-%d", i)
					wantNames[i] = name
					spans[i] = newReadOnlySpan(t, tr, name)
				}

				bsp.OnEnd(spans[0])
				<-exporter.exportStarted
				for i := 1; i <= tc.queueSize; i++ {
					bsp.OnEnd(spans[i])
				}

				var blockedOnEndDone atomic.Int32
				for i := 1 + tc.queueSize; i < totalSpans; i++ {
					span := spans[i]
					wg.Go(func() {
						bsp.OnEnd(span)
						blockedOnEndDone.Add(1)
					})
				}
				flushErr := make(chan error, 1)
				wg.Go(func() {
					flushErr <- bsp.ForceFlush(t.Context())
				})
				// Wait until all excess OnEnd calls and ForceFlush are durably blocked on the full queue.
				synctest.Wait()

				shutdownErr := make(chan error, 1)
				wg.Go(func() {
					shutdownErr <- bsp.Shutdown(t.Context())
				})
				// Wait until Shutdown has signaled stop and is waiting for the in-flight export.
				synctest.Wait()

				// ForceFlush unblocks immediately on stopCh while blocked OnEnd calls keep waiting to be drained.
				select {
				case err := <-flushErr:
					assert.NoError(t, err)
				default:
					t.Fatal("ForceFlush remained blocked after Shutdown started")
				}
				assert.Zero(t, blockedOnEndDone.Load(), "blocked OnEnd returned before exporter was released")

				// New OnEnd calls after Shutdown starts should return immediately without blocking or being exported.
				bsp.OnEnd(newReadOnlySpan(t, tr, "post-shutdown"))

				exporter.releaseExports()
				synctest.Wait()

				select {
				case err := <-shutdownErr:
					assert.NoError(t, err)
				default:
					t.Fatal("Shutdown did not finish after exporter was released")
				}
				wg.Wait()
				assert.ElementsMatch(t, wantNames, exporter.exportedSpans())
			})
		})
	}
}

func TestBatchSpanProcessorBlockingOnEndUnblocksOnShutdown(t *testing.T) {
	for _, tc := range []struct {
		name     string
		shutdown func(*testing.T) (context.Context, context.CancelFunc)
		timeout  time.Duration
		wantErr  error
	}{
		{
			name: "ShortTimeout",
			shutdown: func(t *testing.T) (context.Context, context.CancelFunc) {
				return context.WithTimeout(t.Context(), 20*time.Millisecond)
			},
			timeout: 20 * time.Millisecond,
			wantErr: context.DeadlineExceeded,
		},
		{
			name: "CanceledContext",
			shutdown: func(t *testing.T) (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				return ctx, cancel
			},
			wantErr: context.Canceled,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				exporter := newControlledExporter()
				bsp := NewBatchSpanProcessor(
					exporter,
					WithBlocking(),
					WithBatchTimeout(time.Hour),
					WithExportTimeout(0),
					WithMaxQueueSize(1),
					WithMaxExportBatchSize(1),
				)
				var wg sync.WaitGroup
				defer func() {
					exporter.releaseExports()
					//nolint:usetesting // required to avoid getting a canceled context at cleanup.
					assert.NoError(t, bsp.Shutdown(context.Background()))
					<-exporter.shutdownDone
					wg.Wait()
				}()

				tr := basicTracerProvider(t).Tracer(t.Name())
				bsp.OnEnd(newReadOnlySpan(t, tr, "exporting"))
				<-exporter.exportStarted
				bsp.OnEnd(newReadOnlySpan(t, tr, "queued"))

				onEndDone := make(chan struct{})
				wg.Go(func() {
					defer close(onEndDone)
					bsp.OnEnd(newReadOnlySpan(t, tr, "blocked"))
				})
				flushErr := make(chan error, 1)
				wg.Go(func() {
					flushErr <- bsp.ForceFlush(t.Context())
				})
				synctest.Wait()

				shutdownCtx, cancel := tc.shutdown(t)
				defer cancel()
				shutdownErr := make(chan error, 1)
				wg.Go(func() {
					shutdownErr <- bsp.Shutdown(shutdownCtx)
				})
				synctest.Wait()

				// ForceFlush unblocks immediately on stopCh when Shutdown starts.
				select {
				case err := <-flushErr:
					assert.NoError(t, err)
				default:
					t.Fatal("ForceFlush remained blocked after Shutdown started")
				}

				if tc.timeout > 0 {
					select {
					case <-onEndDone:
						t.Fatal("OnEnd returned before Shutdown context expired")
					default:
					}
					select {
					case err := <-shutdownErr:
						t.Fatalf("Shutdown returned before context expired: %v", err)
					default:
					}

					time.Sleep(tc.timeout)
					synctest.Wait()
				}

				select {
				case err := <-shutdownErr:
					assert.ErrorIs(t, err, tc.wantErr)
				default:
					t.Fatal("Shutdown did not return after context expired")
				}
				select {
				case <-onEndDone:
				default:
					t.Fatal("OnEnd remained blocked after Shutdown")
				}

				exporter.releaseExports()
				<-exporter.shutdownDone
				wg.Wait()
				assert.ElementsMatch(t, []string{"exporting", "queued"}, exporter.exportedSpans())
			})
		})
	}
}

func TestBatchSpanProcessorBlockingOnEndIgnoresUnsampledWhenQueueFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		exporter := newControlledExporter()
		bsp := NewBatchSpanProcessor(
			exporter,
			WithBlocking(),
			WithBatchTimeout(time.Hour),
			WithExportTimeout(0),
			WithMaxQueueSize(1),
			WithMaxExportBatchSize(1),
		)
		var onEndWG sync.WaitGroup
		defer func() {
			exporter.releaseExports()
			//nolint:usetesting // required to avoid getting a canceled context at cleanup.
			assert.NoError(t, bsp.Shutdown(context.Background()))
			<-exporter.shutdownDone
			onEndWG.Wait()
		}()

		tr := basicTracerProvider(t).Tracer(t.Name())
		bsp.OnEnd(newReadOnlySpan(t, tr, "exporting"))
		<-exporter.exportStarted
		bsp.OnEnd(newReadOnlySpan(t, tr, "queued"))

		unsampledTP := NewTracerProvider(WithSampler(RecordingOnly()))
		defer func() {
			//nolint:usetesting // required to avoid getting a canceled context at cleanup.
			assert.NoError(t, unsampledTP.Shutdown(context.Background()))
		}()
		unsampledSpan := newReadOnlySpan(t, unsampledTP.Tracer(t.Name()), "unsampled")
		require.False(t, unsampledSpan.SpanContext().IsSampled())

		done := make(chan struct{})
		onEndWG.Go(func() {
			defer close(done)
			bsp.OnEnd(unsampledSpan)
		})
		synctest.Wait()

		select {
		case <-done:
		default:
			t.Fatal("OnEnd blocked for unsampled span when queue was full")
		}
	})
}

func TestBatchSpanProcessorForceFlushUnblocksOnShutdownWhenQueueFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		exporter := newControlledExporter()
		bsp := NewBatchSpanProcessor(
			exporter,
			WithBatchTimeout(time.Hour),
			WithExportTimeout(0),
			WithMaxQueueSize(1),
			WithMaxExportBatchSize(1),
		)
		var flushWG sync.WaitGroup
		defer func() {
			exporter.releaseExports()
			//nolint:usetesting // required to avoid getting a canceled context at cleanup.
			assert.NoError(t, bsp.Shutdown(context.Background()))
			<-exporter.shutdownDone
			flushWG.Wait()
		}()

		tr := basicTracerProvider(t).Tracer(t.Name())
		bsp.OnEnd(newReadOnlySpan(t, tr, "exporting"))
		<-exporter.exportStarted
		bsp.OnEnd(newReadOnlySpan(t, tr, "queued"))

		flushErr := make(chan error, 1)
		flushWG.Go(func() {
			flushErr <- bsp.ForceFlush(t.Context())
		})
		synctest.Wait()

		shutdownCtx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()
		assert.ErrorIs(t, bsp.Shutdown(shutdownCtx), context.DeadlineExceeded)
		synctest.Wait()

		select {
		case err := <-flushErr:
			assert.NoError(t, err)
		default:
			t.Fatal("ForceFlush remained blocked after Shutdown")
		}
	})
}

func TestBatchSpanProcessorForceFlushUnblocksOnShutdownWhileWaitingForFlush(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		exporter := newControlledExporter()
		bsp := NewBatchSpanProcessor(
			exporter,
			WithBatchTimeout(time.Hour),
			WithExportTimeout(0),
			WithMaxQueueSize(1),
			WithMaxExportBatchSize(1),
		)
		var flushWG sync.WaitGroup
		defer func() {
			exporter.releaseExports()
			//nolint:usetesting // required to avoid getting a canceled context at cleanup.
			assert.NoError(t, bsp.Shutdown(context.Background()))
			<-exporter.shutdownDone
			flushWG.Wait()
		}()

		tr := basicTracerProvider(t).Tracer(t.Name())
		bsp.OnEnd(newReadOnlySpan(t, tr, "exporting"))
		<-exporter.exportStarted

		flushErr := make(chan error, 1)
		flushWG.Go(func() {
			flushErr <- bsp.ForceFlush(t.Context())
		})
		// With an empty 1-slot queue, ForceFlush enqueues its flush marker and blocks waiting for flushCh.
		synctest.Wait()

		shutdownCtx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()
		assert.ErrorIs(t, bsp.Shutdown(shutdownCtx), context.DeadlineExceeded)
		synctest.Wait()

		select {
		case err := <-flushErr:
			assert.NoError(t, err)
		default:
			t.Fatal("ForceFlush remained blocked waiting for flush after Shutdown")
		}
	})
}

func TestBatchSpanProcessorForceFlushCancelsWhileWaitingForFlush(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		exporter := newControlledExporter()
		bsp := NewBatchSpanProcessor(
			exporter,
			WithBatchTimeout(time.Hour),
			WithExportTimeout(0),
			WithMaxQueueSize(1),
			WithMaxExportBatchSize(1),
		)
		var flushWG sync.WaitGroup
		defer func() {
			exporter.releaseExports()
			//nolint:usetesting // required to avoid getting a canceled context at cleanup.
			assert.NoError(t, bsp.Shutdown(context.Background()))
			<-exporter.shutdownDone
			flushWG.Wait()
		}()

		tr := basicTracerProvider(t).Tracer(t.Name())
		bsp.OnEnd(newReadOnlySpan(t, tr, "exporting"))
		<-exporter.exportStarted

		flushCtx, cancel := context.WithCancel(t.Context())
		defer cancel()
		flushErr := make(chan error, 1)
		flushWG.Go(func() {
			flushErr <- bsp.ForceFlush(flushCtx)
		})
		synctest.Wait()

		cancel()
		synctest.Wait()

		select {
		case err := <-flushErr:
			assert.ErrorIs(t, err, context.Canceled)
		default:
			t.Fatal("ForceFlush remained blocked waiting for flush after context cancellation")
		}
		assert.Zero(t, exporter.canceledExport.Load(), "canceled ForceFlush triggered an export")
		assert.Equal(t, int32(1), exporter.exportCalls.Load())
	})
}

func TestBatchSpanProcessorForceFlushEnqueueTimeoutDoesNotDropBufferedSpans(t *testing.T) {
	processorIDCounter.Store(componentID)

	orig := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(orig) })

	reader := sdkmetric.NewManualReader()
	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(reader),
		sdkmetric.WithView(dropSpanMetricsView),
	)
	otel.SetMeterProvider(meterProvider)
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

	synctest.Test(t, func(t *testing.T) {
		exporter := newControlledExporter()
		bsp := NewBatchSpanProcessor(
			exporter,
			WithBlocking(),
			WithBatchTimeout(time.Hour),
			WithExportTimeout(0),
			WithMaxQueueSize(1),
			WithMaxExportBatchSize(2),
		)
		defer func() {
			exporter.releaseExports()
			//nolint:usetesting // required to avoid getting a canceled context at cleanup.
			assert.NoError(t, bsp.Shutdown(context.Background()))
			<-exporter.shutdownDone
		}()

		tr := basicTracerProvider(t).Tracer(t.Name())
		bsp.OnEnd(newReadOnlySpan(t, tr, "exporting-1"))
		bsp.OnEnd(newReadOnlySpan(t, tr, "exporting-2"))
		<-exporter.exportStarted
		bsp.OnEnd(newReadOnlySpan(t, tr, "queued"))

		for range 16 {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Millisecond)
			assert.ErrorIs(t, bsp.ForceFlush(ctx), context.DeadlineExceeded)
			cancel()
		}
		assert.Zero(t, exporter.canceledExport.Load(), "canceled ForceFlush triggered an export")
		assert.Equal(t, int32(1), exporter.exportCalls.Load())
		assertObsScopeMetrics(t, reader, expectMetrics{
			queueCapacity:    1,
			queueSize:        1,
			successProcessed: 2,
		})

		// Release the first batch so "queued" is moved into the partial batch (size 1 < 2).
		// No canceled ForceFlush goroutine should export or clear this buffered span.
		exporter.releaseExports()
		synctest.Wait()
		assert.ElementsMatch(t, []string{"exporting-1", "exporting-2"}, exporter.exportedSpans())
		require.NoError(t, bsp.ForceFlush(t.Context()))
		assert.ElementsMatch(t, []string{"exporting-1", "exporting-2", "queued"}, exporter.exportedSpans())
		assert.Zero(t, exporter.canceledExport.Load(), "canceled ForceFlush triggered an export")
		assert.Equal(t, int32(2), exporter.exportCalls.Load())
		assertObsScopeMetrics(t, reader, expectMetrics{
			queueCapacity:    1,
			queueSize:        0,
			successProcessed: 3,
		})
		require.NoError(t, bsp.Shutdown(t.Context()))
		<-exporter.shutdownDone
		assert.Zero(t, exporter.canceledExport.Load(), "canceled ForceFlush triggered an export")
	})
}

func TestBatchSpanProcessorEnqueueAfterShutdown(t *testing.T) {
	tr := basicTracerProvider(t).Tracer(t.Name())
	span := newReadOnlySpan(t, tr, "post-shutdown")

	enqueue := []struct {
		name string
		fn   func(*testing.T, *batchSpanProcessor) (bool, error)
	}{
		{
			name: "Blocking",
			fn: func(_ *testing.T, bsp *batchSpanProcessor) (bool, error) {
				bsp.enqueueBlocking(span)
				return false, nil
			},
		},
		{
			name: "ForceFlush",
			fn: func(t *testing.T, bsp *batchSpanProcessor) (bool, error) {
				return bsp.enqueueForceFlush(t.Context(), make(chan struct{}))
			},
		},
	}

	t.Run("UnbufferedQueue", func(t *testing.T) {
		for _, tc := range enqueue {
			t.Run(tc.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					bsp := NewBatchSpanProcessor(
						&testBatchExporter{},
						WithBlocking(),
						WithBatchTimeout(time.Hour),
						WithMaxQueueSize(0),
						WithMaxExportBatchSize(1),
					).(*batchSpanProcessor)
					require.NoError(t, bsp.Shutdown(t.Context()))

					result := make(chan error, 1)
					go func() {
						_, err := tc.fn(t, bsp)
						result <- err
					}()
					synctest.Wait()

					select {
					case err := <-result:
						assert.NoError(t, err)
					default:
						t.Fatal("enqueue deadlocked after Shutdown")
					}
				})
			})
		}
	})

	t.Run("BufferedQueue", func(t *testing.T) {
		t.Run("OnEnd", func(t *testing.T) {
			bsp := NewBatchSpanProcessor(
				&testBatchExporter{},
				WithBlocking(),
				WithBatchTimeout(time.Hour),
				WithMaxQueueSize(1),
				WithMaxExportBatchSize(1),
			).(*batchSpanProcessor)
			require.NoError(t, bsp.Shutdown(t.Context()))

			bsp.OnEnd(span)
			assert.Empty(t, bsp.queue, "OnEnd accepted data after Shutdown")
		})

		t.Run("ForceFlush", func(t *testing.T) {
			bsp := NewBatchSpanProcessor(
				&testBatchExporter{},
				WithBlocking(),
				WithBatchTimeout(time.Hour),
				WithMaxQueueSize(1),
				WithMaxExportBatchSize(1),
			).(*batchSpanProcessor)
			require.NoError(t, bsp.Shutdown(t.Context()))

			for range 100 {
				enqueued, err := bsp.enqueueForceFlush(t.Context(), make(chan struct{}))
				assert.NoError(t, err)
				assert.False(t, enqueued)
				assert.Empty(t, bsp.queue, "enqueueForceFlush accepted data after Shutdown")
			}
		})
	})
}

// TestBatchSpanProcessorForceFlushWaitsForExportDuringShutdown does not use
// testing/synctest because drainQueue blocks on batchMutex while ForceFlush
// holds it across ExportSpans, and sync.Mutex.Lock is not durably blocking.
func TestBatchSpanProcessorForceFlushWaitsForExportDuringShutdown(t *testing.T) {
	exporter := newControlledExporter()
	bsp := NewBatchSpanProcessor(
		exporter,
		WithBatchTimeout(time.Hour),
		WithExportTimeout(0),
		WithMaxQueueSize(2),
		WithMaxExportBatchSize(10),
	)
	var work sync.WaitGroup
	t.Cleanup(func() {
		exporter.releaseExports()
		//nolint:usetesting // required to avoid getting a canceled context at cleanup.
		assert.NoError(t, bsp.Shutdown(context.Background()))
		select {
		case <-exporter.shutdownDone:
		case <-time.After(3 * time.Second):
			t.Error("timed out waiting for exporter shutdown")
		}
		work.Wait()
	})

	tr := basicTracerProvider(t).Tracer(t.Name())
	bsp.OnEnd(newReadOnlySpan(t, tr, "buffered"))

	flushErr := make(chan error, 1)
	work.Go(func() {
		flushErr <- bsp.ForceFlush(t.Context())
	})
	select {
	case <-exporter.exportStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for export to start")
	}

	shutdownErr := make(chan error, 1)
	shutdownCtx := newSignalingContext(t.Context())
	work.Go(func() {
		shutdownErr <- bsp.Shutdown(shutdownCtx)
	})
	select {
	case <-shutdownCtx.doneCalled:
	case <-time.After(3 * time.Second):
		t.Fatal("Shutdown did not start")
	}

	select {
	case err := <-flushErr:
		t.Fatalf("ForceFlush returned before export completed: %v", err)
	case <-time.After(20 * time.Millisecond):
	}

	exporter.releaseExports()
	select {
	case err := <-flushErr:
		assert.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("ForceFlush remained blocked after export completed")
	}
	select {
	case err := <-shutdownErr:
		assert.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("Shutdown remained blocked after export completed")
	}
	select {
	case <-exporter.shutdownDone:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for exporter shutdown")
	}
}

func TestBatchSpanProcessorForceFlushSucceeds(t *testing.T) {
	te := testBatchExporter{}
	tp := basicTracerProvider(t)
	option := testOption{
		name: "default BatchSpanProcessorOptions",
		o: []BatchSpanProcessorOption{
			WithMaxQueueSize(0),
			WithMaxExportBatchSize(3000),
		},
		wantNumSpans:   2053,
		wantBatchCount: 1,
		genNumSpans:    2053,
	}
	ssp := createAndRegisterBatchSP(option, &te)
	if ssp == nil {
		t.Fatalf("%s: Error creating new instance of BatchSpanProcessor\n", option.name)
	}
	tp.RegisterSpanProcessor(ssp)
	tr := tp.Tracer("BatchSpanProcessorWithOption")
	if option.parallel {
		generateSpanParallel(t, tr, option)
	} else {
		generateSpan(t, tr, option)
	}

	// Force flush any held span batches
	err := ssp.ForceFlush(t.Context())

	assertMaxSpanDiff(t, te.len(), option.wantNumSpans, 10)

	gotBatchCount := te.getBatchCount()
	if gotBatchCount < option.wantBatchCount {
		t.Errorf("number batches: got %+v, want >= %+v\n",
			gotBatchCount, option.wantBatchCount)
		t.Errorf("Batches %v\n", te.sizes)
	}
	assert.NoError(t, err)
}

func TestBatchSpanProcessorDropBatchIfFailed(t *testing.T) {
	te := testBatchExporter{
		errors: []error{errors.New("fail to export")},
	}
	tp := basicTracerProvider(t)
	option := testOption{
		o: []BatchSpanProcessorOption{
			WithMaxQueueSize(0),
			WithMaxExportBatchSize(2000),
		},
		wantNumSpans:   1000,
		wantBatchCount: 1,
		genNumSpans:    1000,
	}
	ssp := createAndRegisterBatchSP(option, &te)
	if ssp == nil {
		t.Fatalf("%s: Error creating new instance of BatchSpanProcessor\n", option.name)
	}
	tp.RegisterSpanProcessor(ssp)
	tr := tp.Tracer("BatchSpanProcessorWithOption")
	if option.parallel {
		generateSpanParallel(t, tr, option)
	} else {
		generateSpan(t, tr, option)
	}

	// Force flush any held span batches
	err := ssp.ForceFlush(t.Context())
	assert.Error(t, err)
	assert.EqualError(t, err, "fail to export")

	// First flush will fail, nothing should be exported.
	assertMaxSpanDiff(t, te.droppedCount, option.wantNumSpans, 10)
	assert.Equal(t, 0, te.len())
	assert.Equal(t, 0, te.getBatchCount())

	// Generate a new batch, this will succeed
	if option.parallel {
		generateSpanParallel(t, tr, option)
	} else {
		generateSpan(t, tr, option)
	}

	// Force flush any held span batches
	err = ssp.ForceFlush(t.Context())
	assert.NoError(t, err)

	assertMaxSpanDiff(t, te.len(), option.wantNumSpans, 10)
	gotBatchCount := te.getBatchCount()
	if gotBatchCount < option.wantBatchCount {
		t.Errorf("number batches: got %+v, want >= %+v\n",
			gotBatchCount, option.wantBatchCount)
		t.Errorf("Batches %v\n", te.sizes)
	}
}

func assertMaxSpanDiff(t *testing.T, want, got, maxDif int) {
	spanDifference := want - got
	if spanDifference < 0 {
		spanDifference *= -1
	}
	if spanDifference > maxDif {
		t.Errorf("number of exported span not equal to or within %d less than: got %+v, want %+v\n",
			maxDif, got, want)
	}
}

type indefiniteExporter struct {
	stop chan struct{}
}

func newIndefiniteExporter(t *testing.T) indefiniteExporter {
	e := indefiniteExporter{stop: make(chan struct{})}
	t.Cleanup(func() {
		go close(e.stop)
	})
	return e
}

func (indefiniteExporter) Shutdown(context.Context) error {
	return nil
}

func (e indefiniteExporter) ExportSpans(ctx context.Context, _ []ReadOnlySpan) error {
	<-e.stop
	return ctx.Err()
}

func TestBatchSpanProcessorForceFlushCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	// Cancel the context
	cancel()

	bsp := NewBatchSpanProcessor(newIndefiniteExporter(t))
	t.Cleanup(func() {
		//nolint:usetesting // required to avoid getting a canceled context at cleanup.
		assert.NoError(t, bsp.Shutdown(context.Background()))
	})

	if got, want := bsp.ForceFlush(ctx), context.Canceled; !errors.Is(got, want) {
		t.Errorf("expected %q error, got %v", want, got)
	}
}

func TestBatchSpanProcessorForceFlushTimeout(t *testing.T) {
	tp := basicTracerProvider(t)
	exp := newIndefiniteExporter(t)
	bsp := NewBatchSpanProcessor(exp)
	tp.RegisterSpanProcessor(bsp)
	tr := tp.Tracer(t.Name())
	_, span := tr.Start(t.Context(), "foo")
	span.End()

	// Add timeout to context to test deadline
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()

	if got, want := bsp.ForceFlush(ctx), context.DeadlineExceeded; !errors.Is(got, want) {
		t.Errorf("expected %q error, got %v", want, got)
	}
}

func TestBatchSpanProcessorForceFlushQueuedSpans(t *testing.T) {
	ctx := t.Context()

	var bp testBatchExporter
	bsp := NewBatchSpanProcessor(&bp)
	tp := basicTracerProvider(t)
	tp.RegisterSpanProcessor(bsp)
	t.Cleanup(func() {
		//nolint:usetesting // required to avoid getting a canceled context at cleanup.
		assert.NoError(t, tp.Shutdown(context.Background()))
	})

	tracer := tp.Tracer("tracer")

	for i := range 10 {
		_, span := tracer.Start(ctx, fmt.Sprintf("span%d", i))
		span.End()

		err := tp.ForceFlush(ctx)
		assert.NoError(t, err)

		assert.Len(t, bp.spans, i+1)
	}
}

func TestBatchSpanProcessorConcurrentSafe(t *testing.T) {
	ctx := t.Context()
	var bp testBatchExporter
	bsp := NewBatchSpanProcessor(&bp)
	tp := basicTracerProvider(t)
	tp.RegisterSpanProcessor(bsp)
	tr := tp.Tracer(t.Name())

	var wg sync.WaitGroup

	wg.Go(func() {
		generateSpan(t, tr, testOption{genNumSpans: 1})
	})

	wg.Go(func() {
		_ = bsp.ForceFlush(ctx)
	})

	wg.Go(func() {
		_ = bsp.Shutdown(ctx)
	})

	wg.Go(func() {
		_ = tp.ForceFlush(ctx)
	})

	wg.Go(func() {
		_ = tp.Shutdown(ctx)
	})

	wg.Wait()
}

func TestBatchSpanProcessorShutdownConcurrentSafe(t *testing.T) {
	tr := basicTracerProvider(t).Tracer(t.Name())

	for _, tc := range []struct {
		name      string
		queueSize int
		blocking  bool
	}{
		{name: "Queue0/NonBlocking", queueSize: 0},
		{name: "Queue0/Blocking", queueSize: 0, blocking: true},
		{name: "Queue1/NonBlocking", queueSize: 1},
		{name: "Queue1/Blocking", queueSize: 1, blocking: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exporter := new(testBatchExporter)
			options := []BatchSpanProcessorOption{
				WithBatchTimeout(time.Hour),
				WithExportTimeout(0),
				WithMaxQueueSize(tc.queueSize),
				WithMaxExportBatchSize(1),
			}
			if tc.blocking {
				options = append(options, WithBlocking())
			}
			bsp := NewBatchSpanProcessor(exporter, options...)
			t.Cleanup(func() {
				//nolint:usetesting // required to avoid getting a canceled context at cleanup.
				assert.NoError(t, bsp.Shutdown(context.Background()))
			})

			const (
				onEndWorkers      = 4
				forceFlushWorkers = 2
				shutdownWorkers   = 2
			)
			spans := make([]ReadOnlySpan, onEndWorkers)
			for i := range spans {
				spans[i] = newReadOnlySpan(t, tr, fmt.Sprintf("span-%d", i))
			}

			start := make(chan struct{})
			errCh := make(chan error, forceFlushWorkers+shutdownWorkers)
			var wg sync.WaitGroup
			for i := range onEndWorkers {
				wg.Go(func() {
					<-start
					for range 50 {
						bsp.OnEnd(spans[i])
					}
				})
			}
			for range forceFlushWorkers {
				wg.Go(func() {
					<-start
					for range 10 {
						if err := bsp.ForceFlush(t.Context()); err != nil {
							errCh <- err
							return
						}
					}
				})
			}
			for range shutdownWorkers {
				wg.Go(func() {
					<-start
					runtime.Gosched()
					if err := bsp.Shutdown(t.Context()); err != nil {
						errCh <- err
					}
				})
			}

			close(start)
			done := make(chan struct{})
			go func() {
				wg.Wait()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("concurrent operations remained blocked after Shutdown")
			}
			close(errCh)
			for err := range errCh {
				assert.NoError(t, err)
			}
		})
	}
}

// Drop metrics not being tested in this test.
var dropSpanMetricsView = sdkmetric.NewView(
	sdkmetric.Instrument{
		Name: "otel.sdk.span.*",
	},
	sdkmetric.Stream{Aggregation: sdkmetric.AggregationDrop{}},
)

func TestBatchSpanProcessorMetricsDisabled(t *testing.T) {
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "false")

	orig := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(orig) })

	reader := sdkmetric.NewManualReader()
	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(reader),
		sdkmetric.WithView(dropSpanMetricsView),
	)
	otel.SetMeterProvider(meterProvider)
	tp := basicTracerProvider(t)
	me := newBlockingExporter()
	t.Cleanup(func() {
		//nolint:usetesting // required to avoid getting a canceled context at cleanup.
		assert.NoError(t, me.Shutdown(context.Background()))
	})
	bsp := NewBatchSpanProcessor(
		me,
		// Make sure timeout doesn't trigger during the test.
		WithBatchTimeout(time.Hour),
		WithMaxQueueSize(2),
		WithMaxExportBatchSize(2),
	)
	tp.RegisterSpanProcessor(bsp)

	tr := tp.Tracer("TestBatchSpanProcessorMetricsDisabled")
	// Generate 2 spans, which export and block during the export call.
	generateSpan(t, tr, testOption{genNumSpans: 2})
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	assert.NoError(t, me.waitForSpans(ctx, 2))

	// Validate that there are no metrics produced.
	gotMetrics := new(metricdata.ResourceMetrics)
	assert.NoError(t, reader.Collect(t.Context(), gotMetrics))
	require.Empty(t, gotMetrics.ScopeMetrics)
	// Generate 3 spans.  2 fill the queue, and 1 is dropped because the queue is full.
	generateSpan(t, tr, testOption{genNumSpans: 3})
	// Validate that there are no metrics produced.
	gotMetrics = new(metricdata.ResourceMetrics)
	assert.NoError(t, reader.Collect(t.Context(), gotMetrics))
	require.Empty(t, gotMetrics.ScopeMetrics)
}

func TestBatchSpanProcessorMetrics(t *testing.T) {
	// Reset for deterministic component ID.
	processorIDCounter.Store(componentID)

	orig := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(orig) })

	// Create ManualReader before enabling observability so it does not
	// record its own collection metrics into meterProvider.
	reader := sdkmetric.NewManualReader()
	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(reader),
		sdkmetric.WithView(dropSpanMetricsView),
	)
	otel.SetMeterProvider(meterProvider)

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	tp := basicTracerProvider(t)
	me := newBlockingExporter()
	t.Cleanup(func() {
		//nolint:usetesting // required to avoid getting a canceled context at cleanup.
		assert.NoError(t, me.Shutdown(context.Background()))
	})
	bsp := NewBatchSpanProcessor(
		me,
		// Make sure timeout doesn't trigger during the test.
		WithBatchTimeout(time.Hour),
		WithMaxQueueSize(2),
		WithMaxExportBatchSize(2),
	)
	tp.RegisterSpanProcessor(bsp)

	tr := tp.Tracer("TestBatchSpanProcessorMetrics")
	// Generate 2 spans, which export and block during the export call.
	generateSpan(t, tr, testOption{genNumSpans: 2})
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	assert.NoError(t, me.waitForSpans(ctx, 2))
	assertObsScopeMetrics(t, reader, expectMetrics{
		queueCapacity:    2,
		queueSize:        0,
		successProcessed: 2,
	})
	// Generate 3 spans.  2 fill the queue, and 1 is dropped because the queue is full.
	generateSpan(t, tr, testOption{genNumSpans: 3})
	assertObsScopeMetrics(t, reader, expectMetrics{
		queueCapacity:      2,
		queueSize:          2,
		queueFullProcessed: 1,
		successProcessed:   2,
	})
}

func TestBatchSpanProcessorBlockingMetrics(t *testing.T) {
	// Reset for deterministic component ID.
	processorIDCounter.Store(componentID)

	orig := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(orig) })

	// Create ManualReader before enabling observability so it does not
	// record its own collection metrics into meterProvider.
	reader := sdkmetric.NewManualReader()
	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(reader),
		sdkmetric.WithView(dropSpanMetricsView),
	)
	otel.SetMeterProvider(meterProvider)

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	tp := basicTracerProvider(t)
	me := newBlockingExporter()
	t.Cleanup(func() {
		//nolint:usetesting // required to avoid getting a canceled context at cleanup.
		assert.NoError(t, me.Shutdown(context.Background()))
	})
	bsp := NewBatchSpanProcessor(
		me,
		WithBlocking(),
		// Make sure timeout doesn't trigger during the test.
		WithBatchTimeout(time.Hour),
		WithMaxQueueSize(2),
		WithMaxExportBatchSize(2),
	)
	tp.RegisterSpanProcessor(bsp)

	tr := tp.Tracer("TestBatchSpanProcessorBlockingMetrics")
	// Generate 2 spans that are exported to the exporter, which blocks.
	generateSpan(t, tr, testOption{genNumSpans: 2})
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	assert.NoError(t, me.waitForSpans(ctx, 2))
	assertObsScopeMetrics(t, reader, expectMetrics{
		queueCapacity:    2,
		queueSize:        0,
		successProcessed: 2,
	})
	// Generate 2 spans to fill the queue.
	generateSpan(t, tr, testOption{genNumSpans: 2})
	var wg sync.WaitGroup
	wg.Go(func() {
		// Generate a span which blocks because the queue is full.
		generateSpan(t, tr, testOption{genNumSpans: 1})
	})
	assertObsScopeMetrics(t, reader, expectMetrics{
		queueCapacity:    2,
		queueSize:        2,
		successProcessed: 2,
	})

	// Canceling ForceFlush while the queue is full should not record a dropped span.
	ctx, cancel = context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	assert.ErrorIs(t, tp.ForceFlush(ctx), context.DeadlineExceeded)
	assertObsScopeMetrics(t, reader, expectMetrics{
		queueCapacity:    2,
		queueSize:        2,
		successProcessed: 2,
	})

	// Unblock the exporter and verify all queued and blocked spans are processed.
	assert.NoError(t, me.Shutdown(t.Context()))
	wg.Wait()
	assert.NoError(t, tp.ForceFlush(t.Context()))
	assertObsScopeMetrics(t, reader, expectMetrics{
		queueCapacity:    2,
		queueSize:        0,
		successProcessed: 5,
	})
}

type expectMetrics struct {
	queueCapacity      int64
	queueSize          int64
	successProcessed   int64
	queueFullProcessed int64
}

func assertObsScopeMetrics(
	t *testing.T,
	reader sdkmetric.Reader,
	expectation expectMetrics,
) {
	t.Helper()
	gotResourceMetrics := new(metricdata.ResourceMetrics)
	assert.NoError(t, reader.Collect(t.Context(), gotResourceMetrics))

	componentNameAttr := observ.BSPComponentName(componentID)
	baseAttrs := attribute.NewSet(
		semconv.OTelComponentTypeBatchingSpanProcessor,
		componentNameAttr,
	)
	wantMetrics := []metricdata.Metrics{
		{
			Name:        otelconv.SDKProcessorSpanQueueCapacity{}.Name(),
			Description: otelconv.SDKProcessorSpanQueueCapacity{}.Description(),
			Unit:        otelconv.SDKProcessorSpanQueueCapacity{}.Unit(),
			Data: metricdata.Sum[int64]{
				DataPoints:  []metricdata.DataPoint[int64]{{Attributes: baseAttrs, Value: expectation.queueCapacity}},
				Temporality: metricdata.CumulativeTemporality,
				IsMonotonic: false,
			},
		},
		{
			Name:        otelconv.SDKProcessorSpanQueueSize{}.Name(),
			Description: otelconv.SDKProcessorSpanQueueSize{}.Description(),
			Unit:        otelconv.SDKProcessorSpanQueueSize{}.Unit(),
			Data: metricdata.Sum[int64]{
				DataPoints:  []metricdata.DataPoint[int64]{{Attributes: baseAttrs, Value: expectation.queueSize}},
				Temporality: metricdata.CumulativeTemporality,
				IsMonotonic: false,
			},
		},
	}

	wantProcessedDataPoints := []metricdata.DataPoint[int64]{}
	if expectation.successProcessed > 0 {
		wantProcessedDataPoints = append(wantProcessedDataPoints, metricdata.DataPoint[int64]{
			Value: expectation.successProcessed,
			Attributes: attribute.NewSet(
				semconv.OTelComponentTypeBatchingSpanProcessor,
				componentNameAttr,
			),
		})
	}
	if expectation.queueFullProcessed > 0 {
		wantProcessedDataPoints = append(wantProcessedDataPoints, metricdata.DataPoint[int64]{
			Value: expectation.queueFullProcessed,
			Attributes: attribute.NewSet(
				semconv.OTelComponentTypeBatchingSpanProcessor,
				componentNameAttr,
				observ.ErrQueueFull,
			),
		})
	}

	if len(wantProcessedDataPoints) > 0 {
		wantMetrics = append(
			wantMetrics,
			metricdata.Metrics{
				Name:        otelconv.SDKProcessorSpanProcessed{}.Name(),
				Description: otelconv.SDKProcessorSpanProcessed{}.Description(),
				Unit:        otelconv.SDKProcessorSpanProcessed{}.Unit(),
				Data: metricdata.Sum[int64]{
					DataPoints:  wantProcessedDataPoints,
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: true,
				},
			},
		)
	}

	wantScopeMetric := metricdata.ScopeMetrics{
		Scope: instrumentation.Scope{
			Name:      observ.ScopeName,
			Version:   sdk.Version(),
			SchemaURL: observ.SchemaURL,
		},
		Metrics: wantMetrics,
	}
	require.Len(t, gotResourceMetrics.ScopeMetrics, 1)
	metricdatatest.AssertEqual(t, wantScopeMetric, gotResourceMetrics.ScopeMetrics[0], metricdatatest.IgnoreTimestamp())
}

// blockingExporter blocks until the exported span is removed from the channel.
type blockingExporter struct {
	shutdown chan struct{}
	total    atomic.Int32
}

func newBlockingExporter() *blockingExporter {
	e := &blockingExporter{shutdown: make(chan struct{})}
	return e
}

func (e *blockingExporter) Shutdown(ctx context.Context) error {
	select {
	case <-e.shutdown:
	default:
		close(e.shutdown)
	}
	return ctx.Err()
}

func (e *blockingExporter) ExportSpans(ctx context.Context, s []ReadOnlySpan) error {
	e.total.Add(int32(len(s)))
	<-e.shutdown
	return ctx.Err()
}

func (e *blockingExporter) waitForSpans(ctx context.Context, n int32) error {
	// Wait for all n spans to reach the export call
	for e.total.Load() < n {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for %d spans to be exported", n)
		default:
			// So the select will not block
		}
		runtime.Gosched()
	}
	return nil
}

type controlledExporter struct {
	exportStarted chan struct{}
	release       chan struct{}
	shutdownDone  chan struct{}
	releaseOnce   sync.Once
	shutdownOnce  sync.Once

	exportCalls    atomic.Int32
	canceledExport atomic.Int32

	mu       sync.Mutex
	exported []string
}

func newControlledExporter() *controlledExporter {
	return &controlledExporter{
		exportStarted: make(chan struct{}, 1),
		release:       make(chan struct{}),
		shutdownDone:  make(chan struct{}),
	}
}

func (e *controlledExporter) ExportSpans(ctx context.Context, spans []ReadOnlySpan) error {
	e.exportCalls.Add(1)
	if err := ctx.Err(); err != nil {
		e.canceledExport.Add(1)
		return err
	}

	select {
	case <-e.release:
	default:
		select {
		case e.exportStarted <- struct{}{}:
		default:
		}
		select {
		case <-e.release:
		case <-ctx.Done():
			e.canceledExport.Add(1)
			return ctx.Err()
		}
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	for _, span := range spans {
		e.exported = append(e.exported, span.Name())
	}
	return nil
}

func (e *controlledExporter) Shutdown(context.Context) error {
	e.shutdownOnce.Do(func() { close(e.shutdownDone) })
	return nil
}

func (e *controlledExporter) releaseExports() {
	e.releaseOnce.Do(func() { close(e.release) })
}

func (e *controlledExporter) exportedSpans() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.exported...)
}

type signalingContext struct {
	context.Context
	doneCalled chan struct{}
	once       sync.Once
}

func newSignalingContext(parent context.Context) *signalingContext {
	return &signalingContext{
		Context:    parent,
		doneCalled: make(chan struct{}),
	}
}

func (c *signalingContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.doneCalled) })
	return c.Context.Done()
}

func newReadOnlySpan(t *testing.T, tr trace.Tracer, name string) ReadOnlySpan {
	t.Helper()
	_, span := tr.Start(t.Context(), name)
	span.End()
	return span.(ReadOnlySpan)
}
