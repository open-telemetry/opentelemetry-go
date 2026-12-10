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
	loggerInstrumentationPending uint32 = iota
	loggerInstrumentationRetry
	loggerInstrumentationDone
)

func (p *LoggerProvider) initInstrumentation(state uint32) {
	var err error
	switch state {
	case loggerInstrumentationPending:
		p.instOnce.Do(func() {
			if x.Observability.Enabled() {
				err = p.registerInstrumentation()
			} else {
				p.instState.Store(loggerInstrumentationDone)
			}
		})
	case loggerInstrumentationRetry:
		// Concurrent and reentrant callers can use their loggers during a
		// retry. The initial attempt's Once has already completed.
		if p.instState.CompareAndSwap(loggerInstrumentationRetry, loggerInstrumentationPending) {
			err = p.registerInstrumentation()
		}
	}
	if err != nil {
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
