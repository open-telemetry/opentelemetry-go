// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otel

import (
	"github.com/go-logr/logr"

	"go.opentelemetry.io/otel/internal/global"
)

// SetLogger configures the logger used internally to opentelemetry.
//
// The internal logger uses the following verbosity levels:
//   - V(1): Warn messages.
//   - V(4): Info messages.
//   - V(8): Debug messages.
//
// [logr.FromSlogHandler] adapts a log/slog handler to a [logr.Logger]. It maps
// the levels above to slog.Level(-1), slog.Level(-4), and slog.Level(-8),
// respectively. These are all below slog.LevelInfo, so a slog handler using the
// default level discards all Warn, Info, and Debug messages.
//
// To preserve the intended severity, wrap the handler passed to
// [logr.FromSlogHandler] so those levels are mapped to slog.LevelWarn,
// slog.LevelInfo, and slog.LevelDebug. See the SetLogger example. Only use the
// wrapper for this handler; it would remap ordinary slog records.
//
// Lowering the handler level to slog.Level(-8) instead also shows all messages,
// but OpenTelemetry warnings are emitted at slog.Level(-1), which slog renders
// as DEBUG+3. A handler or routing rule that sends slog.LevelWarn and above
// elsewhere will not receive them.
func SetLogger(logger logr.Logger) {
	global.SetLogger(logger)
}
