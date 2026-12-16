// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/sdk"
	"go.opentelemetry.io/otel/sdk/log/internal/x"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/otelconv"
)

type loggerInstrumentation struct {
	created metric.Int64Counter
}

const (
	loggerInstrumentationUninitialized uint32 = iota
	loggerInstrumentationInProgress
	loggerInstrumentationRetry
	loggerInstrumentationDone
)

func (p *LoggerProvider) initInstrumentation(state uint32) {
	if !p.instState.CompareAndSwap(state, loggerInstrumentationInProgress) {
		return
	}
	if state == loggerInstrumentationUninitialized && !x.Observability.Enabled() {
		p.instState.Store(loggerInstrumentationDone)
		return
	}
	if err := p.registerInstrumentation(); err != nil {
		// Error handlers may request a logger. Allow a retry only after the
		// handler returns.
		defer p.instState.Store(loggerInstrumentationRetry)
		otel.Handle(err)
	}
}

func (p *LoggerProvider) registerInstrumentation() error {
	m := otel.GetMeterProvider().Meter(
		"go.opentelemetry.io/otel/sdk/log",
		metric.WithInstrumentationVersion(sdk.Version()),
		metric.WithSchemaURL(semconv.SchemaURL),
	)

	created, err := otelconv.NewSDKLogCreated(m)
	if err != nil {
		return fmt.Errorf("failed to create log created metric: %w", err)
	}
	p.inst.Store(&loggerInstrumentation{created: created.Inst()})
	p.instState.Store(loggerInstrumentationDone)
	return nil
}

func (i *loggerInstrumentation) recordCreated(ctx context.Context) {
	if i != nil {
		i.created.Add(ctx, 1)
	}
}
