// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlpmetricgrpc

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc/internal/oconf"
)

func TestCompressorToCompression(t *testing.T) {
	tests := []struct {
		compressor string
		want       oconf.Compression
		wantErr    bool
	}{
		{"gzip", oconf.GzipCompression, false},
		{"none", oconf.NoCompression, false},
		{"", oconf.NoCompression, false},
		{"sentinel-credential", oconf.NoCompression, true},
	}
	for _, tc := range tests {
		t.Run(tc.compressor, func(t *testing.T) {
			var errs []error
			orig := otel.GetErrorHandler()
			otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { errs = append(errs, err) }))
			t.Cleanup(func() { otel.SetErrorHandler(orig) })

			assert.Equal(t, tc.want, compressorToCompression(tc.compressor))
			if tc.wantErr {
				require.Len(t, errs, 1)
				assert.NotContains(t, errs[0].Error(), "sentinel-credential")
			} else {
				assert.Empty(t, errs)
			}
		})
	}
}
