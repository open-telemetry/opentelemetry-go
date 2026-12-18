// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"weak"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	"github.com/go-logr/logr/testr"
	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/internal/global"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/noop"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/semconv/v1.45.0/otelconv"
)

const envVarResourceAttributes = "OTEL_RESOURCE_ATTRIBUTES"

type processor struct {
	Name string
	Err  error

	enabledFunc    func(context.Context, EnabledParameters) bool
	onEmitFunc     func(context.Context, *Record) error
	shutdownFunc   func(context.Context) error
	forceFlushFunc func(context.Context) error

	shutdownCalls   int
	forceFlushCalls int

	records []Record
}

func newProcessor(name string) *processor {
	return &processor{Name: name}
}

func (p *processor) Enabled(ctx context.Context, param EnabledParameters) bool {
	if p.enabledFunc != nil {
		return p.enabledFunc(ctx, param)
	}
	return true
}

func (p *processor) OnEmit(ctx context.Context, r *Record) error {
	if p.onEmitFunc != nil {
		return p.onEmitFunc(ctx, r)
	}
	if p.Err != nil {
		return p.Err
	}

	p.records = append(p.records, *r)
	return nil
}

func (p *processor) Shutdown(ctx context.Context) error {
	p.shutdownCalls++
	if p.shutdownFunc != nil {
		return p.shutdownFunc(ctx)
	}
	return p.Err
}

func (p *processor) ForceFlush(ctx context.Context) error {
	p.forceFlushCalls++
	if p.forceFlushFunc != nil {
		return p.forceFlushFunc(ctx)
	}
	return p.Err
}

type fltrProcessor struct {
	*processor

	enabled bool
	params  []EnabledParameters
}

type processorOperation int

const (
	processorEnabled processorOperation = iota
	processorOnEmit
	processorForceFlush
)

type processorBlock struct {
	started     chan struct{}
	release     chan struct{}
	finished    chan struct{}
	releaseOnce sync.Once
	calls       atomic.Int64
	overlap     bool
}

func newBlockingProcessor(operation processorOperation) (*processor, *processorBlock) {
	proc := newProcessor("first")
	block := &processorBlock{
		started:  make(chan struct{}),
		release:  make(chan struct{}),
		finished: make(chan struct{}),
	}
	wait := func() {
		if block.calls.Add(1) != 1 {
			return
		}
		close(block.started)
		<-block.release
		close(block.finished)
	}

	switch operation {
	case processorEnabled:
		proc.enabledFunc = func(context.Context, EnabledParameters) bool {
			wait()
			return false
		}
	case processorOnEmit:
		proc.onEmitFunc = func(context.Context, *Record) error {
			wait()
			return proc.Err
		}
	case processorForceFlush:
		proc.forceFlushFunc = func(context.Context) error {
			wait()
			return proc.Err
		}
	}
	proc.shutdownFunc = func(context.Context) error {
		select {
		case <-block.finished:
		default:
			block.overlap = true
		}
		return proc.Err
	}
	return proc, block
}

func (b *processorBlock) unblock() {
	b.releaseOnce.Do(func() { close(b.release) })
}

func shutdownWhileBlocked(
	t *testing.T,
	ctx context.Context,
	provider *LoggerProvider,
) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- provider.Shutdown(ctx) }()
	require.Eventually(t, provider.stopped.Load, time.Second, time.Millisecond)
	select {
	case err := <-done:
		require.NoError(t, err)
		t.Fatal("Shutdown returned while a processor operation was blocked")
	default:
	}
	return done
}

func newFltrProcessor(name string, enabled bool) *fltrProcessor {
	return &fltrProcessor{
		processor: newProcessor(name),
		enabled:   enabled,
	}
}

func (p *fltrProcessor) Enabled(_ context.Context, params EnabledParameters) bool {
	p.params = append(p.params, params)
	return p.enabled
}

func TestNewLoggerProviderConfiguration(t *testing.T) {
	t.Cleanup(func(orig otel.ErrorHandler) func() {
		otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
			t.Log(err)
		}))
		return func() { otel.SetErrorHandler(orig) }
	}(otel.GetErrorHandler()))

	res := resource.NewSchemaless(attribute.String("key", "value"))
	p0, p1 := newProcessor("0"), newProcessor("1")
	attrCntLim := 12
	attrValLenLim := 21
	attrValDepthLim := 5

	testcases := []struct {
		name    string
		envars  map[string]string
		options []LoggerProviderOption
		want    *LoggerProvider
	}{
		{
			name: "Defaults",
			want: &LoggerProvider{
				resource:                  resource.Default(),
				attributeCountLimit:       defaultAttrCntLim,
				attributeValueLengthLimit: defaultAttrValLenLim,
				attributeValueDepthLimit:  defaultAttrValDepthLim,
			},
		},
		{
			name: "Options",
			options: []LoggerProviderOption{
				WithResource(res),
				WithProcessor(p0),
				WithProcessor(p1),
				WithAttributeCountLimit(attrCntLim),
				WithAttributeValueLengthLimit(attrValLenLim),
				WithAttributeValueDepthLimit(attrValDepthLim),
				WithAllowKeyDuplication(),
			},
			want: &LoggerProvider{
				resource:                  res,
				processors:                []Processor{p0, p1},
				attributeCountLimit:       attrCntLim,
				attributeValueLengthLimit: attrValLenLim,
				attributeValueDepthLimit:  attrValDepthLim,
				allowDupKeys:              true,
			},
		},
		{
			name: "ZeroAttributeValueDepthLimitOption",
			options: []LoggerProviderOption{
				WithAttributeValueDepthLimit(0),
			},
			want: &LoggerProvider{
				resource:                  resource.Default(),
				attributeCountLimit:       defaultAttrCntLim,
				attributeValueLengthLimit: defaultAttrValLenLim,
				attributeValueDepthLimit:  defaultAttrValDepthLim,
			},
		},
		{
			name: "Environment",
			envars: map[string]string{
				envarAttrCntLim:    strconv.Itoa(attrCntLim),
				envarAttrValLenLim: strconv.Itoa(attrValLenLim),
				"OTEL_LOGRECORD_ATTRIBUTE_VALUE_DEPTH_LIMIT": "1",
			},
			want: &LoggerProvider{
				resource:                  resource.Default(),
				attributeCountLimit:       attrCntLim,
				attributeValueLengthLimit: attrValLenLim,
				attributeValueDepthLimit:  defaultAttrValDepthLim,
			},
		},
		{
			name: "InvalidEnvironment",
			envars: map[string]string{
				envarAttrCntLim:    "invalid attributeCountLimit",
				envarAttrValLenLim: "invalid attributeValueLengthLimit",
			},
			want: &LoggerProvider{
				resource:                  resource.Default(),
				attributeCountLimit:       defaultAttrCntLim,
				attributeValueLengthLimit: defaultAttrValLenLim,
				attributeValueDepthLimit:  defaultAttrValDepthLim,
			},
		},
		{
			name: "Precedence",
			envars: map[string]string{
				envarAttrCntLim:    strconv.Itoa(100),
				envarAttrValLenLim: strconv.Itoa(101),
			},
			options: []LoggerProviderOption{
				// These override the environment variables.
				WithAttributeCountLimit(attrCntLim),
				WithAttributeValueLengthLimit(attrValLenLim),
			},
			want: &LoggerProvider{
				resource:                  resource.Default(),
				attributeCountLimit:       attrCntLim,
				attributeValueLengthLimit: attrValLenLim,
				attributeValueDepthLimit:  defaultAttrValDepthLim,
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for key, value := range tc.envars {
				t.Setenv(key, value)
			}
			assert.Equal(t, tc.want, NewLoggerProvider(tc.options...))
		})
	}
}

func TestLoggerProviderNilProcessor(t *testing.T) {
	provider := NewLoggerProvider(WithProcessor(nil))
	assert.Empty(t, provider.processors)

	logger := provider.Logger("test")
	assert.False(t, logger.Enabled(t.Context(), log.EnabledParameters{}))
	logger.Emit(t.Context(), log.Record{})
	require.NoError(t, provider.ForceFlush(t.Context()))
	require.NoError(t, provider.Shutdown(t.Context()))
	assert.True(t, provider.stopped.Load())
}

func TestLoggerProviderNilProcessorPreservesProcessors(t *testing.T) {
	first, second := newProcessor("first"), newProcessor("second")
	provider := NewLoggerProvider(WithProcessor(first), WithProcessor(nil), WithProcessor(second))
	assert.Equal(t, []Processor{first, second}, provider.processors)

	logger := provider.Logger("test")
	assert.True(t, logger.Enabled(t.Context(), log.EnabledParameters{}))
	logger.Emit(t.Context(), log.Record{})
	assert.Len(t, first.records, 1)
	assert.Len(t, second.records, 1)
	require.NoError(t, provider.ForceFlush(t.Context()))
	require.NoError(t, provider.Shutdown(t.Context()))
	assert.Equal(t, 1, first.forceFlushCalls)
	assert.Equal(t, 1, second.forceFlushCalls)
	assert.Equal(t, 1, first.shutdownCalls)
	assert.Equal(t, 1, second.shutdownCalls)
}

func TestLoggerProviderAttributeValueDepthLimitFallback(t *testing.T) {
	assert.Equal(t, defaultAttrValDepthLim, new(LoggerProvider).attrValueDepthLimit())
	assert.Equal(t, 5, (&LoggerProvider{attributeValueDepthLimit: 5}).attrValueDepthLimit())
}

func collectRecordAttributes(r Record) []attribute.KeyValue {
	var attrs []attribute.KeyValue
	r.WalkAttributes(func(kv attribute.KeyValue) bool {
		attrs = append(attrs, kv)
		return true
	})
	return attrs
}

func TestLoggerProviderAttributeValueDepthLimit(t *testing.T) {
	p := newProcessor("processor")
	lp := NewLoggerProvider(
		WithProcessor(p),
		WithAttributeValueDepthLimit(2),
		WithResource(resource.NewSchemaless(logDepthLimitInputAttr("resource"))),
	)
	l := lp.Logger("scope", log.WithInstrumentationAttributes(logDepthLimitInputAttr("scope")))

	var in log.Record
	in.SetBody(logDepthLimitInputAttr("body").Value)
	in.AddAttributes(logDepthLimitInputAttr("attr"))
	l.Emit(t.Context(), in)

	require.Len(t, p.records, 1)
	got := p.records[0]
	assert.Equal(t, []attribute.KeyValue{logDepthLimitInputAttr("resource")}, got.Resource().Attributes())
	assert.Equal(t, attribute.NewSet(logDepthLimitWantAttr("scope")), got.InstrumentationScope().Attributes)
	assert.Equal(t, []attribute.KeyValue{logDepthLimitWantAttr("attr")}, collectRecordAttributes(got))
	assert.True(t, valueEqual(logDepthLimitInputAttr("body").Value, got.Body()))
	assert.Zero(t, got.DroppedAttributes())
}

func TestLoggerProviderAttributeValueDepthLimitOptionPrecedence(t *testing.T) {
	assert.Equal(t, 3, newProviderConfig([]LoggerProviderOption{
		WithAttributeValueDepthLimit(7),
		WithAttributeValueDepthLimit(3),
	}).attrValDepthLim.Value)
}

func mergeResource(t *testing.T, r1, r2 *resource.Resource) *resource.Resource {
	r, err := resource.Merge(r1, r2)
	assert.NoError(t, err)
	return r
}

func TestWithResource(t *testing.T) {
	t.Setenv(envVarResourceAttributes, "key=value,rk5=7")

	cases := []struct {
		name    string
		options []LoggerProviderOption
		want    *resource.Resource
		msg     string
	}{
		{
			name:    "explicitly empty resource",
			options: []LoggerProviderOption{WithResource(resource.Empty())},
			want:    resource.Environment(),
		},
		{
			name:    "uses default if no resource option",
			options: []LoggerProviderOption{},
			want:    resource.Default(),
		},
		{
			name: "explicit resource",
			options: []LoggerProviderOption{
				WithResource(resource.NewSchemaless(attribute.String("rk1", "rv1"), attribute.Int64("rk2", 5))),
			},
			want: mergeResource(
				t,
				resource.Environment(),
				resource.NewSchemaless(attribute.String("rk1", "rv1"), attribute.Int64("rk2", 5)),
			),
		},
		{
			name: "last resource wins",
			options: []LoggerProviderOption{
				WithResource(resource.NewSchemaless(attribute.String("rk1", "vk1"), attribute.Int64("rk2", 5))),
				WithResource(resource.NewSchemaless(attribute.String("rk3", "rv3"), attribute.Int64("rk4", 10))),
			},
			want: mergeResource(
				t,
				resource.Environment(),
				resource.NewSchemaless(attribute.String("rk3", "rv3"), attribute.Int64("rk4", 10)),
			),
		},
		{
			name: "overlapping attributes with environment resource",
			options: []LoggerProviderOption{
				WithResource(resource.NewSchemaless(attribute.String("rk1", "rv1"), attribute.Int64("rk5", 10))),
			},
			want: mergeResource(
				t,
				resource.Environment(),
				resource.NewSchemaless(attribute.String("rk1", "rv1"), attribute.Int64("rk5", 10)),
			),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := newProviderConfig(tc.options).resource
			if diff := cmp.Diff(got, tc.want); diff != "" {
				t.Errorf("WithResource:\n  -got +want %s", diff)
			}
		})
	}
}

func TestMapDeduplication(t *testing.T) {
	dup := attribute.Map(
		"map",
		attribute.String("key", "first"),
		attribute.String("key", "second"),
	)
	dedup := attribute.Map("map", attribute.String("key", "second"))

	res := resource.NewSchemaless(dup)

	t.Run("Resource", func(t *testing.T) {
		got := newProviderConfig([]LoggerProviderOption{WithResource(res)}).resource
		assert.Equal(t, []attribute.KeyValue{dedup}, got.Attributes())
	})

	t.Run("ResourceAlwaysDeduplicates", func(t *testing.T) {
		got := newProviderConfig([]LoggerProviderOption{
			WithResource(res),
			WithAllowKeyDuplication(),
		}).resource
		assert.Equal(t, []attribute.KeyValue{dedup}, got.Attributes())
	})

	t.Run("Scope", func(t *testing.T) {
		p := newProcessor("processor")
		lp := NewLoggerProvider(WithProcessor(p))
		l := lp.Logger("scope", log.WithInstrumentationAttributes(dup))

		l.Emit(t.Context(), log.Record{})

		require.Len(t, p.records, 1)
		assert.Equal(t, attribute.NewSet(dedup), p.records[0].InstrumentationScope().Attributes)
	})

	t.Run("ScopeWithAllowKeyDuplication", func(t *testing.T) {
		input := attribute.Map(
			"map",
			attribute.Slice(
				"nested",
				attribute.MapValue(
					attribute.String("dup", "first"),
					attribute.String("dup", "second"),
				),
			),
			attribute.Map(
				"over",
				attribute.Map(
					"middle",
					attribute.Map("deep", attribute.String("leaf", "value")),
				),
			),
		)
		want := attribute.Map(
			"map",
			attribute.Slice(
				"nested",
				attribute.MapValue(
					attribute.String("dup", "first"),
					attribute.String("dup", "second"),
				),
			),
			attribute.Map(
				"over",
				attribute.Map("middle", attribute.KeyValue{Key: "deep"}),
			),
		)
		p := newProcessor("processor")
		lp := NewLoggerProvider(
			WithProcessor(p),
			WithAllowKeyDuplication(),
			WithAttributeValueDepthLimit(3),
		)
		l := lp.Logger("scope", log.WithInstrumentationAttributes(input))

		l.Emit(t.Context(), log.Record{})

		require.Len(t, p.records, 1)
		assert.Equal(t, attribute.NewSet(want), p.records[0].InstrumentationScope().Attributes)
	})
}

func TestLoggerProviderInvalidInstrumentationAttributes(t *testing.T) {
	invalid := attribute.String("", "invalid")
	upper := attribute.String("Key", "upper")
	lower := attribute.String("key", "lower")
	attrs := []attribute.KeyValue{invalid, upper, lower}
	want := attribute.NewSet(upper, lower)

	options := []struct {
		name string
		new  func(...attribute.KeyValue) log.LoggerOption
	}{
		{
			name: "Attributes",
			new:  log.WithInstrumentationAttributes,
		},
		{
			name: "AttributeSet",
			new: func(attrs ...attribute.KeyValue) log.LoggerOption {
				return log.WithInstrumentationAttributeSet(attribute.NewSet(attrs...))
			},
		},
	}

	for _, option := range options {
		for _, allowDup := range []bool{false, true} {
			name := option.name + "/AllowDuplicates=" + strconv.FormatBool(allowDup)
			t.Run(name, func(t *testing.T) {
				orig := logInvalidAttribute
				t.Cleanup(func() { logInvalidAttribute = orig })
				var diagnosticCalls int
				logInvalidAttribute = sync.OnceFunc(func() { diagnosticCalls++ })

				validProvider := NewLoggerProvider()
				_ = validProvider.Logger("valid", option.new(upper, lower))
				assert.Zero(t, diagnosticCalls)

				processor := newProcessor("processor")
				providerOpts := []LoggerProviderOption{WithProcessor(processor)}
				if allowDup {
					providerOpts = append(providerOpts, WithAllowKeyDuplication())
				}
				provider := NewLoggerProvider(providerOpts...)
				logger := provider.Logger("scope", option.new(attrs...))
				logger.Emit(t.Context(), log.Record{})

				require.Len(t, processor.records, 1)
				assert.Equal(t, want, processor.records[0].InstrumentationScope().Attributes)
				assert.Equal(t, 1, diagnosticCalls)
			})
		}
	}
}

func TestLoggerProviderConcurrentSafe(t *testing.T) {
	const goRoutineN = 10

	var wg sync.WaitGroup
	wg.Add(goRoutineN)

	p := NewLoggerProvider(WithProcessor(newProcessor("0")))
	const name = "testLogger"
	ctx := t.Context()
	for range goRoutineN {
		go func() {
			defer wg.Done()

			_ = p.Logger(name)
			_ = p.Shutdown(ctx)
			_ = p.ForceFlush(ctx)
		}()
	}

	wg.Wait()
}

type logSink struct {
	logr.LogSink

	level         int
	msg           string
	keysAndValues []any
}

func (*logSink) Enabled(int) bool { return true }

func (l *logSink) Info(level int, msg string, keysAndValues ...any) {
	l.level, l.msg, l.keysAndValues = level, msg, keysAndValues
	l.LogSink.Info(level, msg, keysAndValues...)
}

func TestLoggerProviderLogger(t *testing.T) {
	t.Run("InvalidName", func(t *testing.T) {
		l := &logSink{LogSink: testr.New(t).GetSink()}
		t.Cleanup(func(orig logr.Logger) func() {
			global.SetLogger(logr.New(l))
			return func() { global.SetLogger(orig) }
		}(global.GetLogger()))

		_ = NewLoggerProvider().Logger("")
		assert.Equal(t, 1, l.level, "logged level")
		assert.Equal(t, "Invalid Logger name.", l.msg, "logged message")
		require.Len(t, l.keysAndValues, 2, "logged key values")
		assert.Empty(t, l.keysAndValues[1], "logged name")
	})

	t.Run("Stopped", func(t *testing.T) {
		ctx := t.Context()
		p := NewLoggerProvider()
		_ = p.Shutdown(ctx)
		l := p.Logger("testing")

		assert.NotNil(t, l)
		assert.IsType(t, noop.Logger{}, l)
	})

	t.Run("ZeroValueProvider", func(t *testing.T) {
		var p LoggerProvider
		l := p.Logger("scope")
		require.NotNil(t, l)
		require.Same(t, l, p.Logger("scope"))
	})

	t.Run("SameLoggers", func(t *testing.T) {
		p := NewLoggerProvider()

		l0, l1, l2 := p.Logger(
			"l0",
		), p.Logger(
			"l1",
		), p.Logger(
			"l0",
			log.WithInstrumentationAttributes(attribute.String("foo", "bar")),
		)
		assert.NotSame(t, l0, l1)
		assert.NotSame(t, l0, l2)
		assert.NotSame(t, l1, l2)

		l3, l4, l5 := p.Logger(
			"l0",
		), p.Logger(
			"l1",
		), p.Logger(
			"l0",
			log.WithInstrumentationAttributes(attribute.String("foo", "bar")),
		)
		assert.Same(t, l0, l3)
		assert.Same(t, l1, l4)
		assert.Same(t, l2, l5)
	})
}

func TestLoggerProviderReleasesLoggers(t *testing.T) {
	proc := newProcessor("test")
	p := NewLoggerProvider(WithProcessor(proc))
	live := p.Logger("scope")
	const batchSize = 128

	for batch := range 3 {
		var discarded [batchSize]struct {
			scope instrumentation.Scope
			ptr   weak.Pointer[logger]
		}
		for i := range discarded {
			opt := log.WithInstrumentationAttributes(attribute.Int("instance", batch*batchSize+i))
			l := p.Logger("scope", opt).(*logger)
			discarded[i].scope = l.instrumentationScope
			discarded[i].ptr = weak.Make(l)
		}

		// Weak pointers may take more than one GC cycle to clear. Bound the
		// number of cycles so a retained logger fails the test.
		cleared := 0
		for range 5 {
			runtime.GC()
			for cleared < batchSize && discarded[cleared].ptr.Value() == nil {
				cleared++
			}
			if cleared == batchSize {
				break
			}
		}
		require.Equal(t, batchSize, cleared, "discarded logger %d in batch %d is still reachable", cleared, batch)

		for i := range p.loggerCacheMissesUntilSweep {
			p.Logger(fmt.Sprintf("sweep-%d-%d", batch, i))
		}
		for _, entry := range discarded {
			require.NotContains(t, p.loggers, entry.scope)
		}

		require.Same(t, live, p.Logger("scope"))
	}

	require.True(t, live.Enabled(t.Context(), log.EnabledParameters{}))
	live.Emit(t.Context(), log.Record{})
	require.Len(t, proc.records, 1)
	require.Equal(t, "scope", proc.records[0].InstrumentationScope().Name)
}

func TestLoggerProviderMeterHandoffAfterGC(t *testing.T) {
	const childEnv = "OTEL_GO_TEST_LOGGER_METER_HANDOFF"
	if os.Getenv(childEnv) != "1" {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLoggerProviderMeterHandoffAfterGC$")
		cmd.Env = append(os.Environ(), childEnv+"=1")
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, string(output))
		return
	}

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	p := NewLoggerProvider()
	discarded := weak.Make(p.Logger("diagnostics").(*logger))
	for range 5 {
		runtime.GC()
		if discarded.Value() == nil {
			break
		}
	}
	require.Nil(t, discarded.Value(), "diagnostics logger is still reachable")

	var called bool
	global.SetLogger(funcr.New(func(_, msg string) {
		if strings.Contains(msg, "Meter created") {
			called = true
			p.Logger("diagnostics")
		}
	}, funcr.Options{Verbosity: 4}))
	otel.SetMeterProvider(sdkmetric.NewMeterProvider())
	require.True(t, called, "meter handoff did not invoke the logger")
}

func TestLoggerProviderInitialRegistrationDiagnosticReentrancy(t *testing.T) {
	const childEnv = "OTEL_GO_TEST_LOGGER_INITIAL_REGISTRATION"
	if os.Getenv(childEnv) != "1" {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(
			ctx,
			os.Args[0],
			"-test.run=^TestLoggerProviderInitialRegistrationDiagnosticReentrancy$",
		)
		cmd.Env = append(os.Environ(), childEnv+"=1")
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, string(output))
		return
	}

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "false")
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

	proc := newProcessor("processor")
	p := NewLoggerProvider(WithProcessor(proc))
	var diagnostics log.Logger
	var calls int
	global.SetLogger(funcr.New(func(_, msg string) {
		if strings.Contains(msg, "Meter created") {
			calls++
			if calls == 1 {
				diagnostics = p.Logger("diagnostics")
				diagnostics.Emit(t.Context(), log.Record{})
				require.Len(t, proc.records, 1)
			}
		}
	}, funcr.Options{Verbosity: 4}))

	p.Logger("first")
	require.Equal(t, 1, calls)
	require.NotNil(t, diagnostics)
	require.Equal(t, "diagnostics", proc.records[0].InstrumentationScope().Name)
	require.Zero(t, collectLogCreatedCount(t, reader))

	diagnostics.Emit(t.Context(), log.Record{})
	require.Len(t, proc.records, 2)
	require.Equal(t, int64(1), collectLogCreatedCount(t, reader))
}

func TestLoggerProviderConstructionDoesNotCreateMeter(t *testing.T) {
	const childEnv = "OTEL_GO_TEST_LOGGER_CONSTRUCTION_METER"
	if mode := os.Getenv(childEnv); mode != "" {
		t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
		if mode == "handoff" {
			otel.GetMeterProvider().Meter("boot")
		} else {
			otel.SetMeterProvider(sdkmetric.NewMeterProvider())
		}

		var called int
		global.SetLogger(funcr.New(func(_, msg string) {
			if strings.Contains(msg, "Meter created") {
				called++
				if called < 4 {
					_ = NewLoggerProvider()
				}
			}
		}, funcr.Options{Verbosity: 4}))
		if mode == "handoff" {
			otel.SetMeterProvider(sdkmetric.NewMeterProvider())
			require.Equal(t, 1, called, "handoff callback should not create another meter")
		} else {
			_ = NewLoggerProvider()
			require.Zero(t, called, "provider construction should not create a meter")
		}
		return
	}

	for _, mode := range []string{"handoff", "installed"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLoggerProviderConstructionDoesNotCreateMeter$")
			cmd.Env = append(os.Environ(), childEnv+"="+mode)
			output, err := cmd.CombinedOutput()
			require.NoError(t, err, string(output))
		})
	}
}

func TestLoggerProviderObservabilityFlagAtFirstLogger(t *testing.T) {
	original := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(original) })
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "false")
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))

	disabled := NewLoggerProvider()
	disabled.Logger("before").Emit(t.Context(), log.Record{})
	pending := NewLoggerProvider()
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	disabled.Logger("still-disabled").Emit(t.Context(), log.Record{})
	pending.Logger("enabled").Emit(t.Context(), log.Record{})
	new(LoggerProvider).Logger("zero").Emit(t.Context(), log.Record{})

	require.Equal(t, int64(2), collectLogCreatedCount(t, reader))
}

func TestLoggerProviderObservabilityMeterBinding(t *testing.T) {
	original := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(original) })
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "false")
	firstReader := sdkmetric.NewManualReader()
	secondReader := sdkmetric.NewManualReader()
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(firstReader)))
	p := NewLoggerProvider()
	p.Logger("first")

	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(secondReader)))
	p.Logger("second").Emit(t.Context(), log.Record{})

	require.Equal(t, int64(1), collectLogCreatedCount(t, firstReader))
	require.Zero(t, collectLogCreatedCount(t, secondReader))
}

func TestLoggerProviderObservabilityRetriesRegistration(t *testing.T) {
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "false")
	original := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(original) })
	invalidView := sdkmetric.NewView(
		sdkmetric.Instrument{Name: (otelconv.SDKLogCreated{}).Name()},
		sdkmetric.Stream{Aggregation: sdkmetric.AggregationLastValue{}},
	)
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewManualReader()),
		sdkmetric.WithView(invalidView),
	))

	originalHandler := otel.GetErrorHandler()
	t.Cleanup(func() { otel.SetErrorHandler(originalHandler) })
	var registrationErrors []error
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		registrationErrors = append(registrationErrors, err)
	}))

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	p := NewLoggerProvider()
	l := p.Logger("scope")
	require.Len(t, registrationErrors, 1)
	require.ErrorContains(t, registrationErrors[0], "failed to create log created metric")

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "false") // The initial opt-in still applies.
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	require.Same(t, l, p.Logger("scope"), "retry registration even on a cache hit")
	l.Emit(t.Context(), log.Record{})

	require.Equal(t, int64(1), collectLogCreatedCount(t, reader))
	require.Len(t, registrationErrors, 1)
}

func TestLoggerProviderObservabilityRetryConcurrentSafe(t *testing.T) {
	t.Setenv("OTEL_GO_X_OBSERVABILITY", "false")
	reader := sdkmetric.NewManualReader()
	releaseRetry := make(chan struct{})
	mp := &retryMeterProvider{
		MeterProvider: sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)),
		retryStarted:  make(chan struct{}),
		releaseRetry:  releaseRetry,
	}
	original, originalHandler := otel.GetMeterProvider(), otel.GetErrorHandler()
	t.Cleanup(func() {
		otel.SetMeterProvider(original)
		otel.SetErrorHandler(originalHandler)
	})
	otel.SetMeterProvider(mp.MeterProvider)
	otel.SetMeterProvider(mp)
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(error) {}))

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	p := NewLoggerProvider()
	before := p.Logger("before")

	ctx := t.Context()
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	await := func(ch <-chan struct{}, failure string) {
		t.Helper()
		select {
		case <-ch:
		case <-deadline.Done():
			t.Fatal(failure)
		}
	}

	var workers sync.WaitGroup
	release := sync.OnceFunc(func() { close(releaseRetry) })
	defer func() {
		release()
		workers.Wait()
	}()
	workers.Go(func() { p.Logger("retry") })
	await(mp.retryStarted, "counter registration retry did not start")

	var during log.Logger
	callsReturned := make(chan struct{})
	workers.Go(func() {
		during = p.Logger("during")
		before.Emit(ctx, log.Record{})
		close(callsReturned)

		// The same signal releases registration, leaving this read unordered
		// with counter publication under the race detector.
		<-releaseRetry
		before.Emit(ctx, log.Record{})
	})
	await(callsReturned, "Logger or Emit blocked during counter registration retry")
	require.Equal(t, int64(2), mp.attempts.Load(), "a concurrent call started another registration")
	require.Zero(t, collectLogCreatedCount(t, reader))
	release()
	workers.Wait()

	count := collectLogCreatedCount(t, reader)
	before.Emit(ctx, log.Record{})
	during.Emit(ctx, log.Record{})
	require.Equal(t, count+2, collectLogCreatedCount(t, reader))
}

type retryMeterProvider struct {
	metric.MeterProvider
	attempts     atomic.Int64
	retryStarted chan struct{}
	releaseRetry <-chan struct{}
}

func (p *retryMeterProvider) Meter(name string, opts ...metric.MeterOption) metric.Meter {
	switch p.attempts.Add(1) {
	case 1:
		return &errMeter{err: assert.AnError}
	case 2:
		close(p.retryStarted)
		<-p.releaseRetry
	}
	return p.MeterProvider.Meter(name, opts...)
}

func collectLogCreatedCount(t *testing.T, reader *sdkmetric.ManualReader) int64 {
	t.Helper()
	var data metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &data))
	var count int64
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name == (otelconv.SDKLogCreated{}).Name() {
				for _, point := range m.Data.(metricdata.Sum[int64]).DataPoints {
					count += point.Value
				}
			}
		}
	}
	return count
}

func TestLoggerProviderSweepRebuildsBelowQuarterOccupancy(t *testing.T) {
	const peak = 64
	p := NewLoggerProvider()
	p.loggersMu.Lock()
	defer p.loggersMu.Unlock()

	live := newLogger(p, instrumentation.Scope{Name: "live"})
	ptr := weak.Make(live)
	original := make(map[instrumentation.Scope]weak.Pointer[logger], peak)
	var scopes [peak]instrumentation.Scope
	for i := range scopes {
		scopes[i].Name = strconv.Itoa(i)
		original[scopes[i]] = ptr
	}
	p.loggers = original

	// Changes made through the original map reach the cache until it rebuilds.
	previous := peak
	for _, remaining := range []int{peak - 1, peak / 4, peak/4 - 1} {
		for _, scope := range scopes[remaining:previous] {
			original[scope] = weak.Pointer[logger]{}
		}
		p.sweepLoggers()
		require.Len(t, p.loggers, remaining, "cache size after sweeping")
		previous = remaining
	}
	delete(original, scopes[0])
	require.Same(t, live, p.loggers[scopes[0]].Value())

	// The rebuilt cache starts with a new peak size.
	rebuilt := p.loggers
	p.sweepLoggers()
	delete(rebuilt, scopes[0])
	require.NotContains(t, p.loggers, scopes[0])
	runtime.KeepAlive(live)
}

func TestLoggerProviderShutdown(t *testing.T) {
	t.Run("Once", func(t *testing.T) {
		proc := newProcessor("")
		p := NewLoggerProvider(WithProcessor(proc))

		ctx := t.Context()
		require.NoError(t, p.Shutdown(ctx))
		require.Equal(t, 1, proc.shutdownCalls, "processor Shutdown not called")

		require.NoError(t, p.Shutdown(ctx))
		assert.Equal(t, 1, proc.shutdownCalls, "processor Shutdown called multiple times")
	})

	t.Run("Error", func(t *testing.T) {
		proc := newProcessor("")
		proc.Err = assert.AnError
		p := NewLoggerProvider(WithProcessor(proc))

		ctx := t.Context()
		assert.ErrorIs(t, p.Shutdown(ctx), assert.AnError, "processor error not returned")
	})

	t.Run("Canceled", func(t *testing.T) {
		proc := newProcessor("")
		provider := NewLoggerProvider(WithProcessor(proc))
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		assert.ErrorIs(t, provider.Shutdown(ctx), context.Canceled)
		assert.Zero(t, proc.shutdownCalls)
	})

	t.Run("CanceledWhileProcessorOperationActive", func(t *testing.T) {
		proc, block := newBlockingProcessor(processorForceFlush)
		t.Cleanup(block.unblock)
		provider := NewLoggerProvider(WithProcessor(proc))

		flushDone := make(chan error, 1)
		go func() { flushDone <- provider.ForceFlush(t.Context()) }()
		<-block.started

		ctx, cancel := context.WithCancel(t.Context())
		shutdownDone := shutdownWhileBlocked(t, ctx, provider)
		cancel()

		select {
		case err := <-shutdownDone:
			assert.ErrorIs(t, err, context.Canceled)
		case <-time.After(time.Second):
			t.Fatal("Shutdown did not honor context cancellation while waiting")
		}
		assert.Zero(t, proc.shutdownCalls, "processor Shutdown called before active operation completed")

		block.unblock()
		require.NoError(t, <-flushDone)
	})
}

func TestLoggerProviderForceFlush(t *testing.T) {
	t.Run("Stopped", func(t *testing.T) {
		proc := newProcessor("")
		p := NewLoggerProvider(WithProcessor(proc))

		ctx := t.Context()
		require.NoError(t, p.ForceFlush(ctx))
		require.Equal(t, 1, proc.forceFlushCalls, "processor ForceFlush not called")

		require.NoError(t, p.Shutdown(ctx))

		require.NoError(t, p.ForceFlush(ctx))
		assert.Equal(t, 1, proc.forceFlushCalls, "processor ForceFlush called after Shutdown")
	})

	t.Run("Multi", func(t *testing.T) {
		proc := newProcessor("")
		p := NewLoggerProvider(WithProcessor(proc))

		ctx := t.Context()
		require.NoError(t, p.ForceFlush(ctx))
		require.Equal(t, 1, proc.forceFlushCalls, "processor ForceFlush not called")

		require.NoError(t, p.ForceFlush(ctx))
		assert.Equal(t, 2, proc.forceFlushCalls, "processor ForceFlush not called multiple times")
	})

	t.Run("Error", func(t *testing.T) {
		proc := newProcessor("")
		proc.Err = assert.AnError
		p := NewLoggerProvider(WithProcessor(proc))

		ctx := t.Context()
		assert.ErrorIs(t, p.ForceFlush(ctx), assert.AnError, "processor error not returned")
	})
}

func TestLoggerProviderShutdownConcurrentSafe(t *testing.T) {
	testCases := []struct {
		name      string
		operation processorOperation
	}{
		{name: "Enabled", operation: processorEnabled},
		{name: "Emit", operation: processorOnEmit},
		{name: "ForceFlush", operation: processorForceFlush},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			first, block := newBlockingProcessor(tc.operation)
			t.Cleanup(block.unblock)
			second := newProcessor("second")
			var secondEnabled atomic.Bool
			second.enabledFunc = func(context.Context, EnabledParameters) bool {
				secondEnabled.Store(true)
				return true
			}
			provider := NewLoggerProvider(
				WithProcessor(first),
				WithProcessor(second),
			)
			logger := provider.Logger("logger")
			ctx := t.Context()

			var (
				enabled bool
				err     error
			)
			operationDone := make(chan struct{})
			go func() {
				defer close(operationDone)
				switch tc.operation {
				case processorEnabled:
					enabled = logger.Enabled(ctx, log.EnabledParameters{})
				case processorOnEmit:
					logger.Emit(ctx, log.Record{})
				case processorForceFlush:
					err = provider.ForceFlush(ctx)
				}
			}()

			<-block.started
			shutdownDone := shutdownWhileBlocked(t, ctx, provider)
			switch tc.operation {
			case processorEnabled:
				assert.False(t, logger.Enabled(ctx, log.EnabledParameters{}))
			case processorOnEmit:
				logger.Emit(ctx, log.Record{})
			case processorForceFlush:
				require.NoError(t, provider.ForceFlush(ctx))
			}
			assert.Equal(t, int64(1), block.calls.Load(), tc.name+" admitted after shutdown started")

			block.unblock()
			<-operationDone
			require.NoError(t, err)
			if tc.operation == processorEnabled {
				assert.True(t, enabled)
			}
			require.NoError(t, <-shutdownDone)

			assert.False(t, block.overlap)
			assert.Equal(t, 1, first.shutdownCalls)
			assert.Equal(t, 1, second.shutdownCalls)
			switch tc.operation {
			case processorEnabled:
				assert.True(t, secondEnabled.Load(), "admitted Enabled did not complete")
			case processorOnEmit:
				assert.Len(t, second.records, 1, "admitted Emit did not complete")
			case processorForceFlush:
				assert.Equal(t, 1, second.forceFlushCalls, "admitted ForceFlush did not complete")
			}
		})
	}
}

func BenchmarkLoggerProviderLogger(b *testing.B) {
	const batchSize = 4096
	var names [batchSize]string
	for i := range names {
		names[i] = fmt.Sprintf("%d logger", i)
	}

	p := NewLoggerProvider()
	var loggers [batchSize]log.Logger
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		// Bound cache growth while measuring one Logger call per iteration.
		if i == batchSize {
			runtime.KeepAlive(&loggers)
			clear(loggers[:])
			p = NewLoggerProvider()
			i = 0
		}
		loggers[i] = p.Logger(names[i])
		i++
	}
	runtime.KeepAlive(&loggers)
}

func BenchmarkLoggerProviderCachedLogger(b *testing.B) {
	p := NewLoggerProvider()
	l := p.Logger("scope")

	b.ReportAllocs()
	for b.Loop() {
		p.Logger("scope")
	}
	runtime.KeepAlive(l)
}

type testExperimentalOption struct {
	LoggerProviderOption
}

func (testExperimentalOption) Experimental() {}

func TestExperimentalOptionSafe(t *testing.T) {
	var opt testExperimentalOption

	assert.NotPanics(t, func() { _ = NewLoggerProvider(opt) })
}
