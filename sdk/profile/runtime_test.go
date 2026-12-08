// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package profile_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"runtime"
	runtimepprof "runtime/pprof"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/sdk/profile"
	"go.opentelemetry.io/otel/sdk/profile/profiledata"
)

func TestRuntimeProducerDefaultProfiles(t *testing.T) {
	rp := profile.NewRuntimeProducer(nil)
	t.Cleanup(func() { require.NoError(t, rp.Shutdown(t.Context())) })

	// Retain allocations across a GC cycle so both heap inuse and allocs
	// profiles always have observable samples.
	sink := make([][]byte, 0, 64)
	for range 64 {
		sink = append(sink, make([]byte, 32*1024))
	}
	runtime.GC()

	sps, err := rp.Produce(t.Context())
	runtime.KeepAlive(sink)
	require.NoError(t, err)

	scopes := make(map[string]profiledata.ScopeProfiles, len(sps))
	for _, sp := range sps {
		scopes[sp.Scope.Name] = sp
	}

	assert.Contains(t, scopes, "go.opentelemetry.io/otel/sdk/profile/runtime/heap")
	assert.Contains(t, scopes, "go.opentelemetry.io/otel/sdk/profile/runtime/allocs")
	assert.Contains(t, scopes, "go.opentelemetry.io/otel/sdk/profile/runtime/goroutine")
	assert.NotContains(t, scopes, "go.opentelemetry.io/otel/sdk/profile/runtime/cpu")

	heapSP := scopes["go.opentelemetry.io/otel/sdk/profile/runtime/heap"]
	require.NotEmpty(t, heapSP.Profiles)
	assert.Equal(t, profiledata.ValueType{Type: "inuse_space", Unit: "bytes"}, heapSP.Profiles[0].SampleType)
	assert.Zero(t, heapSP.Profiles[0].Duration)

	allocsSP := scopes["go.opentelemetry.io/otel/sdk/profile/runtime/allocs"]
	require.NotEmpty(t, allocsSP.Profiles)
	assert.Equal(t, profiledata.ValueType{Type: "alloc_space", Unit: "bytes"}, allocsSP.Profiles[0].SampleType)
	assert.Positive(t, allocsSP.Profiles[0].Duration)

	goroutineSP := scopes["go.opentelemetry.io/otel/sdk/profile/runtime/goroutine"]
	require.Len(t, goroutineSP.Profiles, 1)
	assert.Equal(t, profiledata.ValueType{Type: "goroutine", Unit: "count"}, goroutineSP.Profiles[0].SampleType)
	assert.Zero(t, goroutineSP.Profiles[0].Duration)
}

func TestRuntimeProducerDisableOptionsAndCancellation(t *testing.T) {
	rp := profile.NewRuntimeProducer(
		profile.WithoutHeapProfile(),
		profile.WithoutAllocsProfile(),
		profile.WithoutGoroutineProfile(),
	)
	t.Cleanup(func() { require.NoError(t, rp.Shutdown(t.Context())) })

	sps, err := rp.Produce(t.Context())
	require.NoError(t, err)
	assert.Empty(t, sps)

	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = rp.Produce(canceledCtx)
	assert.ErrorIs(t, err, context.Canceled)

	require.NoError(t, rp.Shutdown(canceledCtx))
	// Second Shutdown is an idempotent no-op.
	require.NoError(t, rp.Shutdown(t.Context()))

	// Produce after Shutdown returns nil, nil without collecting.
	after, err := rp.Produce(t.Context())
	require.NoError(t, err)
	assert.Nil(t, after)
}

func burnCPU(d time.Duration) {
	deadline := time.Now().Add(d)
	var buf [32]byte
	for time.Now().Before(deadline) {
		buf = sha256.Sum256(buf[:])
	}
	runtime.KeepAlive(buf)
}

func TestRuntimeProducerCPUProfile(t *testing.T) {
	t.Run("collects_cpu_profile_and_stops_on_canceled_shutdown", func(t *testing.T) {
		rp := profile.NewRuntimeProducer(
			profile.WithoutHeapProfile(),
			profile.WithoutAllocsProfile(),
			profile.WithoutGoroutineProfile(),
			profile.WithCPUProfile(),
		)
		t.Cleanup(func() { require.NoError(t, rp.Shutdown(t.Context())) })

		var sps []profiledata.ScopeProfiles
		for range 8 {
			burnCPU(30 * time.Millisecond)
			var err error
			sps, err = rp.Produce(t.Context())
			require.NoError(t, err)
			if len(sps) > 0 {
				break
			}
		}
		require.Len(t, sps, 1, "expected CPU profile scope after sustained CPU work")
		assert.Equal(t, "go.opentelemetry.io/otel/sdk/profile/runtime/cpu", sps[0].Scope.Name)
		require.NotEmpty(t, sps[0].Profiles)
		assert.Equal(t, profiledata.ValueType{Type: "cpu", Unit: "nanoseconds"}, sps[0].Profiles[0].SampleType)

		// Shutdown with an already-canceled context must still stop the active CPU profiler.
		canceledCtx, cancel := context.WithCancel(t.Context())
		cancel()
		require.NoError(t, rp.Shutdown(canceledCtx))

		var verify bytes.Buffer
		require.NoError(t, runtimepprof.StartCPUProfile(&verify), "CPU profiler should be stopped after Shutdown")
		runtimepprof.StopCPUProfile()
	})

	t.Run("handles_already_active_cpu_profiler_and_recovers", func(t *testing.T) {
		var handled []error
		var handledMu sync.Mutex
		prevHandler := otel.GetErrorHandler()
		otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
			handledMu.Lock()
			handled = append(handled, err)
			handledMu.Unlock()
		}))
		t.Cleanup(func() { otel.SetErrorHandler(prevHandler) })

		var external bytes.Buffer
		require.NoError(t, runtimepprof.StartCPUProfile(&external))
		externalStopped := false
		t.Cleanup(func() {
			if !externalStopped {
				runtimepprof.StopCPUProfile()
			}
		})

		rp := profile.NewRuntimeProducer(
			profile.WithoutHeapProfile(),
			profile.WithoutAllocsProfile(),
			profile.WithCPUProfile(),
		)
		t.Cleanup(func() { require.NoError(t, rp.Shutdown(t.Context())) })

		handledMu.Lock()
		assert.NotEmpty(t, handled, "expected initial StartCPUProfile failure to be reported via otel.Handle")
		handledMu.Unlock()

		// Produce returns the CPU contention error alongside the still-enabled goroutine profile.
		sps, err := rp.Produce(t.Context())
		assert.Error(t, err)
		require.Len(t, sps, 1)
		assert.Equal(t, "go.opentelemetry.io/otel/sdk/profile/runtime/goroutine", sps[0].Scope.Name)

		// Once the external profiler stops, Produce re-arms CPU profiling (omitting cpu
		// until the next collection) and subsequent calls collect CPU samples.
		runtimepprof.StopCPUProfile()
		externalStopped = true

		sps, err = rp.Produce(t.Context())
		require.NoError(t, err)
		for _, sp := range sps {
			assert.NotEqual(t, "go.opentelemetry.io/otel/sdk/profile/runtime/cpu", sp.Scope.Name)
		}

		var foundCPU bool
		for range 8 {
			burnCPU(30 * time.Millisecond)
			sps, err = rp.Produce(t.Context())
			require.NoError(t, err)
			for _, sp := range sps {
				if sp.Scope.Name == "go.opentelemetry.io/otel/sdk/profile/runtime/cpu" {
					foundCPU = true
				}
			}
			if foundCPU {
				break
			}
		}
		assert.True(t, foundCPU, "expected CPU profile scope after recovering from external profiler")
	})
}

func TestRuntimeProducerConcurrentSafe(t *testing.T) {
	rp := profile.NewRuntimeProducer(
		profile.WithoutHeapProfile(),
		profile.WithoutAllocsProfile(),
	)

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			_, _ = rp.Produce(t.Context())
		})
	}
	wg.Go(func() {
		_ = rp.Shutdown(t.Context())
	})
	wg.Wait()
	require.NoError(t, rp.Shutdown(t.Context()))
}
