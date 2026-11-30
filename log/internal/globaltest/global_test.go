// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package globaltest_test

import (
	"testing"

	"go.opentelemetry.io/otel"
	// nolint:staticcheck // Exercise the deprecated compatibility package.
	"go.opentelemetry.io/otel/log/global"
)

// Keep the published compatibility module in the Logs API module graph.
func TestGlobalLoggerProviderCompatibility(t *testing.T) {
	// nolint:staticcheck // Verify the deprecated API forwards to otel.
	if got, want := global.GetLoggerProvider(), otel.GetLoggerProvider(); got != want {
		t.Fatalf("global.GetLoggerProvider() = %v, want %v", got, want)
	}
}
