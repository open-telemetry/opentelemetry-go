// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlptracehttp_test

import (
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
