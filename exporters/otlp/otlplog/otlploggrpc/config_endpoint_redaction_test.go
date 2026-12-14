// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package otlploggrpc

import (
	"testing"

	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"

	"go.opentelemetry.io/otel/internal/global"
)

func TestWithEndpointURLRedaction(t *testing.T) {
	const secret = "sentinel-credential"
	var output string
	original := global.GetLogger()
	global.SetLogger(funcr.New(func(_, message string) { output += message }, funcr.Options{}))
	t.Cleanup(func() { global.SetLogger(original) })
	_ = WithEndpointURL("https://user:" + secret + "@localhost/%XX")
	assert.Contains(t, output, "invalid URL")
	assert.NotContains(t, output, secret)
}
