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

func newLoggerInstrumentation() (*loggerInstrumentation, error) {
	if !x.Observability.Enabled() {
		return nil, nil
	}

	m := otel.GetMeterProvider().Meter(
		"go.opentelemetry.io/otel/sdk/log",
		metric.WithInstrumentationVersion(sdk.Version()),
		metric.WithSchemaURL(semconv.SchemaURL),
	)

	created, err := otelconv.NewSDKLogCreated(m)
	if err != nil {
		return nil, fmt.Errorf("failed to create log created metric: %w", err)
	}
	return &loggerInstrumentation{created: created.Inst()}, nil
}

func (i *loggerInstrumentation) recordCreated(ctx context.Context) {
	i.created.Add(ctx, 1)
}
