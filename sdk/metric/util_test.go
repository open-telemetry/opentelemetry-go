// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/internal/global"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
)

var (
	initMeterProviderOnce sync.Once
	initErrorHandlerOnce  sync.Once
)

// setMeterProvider overrides the global MeterProvider for the duration of t.
func setMeterProvider(t testing.TB, mp metric.MeterProvider) {
	t.Helper()
	orig := otel.GetMeterProvider()
	initMeterProviderOnce.Do(func() {
		// Bind the initial delegating MeterProvider to a stateless no-op so
		// restoring orig does not leave it delegating to a test-scoped mp.
		otel.SetMeterProvider(noop.NewMeterProvider())
	})
	otel.SetMeterProvider(mp)
	t.Cleanup(func() { otel.SetMeterProvider(orig) })
}

// setErrorHandler overrides the global ErrorHandler for the duration of t.
func setErrorHandler(t testing.TB, eh otel.ErrorHandler) {
	t.Helper()
	orig := otel.GetErrorHandler()
	initErrorHandlerOnce.Do(func() {
		// Bind the initial ErrDelegator to a stateless logger so restoring orig
		// does not leave it delegating to a test-scoped ErrorHandler.
		otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
			log.Print(err)
		}))
	})
	otel.SetErrorHandler(eh)
	t.Cleanup(func() { otel.SetErrorHandler(orig) })
}

// setLogger overrides the global Logger for the duration of t.
func setLogger(t testing.TB, l logr.Logger) {
	t.Helper()
	orig := global.GetLogger()
	global.SetLogger(l)
	t.Cleanup(func() { global.SetLogger(orig) })
}

// runInSubprocess re-executes t in a fresh subprocess when env is not "1",
// giving tests that exercise one-time global delegation an isolated process.
// It returns true in the parent process after the subprocess succeeds and
// false inside the subprocess.
func runInSubprocess(t *testing.T, env string) bool {
	t.Helper()
	if os.Getenv(env) == "1" {
		return false
	}

	parts := strings.Split(t.Name(), "/")
	for i, part := range parts {
		parts[i] = "^" + regexp.QuoteMeta(part) + "$"
	}

	args := []string{"-test.run=" + strings.Join(parts, "/")}
	if testing.Short() {
		args = append(args, "-test.short")
	}
	if deadline, ok := t.Deadline(); ok {
		remaining := max(time.Until(deadline), time.Nanosecond)
		args = append(args, "-test.timeout="+remaining.String())
	}

	cmd := exec.CommandContext(t.Context(), os.Args[0], args...)
	cmd.Env = append(os.Environ(), env+"=1")

	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "subprocess output:\n%s", output)
	return true
}
