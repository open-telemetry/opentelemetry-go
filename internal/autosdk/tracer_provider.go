// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package autosdk

import (
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// TracerProvider returns an auto-instrumentable [trace.TracerProvider].
//
// If a compatible auto-instrumentation agent attaches to the process, it
// processes the telemetry produced by the returned TracerProvider. Without an
// attached agent, the TracerProvider does not export trace telemetry.
func TracerProvider() trace.TracerProvider { return tracerProviderInstance }

var tracerProviderInstance = new(tracerProvider)

type tracerProvider struct{ noop.TracerProvider }

var _ trace.TracerProvider = tracerProvider{}

func (tracerProvider) Tracer(name string, opts ...trace.TracerOption) trace.Tracer {
	cfg := trace.NewTracerConfig(opts...)
	return tracer{
		name:      name,
		version:   cfg.InstrumentationVersion(),
		schemaURL: cfg.SchemaURL(),
	}
}
