// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlpmetrichttp

import (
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
