// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlptracehttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
)

func TestUnreadableResponseBody(t *testing.T) {
	bodies := map[string]func(http.ResponseWriter, int){
		"truncated": func(w http.ResponseWriter, status int) {
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(status)
			_, _ = w.Write([]byte("busy"))
		},
		"corrupt gzip": func(w http.ResponseWriter, status int) {
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(status)
			_, _ = w.Write([]byte("not a gzip response"))
		},
	}
	for name, respond := range bodies {
		for _, status := range []int{http.StatusServiceUnavailable, http.StatusBadRequest} {
			t.Run(name+"/"+http.StatusText(status), func(t *testing.T) {
				var calls atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					// Only the first request fails.
					if calls.Add(1) == 1 {
						respond(w, status)
					}
				}))
				t.Cleanup(srv.Close)

				client := otlptracehttp.NewClient(
					otlptracehttp.WithEndpointURL(srv.URL),
					otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
						Enabled:         true,
						InitialInterval: time.Millisecond,
						MaxInterval:     time.Millisecond,
						MaxElapsedTime:  time.Minute,
					}),
				)
				require.NoError(t, client.Start(t.Context()))
				t.Cleanup(func() { assert.NoError(t, client.Stop(context.WithoutCancel(t.Context()))) })
				exportErr := client.UploadTraces(t.Context(), []*tracepb.ResourceSpans{{}})

				if status == http.StatusServiceUnavailable {
					assert.NoError(t, exportErr)
					assert.Equal(t, int32(2), calls.Load(), "retryable status must be retried")
					return
				}
				assert.ErrorContains(t, exportErr, "400 Bad Request")
				assert.ErrorContains(t, exportErr, "failed to read response body")
				assert.Equal(t, int32(1), calls.Load(), "response must not be retried")
			})
		}
	}
}
