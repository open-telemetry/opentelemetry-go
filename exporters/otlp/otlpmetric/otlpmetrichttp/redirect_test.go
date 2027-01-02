// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlpmetrichttp

import (
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	mpb "go.opentelemetry.io/proto/slim/otlp/metrics/v1"

	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp/internal/oconf"
)

func TestClientRefusesRedirectToAnotherHost(t *testing.T) {
	var reached atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(other.Close)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/v1/metrics", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(srv.Close)

	opts := []Option{
		WithEndpointURL(srv.URL),
		WithHeaders(map[string]string{"X-Api-Key": "secret"}),
	}
	client, err := newClient(oconf.NewHTTPConfig(asHTTPOptions(opts)...))
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Shutdown(t.Context()) })

	err = client.UploadMetrics(t.Context(), &mpb.ResourceMetrics{})
	assert.ErrorContains(t, err, "refusing redirect to "+other.URL+"/v1/metrics")
	assert.Zero(t, reached.Load(), "the redirect target must not be contacted")
}

func TestClientRefusesRedirectDowngradingTransport(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://"+r.Host+"/v1/metrics", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(srv.Close)

	transport, ok := srv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	opts := []Option{
		WithEndpointURL(srv.URL),
		WithTLSClientConfig(transport.TLSClientConfig.Clone()),
		WithHeaders(map[string]string{"X-Api-Key": "secret"}),
	}
	client, err := newClient(oconf.NewHTTPConfig(asHTTPOptions(opts)...))
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Shutdown(t.Context()) })

	err = client.UploadMetrics(t.Context(), &mpb.ResourceMetrics{})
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
	mux.HandleFunc("/v1/metrics", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://localhost:"+port+"/redirected", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/redirected", func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		w.WriteHeader(http.StatusOK)
	})

	opts := []Option{WithEndpointURL("http://LOCALHOST:" + port + "/v1/metrics")}
	client, err := newClient(oconf.NewHTTPConfig(asHTTPOptions(opts)...))
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Shutdown(t.Context()) })

	require.NoError(t, client.UploadMetrics(t.Context(), &mpb.ResourceMetrics{}))
	assert.Equal(t, int32(1), reached.Load(), "the redirect must be followed")
}
