// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlptracehttp_test

import (
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
)

func TestClientRefusesRedirectToAnotherHost(t *testing.T) {
	var reached atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(other.Close)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/v1/traces", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(srv.Close)

	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpointURL(srv.URL),
		otlptracehttp.WithHeaders(map[string]string{"X-Api-Key": "secret"}),
	)
	require.NoError(t, client.Start(t.Context()))
	t.Cleanup(func() { _ = client.Stop(t.Context()) })

	err := client.UploadTraces(t.Context(), []*tracepb.ResourceSpans{{}})
	assert.ErrorContains(t, err, "refusing redirect to "+other.URL+"/v1/traces")
	assert.Zero(t, reached.Load(), "the redirect target must not be contacted")
}

func TestClientRefusesRedirectDowngradingTransport(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://"+r.Host+"/v1/traces", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(srv.Close)

	transport, ok := srv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpointURL(srv.URL),
		otlptracehttp.WithTLSClientConfig(transport.TLSClientConfig.Clone()),
		otlptracehttp.WithHeaders(map[string]string{"X-Api-Key": "secret"}),
	)
	require.NoError(t, client.Start(t.Context()))
	t.Cleanup(func() { _ = client.Stop(t.Context()) })

	err := client.UploadTraces(t.Context(), []*tracepb.ResourceSpans{{}})
	assert.ErrorContains(t, err, "refusing redirect to http://")
}

func TestClientFollowsRedirectDifferingOnlyInHostCase(t *testing.T) {
	var reached atomic.Int32
	mux := http.NewServeMux()
	srv := httptest.NewUnstartedServer(mux)
	require.NoError(t, srv.Listener.Close())
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "localhost:0")
	require.NoError(t, err)
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)

	_, port, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)
	mux.HandleFunc("/v1/traces", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://localhost:"+port+"/redirected", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/redirected", func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		w.WriteHeader(http.StatusOK)
	})

	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpointURL("http://LOCALHOST:" + port + "/v1/traces"),
	)
	require.NoError(t, client.Start(t.Context()))
	t.Cleanup(func() { _ = client.Stop(t.Context()) })

	require.NoError(t, client.UploadTraces(t.Context(), []*tracepb.ResourceSpans{{}}))
	assert.Equal(t, int32(1), reached.Load(), "the redirect must be followed")
}
