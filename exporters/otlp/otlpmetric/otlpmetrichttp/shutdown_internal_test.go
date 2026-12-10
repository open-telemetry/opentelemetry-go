// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlpmetrichttp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestExporterExportAfterShutdownReportsShutdown(t *testing.T) {
	exp, err := New(t.Context(), WithEndpoint("127.0.0.1:0"), WithInsecure())
	require.NoError(t, err)
	require.NoError(t, exp.Shutdown(t.Context()))

	// Shutdown cancels its internal context; that must not mask the
	// shutdown error reported to callers.
	for range 200 {
		err := exp.Export(t.Context(), &metricdata.ResourceMetrics{})
		require.ErrorIs(t, err, errShutdown)
		require.NotErrorIs(t, err, context.Canceled)
	}
}

func TestExporterShutdownAfterShutdown(t *testing.T) {
	exp, err := New(t.Context(), WithEndpoint("127.0.0.1:0"), WithInsecure())
	require.NoError(t, err)
	require.NoError(t, exp.Shutdown(t.Context()))

	// A completed shutdown is reported regardless of the caller's context.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, exp.Shutdown(ctx), errShutdown)
	require.ErrorIs(t, exp.Shutdown(t.Context()), errShutdown)
}

func TestExporterConcurrentShutdownHonorsContext(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var startedOnce, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	url := startBlockingServer(t, &startedOnce, started, release)
	// Registered after the server so it runs first: the server cannot close
	// while a handler is still waiting on release.
	t.Cleanup(unblock)

	exp, err := New(
		t.Context(),
		WithEndpointURL(url),
		WithTimeout(time.Minute),
		WithRetry(RetryConfig{Enabled: false}),
	)
	require.NoError(t, err)

	go func() { _ = exp.Export(t.Context(), &metricdata.ResourceMetrics{}) }()
	<-started

	// The first Shutdown waits for the in-flight export.
	firstErr := make(chan error, 1)
	go func() { firstErr <- exp.Shutdown(t.Context()) }()
	require.Eventually(t, func() bool { return exp.shutdownStarted.Load() }, 5*time.Second, time.Millisecond)

	// A concurrent Shutdown must return when its own context is done.
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	secondErr := make(chan error, 1)
	go func() { secondErr <- exp.Shutdown(ctx) }()
	select {
	case err := <-secondErr:
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(5 * time.Second):
		t.Fatal("concurrent Shutdown blocked after its context was done")
	}

	// The first Shutdown was not affected by the second caller's context.
	select {
	case err := <-firstErr:
		t.Fatalf("first Shutdown returned before the export completed: %v", err)
	default:
	}
	unblock()
	assert.NoError(t, <-firstErr)
}

// Shutdown with a done context and no export in flight must take the free
// semaphore instead of closing stop. With a single select it chose at random.
func TestExporterShutdownIdleKeepsStopOpen(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for range 100 {
		exp, err := New(t.Context(), WithEndpoint("127.0.0.1:0"), WithInsecure())
		require.NoError(t, err)
		_ = exp.Shutdown(ctx)
		select {
		case <-exp.stop:
			t.Fatal("Shutdown closed stop with no export in flight")
		default:
		}
	}
}

func TestExporterQueuedExportAfterShutdownTimeout(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var startedOnce, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	url := startBlockingServer(t, &startedOnce, started, release)
	t.Cleanup(unblock)

	exp, err := New(
		t.Context(),
		WithEndpointURL(url),
		WithTimeout(time.Minute),
		WithRetry(RetryConfig{Enabled: false}),
	)
	require.NoError(t, err)

	rm := &metricdata.ResourceMetrics{}
	go func() { _ = exp.Export(t.Context(), rm) }()
	<-started

	// Queue a second Export behind the blocked one.
	queued := make(chan error, 1)
	go func() { queued <- exp.Export(t.Context(), rm) }()
	time.Sleep(100 * time.Millisecond)

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, exp.Shutdown(ctx), context.DeadlineExceeded)

	// Shutdown canceled the blocked export; the queued one must report the
	// shutdown, not the cancellation Shutdown used to stop its predecessor.
	select {
	case err := <-queued:
		require.ErrorIs(t, err, errShutdown)
		require.NotErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("queued Export did not return")
	}
}

// startBlockingServer returns the URL of an HTTP server that accepts requests
// and does not respond until release is closed.
func startBlockingServer(t *testing.T, once *sync.Once, started, release chan struct{}) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		once.Do(func() { close(started) })
		<-release
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/v1/metrics"
}
