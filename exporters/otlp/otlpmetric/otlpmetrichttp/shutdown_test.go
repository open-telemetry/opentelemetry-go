// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlpmetrichttp_test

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

	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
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
		t.Run(tc.name, func(t *testing.T) {
			// The server does not respond until the test ends.
			started, release := make(chan struct{}), make(chan struct{})
			var startedOnce sync.Once
			srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				startedOnce.Do(func() { close(started) })
				<-release
			}))
			t.Cleanup(srv.Close)
			t.Cleanup(func() { close(release) })

			exp, err := otlpmetrichttp.New(
				t.Context(),
				otlpmetrichttp.WithEndpointURL(srv.URL+"/v1/metrics"),
				otlpmetrichttp.WithTimeout(time.Minute),
				otlpmetrichttp.WithRetry(otlpmetrichttp.RetryConfig{Enabled: false}),
			)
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
		})
	}
}
