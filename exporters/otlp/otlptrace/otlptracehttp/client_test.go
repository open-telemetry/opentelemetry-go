// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlptracehttp_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp/internal"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp/internal/counter"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp/internal/observ"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp/internal/otlpconfig"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp/internal/otlpjson"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp/internal/otlptracetest"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/otelconv"
)

const (
	relOtherTracesPath = "post/traces/here"
	otherTracesPath    = "/post/traces/here"
)

var (
	testHeaders = map[string]string{
		"Otel-Go-Key-1": "somevalue",
		"Otel-Go-Key-2": "someothervalue",
	}

	customUserAgentHeader = map[string]string{
		"user-agent": "custom-user-agent",
	}

	customProxyHeader = map[string]string{
		"header-added-via-proxy": "proxy-value",
	}
)

func TestEndToEnd(t *testing.T) {
	tests := []struct {
		name            string
		opts            []otlptracehttp.Option
		mcCfg           mockCollectorConfig
		tls             bool
		withURLEndpoint bool
	}{
		{
			name: "no extra options",
			opts: nil,
		},
		{
			name:            "with URL endpoint",
			withURLEndpoint: true,
		},
		{
			name: "with gzip compression",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithCompression(otlptracehttp.GzipCompression),
			},
		},
		{
			name: "retry",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
					Enabled:         true,
					InitialInterval: time.Nanosecond,
					MaxInterval:     time.Nanosecond,
					// Do not stop trying.
					MaxElapsedTime: 0,
				}),
			},
			mcCfg: mockCollectorConfig{
				InjectHTTPStatus: []int{503, 429},
			},
		},
		{
			name: "retry with gzip compression",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithCompression(otlptracehttp.GzipCompression),
				otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
					Enabled:         true,
					InitialInterval: time.Nanosecond,
					MaxInterval:     time.Nanosecond,
					// Do not stop trying.
					MaxElapsedTime: 0,
				}),
			},
			mcCfg: mockCollectorConfig{
				InjectHTTPStatus: []int{503, 502},
			},
		},
		{
			name: "retry with throttle",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
					Enabled:         true,
					InitialInterval: time.Nanosecond,
					MaxInterval:     time.Nanosecond,
					// Do not stop trying.
					MaxElapsedTime: 0,
				}),
			},
			mcCfg: mockCollectorConfig{
				InjectHTTPStatus: []int{504},
				InjectResponseHeader: []map[string]string{
					{"Retry-After": "1"},
				},
			},
		},
		{
			name: "with empty paths (forced to defaults)",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithURLPath(""),
			},
		},
		{
			name: "with relative paths",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithURLPath(relOtherTracesPath),
			},
			mcCfg: mockCollectorConfig{
				TracesURLPath: otherTracesPath,
			},
		},
		{
			name: "with TLS",
			opts: nil,
			mcCfg: mockCollectorConfig{
				WithTLS: true,
			},
			tls: true,
		},
		{
			name: "with extra headers",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithHeaders(testHeaders),
			},
			mcCfg: mockCollectorConfig{
				ExpectedHeaders: testHeaders,
			},
		},
		{
			name: "with custom user agent",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithHeaders(customUserAgentHeader),
			},
			mcCfg: mockCollectorConfig{
				ExpectedHeaders: customUserAgentHeader,
			},
		},
		{
			name: "with custom proxy",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithProxy(func(r *http.Request) (*url.URL, error) {
					for k, v := range customProxyHeader {
						r.Header.Set(k, v)
					}
					return r.URL, nil
				}),
			},
			mcCfg: mockCollectorConfig{
				ExpectedHeaders: customProxyHeader,
			},
		},
		{
			name: "with protobuf request encoding",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithEncoding(otlptracehttp.EncodingProtobuf),
			},
		},
		{
			name: "with JSON request encoding",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithEncoding(otlptracehttp.EncodingJSON),
			},
		},
		{
			name: "with JSON collector response encoding",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithEncoding(otlptracehttp.EncodingJSON),
			},
			mcCfg: mockCollectorConfig{
				InjectContentType: "application/json",
			},
		},
		{
			name: "with JSON collector response encoding and partial success",
			opts: []otlptracehttp.Option{
				otlptracehttp.WithEncoding(otlptracehttp.EncodingJSON),
			},
			mcCfg: mockCollectorConfig{
				InjectContentType: "application/json",
				Partial: &coltracepb.ExportTracePartialSuccess{
					RejectedSpans: 1,
					ErrorMessage:  "missing required attribute aaa",
				},
			},
		},
		{
			name: "with the collector responding unsupported content type",
			mcCfg: mockCollectorConfig{
				InjectContentType: "text/plain",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mc := runMockCollector(t, tc.mcCfg)
			defer mc.MustStop(t)
			allOpts := []otlptracehttp.Option{}

			if tc.withURLEndpoint {
				allOpts = append(
					allOpts,
					otlptracehttp.WithEndpointURL("http://"+mc.Endpoint()+otlpconfig.DefaultTracesPath),
				)
			} else {
				allOpts = append(allOpts, otlptracehttp.WithEndpoint(mc.Endpoint()))
			}
			if tc.tls {
				tlsConfig := mc.ClientTLSConfig()
				require.NotNil(t, tlsConfig)
				allOpts = append(allOpts, otlptracehttp.WithTLSClientConfig(tlsConfig))
			} else {
				allOpts = append(allOpts, otlptracehttp.WithInsecure())
			}
			allOpts = append(allOpts, tc.opts...)
			client := otlptracehttp.NewClient(allOpts...)
			ctx := t.Context()
			exporter, err := otlptrace.New(ctx, client)
			if assert.NoError(t, err) {
				defer func() {
					assert.NoError(t, exporter.Shutdown(ctx))
				}()
				otlptracetest.RunEndToEndTest(ctx, t, exporter, mc)
			}
		})
	}
}

func TestExporterShutdown(t *testing.T) {
	mc := runMockCollector(t, mockCollectorConfig{})
	defer func() {
		_ = mc.Stop()
	}()

	<-time.After(5 * time.Millisecond)

	otlptracetest.RunExporterShutdownTest(t, func() otlptrace.Client {
		return otlptracehttp.NewClient(
			otlptracehttp.WithInsecure(),
			otlptracehttp.WithEndpoint(mc.endpoint),
		)
	})
}

func TestTimeout(t *testing.T) {
	delay := make(chan struct{})
	mcCfg := mockCollectorConfig{Delay: delay}
	mc := runMockCollector(t, mcCfg)
	defer mc.MustStop(t)
	defer func() { close(delay) }()
	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(mc.Endpoint()),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithTimeout(time.Nanosecond),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
	)
	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, client)
	require.NoError(t, err)
	defer func() {
		assert.NoError(t, exporter.Shutdown(ctx))
	}()
	err = exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
	if !errors.Is(err, context.DeadlineExceeded) {
		assert.ErrorContains(t, err, "exporter export timeout")
	}
}

func TestTimeoutBoundsRetry(t *testing.T) {
	// The handler accepts the priming exports below and rejects the bounded
	// export. A timed-out priming request can still reach the handler later,
	// so calls counts only requests that carry the bounded export's span.
	const boundedSpanName = "bounded"
	var mu sync.Mutex
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		req := &coltracepb.ExportTraceServiceRequest{}
		if err := proto.Unmarshal(body, req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var bounded bool
		for _, rs := range req.GetResourceSpans() {
			for _, ss := range rs.GetScopeSpans() {
				for _, s := range ss.GetSpans() {
					bounded = bounded || s.GetName() == boundedSpanName
				}
			}
		}
		if !bounded {
			return
		}
		mu.Lock()
		calls++
		mu.Unlock()
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)

	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpointURL(srv.URL),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithTimeout(50*time.Millisecond),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
			Enabled:         true,
			InitialInterval: time.Millisecond,
			MaxInterval:     time.Millisecond,
			MaxElapsedTime:  time.Minute,
		}),
	)
	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, client)
	require.NoError(t, err)
	t.Cleanup(func() { _ = exporter.Shutdown(t.Context()) })

	// The first request can take longer than the timeout on a slow machine
	// (connecting, cold code paths). Export until one export succeeds so
	// that the export below spends its timeout on retries.
	const primingAttempts = 100
	for i := 0; ; i++ {
		require.Less(t, i, primingAttempts, "priming export never succeeded")
		if exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan()) == nil {
			break
		}
	}

	start := time.Now()
	err = exporter.ExportSpans(ctx, tracetest.SpanStubs{{Name: boundedSpanName}}.Snapshots())
	elapsed := time.Since(start)

	if !errors.Is(err, context.DeadlineExceeded) {
		assert.ErrorContains(t, err, "exporter export timeout")
	}
	assert.Less(t, elapsed, 5*time.Second, "export retried until MaxElapsedTime")

	mu.Lock()
	got := calls
	mu.Unlock()
	assert.Positive(t, got)

	// A request already sent before the export context expired can reach
	// this handler after ExportSpans returns and bump calls by one. That
	// in-flight attempt is not a new retry. The retry loop stops with the
	// export timeout, so it must not keep issuing requests until
	// MaxElapsedTime.
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	assert.LessOrEqual(t, calls, got+1, "requests continued after the export timeout")
}

func TestRetryAfterCannotExceedMaxElapsedTime(t *testing.T) {
	var mu sync.Mutex
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		w.Header().Set("Retry-After", "9223372037")
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)

	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpointURL(srv.URL),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithTimeout(0),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
			Enabled:         true,
			InitialInterval: time.Nanosecond,
			MaxInterval:     time.Nanosecond,
			MaxElapsedTime:  time.Hour,
		}),
	)
	exporter, err := otlptrace.New(t.Context(), client)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, exporter.Shutdown(context.WithoutCancel(t.Context()))) })

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err = exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
	require.ErrorContains(t, err, "max retry time would elapse")

	mu.Lock()
	got := calls
	mu.Unlock()
	assert.Equal(t, 1, got)
}

func TestWithHTTPClientIgnoresExporterTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpointURL(srv.URL),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithTimeout(time.Millisecond),
		otlptracehttp.WithHTTPClient(&http.Client{}),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
	)
	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, client)
	require.NoError(t, err)
	t.Cleanup(func() { _ = exporter.Shutdown(t.Context()) })

	errCh := make(chan error, 1)
	go func() {
		errCh <- exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
	}()
	select {
	case err := <-errCh:
		t.Fatalf("export finished before the collector responded: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-errCh:
		assert.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("export did not finish")
	}
}

func TestWithTimeoutZeroDoesNotSetDeadline(t *testing.T) {
	var mu sync.Mutex
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpointURL(srv.URL),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithTimeout(0),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
			Enabled:         true,
			InitialInterval: time.Millisecond,
			MaxInterval:     time.Millisecond,
			MaxElapsedTime:  time.Second,
		}),
	)
	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, client)
	require.NoError(t, err)
	t.Cleanup(func() { _ = exporter.Shutdown(t.Context()) })

	assert.NoError(t, exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan()))
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, 2, calls)
}

func TestInsecureWithTLSClientConfig(t *testing.T) {
	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint("localhost:4318"),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithTLSClientConfig(&tls.Config{}),
	)
	exp, err := otlptrace.New(t.Context(), client)
	require.ErrorContains(t, err, "insecure HTTP endpoint cannot use TLS client configuration")
	assert.Nil(t, exp)
}

func TestNoRetry(t *testing.T) {
	mc := runMockCollector(t, mockCollectorConfig{
		InjectHTTPStatus: []int{http.StatusBadRequest},
		Partial: &coltracepb.ExportTracePartialSuccess{
			ErrorMessage: "missing required attribute aaa",
		},
	})
	defer mc.MustStop(t)
	driver := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(mc.Endpoint()),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
			Enabled:         true,
			InitialInterval: 1 * time.Nanosecond,
			MaxInterval:     1 * time.Nanosecond,
			// Never stop retry of retry-able status.
			MaxElapsedTime: 0,
		}),
	)
	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, driver)
	require.NoError(t, err)
	defer func() {
		assert.NoError(t, exporter.Shutdown(ctx))
	}()
	err = exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
	assert.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "traces export: "))

	msg := fmt.Sprintf("failed to send to http://%s/v1/traces: 400 Bad Request", mc.endpoint)
	assert.ErrorContains(t, err, msg)

	msg = "missing required attribute aaa"
	assert.ErrorContains(t, err, msg)

	assert.Empty(t, mc.GetSpans())
}

func TestEmptyData(t *testing.T) {
	mcCfg := mockCollectorConfig{}
	mc := runMockCollector(t, mcCfg)
	defer mc.MustStop(t)
	driver := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(mc.Endpoint()),
		otlptracehttp.WithInsecure(),
	)
	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, driver)
	require.NoError(t, err)
	defer func() {
		assert.NoError(t, exporter.Shutdown(ctx))
	}()
	assert.NoError(t, err)
	err = exporter.ExportSpans(ctx, nil)
	assert.NoError(t, err)
	assert.Empty(t, mc.GetSpans())
}

func TestCancelledContext(t *testing.T) {
	mcCfg := mockCollectorConfig{}
	mc := runMockCollector(t, mcCfg)
	defer mc.MustStop(t)
	driver := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(mc.Endpoint()),
		otlptracehttp.WithInsecure(),
	)
	ctx, cancel := context.WithCancel(t.Context())
	exporter, err := otlptrace.New(ctx, driver)
	require.NoError(t, err)
	defer func() {
		assert.NoError(t, exporter.Shutdown(t.Context()))
	}()
	cancel()
	err = exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
	assert.Error(t, err)
	assert.Empty(t, mc.GetSpans())
}

func TestDeadlineContext(t *testing.T) {
	statuses := make([]int, 0, 5)
	for i := 0; i < cap(statuses); i++ {
		statuses = append(statuses, http.StatusTooManyRequests)
	}
	mcCfg := mockCollectorConfig{
		InjectHTTPStatus: statuses,
	}
	mc := runMockCollector(t, mcCfg)
	defer mc.MustStop(t)
	driver := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(mc.Endpoint()),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
			Enabled:         true,
			InitialInterval: 1 * time.Hour,
			MaxInterval:     1 * time.Hour,
			// Never stop retry of retry-able status.
			MaxElapsedTime: 0,
		}),
	)
	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, driver)
	require.NoError(t, err)
	defer func() {
		assert.NoError(t, exporter.Shutdown(t.Context()))
	}()
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	err = exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
	assert.Error(t, err)
	assert.Empty(t, mc.GetSpans())
}

func TestStopWhileExportingConcurrentSafe(t *testing.T) {
	statuses := make([]int, 0, 5)
	for i := 0; i < cap(statuses); i++ {
		statuses = append(statuses, http.StatusTooManyRequests)
	}
	mcCfg := mockCollectorConfig{
		InjectHTTPStatus: statuses,
	}
	mc := runMockCollector(t, mcCfg)
	defer mc.MustStop(t)
	responded := make(chan struct{}, 1)
	client := &http.Client{
		Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			resp, err := http.DefaultTransport.RoundTrip(r)
			select {
			case responded <- struct{}{}:
			default:
			}
			return resp, err
		}),
	}
	driver := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(mc.Endpoint()),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithHTTPClient(client),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
			Enabled:         true,
			InitialInterval: 1 * time.Hour,
			MaxInterval:     1 * time.Hour,
			// Never stop retry of retry-able status.
			MaxElapsedTime: 0,
		}),
	)
	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, driver)
	require.NoError(t, err)
	defer func() {
		assert.NoError(t, exporter.Shutdown(ctx))
	}()
	doneCh := make(chan struct{})
	go func() {
		err := exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
		assert.Error(t, err)
		assert.Empty(t, mc.GetSpans())
		close(doneCh)
	}()
	<-responded
	err = exporter.Shutdown(ctx)
	assert.NoError(t, err)
	<-doneCh
}

func TestPartialSuccess(t *testing.T) {
	mcCfg := mockCollectorConfig{
		Partial: &coltracepb.ExportTracePartialSuccess{
			RejectedSpans: 2,
			ErrorMessage:  "partially successful",
		},
	}
	mc := runMockCollector(t, mcCfg)
	defer mc.MustStop(t)
	driver := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(mc.Endpoint()),
		otlptracehttp.WithInsecure(),
	)
	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, driver)
	require.NoError(t, err)
	defer func() {
		assert.NoError(t, exporter.Shutdown(t.Context()))
	}()

	err = exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
	want := internal.TracePartialSuccessError(0, "")
	assert.ErrorIs(t, err, want)
}

func TestPartialSuccessWithCaseInsensitiveProtobufContentType(t *testing.T) {
	mcCfg := mockCollectorConfig{
		InjectContentType: "Application/X-Protobuf; charset=utf-8",
		Partial: &coltracepb.ExportTracePartialSuccess{
			RejectedSpans: 1,
			ErrorMessage:  "partially successful",
		},
	}
	mc := runMockCollector(t, mcCfg)
	defer mc.MustStop(t)
	driver := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(mc.Endpoint()),
		otlptracehttp.WithInsecure(),
	)
	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, driver)
	require.NoError(t, err)
	defer func() {
		assert.NoError(t, exporter.Shutdown(t.Context()))
	}()

	err = exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
	var partialSuccess internal.PartialSuccess
	require.ErrorAs(t, err, &partialSuccess)
	assert.Equal(t, int64(1), partialSuccess.RejectedItems)
	assert.Equal(t, "spans", partialSuccess.RejectedKind)
	assert.Equal(t, "partially successful", partialSuccess.ErrorMessage)
}

func TestPartialSuccessWithCaseInsensitiveJSONContentType(t *testing.T) {
	response, err := otlpjson.MarshalExportTraceServiceResponse(&coltracepb.ExportTraceServiceResponse{
		PartialSuccess: &coltracepb.ExportTracePartialSuccess{
			RejectedSpans: 1,
			ErrorMessage:  "partially successful",
		},
	})
	require.NoError(t, err)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "Application/JSON; charset=utf-8")
		_, _ = w.Write(response)
	}))
	t.Cleanup(server.Close)

	driver := otlptracehttp.NewClient(otlptracehttp.WithEndpointURL(server.URL))
	exporter, err := otlptrace.New(t.Context(), driver)
	require.NoError(t, err)
	defer func() { assert.NoError(t, exporter.Shutdown(t.Context())) }()

	err = exporter.ExportSpans(t.Context(), otlptracetest.SingleReadOnlySpan())
	var partialSuccess internal.PartialSuccess
	require.ErrorAs(t, err, &partialSuccess)
	assert.Equal(t, int64(1), partialSuccess.RejectedItems)
	assert.Equal(t, "spans", partialSuccess.RejectedKind)
	assert.Equal(t, "partially successful", partialSuccess.ErrorMessage)
}

func TestOtherHTTPSuccess(t *testing.T) {
	for code := 201; code <= 299; code++ {
		t.Run(fmt.Sprintf("status_%d", code), func(t *testing.T) {
			mcCfg := mockCollectorConfig{
				InjectHTTPStatus: []int{code},
			}
			mc := runMockCollector(t, mcCfg)
			defer mc.MustStop(t)
			driver := otlptracehttp.NewClient(
				otlptracehttp.WithEndpoint(mc.Endpoint()),
				otlptracehttp.WithInsecure(),
			)
			ctx := t.Context()
			exporter, err := otlptrace.New(ctx, driver)
			require.NoError(t, err)
			defer func() {
				assert.NoError(t, exporter.Shutdown(t.Context()))
			}()

			errs := []error{}
			otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
				errs = append(errs, err)
			}))
			err = exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
			assert.NoError(t, err)

			assert.Empty(t, errs)
		})
	}
}

func TestCollectorRespondingNonProtobufContent(t *testing.T) {
	mcCfg := mockCollectorConfig{
		InjectContentType: "application/octet-stream",
	}
	mc := runMockCollector(t, mcCfg)
	defer mc.MustStop(t)
	driver := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(mc.Endpoint()),
		otlptracehttp.WithInsecure(),
	)
	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, driver)
	require.NoError(t, err)
	defer func() {
		assert.NoError(t, exporter.Shutdown(t.Context()))
	}()
	err = exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
	assert.NoError(t, err)
	assert.Len(t, mc.GetSpans(), 1)
}

func TestClientInstrumentation(t *testing.T) {
	// Enable instrumentation for this test.
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

	// Reset client ID to be deterministic
	const id = 0
	counter.SetExporterID(id)

	// Save original meter provider and restore at end of test.
	orig := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(orig) })

	// Create a new meter provider to capture metrics.
	reader := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(reader))
	otel.SetMeterProvider(mp)

	const n, msg = 2, "partially successful"
	mc := runMockCollector(t, mockCollectorConfig{
		InjectHTTPStatus: []int{400},
		Partial: &coltracepb.ExportTracePartialSuccess{
			RejectedSpans: n,
			ErrorMessage:  msg,
		},
	})
	t.Cleanup(func() { require.NoError(t, mc.Stop()) })

	driver := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(mc.Endpoint()),
		otlptracehttp.WithInsecure(),
	)
	exporter, err := otlptrace.New(t.Context(), driver)
	require.NoError(t, err)

	localSpans := tracetest.SpanStubs{{Name: "Span 0"}, {Name: "Span 1"}}.Snapshots()
	err = exporter.ExportSpans(t.Context(), localSpans)
	assert.Error(t, err)

	require.NoError(t, exporter.Shutdown(t.Context()))
	var got metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &got))

	attrs := observ.BaseAttrs(id, mc.endpoint, otlpconfig.ProtocolHTTPProtobuf)

	want := metricdata.ScopeMetrics{
		Scope: instrumentation.Scope{
			Name:      observ.ScopeName,
			Version:   observ.Version,
			SchemaURL: observ.SchemaURL,
		},
		Metrics: []metricdata.Metrics{
			{
				Name:        otelconv.SDKExporterSpanInflight{}.Name(),
				Description: otelconv.SDKExporterSpanInflight{}.Description(),
				Unit:        otelconv.SDKExporterSpanInflight{}.Unit(),
				Data: metricdata.Sum[int64]{
					DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: attribute.NewSet(attrs...), Value: 0},
					},
					Temporality: metricdata.CumulativeTemporality,
				},
			},
			{
				Name:        otelconv.SDKExporterSpanExported{}.Name(),
				Description: otelconv.SDKExporterSpanExported{}.Description(),
				Unit:        otelconv.SDKExporterSpanExported{}.Unit(),
				Data: metricdata.Sum[int64]{
					DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: attribute.NewSet(attrs...), Value: 0},
						{Attributes: attribute.NewSet(append(
							attrs,
							otelconv.SDKExporterSpanExported{}.AttrErrorType("*errors.errorString"),
						)...), Value: 2},
					},
					Temporality: 0x1,
					IsMonotonic: true,
				},
			},
			{
				Name:        otelconv.SDKExporterOperationDuration{}.Name(),
				Description: otelconv.SDKExporterOperationDuration{}.Description(),
				Unit:        otelconv.SDKExporterOperationDuration{}.Unit(),
				Data: metricdata.Histogram[float64]{
					DataPoints: []metricdata.HistogramDataPoint[float64]{
						{Attributes: attribute.NewSet(append(
							attrs,
							otelconv.SDKExporterOperationDuration{}.AttrErrorType("*errors.errorString"),
							otelconv.SDKExporterOperationDuration{}.AttrHTTPResponseStatusCode(400),
						)...)},
					},
					Temporality: 0x1,
				},
			},
		},
	}
	require.Len(t, got.ScopeMetrics, 1)
	gotMetrics := got.ScopeMetrics[0].Metrics
	require.Len(t, gotMetrics, 3)

	metricdatatest.AssertEqual(t, want.Metrics[0], gotMetrics[0], metricdatatest.IgnoreTimestamp())
	metricdatatest.AssertEqual(t, want.Metrics[1], gotMetrics[1], metricdatatest.IgnoreTimestamp())
	metricdatatest.AssertEqual(
		t,
		want.Metrics[2],
		gotMetrics[2],
		metricdatatest.IgnoreTimestamp(),
		metricdatatest.IgnoreValue(),
	)
}

func TestClientInstrumentationEncoding(t *testing.T) {
	tests := []struct {
		name          string
		options       []otlptracehttp.Option
		componentType string
	}{
		{name: "default", componentType: "otlp_http_span_exporter"},
		{
			name:          "protobuf",
			options:       []otlptracehttp.Option{otlptracehttp.WithEncoding(otlptracehttp.EncodingProtobuf)},
			componentType: "otlp_http_span_exporter",
		},
		{
			name:          "json",
			options:       []otlptracehttp.Option{otlptracehttp.WithEncoding(otlptracehttp.EncodingJSON)},
			componentType: "otlp_http_json_span_exporter",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
			t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf")
			t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "http/protobuf")
			counter.SetExporterID(0)

			original := otel.GetMeterProvider()
			t.Cleanup(func() { otel.SetMeterProvider(original) })
			reader := metric.NewManualReader()
			otel.SetMeterProvider(metric.NewMeterProvider(metric.WithReader(reader)))

			mc := runMockCollector(t, mockCollectorConfig{})
			t.Cleanup(func() { require.NoError(t, mc.Stop()) })
			opts := append([]otlptracehttp.Option{
				otlptracehttp.WithEndpoint(mc.Endpoint()),
				otlptracehttp.WithInsecure(),
			}, tt.options...)
			exporter, err := otlptracehttp.New(t.Context(), opts...)
			require.NoError(t, err)
			require.NoError(t, exporter.ExportSpans(t.Context(), otlptracetest.SingleReadOnlySpan()))
			require.NoError(t, exporter.Shutdown(t.Context()))

			var got metricdata.ResourceMetrics
			require.NoError(t, reader.Collect(t.Context(), &got))
			require.Len(t, got.ScopeMetrics, 1)
			assert.Equal(t, semconv.SchemaURL, got.ScopeMetrics[0].Scope.SchemaURL)
			require.Len(t, got.ScopeMetrics[0].Metrics, 3)
			for _, m := range got.ScopeMetrics[0].Metrics {
				var attrs attribute.Set
				switch data := m.Data.(type) {
				case metricdata.Sum[int64]:
					require.Len(t, data.DataPoints, 1)
					attrs = data.DataPoints[0].Attributes
				case metricdata.Histogram[float64]:
					require.Len(t, data.DataPoints, 1)
					attrs = data.DataPoints[0].Attributes
				default:
					t.Fatalf("unexpected aggregation %T", m.Data)
				}
				value, ok := attrs.Value(semconv.OTelComponentTypeKey)
				assert.True(t, ok, m.Name)
				assert.Equal(t, tt.componentType, value.AsString(), m.Name)
				value, ok = attrs.Value(semconv.OTelComponentNameKey)
				assert.True(t, ok, m.Name)
				assert.Equal(t, tt.componentType+"/0", value.AsString(), m.Name)
				assert.False(t, attrs.HasValue(semconv.ErrorTypeKey), m.Name)
			}
		})
	}
}

func TestClientInstrumentationPartialSuccess(t *testing.T) {
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

	const id = 0
	counter.SetExporterID(id)

	orig := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(orig) })

	reader := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(reader))
	otel.SetMeterProvider(mp)

	const n, msg = 2, "partially successful"
	mc := runMockCollector(t, mockCollectorConfig{
		Partial: &coltracepb.ExportTracePartialSuccess{
			RejectedSpans: n,
			ErrorMessage:  msg,
		},
	})
	t.Cleanup(func() { require.NoError(t, mc.Stop()) })

	driver := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(mc.Endpoint()),
		otlptracehttp.WithInsecure(),
	)
	exporter, err := otlptrace.New(t.Context(), driver)
	require.NoError(t, err)

	localSpans := tracetest.SpanStubs{{Name: "Span 0"}, {Name: "Span 1"}, {Name: "Span 2"}}.Snapshots()
	err = exporter.ExportSpans(t.Context(), localSpans)
	assert.ErrorIs(t, err, internal.TracePartialSuccessError(n, msg))

	require.NoError(t, exporter.Shutdown(t.Context()))
	var got metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &got))

	attrs := observ.BaseAttrs(id, mc.endpoint, otlpconfig.ProtocolHTTPProtobuf)

	want := metricdata.ScopeMetrics{
		Scope: instrumentation.Scope{
			Name:      observ.ScopeName,
			Version:   observ.Version,
			SchemaURL: observ.SchemaURL,
		},
		Metrics: []metricdata.Metrics{
			{
				Name:        otelconv.SDKExporterSpanInflight{}.Name(),
				Description: otelconv.SDKExporterSpanInflight{}.Description(),
				Unit:        otelconv.SDKExporterSpanInflight{}.Unit(),
				Data: metricdata.Sum[int64]{
					DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: attribute.NewSet(attrs...), Value: 0},
					},
					Temporality: metricdata.CumulativeTemporality,
				},
			},
			{
				Name:        otelconv.SDKExporterSpanExported{}.Name(),
				Description: otelconv.SDKExporterSpanExported{}.Description(),
				Unit:        otelconv.SDKExporterSpanExported{}.Unit(),
				Data: metricdata.Sum[int64]{
					DataPoints: []metricdata.DataPoint[int64]{
						{Attributes: attribute.NewSet(attrs...), Value: 1},
						{Attributes: attribute.NewSet(append(
							attrs,
							otelconv.SDKExporterSpanExported{}.AttrErrorType("rejected"),
						)...), Value: 2},
					},
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: true,
				},
			},
			{
				Name:        otelconv.SDKExporterOperationDuration{}.Name(),
				Description: otelconv.SDKExporterOperationDuration{}.Description(),
				Unit:        otelconv.SDKExporterOperationDuration{}.Unit(),
				Data: metricdata.Histogram[float64]{
					DataPoints: []metricdata.HistogramDataPoint[float64]{
						{Attributes: attribute.NewSet(append(
							attrs,
							otelconv.SDKExporterOperationDuration{}.AttrErrorType("rejected"),
							otelconv.SDKExporterOperationDuration{}.AttrHTTPResponseStatusCode(200),
						)...)},
					},
					Temporality: metricdata.CumulativeTemporality,
				},
			},
		},
	}
	require.Len(t, got.ScopeMetrics, 1)
	gotMetrics := got.ScopeMetrics[0].Metrics
	require.Len(t, gotMetrics, 3)

	metricdatatest.AssertEqual(t, want.Metrics[0], gotMetrics[0], metricdatatest.IgnoreTimestamp())
	metricdatatest.AssertEqual(t, want.Metrics[1], gotMetrics[1], metricdatatest.IgnoreTimestamp())
	metricdatatest.AssertEqual(
		t,
		want.Metrics[2],
		gotMetrics[2],
		metricdatatest.IgnoreTimestamp(),
		metricdatatest.IgnoreValue(),
	)
}

func TestResponseBodySizeLimit(t *testing.T) {
	// largeBody is larger than the configured 1-byte limit.
	largeBody := []byte("xx")

	tests := []struct {
		name        string
		status      int
		contentType string
	}{
		{
			name:        "success response body too large",
			status:      http.StatusOK,
			contentType: "application/x-protobuf",
		},
		{
			name:        "error response body too large",
			status:      http.StatusServiceUnavailable,
			contentType: "text/plain",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var calls int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = w.Write(largeBody)
			}))
			t.Cleanup(srv.Close)

			client := otlptracehttp.NewClient(
				otlptracehttp.WithEndpointURL(srv.URL),
				otlptracehttp.WithInsecure(),
				otlptracehttp.WithMaxResponseSize(1),
				otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
					Enabled:         true,
					InitialInterval: time.Millisecond,
					MaxInterval:     time.Millisecond,
					MaxElapsedTime:  time.Second,
				}),
			)
			exporter, err := otlptrace.New(t.Context(), client)
			require.NoError(t, err)
			t.Cleanup(func() { _ = exporter.Shutdown(t.Context()) })

			err = exporter.ExportSpans(t.Context(), otlptracetest.SingleReadOnlySpan())
			assert.ErrorContains(t, err, "response body too large")
			assert.Equal(t, 1, calls, "request must not be retried after body-too-large error")
		})
	}
}

func TestResponseBodySizeLimitAfterDecompression(t *testing.T) {
	const limit = 64
	body := bytes.Repeat([]byte("x"), 1024)

	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
		zw := gzip.NewWriter(w)
		_, _ = zw.Write(body)
		_ = zw.Close()
	}))
	t.Cleanup(srv.Close)

	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpointURL(srv.URL),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithMaxResponseSize(limit),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
			Enabled:         true,
			InitialInterval: time.Millisecond,
			MaxInterval:     time.Millisecond,
			MaxElapsedTime:  time.Second,
		}),
	)
	exporter, err := otlptrace.New(t.Context(), client)
	require.NoError(t, err)
	t.Cleanup(func() { _ = exporter.Shutdown(t.Context()) })

	err = exporter.ExportSpans(t.Context(), otlptracetest.SingleReadOnlySpan())
	assert.ErrorContains(t, err, "response body too large: exceeded 64 bytes")
	assert.Equal(t, 1, calls, "request must not be retried after body-too-large error")
}

func TestRequestBodySizeLimit(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpointURL(srv.URL),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithMaxRequestSize(1),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
	)
	exporter, err := otlptrace.New(t.Context(), client)
	require.NoError(t, err)
	t.Cleanup(func() { _ = exporter.Shutdown(t.Context()) })

	err = exporter.ExportSpans(t.Context(), otlptracetest.SingleReadOnlySpan())
	assert.ErrorContains(t, err, "request body too large")
	assert.Equal(t, 0, calls, "oversized request must fail before sending")
}

func TestGetBodyCalledOnRedirect(t *testing.T) {
	// Test that req.GetBody is set correctly, allowing the HTTP transport
	// to re-send the body on 307 redirects.

	var mu sync.Mutex
	var requestBodies [][]byte

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		mu.Lock()
		requestBodies = append(requestBodies, body)
		isFirstRequest := len(requestBodies) == 1
		mu.Unlock()

		if isFirstRequest {
			w.Header().Set("Location", "/v1/traces/final")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}

		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	})

	server := httptest.NewServer(handler)
	defer server.Close()

	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(server.Listener.Addr().String()),
		otlptracehttp.WithInsecure(),
	)

	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, client)
	require.NoError(t, err)
	defer func() { _ = exporter.Shutdown(ctx) }()

	err = exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()

	require.Len(t, requestBodies, 2, "expected 2 requests (original + redirect)")
	assert.NotEmpty(t, requestBodies[0], "original request body should not be empty")
	assert.Equal(t, requestBodies[0], requestBodies[1], "redirect body should match original")
}

func TestGetBodyCalledOnRedirectWithGzip(t *testing.T) {
	// Test that req.GetBody replays the gzipped request body on redirects.
	var mu sync.Mutex
	var requestBodies [][]byte

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		assert.Equal(t, "gzip", r.Header.Get("Content-Encoding"))

		mu.Lock()
		requestBodies = append(requestBodies, body)
		isFirstRequest := len(requestBodies) == 1
		mu.Unlock()

		if isFirstRequest {
			w.Header().Set("Location", "/v1/traces/final")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}

		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	})

	server := httptest.NewServer(handler)
	defer server.Close()

	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpoint(server.Listener.Addr().String()),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithCompression(otlptracehttp.GzipCompression),
	)

	ctx := t.Context()
	exporter, err := otlptrace.New(ctx, client)
	require.NoError(t, err)
	defer func() { _ = exporter.Shutdown(ctx) }()

	err = exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan())
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()

	require.Len(t, requestBodies, 2, "expected 2 requests (original + redirect)")
	assert.NotEmpty(t, requestBodies[0], "original request body should not be empty")
	assert.Equal(t, requestBodies[0], requestBodies[1], "redirect body should match original")

	for _, body := range requestBodies {
		reader, err := gzip.NewReader(bytes.NewReader(body))
		require.NoError(t, err)
		func() {
			defer func() { assert.NoError(t, reader.Close()) }()

			decoded, err := io.ReadAll(reader)
			require.NoError(t, err)
			assert.NotEmpty(t, decoded)
		}()
	}
}

func BenchmarkExporterExportSpans(b *testing.B) {
	const n = 10

	run := func(b *testing.B) {
		mc := runMockCollector(b, mockCollectorConfig{
			Partial: &coltracepb.ExportTracePartialSuccess{
				RejectedSpans: 5,
				ErrorMessage:  "partially successful",
			},
		})
		b.Cleanup(func() { require.NoError(b, mc.Stop()) })

		c := otlptracehttp.NewClient(
			otlptracehttp.WithEndpoint(mc.Endpoint()),
			otlptracehttp.WithInsecure(),
		)
		exp, err := otlptrace.New(b.Context(), c)
		require.NoError(b, err)
		b.Cleanup(func() {
			//nolint:usetesting // required to avoid getting a canceled context at cleanup.
			assert.NoError(b, exp.Shutdown(context.Background()))
		})

		stubs := make([]tracetest.SpanStub, n)
		for i := range stubs {
			stubs[i].Name = fmt.Sprintf("Span %d", i)
		}
		spans := tracetest.SpanStubs(stubs).Snapshots()

		b.ReportAllocs()
		b.ResetTimer()

		for b.Loop() {
			err = exp.ExportSpans(b.Context(), spans)
		}
		_ = err
	}

	b.Run("Observability", func(b *testing.B) {
		b.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
		run(b)
	})

	b.Run("NoObservability", func(b *testing.B) {
		b.Setenv("OTEL_GO_X_OBSERVABILITY", "false")
		run(b)
	})
}

func TestClientInstrumentationStaleStatusCode(t *testing.T) {
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	const id = 0
	counter.SetExporterID(id)

	orig := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(orig) })

	reader := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(reader))
	otel.SetMeterProvider(mp)

	// Use a client that returns a 503 error once and then a network error.
	var calls int
	client := &http.Client{
		Transport: roundTripperFunc(func(_ *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return &http.Response{
					StatusCode: http.StatusServiceUnavailable,
					Status: fmt.Sprintf("%d %s",
						http.StatusServiceUnavailable,
						http.StatusText(http.StatusServiceUnavailable)),
					Header: make(http.Header),
					Body:   io.NopCloser(strings.NewReader("")),
				}, nil
			}
			return nil, errors.New("network error")
		}),
	}

	driver := otlptracehttp.NewClient(
		otlptracehttp.WithHTTPClient(client),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
			Enabled:         true,
			InitialInterval: time.Nanosecond,
			MaxInterval:     time.Nanosecond,
			MaxElapsedTime:  time.Second,
		}),
	)
	exporter, err := otlptrace.New(t.Context(), driver)
	require.NoError(t, err)

	err = exporter.ExportSpans(t.Context(), otlptracetest.SingleReadOnlySpan())
	assert.Error(t, err)

	require.NoError(t, exporter.Shutdown(t.Context()))

	// Validate that the status code is 0 and not the stale 503 on self-observability metrics.
	var got metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &got))

	require.Len(t, got.ScopeMetrics, 1)
	metrics := got.ScopeMetrics[0].Metrics
	var found bool
	for _, m := range metrics {
		if m.Name != (otelconv.SDKExporterOperationDuration{}).Name() {
			continue
		}
		found = true
		data := m.Data.(metricdata.Histogram[float64])
		require.NotEmpty(t, data.DataPoints)
		dp := data.DataPoints[0]
		_, ok := dp.Attributes.Value(otelconv.SDKExporterOperationDuration{}.AttrHTTPResponseStatusCode(0).Key)
		assert.False(t, ok, "should not report status code when the request fails before getting a response.")
	}
	assert.True(t, found, "expected to find operation duration metric")
}

func TestEndpointPath(t *testing.T) {
	pathCh := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pathCh <- r.RequestURI
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	testCases := []struct {
		name     string
		env      map[string]string
		options  []otlptracehttp.Option
		wantPath string
	}{
		{
			name:     "default",
			wantPath: "/v1/traces",
		},
		{
			name:     "endpoint URL without path",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL)},
			wantPath: "/",
		},
		{
			name:     "endpoint URL root",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/")},
			wantPath: "/",
		},
		{
			name:     "endpoint URL ordinary path",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/a/b")},
			wantPath: "/a/b",
		},
		{
			name:     "endpoint URL trailing slash",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/a/b/")},
			wantPath: "/a/b/",
		},
		{
			name:     "endpoint URL escaped slash",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/a%2Fb")},
			wantPath: "/a%2Fb",
		},
		{
			name:     "endpoint URL lowercase escaped slash",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/a%2fb/")},
			wantPath: "/a%2fb/",
		},
		{
			name:     "endpoint URL repeated slashes",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/a//b/")},
			wantPath: "/a//b/",
		},
		{
			name:     "endpoint URL repeated trailing slashes",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/a//")},
			wantPath: "/a//",
		},
		{
			name:     "endpoint URL encoded trailing slash",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/a%2F")},
			wantPath: "/a%2F",
		},
		{
			name:     "endpoint URL dot segments",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/a/../b/")},
			wantPath: "/a/../b/",
		},
		{
			name:     "endpoint URL encoded dot segments",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/a/%2e%2e/b")},
			wantPath: "/a/%2e%2e/b",
		},
		{
			name:     "endpoint URL encoded punctuation",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/a%25b%3Fc%23d")},
			wantPath: "/a%25b%3Fc%23d",
		},
		{
			name:     "endpoint URL encoded space",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/%20a%20")},
			wantPath: "/%20a%20",
		},
		{
			name:     "endpoint URL unicode",
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/%e2%98%83")},
			wantPath: "/%e2%98%83",
		},
		{
			name:     "signal endpoint without path",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL},
			wantPath: "/",
		},
		{
			name:     "signal endpoint root",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/"},
			wantPath: "/",
		},
		{
			name:     "signal endpoint ordinary path",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/a/b"},
			wantPath: "/a/b",
		},
		{
			name:     "signal endpoint ordinary trailing slash",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/a/b/"},
			wantPath: "/a/b/",
		},
		{
			name:     "signal endpoint escaped slash",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/a%2Fb"},
			wantPath: "/a%2Fb",
		},
		{
			name:     "signal endpoint trailing slash",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/a%2fb/"},
			wantPath: "/a%2fb/",
		},
		{
			name:     "signal endpoint repeated slashes",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/a//b/"},
			wantPath: "/a//b/",
		},
		{
			name:     "signal endpoint repeated trailing slashes",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/a//"},
			wantPath: "/a//",
		},
		{
			name:     "signal endpoint encoded trailing slash",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/a%2F"},
			wantPath: "/a%2F",
		},
		{
			name:     "signal endpoint dot segments",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/a/../b/"},
			wantPath: "/a/../b/",
		},
		{
			name:     "signal endpoint encoded dot segments",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/a/%2e%2e/b"},
			wantPath: "/a/%2e%2e/b",
		},
		{
			name:     "signal endpoint encoded punctuation",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/a%25b%3Fc%23d"},
			wantPath: "/a%25b%3Fc%23d",
		},
		{
			name:     "signal endpoint encoded space",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/%20a%20"},
			wantPath: "/%20a%20",
		},
		{
			name:     "signal endpoint unicode",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/%e2%98%83"},
			wantPath: "/%e2%98%83",
		},
		{
			name:     "generic endpoint without path",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL},
			wantPath: "/v1/traces",
		},
		{
			name:     "generic endpoint root",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/"},
			wantPath: "/v1/traces",
		},
		{
			name:     "generic endpoint ordinary base",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/a/b"},
			wantPath: "/a/b/v1/traces",
		},
		{
			name:     "generic endpoint ordinary trailing slash",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/a/b/"},
			wantPath: "/a/b/v1/traces",
		},
		{
			name:     "generic endpoint escaped slash",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/a%2Fb"},
			wantPath: "/a%2Fb/v1/traces",
		},
		{
			name:     "generic endpoint trailing slash",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/a%2fb/"},
			wantPath: "/a%2fb/v1/traces",
		},
		{
			name:     "generic endpoint encoded trailing slash",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/a%2F"},
			wantPath: "/a%2F/v1/traces",
		},
		{
			name:     "generic endpoint repeated slashes",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/a//b/"},
			wantPath: "/a//b/v1/traces",
		},
		{
			name:     "generic endpoint repeated trailing slashes",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/a//"},
			wantPath: "/a//v1/traces",
		},
		{
			name:     "generic endpoint dot segments",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/a/../b/"},
			wantPath: "/a/../b/v1/traces",
		},
		{
			name:     "generic endpoint encoded dot segments",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/a/%2e%2e/b"},
			wantPath: "/a/%2e%2e/b/v1/traces",
		},
		{
			name:     "generic endpoint encoded punctuation",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/a%25b%3Fc%23d"},
			wantPath: "/a%25b%3Fc%23d/v1/traces",
		},
		{
			name:     "generic endpoint encoded space",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/%20a%20"},
			wantPath: "/%20a%20/v1/traces",
		},
		{
			name:     "generic endpoint unicode",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL + "/%e2%98%83"},
			wantPath: "/%e2%98%83/v1/traces",
		},
		{
			name: "signal endpoint overrides generic endpoint",
			env: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT":        srv.URL + "/generic%2Fpath",
				"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/signal%2Fpath",
			},
			wantPath: "/signal%2Fpath",
		},
		{
			name:     "endpoint URL overrides environment",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/signal%2Fpath"},
			options:  []otlptracehttp.Option{otlptracehttp.WithEndpointURL(srv.URL + "/option%2Fpath")},
			wantPath: "/option%2Fpath",
		},
		{
			name:     "URL path literal percent escape",
			options:  []otlptracehttp.Option{otlptracehttp.WithURLPath("/a%2Fb")},
			wantPath: "/a%252Fb",
		},
		{
			name:     "URL path empty",
			options:  []otlptracehttp.Option{otlptracehttp.WithURLPath("")},
			wantPath: "/v1/traces",
		},
		{
			name:     "URL path dot",
			options:  []otlptracehttp.Option{otlptracehttp.WithURLPath(".")},
			wantPath: "/v1/traces",
		},
		{
			name:     "URL path trims spaces and adds leading slash",
			options:  []otlptracehttp.Option{otlptracehttp.WithURLPath(" a//../b/ ")},
			wantPath: "/a//../b/",
		},
		{
			name: "URL path overrides endpoint URL",
			options: []otlptracehttp.Option{
				otlptracehttp.WithEndpointURL(srv.URL + "/a%2Fb"),
				otlptracehttp.WithURLPath("/a/b"),
			},
			wantPath: "/a/b",
		},
		{
			name:     "URL path overrides environment",
			env:      map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": srv.URL + "/a%2Fb"},
			options:  []otlptracehttp.Option{otlptracehttp.WithURLPath("/a/b")},
			wantPath: "/a/b",
		},
		{
			name: "endpoint URL overrides URL path",
			options: []otlptracehttp.Option{
				otlptracehttp.WithURLPath("/literal%2Fpath"),
				otlptracehttp.WithEndpointURL(srv.URL + "/a%2Fb"),
			},
			wantPath: "/a%2Fb",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
			t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
			for name, value := range testCase.env {
				t.Setenv(name, value)
			}
			options := []otlptracehttp.Option{
				otlptracehttp.WithEndpoint(u.Host),
				otlptracehttp.WithInsecure(),
				otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
			}
			options = append(options, testCase.options...)
			ctx := t.Context()
			exporter, err := otlptracehttp.New(ctx, options...)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, exporter.Shutdown(context.WithoutCancel(ctx))) })
			require.NoError(t, exporter.ExportSpans(ctx, otlptracetest.SingleReadOnlySpan()))
			assert.Equal(t, testCase.wantPath, <-pathCh)
		})
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestTransientDisconnectRetries(t *testing.T) {
	for _, reset := range []bool{false, true} {
		name := "EOF"
		if reset {
			name = "Reset"
		}
		t.Run(name, func(t *testing.T) {
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				if attempts.Add(1) == 1 {
					conn, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					if reset {
						if tcp, ok := conn.(*net.TCPConn); ok {
							_ = tcp.SetLinger(0)
						}
					}
					_ = conn.Close()
					return
				}
				w.Header().Set("Content-Type", "application/x-protobuf")
				w.WriteHeader(http.StatusOK)
			}))
			t.Cleanup(srv.Close)

			client := otlptracehttp.NewClient(
				otlptracehttp.WithEndpointURL(srv.URL),
				otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
					Enabled:         true,
					InitialInterval: time.Millisecond,
					MaxInterval:     time.Millisecond,
					MaxElapsedTime:  100 * time.Millisecond,
				}),
			)
			require.NoError(t, client.Start(t.Context()))

			err := client.UploadTraces(t.Context(), []*tracepb.ResourceSpans{{ScopeSpans: []*tracepb.ScopeSpans{
				{Spans: []*tracepb.Span{{}}},
			}}})
			require.NoError(t, err)
			assert.Equal(t, int32(2), attempts.Load())
			require.NoError(t, client.Stop(t.Context()))
		})
	}
}

func TestHTTPClientTimeoutRetries(t *testing.T) {
	var attempts atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if attempts.Add(1) == 1 {
			// Outlive the client timeout so the first attempt fails with an
			// http.Client.Timeout error while the export context is live.
			<-release
			return
		}
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })

	client := otlptracehttp.NewClient(
		otlptracehttp.WithEndpointURL(srv.URL),
		otlptracehttp.WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond}),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
			Enabled:         true,
			InitialInterval: time.Millisecond,
			MaxInterval:     time.Millisecond,
			MaxElapsedTime:  time.Second,
		}),
	)
	require.NoError(t, client.Start(t.Context()))

	err := client.UploadTraces(t.Context(), []*tracepb.ResourceSpans{{ScopeSpans: []*tracepb.ScopeSpans{
		{Spans: []*tracepb.Span{{}}},
	}}})
	require.NoError(t, err)
	assert.Equal(t, int32(2), attempts.Load())
	require.NoError(t, client.Stop(t.Context()))
}
