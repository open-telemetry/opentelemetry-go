// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otel_test

import (
	"context"
	"log"
	"log/slog"
	"os"

	"github.com/go-logr/logr"
	"github.com/go-logr/stdr"

	"go.opentelemetry.io/otel"
)

func ExampleSetLogger() {
	logger := stdr.New(log.New(os.Stdout, "", log.LstdFlags|log.Lshortfile))
	otel.SetLogger(logger)
}

func ExampleSetLogger_slog() {
	// With a WARN threshold, OpenTelemetry warnings are emitted as WARN and
	// OpenTelemetry info and debug messages are filtered out.
	handler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelWarn,
	})
	otel.SetLogger(logr.FromSlogHandler(otelLevelHandler{next: handler}))
}

// otelLevelHandler maps the levels used by the OpenTelemetry internal logger to
// their corresponding slog levels. It should only be used for the handler
// passed to [otel.SetLogger], because slog already uses negative levels for
// DEBUG.
type otelLevelHandler struct {
	next slog.Handler
}

func otelSlogLevel(level slog.Level) slog.Level {
	switch level {
	case -1:
		return slog.LevelWarn
	case -4:
		return slog.LevelInfo
	case -8:
		return slog.LevelDebug
	default:
		return level
	}
}

func (h otelLevelHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, otelSlogLevel(level))
}

func (h otelLevelHandler) Handle(ctx context.Context, record slog.Record) error {
	record.Level = otelSlogLevel(record.Level)
	return h.next.Handle(ctx, record)
}

func (h otelLevelHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return otelLevelHandler{next: h.next.WithAttrs(attrs)}
}

func (h otelLevelHandler) WithGroup(name string) slog.Handler {
	return otelLevelHandler{next: h.next.WithGroup(name)}
}
