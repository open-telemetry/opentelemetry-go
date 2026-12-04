// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package env

import (
	"testing"

	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"

	"go.opentelemetry.io/otel/internal/global"
)

func TestInvalidIntegerRedaction(t *testing.T) {
	const (
		key    = "OTEL_BSP_MAX_QUEUE_SIZE"
		secret = "sentinel-credential"
	)
	t.Setenv(key, secret)

	var output string
	original := global.GetLogger()
	global.SetLogger(funcr.New(func(_, args string) { output += args }, funcr.Options{Verbosity: 4}))
	t.Cleanup(func() { global.SetLogger(original) })

	assert.Equal(t, 7, IntEnvOr(key, 7))
	assert.Equal(t, 7, firstInt(7, key))
	assert.Contains(t, output, key)
	assert.NotContains(t, output, secret)
}
