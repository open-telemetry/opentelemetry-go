// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package autosdk

import (
	"context"
	"math"
	"reflect"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"weak"

	"github.com/stretchr/testify/assert"

	"go.opentelemetry.io/otel/internal/autosdk/internal/telemetry"
	"go.opentelemetry.io/otel/trace"
)

const tName = "tracer.name"

func TestSpanKindTransform(t *testing.T) {
	tests := map[trace.SpanKind]telemetry.SpanKind{
		trace.SpanKind(-1):          telemetry.SpanKind(0),
		trace.SpanKindUnspecified:   telemetry.SpanKind(0),
		trace.SpanKind(math.MaxInt): telemetry.SpanKind(0),

		trace.SpanKindInternal: telemetry.SpanKindInternal,
		trace.SpanKindServer:   telemetry.SpanKindServer,
		trace.SpanKindClient:   telemetry.SpanKindClient,
		trace.SpanKindProducer: telemetry.SpanKindProducer,
		trace.SpanKindConsumer: telemetry.SpanKindConsumer,
	}

	for in, want := range tests {
		assert.Equal(t, want, spanKind(in), in.String())
	}
}

func TestTracerStartPropagatesOrigCtx(t *testing.T) {
	t.Parallel()

	type ctxKey struct{}
	var key ctxKey
	val := "value"

	ctx := context.WithValue(t.Context(), key, val)
	ctx, _ = TracerProvider().Tracer(tName).Start(ctx, "span.name")

	assert.Equal(t, val, ctx.Value(key))
}

func TestTracerStartReturnsNonNilSpan(t *testing.T) {
	t.Parallel()

	tr := TracerProvider().Tracer(tName)
	_, s := tr.Start(t.Context(), "span.name")
	assert.NotNil(t, s)
}

func TestTracerStartAddsSpanToCtx(t *testing.T) {
	t.Parallel()

	tr := TracerProvider().Tracer(tName)
	ctx, s := tr.Start(t.Context(), "span.name")

	assert.Same(t, s, trace.SpanFromContext(ctx))
}

func TestTracerStartSiblingsHookCtx(t *testing.T) {
	originalStart := start
	t.Cleanup(func() { start = originalStart })

	hookCtxs := map[trace.Span]context.Context{}
	start = func(ctx context.Context, s *span, _ *trace.SpanContext, _ *bool, _ *trace.SpanContext) {
		hookCtxs[s] = ctx
	}

	tr := TracerProvider().Tracer(tName)
	ctx, parent := tr.Start(t.Context(), "parent")
	_, a := tr.Start(ctx, "a")
	_, b := tr.Start(ctx, "b")

	assert.Same(t, parent, trace.SpanFromContext(hookCtxs[parent]))
	assert.Same(t, a, trace.SpanFromContext(hookCtxs[a]))
	assert.Same(t, b, trace.SpanFromContext(hookCtxs[b]))
}

func TestTracerStartSpanRetainsHookCtx(t *testing.T) {
	originalStart := start
	t.Cleanup(func() { start = originalStart })

	var weakHookCtx weak.Pointer[byte]
	start = func(ctx context.Context, _ *span, _ *trace.SpanContext, _ *bool, _ *trace.SpanContext) {
		ctxAddr := (*byte)(reflect.ValueOf(ctx).UnsafePointer())
		weakHookCtx = weak.Make(ctxAddr)
	}

	tr := TracerProvider().Tracer(tName)
	_, s := tr.Start(t.Context(), "span")
	runtime.GC()
	assert.NotNil(t, weakHookCtx.Value(), "hook context collected while span is alive")
	runtime.KeepAlive(s)
}

func TestTracerConcurrentSafe(t *testing.T) {
	t.Parallel()

	const goroutines = 10

	ctx := t.Context()
	run := func(tracer trace.Tracer) <-chan struct{} {
		done := make(chan struct{})

		go func(tr trace.Tracer) {
			defer close(done)

			var wg sync.WaitGroup
			for i := range goroutines {
				wg.Add(1)
				go func(name string) {
					defer wg.Done()
					_, _ = tr.Start(ctx, name)
				}("span" + strconv.Itoa(i))
			}

			wg.Wait()
		}(tracer)

		return done
	}

	assert.NotPanics(t, func() {
		tp := TracerProvider()
		done0, done1 := run(tp.Tracer("t0")), run(tp.Tracer("t1"))

		<-done0
		<-done1
	})
}

func BenchmarkTracerStart(b *testing.B) {
	tr := TracerProvider().Tracer(tName)

	b.Run("Recording", func(b *testing.B) {
		ctx := b.Context()
		b.ReportAllocs()
		for b.Loop() {
			_, _ = tr.Start(ctx, "span.name")
		}
	})

	b.Run("Dropped", func(b *testing.B) {
		originalStart := start
		b.Cleanup(func() { start = originalStart })
		start = func(_ context.Context, _ *span, _ *trace.SpanContext, sampled *bool, _ *trace.SpanContext) {
			*sampled = false
		}

		ctx := b.Context()
		b.ReportAllocs()
		for b.Loop() {
			_, _ = tr.Start(ctx, "span.name")
		}
	})
}
