// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/semconv/v1.45.0/otelconv"
)

const testDur = time.Second * 2

func TestWithTimeout(t *testing.T) {
	test := func(d time.Duration) time.Duration {
		opts := []PeriodicReaderOption{WithTimeout(d)}
		return newPeriodicReaderConfig(opts).timeout
	}

	assert.Equal(t, testDur, test(testDur))
	assert.Equal(t, defaultTimeout, newPeriodicReaderConfig(nil).timeout)
	assert.Equal(t, defaultTimeout, test(time.Duration(0)), "invalid timeout should use default")
	assert.Equal(t, defaultTimeout, test(time.Duration(-1)), "invalid timeout should use default")
}

func TestTimeoutEnvVar(t *testing.T) {
	testCases := []struct {
		v    string
		want time.Duration
	}{
		{
			// empty value
			"",
			defaultTimeout,
		},
		{
			// positive value
			"1",
			time.Millisecond,
		},
		{
			// non-positive value
			"0",
			defaultTimeout,
		},
		{
			// value with unit (not supported)
			"1ms",
			defaultTimeout,
		},
		{
			// NaN
			"abc",
			defaultTimeout,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.v, func(t *testing.T) {
			t.Setenv(envTimeout, tc.v)
			got := newPeriodicReaderConfig(nil).timeout
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestTimeoutEnvAndOption(t *testing.T) {
	want := 5 * time.Millisecond
	t.Setenv(envTimeout, "999")
	opts := []PeriodicReaderOption{WithTimeout(want)}
	got := newPeriodicReaderConfig(opts).timeout
	assert.Equal(t, want, got, "option should have precedence over env var")
}

func TestWithInterval(t *testing.T) {
	test := func(d time.Duration) time.Duration {
		opts := []PeriodicReaderOption{WithInterval(d)}
		return newPeriodicReaderConfig(opts).interval
	}

	assert.Equal(t, testDur, test(testDur))
	assert.Equal(t, defaultInterval, newPeriodicReaderConfig(nil).interval)
	assert.Equal(t, defaultInterval, test(time.Duration(0)), "invalid interval should use default")
	assert.Equal(t, defaultInterval, test(time.Duration(-1)), "invalid interval should use default")
}

func TestIntervalEnvVar(t *testing.T) {
	testCases := []struct {
		v    string
		want time.Duration
	}{
		{
			// empty value
			"",
			defaultInterval,
		},
		{
			// positive value
			"1",
			time.Millisecond,
		},
		{
			// non-positive value
			"0",
			defaultInterval,
		},
		{
			// value with unit (not supported)
			"1ms",
			defaultInterval,
		},
		{
			// NaN
			"abc",
			defaultInterval,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.v, func(t *testing.T) {
			t.Setenv(envInterval, tc.v)
			got := newPeriodicReaderConfig(nil).interval
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestIntervalEnvAndOption(t *testing.T) {
	want := 5 * time.Millisecond
	t.Setenv(envInterval, "999")
	opts := []PeriodicReaderOption{WithInterval(want)}
	got := newPeriodicReaderConfig(opts).interval
	assert.Equal(t, want, got, "option should have precedence over env var")
}

func TestWithMaxExportBatchSize(t *testing.T) {
	test := func(size int) int {
		opts := []PeriodicReaderOption{WithMaxExportBatchSize(size)}
		return newPeriodicReaderConfig(opts).maxExportBatchSize
	}

	assert.Equal(t, 10, test(10))
	assert.Equal(t, 0, newPeriodicReaderConfig(nil).maxExportBatchSize)
	assert.Equal(t, 0, test(0), "invalid max export batch size should use default")
	assert.Equal(t, 0, test(-1), "invalid max export batch size should use default")

	opts := []PeriodicReaderOption{WithMaxExportBatchSize(10), WithMaxExportBatchSize(-1)}
	assert.Equal(
		t,
		10,
		newPeriodicReaderConfig(opts).maxExportBatchSize,
		"non-positive value should preserve previous value",
	)
}

func TestMaxExportBatchSizeEnvVar(t *testing.T) {
	testCases := []struct {
		v    string
		want int
	}{
		{v: "", want: 0},
		{v: "1", want: 1},
		{v: "512", want: 512},
		{v: "0", want: 0},
		{v: "-1", want: 0},
		{v: "1.5", want: 0},
		{v: "abc", want: 0},
		{v: "9223372036854775808", want: 0},
	}
	for _, tc := range testCases {
		t.Run(tc.v, func(t *testing.T) {
			t.Setenv(envMaxExportBatchSize, tc.v)
			got := newPeriodicReaderConfig(nil).maxExportBatchSize
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestMaxExportBatchSizeEnvAndOption(t *testing.T) {
	t.Setenv(envMaxExportBatchSize, "999")

	opts := []PeriodicReaderOption{WithMaxExportBatchSize(5)}
	assert.Equal(
		t,
		5,
		newPeriodicReaderConfig(opts).maxExportBatchSize,
		"option should have precedence over env var",
	)

	opts = []PeriodicReaderOption{WithMaxExportBatchSize(-1)}
	assert.Equal(
		t,
		999,
		newPeriodicReaderConfig(opts).maxExportBatchSize,
		"invalid option should not override env var",
	)
}

func TestPeriodicReaderBatching_Env(t *testing.T) {
	t.Setenv(envMaxExportBatchSize, "1")

	var exported []*metricdata.ResourceMetrics
	exp := &fnExporter{
		exportFunc: func(_ context.Context, rm *metricdata.ResourceMetrics) error {
			exported = append(exported, rm)
			return nil
		},
	}
	r := NewPeriodicReader(exp, WithProducer(testExternalProducer{
		produceFunc: func(context.Context) ([]metricdata.ScopeMetrics, error) {
			return []metricdata.ScopeMetrics{{
				Metrics: []metricdata.Metrics{{
					Name: "metric",
					Data: metricdata.Gauge[int64]{
						DataPoints: []metricdata.DataPoint[int64]{
							{Value: 1},
							{Value: 2},
						},
					},
				}},
			}}, nil
		},
	}))
	// testSDKProducer generates 1 data point, the external producer 2.
	r.register(testSDKProducer{})
	assert.NoError(t, r.ForceFlush(t.Context()))

	assert.Len(t, exported, 3)
	for _, rm := range exported {
		points := 0
		for _, sm := range rm.ScopeMetrics {
			for _, m := range sm.Metrics {
				points += metricDPC(m)
			}
		}
		assert.Equal(t, 1, points)
	}

	_ = r.Shutdown(t.Context())
}

func TestEnvDurationRejectsOverflow(t *testing.T) {
	const value = "9223372036855"
	for _, tc := range []struct {
		key  string
		want time.Duration
	}{
		{key: envInterval, want: defaultInterval},
		{key: envTimeout, want: defaultTimeout},
	} {
		t.Run(tc.key, func(t *testing.T) {
			t.Setenv(tc.key, value)
			assert.Equal(t, tc.want, envDuration(tc.key, tc.want))
		})
	}
}

type fnExporter struct {
	temporalityFunc TemporalitySelector
	aggregationFunc AggregationSelector
	exportFunc      func(context.Context, *metricdata.ResourceMetrics) error
	flushFunc       func(context.Context) error
	shutdownFunc    func(context.Context) error
}

var _ Exporter = (*fnExporter)(nil)

func (e *fnExporter) Temporality(k InstrumentKind) metricdata.Temporality {
	if e.temporalityFunc != nil {
		return e.temporalityFunc(k)
	}
	return DefaultTemporalitySelector(k)
}

func (e *fnExporter) Aggregation(k InstrumentKind) Aggregation {
	if e.aggregationFunc != nil {
		return e.aggregationFunc(k)
	}
	return DefaultAggregationSelector(k)
}

func (e *fnExporter) Export(ctx context.Context, m *metricdata.ResourceMetrics) error {
	if e.exportFunc != nil {
		return e.exportFunc(ctx, m)
	}
	return nil
}

func (e *fnExporter) ForceFlush(ctx context.Context) error {
	if e.flushFunc != nil {
		return e.flushFunc(ctx)
	}
	return nil
}

func (e *fnExporter) Shutdown(ctx context.Context) error {
	if e.shutdownFunc != nil {
		return e.shutdownFunc(ctx)
	}
	return nil
}

type periodicReaderTestSuite struct {
	*readerTestSuite

	ErrReader *PeriodicReader
}

func (ts *periodicReaderTestSuite) SetupTest() {
	e := &fnExporter{
		exportFunc:   func(context.Context, *metricdata.ResourceMetrics) error { return assert.AnError },
		flushFunc:    func(context.Context) error { return assert.AnError },
		shutdownFunc: func(context.Context) error { return assert.AnError },
	}

	ts.ErrReader = NewPeriodicReader(e, WithProducer(testExternalProducer{}))
	ts.ErrReader.register(testSDKProducer{})
}

func (ts *periodicReaderTestSuite) TearDownTest() {
	ts.readerTestSuite.TearDownTest()

	_ = ts.ErrReader.Shutdown(context.Background())
}

func (ts *periodicReaderTestSuite) TestForceFlushPropagated() {
	ts.Equal(assert.AnError, ts.ErrReader.ForceFlush(context.Background()))
}

func (ts *periodicReaderTestSuite) TestShutdownPropagated() {
	ts.Equal(assert.AnError, ts.ErrReader.Shutdown(context.Background()))
}

func TestPeriodicReader(t *testing.T) {
	suite.Run(t, &periodicReaderTestSuite{
		readerTestSuite: &readerTestSuite{
			Factory: func(opts ...ReaderOption) Reader {
				var popts []PeriodicReaderOption
				for _, o := range opts {
					popts = append(popts, o)
				}
				return NewPeriodicReader(new(fnExporter), popts...)
			},
		},
	})
}

type chErrorHandler struct {
	Err chan error
}

func newChErrorHandler() *chErrorHandler {
	return &chErrorHandler{
		Err: make(chan error, 1),
	}
}

func (eh chErrorHandler) Handle(err error) {
	eh.Err <- err
}

func TestPeriodicReaderRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Register an error handler to validate export errors are passed to
		// otel.Handle.
		eh := newChErrorHandler()
		setErrorHandler(t, eh)

		exp := &fnExporter{
			exportFunc: func(_ context.Context, m *metricdata.ResourceMetrics) error {
				// The testSDKProducer produces testResourceMetricsAB.
				assert.Equal(t, testResourceMetricsAB(), *m)
				return assert.AnError
			},
		}

		r := NewPeriodicReader(exp, WithProducer(testExternalProducer{}))
		r.register(testSDKProducer{})
		// Blocking here lets synctest advance the virtual clock, firing the ticker.
		assert.Equal(t, assert.AnError, <-eh.Err)

		// Stop the run goroutine so the synctest bubble can exit cleanly.
		_ = r.Shutdown(t.Context())
	})
}

func TestPeriodicReaderShutdownLetsInFlightExportFinish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := make(chan struct{})
		release := make(chan struct{})
		var (
			calls       atomic.Int64
			firstCancel atomic.Bool
		)
		exp := &fnExporter{
			exportFunc: func(ctx context.Context, _ *metricdata.ResourceMetrics) error {
				if calls.Add(1) != 1 {
					return nil
				}
				// The periodic export that Shutdown has to wait for.
				close(started)
				<-release
				firstCancel.Store(ctx.Err() != nil)
				return nil
			},
		}

		r := NewPeriodicReader(exp, WithProducer(testExternalProducer{}))
		r.register(testSDKProducer{})
		<-started

		done := make(chan error, 1)
		go func() { done <- r.Shutdown(t.Context()) }()

		// Shutdown must not cancel the export that is in flight.
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("Shutdown returned before the in-flight export finished: %v", err)
		default:
		}

		close(release)
		require.NoError(t, <-done)
		assert.False(t, firstCancel.Load(), "in-flight export was canceled")
		assert.Equal(t, int64(2), calls.Load(), "periodic export and the final flush")
	})
}

func TestPeriodicReaderShutdownSkipsPendingTick(t *testing.T) {
	// A tick that became ready while an export was in flight must not start
	// another export once Shutdown has asked the run loop to stop. The select
	// is random between ready cases, so repeat to make a miss certain.
	for range 10 {
		synctest.Test(t, func(t *testing.T) {
			started := make(chan struct{})
			release := make(chan struct{})
			var calls atomic.Int64
			exp := &fnExporter{
				exportFunc: func(context.Context, *metricdata.ResourceMetrics) error {
					if calls.Add(1) == 1 {
						close(started)
						<-release
					}
					return nil
				},
			}

			r := NewPeriodicReader(exp, WithProducer(testExternalProducer{}), WithInterval(time.Second))
			r.register(testSDKProducer{})
			<-started
			// Let several intervals pass so a tick is waiting.
			time.Sleep(3 * time.Second)

			done := make(chan error, 1)
			go func() { done <- r.Shutdown(t.Context()) }()
			synctest.Wait()
			close(release)
			require.NoError(t, <-done)
			assert.Equal(t, int64(2), calls.Load(), "periodic export and the final flush only")
		})
	}
}

func TestPeriodicReaderShutdownCancelsInFlightExportOnTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := make(chan struct{})
		var (
			calls    atomic.Int64
			canceled atomic.Bool
			flushErr atomic.Value
			flushDL  atomic.Int64
		)
		exp := &fnExporter{
			exportFunc: func(ctx context.Context, _ *metricdata.ResourceMetrics) error {
				if calls.Add(1) == 1 {
					close(started)
					<-ctx.Done()
					canceled.Store(true)
					return ctx.Err()
				}
				err := ctx.Err()
				flushErr.Store(&err)
				if dl, ok := ctx.Deadline(); ok {
					flushDL.Store(int64(time.Until(dl)))
				}
				return nil
			},
		}

		r := NewPeriodicReader(exp, WithProducer(testExternalProducer{}))
		r.register(testSDKProducer{})
		<-started

		// The export never finishes on its own, so Shutdown has to cancel it
		// instead of blocking forever, and it has to do so early enough that
		// the final flush still has time left.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		start := time.Now()
		_ = r.Shutdown(ctx)
		assert.Equal(t, time.Second/2, time.Since(start), "the in-flight export is canceled at half of the caller's deadline")
		assert.True(t, canceled.Load(), "the in-flight export is canceled when the wait is over")
		assert.Nil(t, *flushErr.Load().(*error), "the final flush gets a live context")
		assert.Equal(t, int64(time.Second/2), flushDL.Load(), "the final flush keeps the other half of the deadline")
	})
}

func TestPeriodicReaderBatching(t *testing.T) {
	var exported []metricdata.ResourceMetrics
	exp := &fnExporter{
		exportFunc: func(_ context.Context, m *metricdata.ResourceMetrics) error {
			exported = append(exported, *m)
			return nil
		},
	}

	ts1, ts2, ts3 := time.Now(), time.Now(), time.Now()
	testMetrics := []metricdata.ScopeMetrics{{
		Scope: instrumentation.Scope{Name: "sdk/metric/test/reader/internal"},
		Metrics: []metricdata.Metrics{{
			Name: "metric1",
			Data: metricdata.Gauge[int64]{
				DataPoints: []metricdata.DataPoint[int64]{{
					Attributes: attribute.NewSet(attribute.String("user", "david")),
					StartTime:  ts1, Time: ts1.Add(time.Second), Value: 1,
				}},
			},
		}, {
			Name: "metric2",
			Data: metricdata.Gauge[int64]{
				DataPoints: []metricdata.DataPoint[int64]{
					{
						Attributes: attribute.NewSet(attribute.String("user", "tyler")),
						StartTime:  ts2,
						Time:       ts2.Add(time.Second),
						Value:      10,
					},
					{
						Attributes: attribute.NewSet(attribute.String("user", "robert")),
						StartTime:  ts3,
						Time:       ts3.Add(time.Second),
						Value:      100,
					},
				},
			},
		}},
	}}

	r := NewPeriodicReader(
		exp,
		WithMaxExportBatchSize(2),
		WithProducer(testExternalProducer{
			produceFunc: func(context.Context) ([]metricdata.ScopeMetrics, error) {
				return testMetrics, nil
			},
		}),
	)
	// testSDKProducer generates 2 Data Points (testResourceMetricsAB)
	r.register(testSDKProducer{})

	// Trigger export via ForceFlush
	assert.NoError(t, r.ForceFlush(t.Context()))

	// We should have a total of 4 data points
	// testSDKProducer: 1
	// testExternalProducer: 3
	// Max batch size is 2, so it should split into 2 batches (2 + 2)
	assert.Len(t, exported, 2)

	dpCount := 0
	for _, batch := range exported {
		batchPoints := 0
		for _, sm := range batch.ScopeMetrics {
			for _, m := range sm.Metrics {
				batchPoints += metricDPC(m)
			}
		}
		assert.LessOrEqual(t, batchPoints, 2)
		dpCount += batchPoints
	}
	assert.Equal(t, 4, dpCount)

	_ = r.Shutdown(t.Context())
}

func TestPeriodicReaderBatching_Disabled(t *testing.T) {
	for _, opt := range [][]PeriodicReaderOption{
		nil,
		{WithMaxExportBatchSize(0)},
		{WithMaxExportBatchSize(-1)},
	} {
		var exported []metricdata.ResourceMetrics
		exp := &fnExporter{
			exportFunc: func(_ context.Context, m *metricdata.ResourceMetrics) error {
				cp := *m
				cp.ScopeMetrics = append([]metricdata.ScopeMetrics(nil), m.ScopeMetrics...)
				exported = append(exported, cp)
				return nil
			},
		}

		ts1, ts2, ts3 := time.Now(), time.Now(), time.Now()
		testMetrics := []metricdata.ScopeMetrics{{
			Scope: instrumentation.Scope{Name: "sdk/metric/test/reader/internal"},
			Metrics: []metricdata.Metrics{{
				Name: "metric1",
				Data: metricdata.Gauge[int64]{
					DataPoints: []metricdata.DataPoint[int64]{{
						Attributes: attribute.NewSet(attribute.String("user", "david")),
						StartTime:  ts1, Time: ts1.Add(time.Second), Value: 1,
					}},
				},
			}, {
				Name: "metric2",
				Data: metricdata.Gauge[int64]{
					DataPoints: []metricdata.DataPoint[int64]{
						{
							Attributes: attribute.NewSet(attribute.String("user", "tyler")),
							StartTime:  ts2,
							Time:       ts2.Add(time.Second),
							Value:      10,
						},
						{
							Attributes: attribute.NewSet(attribute.String("user", "robert")),
							StartTime:  ts3,
							Time:       ts3.Add(time.Second),
							Value:      100,
						},
					},
				},
			}},
		}}

		opts := append([]PeriodicReaderOption{
			WithProducer(testExternalProducer{
				produceFunc: func(context.Context) ([]metricdata.ScopeMetrics, error) {
					return testMetrics, nil
				},
			}),
		}, opt...)

		r := NewPeriodicReader(exp, opts...)
		r.register(testSDKProducer{})

		assert.NoError(t, r.ForceFlush(t.Context()))
		assert.Len(t, exported, 1)

		dpCount := 0
		for _, sm := range exported[0].ScopeMetrics {
			for _, m := range sm.Metrics {
				dpCount += metricDPC(m)
			}
		}
		assert.Equal(t, 4, dpCount)

		_ = r.Shutdown(t.Context())
	}
}

func TestPeriodicReaderBatching_WithoutCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		timeout := 200 * time.Millisecond

		var exportCount int
		done := make(chan struct{})
		exp := &fnExporter{
			exportFunc: func(ctx context.Context, _ *metricdata.ResourceMetrics) error {
				exportCount++
				// Simulate export taking some time
				select {
				case <-time.After(100 * time.Millisecond):
					if exportCount == 2 {
						close(done)
					}
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			},
		}

		r := NewPeriodicReader(exp, WithTimeout(timeout), WithMaxExportBatchSize(1))

		r.register(testSDKProducer{
			produceFunc: func(ctx context.Context, rm *metricdata.ResourceMetrics) error {
				// Simulate Collect taking time (150ms)
				// So when we enter the loop, only 50ms are left of the top-level 200ms timeout!
				select {
				case <-time.After(150 * time.Millisecond):
				case <-ctx.Done():
					return ctx.Err()
				}

				*rm = testResourceMetricsAB() // Has 2 data points
				return nil
			},
		})

		// Blocking here lets synctest advance the virtual clock, firing the ticker.
		<-done

		assert.Equal(t, 2, exportCount)

		// Stop the run goroutine so the synctest bubble can exit cleanly.
		_ = r.Shutdown(t.Context())
	})
}

func TestPeriodicReaderFlushesPending(t *testing.T) {
	expFunc := func(t *testing.T) (exp Exporter, called *bool) {
		called = new(bool)
		return &fnExporter{
			exportFunc: func(_ context.Context, m *metricdata.ResourceMetrics) error {
				// The testSDKProducer produces testResourceMetricsA.
				assert.Equal(t, testResourceMetricsAB(), *m)
				*called = true
				return assert.AnError
			},
		}, called
	}

	t.Run("ForceFlush", func(t *testing.T) {
		exp, called := expFunc(t)
		r := NewPeriodicReader(exp, WithProducer(testExternalProducer{}))
		r.register(testSDKProducer{})
		assert.Equal(t, assert.AnError, r.ForceFlush(t.Context()), "export error not returned")
		assert.True(t, *called, "exporter Export method not called, pending telemetry not flushed")

		// Ensure Reader is allowed clean up attempt.
		_ = r.Shutdown(t.Context())
	})

	t.Run("ForceFlush timeout on producer", func(t *testing.T) {
		exp, called := expFunc(t)
		timeout := time.Millisecond
		r := NewPeriodicReader(exp, WithTimeout(timeout), WithProducer(testExternalProducer{}))
		r.register(testSDKProducer{
			produceFunc: func(ctx context.Context, rm *metricdata.ResourceMetrics) error {
				select {
				case <-time.After(timeout + time.Second):
					*rm = testResourceMetricsA()
				case <-ctx.Done():
					// we timed out before we could collect metrics
					return ctx.Err()
				}
				return nil
			},
		})
		assert.ErrorIs(t, r.ForceFlush(t.Context()), context.DeadlineExceeded)
		assert.False(t, *called, "exporter Export method called when it should have failed before export")

		// Ensure Reader is allowed clean up attempt.
		_ = r.Shutdown(t.Context())
	})

	t.Run("ForceFlush timeout on external producer", func(t *testing.T) {
		exp, called := expFunc(t)
		timeout := time.Millisecond
		r := NewPeriodicReader(exp, WithTimeout(timeout), WithProducer(testExternalProducer{
			produceFunc: func(ctx context.Context) ([]metricdata.ScopeMetrics, error) {
				select {
				case <-time.After(timeout + time.Second):
				case <-ctx.Done():
					// we timed out before we could collect metrics
					return nil, ctx.Err()
				}
				return []metricdata.ScopeMetrics{testScopeMetricsA()}, nil
			},
		}))
		r.register(testSDKProducer{})
		assert.ErrorIs(t, r.ForceFlush(t.Context()), context.DeadlineExceeded)
		assert.False(t, *called, "exporter Export method called when it should have failed before export")

		// Ensure Reader is allowed clean up attempt.
		_ = r.Shutdown(t.Context())
	})

	t.Run("ForceFlush timeout on export with batching", func(t *testing.T) {
		timeout := 200 * time.Millisecond

		var exportCount int
		exp := &fnExporter{
			exportFunc: func(ctx context.Context, _ *metricdata.ResourceMetrics) error {
				exportCount++
				select {
				case <-time.After(100 * time.Millisecond):
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			},
		}

		ts1 := time.Now()
		r := NewPeriodicReader(exp, WithTimeout(timeout), WithMaxExportBatchSize(1), WithProducer(testExternalProducer{
			produceFunc: func(_ context.Context) ([]metricdata.ScopeMetrics, error) {
				return []metricdata.ScopeMetrics{{
					Scope: instrumentation.Scope{Name: "test"},
					Metrics: []metricdata.Metrics{{
						Name: "metric1",
						Data: metricdata.Gauge[int64]{
							DataPoints: []metricdata.DataPoint[int64]{
								{Value: 1, Time: ts1},
								{Value: 2, Time: ts1},
							},
						},
					}},
				}}, nil
			},
		}))
		r.register(testSDKProducer{
			produceFunc: func(_ context.Context, _ *metricdata.ResourceMetrics) error {
				return nil
			},
		})

		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()
		err := r.ForceFlush(ctx)
		assert.NoError(t, err)
		assert.Equal(t, 2, exportCount)

		_ = r.Shutdown(t.Context())
	})

	t.Run("Shutdown", func(t *testing.T) {
		exp, called := expFunc(t)
		r := NewPeriodicReader(exp, WithProducer(testExternalProducer{}))
		r.register(testSDKProducer{})
		assert.Equal(t, assert.AnError, r.Shutdown(t.Context()), "export error not returned")
		assert.True(t, *called, "exporter Export method not called, pending telemetry not flushed")
	})

	t.Run("Shutdown timeout on producer", func(t *testing.T) {
		exp, called := expFunc(t)
		timeout := time.Millisecond
		r := NewPeriodicReader(exp, WithTimeout(timeout), WithProducer(testExternalProducer{}))
		r.register(testSDKProducer{
			produceFunc: func(ctx context.Context, rm *metricdata.ResourceMetrics) error {
				select {
				case <-time.After(timeout + time.Second):
					*rm = testResourceMetricsA()
				case <-ctx.Done():
					// we timed out before we could collect metrics
					return ctx.Err()
				}
				return nil
			},
		})
		assert.ErrorIs(t, r.Shutdown(t.Context()), context.DeadlineExceeded)
		assert.False(t, *called, "exporter Export method called when it should have failed before export")
	})

	t.Run("Shutdown timeout on external producer", func(t *testing.T) {
		exp, called := expFunc(t)
		timeout := time.Millisecond
		r := NewPeriodicReader(exp, WithTimeout(timeout), WithProducer(testExternalProducer{
			produceFunc: func(ctx context.Context) ([]metricdata.ScopeMetrics, error) {
				select {
				case <-time.After(timeout + time.Second):
				case <-ctx.Done():
					// we timed out before we could collect metrics
					return nil, ctx.Err()
				}
				return []metricdata.ScopeMetrics{testScopeMetricsA()}, nil
			},
		}))
		r.register(testSDKProducer{})
		assert.ErrorIs(t, r.Shutdown(t.Context()), context.DeadlineExceeded)
		assert.False(t, *called, "exporter Export method called when it should have failed before export")
	})

	t.Run("Shutdown timeout on export with batching", func(t *testing.T) {
		timeout := 200 * time.Millisecond

		var exportCount int
		exp := &fnExporter{
			exportFunc: func(ctx context.Context, _ *metricdata.ResourceMetrics) error {
				exportCount++
				select {
				case <-time.After(50 * time.Millisecond):
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			},
		}

		ts1 := time.Now()
		r := NewPeriodicReader(exp, WithTimeout(timeout), WithMaxExportBatchSize(1), WithProducer(testExternalProducer{
			produceFunc: func(_ context.Context) ([]metricdata.ScopeMetrics, error) {
				return []metricdata.ScopeMetrics{{
					Scope: instrumentation.Scope{Name: "test"},
					Metrics: []metricdata.Metrics{{
						Name: "metric1",
						Data: metricdata.Gauge[int64]{
							DataPoints: []metricdata.DataPoint[int64]{
								{Value: 1, Time: ts1},
								{Value: 2, Time: ts1},
							},
						},
					}},
				}}, nil
			},
		}))
		r.register(testSDKProducer{
			produceFunc: func(_ context.Context, _ *metricdata.ResourceMetrics) error {
				return nil
			},
		})

		err := r.Shutdown(t.Context())
		assert.NoError(t, err)
		assert.Equal(t, 2, exportCount)
	})
}

func TestPeriodicReaderMultipleForceFlush(t *testing.T) {
	ctx := t.Context()
	r := NewPeriodicReader(new(fnExporter), WithProducer(testExternalProducer{}))
	r.register(testSDKProducer{})
	require.NoError(t, r.ForceFlush(ctx))
	require.NoError(t, r.ForceFlush(ctx))
	require.NoError(t, r.Shutdown(ctx))
}

func BenchmarkPeriodicReader(b *testing.B) {
	r := NewPeriodicReader(new(fnExporter))
	b.Run("Collect", benchReaderCollectFunc(r))
	require.NoError(b, r.Shutdown(b.Context()))
}

func TestPeriodicReaderTemporality(t *testing.T) {
	tests := []struct {
		name     string
		exporter *fnExporter
		// Currently only testing constant temporality. This should be expanded
		// if we put more advanced selection in the SDK
		wantTemporality metricdata.Temporality
	}{
		{
			name:            "default",
			exporter:        new(fnExporter),
			wantTemporality: metricdata.CumulativeTemporality,
		},
		{
			name:            "delta",
			exporter:        &fnExporter{temporalityFunc: deltaTemporalitySelector},
			wantTemporality: metricdata.DeltaTemporality,
		},
		{
			name:            "cumulative",
			exporter:        &fnExporter{temporalityFunc: cumulativeTemporalitySelector},
			wantTemporality: metricdata.CumulativeTemporality,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var undefinedInstrument InstrumentKind
			rdr := NewPeriodicReader(tt.exporter)
			assert.Equal(t, tt.wantTemporality.String(), rdr.temporality(undefinedInstrument).String())
		})
	}
}

func TestPeriodicReaderCollect(t *testing.T) {
	expiredCtx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-1))
	defer cancel()

	tests := []struct {
		name        string
		ctx         context.Context
		expectedErr error
	}{
		{
			name:        "with a valid context",
			ctx:         t.Context(),
			expectedErr: nil,
		},
		{
			name:        "with an expired context",
			ctx:         expiredCtx,
			expectedErr: context.DeadlineExceeded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rdr := NewPeriodicReader(new(fnExporter))
			mp := NewMeterProvider(WithReader(rdr))
			meter := mp.Meter("test")

			// Ensure the pipeline has a callback setup
			testM, err := meter.Int64ObservableCounter("test")
			assert.NoError(t, err)
			_, err = meter.RegisterCallback(func(context.Context, metric.Observer) error {
				return nil
			}, testM)
			assert.NoError(t, err)

			rm := &metricdata.ResourceMetrics{}
			assert.Equal(t, tt.expectedErr, rdr.Collect(tt.ctx, rm))
		})
	}
}

func TestPeriodicReaderInstrumentation(t *testing.T) {
	// Set up a global MeterProvider to collect the instrumentation metrics.
	// The PeriodicReader's instrumentation emits metrics to the global MeterProvider.
	// Create ManualReader before enabling observability so it does not
	// record its own collection metrics into instrumentationMP.
	instrumentationReader := NewManualReader()
	instrumentationMP := NewMeterProvider(WithReader(instrumentationReader))
	t.Cleanup(func() { _ = instrumentationMP.Shutdown(t.Context()) })
	setMeterProvider(t, instrumentationMP)

	// Enable SDK observability.
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

	// Create a periodic reader with an exporter that returns an error on export but not shutdown
	exp := &fnExporter{
		exportFunc: func(context.Context, *metricdata.ResourceMetrics) error {
			return assert.AnError
		},
		shutdownFunc: func(context.Context) error {
			return nil // No error on shutdown
		},
	}

	periodicReader := NewPeriodicReader(exp)
	t.Cleanup(func() { _ = periodicReader.Shutdown(t.Context()) })
	periodicReader.register(testSDKProducer{})

	// Exercise a collect (producer data).
	var got metricdata.ResourceMetrics
	require.NoError(t, periodicReader.Collect(t.Context(), &got))

	// Trigger a collection and export (which exercises the instrumentation)
	err := periodicReader.ForceFlush(t.Context())
	assert.Error(t, err, "expected error from exporter")

	// Collect the instrumentation metrics from the global MeterProvider
	var instrumentationMetrics metricdata.ResourceMetrics
	require.NoError(t, instrumentationReader.Collect(t.Context(), &instrumentationMetrics))

	targetName := otelconv.SDKMetricReaderCollectionDuration{}.Name()
	targetDesc := otelconv.SDKMetricReaderCollectionDuration{}.Description()
	targetUnit := otelconv.SDKMetricReaderCollectionDuration{}.Unit()

	// Find the SDK reader self-metric in the instrumentation metrics.
	foundMetric := findMetricByName(&instrumentationMetrics, targetName)
	require.NotNil(t, foundMetric, "SDK reader self-metric %q should be found in instrumentation metrics", targetName)

	// Basic identity checks (don't assert scope name/version; that can vary).
	assert.Equal(t, targetName, foundMetric.Name)
	assert.Equal(t, targetDesc, foundMetric.Description)
	assert.Equal(t, targetUnit, foundMetric.Unit)

	// Must be a histogram with cumulative temporality.
	hist, ok := foundMetric.Data.(metricdata.Histogram[float64])
	require.True(t, ok, "expected histogram data")
	assert.Equal(t, metricdata.CumulativeTemporality, hist.Temporality)
	require.NotEmpty(t, hist.DataPoints)

	// Check base attributes on one datapoint (flexibly).
	dp := hist.DataPoints[0]
	attrs := dp.Attributes.ToSlice()
	t.Logf("observability attrs: %v", attrs)

	const expectedComponentType = "periodic_metric_reader"

	var hasName, hasType bool
	for _, a := range attrs {
		switch a.Key {
		case "otel.component.name":
			if s := a.Value.AsString(); s != "" && strings.Contains(s, "metric_reader") {
				hasName = true
			}
		case "otel.component.type":
			if a.Value.AsString() == expectedComponentType {
				hasType = true
			}
		}
	}
	assert.True(t, hasName, "expected non-empty otel.component.name containing 'metric_reader'")
	assert.True(t, hasType, "expected otel.component.type == %q", expectedComponentType)
}

func TestPeriodicReaderInstrumentationError(t *testing.T) {
	// Enable SDK observability.
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

	// Create an error handler to capture the error from otel.Handle().
	eh := newChErrorHandler()
	setErrorHandler(t, eh)

	// Set up a MeterProvider that returns errors when creating instruments.
	// This simulates the error path in NewPeriodicReader where observ.NewInstrumentation fails.
	mp := &errMeterProvider{err: assert.AnError}
	setMeterProvider(t, mp)

	// Create a periodic reader - this should trigger the error path
	exp := &fnExporter{}
	periodicReader := NewPeriodicReader(exp)
	t.Cleanup(func() { _ = periodicReader.Shutdown(t.Context()) })

	// Verify that the error was handled via otel.Handle()
	select {
	case err := <-eh.Err:
		assert.Error(t, err, "expected error to be handled")
		assert.ErrorIs(t, err, assert.AnError, "expected the error from NewInstrumentation")
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for error to be handled")
	}

	// Verify the reader is still functional despite the instrumentation error
	periodicReader.register(testSDKProducer{})
	var rm metricdata.ResourceMetrics
	assert.NoError(t, periodicReader.Collect(t.Context(), &rm), "reader should still work without instrumentation")
}

// errMeterProvider is a test helper that returns errors when creating instruments.
type errMeterProvider struct {
	metric.MeterProvider
	err error
}

func (m *errMeterProvider) Meter(string, ...metric.MeterOption) metric.Meter {
	return &errMeter{err: m.err}
}

type errMeter struct {
	metric.Meter
	err error
}

func (m *errMeter) Float64Histogram(string, ...metric.Float64HistogramOption) (metric.Float64Histogram, error) {
	return nil, m.err
}

// createMetricDataTestProducer creates a producer using patterns from metricdatatest.
func createMetricDataTestProducer() testSDKProducer {
	return testSDKProducer{
		produceFunc: func(_ context.Context, rm *metricdata.ResourceMetrics) error {
			start := time.Now().Add(-time.Minute)
			end := time.Now()

			// Create attribute sets using common patterns
			aliceAttrs := attribute.NewSet(attribute.String("user", "alice"), attribute.String("env", "prod"))
			bobAttrs := attribute.NewSet(attribute.String("user", "bob"), attribute.String("env", "staging"))
			charlieAttrs := attribute.NewSet(attribute.String("user", "charlie"), attribute.String("env", "dev"))

			// Create exemplars for histogram metrics
			exemplars := []metricdata.Exemplar[float64]{
				{
					FilteredAttributes: []attribute.KeyValue{attribute.String("trace", "span-1")},
					Time:               end,
					Value:              15.5,
					SpanID:             []byte{1, 2, 3, 4, 5, 6, 7, 8},
					TraceID:            []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
				},
			}

			// Define different metric types using metricdatatest patterns
			createScopeMetrics := func(scopeIdx int) metricdata.ScopeMetrics {
				metrics := []metricdata.Metrics{
					// Counter metrics
					{
						Name:        fmt.Sprintf("requests_total_%d", scopeIdx),
						Description: "Total number of requests",
						Unit:        "1",
						Data: metricdata.Sum[int64]{
							Temporality: metricdata.CumulativeTemporality,
							IsMonotonic: true,
							DataPoints: []metricdata.DataPoint[int64]{
								{Attributes: aliceAttrs, StartTime: start, Time: end, Value: 100 + int64(scopeIdx*10)},
								{Attributes: bobAttrs, StartTime: start, Time: end, Value: 150 + int64(scopeIdx*15)},
								{Attributes: charlieAttrs, StartTime: start, Time: end, Value: 75 + int64(scopeIdx*5)},
							},
						},
					},
					// Gauge metrics
					{
						Name:        fmt.Sprintf("memory_usage_%d", scopeIdx),
						Description: "Memory usage in MB",
						Unit:        "MB",
						Data: metricdata.Gauge[float64]{
							DataPoints: []metricdata.DataPoint[float64]{
								{Attributes: aliceAttrs, Time: end, Value: 512.5 + float64(scopeIdx*10)},
								{Attributes: bobAttrs, Time: end, Value: 768.2 + float64(scopeIdx*20)},
								{Attributes: charlieAttrs, Time: end, Value: 256.8 + float64(scopeIdx*5)},
							},
						},
					},
					// Histogram metrics
					{
						Name:        fmt.Sprintf("request_duration_%d", scopeIdx),
						Description: "Request duration histogram",
						Unit:        "ms",
						Data: metricdata.Histogram[float64]{
							Temporality: metricdata.CumulativeTemporality,
							DataPoints: []metricdata.HistogramDataPoint[float64]{
								{
									Attributes:   aliceAttrs,
									StartTime:    start,
									Time:         end,
									Count:        100,
									Sum:          1500.5,
									Min:          metricdata.NewExtrema(1.0),
									Max:          metricdata.NewExtrema(50.0),
									Bounds:       []float64{1, 5, 10, 25, 50, 100, 250, 500},
									BucketCounts: []uint64{10, 20, 30, 25, 10, 4, 1, 0, 0},
									Exemplars:    exemplars,
								},
								{
									Attributes:   bobAttrs,
									StartTime:    start,
									Time:         end,
									Count:        80,
									Sum:          1200.3,
									Min:          metricdata.NewExtrema(2.0),
									Max:          metricdata.NewExtrema(45.0),
									Bounds:       []float64{1, 5, 10, 25, 50, 100, 250, 500},
									BucketCounts: []uint64{5, 15, 25, 20, 10, 4, 1, 0, 0},
									Exemplars:    exemplars,
								},
							},
						},
					},
					// Exponential Histogram
					{
						Name:        fmt.Sprintf("response_size_%d", scopeIdx),
						Description: "Response size exponential histogram",
						Unit:        "bytes",
						Data: metricdata.ExponentialHistogram[float64]{
							Temporality: metricdata.CumulativeTemporality,
							DataPoints: []metricdata.ExponentialHistogramDataPoint[float64]{
								{
									Attributes: aliceAttrs,
									StartTime:  start,
									Time:       end,
									Count:      50,
									Sum:        25000.0,
									Min:        metricdata.NewExtrema(100.0),
									Max:        metricdata.NewExtrema(2000.0),
									Scale:      2,
									ZeroCount:  2,
									Exemplars:  exemplars,
								},
							},
						},
					},
				}

				return metricdata.ScopeMetrics{
					Scope: instrumentation.Scope{
						Name:    fmt.Sprintf("benchmark/scope/%d", scopeIdx),
						Version: "1.0.0",
					},
					Metrics: metrics,
				}
			}

			// Create multiple scopes for comprehensive test data
			var scopeMetrics []metricdata.ScopeMetrics
			for i := range 20 { // 20 scopes with 4 metrics each = 80 total metrics
				scopeMetrics = append(scopeMetrics, createScopeMetrics(i))
			}

			*rm = metricdata.ResourceMetrics{
				Resource:     resource.NewSchemaless(attribute.String("service.name", "benchmark-test")),
				ScopeMetrics: scopeMetrics,
			}
			return nil
		},
	}
}

func BenchmarkPeriodicReaderInstrumentation(b *testing.B) {
	run := func(b *testing.B, withInstrumentationMP bool) {
		// Suppress internal logging messages for cleaner benchmark output
		setLogger(b, logr.Discard())

		// Suppress error handler messages for cleaner benchmark output
		setErrorHandler(b, otel.ErrorHandlerFunc(func(error) {}))

		if withInstrumentationMP {
			// Set up and register a meter provider for instrumentation to use.
			instrumentationReader := NewManualReader()
			instrumentationMP := NewMeterProvider(WithReader(instrumentationReader))
			b.Cleanup(func() {
				_ = instrumentationMP.Shutdown(b.Context())
			})
			setMeterProvider(b, instrumentationMP)
		}

		var exportCallCount int64
		exp := &fnExporter{
			exportFunc: func(_ context.Context, _ *metricdata.ResourceMetrics) error {
				// Count exports to ensure they're happening
				exportCallCount++
				return nil
			},
			shutdownFunc: func(context.Context) error {
				return nil
			},
		}

		r := NewPeriodicReader(exp)
		// Register with producer using metricdatatest patterns for realistic benchmark data
		r.register(createMetricDataTestProducer())
		b.Cleanup(func() {
			_ = r.Shutdown(b.Context()) // Ignore error in cleanup
		})

		rm := &metricdata.ResourceMetrics{}

		b.ReportAllocs()
		b.ResetTimer()

		for b.Loop() {
			// Test the full collect and export operation (simulating what collectAndExport does)
			err := r.Collect(b.Context(), rm)
			if err == nil {
				err = exp.Export(b.Context(), rm)
			}
			_ = err // Ignore error for benchmark
		}

		b.StopTimer()
		if exportCallCount == 0 {
			b.Fatalf("Expected exports to be called, but got 0")
		}
	}

	b.Run("NoObservability", func(b *testing.B) {
		b.Setenv("OTEL_GO_X_OBSERVABILITY", "false")
		run(b, false)
	})

	b.Run("Observability", func(b *testing.B) {
		b.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
		run(b, true)
	})
}

func BenchmarkPeriodicReader_collectAndExport(b *testing.B) {
	b.Run("WithoutExternalProducer", func(b *testing.B) {
		exp := &fnExporter{
			exportFunc: func(_ context.Context, _ *metricdata.ResourceMetrics) error { return nil },
		}
		r := NewPeriodicReader(exp)
		r.register(testSDKProducer{
			produceFunc: func(_ context.Context, rm *metricdata.ResourceMetrics) error {
				if cap(rm.ScopeMetrics) == 0 {
					rm.ScopeMetrics = make([]metricdata.ScopeMetrics, 1)
				} else {
					rm.ScopeMetrics = rm.ScopeMetrics[:1]
				}
				rm.ScopeMetrics[0] = metricdata.ScopeMetrics{
					Scope: instrumentation.Scope{Name: "benchmark"},
				}
				return nil
			},
		})
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = r.collectAndExport(b.Context())
		}
	})

	b.Run("WithExternalProducer", func(b *testing.B) {
		exp := &fnExporter{
			exportFunc: func(_ context.Context, _ *metricdata.ResourceMetrics) error { return nil },
		}
		externalData := []metricdata.ScopeMetrics{
			{
				Scope: instrumentation.Scope{Name: "external"},
			},
		}
		ep := testExternalProducer{
			produceFunc: func(_ context.Context) ([]metricdata.ScopeMetrics, error) {
				return externalData, nil
			},
		}
		r := NewPeriodicReader(exp, WithProducer(ep))
		r.register(testSDKProducer{
			produceFunc: func(_ context.Context, rm *metricdata.ResourceMetrics) error {
				if cap(rm.ScopeMetrics) == 0 {
					rm.ScopeMetrics = make([]metricdata.ScopeMetrics, 1, 2)
				} else {
					rm.ScopeMetrics = rm.ScopeMetrics[:1]
				}
				rm.ScopeMetrics[0] = metricdata.ScopeMetrics{
					Scope: instrumentation.Scope{Name: "benchmark"},
				}
				return nil
			},
		})
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = r.collectAndExport(b.Context())
		}
	})
}

func TestPeriodicReader_ExternalProducerOwnership(t *testing.T) {
	exp := &fnExporter{
		exportFunc: func(_ context.Context, _ *metricdata.ResourceMetrics) error { return nil },
	}

	externalData := []metricdata.ScopeMetrics{
		{
			Scope: instrumentation.Scope{Name: "external-scope"},
			Metrics: []metricdata.Metrics{{
				Name: "external-metric",
				Data: metricdata.Sum[int64]{},
			}},
		},
	}

	ep := testExternalProducer{
		produceFunc: func(_ context.Context) ([]metricdata.ScopeMetrics, error) {
			return externalData, nil
		},
	}

	r := NewPeriodicReader(exp, WithProducer(ep))
	var callCount int
	sp := testSDKProducer{
		produceFunc: func(_ context.Context, rm *metricdata.ResourceMetrics) error {
			callCount++
			needed := 1
			if callCount >= 2 {
				needed = 2
			}
			if cap(rm.ScopeMetrics) >= needed {
				rm.ScopeMetrics = rm.ScopeMetrics[:needed]
			} else {
				rm.ScopeMetrics = make([]metricdata.ScopeMetrics, needed)
			}
			rm.ScopeMetrics[0] = metricdata.ScopeMetrics{
				Scope: instrumentation.Scope{Name: "internal-scope-1"},
			}
			if needed >= 2 {
				// Simulate pipeline.produce reusing the inner slice capacity
				if len(rm.ScopeMetrics[1].Metrics) > 0 {
					rm.ScopeMetrics[1].Metrics[0].Name = "corrupted-by-internal"
				}
				rm.ScopeMetrics[1].Scope = instrumentation.Scope{Name: "internal-scope-2"}
			}
			return nil
		},
	}
	r.register(sp)

	_ = r.collectAndExport(t.Context())
	_ = r.collectAndExport(t.Context())

	assert.Equal(t, "external-metric", externalData[0].Metrics[0].Name, "external producer data was corrupted")
}

func TestPeriodicReader_ExporterTruncatesSlice(t *testing.T) {
	exp := &fnExporter{
		exportFunc: func(_ context.Context, m *metricdata.ResourceMetrics) error {
			if len(m.ScopeMetrics) > 0 {
				m.ScopeMetrics = m.ScopeMetrics[:0]
			}
			return nil
		},
		shutdownFunc: func(context.Context) error { return nil },
	}

	externalData := []metricdata.ScopeMetrics{
		{
			Scope: instrumentation.Scope{Name: "external"},
		},
	}
	ep := testExternalProducer{
		produceFunc: func(_ context.Context) ([]metricdata.ScopeMetrics, error) {
			return externalData, nil
		},
	}

	r := NewPeriodicReader(exp, WithProducer(ep))
	sp := testSDKProducer{
		produceFunc: func(_ context.Context, rm *metricdata.ResourceMetrics) error {
			if cap(rm.ScopeMetrics) == 0 {
				rm.ScopeMetrics = make([]metricdata.ScopeMetrics, 1)
			} else {
				rm.ScopeMetrics = rm.ScopeMetrics[:1]
			}
			rm.ScopeMetrics[0] = metricdata.ScopeMetrics{
				Scope: instrumentation.Scope{Name: "internal"},
			}
			return nil
		},
	}
	r.register(sp)

	// Hit collectAndExport branch
	_ = r.collectAndExport(t.Context())
	// Hit Shutdown branch
	_ = r.Shutdown(t.Context())
}

func TestCleanResourceMetrics(t *testing.T) {
	testCases := []struct {
		name   string
		mutate func(m *metricdata.ResourceMetrics)
	}{
		{
			name:   "unmodified slice",
			mutate: func(_ *metricdata.ResourceMetrics) {},
		},
		{
			name: "nil slice",
			mutate: func(m *metricdata.ResourceMetrics) {
				m.ScopeMetrics = nil
			},
		},
		{
			name: "reduced capacity",
			mutate: func(m *metricdata.ResourceMetrics) {
				m.ScopeMetrics = m.ScopeMetrics[:0:0]
			},
		},
		{
			name: "replaced slice with smaller capacity",
			mutate: func(m *metricdata.ResourceMetrics) {
				m.ScopeMetrics = make([]metricdata.ScopeMetrics, 0)
			},
		},
		{
			name: "replaced non-empty slice",
			mutate: func(m *metricdata.ResourceMetrics) {
				m.ScopeMetrics = []metricdata.ScopeMetrics{
					{Scope: instrumentation.Scope{Name: "replaced"}},
				}
			},
		},
		{
			name: "truncated slice",
			mutate: func(m *metricdata.ResourceMetrics) {
				if len(m.ScopeMetrics) > 0 {
					m.ScopeMetrics = m.ScopeMetrics[:0]
				}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			backing := make([]metricdata.ScopeMetrics, 3, 5)
			backing[0] = metricdata.ScopeMetrics{Scope: instrumentation.Scope{Name: "sdk-0"}}
			backing[1] = metricdata.ScopeMetrics{Scope: instrumentation.Scope{Name: "sdk-1"}}
			backing[2] = metricdata.ScopeMetrics{Scope: instrumentation.Scope{Name: "external-0"}}

			rm := &metricdata.ResourceMetrics{
				Resource:     resource.Default(),
				ScopeMetrics: backing,
			}
			sdkLen := 2
			collected := rm.ScopeMetrics

			// Simulate exporter mutation
			tc.mutate(rm)

			cleanResourceMetrics(rm, collected, sdkLen)

			assert.Nil(t, rm.Resource)
			assert.Empty(t, rm.ScopeMetrics)
			assert.Equal(t, 5, cap(rm.ScopeMetrics), "full underlying array capacity should be preserved")

			// Check that external producer entries were cleared
			assert.Equal(t, metricdata.ScopeMetrics{}, collected[2], "producer-owned entry was not cleared")

			// Check that SDK entries were left untouched for reuse by pipeline.produce
			assert.Equal(t, "sdk-0", collected[0].Scope.Name)
			assert.Equal(t, "sdk-1", collected[1].Scope.Name)
		})
	}
}

func TestPeriodicReader_ExporterMutatesSlice(t *testing.T) {
	testCases := []struct {
		name   string
		mutate func(m *metricdata.ResourceMetrics)
	}{
		{
			name: "nil slice",
			mutate: func(m *metricdata.ResourceMetrics) {
				m.ScopeMetrics = nil
			},
		},
		{
			name: "reduced capacity",
			mutate: func(m *metricdata.ResourceMetrics) {
				m.ScopeMetrics = m.ScopeMetrics[:0:0]
			},
		},
		{
			name: "replaced slice with smaller capacity",
			mutate: func(m *metricdata.ResourceMetrics) {
				m.ScopeMetrics = make([]metricdata.ScopeMetrics, 0)
			},
		},
		{
			name: "replaced non-empty slice",
			mutate: func(m *metricdata.ResourceMetrics) {
				m.ScopeMetrics = []metricdata.ScopeMetrics{
					{Scope: instrumentation.Scope{Name: "replaced"}},
				}
			},
		},
		{
			name: "truncated slice",
			mutate: func(m *metricdata.ResourceMetrics) {
				if len(m.ScopeMetrics) > 0 {
					m.ScopeMetrics = m.ScopeMetrics[:0]
				}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name+"/WithoutExternalProducers", func(t *testing.T) {
			exp := &fnExporter{
				exportFunc: func(_ context.Context, m *metricdata.ResourceMetrics) error {
					tc.mutate(m)
					return nil
				},
				shutdownFunc: func(context.Context) error { return nil },
			}

			r := NewPeriodicReader(exp)
			sp := testSDKProducer{
				produceFunc: func(_ context.Context, rm *metricdata.ResourceMetrics) error {
					if cap(rm.ScopeMetrics) == 0 {
						rm.ScopeMetrics = make([]metricdata.ScopeMetrics, 2)
					} else {
						rm.ScopeMetrics = rm.ScopeMetrics[:2]
					}
					rm.ScopeMetrics[0] = metricdata.ScopeMetrics{
						Scope: instrumentation.Scope{Name: "internal-0"},
					}
					rm.ScopeMetrics[1] = metricdata.ScopeMetrics{
						Scope: instrumentation.Scope{Name: "internal-1"},
					}
					return nil
				},
			}
			r.register(sp)

			require.NoError(t, r.collectAndExport(t.Context()))
			require.NoError(t, r.collectAndExport(t.Context()))
			require.NoError(t, r.Shutdown(t.Context()))
		})

		t.Run(tc.name+"/WithExternalProducers", func(t *testing.T) {
			exp := &fnExporter{
				exportFunc: func(_ context.Context, m *metricdata.ResourceMetrics) error {
					tc.mutate(m)
					return nil
				},
				shutdownFunc: func(context.Context) error { return nil },
			}

			externalData := []metricdata.ScopeMetrics{
				{
					Scope: instrumentation.Scope{Name: "external"},
				},
			}
			ep := testExternalProducer{
				produceFunc: func(_ context.Context) ([]metricdata.ScopeMetrics, error) {
					return externalData, nil
				},
			}

			r := NewPeriodicReader(exp, WithProducer(ep))
			sp := testSDKProducer{
				produceFunc: func(_ context.Context, rm *metricdata.ResourceMetrics) error {
					if cap(rm.ScopeMetrics) == 0 {
						rm.ScopeMetrics = make([]metricdata.ScopeMetrics, 1)
					} else {
						rm.ScopeMetrics = rm.ScopeMetrics[:1]
					}
					rm.ScopeMetrics[0] = metricdata.ScopeMetrics{
						Scope: instrumentation.Scope{Name: "internal"},
					}
					return nil
				},
			}
			r.register(sp)

			// Hit collectAndExport branch
			require.NoError(t, r.collectAndExport(t.Context()))
			require.NoError(t, r.collectAndExport(t.Context()))
			// Hit Shutdown branch
			require.NoError(t, r.Shutdown(t.Context()))
		})
	}
}

func TestNewPeriodicReaderInstRace(t *testing.T) {
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

	// Sentinel error we use to see if setup failed
	errInit := errors.New("instrumentation setup failed")

	var collects atomic.Int64
	var initHandled atomic.Bool
	firstCollect := make(chan struct{})
	var once sync.Once

	// Collect has been set up to return a registration error when it runs. We intentionally
	// trigger an initialization error, however. We expect that all registration errors (i.e.
	// all runs of collect) to appear after initialization was attempted.
	setErrorHandler(t, otel.ErrorHandlerFunc(func(err error) {
		switch {
		case errors.Is(err, ErrReaderNotRegistered):
			// Count number of collects and signal to our dummy meter provider to allow
			// initialization of the reader to continue
			collects.Add(1)
			once.Do(func() { close(firstCollect) })
		case errors.Is(err, errInit):
			initHandled.Store(true)
			// We expect initialization to occur before any collects
			if collects.Load() > 0 {
				t.Error("reader collected before instrumentation setup finished")
			}
		}
	}))

	setMeterProvider(t, &blockingErrMeterProvider{err: errInit, wait: func() {
		// Doing this pauses initialization for a while so we can let some collect iterations run
		select {
		case <-firstCollect:
		case <-time.After(20 * time.Millisecond):
		}
	}})

	r := NewPeriodicReader(new(fnExporter), WithInterval(time.Millisecond))
	require.NoError(t, r.Shutdown(t.Context()))
	assert.True(t, initHandled.Load(), "instrumentation setup error was not handled")
}

type blockingErrMeterProvider struct {
	metric.MeterProvider
	err  error
	wait func()
}

func (m *blockingErrMeterProvider) Meter(string, ...metric.MeterOption) metric.Meter {
	m.wait()
	return &errMeter{err: m.err}
}
