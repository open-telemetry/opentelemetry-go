// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package trace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"weak"

	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/internal/global"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/semconv/v1.45.0/otelconv"
	"go.opentelemetry.io/otel/trace"
)

const (
	envTracesSampler    = "OTEL_TRACES_SAMPLER"
	envTracesSamplerArg = "OTEL_TRACES_SAMPLER_ARG"
)

type basicSpanProcessor struct {
	flushed             bool
	closed              bool
	injectShutdownError error
	injectExportError   error
}

func (t *basicSpanProcessor) Shutdown(context.Context) error {
	t.closed = true
	return t.injectShutdownError
}

func (*basicSpanProcessor) OnStart(context.Context, ReadWriteSpan) {}
func (*basicSpanProcessor) OnEnd(ReadOnlySpan)                     {}
func (t *basicSpanProcessor) ForceFlush(context.Context) error {
	t.flushed = true
	return t.injectExportError
}

type shutdownSpanProcessor struct {
	shutdown func(context.Context) error
}

func (t *shutdownSpanProcessor) Shutdown(ctx context.Context) error {
	return t.shutdown(ctx)
}

func (*shutdownSpanProcessor) OnStart(context.Context, ReadWriteSpan) {}
func (*shutdownSpanProcessor) OnEnd(ReadOnlySpan)                     {}
func (*shutdownSpanProcessor) ForceFlush(context.Context) error {
	return nil
}

const sensitiveExporterEndpoint = "user:pass@collector.internal:4318"

type marshalingSpanExporter struct{}

func (*marshalingSpanExporter) ExportSpans(context.Context, []ReadOnlySpan) error {
	return nil
}

func (*marshalingSpanExporter) Shutdown(context.Context) error {
	return nil
}

func (*marshalingSpanExporter) MarshalLog() any {
	return struct{ Endpoint string }{Endpoint: sensitiveExporterEndpoint}
}

func TestTracerProviderCreatedLogDoesNotIncludeExporterConfig(t *testing.T) {
	tests := []struct {
		name string
		opt  func(SpanExporter) TracerProviderOption
	}{
		{
			name: "batch",
			opt:  func(e SpanExporter) TracerProviderOption { return WithBatcher(e) },
		},
		{
			name: "simple",
			opt:  WithSyncer,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			orig := global.GetLogger()
			global.SetLogger(funcr.New(func(_, args string) {
				_, _ = buf.WriteString(args)
			}, funcr.Options{Verbosity: 4}))
			t.Cleanup(func() { global.SetLogger(orig) })

			tp := NewTracerProvider(tt.opt(&marshalingSpanExporter{}))
			require.NoError(t, tp.Shutdown(t.Context()))

			logged := buf.String()
			assert.Contains(t, logged, "TracerProvider created")
			assert.NotContains(t, logged, sensitiveExporterEndpoint)
		})
	}
}

func TestShutdownCallsTracerMethod(t *testing.T) {
	stp := NewTracerProvider()
	sp := &shutdownSpanProcessor{
		shutdown: func(context.Context) error {
			_ = stp.Tracer("abc") // must not deadlock
			return nil
		},
	}
	stp.RegisterSpanProcessor(sp)
	assert.NoError(t, stp.Shutdown(t.Context()))
	assert.True(t, stp.isShutdown.Load())
}

func TestForceFlushAndShutdownTraceProviderWithoutProcessor(t *testing.T) {
	stp := NewTracerProvider()
	assert.NoError(t, stp.ForceFlush(t.Context()))
	assert.NoError(t, stp.Shutdown(t.Context()))
	assert.True(t, stp.isShutdown.Load())
}

func TestWithNilSpanProcessor(t *testing.T) {
	stp := NewTracerProvider(WithSpanProcessor(nil))
	_, span := stp.Tracer("test").Start(t.Context(), "test")
	span.End()
	assert.NoError(t, stp.ForceFlush(t.Context()))
	assert.NoError(t, stp.Shutdown(t.Context()))
	assert.True(t, stp.isShutdown.Load())
}

func TestWithNilSpanProcessorPreservesProcessors(t *testing.T) {
	sp := &basicSpanProcessor{}
	recorder := NewTestSpanProcessor("test")
	stp := NewTracerProvider(
		WithSpanProcessor(sp),
		WithSpanProcessor(nil),
		WithSpanProcessor(recorder),
	)

	sps := stp.getSpanProcessors()
	require.Len(t, sps, 2)
	assert.Same(t, sp, sps[0].sp)
	assert.Same(t, recorder, sps[1].sp)

	_, span := stp.Tracer("test").Start(t.Context(), "test")
	span.End()
	assert.NoError(t, stp.ForceFlush(t.Context()))
	assert.True(t, sp.flushed)
	assert.NoError(t, stp.Shutdown(t.Context()))
	assert.True(t, sp.closed)
	assert.True(t, stp.isShutdown.Load())
	assert.Len(t, recorder.spansStarted, 1)
	assert.Len(t, recorder.spansEnded, 1)
	assert.Equal(t, 1, recorder.shutdownCount)
}

func TestRegisterNilSpanProcessor(t *testing.T) {
	stp := NewTracerProvider()
	stp.RegisterSpanProcessor(nil)
	_, span := stp.Tracer("test").Start(t.Context(), "test")
	span.End()
	assert.NoError(t, stp.ForceFlush(t.Context()))
	assert.NoError(t, stp.Shutdown(t.Context()))
	assert.True(t, stp.isShutdown.Load())
}

func TestRegisterNilSpanProcessorPreservesProcessors(t *testing.T) {
	sp := &basicSpanProcessor{}
	recorder := NewTestSpanProcessor("test")
	stp := NewTracerProvider()
	stp.RegisterSpanProcessor(nil)
	stp.RegisterSpanProcessor(sp)
	stp.RegisterSpanProcessor(nil)
	stp.RegisterSpanProcessor(recorder)
	stp.RegisterSpanProcessor(nil)

	sps := stp.getSpanProcessors()
	require.Len(t, sps, 2)
	assert.Same(t, sp, sps[0].sp)
	assert.Same(t, recorder, sps[1].sp)

	_, span := stp.Tracer("test").Start(t.Context(), "test")
	span.End()
	assert.NoError(t, stp.ForceFlush(t.Context()))
	assert.True(t, sp.flushed)
	assert.NoError(t, stp.Shutdown(t.Context()))
	assert.True(t, sp.closed)
	assert.True(t, stp.isShutdown.Load())
	assert.Len(t, recorder.spansStarted, 1)
	assert.Len(t, recorder.spansEnded, 1)
	assert.Equal(t, 1, recorder.shutdownCount)
}

func TestUnregisterFirst(t *testing.T) {
	stp := NewTracerProvider()
	sp1 := &basicSpanProcessor{}
	sp2 := &basicSpanProcessor{}
	sp3 := &basicSpanProcessor{}
	stp.RegisterSpanProcessor(sp1)
	stp.RegisterSpanProcessor(sp2)
	stp.RegisterSpanProcessor(sp3)

	stp.UnregisterSpanProcessor(sp1)

	sps := stp.getSpanProcessors()
	require.Len(t, sps, 2)
	assert.Same(t, sp2, sps[0].sp)
	assert.Same(t, sp3, sps[1].sp)
}

func TestUnregisterMiddle(t *testing.T) {
	stp := NewTracerProvider()
	sp1 := &basicSpanProcessor{}
	sp2 := &basicSpanProcessor{}
	sp3 := &basicSpanProcessor{}
	stp.RegisterSpanProcessor(sp1)
	stp.RegisterSpanProcessor(sp2)
	stp.RegisterSpanProcessor(sp3)

	stp.UnregisterSpanProcessor(sp2)

	sps := stp.getSpanProcessors()
	require.Len(t, sps, 2)
	assert.Same(t, sp1, sps[0].sp)
	assert.Same(t, sp3, sps[1].sp)
}

func TestUnregisterLast(t *testing.T) {
	stp := NewTracerProvider()
	sp1 := &basicSpanProcessor{}
	sp2 := &basicSpanProcessor{}
	sp3 := &basicSpanProcessor{}
	stp.RegisterSpanProcessor(sp1)
	stp.RegisterSpanProcessor(sp2)
	stp.RegisterSpanProcessor(sp3)

	stp.UnregisterSpanProcessor(sp3)

	sps := stp.getSpanProcessors()
	require.Len(t, sps, 2)
	assert.Same(t, sp1, sps[0].sp)
	assert.Same(t, sp2, sps[1].sp)
}

func TestUnregisterUnknownSpanProcessor(t *testing.T) {
	stp := NewTracerProvider()
	sp1 := &basicSpanProcessor{}
	sp2 := &basicSpanProcessor{}
	stp.RegisterSpanProcessor(sp1)
	stp.RegisterSpanProcessor(sp2)

	stp.UnregisterSpanProcessor(&basicSpanProcessor{})

	sps := stp.getSpanProcessors()
	require.Len(t, sps, 2)
	assert.Same(t, sp1, sps[0].sp)
	assert.Same(t, sp2, sps[1].sp)
}

func TestShutdownTraceProvider(t *testing.T) {
	stp := NewTracerProvider()
	sp := &basicSpanProcessor{}
	stp.RegisterSpanProcessor(sp)

	assert.NoError(t, stp.ForceFlush(t.Context()))
	assert.True(t, sp.flushed, "error ForceFlush basicSpanProcessor")
	assert.NoError(t, stp.Shutdown(t.Context()))
	assert.True(t, stp.isShutdown.Load())
	assert.True(t, sp.closed, "error Shutdown basicSpanProcessor")
}

func TestFailedProcessorShutdown(t *testing.T) {
	stp := NewTracerProvider()
	spErr := errors.New("basic span processor shutdown failure")
	sp := &basicSpanProcessor{
		injectShutdownError: spErr,
	}
	stp.RegisterSpanProcessor(sp)

	err := stp.Shutdown(t.Context())
	assert.Error(t, err)
	assert.ErrorIs(t, err, spErr)
	assert.True(t, stp.isShutdown.Load())
}

func TestFailedProcessorsShutdown(t *testing.T) {
	stp := NewTracerProvider()
	spErr1 := errors.New("basic span processor shutdown failure1")
	spErr2 := errors.New("basic span processor shutdown failure2")
	sp1 := &basicSpanProcessor{
		injectShutdownError: spErr1,
	}
	sp2 := &basicSpanProcessor{
		injectShutdownError: spErr2,
	}
	stp.RegisterSpanProcessor(sp1)
	stp.RegisterSpanProcessor(sp2)

	err := stp.Shutdown(t.Context())
	assert.Error(t, err)
	assert.ErrorIs(t, err, spErr1)
	assert.ErrorIs(t, err, spErr2)
	assert.True(t, sp1.closed)
	assert.True(t, sp2.closed)
	assert.True(t, stp.isShutdown.Load())
}

func TestFailedProcessorShutdownInUnregister(t *testing.T) {
	handler.Reset()
	stp := NewTracerProvider()
	spErr := errors.New("basic span processor shutdown failure")
	sp := &basicSpanProcessor{
		injectShutdownError: spErr,
	}
	stp.RegisterSpanProcessor(sp)
	stp.UnregisterSpanProcessor(sp)

	assert.Contains(t, handler.errs, spErr)

	err := stp.Shutdown(t.Context())
	assert.NoError(t, err)
	assert.True(t, stp.isShutdown.Load())
}

// blockingSpanProcessor lets a test synchronize with an in-flight OnEnd call:
// OnEnd blocks until release is closed, after signaling via started that it
// has begun.
type blockingSpanProcessor struct {
	started        chan struct{}
	release        chan struct{}
	shutdownCalled atomic.Bool
}

func (*blockingSpanProcessor) OnStart(context.Context, ReadWriteSpan) {}

func (p *blockingSpanProcessor) OnEnd(ReadOnlySpan) {
	close(p.started)
	<-p.release
}

func (p *blockingSpanProcessor) Shutdown(context.Context) error {
	p.shutdownCalled.Store(true)
	return nil
}

func (*blockingSpanProcessor) ForceFlush(context.Context) error { return nil }

func TestUnregisterSpanProcessorWaitsForInFlightOnEnd(t *testing.T) {
	tp := NewTracerProvider()
	sp := &blockingSpanProcessor{started: make(chan struct{}), release: make(chan struct{})}
	tp.RegisterSpanProcessor(sp)

	_, span := tp.Tracer("t").Start(t.Context(), "s")
	endDone := make(chan struct{})
	go func() {
		span.End()
		close(endDone)
	}()

	// Wait until OnEnd is in flight (and therefore holding admission) before
	// unregistering the processor.
	<-sp.started

	unregisterDone := make(chan struct{})
	go func() {
		tp.UnregisterSpanProcessor(sp)
		close(unregisterDone)
	}()

	// UnregisterSpanProcessor must block draining the in-flight OnEnd call
	// and must not invoke Shutdown while it is still running.
	select {
	case <-unregisterDone:
		t.Fatal("UnregisterSpanProcessor returned while OnEnd was still in flight")
	case <-time.After(50 * time.Millisecond):
	}
	assert.False(t, sp.shutdownCalled.Load(), "Shutdown must not run until OnEnd returns")

	close(sp.release)
	<-endDone
	<-unregisterDone
	assert.True(t, sp.shutdownCalled.Load())
}

func TestUnregisterSpanProcessorKeepsOtherProcessorsAvailable(t *testing.T) {
	tp := NewTracerProvider()
	sp1 := &blockingSpanProcessor{started: make(chan struct{}), release: make(chan struct{})}
	sp2 := &basicSpanProcessor{}
	tp.RegisterSpanProcessor(sp1)
	tp.RegisterSpanProcessor(sp2)

	_, span1 := tp.Tracer("t").Start(t.Context(), "s1")
	end1Done := make(chan struct{})
	go func() {
		span1.End()
		close(end1Done)
	}()
	<-sp1.started

	unregisterDone := make(chan struct{})
	go func() {
		tp.UnregisterSpanProcessor(sp1)
		close(unregisterDone)
	}()

	// Unregister must not hold provider-wide state while it drains: tracers
	// can still be created and spans fully processed by the other processors.
	require.Eventually(t, func() bool {
		return len(tp.getSpanProcessors()) == 1
	}, time.Second, time.Millisecond)
	_, span2 := tp.Tracer("t2").Start(t.Context(), "s2")
	span2.End()
	assert.False(t, sp1.shutdownCalled.Load())

	close(sp1.release)
	<-end1Done
	<-unregisterDone
	assert.True(t, sp1.shutdownCalled.Load())

	sps := tp.getSpanProcessors()
	require.Len(t, sps, 1)
	assert.Same(t, sp2, sps[0].sp)
}

// tracingSpanProcessor creates a tracer from its provider when OnEnd or
// Shutdown is called, like an exporter instrumented with the same SDK.
type tracingSpanProcessor struct {
	basicSpanProcessor

	tp         *TracerProvider
	onEndStart chan struct{}
	release    chan struct{}
}

func (p *tracingSpanProcessor) OnEnd(ReadOnlySpan) {
	if p.onEndStart == nil {
		return
	}
	close(p.onEndStart)
	<-p.release
	_, s := p.tp.Tracer("nested").Start(context.Background(), "nested")
	s.End()
}

func (p *tracingSpanProcessor) Shutdown(ctx context.Context) error {
	_, s := p.tp.Tracer("shutdown").Start(ctx, "shutdown")
	s.End()
	return p.basicSpanProcessor.Shutdown(ctx)
}

func TestUnregisterSpanProcessorOnEndCreatesTracer(t *testing.T) {
	tp := NewTracerProvider()
	sp := &tracingSpanProcessor{tp: tp, onEndStart: make(chan struct{}), release: make(chan struct{})}
	tp.RegisterSpanProcessor(sp)

	_, span := tp.Tracer("t").Start(t.Context(), "s")
	go span.End()
	<-sp.onEndStart

	done := make(chan struct{})
	go func() {
		tp.UnregisterSpanProcessor(sp)
		close(done)
	}()
	require.Eventually(t, func() bool {
		return len(tp.getSpanProcessors()) == 0
	}, time.Second, time.Millisecond)
	close(sp.release)

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("UnregisterSpanProcessor deadlocked with OnEnd creating a tracer")
	}
}

func TestProcessorShutdownCreatesSpans(t *testing.T) {
	tp := NewTracerProvider()
	sp := &tracingSpanProcessor{tp: tp}
	tp.RegisterSpanProcessor(sp)
	tr := tp.Tracer("t")

	done := make(chan struct{})
	go func() {
		tp.UnregisterSpanProcessor(sp)
		_, s := tr.Start(t.Context(), "after")
		s.End()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("deadlock when a processor creates spans during Unregister Shutdown")
	}

	tp2 := NewTracerProvider()
	sp2 := &tracingSpanProcessor{tp: tp2}
	tp2.RegisterSpanProcessor(sp2)
	done2 := make(chan struct{})
	go func() {
		assert.NoError(t, tp2.Shutdown(t.Context()))
		close(done2)
	}()
	select {
	case <-done2:
	case <-time.After(5 * time.Second):
		t.Fatal("deadlock when a processor creates spans during provider Shutdown")
	}
}

func TestForceFlushHonorsContextWhileProcessorUnregistersConcurrentSafe(t *testing.T) {
	tp := NewTracerProvider()
	sp := &blockingSpanProcessor{started: make(chan struct{}), release: make(chan struct{})}
	tp.RegisterSpanProcessor(sp)
	tp.RegisterSpanProcessor(&basicSpanProcessor{})
	_, span := tp.Tracer("t").Start(t.Context(), "s")
	endDone := make(chan struct{})
	go func() {
		defer close(endDone)
		span.End()
	}()
	<-sp.started
	unregisterDone := make(chan struct{})
	go func() {
		defer close(unregisterDone)
		tp.UnregisterSpanProcessor(sp)
	}()
	require.Eventually(t, func() bool {
		tp.mu.Lock()
		defer tp.mu.Unlock()
		return len(tp.unregistering) == 1
	}, 5*time.Second, time.Millisecond)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assert.ErrorIs(t, tp.ForceFlush(ctx), context.Canceled)
	close(sp.release)
	<-endDone
	<-unregisterDone
}

func TestShutdownContextCanceledDuringDrain(t *testing.T) {
	tp := NewTracerProvider()
	sp := &blockingSpanProcessor{started: make(chan struct{}), release: make(chan struct{})}
	tp.RegisterSpanProcessor(sp)

	_, span := tp.Tracer("t").Start(t.Context(), "s")
	endDone := make(chan struct{})
	go func() {
		span.End()
		close(endDone)
	}()
	<-sp.started

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	err := tp.Shutdown(ctx)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.False(t, sp.shutdownCalled.Load(), "processor Shutdown must not run when the drain wait is aborted")
	assert.True(t, tp.isShutdown.Load(), "the provider must remain stopped even though the wait was aborted")

	close(sp.release)
	<-endDone
}

// TestShutdownContextCanceledBeforeDrain guards against a select racing an
// already-closed "nothing to drain" signal against an already-canceled ctx:
// with nothing in flight, Shutdown must still honor ctx and must not
// non-deterministically invoke processor Shutdown.
func TestShutdownContextCanceledBeforeDrain(t *testing.T) {
	tp := NewTracerProvider()
	sp := &basicSpanProcessor{}
	tp.RegisterSpanProcessor(sp)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := tp.Shutdown(ctx)
	assert.ErrorIs(t, err, context.Canceled)
	assert.False(t, sp.closed, "processor Shutdown must not run when ctx is already canceled")
}

func TestForceFlushNoopAfterShutdownContextCanceled(t *testing.T) {
	tp := NewTracerProvider()
	sp := &blockingSpanProcessor{started: make(chan struct{}), release: make(chan struct{})}
	tp.RegisterSpanProcessor(sp)

	_, span := tp.Tracer("t").Start(t.Context(), "s")
	endDone := make(chan struct{})
	go func() {
		span.End()
		close(endDone)
	}()
	<-sp.started

	shutdownCtx, cancelShutdown := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancelShutdown()
	require.ErrorIs(t, tp.Shutdown(shutdownCtx), context.DeadlineExceeded)

	flushCtx, cancelFlush := context.WithCancel(t.Context())
	cancelFlush()
	assert.NoError(t, tp.ForceFlush(flushCtx))

	close(sp.release)
	<-endDone
}

// panicOnStartSpanProcessor panics from OnStart to simulate a misbehaving
// SpanProcessor.
type panicOnStartSpanProcessor struct {
	basicSpanProcessor
}

func (*panicOnStartSpanProcessor) OnStart(context.Context, ReadWriteSpan) {
	panic("boom")
}

func TestStartProcessorOperationEndsOnPanic(t *testing.T) {
	tp := NewTracerProvider()
	sp := &panicOnStartSpanProcessor{}
	tp.RegisterSpanProcessor(sp)

	func() {
		defer func() {
			_ = recover()
		}()
		tp.Tracer("t").Start(t.Context(), "s")
	}()

	// A panicking OnStart must not leak the processor-operations admission
	// count. If it did, UnregisterSpanProcessor would block forever waiting
	// for it to drain.
	unregisterDone := make(chan struct{})
	go func() {
		tp.UnregisterSpanProcessor(sp)
		close(unregisterDone)
	}()

	select {
	case <-unregisterDone:
	case <-time.After(time.Second):
		t.Fatal("UnregisterSpanProcessor did not return: a panicking OnStart leaked the processor-operations count")
	}
}

func TestSchemaURL(t *testing.T) {
	stp := NewTracerProvider()
	schemaURL := "https://opentelemetry.io/schemas/1.21.0"
	tracerIface := stp.Tracer("tracername", trace.WithSchemaURL(schemaURL))

	// Verify that the SchemaURL of the constructed Tracer is correctly populated.
	tracerStruct := tracerIface.(*tracer)
	assert.Equal(t, schemaURL, tracerStruct.instrumentationScope.SchemaURL)
}

func TestRegisterAfterShutdownWithoutProcessors(t *testing.T) {
	stp := NewTracerProvider()
	err := stp.Shutdown(t.Context())
	assert.NoError(t, err)
	assert.True(t, stp.isShutdown.Load())

	sp := &basicSpanProcessor{}
	stp.RegisterSpanProcessor(sp) // no-op
	assert.Empty(t, stp.getSpanProcessors())
}

func TestRegisterAfterShutdownWithProcessors(t *testing.T) {
	stp := NewTracerProvider()
	sp1 := &basicSpanProcessor{}

	stp.RegisterSpanProcessor(sp1)
	err := stp.Shutdown(t.Context())
	assert.NoError(t, err)
	assert.True(t, stp.isShutdown.Load())
	assert.Empty(t, stp.getSpanProcessors())

	sp2 := &basicSpanProcessor{}
	stp.RegisterSpanProcessor(sp2) // no-op
	assert.Empty(t, stp.getSpanProcessors())
}

func TestTracerProviderForceFlush(t *testing.T) {
	t.Run("AfterShutdown", func(t *testing.T) {
		stp := NewTracerProvider()
		sp1 := &basicSpanProcessor{}
		stp.RegisterSpanProcessor(sp1)
		ctx := t.Context()

		require.NoError(t, stp.ForceFlush(ctx))
		require.True(t, sp1.flushed, "SpanProcessor ForceFlush not called")

		sp1.flushed = false
		require.NoError(t, stp.Shutdown(ctx))

		require.NoError(t, stp.ForceFlush(ctx))
		assert.False(t, sp1.flushed, "SpanProcessor ForceFlush called after Shutdown")
	})

	t.Run("Multi", func(t *testing.T) {
		stp := NewTracerProvider()
		sp1 := &basicSpanProcessor{}
		sp2 := &basicSpanProcessor{}
		stp.RegisterSpanProcessor(sp1)
		stp.RegisterSpanProcessor(sp2)
		ctx := t.Context()

		require.NoError(t, stp.ForceFlush(ctx))
		require.True(t, sp1.flushed, "SpanProcessor ForceFlush not called")
		require.True(t, sp2.flushed, "SpanProcessor ForceFlush not called")
	})

	t.Run("Error", func(t *testing.T) {
		stp := NewTracerProvider()
		sp1 := &basicSpanProcessor{injectExportError: assert.AnError}
		sp2 := &basicSpanProcessor{}
		stp.RegisterSpanProcessor(sp1)
		stp.RegisterSpanProcessor(sp2)
		ctx := t.Context()

		assert.ErrorIs(t, stp.ForceFlush(ctx), assert.AnError, "span processor error not returned")
		require.True(t, sp1.flushed, "SpanProcessor ForceFlush not called")
		require.True(t, sp2.flushed, "SpanProcessor ForceFlush not called")
	})

	t.Run("WithCancel", func(t *testing.T) {
		stp := NewTracerProvider()
		sp1 := &basicSpanProcessor{}
		stp.RegisterSpanProcessor(sp1)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		assert.ErrorIs(t, stp.ForceFlush(ctx), context.Canceled)
	})
}

func TestTracerProviderSamplerConfigFromEnv(t *testing.T) {
	type testCase struct {
		sampler             string
		samplerArg          string
		argOptional         bool
		description         string
		errorType           error
		invalidArgErrorType error
	}

	randFloat := rand.Float64()

	tests := []testCase{
		{
			sampler:             "invalid-sampler",
			argOptional:         true,
			description:         ParentBased(AlwaysSample()).Description(),
			errorType:           errUnsupportedSampler,
			invalidArgErrorType: errUnsupportedSampler,
		},
		{
			sampler:     "always_on",
			argOptional: true,
			description: AlwaysSample().Description(),
		},
		{
			sampler:     "always_off",
			argOptional: true,
			description: NeverSample().Description(),
		},
		{
			sampler:     "traceidratio",
			samplerArg:  fmt.Sprintf("%g", randFloat),
			description: TraceIDRatioBased(randFloat).Description(),
		},
		{
			sampler:     "traceidratio",
			samplerArg:  fmt.Sprintf("%g", -randFloat),
			description: TraceIDRatioBased(1.0).Description(),
			errorType:   errNegativeTraceIDRatio,
		},
		{
			sampler:     "traceidratio",
			samplerArg:  fmt.Sprintf("%g", 1+randFloat),
			description: TraceIDRatioBased(1.0).Description(),
			errorType:   errGreaterThanOneTraceIDRatio,
		},
		{
			sampler:             "traceidratio",
			argOptional:         true,
			description:         TraceIDRatioBased(1.0).Description(),
			invalidArgErrorType: errInvalidSamplerArg,
		},
		{
			sampler:     "parentbased_always_on",
			argOptional: true,
			description: ParentBased(AlwaysSample()).Description(),
		},
		{
			sampler:     "parentbased_always_off",
			argOptional: true,
			description: ParentBased(NeverSample()).Description(),
		},
		{
			sampler:     "parentbased_traceidratio",
			samplerArg:  fmt.Sprintf("%g", randFloat),
			description: ParentBased(TraceIDRatioBased(randFloat)).Description(),
		},
		{
			sampler:     "parentbased_traceidratio",
			samplerArg:  fmt.Sprintf("%g", -randFloat),
			description: ParentBased(TraceIDRatioBased(1.0)).Description(),
			errorType:   errNegativeTraceIDRatio,
		},
		{
			sampler:     "parentbased_traceidratio",
			samplerArg:  fmt.Sprintf("%g", 1+randFloat),
			description: ParentBased(TraceIDRatioBased(1.0)).Description(),
			errorType:   errGreaterThanOneTraceIDRatio,
		},
		{
			sampler:             "parentbased_traceidratio",
			argOptional:         true,
			description:         ParentBased(TraceIDRatioBased(1.0)).Description(),
			invalidArgErrorType: errInvalidSamplerArg,
		},
	}

	handler.Reset()

	for _, test := range tests {
		t.Run(test.sampler, func(t *testing.T) {
			t.Setenv(envTracesSampler, test.sampler)

			if test.samplerArg != "" {
				t.Setenv(envTracesSamplerArg, test.samplerArg)
			}

			stp := NewTracerProvider(WithSyncer(NewTestExporter()))
			assert.Equal(t, test.description, stp.sampler.Description())
			if test.errorType != nil {
				testStoredError(t, test.errorType)
			} else {
				assert.Empty(t, handler.errs)
			}

			if test.argOptional {
				t.Run("invalid sampler arg", func(t *testing.T) {
					t.Setenv(envTracesSampler, test.sampler)
					t.Setenv(envTracesSamplerArg, "invalid-ignored-string")

					stp := NewTracerProvider(WithSyncer(NewTestExporter()))
					t.Cleanup(func() {
						//nolint:usetesting // required to avoid getting a canceled context at cleanup.
						require.NoError(t, stp.Shutdown(context.Background()))
					})
					assert.Equal(t, test.description, stp.sampler.Description())

					if test.invalidArgErrorType != nil {
						testStoredError(t, test.invalidArgErrorType)
					} else {
						assert.Empty(t, handler.errs)
					}
				})
			}
		})
	}
}

func TestTracerProviderSamplerConfigFromEnvEmptyValues(t *testing.T) {
	tests := []struct {
		name          string
		sampler       string
		samplerArg    string
		setSamplerArg bool
		description   string
	}{
		{
			name:        "empty sampler",
			sampler:     "",
			description: ParentBased(AlwaysSample()).Description(),
		},
		{
			name:          "empty traceidratio sampler arg",
			sampler:       "traceidratio",
			samplerArg:    "",
			setSamplerArg: true,
			description:   TraceIDRatioBased(1.0).Description(),
		},
		{
			name:          "empty parentbased traceidratio sampler arg",
			sampler:       "parentbased_traceidratio",
			samplerArg:    "",
			setSamplerArg: true,
			description:   ParentBased(TraceIDRatioBased(1.0)).Description(),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler.Reset()
			t.Cleanup(handler.Reset)

			t.Setenv(envTracesSampler, test.sampler)
			if test.setSamplerArg {
				t.Setenv(envTracesSamplerArg, test.samplerArg)
			}

			stp := NewTracerProvider(WithSyncer(NewTestExporter()))
			t.Cleanup(func() {
				//nolint:usetesting // required to avoid getting a canceled context at cleanup.
				require.NoError(t, stp.Shutdown(context.Background()))
			})

			assert.Equal(t, test.description, stp.sampler.Description())
			assert.Empty(t, handler.errs)
		})
	}
}

func testStoredError(t *testing.T, target error) {
	t.Helper()

	if assert.Len(t, handler.errs, 1) {
		defer handler.Reset()
		assert.ErrorIs(t, handler.errs[0], target)
	}
}

func TestTracerProviderReturnsSameTracer(t *testing.T) {
	p := NewTracerProvider()

	t0, t1, t2 := p.Tracer(
		"t0",
	), p.Tracer(
		"t1",
	), p.Tracer(
		"t0",
		trace.WithInstrumentationAttributes(attribute.String("foo", "bar")),
	)
	assert.NotSame(t, t0, t1)
	assert.NotSame(t, t0, t2)
	assert.NotSame(t, t1, t2)

	t3, t4, t5 := p.Tracer(
		"t0",
	), p.Tracer(
		"t1",
	), p.Tracer(
		"t0",
		trace.WithInstrumentationAttributes(attribute.String("foo", "bar")),
	)
	assert.Same(t, t0, t3)
	assert.Same(t, t1, t4)
	assert.Same(t, t2, t5)
}

func TestTracerProviderCollectsUnusedTracers(t *testing.T) {
	p := NewTracerProvider()
	live := p.Tracer("live")
	discardedScope := instrumentation.Scope{Name: "discarded"}
	discarded := weak.Make(p.Tracer(discardedScope.Name).(*tracer))

	// Weak pointers may take more than one GC cycle to clear.
	for range 5 {
		runtime.GC()
		if discarded.Value() == nil {
			break
		}
	}
	require.Nil(t, discarded.Value(), "discarded tracer is still reachable")
	require.Contains(t, p.tracers.entries, discardedScope)

	for i, misses := 0, p.tracers.missesUntilSweep; i < misses || p.tracers.remaining > 0; i++ {
		p.Tracer(fmt.Sprintf("sweep-%d", i))
	}
	require.NotContains(t, p.tracers.entries, discardedScope)
	require.Same(t, live, p.Tracer("live"))

	tr := p.Tracer(discardedScope.Name).(*tracer)
	require.Equal(t, discardedScope, tr.instrumentationScope)
	require.Same(t, tr, p.Tracer(discardedScope.Name))
}

func TestTracerCacheBoundsSweepAndRebuildWork(t *testing.T) {
	for _, peak := range []int{minTracerCacheSweepInterval + 1, 4*minTracerCacheSweepInterval + 1} {
		t.Run(fmt.Sprint(peak), func(t *testing.T) {
			cache := tracerCache{
				entries:          make(map[instrumentation.Scope]weak.Pointer[tracer]),
				scopes:           new(tracerScopeQueue),
				missesUntilSweep: 1,
				peakSize:         peak,
			}
			live := make([]*tracer, 3*tracerCacheSweepBatchSize)
			for i := range peak - len(live) {
				scope := instrumentation.Scope{Name: fmt.Sprintf("discarded-%d", i)}
				cache.entries[scope] = weak.Pointer[tracer]{}
				cache.scopes.push(scope)
			}
			for i := range live {
				scope := instrumentation.Scope{Name: fmt.Sprintf("live-%d", i)}
				live[i] = &tracer{instrumentationScope: scope}
				cache.entries[scope] = weak.Make(live[i])
				cache.scopes.push(scope)
			}

			cache.maintain()
			require.Len(t, cache.entries, peak-tracerCacheSweepBatchSize)
			for cache.remaining > 0 && cache.previousEntries == nil {
				cache.maintain()
			}

			if peak > 4*minTracerCacheSweepInterval {
				require.Len(t, cache.previousEntries, len(live))
				require.Empty(t, cache.entries)
				require.Same(t, live[0], cache.lookup(live[0].instrumentationScope).Value())

				last := len(live) - 1
				staleScope := live[last].instrumentationScope
				cache.previousEntries[staleScope] = weak.Pointer[tracer]{}
				live[last] = &tracer{instrumentationScope: staleScope}
				cache.store(staleScope, live[last])
				require.Len(t, cache.previousEntries, len(live)-tracerCacheSweepBatchSize)
				require.Len(t, cache.entries, tracerCacheSweepBatchSize)
				require.Same(t, live[last], cache.lookup(staleScope).Value())

				scope := instrumentation.Scope{Name: "during-rebuild"}
				added := &tracer{instrumentationScope: scope}
				cache.store(scope, added)
				require.Len(t, cache.previousEntries, len(live)-2*tracerCacheSweepBatchSize)
				require.Len(t, cache.entries, 2*tracerCacheSweepBatchSize+1)
				require.Same(t, added, cache.lookup(scope).Value())
				for cache.remaining > 0 {
					cache.maintain()
				}
				require.Same(t, added, cache.lookup(scope).Value())
				require.Len(t, cache.entries, len(live)+1)
			} else {
				require.Len(t, cache.entries, len(live))
			}
			require.Nil(t, cache.previousEntries)
			for _, liveTracer := range live {
				require.Same(t, liveTracer, cache.lookup(liveTracer.instrumentationScope).Value())
			}
		})
	}
}

func TestTracerCacheScopeQueueChurn(t *testing.T) {
	var cache tracerCache
	var live [256]*tracer
	var scopes [len(live)]instrumentation.Scope
	for i := range scopes {
		scopes[i] = instrumentation.Scope{Name: fmt.Sprintf("scope-%d", i)}
	}

	rng := rand.New(rand.NewPCG(1, 2))
	for i := range 5000 {
		index := rng.IntN(len(scopes))
		scope := scopes[index]
		if live[index] != nil && rng.IntN(4) == 0 {
			if _, ok := cache.entries[scope]; ok {
				cache.entries[scope] = weak.Pointer[tracer]{}
			} else {
				require.Contains(t, cache.previousEntries, scope)
				cache.previousEntries[scope] = weak.Pointer[tracer]{}
			}
			live[index] = nil
		}
		if live[index] == nil {
			live[index] = &tracer{instrumentationScope: scope}
			cache.store(scope, live[index])
		}
		require.Same(t, live[index], cache.lookup(scope).Value())

		// Transient scopes keep the sweep active while held tracers are replaced.
		transient := instrumentation.Scope{Name: fmt.Sprintf("transient-%d", i)}
		cache.store(transient, &tracer{instrumentationScope: transient})
		cache.entries[transient] = weak.Pointer[tracer]{}

		if i%100 != 0 {
			continue
		}
		keys := make(map[instrumentation.Scope]bool)
		for key := range cache.entries {
			keys[key] = true
		}
		for key := range cache.previousEntries {
			require.False(t, keys[key], "scope is present in both maps")
			keys[key] = true
		}
		if cache.scopes != nil {
			for block := cache.scopes.first; block != nil; block = block.next {
				start := 0
				if block == cache.scopes.first {
					start = cache.scopes.read
				}
				for _, queued := range block.scopes[start:block.count] {
					require.True(t, keys[queued], "queued scope has no map entry")
					delete(keys, queued)
				}
			}
			require.Empty(t, keys, "map entries are missing from the queue")
		}
		for index, held := range live {
			if held != nil {
				require.Same(t, held, cache.lookup(scopes[index]).Value())
			}
		}
	}
	runtime.KeepAlive(live)
}

func BenchmarkTracerProviderTracer(b *testing.B) {
	const batchSize = 4096
	var names [batchSize]string
	for i := range names {
		names[i] = fmt.Sprintf("tracer-%d", i)
	}

	p := NewTracerProvider()
	var tracers [batchSize]trace.Tracer
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		// Bound cache growth while measuring one Tracer call per iteration.
		if i == batchSize {
			runtime.KeepAlive(&tracers)
			clear(tracers[:])
			p = NewTracerProvider()
			i = 0
		}
		tracers[i] = p.Tracer(names[i])
		i++
	}
	runtime.KeepAlive(&tracers)
}

func BenchmarkTracerProviderCachedTracer(b *testing.B) {
	p := NewTracerProvider()
	tr := p.Tracer("scope")

	b.ReportAllocs()
	for b.Loop() {
		p.Tracer("scope")
	}
	runtime.KeepAlive(tr)
}

func BenchmarkTracerCacheSweepBatch(b *testing.B) {
	for _, size := range []int{4096, 32768} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			var cache tracerCache
			tracers := make([]*tracer, size)
			for i := range tracers {
				scope := instrumentation.Scope{Name: fmt.Sprintf("tracer-%d", i)}
				tracers[i] = &tracer{instrumentationScope: scope}
				cache.store(scope, tracers[i])
			}
			b.ReportAllocs()
			for b.Loop() {
				if cache.remaining == 0 {
					cache.missesUntilSweep = 1
				}
				cache.maintain()
			}
			runtime.KeepAlive(tracers)
		})
	}
}

func TestTracerProviderObservability(t *testing.T) {
	handler.Reset()
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	p := NewTracerProvider()

	tr := p.Tracer("test-tracer")
	require.IsType(t, &tracer{}, tr)

	assert.NotNil(t, p.inst, "observability should be enabled")

	// Verify errors are passed to the otel handler
	handlerErrs := handler.errs
	assert.Empty(t, handlerErrs, "No errors should occur during instrument creation")
}

func TestTracerProviderObservabilityReentrantLogging(t *testing.T) {
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	origMP := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(origMP) })
	otel.SetMeterProvider(sdkmetric.NewMeterProvider())

	p := NewTracerProvider()
	discarded := weak.Make(p.Tracer("discarded").(*tracer))
	live := p.Tracer("diagnostics")

	origLogger := global.GetLogger()
	t.Cleanup(func() { global.SetLogger(origLogger) })
	var logged bool
	global.SetLogger(funcr.New(func(_, msg string) {
		if strings.Contains(msg, "Tracer created") {
			require.Same(t, live, p.Tracer("diagnostics"))
			logged = true
		}
	}, funcr.Options{Verbosity: 4}))

	for range 5 {
		runtime.GC()
		if discarded.Value() == nil {
			break
		}
	}
	require.Nil(t, discarded.Value(), "discarded tracer is still reachable")

	p.Tracer("discarded")
	require.True(t, logged, "tracer creation should emit a diagnostic")
}

func TestTracerProviderMeterHandoffAfterGC(t *testing.T) {
	const childEnv = "OTEL_GO_TEST_METER_HANDOFF"
	if os.Getenv(childEnv) != "1" {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestTracerProviderMeterHandoffAfterGC$")
		cmd.Env = append(os.Environ(), childEnv+"=1")
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, string(output))
		return
	}

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	p := NewTracerProvider()
	discarded := weak.Make(p.Tracer("diagnostics").(*tracer))
	for range 5 {
		runtime.GC()
		if discarded.Value() == nil {
			break
		}
	}
	require.Nil(t, discarded.Value(), "diagnostics tracer is still reachable")

	var called bool
	global.SetLogger(funcr.New(func(_, msg string) {
		if strings.Contains(msg, "Meter created") {
			called = true
			p.Tracer("diagnostics")
		}
	}, funcr.Options{Verbosity: 4}))
	otel.SetMeterProvider(sdkmetric.NewMeterProvider())
	require.True(t, called, "meter handoff did not invoke the logger")
}

func TestTracerProviderObservabilityReentrantSameScope(t *testing.T) {
	for _, name := range []string{"FirstLookup", "AfterGC"} {
		t.Run(name, func(t *testing.T) {
			reader := sdkmetric.NewManualReader()
			origMP := otel.GetMeterProvider()
			t.Cleanup(func() { otel.SetMeterProvider(origMP) })
			otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
			t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

			const scope = "diagnostics"
			p := NewTracerProvider()
			if name == "AfterGC" {
				discarded := weak.Make(p.Tracer(scope).(*tracer))
				for range 5 {
					runtime.GC()
					if discarded.Value() == nil {
						break
					}
				}
				require.Nil(t, discarded.Value(), "diagnostics tracer is still reachable")
			}

			origLogger := global.GetLogger()
			t.Cleanup(func() { global.SetLogger(origLogger) })
			var called int
			var loggedTracer trace.Tracer
			var loggedSpan trace.Span
			global.SetLogger(funcr.New(func(_, msg string) {
				if strings.Contains(msg, "Tracer created") {
					called++
					require.Equal(t, 1, called, "same-scope lookup emitted a duplicate diagnostic")
					loggedTracer = p.Tracer(scope)
					_, loggedSpan = loggedTracer.Start(t.Context(), "diagnostic")
				}
			}, funcr.Options{Verbosity: 4}))

			tr := p.Tracer(scope)
			require.Equal(t, 1, called)
			require.Same(t, tr, loggedTracer)

			_, span := tr.Start(t.Context(), "after initialization")
			defer span.End()
			loggedSpan.End()

			// Both spans are recorded, including the one started by the logger.
			var data metricdata.ResourceMetrics
			require.NoError(t, reader.Collect(t.Context(), &data))
			var foundLive, foundStarted bool
			for _, scopeMetrics := range data.ScopeMetrics {
				for _, m := range scopeMetrics.Metrics {
					if m.Name == (otelconv.SDKSpanLive{}).Name() {
						foundLive = true
						points := m.Data.(metricdata.Sum[int64]).DataPoints
						require.Len(t, points, 1)
						require.Equal(t, int64(1), points[0].Value)
					}
					if m.Name == (otelconv.SDKSpanStarted{}).Name() {
						foundStarted = true
						points := m.Data.(metricdata.Sum[int64]).DataPoints
						require.Len(t, points, 1)
						require.Equal(t, int64(2), points[0].Value)
					}
				}
			}
			require.True(t, foundLive, "live span metric was not recorded")
			require.True(t, foundStarted, "started span metric was not recorded")
		})
	}
}

func TestTracerProviderObservabilityErrorsHandled(t *testing.T) {
	handler.Reset()

	orig := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(orig) })
	otel.SetMeterProvider(&errMeterProvider{err: assert.AnError})

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	p := NewTracerProvider()
	_ = p.Tracer("test-tracer")

	require.Len(t, handler.errs, 1)
	assert.ErrorIs(t, handler.errs[0], assert.AnError)
}

type errMeterProvider struct {
	metric.MeterProvider

	err error
}

func (mp *errMeterProvider) Meter(string, ...metric.MeterOption) metric.Meter {
	return &errMeter{err: mp.err}
}

type errMeter struct {
	metric.Meter

	err error
}

func (m *errMeter) Int64Counter(string, ...metric.Int64CounterOption) (metric.Int64Counter, error) {
	return nil, m.err
}

func (m *errMeter) Int64UpDownCounter(string, ...metric.Int64UpDownCounterOption) (metric.Int64UpDownCounter, error) {
	return nil, m.err
}

type testExperimentalOption struct {
	TracerProviderOption
}

func (testExperimentalOption) Experimental() {}

func TestExperimentalOptionSafe(t *testing.T) {
	var opt testExperimentalOption

	assert.NotPanics(t, func() { _ = NewTracerProvider(opt) })
}

// hookSpanProcessor blocks in the selected method until release is closed,
// after signaling via started, and counts the calls it receives.
type hookSpanProcessor struct {
	blockOn string
	started chan struct{}
	release chan struct{}

	startOnce sync.Once
	blocked   atomic.Int32
	onStarts  atomic.Int32
	onEnds    atomic.Int32
	flushes   atomic.Int32
	shutdowns atomic.Int32
}

func (p *hookSpanProcessor) maybeBlock(method string) {
	if p.blockOn != method {
		return
	}
	p.blocked.Add(1)
	p.startOnce.Do(func() { close(p.started) })
	<-p.release
}

func (p *hookSpanProcessor) OnStart(context.Context, ReadWriteSpan) {
	p.onStarts.Add(1)
	p.maybeBlock("OnStart")
}

func (p *hookSpanProcessor) OnEnd(ReadOnlySpan) {
	p.onEnds.Add(1)
	p.maybeBlock("OnEnd")
}

func (p *hookSpanProcessor) ForceFlush(context.Context) error {
	p.flushes.Add(1)
	p.maybeBlock("ForceFlush")
	return nil
}

func (p *hookSpanProcessor) Shutdown(context.Context) error {
	p.shutdowns.Add(1)
	p.maybeBlock("Shutdown")
	return nil
}

// TestStaleProcessorListSkipsUnregisteredProcessorConcurrentSafe verifies that a dispatch
// holding a processor list captured before a processor was unregistered does
// not invoke the removed processor once its admission is closed.
func TestStaleProcessorListSkipsUnregisteredProcessorConcurrentSafe(t *testing.T) {
	tests := []struct {
		name    string
		trigger func(t *testing.T, tp *TracerProvider)
		calls   func(sp *hookSpanProcessor) int32
	}{
		{
			name: "OnStart",
			trigger: func(t *testing.T, tp *TracerProvider) {
				_, span := tp.Tracer("t").Start(t.Context(), "s")
				span.End()
			},
			calls: func(sp *hookSpanProcessor) int32 { return sp.onStarts.Load() },
		},
		{
			name: "OnEnd",
			trigger: func(t *testing.T, tp *TracerProvider) {
				_, span := tp.Tracer("t").Start(t.Context(), "s")
				span.End()
			},
			calls: func(sp *hookSpanProcessor) int32 { return sp.onEnds.Load() },
		},
		{
			name: "ForceFlush",
			trigger: func(t *testing.T, tp *TracerProvider) {
				assert.NoError(t, tp.ForceFlush(t.Context()))
			},
			calls: func(sp *hookSpanProcessor) int32 { return sp.flushes.Load() },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tp := NewTracerProvider()
			a := &hookSpanProcessor{
				blockOn: tc.name,
				started: make(chan struct{}),
				release: make(chan struct{}),
			}
			b := &hookSpanProcessor{}
			tp.RegisterSpanProcessor(a)
			tp.RegisterSpanProcessor(b)

			done := make(chan struct{})
			go func() {
				defer close(done)
				tc.trigger(t, tp)
			}()
			<-a.started

			// The dispatch above is parked in a with a list that still
			// contains b.
			tp.UnregisterSpanProcessor(b)
			close(a.release)
			<-done

			assert.Zero(t, tc.calls(b), "removed processor must not receive %s from a captured list", tc.name)
		})
	}
}

// TestShutdownWaitsForAdmittedOperationsConcurrentSafe verifies that a successful provider
// Shutdown invokes no processor's Shutdown until every admitted operation
// has completed, and then shuts down all processors.
func TestShutdownWaitsForAdmittedOperationsConcurrentSafe(t *testing.T) {
	const inflight = 3
	triggers := map[string]func(t *testing.T, tp *TracerProvider){
		"OnStart": func(t *testing.T, tp *TracerProvider) {
			_, span := tp.Tracer("t").Start(t.Context(), "s")
			span.End()
		},
		"OnEnd": func(t *testing.T, tp *TracerProvider) {
			_, span := tp.Tracer("t").Start(t.Context(), "s")
			span.End()
		},
		"ForceFlush": func(t *testing.T, tp *TracerProvider) {
			assert.NoError(t, tp.ForceFlush(t.Context()))
		},
	}

	for name, trigger := range triggers {
		t.Run(name, func(t *testing.T) {
			tp := NewTracerProvider()
			idle := &hookSpanProcessor{}
			busy := &hookSpanProcessor{
				blockOn: name,
				started: make(chan struct{}),
				release: make(chan struct{}),
			}
			tp.RegisterSpanProcessor(idle)
			tp.RegisterSpanProcessor(busy)

			var wg sync.WaitGroup
			for range inflight {
				wg.Go(func() { trigger(t, tp) })
			}
			require.Eventually(t, func() bool {
				return busy.blocked.Load() == inflight
			}, 5*time.Second, time.Millisecond)

			shutdownErr := make(chan error, 1)
			go func() { shutdownErr <- tp.Shutdown(t.Context()) }()
			require.Eventually(t, tp.isShutdown.Load, 5*time.Second, time.Millisecond)

			select {
			case err := <-shutdownErr:
				t.Fatalf("Shutdown returned with operations in flight: %v", err)
			case <-time.After(50 * time.Millisecond):
			}
			assert.Zero(t, idle.shutdowns.Load(), "idle processor shut down before drain completed")
			assert.Zero(t, busy.shutdowns.Load(), "busy processor shut down before drain completed")

			close(busy.release)
			require.NoError(t, <-shutdownErr)
			wg.Wait()
			assert.Equal(t, int32(1), idle.shutdowns.Load())
			assert.Equal(t, int32(1), busy.shutdowns.Load())
		})
	}
}

// TestShutdownWaitsForConcurrentUnregisterConcurrentSafe verifies that Shutdown does not
// return while a processor removed by UnregisterSpanProcessor is still
// draining an in-flight operation.
func TestShutdownWaitsForConcurrentUnregisterConcurrentSafe(t *testing.T) {
	tp := NewTracerProvider()
	sp := &hookSpanProcessor{
		blockOn: "OnEnd",
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	tp.RegisterSpanProcessor(sp)

	_, span := tp.Tracer("t").Start(t.Context(), "s")
	endDone := make(chan struct{})
	go func() {
		defer close(endDone)
		span.End()
	}()
	<-sp.started

	unregisterDone := make(chan struct{})
	go func() {
		defer close(unregisterDone)
		tp.UnregisterSpanProcessor(sp)
	}()
	require.Eventually(t, func() bool {
		tp.mu.Lock()
		defer tp.mu.Unlock()
		return len(tp.unregistering) == 1
	}, 5*time.Second, time.Millisecond)

	shutdownErr := make(chan error, 1)
	go func() { shutdownErr <- tp.Shutdown(t.Context()) }()

	select {
	case err := <-shutdownErr:
		t.Fatalf("Shutdown returned while an unregistering processor was draining: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(sp.release)
	require.NoError(t, <-shutdownErr)
	<-endDone
	<-unregisterDone
	assert.Equal(t, int32(1), sp.shutdowns.Load())
}

// TestShutdownHonorsContextWhileUnregisterShutsDownProcessorConcurrentSafe verifies that
// Shutdown stops waiting on a concurrent UnregisterSpanProcessor when its
// context is done, even though that call is blocked in the processor's
// Shutdown.
func TestShutdownHonorsContextWhileUnregisterShutsDownProcessorConcurrentSafe(t *testing.T) {
	tp := NewTracerProvider()
	sp := &hookSpanProcessor{
		blockOn: "Shutdown",
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	tp.RegisterSpanProcessor(sp)

	unregisterDone := make(chan struct{})
	go func() {
		defer close(unregisterDone)
		tp.UnregisterSpanProcessor(sp)
	}()
	<-sp.started

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	assert.ErrorIs(t, tp.Shutdown(ctx), context.DeadlineExceeded)

	close(sp.release)
	<-unregisterDone
	assert.Equal(t, int32(1), sp.shutdowns.Load())
}

// TestShutdownContextCanceledWaitingForUnregisterConcurrentSafe verifies that no processor
// is shut down when ctx expires while waiting for a concurrent unregistration
// to finish draining.
func TestShutdownContextCanceledWaitingForUnregisterConcurrentSafe(t *testing.T) {
	tp := NewTracerProvider()
	other := &hookSpanProcessor{}
	busy := &hookSpanProcessor{
		blockOn: "OnEnd",
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	tp.RegisterSpanProcessor(other)
	tp.RegisterSpanProcessor(busy)

	_, span := tp.Tracer("t").Start(t.Context(), "s")
	endDone := make(chan struct{})
	go func() {
		defer close(endDone)
		span.End()
	}()
	<-busy.started

	unregisterDone := make(chan struct{})
	go func() {
		defer close(unregisterDone)
		tp.UnregisterSpanProcessor(busy)
	}()
	require.Eventually(t, func() bool {
		tp.mu.Lock()
		defer tp.mu.Unlock()
		return len(tp.unregistering) == 1
	}, 5*time.Second, time.Millisecond)

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	assert.ErrorIs(t, tp.Shutdown(ctx), context.DeadlineExceeded)
	assert.Zero(t, other.shutdowns.Load(), "processor shut down while a callback was still running")

	close(busy.release)
	<-endDone
	<-unregisterDone
}
