// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlploggrpc

import (
	"bytes"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
)

func TestEnvironmentErrorRedaction(t *testing.T) {
	const secret = "sentinel-credential"
	for _, prefix := range []string{"OTEL_EXPORTER_OTLP_", "OTEL_EXPORTER_OTLP_LOGS_"} {
		for _, tc := range []struct{ name, suffix, value, category string }{
			{"invalid key", "HEADERS", "invalid " + secret + "=value", "invalid header key"},
			{"missing separator", "HEADERS", secret, "missing key=value separator"},
			{"invalid escape", "HEADERS", "authorization=" + secret + "%XX", "invalid header value"},
			{"invalid endpoint", "ENDPOINT", "https://user:" + secret + "@localhost/%XX", "invalid URL"},
			{"invalid compression", "COMPRESSION", secret, "unknown compression"},
			{"invalid insecure", "INSECURE", secret, "invalid boolean"},
			{"invalid timeout", "TIMEOUT", secret, "invalid duration"},
		} {
			t.Run(prefix+tc.name, func(t *testing.T) {
				for _, suffix := range []string{"HEADERS", "ENDPOINT", "COMPRESSION", "INSECURE", "TIMEOUT"} {
					t.Setenv("OTEL_EXPORTER_OTLP_"+suffix, "")
					t.Setenv("OTEL_EXPORTER_OTLP_LOGS_"+suffix, "")
				}
				key := prefix + tc.suffix
				t.Setenv(key, tc.value)
				var handled []error
				original := otel.GetErrorHandler()
				otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { handled = append(handled, err) }))
				t.Cleanup(func() { otel.SetErrorHandler(original) })
				_ = newConfig(nil)
				require.NotEmpty(t, handled)
				for _, err := range handled {
					assert.Contains(t, err.Error(), key)
					assert.Contains(t, err.Error(), tc.category)
					assert.NotContains(t, err.Error(), secret)
				}

				cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestEnvironmentErrorRedactionStderr$")
				cmd.Env = append(os.Environ(), "OTEL_TEST_REDACTION_CHILD=1")
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				require.NoError(t, cmd.Run())
				assert.Contains(t, stderr.String(), key)
				assert.Contains(t, stderr.String(), tc.category)
				assert.NotContains(t, stderr.String(), secret)
			})
		}
	}
}

func TestEnvironmentErrorRedactionStderr(t *testing.T) {
	if os.Getenv("OTEL_TEST_REDACTION_CHILD") != "1" {
		t.Skip("subprocess only")
	}
	_ = newConfig(nil)
}

func TestWithHeadersDropsInvalidKeys(t *testing.T) {
	const secret = "sentinel-credential"
	var handled []error
	original := otel.GetErrorHandler()
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { handled = append(handled, err) }))
	t.Cleanup(func() { otel.SetErrorHandler(original) })

	cfg := newConfig([]Option{WithHeaders(map[string]string{"valid": "v", secret + " key": "v"})})
	assert.Equal(t, map[string]string{"valid": "v"}, cfg.headers.Value)

	require.Len(t, handled, 1)
	assert.Contains(t, handled[0].Error(), "invalid header key")
	assert.NotContains(t, handled[0].Error(), secret)
}

func TestHeadersRejectKeysInvalidForGRPC(t *testing.T) {
	const secret = "sentinel-credential"
	var handled []error
	original := otel.GetErrorHandler()
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { handled = append(handled, err) }))
	t.Cleanup(func() { otel.SetErrorHandler(original) })

	// Valid HTTP header names that gRPC metadata rejects.
	// U+212A (Kelvin sign) lowercases to the ASCII "k".
	for _, key := range []string{secret + "%", secret + "!", "\u212A" + secret} {
		handled = nil
		cfg := newConfig([]Option{WithHeaders(map[string]string{"valid": "v", key: "v"})})
		assert.Equal(t, map[string]string{"valid": "v"}, cfg.headers.Value)
		require.Len(t, handled, 1)
		assert.Contains(t, handled[0].Error(), "invalid header key")
		assert.NotContains(t, handled[0].Error(), secret)

		_, err := convHeaders("valid=v," + key + "=v")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid header key")
		assert.NotContains(t, err.Error(), secret)
	}
}

func TestHeadersAcceptUppercaseASCIIForGRPC(t *testing.T) {
	cfg := newConfig([]Option{WithHeaders(map[string]string{"Valid-UPPER": "v"})})
	assert.Equal(t, map[string]string{"Valid-UPPER": "v"}, cfg.headers.Value)

	headers, err := convHeaders("Valid-UPPER=v")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"Valid-UPPER": "v"}, headers)
}
