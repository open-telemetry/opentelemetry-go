// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package aggregate

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"

	"go.opentelemetry.io/otel/attribute"
)

func TestAtomicSumAddFloatConcurrentSafe(t *testing.T) {
	var wg sync.WaitGroup
	var aSum atomicCounter[float64]
	for _, in := range []float64{
		0.2,
		0.25,
		1.6,
		10.55,
		42.4,
	} {
		wg.Go(func() {
			aSum.add(in)
		})
	}
	wg.Wait()
	assert.Equal(t, float64(55), math.Round(aSum.load()))
}

func TestAtomicSumAddIntConcurrentSafe(t *testing.T) {
	var wg sync.WaitGroup
	var aSum atomicCounter[int64]
	for _, in := range []int64{
		1,
		2,
		3,
		4,
		5,
	} {
		wg.Go(func() {
			aSum.add(in)
		})
	}
	wg.Wait()
	assert.Equal(t, int64(15), aSum.load())
}

func TestCumulativeCounterLoadConcurrentSnapshot(t *testing.T) {
	if runtime.GOMAXPROCS(0) < 2 {
		t.Skip("requires concurrent execution")
	}

	var counter cumulativeCounter[float64]
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 1_000_000 {
			counter.add(0.5)
			counter.add(1)
		}
	}()

	for {
		select {
		case <-done:
			return
		default:
			got := int64(counter.load() * 2)
			// Valid prefixes of the .5, 1 sequence are congruent to 0 or 1
			// modulo 3. A remainder of 2 is a mixed snapshot.
			if got%3 == 2 {
				t.Fatalf("observed impossible cumulative sum: %v", float64(got)/2)
			}
		}
	}
}

func TestCumulativeCounterLoadConcurrentUpDownSnapshot(t *testing.T) {
	if runtime.GOMAXPROCS(0) < 2 {
		t.Skip("requires concurrent execution")
	}

	// A single writer repeats +1, +0.5, -0.5, -1, so the only totals that
	// are ever recorded are 0, 1, and 1.5. Mixing the whole and fractional
	// words of different moments can yield 0.5 or 2 even when each word
	// individually returns to an earlier value.
	var counter cumulativeCounter[float64]
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 500_000 {
			counter.add(1)
			counter.add(0.5)
			counter.add(-0.5)
			counter.add(-1)
		}
	}()

	for {
		select {
		case <-done:
			assert.InDelta(t, 0.0, counter.load(), 0)
			return
		default:
			switch got := counter.load(); got {
			case 0, 1, 1.5:
			default:
				t.Fatalf("observed impossible cumulative sum: %v", got)
			}
		}
	}
}

func TestCumulativeCounterLoadMultipleFractionalWriters(t *testing.T) {
	if runtime.GOMAXPROCS(0) < 2 {
		t.Skip("requires concurrent execution")
	}

	// Several writers keep recording fractional values while a reader loads
	// repeatedly. The reader must keep making progress, and the final value
	// must account for every add.
	const (
		writers = 4
		adds    = 100_000
	)
	var counter cumulativeCounter[float64]
	// Every writer records once and then waits until the reader has loaded,
	// so at least one load overlaps in-flight writers no matter how the
	// goroutines are scheduled.
	var started, wg sync.WaitGroup
	started.Add(writers)
	loaded := make(chan struct{})
	for range writers {
		wg.Go(func() {
			counter.add(0.5)
			started.Done()
			<-loaded
			for range adds - 1 {
				counter.add(0.5)
			}
		})
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	started.Wait()
	counter.load()
	loads := 1
	close(loaded)
	for {
		select {
		case <-done:
			assert.Positive(t, loads)
			assert.InDelta(t, float64(writers*adds)*0.5, counter.load(), 0)
			return
		default:
			counter.load()
			loads++
		}
	}
}

func TestCumulativeCounterInt64(t *testing.T) {
	var counter cumulativeCounter[int64]
	counter.add(2)
	counter.add(-5)
	assert.Equal(t, int64(-3), counter.load())
	counter.reset()
	assert.Equal(t, int64(0), counter.load())
}

func TestCumulativeCounterFloat64(t *testing.T) {
	var counter cumulativeCounter[float64]
	counter.add(1)
	counter.add(0.25)
	counter.add(-0.5)
	assert.InDelta(t, 0.75, counter.load(), 0)
	counter.reset()
	assert.InDelta(t, 0.0, counter.load(), 0)
}

func TestAtomicCounterInt64Precision(t *testing.T) {
	tests := []struct {
		name   string
		values []int64
		want   int64
	}{
		{
			name:   "above 2^53",
			values: []int64{(1 << 53) + 1},
			want:   (1 << 53) + 1,
		},
		{
			name:   "above 2^53 plus one",
			values: []int64{(1 << 53) + 1, 1},
			want:   (1 << 53) + 2,
		},
		{
			name:   "below -2^53",
			values: []int64{-(1 << 53) - 1},
			want:   -(1 << 53) - 1,
		},
		{
			name:   "MaxInt64",
			values: []int64{math.MaxInt64},
			want:   math.MaxInt64,
		},
		{
			name:   "MinInt64",
			values: []int64{math.MinInt64},
			want:   math.MinInt64,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c atomicCounter[int64]
			for _, v := range tt.values {
				c.add(v)
			}
			assert.Equal(t, tt.want, c.load())
		})
	}

	t.Run("merge across counters", func(t *testing.T) {
		var cold, hot atomicCounter[int64]
		cold.add((1 << 53) + 1)
		assert.Equal(t, int64((1<<53)+1), cold.load())

		// Simulates hot/cold double-buffering merge (e.g. cumulative histograms).
		hot.add(cold.load())
		cold.reset()
		hot.add(1)
		assert.Equal(t, int64((1<<53)+2), hot.load())
	})
}

func BenchmarkAtomicCounter(b *testing.B) {
	b.Run("Int64", benchmarkAtomicCounter[int64])
	b.Run("Float64", benchmarkAtomicCounter[float64])
}

func benchmarkAtomicCounter[N int64 | float64](b *testing.B) {
	b.Run("add", func(b *testing.B) {
		var a atomicCounter[N]
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				a.add(2)
			}
		})
	})
	b.Run("load", func(b *testing.B) {
		var a atomicCounter[N]
		a.add(2)
		var v N
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				v = a.load()
			}
		})
		assert.Equal(b, N(2), v)
	})
}

func BenchmarkCumulativeCounter(b *testing.B) {
	b.Run("Int64", benchmarkCumulativeCounter[int64])
	b.Run("Float64", benchmarkCumulativeCounter[float64])
}

func benchmarkCumulativeCounter[N int64 | float64](b *testing.B) {
	b.Run("add", func(b *testing.B) {
		var a cumulativeCounter[N]
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				a.add(2)
			}
		})
	})
	b.Run("load", func(b *testing.B) {
		var a cumulativeCounter[N]
		a.add(2)
		b.RunParallel(func(pb *testing.PB) {
			// Each worker keeps its own result so workers do not race on a
			// shared variable. A worker can get no iterations at all.
			v, ran := N(0), false
			for pb.Next() {
				v, ran = a.load(), true
			}
			if ran {
				assert.Equal(b, N(2), v)
			}
		})
	})
	b.Run("add/load", func(b *testing.B) {
		var a cumulativeCounter[N]
		stop := make(chan struct{})
		var wg sync.WaitGroup
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					a.load()
				}
			}
		})
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				a.add(2)
			}
		})
		close(stop)
		wg.Wait()
	})
}

func BenchmarkCumulativeCounterFloat64Fractional(b *testing.B) {
	b.Run("add", func(b *testing.B) {
		var a cumulativeCounter[float64]
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				a.add(2.5)
			}
		})
	})
	b.Run("add/load", func(b *testing.B) {
		var a cumulativeCounter[float64]
		stop := make(chan struct{})
		var wg sync.WaitGroup
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					a.load()
				}
			}
		})
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				a.add(2.5)
			}
		})
		close(stop)
		wg.Wait()
	})
}

func TestHotColdWaitGroupConcurrentSafe(t *testing.T) {
	var wg sync.WaitGroup
	hcwg := &hotColdWaitGroup{}
	var data [2]atomic.Uint64
	for range 5 {
		wg.Go(func() {
			hotIdx := hcwg.start()
			defer hcwg.done(hotIdx)
			data[hotIdx].Add(1)
		})
	}
	for range 2 {
		readIdx := hcwg.swapHotAndWait()
		assert.NotPanics(t, func() {
			// reading without using atomics should not panic since we are
			// reading from the cold element, and have waited for all writes to
			// finish.
			t.Logf("read value %+v", data[readIdx].Load())
		})
	}
	wg.Wait()
}

func TestAtomicN(t *testing.T) {
	t.Run("Int64", testAtomicN[int64])
	t.Run("Float64", testAtomicN[float64])
}

func testAtomicN[N int64 | float64](t *testing.T) {
	var v atomicN[N]
	assert.Equal(t, N(0), v.Load())
	assert.True(t, v.CompareAndSwap(0, 6))
	assert.Equal(t, N(6), v.Load())
	assert.False(t, v.CompareAndSwap(0, 6))
	v.Store(22)
	assert.Equal(t, N(22), v.Load())
}

func TestAtomicNConcurrentSafe(t *testing.T) {
	t.Run("Int64", testAtomicNConcurrentSafe[int64])
	t.Run("Float64", testAtomicNConcurrentSafe[float64])
}

func testAtomicNConcurrentSafe[N int64 | float64](t *testing.T) {
	var wg sync.WaitGroup
	var v atomicN[N]

	for range 2 {
		wg.Go(func() {
			got := v.Load()
			assert.Equal(t, int64(0), int64(got)%6)
		})
		wg.Go(func() {
			v.Store(12)
		})
		wg.Go(func() {
			v.CompareAndSwap(0, 6)
		})
	}
	wg.Wait()
}

func BenchmarkAtomicN(b *testing.B) {
	b.Run("Int64", benchmarkAtomicN[int64])
	b.Run("Float64", benchmarkAtomicN[float64])
}

func benchmarkAtomicN[N int64 | float64](b *testing.B) {
	b.Run("Load", func(b *testing.B) {
		var a atomicN[N]
		a.Store(2)
		var v N
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				v = a.Load()
			}
		})
		assert.Equal(b, N(2), v)
	})
	b.Run("Store", func(b *testing.B) {
		var a atomicN[N]
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				a.Store(3)
			}
		})
	})
	b.Run("CompareAndSwap", func(b *testing.B) {
		var a atomicN[N]
		b.RunParallel(func(pb *testing.PB) {
			i := 0
			for pb.Next() {
				// Make sure we swap back and forth, in-case that matters.
				if i%2 == 0 {
					a.CompareAndSwap(0, 1)
				} else {
					a.CompareAndSwap(1, 0)
				}
				i++
			}
		})
	})
}

func TestAtomicMinMaxConcurrentSafe(t *testing.T) {
	t.Run("Int64", testAtomicMinMaxConcurrentSafe[int64])
	t.Run("Float64", testAtomicMinMaxConcurrentSafe[float64])
}

func testAtomicMinMaxConcurrentSafe[N int64 | float64](t *testing.T) {
	var wg sync.WaitGroup
	var minMax atomicMinMax[N]

	assert.False(t, minMax.set.Load())
	for _, i := range []float64{2, 4, 6, 8, -3, 0, 8, 0} {
		wg.Go(func() {
			minMax.Update(N(i))
		})
	}
	wg.Wait()

	assert.True(t, minMax.set.Load())
	assert.Equal(t, N(-3), minMax.minimum.Load())
	assert.Equal(t, N(8), minMax.maximum.Load())
}

func BenchmarkAtomicMinMax(b *testing.B) {
	b.Run("Int64", benchmarkAtomicMinMax[int64])
	b.Run("Float64", benchmarkAtomicMinMax[float64])
}

func benchmarkAtomicMinMax[N int64 | float64](b *testing.B) {
	b.Run("UpdateIncreasing", func(b *testing.B) {
		var a atomicMinMax[N]
		b.RunParallel(func(pb *testing.PB) {
			i := 0
			for pb.Next() {
				a.Update(N(i))
				i++
			}
		})
	})
	b.Run("UpdateDecreasing", func(b *testing.B) {
		var a atomicMinMax[N]
		b.RunParallel(func(pb *testing.PB) {
			i := 0
			for pb.Next() {
				a.Update(N(i))
				i--
			}
		})
	})
	b.Run("UpdateConstant", func(b *testing.B) {
		var a atomicMinMax[N]
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				a.Update(N(5))
			}
		})
	})
}

func loadOrStore[V any](m *limitedSyncMap[V], attr attribute.Set, newValue func(attribute.Set) V) V {
	return m.LoadOrStoreAttr(newLazyFilteredAttributes(attr, nil), newValue)
}

func TestLimitedSyncMapLimit(t *testing.T) {
	m := limitedSyncMap[any]{aggLimit: 3}
	newValue := func(attribute.Set) any { return new(int) }

	attr1 := attribute.NewSet(attribute.String("key", "1"))
	attr2 := attribute.NewSet(attribute.String("key", "2"))
	attr3 := attribute.NewSet(attribute.String("key", "3"))
	attr4 := attribute.NewSet(attribute.String("key", "4"))

	// Add first (normal)
	v1 := loadOrStore(&m, attr1, newValue)
	assert.Equal(t, 1, m.Len())

	// Add second (normal)
	v2 := loadOrStore(&m, attr2, newValue)
	assert.Equal(t, 2, m.Len())

	// Add third (overflow)
	v3 := loadOrStore(&m, attr3, newValue)
	assert.Equal(t, 3, m.Len()) // Overflow counts as the 3rd entry
	assert.NotSame(t, v1, v3)
	assert.NotSame(t, v2, v3)

	// Add fourth (overflow) - should return same overflow value
	v4 := loadOrStore(&m, attr4, newValue)
	assert.Same(t, v3, v4)

	// Clear the map. Should be able to add new keys up to limit again.
	m.Clear()
	assert.Equal(t, 0, m.Len())

	attr5 := attribute.NewSet(attribute.String("key", "5"))
	attr6 := attribute.NewSet(attribute.String("key", "6"))
	attr7 := attribute.NewSet(attribute.String("key", "7"))
	attr8 := attribute.NewSet(attribute.String("key", "8"))

	v5 := loadOrStore(&m, attr5, newValue)
	assert.Equal(t, 1, m.Len())

	v6 := loadOrStore(&m, attr6, newValue)
	assert.Equal(t, 2, m.Len())

	assert.NotSame(t, v5, v6, "Different keys should return different values")

	v7 := loadOrStore(&m, attr7, newValue)
	assert.Equal(t, 3, m.Len()) // Overflow counts as 3rd entry
	assert.NotSame(t, v5, v7, "Overflow should be different from normal values")
	assert.NotSame(t, v6, v7, "Overflow should be different from normal values")

	v8 := loadOrStore(&m, attr8, newValue)
	assert.Same(t, v7, v8, "Subsequent keys should return same overflow value")
}

func TestLimitedSyncMapOverflowAttributeBeforeLimit(t *testing.T) {
	newValue := func(attribute.Set) any { return new(int) }

	t.Run("NoLimit", func(t *testing.T) {
		var m limitedSyncMap[any]
		v1 := loadOrStore(&m, overflowSet, newValue)
		assert.Equal(t, 1, m.Len())

		attr := attribute.NewSet(attribute.String("key", "1"))
		v2 := loadOrStore(&m, attr, newValue)
		assert.Equal(t, 2, m.Len())
		assert.NotSame(t, v1, v2)
	})

	t.Run("WithLimit", func(t *testing.T) {
		m := limitedSyncMap[any]{aggLimit: 3}
		v1 := loadOrStore(&m, overflowSet, newValue)
		assert.Equal(t, 1, m.Len())

		attr2 := attribute.NewSet(attribute.String("key", "2"))
		v2 := loadOrStore(&m, attr2, newValue)
		assert.Equal(t, 2, m.Len())
		assert.NotSame(t, v1, v2)

		attr3 := attribute.NewSet(attribute.String("key", "3"))
		v3 := loadOrStore(&m, attr3, newValue)
		assert.Equal(t, 2, m.Len())
		assert.Same(t, v1, v3)

		attr4 := attribute.NewSet(attribute.String("key", "4"))
		v4 := loadOrStore(&m, attr4, newValue)
		assert.Equal(t, 2, m.Len())
		assert.Same(t, v3, v4)
	})
}

func TestLimitedSyncMapConcurrentSafe(t *testing.T) {
	m := limitedSyncMap[any]{aggLimit: 5}
	newValue := func(attribute.Set) any { return 1 }
	attr := attribute.NewSet(attribute.String("k", "v"))

	var wg sync.WaitGroup
	// 100 routines trying to read/write the same key
	for range 100 {
		wg.Go(func() {
			loadOrStore(&m, attr, newValue)
		})
	}
	wg.Wait()
	assert.Equal(t, 1, m.Len())

	// 10 routines trying to read/write DIFFERENT keys exceeding limit
	var wg2 sync.WaitGroup
	attrs := []attribute.Set{
		attribute.NewSet(attribute.String("k", "1")),
		attribute.NewSet(attribute.String("k", "2")),
		attribute.NewSet(attribute.String("k", "3")),
		attribute.NewSet(attribute.String("k", "4")),
		attribute.NewSet(attribute.String("k", "5")),
		attribute.NewSet(attribute.String("k", "6")),
		attribute.NewSet(attribute.String("k", "7")),
		attribute.NewSet(attribute.String("k", "8")),
		attribute.NewSet(attribute.String("k", "9")),
		attribute.NewSet(attribute.String("k", "10")),
	}
	for _, a := range attrs {
		attrCopy := a
		wg2.Go(func() {
			loadOrStore(&m, attrCopy, newValue)
		})
	}
	wg2.Wait()
	// Map should be at limit (5)
	assert.Equal(t, 5, m.Len())
}

func TestLimitedSyncMap_LoadOrStoreLazy(t *testing.T) {
	var m limitedSyncMap[string]
	orig := attribute.NewSet(attribute.String("k1", "v1"), attribute.String("k2", "v2"))
	filter := func(kv attribute.KeyValue) bool { return kv.Key == "k1" }
	lazy := newLazyFilteredAttributes(orig, filter)

	newCalls := 0
	val := m.LoadOrStoreAttr(lazy, func(attribute.Set) string {
		newCalls++
		return "stored_value"
	})
	assert.Equal(t, "stored_value", val)
	assert.Equal(t, 1, newCalls)

	// Second access should hit hot path
	val2 := m.LoadOrStoreAttr(lazy, func(attribute.Set) string {
		newCalls++
		return "should_not_call"
	})
	assert.Equal(t, "stored_value", val2)
	assert.Equal(t, 1, newCalls)
}

func BenchmarkSyncMap(b *testing.B) {
	attr := attribute.NewSet(attribute.String("key", "value"))
	newValue := func(attribute.Set) any { return 1 }

	b.Run("limitedSyncMap/LoadOrStoreNoClear", func(b *testing.B) {
		m := limitedSyncMap[any]{aggLimit: 10}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			loadOrStore(&m, attr, newValue)
		}
	})

	b.Run("limitedSyncMap/LoadOrStoreWithClear", func(b *testing.B) {
		m := limitedSyncMap[any]{aggLimit: 10}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			m.Clear()
			loadOrStore(&m, attr, newValue)
		}
	})

	b.Run("limitedSyncMap/OnlyClear", func(b *testing.B) {
		m := limitedSyncMap[any]{aggLimit: 10}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			m.Clear()
		}
	})

	b.Run("lazyLimitedSyncMap/LoadOrStoreNoClear", func(b *testing.B) {
		m := newLazyLimitedSyncMap[any](10, newValue, nil)
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			lazyLoadOrStore(&m, attr)
		}
	})

	b.Run("lazyLimitedSyncMap/LoadOrStoreWithClear", func(b *testing.B) {
		m := newLazyLimitedSyncMap[any](10, newValue, nil)
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			m.Clear()
			lazyLoadOrStore(&m, attr)
		}
	})

	b.Run("lazyLimitedSyncMap/OnlyClear", func(b *testing.B) {
		m := newLazyLimitedSyncMap[any](10, newValue, nil)
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			m.Clear()
		}
	})
}

func lazyLoadOrStore[V any](m *lazyLimitedSyncMap[V], attr attribute.Set) V {
	return m.LoadOrStoreAttr(newLazyFilteredAttributes(attr, nil))
}

func TestLazyLimitedSyncMapLimit(t *testing.T) {
	newVal := func(attribute.Set) any { return new(int) }
	m := newLazyLimitedSyncMap[any](3, newVal, nil)

	attr1 := attribute.NewSet(attribute.String("key", "1"))
	attr2 := attribute.NewSet(attribute.String("key", "2"))
	attr3 := attribute.NewSet(attribute.String("key", "3"))
	attr4 := attribute.NewSet(attribute.String("key", "4"))

	// Add first (normal)
	v1 := lazyLoadOrStore(&m, attr1)
	assert.Equal(t, 1, m.Len())

	// Add second (normal)
	v2 := lazyLoadOrStore(&m, attr2)
	assert.Equal(t, 2, m.Len())

	// Add third (overflow)
	v3 := lazyLoadOrStore(&m, attr3)
	assert.Equal(t, 3, m.Len()) // Overflow counts as the 3rd entry
	assert.NotSame(t, v1, v3)
	assert.NotSame(t, v2, v3)

	// Add fourth (overflow) - should return same overflow value
	v4 := lazyLoadOrStore(&m, attr4)
	assert.Same(t, v3, v4)

	// Clear the map. Should be able to add new keys up to limit again.
	m.Clear()
	assert.Equal(t, 0, m.Len())

	attr5 := attribute.NewSet(attribute.String("key", "5"))
	attr6 := attribute.NewSet(attribute.String("key", "6"))
	attr7 := attribute.NewSet(attribute.String("key", "7"))
	attr8 := attribute.NewSet(attribute.String("key", "8"))

	v5 := lazyLoadOrStore(&m, attr5)
	assert.Equal(t, 1, m.Len())

	v6 := lazyLoadOrStore(&m, attr6)
	assert.Equal(t, 2, m.Len())

	assert.NotSame(t, v5, v6, "Different keys should return different values")

	v7 := lazyLoadOrStore(&m, attr7)
	assert.Equal(t, 3, m.Len()) // Overflow counts as 3rd entry
	assert.NotSame(t, v5, v7, "Overflow should be different from normal values")
	assert.NotSame(t, v6, v7, "Overflow should be different from normal values")

	v8 := lazyLoadOrStore(&m, attr8)
	assert.Same(t, v7, v8, "Subsequent keys should return same overflow value")
}

func TestLazyLimitedSyncMapOverflowAttributeBeforeLimit(t *testing.T) {
	newValue := func(attr attribute.Set) *attribute.Set {
		a := attr
		return &a
	}

	t.Run("NoLimit", func(t *testing.T) {
		m := newLazyLimitedSyncMap[*attribute.Set](0, newValue, nil)
		v1 := lazyLoadOrStore(&m, overflowSet)
		assert.Equal(t, 1, m.Len())
		assert.Equal(t, overflowSet, *v1)

		attr := attribute.NewSet(attribute.String("key", "1"))
		v2 := lazyLoadOrStore(&m, attr)
		assert.Equal(t, 2, m.Len())
		assert.NotSame(t, v1, v2)
		assert.Equal(t, attr, *v2)
	})

	t.Run("WithLimit", func(t *testing.T) {
		m := newLazyLimitedSyncMap[*attribute.Set](3, newValue, nil)
		v1 := lazyLoadOrStore(&m, overflowSet)
		assert.Equal(t, 1, m.Len())
		assert.Equal(t, overflowSet, *v1)

		attr2 := attribute.NewSet(attribute.String("key", "2"))
		v2 := lazyLoadOrStore(&m, attr2)
		assert.Equal(t, 2, m.Len())
		assert.NotSame(t, v1, v2)
		assert.Equal(t, attr2, *v2)

		attr3 := attribute.NewSet(attribute.String("key", "3"))
		v3 := lazyLoadOrStore(&m, attr3)
		assert.Equal(t, 2, m.Len())
		assert.Same(t, v1, v3)

		attr4 := attribute.NewSet(attribute.String("key", "4"))
		v4 := lazyLoadOrStore(&m, attr4)
		assert.Equal(t, 2, m.Len())
		assert.Same(t, v3, v4)

		m.Clear()
		assert.Equal(t, 0, m.Len())

		v5 := lazyLoadOrStore(&m, overflowSet)
		assert.Equal(t, 1, m.Len())
		assert.Same(t, v1, v5)
		assert.Equal(t, overflowSet, *v5)

		v6 := lazyLoadOrStore(&m, attr2)
		assert.Equal(t, 2, m.Len())
		assert.Same(t, v2, v6)
		assert.NotSame(t, v5, v6)
	})
}

func TestLazyLimitedSyncMapConcurrentSafe(t *testing.T) {
	m := newLazyLimitedSyncMap[any](5, func(attribute.Set) any { return 1 }, nil)
	attr := attribute.NewSet(attribute.String("k", "v"))

	var wg sync.WaitGroup
	// 100 routines trying to read/write the same key
	for range 100 {
		wg.Go(func() {
			lazyLoadOrStore(&m, attr)
		})
	}
	wg.Wait()
	assert.Equal(t, 1, m.Len())

	// 10 routines trying to read/write DIFFERENT keys exceeding limit
	var wg2 sync.WaitGroup
	attrs := []attribute.Set{
		attribute.NewSet(attribute.String("k", "1")),
		attribute.NewSet(attribute.String("k", "2")),
		attribute.NewSet(attribute.String("k", "3")),
		attribute.NewSet(attribute.String("k", "4")),
		attribute.NewSet(attribute.String("k", "5")),
		attribute.NewSet(attribute.String("k", "6")),
		attribute.NewSet(attribute.String("k", "7")),
		attribute.NewSet(attribute.String("k", "8")),
		attribute.NewSet(attribute.String("k", "9")),
		attribute.NewSet(attribute.String("k", "10")),
	}
	for _, a := range attrs {
		attrCopy := a
		wg2.Go(func() {
			lazyLoadOrStore(&m, attrCopy)
		})
	}
	wg2.Wait()
	// Map should be at limit (5)
	assert.Equal(t, 5, m.Len())
}

func TestLazyLimitedSyncMap_ClearAndReuse(t *testing.T) {
	var m lazyLimitedSyncMap[any]
	m.aggLimit = 10
	attr1 := attribute.NewSet(attribute.String("k", "v"))

	allocCount := 0
	newVal := func(attribute.Set) any {
		allocCount++
		return allocCount
	}

	// Cycle 0
	m.newValue = func(attribute.Set) any { return newVal(attr1) }
	v1 := lazyLoadOrStore(&m, attr1)
	assert.Equal(t, 1, v1)
	assert.Equal(t, 1, m.Len())

	// Clear -> moves to Cycle 1
	m.Clear()
	assert.Equal(t, 0, m.Len())

	// Re-inserting the same key should reuse the map entry, without calling newVal
	v2 := lazyLoadOrStore(&m, attr1)
	assert.Equal(t, 1, v2, "Value should be reused without calling newVal")
	assert.Equal(t, 1, m.Len())

	// Check underlying map length to ensure no growth
	physLen := 0
	m.m.Range(func(_, _ any) bool {
		physLen++
		return true
	})
	assert.Equal(t, 1, physLen, "Underlying map should not grow when reusing keys")
}

func TestLazyLimitedSyncMap_RangeAndGC(t *testing.T) {
	var m lazyLimitedSyncMap[any]
	m.aggLimit = 10
	attr1 := attribute.NewSet(attribute.String("k", "v"))

	newVal := func(attribute.Set) any { return 1 }

	// Cycle 0: add item
	m.newValue = newVal
	lazyLoadOrStore(&m, attr1)

	// Cycle 1: item is stale
	m.Clear()

	// Range should yield nothing
	yieldCount := 0
	m.Range(func(_, _ any) bool {
		yieldCount++
		return true
	})
	assert.Equal(t, 0, yieldCount, "Stale items should not be yielded")

	// Move to Cycle 2. Clear should trigger GC for Cycle 0 item.
	m.Clear() // Cycle 2

	// Underlying map should now be empty
	physLen := 0
	m.m.Range(func(_, _ any) bool { physLen++; return true })
	assert.Equal(t, 0, physLen, "Item should be GC'd after 2 cycles in Clear")
}

func TestLazyLimitedSyncMap_Reset(t *testing.T) {
	var m lazyLimitedSyncMap[*int]
	m.aggLimit = 10
	attr1 := attribute.NewSet(attribute.String("k", "v"))

	m.newValue = func(attribute.Set) *int {
		v := 1
		return &v
	}
	m.resetFunc = func(v *int) {
		*v = 0
	}

	// Cycle 0
	v1 := lazyLoadOrStore(&m, attr1)
	assert.Equal(t, 1, *v1)

	// Clear -> moves to Cycle 1, should call resetFunc
	m.Clear()

	// Re-inserting the same key should reuse the map entry and it should be reset!
	v2 := lazyLoadOrStore(&m, attr1)
	assert.Equal(t, 0, *v2, "Value should be reset by resetFunc")
	assert.Same(t, v1, v2, "Entry should be reused")
}

func TestHotColdMap(t *testing.T) {
	t.Run("BasicWriteAndCollect", func(t *testing.T) {
		var m hotColdMap[int]
		m.init(10, func(attribute.Set) int { return 100 }, nil)
		set := attribute.NewSet(attribute.String("k", "v"))
		lazy := newLazyFilteredAttributes(set, nil)

		hotIdx := m.start()
		val := m.hot(hotIdx).LoadOrStoreAttr(lazy)
		m.done(hotIdx)
		assert.Equal(t, 100, val)

		readIdx := m.swapHotAndWait()
		assert.Equal(t, 1, m.Len(readIdx))

		var collected []int
		m.Range(readIdx, func(_, value any) bool {
			collected = append(collected, value.(int))
			return true
		})
		m.Clear(readIdx)
		assert.Equal(t, []int{100}, collected)
		assert.Equal(t, 0, m.Len(readIdx))
	})

	t.Run("LimitEnforcement", func(t *testing.T) {
		var m hotColdMap[int]
		next := 0
		m.init(2, func(attribute.Set) int {
			next++
			return next
		}, nil) // Limit of 2: 1 normal + 1 overflow
		set1 := attribute.NewSet(attribute.String("k", "1"))
		set2 := attribute.NewSet(attribute.String("k", "2"))
		set3 := attribute.NewSet(attribute.String("k", "3"))

		lazy1 := newLazyFilteredAttributes(set1, nil)
		lazy2 := newLazyFilteredAttributes(set2, nil)
		lazy3 := newLazyFilteredAttributes(set3, nil)

		hotIdx := m.start()
		val1 := m.hot(hotIdx).LoadOrStoreAttr(lazy1)
		val2 := m.hot(hotIdx).LoadOrStoreAttr(lazy2)
		val3 := m.hot(hotIdx).LoadOrStoreAttr(lazy3)
		m.done(hotIdx)

		assert.Equal(t, 1, val1)
		assert.Equal(t, 2, val2)
		assert.Equal(t, 2, val3) // Reuses overflow entry

		readIdx := m.swapHotAndWait()
		assert.Equal(t, 2, m.Len(readIdx))

		var collected []int
		m.Range(readIdx, func(_, value any) bool {
			collected = append(collected, value.(int))
			return true
		})
		m.Clear(readIdx)
		assert.Len(t, collected, 2)
	})

	t.Run("LimitBudgetRestorationAfterClear", func(t *testing.T) {
		var m hotColdMap[int]
		next := 0
		m.init(3, func(attribute.Set) int {
			next++
			return next
		}, nil) // Limit of 3: 2 normal + 1 overflow

		set1 := attribute.NewSet(attribute.String("k", "1"))
		set2 := attribute.NewSet(attribute.String("k", "2"))
		lazy1 := newLazyFilteredAttributes(set1, nil)
		lazy2 := newLazyFilteredAttributes(set2, nil)

		// Cycle 1: store 2 sets.
		hotIdx := m.start()
		val1 := m.hot(hotIdx).LoadOrStoreAttr(lazy1)
		val2 := m.hot(hotIdx).LoadOrStoreAttr(lazy2)
		m.done(hotIdx)
		assert.Equal(t, 1, val1)
		assert.Equal(t, 2, val2)

		readIdx := m.swapHotAndWait()
		assert.Equal(t, 2, m.Len(readIdx))
		m.Clear(readIdx)
		assert.Equal(t, 0, m.Len(readIdx))

		// Cycle 2: store 2 new distinct sets in the next cycle.
		// If Clear didn't reset the limit, set4 would overflow.
		set3 := attribute.NewSet(attribute.String("k", "3"))
		set4 := attribute.NewSet(attribute.String("k", "4"))
		lazy3 := newLazyFilteredAttributes(set3, nil)
		lazy4 := newLazyFilteredAttributes(set4, nil)

		hotIdx = m.start()
		val3 := m.hot(hotIdx).LoadOrStoreAttr(lazy3)
		val4 := m.hot(hotIdx).LoadOrStoreAttr(lazy4)
		m.done(hotIdx)
		assert.Equal(t, 3, val3)
		assert.Equal(t, 4, val4)

		readIdx = m.swapHotAndWait()
		assert.Equal(t, 2, m.Len(readIdx))
		var collected []int
		m.Range(readIdx, func(_, value any) bool {
			collected = append(collected, value.(int))
			return true
		})
		m.Clear(readIdx)
		assert.ElementsMatch(t, []int{3, 4}, collected)
	})
}

func TestHotColdMapConcurrentSafe(t *testing.T) {
	var m hotColdMap[int]
	m.init(100, func(attr attribute.Set) int {
		if v, ok := attr.Value("k"); ok && v.AsString() == "blocked" {
			return 999
		}
		return 1
	}, nil)

	initialHotIdx := hotIdx(m.startedCountAndHotIdx.Load() >> 63)

	started := make(chan struct{})
	release := make(chan struct{})
	var blockedWriterDone atomic.Bool

	var wg sync.WaitGroup
	// Writer 1 starts, signals, and blocks until collector calls swapHotAndWait.
	wg.Go(func() {
		hotIdx := m.start()
		defer m.done(hotIdx)

		close(started)
		<-release

		set := attribute.NewSet(attribute.String("k", "blocked"))
		lazy := newLazyFilteredAttributes(set, nil)
		_ = m.hot(hotIdx).LoadOrStoreAttr(lazy)
		blockedWriterDone.Store(true)
	})

	<-started

	// Swap hot and cold. In a goroutine so we can unblock the writer while swapHotAndWait is waiting.
	var readIdx coldIdx
	var swapCompleted atomic.Bool
	swapDone := make(chan struct{})
	go func() {
		readIdx = m.swapHotAndWait()
		swapCompleted.Store(true)
		close(swapDone)
	}()

	// Wait for swapHotAndWait to flip the hot bit and enter its wait loop.
	for hotIdx(m.startedCountAndHotIdx.Load()>>63) == initialHotIdx {
		runtime.Gosched()
	}

	// Concurrent writers while swapHotAndWait is waiting.
	for i := range 20 {
		k := fmt.Sprintf("concurrent-%d", i)
		wg.Go(func() {
			hotIdx := m.start()
			defer m.done(hotIdx)
			set := attribute.NewSet(attribute.String("k", k))
			lazy := newLazyFilteredAttributes(set, nil)
			_ = m.hot(hotIdx).LoadOrStoreAttr(lazy)
		})
	}

	assert.False(t, swapCompleted.Load(), "swapHotAndWait returned before in-flight writer finished")
	close(release)

	<-swapDone
	assert.True(t, blockedWriterDone.Load())
	wg.Wait()

	// Verify the blocked writer's value landed in the cold map.
	var foundBlocked bool
	m.Range(readIdx, func(_, value any) bool {
		if value.(int) == 999 {
			foundBlocked = true
		}
		return true
	})
	assert.True(t, foundBlocked, "value from writer in-flight during swap must be in cold map")
	m.Clear(readIdx)
}
