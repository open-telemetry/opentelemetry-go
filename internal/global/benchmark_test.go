// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package global

import (
	"testing"

	"go.opentelemetry.io/otel/log/noop"
)

func BenchmarkLoggerProviderDelegatedLogger(b *testing.B) {
	p := new(loggerProvider)
	p.setDelegate(noop.NewLoggerProvider())
	b.ReportAllocs()
	for b.Loop() {
		_ = p.Logger("benchmark")
	}
}

func BenchmarkStartEndSpanNoSDK(b *testing.B) {
	// Compare with BenchmarkStartEndSpan() in
	// ../../sdk/trace/benchmark_test.go.
	ResetForTest(b)
	t := TracerProvider().Tracer("Benchmark StartEndSpan")
	ctx := b.Context()

	for b.Loop() {
		_, span := t.Start(ctx, "/foo")
		span.End()
	}
}
