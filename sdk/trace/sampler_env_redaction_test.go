// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package trace

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSamplerFromEnvErrorRedaction(t *testing.T) {
	const secret = "sentinel-credential"
	for _, tc := range []struct{ name, sampler, arg, category string }{
		{"unsupported sampler", secret, "", "unsupported sampler"},
		{"invalid arg", "traceidratio", secret, "parsing sampler argument"},
		{"invalid parent based arg", "parentbased_traceidratio", secret, "parsing sampler argument"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tracesSamplerKey, tc.sampler)
			t.Setenv(tracesSamplerArgKey, tc.arg)
			_, err := samplerFromEnv()
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.category)
			for e := err; e != nil; e = errors.Unwrap(e) {
				assert.NotContains(t, e.Error(), secret)
				assert.NotContains(t, fmt.Sprintf("%#v", e), secret)
			}
		})
	}
}
