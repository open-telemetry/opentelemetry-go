// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package global

import (
	"testing"

	lognoop "go.opentelemetry.io/otel/log/noop"
	meternoop "go.opentelemetry.io/otel/metric/noop"
)

func BenchmarkLoggerProviderDelegatedLogger(b *testing.B) {
	p := new(loggerProvider)
	p.setDelegate(lognoop.NewLoggerProvider())
	b.ReportAllocs()
	for b.Loop() {
		p.Logger("benchmark")
	}
}

func BenchmarkMeterProviderDelegatedMeter(b *testing.B) {
	provider := new(meterProvider)
	provider.setDelegate(meternoop.NewMeterProvider())
	b.ReportAllocs()
	for b.Loop() {
		provider.Meter("benchmark")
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
