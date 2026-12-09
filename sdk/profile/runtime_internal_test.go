// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package profile

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRuntimeProducerAllocsBaselineInvariants(t *testing.T) {
	t.Run("missing_baseline_omits_allocs_scope_instead_of_cumulative", func(t *testing.T) {
		rp := NewRuntimeProducer(
			WithoutHeapProfile(),
			WithoutGoroutineProfile(),
		)
		t.Cleanup(func() { require.NoError(t, rp.Shutdown(t.Context())) })

		require.NotNil(t, rp.prevAllocs, "NewRuntimeProducer must capture initial allocs baseline")

		// Simulate an initial baseline capture failure by clearing prevAllocs.
		rp.prevAllocs = nil

		sink1 := make([][]byte, 64)
		for i := range sink1 {
			sink1[i] = make([]byte, 32*1024)
		}
		runtime.GC()

		// First Produce without a baseline must store the snapshot as baseline
		// and omit the allocs scope rather than emitting cumulative counts.
		sps, err := rp.Produce(t.Context())
		runtime.KeepAlive(sink1)
		require.NoError(t, err)
		assert.Empty(t, sps, "allocs scope must be omitted when establishing a missing baseline")
		require.NotNil(t, rp.prevAllocs)

		// Subsequent allocations and Produce emit the interval delta.
		sink2 := make([][]byte, 64)
		for i := range sink2 {
			sink2[i] = make([]byte, 32*1024)
		}
		runtime.GC()

		sps, err = rp.Produce(t.Context())
		runtime.KeepAlive(sink2)
		require.NoError(t, err)
		require.Len(t, sps, 1)
		assert.Equal(t, "go.opentelemetry.io/otel/sdk/profile/runtime/allocs", sps[0].Scope.Name)
		assert.Positive(t, sps[0].Profiles[0].Duration)

		require.NoError(t, rp.Shutdown(t.Context()))
		assert.Nil(t, rp.prevAllocs, "Shutdown must release retained allocs baseline")
	})

	t.Run("without_allocs_skips_baseline_capture_and_retention", func(t *testing.T) {
		rp := NewRuntimeProducer(
			WithoutAllocsProfile(),
			WithoutGoroutineProfile(),
		)
		t.Cleanup(func() { require.NoError(t, rp.Shutdown(t.Context())) })

		assert.Nil(t, rp.prevAllocs)
		_, err := rp.Produce(t.Context())
		require.NoError(t, err)
		assert.Nil(t, rp.prevAllocs)
	})
}
