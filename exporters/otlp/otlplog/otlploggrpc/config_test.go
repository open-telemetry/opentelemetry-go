// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlploggrpc

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc/internal/retry"
)

const (
	weakCertificate = `
-----BEGIN CERTIFICATE-----
MIIBhzCCASygAwIBAgIRANHpHgAWeTnLZpTSxCKs0ggwCgYIKoZIzj0EAwIwEjEQ
MA4GA1UEChMHb3RlbC1nbzAeFw0yMTA0MDExMzU5MDNaFw0yMTA0MDExNDU5MDNa
MBIxEDAOBgNVBAoTB290ZWwtZ28wWTATBgcqhkjOPQIBBggqhkjOPQMBBwNCAAS9
nWSkmPCxShxnp43F+PrOtbGV7sNfkbQ/kxzi9Ego0ZJdiXxkmv/C05QFddCW7Y0Z
sJCLHGogQsYnWJBXUZOVo2MwYTAOBgNVHQ8BAf8EBAMCB4AwEwYDVR0lBAwwCgYI
KwYBBQUHAwEwDAYDVR0TAQH/BAIwADAsBgNVHREEJTAjgglsb2NhbGhvc3SHEAAA
AAAAAAAAAAAAAAAAAAGHBH8AAAEwCgYIKoZIzj0EAwIDSQAwRgIhANwZVVKvfvQ/
1HXsTvgH+xTQswOwSSKYJ1cVHQhqK7ZbAiEAus8NxpTRnp5DiTMuyVmhVNPB+bVH
Lhnm4N/QDk5rek0=
-----END CERTIFICATE-----
`
	weakPrivateKey = `
-----BEGIN PRIVATE KEY-----
MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgN8HEXiXhvByrJ1zK
SFT6Y2l2KqDWwWzKf+t4CyWrNKehRANCAAS9nWSkmPCxShxnp43F+PrOtbGV7sNf
kbQ/kxzi9Ego0ZJdiXxkmv/C05QFddCW7Y0ZsJCLHGogQsYnWJBXUZOV
-----END PRIVATE KEY-----
`
)

func newTLSConf(cert, key []byte) (*tls.Config, error) {
	cp := x509.NewCertPool()
	if ok := cp.AppendCertsFromPEM(cert); !ok {
		return nil, errors.New("failed to append certificate to the cert pool")
	}
	crt, err := tls.X509KeyPair(cert, key)
	if err != nil {
		return nil, err
	}
	crts := []tls.Certificate{crt}
	return &tls.Config{RootCAs: cp, Certificates: crts}, nil
}

func TestNewConfig(t *testing.T) {
	orig := readFile
	readFile = func() func(name string) ([]byte, error) {
		index := map[string][]byte{
			"cert_path":    []byte(weakCertificate),
			"key_path":     []byte(weakPrivateKey),
			"invalid_cert": []byte("invalid certificate file."),
			"invalid_key":  []byte("invalid key file."),
		}
		return func(name string) ([]byte, error) {
			b, ok := index[name]
			if !ok {
				err := fmt.Errorf("file does not exist: %s", name)
				return nil, err
			}
			return b, nil
		}
	}()
	t.Cleanup(func() { readFile = orig })

	tlsCfg, err := newTLSConf([]byte(weakCertificate), []byte(weakPrivateKey))
	require.NoError(t, err, "testing TLS config")

	headers := map[string]string{"a": "A"}
	rc := retry.Config{}

	dialOptions := []grpc.DialOption{grpc.WithUserAgent("test-agent")}

	// Keep these placeholder URLs from being treated as documentation links.
	const (
		httpEndpointURL    = "http" + "://test:8080/path"
		httpsEndpointURL   = "https" + "://test:8080/path"
		httpsEndpointURL2  = "https" + "://test/path"
		ignoredEndpointURL = "http" + "://ignored:9090/alt"
	)

	testcases := []struct {
		name    string
		options []Option
		envars  map[string]string
		want    config
		errs    []string
	}{
		{
			name: "Defaults",
			want: config{
				endpoint: newSetting(defaultEndpoint),
				timeout:  newSetting(defaultTimeout),
				retryCfg: newSetting(defaultRetryCfg),
			},
		},
		{
			name: "Options",
			options: []Option{
				WithInsecure(),
				WithEndpoint("test"),
				WithEndpointURL(httpEndpointURL),
				WithReconnectionPeriod(time.Second),
				WithCompressor("gzip"),
				WithHeaders(headers),
				WithTLSCredentials(credentials.NewTLS(tlsCfg)),
				WithServiceConfig("{}"),
				WithDialOption(dialOptions...),
				WithGRPCConn(&grpc.ClientConn{}),
				WithMaxRequestSize(1),
				WithTimeout(2 * time.Second),
				WithRetry(RetryConfig(rc)),
			},
			want: config{
				endpoint:           newSetting("test:8080"),
				insecure:           newSetting(true),
				headers:            newSetting(headers),
				compression:        newSetting(GzipCompression),
				maxRequestSize:     newSetting(1),
				timeout:            newSetting(2 * time.Second),
				retryCfg:           newSetting(rc),
				gRPCCredentials:    newSetting(credentials.NewTLS(tlsCfg)),
				serviceConfig:      newSetting("{}"),
				reconnectionPeriod: newSetting(time.Second),
				gRPCConn:           newSetting(&grpc.ClientConn{}),
				dialOptions:        newSetting(dialOptions),
			},
		},
		{
			name: "WithEndpointURL",
			options: []Option{
				WithEndpointURL(httpEndpointURL),
			},
			want: config{
				endpoint: newSetting("test:8080"),
				insecure: newSetting(true),
				timeout:  newSetting(defaultTimeout),
				retryCfg: newSetting(defaultRetryCfg),
			},
		},
		{
			name: "EndpointPrecedence",
			options: []Option{
				WithEndpointURL(httpsEndpointURL),
				WithEndpoint("not-test:9090"),
				WithInsecure(),
			},
			want: config{
				endpoint: newSetting("not-test:9090"),
				insecure: newSetting(true),
				timeout:  newSetting(defaultTimeout),
				retryCfg: newSetting(defaultRetryCfg),
			},
		},
		{
			name: "EndpointURLPrecedence",
			options: []Option{
				WithEndpoint("not-test:9090"),
				WithInsecure(),
				WithEndpointURL(httpsEndpointURL),
			},
			want: config{
				endpoint: newSetting("test:8080"),
				insecure: newSetting(false),
				timeout:  newSetting(defaultTimeout),
				retryCfg: newSetting(defaultRetryCfg),
			},
		},
		{
			name: "WithEndpointURL secure when Environment Endpoint is set insecure",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "http://env.endpoint:8080/prefix",
			},
			options: []Option{
				WithEndpointURL(httpsEndpointURL),
			},
			want: config{
				endpoint: newSetting("test:8080"),
				insecure: newSetting(false),
				timeout:  newSetting(defaultTimeout),
				retryCfg: newSetting(defaultRetryCfg),
			},
		},
		{
			name: "LogEnvironmentVariables",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT":           "https://env.endpoint:8080/prefix",
				"OTEL_EXPORTER_OTLP_LOGS_HEADERS":            "a=A",
				"OTEL_EXPORTER_OTLP_LOGS_COMPRESSION":        "gzip",
				"OTEL_EXPORTER_OTLP_LOGS_TIMEOUT":            "15000",
				"OTEL_EXPORTER_OTLP_LOGS_CERTIFICATE":        "cert_path",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_CERTIFICATE": "cert_path",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_KEY":         "key_path",
			},
			want: config{
				endpoint:    newSetting("env.endpoint:8080"),
				insecure:    newSetting(false),
				tlsCfg:      newSetting(tlsCfg),
				headers:     newSetting(headers),
				compression: newSetting(GzipCompression),
				timeout:     newSetting(15 * time.Second),
				retryCfg:    newSetting(defaultRetryCfg),
			},
		},
		{
			name: "LogEndpointEnvironmentVariablesDefaultPath",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "http://env.endpoint",
			},
			want: config{
				endpoint: newSetting("env.endpoint"),
				insecure: newSetting(true),
				timeout:  newSetting(defaultTimeout),
				retryCfg: newSetting(defaultRetryCfg),
			},
		},
		{
			name: "OTLPEnvironmentVariables",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT":           "http://env.endpoint:8080/prefix",
				"OTEL_EXPORTER_OTLP_HEADERS":            "a=A",
				"OTEL_EXPORTER_OTLP_COMPRESSION":        "none",
				"OTEL_EXPORTER_OTLP_TIMEOUT":            "15000",
				"OTEL_EXPORTER_OTLP_CERTIFICATE":        "cert_path",
				"OTEL_EXPORTER_OTLP_CLIENT_CERTIFICATE": "cert_path",
				"OTEL_EXPORTER_OTLP_CLIENT_KEY":         "key_path",
			},
			want: config{
				endpoint:    newSetting("env.endpoint:8080"),
				insecure:    newSetting(true),
				tlsCfg:      newSetting(tlsCfg),
				headers:     newSetting(headers),
				compression: newSetting(NoCompression),
				timeout:     newSetting(15 * time.Second),
				retryCfg:    newSetting(defaultRetryCfg),
			},
		},
		{
			name: "OTLPEndpointEnvironmentVariablesDefaultPath",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT": "http://env.endpoint",
			},
			want: config{
				endpoint: newSetting("env.endpoint"),
				insecure: newSetting(true),
				timeout:  newSetting(defaultTimeout),
				retryCfg: newSetting(defaultRetryCfg),
			},
		},
		{
			name: "WithEndpointURL secure when Environment insecure is set false",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_INSECURE": "true",
			},
			options: []Option{
				WithEndpointURL(httpsEndpointURL),
			},
			want: config{
				endpoint: newSetting("test:8080"),
				insecure: newSetting(false),
				timeout:  newSetting(defaultTimeout),
				retryCfg: newSetting(defaultRetryCfg),
			},
		},
		{
			name: "EnvironmentVariablesPrecedence",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT":           ignoredEndpointURL,
				"OTEL_EXPORTER_OTLP_HEADERS":            "b=B",
				"OTEL_EXPORTER_OTLP_COMPRESSION":        "none",
				"OTEL_EXPORTER_OTLP_TIMEOUT":            "30000",
				"OTEL_EXPORTER_OTLP_CERTIFICATE":        "invalid_cert",
				"OTEL_EXPORTER_OTLP_CLIENT_CERTIFICATE": "invalid_cert",
				"OTEL_EXPORTER_OTLP_CLIENT_KEY":         "invalid_key",

				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT":           "https://env.endpoint:8080/path",
				"OTEL_EXPORTER_OTLP_LOGS_HEADERS":            "a=A",
				"OTEL_EXPORTER_OTLP_LOGS_COMPRESSION":        "gzip",
				"OTEL_EXPORTER_OTLP_LOGS_TIMEOUT":            "15000",
				"OTEL_EXPORTER_OTLP_LOGS_CERTIFICATE":        "cert_path",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_CERTIFICATE": "cert_path",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_KEY":         "key_path",
			},
			want: config{
				endpoint:    newSetting("env.endpoint:8080"),
				insecure:    newSetting(false),
				tlsCfg:      newSetting(tlsCfg),
				headers:     newSetting(headers),
				compression: newSetting(GzipCompression),
				timeout:     newSetting(15 * time.Second),
				retryCfg:    newSetting(defaultRetryCfg),
			},
		},
		{
			name: "OptionsPrecedence",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT":           ignoredEndpointURL,
				"OTEL_EXPORTER_OTLP_HEADERS":            "b=B",
				"OTEL_EXPORTER_OTLP_COMPRESSION":        "none",
				"OTEL_EXPORTER_OTLP_TIMEOUT":            "30000",
				"OTEL_EXPORTER_OTLP_CERTIFICATE":        "invalid_cert",
				"OTEL_EXPORTER_OTLP_CLIENT_CERTIFICATE": "invalid_cert",
				"OTEL_EXPORTER_OTLP_CLIENT_KEY":         "invalid_key",

				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT":           "https://env.endpoint:8080/prefix",
				"OTEL_EXPORTER_OTLP_LOGS_HEADERS":            "a=A",
				"OTEL_EXPORTER_OTLP_LOGS_COMPRESSION":        "gzip",
				"OTEL_EXPORTER_OTLP_LOGS_TIMEOUT":            "15000",
				"OTEL_EXPORTER_OTLP_LOGS_CERTIFICATE":        "cert_path",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_CERTIFICATE": "cert_path",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_KEY":         "key_path",
			},
			options: []Option{
				WithEndpoint("foo"),
				WithEndpointURL(httpsEndpointURL2),
				WithInsecure(),
				WithTLSCredentials(credentials.NewTLS(tlsCfg)),
				WithCompressor("gzip"),
				WithHeaders(headers),
				WithTimeout(time.Second),
				WithRetry(RetryConfig(rc)),
			},
			want: config{
				endpoint:        newSetting("test"),
				insecure:        newSetting(true),
				tlsCfg:          newSetting(tlsCfg),
				headers:         newSetting(headers),
				compression:     newSetting(GzipCompression),
				timeout:         newSetting(time.Second),
				retryCfg:        newSetting(rc),
				gRPCCredentials: newSetting(credentials.NewTLS(tlsCfg)),
			},
		},
		{
			name: "InvalidEnvironmentVariables",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT":           "%invalid",
				"OTEL_EXPORTER_OTLP_LOGS_HEADERS":            "invalid key=value",
				"OTEL_EXPORTER_OTLP_LOGS_COMPRESSION":        "xz",
				"OTEL_EXPORTER_OTLP_LOGS_TIMEOUT":            "100 seconds",
				"OTEL_EXPORTER_OTLP_LOGS_CERTIFICATE":        "invalid_cert",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_CERTIFICATE": "invalid_cert",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_KEY":         "invalid_key",
			},
			want: config{
				endpoint: newSetting(defaultEndpoint),
				timeout:  newSetting(defaultTimeout),
				retryCfg: newSetting(defaultRetryCfg),
			},
			errs: []string{
				`invalid value for OTEL_EXPORTER_OTLP_LOGS_ENDPOINT: invalid URL`,
				`failed to load TLS:`,
				`certificate not added`,
				`tls: failed to find any PEM data in certificate input`,
				`invalid value for OTEL_EXPORTER_OTLP_LOGS_HEADERS: invalid header key`,
				`invalid value for OTEL_EXPORTER_OTLP_LOGS_COMPRESSION: unknown compression`,
				`invalid value for OTEL_EXPORTER_OTLP_LOGS_TIMEOUT: invalid duration: expected integer milliseconds`,
			},
		},
		{
			name: "OptionEndpointURLWithoutScheme",
			options: []Option{
				WithEndpointURL("//env.endpoint:8080/prefix"),
			},
			want: config{
				endpoint: newSetting("env.endpoint:8080"),
				retryCfg: newSetting(defaultRetryCfg),
				timeout:  newSetting(defaultTimeout),
			},
		},
		{
			name: "EnvEndpointWithoutScheme",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "//env.endpoint:8080/prefix",
			},
			want: config{
				endpoint: newSetting("env.endpoint:8080"),
				retryCfg: newSetting(defaultRetryCfg),
				timeout:  newSetting(defaultTimeout),
			},
		},
		{
			name: "OptionEndpointURLSchemelessAuthorityWithPath",
			options: []Option{
				WithInsecure(),
				WithEndpointURL("//127.0.0.1:4317/prefix"),
			},
			want: config{
				endpoint: newSetting("127.0.0.1:4317"),
				insecure: newSetting(true),
				retryCfg: newSetting(defaultRetryCfg),
				timeout:  newSetting(defaultTimeout),
			},
		},
		{
			name: "LogEndpointSchemelessAuthorityWithPath",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "//127.0.0.1:4317/prefix",
				"OTEL_EXPORTER_OTLP_LOGS_INSECURE": "true",
			},
			want: config{
				endpoint: newSetting("127.0.0.1:4317"),
				insecure: newSetting(true),
				retryCfg: newSetting(defaultRetryCfg),
				timeout:  newSetting(defaultTimeout),
			},
		},
		{
			name: "OTLPEndpointSchemelessAuthorityWithPath",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT": "//127.0.0.1:4317/prefix",
				"OTEL_EXPORTER_OTLP_INSECURE": "true",
			},
			want: config{
				endpoint: newSetting("127.0.0.1:4317"),
				insecure: newSetting(true),
				retryCfg: newSetting(defaultRetryCfg),
				timeout:  newSetting(defaultTimeout),
			},
		},
		{
			name: "DefaultEndpointWithEnvInsecure",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_INSECURE": "true",
			},
			want: config{
				endpoint: newSetting(defaultEndpoint),
				insecure: newSetting(true),
				retryCfg: newSetting(defaultRetryCfg),
				timeout:  newSetting(defaultTimeout),
			},
		},
		{
			name: "EnvEndpointWithoutSchemeWithEnvInsecure",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "//env.endpoint:8080/prefix",
				"OTEL_EXPORTER_OTLP_LOGS_INSECURE": "true",
			},
			want: config{
				endpoint: newSetting("env.endpoint:8080"),
				insecure: newSetting(true),
				retryCfg: newSetting(defaultRetryCfg),
				timeout:  newSetting(defaultTimeout),
			},
		},
		{
			name: "OptionEndpointURLWithoutSchemeWithEnvInsecure",
			options: []Option{
				WithEndpointURL("//env.endpoint:8080/prefix"),
			},
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_INSECURE": "true",
			},
			want: config{
				endpoint: newSetting("env.endpoint:8080"),
				insecure: newSetting(true),
				retryCfg: newSetting(defaultRetryCfg),
				timeout:  newSetting(defaultTimeout),
			},
		},
		{
			name: "OptionEndpointWithEnvInsecure",
			options: []Option{
				WithEndpoint("env.endpoint:8080"),
			},
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_INSECURE": "true",
			},
			want: config{
				endpoint: newSetting("env.endpoint:8080"),
				insecure: newSetting(true),
				retryCfg: newSetting(defaultRetryCfg),
				timeout:  newSetting(defaultTimeout),
			},
		},
		{
			name: "with percent-encoded headers",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT":           "https://env.endpoint:8080/prefix",
				"OTEL_EXPORTER_OTLP_LOGS_HEADERS":            "user-id=42,user-name=alice%20smith",
				"OTEL_EXPORTER_OTLP_LOGS_COMPRESSION":        "gzip",
				"OTEL_EXPORTER_OTLP_LOGS_TIMEOUT":            "15000",
				"OTEL_EXPORTER_OTLP_LOGS_CERTIFICATE":        "cert_path",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_CERTIFICATE": "cert_path",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_KEY":         "key_path",
			},
			want: config{
				endpoint:    newSetting("env.endpoint:8080"),
				insecure:    newSetting(false),
				tlsCfg:      newSetting(tlsCfg),
				headers:     newSetting(map[string]string{"user-id": "42", "user-name": "alice smith"}),
				compression: newSetting(GzipCompression),
				timeout:     newSetting(15 * time.Second),
				retryCfg:    newSetting(defaultRetryCfg),
			},
		},
		{
			name: "with invalid header key",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT":           "https://env.endpoint:8080/prefix",
				"OTEL_EXPORTER_OTLP_LOGS_HEADERS":            "valid-key=value,invalid key=value",
				"OTEL_EXPORTER_OTLP_LOGS_COMPRESSION":        "gzip",
				"OTEL_EXPORTER_OTLP_LOGS_TIMEOUT":            "15000",
				"OTEL_EXPORTER_OTLP_LOGS_CERTIFICATE":        "cert_path",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_CERTIFICATE": "cert_path",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_KEY":         "key_path",
			},
			want: config{
				endpoint:    newSetting("env.endpoint:8080"),
				insecure:    newSetting(false),
				tlsCfg:      newSetting(tlsCfg),
				compression: newSetting(GzipCompression),
				timeout:     newSetting(15 * time.Second),
				retryCfg:    newSetting(defaultRetryCfg),
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for key, value := range tc.envars {
				t.Setenv(key, value)
			}

			var err error
			t.Cleanup(func(orig otel.ErrorHandler) func() {
				otel.SetErrorHandler(otel.ErrorHandlerFunc(func(e error) {
					err = errors.Join(err, e)
				}))
				return func() { otel.SetErrorHandler(orig) }
			}(otel.GetErrorHandler()))
			c := newConfig(tc.options)
			if !tc.want.maxRequestSize.Set {
				tc.want.maxRequestSize = newSetting(64 * 1024 * 1024)
			}

			// Do not compare pointer values.
			assertTLSConfig(t, tc.want.tlsCfg, c.tlsCfg)
			var emptyTLS setting[*tls.Config]
			c.tlsCfg, tc.want.tlsCfg = emptyTLS, emptyTLS

			assert.Equal(t, tc.want, c)

			for _, errMsg := range tc.errs {
				assert.ErrorContains(t, err, errMsg)
			}
		})
	}
}

func TestEndpointURLResolverSecurity(t *testing.T) {
	for _, target := range []string{"dns:///collector:4317", "//collector:4317/path"} {
		for _, insecure := range []bool{false, true} {
			cfg := config{insecure: newSetting(insecure)}
			cfg = WithEndpointURL(target).applyOption(cfg)
			assert.Equal(t, newSetting(insecure), cfg.insecure)
		}
	}
}

func TestNewConfigUnixEndpoint(t *testing.T) {
	// Keep these placeholder URLs from being treated as documentation links.
	const (
		httpsGeneral = "https" + "://general:4317"
		httpsLogs    = "https" + "://logs:4317"
		httpsOption  = "https" + "://option:4317"
	)
	for _, scheme := range []string{"unix", "unix-abstract"} {
		t.Run(scheme, func(t *testing.T) {
			target := scheme + ":///otel.sock"
			testcases := []struct {
				name     string
				endpoint string
				logs     string
				options  []Option
				want     string
				insecure bool
			}{
				{
					name:     "GeneralEnvironment",
					endpoint: target,
					want:     target,
					insecure: true,
				},
				{
					name:     "LogsEnvironment",
					logs:     target,
					want:     target,
					insecure: true,
				},
				{
					name:     "WithEndpointURL",
					options:  []Option{WithEndpointURL(target)},
					want:     target,
					insecure: true,
				},
				{
					name:     "LogsUnixOverridesGeneralHTTPS",
					endpoint: httpsGeneral,
					logs:     target,
					want:     target,
					insecure: true,
				},
				{
					name:     "LogsHTTPSOverridesGeneralUnix",
					endpoint: target,
					logs:     httpsLogs,
					want:     "logs:4317",
					insecure: false,
				},
				{
					name:     "OptionUnixOverridesEnvironmentHTTPS",
					endpoint: httpsGeneral,
					logs:     httpsLogs,
					options:  []Option{WithEndpointURL(target)},
					want:     target,
					insecure: true,
				},
				{
					name:     "OptionHTTPSOverridesEnvironmentUnix",
					endpoint: target,
					logs:     target,
					options:  []Option{WithEndpointURL(httpsOption)},
					want:     "option:4317",
					insecure: false,
				},
			}
			for _, tc := range testcases {
				t.Run(tc.name, func(t *testing.T) {
					t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tc.endpoint)
					t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", tc.logs)
					t.Setenv("OTEL_EXPORTER_OTLP_INSECURE", "")
					t.Setenv("OTEL_EXPORTER_OTLP_LOGS_INSECURE", "")

					cfg := newConfig(tc.options)
					assert.Equal(t, newSetting(tc.want), cfg.endpoint, "endpoint")
					assert.Equal(t, newSetting(tc.insecure), cfg.insecure, "insecure")
				})
			}
		})
	}
}

func assertTLSConfig(t *testing.T, want, got setting[*tls.Config]) {
	t.Helper()

	assert.Equal(t, want.Set, got.Set, "setting Set")
	if !want.Set {
		return
	}

	if want.Value == nil {
		assert.Nil(t, got.Value, "*tls.Config")
		return
	}
	require.NotNil(t, got.Value, "*tls.Config")

	if want.Value.RootCAs == nil {
		assert.Nil(t, got.Value.RootCAs, "*tls.Config.RootCAs")
	} else if assert.NotNil(t, got.Value.RootCAs, "RootCAs") {
		assert.True(t, want.Value.RootCAs.Equal(got.Value.RootCAs), "RootCAs equal")
	}
	assert.Equal(t, want.Value.Certificates, got.Value.Certificates, "Certificates")
}

func TestConvHeaders(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    map[string]string
		wantErr bool
	}{
		{
			name:    "simple test",
			value:   "userId=alice",
			want:    map[string]string{"userId": "alice"},
			wantErr: false,
		},
		{
			name:    "simple test with spaces",
			value:   " userId = alice  ",
			want:    map[string]string{"userId": "alice"},
			wantErr: false,
		},
		{
			name:    "simple header conforms to RFC 3986 spec",
			value:   " userId = alice+test ",
			want:    map[string]string{"userId": "alice+test"},
			wantErr: false,
		},
		{
			name:  "multiple headers encoded",
			value: "userId=alice,serverNode=DF%3A28,isProduction=false",
			want: map[string]string{
				"userId":       "alice",
				"serverNode":   "DF:28",
				"isProduction": "false",
			},
			wantErr: false,
		},
		{
			name:  "multiple headers encoded per RFC 3986 spec",
			value: "userId=alice+test,serverNode=DF%3A28,isProduction=false,namespace=localhost/test",
			want: map[string]string{
				"userId":       "alice+test",
				"serverNode":   "DF:28",
				"isProduction": "false",
				"namespace":    "localhost/test",
			},
			wantErr: false,
		},
		{
			name:    "invalid headers format",
			value:   "userId:alice",
			want:    map[string]string{},
			wantErr: true,
		},
		{
			name:  "invalid key",
			value: "%XX=missing,userId=alice",
			want: map[string]string{
				"userId": "alice",
			},
			wantErr: true,
		},
		{
			name:  "invalid value",
			value: "missing=%XX,userId=alice",
			want: map[string]string{
				"userId": "alice",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			keyValues, err := convHeaders(tt.value)
			assert.Equal(t, tt.want, keyValues)

			if tt.wantErr {
				assert.Error(t, err, "expected an error but got nil")
			} else {
				assert.NoError(t, err, "expected no error but got one")
			}
		})
	}
}

func TestConvHeadersPreservesEncodedWhitespace(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  map[string]string
	}{
		{
			name:  "encoded surrounding spaces",
			value: "a=%20one%20",
			want:  map[string]string{"a": " one "},
		},
		{
			name:  "encoded tab and non-ascii whitespace",
			value: "b=%09tab%09,c=%C2%A0nbsp%C2%A0",
			want:  map[string]string{"b": "\ttab\t", "c": "\u00a0nbsp\u00a0"},
		},
		{
			name:  "raw surrounding whitespace is trimmed",
			value: " d = raw ",
			want:  map[string]string{"d": "raw"},
		},
		{
			name:  "plus signs are preserved",
			value: "e=a+b",
			want:  map[string]string{"e": "a+b"},
		},
		{
			name:  "empty value",
			value: "f=",
			want:  map[string]string{"f": ""},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := convHeaders(tt.value)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConvCompressionIsCaseInsensitive(t *testing.T) {
	tests := []struct {
		in      string
		want    Compression
		wantErr string
	}{
		{in: "gzip", want: GzipCompression},
		{in: "GZIP", want: GzipCompression},
		{in: "GZip", want: GzipCompression},
		{in: "none", want: NoCompression},
		{in: "NONE", want: NoCompression},
		{in: "NoNe", want: NoCompression},
		{in: "", want: NoCompression},
		{in: "xz", wantErr: "unknown compression"},
		{in: "GZIP ", wantErr: "unknown compression"},
	}
	for _, tc := range tests {
		got, err := convCompression(tc.in)
		if tc.wantErr != "" {
			if err == nil {
				t.Errorf("convCompression(%q) = %v, want error", tc.in, got)
				continue
			}
			// The diagnostic must quote what the caller wrote, not the folded
			// form, so an operator can find the value they actually set.
			if err.Error() != tc.wantErr {
				t.Errorf("convCompression(%q) error = %q, want %q", tc.in, err, tc.wantErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("convCompression(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("convCompression(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}

func TestLoadInsecureFromEnv(t *testing.T) {
	const (
		logsKey    = "OTEL_EXPORTER_OTLP_LOGS_INSECURE"
		genericKey = "OTEL_EXPORTER_OTLP_INSECURE"
	)

	tests := []struct {
		name string
		logs string
		gen  string
		want bool
		set  bool
	}{
		{name: "logs true", logs: "true", want: true, set: true},
		{name: "logs case-insensitive true", logs: "TRUE", want: true, set: true},
		{name: "logs false suppresses generic true", logs: "false", gen: "true", set: true},
		{
			// The defect: an invalid signal-specific value used to fall through
			// to the generic variable, turning a value the specification says
			// must resolve to false into true.
			name: "invalid logs resolves false and does not fall through",
			logs: "invalid", gen: "true", want: false, set: true,
		},
		{name: "invalid logs with numeric value", logs: "1", gen: "true", want: false, set: true},
		{name: "invalid generic resolves false", gen: "invalid", want: false, set: true},
		{name: "generic is used when logs is empty", gen: "true", want: true, set: true},
		{name: "nothing set leaves the setting unset"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(logsKey, tc.logs)
			t.Setenv(genericKey, tc.gen)

			got := loadInsecureFromEnv(envInsecure)(setting[bool]{})
			if got.Set != tc.set {
				t.Errorf("Set = %v, want %v", got.Set, tc.set)
			}
			if got.Value != tc.want {
				t.Errorf("Value = %v, want %v", got.Value, tc.want)
			}
		})
	}

	t.Run("an explicit option has precedence", func(t *testing.T) {
		t.Setenv(logsKey, "invalid")
		got := loadInsecureFromEnv(envInsecure)(newSetting(false))
		if !got.Set || got.Value {
			t.Errorf("got set=%v value=%v, want the passed setting untouched", got.Set, got.Value)
		}
	})
}

func TestLoadEnvTLSClientCertKeyResolvedIndependently(t *testing.T) {
	orig := readFile
	readFile = func(name string) ([]byte, error) {
		index := map[string][]byte{
			"cert_path":    []byte(weakCertificate),
			"key_path":     []byte(weakPrivateKey),
			"ca_path":      []byte(weakCertificate),
			"invalid_cert": []byte("invalid certificate file."),
			"invalid_key":  []byte("invalid key file."),
		}
		if b, ok := index[name]; ok {
			return b, nil
		}
		return nil, fmt.Errorf("file does not exist: %s", name)
	}
	t.Cleanup(func() { readFile = orig })

	crt, err := tls.X509KeyPair([]byte(weakCertificate), []byte(weakPrivateKey))
	require.NoError(t, err, "testing TLS key pair")
	wantTLS := &tls.Config{Certificates: []tls.Certificate{crt}}

	testCases := []struct {
		name    string
		envars  map[string]string
		wantSet bool
		wantCA  bool
		errs    []string
	}{
		{
			name: "GenericCertificateWithLogsKey",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_CLIENT_CERTIFICATE": "cert_path",
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_KEY":    "key_path",
			},
			wantSet: true,
		},
		{
			name: "LogsCertificateWithGenericKey",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_CERTIFICATE": "cert_path",
				"OTEL_EXPORTER_OTLP_CLIENT_KEY":              "key_path",
			},
			wantSet: true,
		},
		{
			name: "LogsCertificateOverridesGenericPair",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_CERTIFICATE": "invalid_cert",
				"OTEL_EXPORTER_OTLP_CLIENT_CERTIFICATE":      "cert_path",
				"OTEL_EXPORTER_OTLP_CLIENT_KEY":              "key_path",
			},
			wantSet: false,
			errs:    []string{"failed to load TLS"},
		},
		{
			name: "LogsKeyOverridesGenericPair",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_KEY":    "invalid_key",
				"OTEL_EXPORTER_OTLP_CLIENT_CERTIFICATE": "cert_path",
				"OTEL_EXPORTER_OTLP_CLIENT_KEY":         "key_path",
			},
			wantSet: false,
			errs:    []string{"failed to load TLS"},
		},
		{
			name: "MissingCertificateFile",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_CLIENT_CERTIFICATE": "missing_cert",
				"OTEL_EXPORTER_OTLP_CLIENT_KEY":         "key_path",
			},
			wantSet: false,
			errs:    []string{"failed to load TLS"},
		},
		{
			name: "LogsCertificateWithoutKey",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_CLIENT_CERTIFICATE": "cert_path",
			},
			wantSet: false,
			errs:    []string{"both certificate and key are required"},
		},
		{
			name: "GenericKeyWithoutCertificate",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_CLIENT_KEY": "key_path",
			},
			wantSet: false,
			errs:    []string{"both certificate and key are required"},
		},
		{
			name: "LoneKeyKeepsRootCA",
			envars: map[string]string{
				"OTEL_EXPORTER_OTLP_CERTIFICATE": "ca_path",
				"OTEL_EXPORTER_OTLP_CLIENT_KEY":  "key_path",
			},
			wantSet: true,
			wantCA:  true,
			errs:    []string{"both certificate and key are required"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.envars {
				t.Setenv(k, v)
			}

			var got error
			origHandler := otel.GetErrorHandler()
			otel.SetErrorHandler(otel.ErrorHandlerFunc(func(e error) {
				got = errors.Join(got, e)
			}))
			t.Cleanup(func() { otel.SetErrorHandler(origHandler) })

			c := newConfig(nil)
			assert.Equal(t, tc.wantSet, c.tlsCfg.Set)
			switch {
			case tc.wantCA:
				require.NotNil(t, c.tlsCfg.Value)
				assert.Empty(t, c.tlsCfg.Value.Certificates)
				assert.NotNil(t, c.tlsCfg.Value.RootCAs)
			case tc.wantSet:
				assert.Equal(t, wantTLS, c.tlsCfg.Value)
			}
			if len(tc.errs) == 0 {
				assert.NoError(t, got)
			} else {
				require.Error(t, got)
			}
			for _, e := range tc.errs {
				assert.Contains(t, got.Error(), e)
			}
		})
	}
}

func TestLoadInsecureFromEnvReportsInvalidValue(t *testing.T) {
	const (
		logsKey    = "OTEL_EXPORTER_OTLP_LOGS_INSECURE"
		genericKey = "OTEL_EXPORTER_OTLP_INSECURE"
	)

	var (
		mu      sync.Mutex
		handled []error
	)
	t.Cleanup(func(orig otel.ErrorHandler) func() {
		otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
			mu.Lock()
			defer mu.Unlock()
			handled = append(handled, err)
		}))
		return func() { otel.SetErrorHandler(orig) }
	}(otel.GetErrorHandler()))

	tests := []struct {
		name    string
		logs    string
		gen     string
		wantErr string
	}{
		{
			name:    "invalid logs value is reported and does not fall through",
			logs:    "invalid",
			gen:     "true",
			wantErr: `invalid OTEL_EXPORTER_OTLP_LOGS_INSECURE value "invalid": expected "true" or "false", using false`,
		},
		{
			name:    "invalid generic value is reported",
			gen:     "invalid",
			wantErr: `invalid OTEL_EXPORTER_OTLP_INSECURE value "invalid": expected "true" or "false", using false`,
		},
		{name: "valid values are not reported", logs: "true", gen: "false"},
		{name: "unset values are not reported"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mu.Lock()
			handled = nil
			mu.Unlock()

			t.Setenv(logsKey, tc.logs)
			t.Setenv(genericKey, tc.gen)
			loadInsecureFromEnv(envInsecure)(setting[bool]{})

			mu.Lock()
			defer mu.Unlock()

			if tc.wantErr == "" {
				if len(handled) != 0 {
					t.Fatalf("expected no reported errors, got %d: %v", len(handled), handled)
				}
				return
			}
			if len(handled) != 1 {
				t.Fatalf("expected exactly one reported error, got %d: %v", len(handled), handled)
			}
			if got := handled[0].Error(); got != tc.wantErr {
				t.Fatalf("reported error = %q, want %q", got, tc.wantErr)
			}
		})
	}
}

func TestConvDurationRejectsInvalidTimeouts(t *testing.T) {
	for _, s := range []string{"-1", "-1000", "9223372036855"} {
		_, err := convDuration(s)
		assert.Error(t, err, s)
	}

	d, err := convDuration("0")
	require.NoError(t, err)
	assert.Equal(t, time.Duration(0), d)

	d, err = convDuration("1500")
	require.NoError(t, err)
	assert.Equal(t, 1500*time.Millisecond, d)

	d, err = convDuration("9223372036854")
	require.NoError(t, err)
	assert.Equal(t, time.Duration(9223372036854)*time.Millisecond, d)
}

func TestWithTimeoutNegativeIgnored(t *testing.T) {
	// Clear inherited timeout env vars so the default-timeout assertion
	// below is not polluted by whatever the developer or CI may have exported.
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_TIMEOUT", "")

	var diags []error
	prev := otel.GetErrorHandler()
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { diags = append(diags, err) }))
	defer otel.SetErrorHandler(prev)

	c := newConfig([]Option{WithTimeout(-time.Second)})
	assert.Equal(t, defaultTimeout, c.timeout.Value)
	assert.Len(t, diags, 1)

	diags = nil
	c = newConfig([]Option{WithTimeout(5 * time.Second)})
	assert.Equal(t, 5*time.Second, c.timeout.Value)
	assert.Empty(t, diags)
}
