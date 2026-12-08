// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package profile_test

import (
	"fmt"
	"math"
	"runtime"
	"runtime/metrics"
	"slices"
	"sync"
	"testing"

	"go.opentelemetry.io/otel/sdk/profile"
)

// Recommended CLI invocation:
// go test ./sdk/profile -run '^$' -bench '^BenchmarkRuntimeProducerProduce$' -benchtime 1s -count 6 -cpu 2 -timeout 999m -benchmem | tee sdk_profile_bench.txt.
func BenchmarkRuntimeProducerProduce(b *testing.B) {
	rp := profile.NewRuntimeProducer()
	b.Cleanup(func() { _ = rp.Shutdown(b.Context()) })

	ctx := b.Context()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := rp.Produce(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

type stwPauseSnapshot struct {
	otherBuckets []float64
	otherCounts  []uint64
	gcBuckets    []float64
	gcCounts     []uint64
}

func readSTWPauses() stwPauseSnapshot {
	samples := []metrics.Sample{
		{Name: "/sched/pauses/total/other:seconds"},
		{Name: "/sched/pauses/total/gc:seconds"},
	}
	metrics.Read(samples)
	other := samples[0].Value.Float64Histogram()
	gc := samples[1].Value.Float64Histogram()
	return stwPauseSnapshot{
		otherBuckets: slices.Clone(other.Buckets),
		otherCounts:  slices.Clone(other.Counts),
		gcBuckets:    slices.Clone(gc.Buckets),
		gcCounts:     slices.Clone(gc.Counts),
	}
}

func histogramDeltaNsAndCount(buckets []float64, before, after []uint64) (ns float64, count uint64) {
	for i := range before {
		if after[i] <= before[i] {
			continue
		}
		d := after[i] - before[i]
		count += d
		lo, hi := buckets[i], buckets[i+1]
		var midSec float64
		switch {
		case math.IsInf(lo, -1):
			midSec = hi
		case math.IsInf(hi, 1):
			midSec = lo
		default:
			midSec = 0.5 * (lo + hi)
		}
		ns += float64(d) * midSec * 1e9
	}
	return ns, count
}

func spawnParkedGoroutines(b *testing.B, n int) {
	b.Helper()
	done := make(chan struct{})
	var ready, exited sync.WaitGroup
	ready.Add(n)
	exited.Add(n)
	for range n {
		go func() {
			defer exited.Done()
			ready.Done()
			<-done
		}()
	}
	ready.Wait()
	// Yield so parked goroutines enter channel receive wait state before timing begins.
	runtime.Gosched()
	b.Cleanup(func() {
		close(done)
		exited.Wait()
	})
}

// Recommended CLI invocation:
// go test ./sdk/profile -run '^$' -bench '^BenchmarkRuntimeProducerGoroutines$' -benchtime 1s -count 6 -cpu 2 -timeout 999m -benchmem | tee sdk_profile_goroutines_bench.txt.
func BenchmarkRuntimeProducerGoroutines(b *testing.B) {
	modes := []struct {
		name string
		opts []profile.RuntimeProducerOption
	}{
		{name: "default"},
		{name: "without_goroutine", opts: []profile.RuntimeProducerOption{profile.WithoutGoroutineProfile()}},
	}

	for _, count := range []int{1_000, 10_000, 100_000} {
		b.Run(fmt.Sprintf("goroutines=%d", count), func(b *testing.B) {
			spawnParkedGoroutines(b, count)
			runtime.GC()

			for _, mode := range modes {
				b.Run("mode="+mode.name, func(b *testing.B) {
					rp := profile.NewRuntimeProducer(mode.opts...)
					b.Cleanup(func() { _ = rp.Shutdown(b.Context()) })

					ctx := b.Context()
					b.ReportAllocs()
					b.ResetTimer()
					// Read STW pause histograms immediately around b.Loop() so only
					// collection pauses (plus b.Loop's own start/stop ReadMemStats
					// snapshots) are included.
					before := readSTWPauses()
					for b.Loop() {
						if _, err := rp.Produce(ctx); err != nil {
							b.Fatal(err)
						}
					}
					after := readSTWPauses()

					otherNs, otherPauses := histogramDeltaNsAndCount(
						before.otherBuckets, before.otherCounts, after.otherCounts,
					)
					gcNs, _ := histogramDeltaNsAndCount(
						before.gcBuckets, before.gcCounts, after.gcCounts,
					)
					n := float64(b.N)
					b.ReportMetric(otherNs/n, "stw-other-ns/op")
					b.ReportMetric(gcNs/n, "stw-gc-ns/op")
					b.ReportMetric(float64(otherPauses)/n, "stw-other-pauses/op")
				})
			}
		})
	}
}
