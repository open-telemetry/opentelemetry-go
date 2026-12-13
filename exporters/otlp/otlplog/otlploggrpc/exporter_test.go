// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlploggrpc

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc/internal"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	collogpb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	logpb "go.opentelemetry.io/proto/otlp/logs/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"

	"go.opentelemetry.io/otel/attribute"
	sdklog "go.opentelemetry.io/otel/sdk/log"
)

var records []sdklog.Record

func init() {
	var r sdklog.Record
	r.SetTimestamp(ts)
	r.SetBody(attribute.StringValue("A"))
	records = append(records, r)

	r.SetBody(attribute.StringValue("B"))
	records = append(records, r)
}

type mockClient struct {
	err error

	uploads int
}

func (m *mockClient) UploadLogs(context.Context, []*logpb.ResourceLogs) error {
	m.uploads++
	return m.err
}

func (m *mockClient) Shutdown(context.Context) error {
	return m.err
}

func TestExporterExport(t *testing.T) {
	errClient := errors.New("client")

	testCases := []struct {
		name string
		logs []sdklog.Record
		err  error

		wantLogs []sdklog.Record
		wantErr  error
	}{
		{
			name:     "NoError",
			logs:     make([]sdklog.Record, 2),
			wantLogs: make([]sdklog.Record, 2),
		},
		{
			name:    "Error",
			logs:    make([]sdklog.Record, 2),
			err:     errClient,
			wantErr: errClient,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			orig := transformResourceLogs
			var got []sdklog.Record
			transformResourceLogs = func(r []sdklog.Record) []*logpb.ResourceLogs {
				got = r
				return make([]*logpb.ResourceLogs, len(r))
			}
			t.Cleanup(func() { transformResourceLogs = orig })

			mockCli := mockClient{err: tc.err}

			e := newExporter(&mockCli)

			err := e.Export(t.Context(), tc.logs)
			assert.Equal(t, tc.wantErr, err)
			assert.Equal(t, tc.logs, got)
			assert.Equal(t, 1, mockCli.uploads)
		})
	}
}

func TestExporterShutdown(t *testing.T) {
	ctx := t.Context()
	e, err := New(ctx)
	require.NoError(t, err, "New")
	assert.NoError(t, e.Shutdown(ctx), "Shutdown Exporter")

	r := make([]sdklog.Record, 1)
	assert.ErrorIs(t, e.Export(ctx, r), sdklog.ErrExporterShutdown, "Export on Shutdown Exporter")
	assert.NoError(t, e.ForceFlush(ctx), "ForceFlush on Shutdown Exporter")
	assert.NoError(t, e.Shutdown(ctx), "Shutdown on Shutdown Exporter")
}

func TestExporterExportConcurrentShutdown(t *testing.T) {
	orig := transformResourceLogs
	started := make(chan struct{})
	resume := make(chan struct{})
	transformResourceLogs = func([]sdklog.Record) []*logpb.ResourceLogs {
		close(started)
		<-resume
		return make([]*logpb.ResourceLogs, 1)
	}
	t.Cleanup(func() { transformResourceLogs = orig })

	c := &mockClient{}
	e := newExporter(c)
	ctx := t.Context()
	errCh := make(chan error, 1)
	go func() {
		errCh <- e.Export(ctx, make([]sdklog.Record, 1))
	}()

	<-started
	assert.NoError(t, e.Shutdown(ctx), "Shutdown Exporter")
	close(resume)

	assert.ErrorIs(t, <-errCh, sdklog.ErrExporterShutdown)
	assert.Zero(t, c.uploads, "client UploadLogs calls")
}

// Shutdown with a done context and no export in flight must take the free
// semaphore instead of closing stop. With a single select it chose at random.
func TestExporterShutdownIdleKeepsStopOpen(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for range 100 {
		e := newExporter(&mockClient{})
		_ = e.Shutdown(ctx)
		select {
		case <-e.stop:
			t.Fatal("Shutdown closed stop with no export in flight")
		default:
		}
	}
}

func TestExporterShutdownCancelsInFlightExport(t *testing.T) {
	testCases := []struct {
		name     string
		injected bool          // Use a caller-owned connection via WithGRPCConn.
		timeout  time.Duration // Shutdown context deadline, or 0 to cancel it manually.
		want     error
	}{
		{name: "DeadlineExceeded/OwnedConnection", timeout: 10 * time.Millisecond, want: context.DeadlineExceeded},
		{
			name:     "DeadlineExceeded/InjectedConnection",
			injected: true,
			timeout:  10 * time.Millisecond,
			want:     context.DeadlineExceeded,
		},
		{name: "Canceled/OwnedConnection", want: context.Canceled},
		{name: "Canceled/InjectedConnection", injected: true, want: context.Canceled},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// The collector does not respond until released.
			started := make(chan struct{})
			release := make(chan struct{})
			var startedOnce, releaseOnce sync.Once
			unblock := func() { releaseOnce.Do(func() { close(release) }) }
			coll, err := newGRPCCollector(t.Context(), "", nil, grpc.UnaryInterceptor(
				func(ctx context.Context, _ any, _ *grpc.UnaryServerInfo, _ grpc.UnaryHandler) (any, error) {
					startedOnce.Do(func() { close(started) })
					select {
					case <-release:
					case <-ctx.Done():
					}
					return &collogpb.ExportLogsServiceResponse{}, nil
				},
			))
			require.NoError(t, err)
			t.Cleanup(coll.srv.Stop)
			t.Cleanup(unblock)

			endpoint := coll.listener.Addr().String()
			// No export timeout: only Shutdown can end the export.
			opts := []Option{WithEndpoint(endpoint), WithInsecure(), WithTimeout(0)}
			var conn *grpc.ClientConn
			if tc.injected {
				conn, err = grpc.NewClient(endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
				require.NoError(t, err)
				t.Cleanup(func() { assert.NoError(t, conn.Close()) })
				opts = append(opts, WithGRPCConn(conn))
			}
			e, err := New(t.Context(), opts...)
			require.NoError(t, err)

			exportErr := make(chan error, 1)
			go func() { exportErr <- e.Export(t.Context(), records) }()
			<-started

			// Shutdown replaces the client, so save its connection first.
			c, ok := e.client.(*client)
			require.True(t, ok)
			clientConn := c.conn

			// The blocked export holds the client, so Shutdown can only
			// return by taking the cancellation path.
			ctx, cancel := context.WithCancel(t.Context())
			if tc.timeout > 0 {
				ctx, cancel = context.WithTimeout(t.Context(), tc.timeout)
			}
			defer cancel()
			shutdownErr := make(chan error, 1)
			go func() { shutdownErr <- e.Shutdown(ctx) }()
			if tc.timeout == 0 {
				cancel()
			}

			select {
			case err := <-shutdownErr:
				assert.ErrorIs(t, err, tc.want)
			case <-time.After(5 * time.Second):
				t.Fatal("Shutdown blocked after its context was done")
			}
			assert.Error(t, <-exportErr, "in-flight Export")

			if tc.injected {
				unblock()
				_, err := collogpb.NewLogsServiceClient(conn).
					Export(t.Context(), &collogpb.ExportLogsServiceRequest{})
				assert.NoError(t, err, "injected connection remains usable")
			} else {
				assert.Equal(t, connectivity.Shutdown, clientConn.GetState(), "owned connection is closed")
			}
		})
	}
}

func TestExporterShutdownWaitsForInFlightExport(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var startedOnce, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	coll, err := newGRPCCollector(t.Context(), "", nil, grpc.UnaryInterceptor(
		func(ctx context.Context, _ any, _ *grpc.UnaryServerInfo, _ grpc.UnaryHandler) (any, error) {
			startedOnce.Do(func() { close(started) })
			select {
			case <-release:
				return &collogpb.ExportLogsServiceResponse{}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	))
	require.NoError(t, err)
	t.Cleanup(coll.srv.Stop)
	t.Cleanup(unblock)

	e, err := New(t.Context(), WithEndpoint(coll.listener.Addr().String()), WithInsecure(), WithTimeout(time.Minute))
	require.NoError(t, err)

	exportErr := make(chan error, 1)
	go func() { exportErr <- e.Export(t.Context(), records) }()
	<-started

	// The Shutdown context stays live, so the export must not be canceled.
	shutdownErr := make(chan error, 1)
	go func() { shutdownErr <- e.Shutdown(t.Context()) }()

	select {
	case err := <-shutdownErr:
		t.Fatalf("Shutdown returned before the in-flight export completed: %v", err)
	case err := <-exportErr:
		t.Fatalf("in-flight export ended before the server responded: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	unblock()
	assert.NoError(t, <-exportErr, "in-flight Export")
	assert.NoError(t, <-shutdownErr, "Shutdown")
}

func TestExporterForceFlush(t *testing.T) {
	ctx := t.Context()
	e, err := New(ctx)
	require.NoError(t, err, "New")

	assert.NoError(t, e.ForceFlush(ctx), "ForceFlush")
}

func TestExporterConcurrentSafe(t *testing.T) {
	e := newExporter(&mockClient{})

	const goroutines = 10

	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(t.Context())
	var runs atomic.Uint64
	for range goroutines {
		wg.Go(func() {
			r := make([]sdklog.Record, 1)
			for {
				select {
				case <-ctx.Done():
					return
				default:
					_ = e.Export(ctx, r)
					_ = e.ForceFlush(ctx)
					runs.Add(1)
				}
			}
		})
	}

	for runs.Load() == 0 {
		runtime.Gosched()
	}

	_ = e.Shutdown(ctx)
	cancel()
	wg.Wait()
}

// TestExporter runs an integration test against the real OTLP collector.
func TestExporter(t *testing.T) {
	t.Run("ExporterHonorsContextErrors", func(t *testing.T) {
		t.Run("Export", testCtxErrs(func() func(context.Context) error {
			c, _ := clientFactory(t, nil)
			e := newExporter(c)
			return func(ctx context.Context) error {
				return e.Export(ctx, []sdklog.Record{{}})
			}
		}))

		t.Run("Shutdown", testCtxErrs(func() func(context.Context) error {
			c, _ := clientFactory(t, nil)
			e := newExporter(c)
			return e.Shutdown
		}))
	})

	t.Run("Export", func(t *testing.T) {
		ctx := t.Context()
		c, coll := clientFactory(t, nil)
		e := newExporter(c)

		require.NoError(t, e.Export(ctx, records))
		require.NoError(t, e.Shutdown(ctx))
		got := coll.Collect().Dump()
		require.Len(t, got, 1, "upload of one ResourceLogs")
		require.Len(t, got[0].ScopeLogs, 1, "upload of one ScopeLogs")
		require.Len(t, got[0].ScopeLogs[0].LogRecords, 2, "upload of two ScopeLogs")

		// Check body
		assert.Equal(t, "A", got[0].ScopeLogs[0].LogRecords[0].Body.GetStringValue())
		assert.Equal(t, "B", got[0].ScopeLogs[0].LogRecords[1].Body.GetStringValue())
	})

	t.Run("PartialSuccess", func(t *testing.T) {
		const n, msg = 2, "bad data"
		rCh := make(chan exportResult, 3)
		rCh <- exportResult{
			Response: &collogpb.ExportLogsServiceResponse{
				PartialSuccess: &collogpb.ExportLogsPartialSuccess{
					RejectedLogRecords: n,
					ErrorMessage:       msg,
				},
			},
		}
		rCh <- exportResult{
			Response: &collogpb.ExportLogsServiceResponse{
				PartialSuccess: &collogpb.ExportLogsPartialSuccess{
					// Should not be logged.
					RejectedLogRecords: 0,
					ErrorMessage:       "",
				},
			},
		}
		rCh <- exportResult{
			Response: &collogpb.ExportLogsServiceResponse{},
		}

		ctx := t.Context()
		c, _ := clientFactory(t, rCh)
		e := newExporter(c)

		assert.ErrorIs(t, e.Export(ctx, records), internal.PartialSuccess{})
		assert.NoError(t, e.Export(ctx, records))
		assert.NoError(t, e.Export(ctx, records))
	})
}
