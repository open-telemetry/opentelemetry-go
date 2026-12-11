// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlploggrpc

import (
	"context"
	"sync/atomic"

	logpb "go.opentelemetry.io/proto/otlp/logs/v1"

	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc/internal/transform"
	"go.opentelemetry.io/otel/sdk/log"
)

type logClient interface {
	UploadLogs(ctx context.Context, rl []*logpb.ResourceLogs) error
	Shutdown(context.Context) error
}

// Exporter is an OpenTelemetry log exporter. It transports log data encoded as
// OTLP protobufs using gRPC.
// All Exporter values must be created with [New].
type Exporter struct {
	// clientSem is a one-slot semaphore that ensures synchronous access to the
	// client across all functionality. Unlike a mutex, Shutdown can stop
	// waiting for it when its context is done.
	clientSem chan struct{}
	client    logClient

	stopped atomic.Bool

	// stop is closed to abort an in-flight export when the context passed to
	// Shutdown is done before that export completes.
	stop chan struct{}
}

// This is a compile-time check that Exporter implements [log.Exporter].
var _ log.Exporter = (*Exporter)(nil)

// New returns a new [Exporter].
//
// Use the Exporter with a [log.BatchProcessor] or another processor that
// exports records asynchronously.
func New(_ context.Context, options ...Option) (*Exporter, error) {
	cfg := newConfig(options)
	c, err := newClient(cfg)
	if err != nil {
		return nil, err
	}
	return newExporter(c), nil
}

func newExporter(c logClient) *Exporter {
	var e Exporter
	e.clientSem = make(chan struct{}, 1)
	e.client = c
	e.stop = make(chan struct{})
	return &e
}

var transformResourceLogs = transform.ResourceLogs

// Export transforms and transmits log records to an OTLP receiver.
//
// This method returns [log.ErrExporterShutdown] if called after Shutdown.
// This method returns an error if the method is canceled by the passed context.
//
// This method is safe to call concurrently.
func (e *Exporter) Export(ctx context.Context, records []log.Record) error {
	if e.stopped.Load() {
		return log.ErrExporterShutdown
	}

	otlp := transformResourceLogs(records)
	if otlp == nil {
		return nil
	}

	e.clientSem <- struct{}{}
	defer func() { <-e.clientSem }()

	if e.stopped.Load() {
		return log.ErrExporterShutdown
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-e.stop:
			cancel()
		case <-ctx.Done():
		}
	}()

	return e.client.UploadLogs(ctx, otlp)
}

// Shutdown shuts down the Exporter. Calls to Export after Shutdown return
// [log.ErrExporterShutdown]. Calls to ForceFlush perform no operation.
//
// Calling Shutdown more than once is safe: subsequent calls do nothing and
// return nil.
//
// Shutdown waits for an in-flight Export to complete. If ctx is done first,
// that Export is canceled and the context error is returned once the Exporter
// has released its resources.
//
// This method is safe to call concurrently.
func (e *Exporter) Shutdown(ctx context.Context) error {
	if e.stopped.Swap(true) {
		return nil
	}

	// Try to acquire the semaphore before looking at ctx: if both are ready, a
	// single select picks at random and could cancel an export needlessly.
	select {
	case e.clientSem <- struct{}{}:
	default:
		// An export is in flight. Wait for it, but cancel it if ctx is done
		// first.
		select {
		case e.clientSem <- struct{}{}:
		case <-ctx.Done():
			// Only the first Shutdown call gets here, so stop is closed once.
			close(e.stop)
			// The client cannot be released until the canceled export returns
			// and gives up the semaphore.
			e.clientSem <- struct{}{}
		}
	}
	defer func() { <-e.clientSem }()

	err := e.client.Shutdown(ctx)
	e.client = newNoopClient()
	return err
}

// ForceFlush does nothing. The Exporter holds no state.
//
// This method is safe to call concurrently.
func (*Exporter) ForceFlush(context.Context) error {
	return nil
}
