// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlpmetricgrpc

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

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
		WithEndpoint(url),
		WithInsecure(),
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

func TestExporterQueuedExportAfterShutdownTimeout(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var startedOnce, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	url := startBlockingServer(t, &startedOnce, started, release)
	t.Cleanup(unblock)

	exp, err := New(
		t.Context(),
		WithEndpoint(url),
		WithInsecure(),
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

// startBlockingServer returns the address of a gRPC server that accepts
// requests and does not respond until release is closed.
func startBlockingServer(t *testing.T, once *sync.Once, started, release chan struct{}) string {
	t.Helper()
	lis, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := grpc.NewServer(grpc.UnknownServiceHandler(func(_ any, s grpc.ServerStream) error {
		once.Do(func() { close(started) })
		select {
		case <-release:
		case <-s.Context().Done():
		}
		return nil
	}))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return lis.Addr().String()
}
