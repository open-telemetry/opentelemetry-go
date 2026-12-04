// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlpmetricgrpc_test

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"

	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

var shutdownContextCases = []struct {
	name string
	ctx  func(context.Context) (context.Context, context.CancelFunc)
	want error
}{
	{
		name: "DeadlineExceeded",
		ctx: func(parent context.Context) (context.Context, context.CancelFunc) {
			return context.WithTimeout(parent, 10*time.Millisecond)
		},
		want: context.DeadlineExceeded,
	},
	{
		name: "Canceled",
		ctx: func(parent context.Context) (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(parent)
			cancel()
			return ctx, cancel
		},
		want: context.Canceled,
	},
}

func TestExporterShutdownCancelsInFlightExport(t *testing.T) {
	for _, tc := range shutdownContextCases {
		for _, injected := range []bool{false, true} {
			name := tc.name + "/OwnedConnection"
			if injected {
				name = tc.name + "/InjectedConnection"
			}
			t.Run(name, func(t *testing.T) {
				// The server does not respond to the export.
				started := make(chan struct{})
				var startedOnce sync.Once
				lis, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
				require.NoError(t, err)
				srv := grpc.NewServer(grpc.UnknownServiceHandler(func(_ any, s grpc.ServerStream) error {
					startedOnce.Do(func() { close(started) })
					<-s.Context().Done()
					return nil
				}))
				go func() { _ = srv.Serve(lis) }()
				t.Cleanup(srv.Stop)

				opts := []otlpmetricgrpc.Option{
					otlpmetricgrpc.WithEndpoint(lis.Addr().String()),
					otlpmetricgrpc.WithInsecure(),
					otlpmetricgrpc.WithTimeout(time.Minute),
					otlpmetricgrpc.WithRetry(otlpmetricgrpc.RetryConfig{Enabled: false}),
				}
				var conn *grpc.ClientConn
				if injected {
					creds := grpc.WithTransportCredentials(insecure.NewCredentials())
					conn, err = grpc.NewClient(lis.Addr().String(), creds)
					require.NoError(t, err)
					t.Cleanup(func() { assert.NoError(t, conn.Close()) })
					opts = append(opts, otlpmetricgrpc.WithGRPCConn(conn))
				}
				exp, err := otlpmetricgrpc.New(t.Context(), opts...)
				require.NoError(t, err)

				exportErr := make(chan error, 1)
				go func() { exportErr <- exp.Export(t.Context(), &metricdata.ResourceMetrics{}) }()
				<-started

				ctx, cancel := tc.ctx(t.Context())
				defer cancel()
				shutdownErr := make(chan error, 1)
				go func() { shutdownErr <- exp.Shutdown(ctx) }()

				select {
				case err := <-shutdownErr:
					assert.ErrorIs(t, err, tc.want)
				case <-time.After(5 * time.Second):
					t.Fatal("Shutdown blocked after its context was done")
				}
				assert.Error(t, <-exportErr, "in-flight Export")

				if injected {
					assert.NotEqual(t, connectivity.Shutdown, conn.GetState(), "injected connection closed")
				}
			})
		}
	}
}
