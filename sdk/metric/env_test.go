// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"

	"go.opentelemetry.io/otel/internal/global"
)

func TestEnvDurationErrorRedaction(t *testing.T) {
	for _, key := range []string{envInterval, envTimeout} {
		for _, tc := range []struct{ name, value, category string }{
			{"syntax", "sentinel-credential", "expected integer milliseconds"},
			{"positive range", "9223372036854775808", "integer out of range"},
			{"negative range", "-9223372036854775809", "integer out of range"},
			{"duration overflow", "9223372036854775807", "duration overflows time.Duration"},
			{"non-positive", "-123456789", "non-positive duration"},
		} {
			t.Run(key+"/"+tc.name, func(t *testing.T) {
				t.Setenv(key, tc.value)
				var output string
				original := global.GetLogger()
				global.SetLogger(funcr.New(func(_, message string) { output += message }, funcr.Options{}))
				t.Cleanup(func() { global.SetLogger(original) })
				assert.Equal(t, time.Second, envDuration(key, time.Second))
				assert.Contains(t, output, key)
				assert.Contains(t, output, tc.category)
				assert.NotContains(t, output, tc.value)
			})
		}
	}
}

func TestEnvPositiveIntErrorRedaction(t *testing.T) {
	for _, tc := range []struct{ name, value, category string }{
		{"syntax", "sentinel-credential", "invalid integer"},
		{"range", "99999999999999999999", "integer out of range"},
		{"non-positive", "-123456789", "non-positive integer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envMaxExportBatchSize, tc.value)
			var output string
			original := global.GetLogger()
			global.SetLogger(funcr.New(func(_, message string) { output += message }, funcr.Options{}))
			t.Cleanup(func() { global.SetLogger(original) })
			assert.Equal(t, 0, envPositiveInt(envMaxExportBatchSize))
			assert.Contains(t, output, envMaxExportBatchSize)
			assert.Contains(t, output, tc.category)
			assert.NotContains(t, output, tc.value)
		})
	}
}
