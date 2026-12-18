// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/sdk"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/metric/metricdata/metricdatatest"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/otelconv"
	"go.opentelemetry.io/otel/trace"
)

func TestLoggerEmit(t *testing.T) {
	nowDate := time.Date(2010, time.January, 1, 0, 0, 0, 0, time.UTC)

	nowSwap := now
	t.Cleanup(func() {
		now = nowSwap
	})
	now = func() time.Time {
		return nowDate
	}

	p0, p1, p2WithError := newProcessor("0"), newProcessor("1"), newProcessor("2")
	p2WithError.Err = errors.New("error")

	r := log.Record{}
	r.SetEventName("testing.name")
	r.SetTimestamp(time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC))
	r.SetBody(attribute.StringValue("testing body value"))
	r.SetSeverity(log.SeverityInfo)
	r.SetSeverityText("testing text")
	r.AddAttributes(
		attribute.String("k1", "str"),
		attribute.Float64("k2", 1.0),
	)
	r.SetObservedTimestamp(time.Date(2001, time.January, 1, 0, 0, 0, 0, time.UTC))

	rWithNoObservedTimestamp := r
	rWithNoObservedTimestamp.SetObservedTimestamp(time.Time{})

	rWithAllowKeyDuplication := r
	rWithAllowKeyDuplication.AddAttributes(
		attribute.String("k1", "str1"),
	)
	rWithAllowKeyDuplication.SetBody(attribute.MapValue(
		attribute.Int64("1", 2),
		attribute.Int64("1", 3),
	))

	rWithDuplicatesInBody := r
	rWithDuplicatesInBody.SetBody(attribute.MapValue(
		attribute.Int64("1", 2),
		attribute.Int64("1", 3),
	))

	rWithErr := r
	rWithErr.SetErr(errors.New("boom"))

	attrLimitResource := resource.NewSchemaless(attribute.String("key", "value"))
	attrLimitScope := instrumentation.Scope{Name: "scope"}

	contextWithSpanContext := trace.ContextWithSpanContext(
		t.Context(),
		trace.NewSpanContext(trace.SpanContextConfig{
			TraceID:    trace.TraceID{0o1},
			SpanID:     trace.SpanID{0o2},
			TraceFlags: 0x1,
		}),
	)

	testCases := []struct {
		name            string
		loggerFn        func(*testing.T) *logger
		ctx             context.Context
		record          log.Record
		expectedRecords []Record
	}{
		{
			name: "NoProcessors",
			loggerFn: func(*testing.T) *logger {
				return newLogger(NewLoggerProvider(), instrumentation.Scope{})
			},
			ctx:    t.Context(),
			record: r,
		},
		{
			name: "WithProcessors",
			loggerFn: func(*testing.T) *logger {
				return newLogger(NewLoggerProvider(
					WithProcessor(p0),
					WithProcessor(p1),
					WithAttributeValueLengthLimit(3),
					WithAttributeCountLimit(2),
					WithResource(resource.NewSchemaless(attribute.String("key", "value"))),
				), instrumentation.Scope{Name: "scope"})
			},
			ctx:    t.Context(),
			record: r,
			expectedRecords: []Record{
				{
					eventName:                 r.EventName(),
					timestamp:                 r.Timestamp(),
					body:                      r.Body(),
					severity:                  r.Severity(),
					severityText:              r.SeverityText(),
					observedTimestamp:         r.ObservedTimestamp(),
					resource:                  resource.NewSchemaless(attribute.String("key", "value")),
					attributeValueLengthLimit: 3,
					attributeValueDepthLimit:  defaultAttrValDepthLim,
					attributeCountLimit:       2,
					scope:                     &instrumentation.Scope{Name: "scope"},
					front: [attributesInlineCount]attribute.KeyValue{
						attribute.String("k1", "str"),
						attribute.Float64("k2", 1.0),
					},
					nFront: 2,
				},
			},
		},
		{
			name: "ZeroAttributeCountLimitOption",
			loggerFn: func(*testing.T) *logger {
				return newLogger(NewLoggerProvider(
					WithProcessor(p0),
					WithProcessor(p1),
					WithAttributeValueLengthLimit(defaultAttrValLenLim),
					WithAttributeCountLimit(0),
					WithResource(attrLimitResource),
				), attrLimitScope)
			},
			ctx:    t.Context(),
			record: rWithErr,
			expectedRecords: []Record{
				{
					eventName:                 rWithErr.EventName(),
					timestamp:                 rWithErr.Timestamp(),
					body:                      rWithErr.Body(),
					severity:                  rWithErr.Severity(),
					severityText:              rWithErr.SeverityText(),
					observedTimestamp:         rWithErr.ObservedTimestamp(),
					resource:                  attrLimitResource,
					attributeValueLengthLimit: defaultAttrValLenLim,
					attributeValueDepthLimit:  defaultAttrValDepthLim,
					attributeCountLimit:       0,
					scope:                     &attrLimitScope,
					dropped:                   4,
				},
			},
		},
		{
			name: "ZeroAttributeCountLimitEnvironment",
			loggerFn: func(t *testing.T) *logger {
				t.Setenv(envarAttrCntLim, "0")
				return newLogger(NewLoggerProvider(
					WithProcessor(p0),
					WithProcessor(p1),
					WithAttributeValueLengthLimit(defaultAttrValLenLim),
					WithResource(attrLimitResource),
				), attrLimitScope)
			},
			ctx:    t.Context(),
			record: rWithErr,
			expectedRecords: []Record{
				{
					eventName:                 rWithErr.EventName(),
					timestamp:                 rWithErr.Timestamp(),
					body:                      rWithErr.Body(),
					severity:                  rWithErr.Severity(),
					severityText:              rWithErr.SeverityText(),
					observedTimestamp:         rWithErr.ObservedTimestamp(),
					resource:                  attrLimitResource,
					attributeValueLengthLimit: defaultAttrValLenLim,
					attributeValueDepthLimit:  defaultAttrValDepthLim,
					attributeCountLimit:       0,
					scope:                     &attrLimitScope,
					dropped:                   4,
				},
			},
		},
		{
			name: "NegativeAttributeCountLimit",
			loggerFn: func(*testing.T) *logger {
				return newLogger(NewLoggerProvider(
					WithProcessor(p0),
					WithProcessor(p1),
					WithAttributeValueLengthLimit(defaultAttrValLenLim),
					WithAttributeCountLimit(-1),
					WithResource(attrLimitResource),
				), attrLimitScope)
			},
			ctx:    t.Context(),
			record: rWithErr,
			expectedRecords: []Record{
				{
					eventName:                 rWithErr.EventName(),
					timestamp:                 rWithErr.Timestamp(),
					body:                      rWithErr.Body(),
					severity:                  rWithErr.Severity(),
					severityText:              rWithErr.SeverityText(),
					observedTimestamp:         rWithErr.ObservedTimestamp(),
					resource:                  attrLimitResource,
					attributeValueLengthLimit: defaultAttrValLenLim,
					attributeValueDepthLimit:  defaultAttrValDepthLim,
					attributeCountLimit:       -1,
					scope:                     &attrLimitScope,
					front: [attributesInlineCount]attribute.KeyValue{
						attribute.String("k1", "str"),
						attribute.Float64("k2", 1.0),
						exceptionMessageKey.String("boom"),
						exceptionTypeKey.String("*errors.errorString"),
					},
					nFront: 4,
				},
			},
		},
		{
			name: "WithProcessorsWithError",
			loggerFn: func(*testing.T) *logger {
				return newLogger(NewLoggerProvider(
					WithProcessor(p2WithError),
					WithAttributeValueLengthLimit(3),
					WithAttributeCountLimit(2),
					WithResource(resource.NewSchemaless(attribute.String("key", "value"))),
				), instrumentation.Scope{Name: "scope"})
			},
			ctx: t.Context(),
		},
		{
			name: "WithTraceSpanInContext",
			loggerFn: func(*testing.T) *logger {
				return newLogger(NewLoggerProvider(
					WithProcessor(p0),
					WithProcessor(p1),
					WithAttributeValueLengthLimit(3),
					WithAttributeCountLimit(2),
					WithResource(resource.NewSchemaless(attribute.String("key", "value"))),
				), instrumentation.Scope{Name: "scope"})
			},
			ctx:    contextWithSpanContext,
			record: r,
			expectedRecords: []Record{
				{
					eventName:                 r.EventName(),
					timestamp:                 r.Timestamp(),
					body:                      r.Body(),
					severity:                  r.Severity(),
					severityText:              r.SeverityText(),
					observedTimestamp:         r.ObservedTimestamp(),
					resource:                  resource.NewSchemaless(attribute.String("key", "value")),
					attributeValueLengthLimit: 3,
					attributeValueDepthLimit:  defaultAttrValDepthLim,
					attributeCountLimit:       2,
					scope:                     &instrumentation.Scope{Name: "scope"},
					front: [attributesInlineCount]attribute.KeyValue{
						attribute.String("k1", "str"),
						attribute.Float64("k2", 1.0),
					},
					nFront:     2,
					traceID:    trace.TraceID{0o1},
					spanID:     trace.SpanID{0o2},
					traceFlags: 0x1,
				},
			},
		},
		{
			name: "WithNilContext",
			loggerFn: func(*testing.T) *logger {
				return newLogger(NewLoggerProvider(
					WithProcessor(p0),
					WithProcessor(p1),
					WithAttributeValueLengthLimit(3),
					WithAttributeCountLimit(2),
					WithResource(resource.NewSchemaless(attribute.String("key", "value"))),
				), instrumentation.Scope{Name: "scope"})
			},
			ctx:    t.Context(),
			record: r,
			expectedRecords: []Record{
				{
					eventName:                 r.EventName(),
					timestamp:                 r.Timestamp(),
					body:                      r.Body(),
					severity:                  r.Severity(),
					severityText:              r.SeverityText(),
					observedTimestamp:         r.ObservedTimestamp(),
					resource:                  resource.NewSchemaless(attribute.String("key", "value")),
					attributeValueLengthLimit: 3,
					attributeValueDepthLimit:  defaultAttrValDepthLim,
					attributeCountLimit:       2,
					scope:                     &instrumentation.Scope{Name: "scope"},
					front: [attributesInlineCount]attribute.KeyValue{
						attribute.String("k1", "str"),
						attribute.Float64("k2", 1.0),
					},
					nFront: 2,
				},
			},
		},
		{
			name: "NoObservedTimestamp",
			loggerFn: func(*testing.T) *logger {
				return newLogger(NewLoggerProvider(
					WithProcessor(p0),
					WithProcessor(p1),
					WithAttributeValueLengthLimit(3),
					WithAttributeCountLimit(2),
					WithResource(resource.NewSchemaless(attribute.String("key", "value"))),
				), instrumentation.Scope{Name: "scope"})
			},
			ctx:    t.Context(),
			record: rWithNoObservedTimestamp,
			expectedRecords: []Record{
				{
					eventName:                 rWithNoObservedTimestamp.EventName(),
					timestamp:                 rWithNoObservedTimestamp.Timestamp(),
					body:                      rWithNoObservedTimestamp.Body(),
					severity:                  rWithNoObservedTimestamp.Severity(),
					severityText:              rWithNoObservedTimestamp.SeverityText(),
					observedTimestamp:         nowDate,
					resource:                  resource.NewSchemaless(attribute.String("key", "value")),
					attributeValueLengthLimit: 3,
					attributeValueDepthLimit:  defaultAttrValDepthLim,
					attributeCountLimit:       2,
					scope:                     &instrumentation.Scope{Name: "scope"},
					front: [attributesInlineCount]attribute.KeyValue{
						attribute.String("k1", "str"),
						attribute.Float64("k2", 1.0),
					},
					nFront: 2,
				},
			},
		},
		{
			name: "WithAllowKeyDuplication",
			loggerFn: func(*testing.T) *logger {
				return newLogger(NewLoggerProvider(
					WithProcessor(p0),
					WithProcessor(p1),
					WithAttributeValueLengthLimit(5),
					WithAttributeCountLimit(5),
					WithResource(resource.NewSchemaless(attribute.String("key", "value"))),
					WithAllowKeyDuplication(),
				), instrumentation.Scope{Name: "scope"})
			},
			ctx:    t.Context(),
			record: rWithAllowKeyDuplication,
			expectedRecords: []Record{
				{
					eventName:                 rWithAllowKeyDuplication.EventName(),
					timestamp:                 rWithAllowKeyDuplication.Timestamp(),
					body:                      rWithAllowKeyDuplication.Body(),
					severity:                  rWithAllowKeyDuplication.Severity(),
					severityText:              rWithAllowKeyDuplication.SeverityText(),
					observedTimestamp:         rWithAllowKeyDuplication.ObservedTimestamp(),
					resource:                  resource.NewSchemaless(attribute.String("key", "value")),
					attributeValueLengthLimit: 5,
					attributeValueDepthLimit:  defaultAttrValDepthLim,
					attributeCountLimit:       5,
					scope:                     &instrumentation.Scope{Name: "scope"},
					front: [attributesInlineCount]attribute.KeyValue{
						attribute.String("k1", "str"),
						attribute.Float64("k2", 1.0),
						attribute.String("k1", "str1"),
					},
					nFront:       3,
					allowDupKeys: true,
				},
			},
		},
		{
			name: "WithDuplicatesInBody",
			loggerFn: func(*testing.T) *logger {
				return newLogger(NewLoggerProvider(
					WithProcessor(p0),
					WithProcessor(p1),
					WithAttributeValueLengthLimit(5),
					WithAttributeCountLimit(5),
					WithResource(resource.NewSchemaless(attribute.String("key", "value"))),
				), instrumentation.Scope{Name: "scope"})
			},
			ctx:    t.Context(),
			record: rWithDuplicatesInBody,
			expectedRecords: []Record{
				{
					eventName: rWithDuplicatesInBody.EventName(),
					timestamp: rWithDuplicatesInBody.Timestamp(),
					body: attribute.MapValue(
						attribute.Int64("1", 3),
					),

					severity:                  rWithDuplicatesInBody.Severity(),
					severityText:              rWithDuplicatesInBody.SeverityText(),
					observedTimestamp:         rWithDuplicatesInBody.ObservedTimestamp(),
					resource:                  resource.NewSchemaless(attribute.String("key", "value")),
					attributeValueLengthLimit: 5,
					attributeValueDepthLimit:  defaultAttrValDepthLim,
					attributeCountLimit:       5,
					scope:                     &instrumentation.Scope{Name: "scope"},
					front: [attributesInlineCount]attribute.KeyValue{
						attribute.String("k1", "str"),
						attribute.Float64("k2", 1.0),
					},
					nFront: 2,
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Clean up the records before the test.
			p0.records = nil
			p1.records = nil

			tc.loggerFn(t).Emit(tc.ctx, tc.record)

			assert.Equal(t, tc.expectedRecords, p0.records)
			assert.Equal(t, tc.expectedRecords, p1.records)
		})
	}
}

func TestLoggerEmitInvalidAttributes(t *testing.T) {
	want := []attribute.KeyValue{
		attribute.String("Key", "upper"),
		attribute.String("key", "lower"),
	}

	var record log.Record
	record.AddAttributes(want[0], attribute.String("", "invalid"), want[1])
	require.Equal(t, 3, record.AttributesLen())

	processor := newProcessor("processor")
	provider := NewLoggerProvider(WithProcessor(processor))
	provider.Logger("logger").Emit(t.Context(), record)

	require.Len(t, processor.records, 1)
	var got []attribute.KeyValue
	processor.records[0].WalkAttributes(func(kv attribute.KeyValue) bool {
		got = append(got, kv)
		return true
	})
	assert.Equal(t, want, got)
	assert.Zero(t, processor.records[0].DroppedAttributes())
}

func TestLoggerEmitErrorHandlerShutdown(t *testing.T) {
	proc := newProcessor("processor")
	proc.onEmitFunc = func(context.Context, *Record) error { return assert.AnError }
	provider := NewLoggerProvider(WithProcessor(proc))
	logger := provider.Logger("logger")
	ctx := t.Context()

	orig := otel.GetErrorHandler()
	t.Cleanup(func() { otel.SetErrorHandler(orig) })

	var (
		handledErr  error
		shutdownErr error
	)
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		handledErr = err
		shutdownErr = provider.Shutdown(ctx)
	}))

	done := make(chan struct{})
	go func() {
		logger.Emit(ctx, log.Record{})
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Emit deadlocked when the error handler called Shutdown")
	}

	assert.ErrorIs(t, handledErr, assert.AnError)
	assert.NoError(t, shutdownErr)
	assert.Equal(t, 1, proc.shutdownCalls)
}

func TestLoggerEmitAfterProviderShutdown(t *testing.T) {
	proc := newProcessor("processor")
	provider := NewLoggerProvider(WithProcessor(proc))
	logger := provider.Logger("logger")

	logger.Emit(t.Context(), log.Record{})
	require.Len(t, proc.records, 1)

	require.NoError(t, provider.Shutdown(t.Context()))
	logger.Emit(t.Context(), log.Record{})

	assert.Len(t, proc.records, 1)
}

func TestNewRecordAddsExceptionAttrs(t *testing.T) {
	l := newLogger(NewLoggerProvider(), instrumentation.Scope{})

	t.Run("AddsMissing", func(t *testing.T) {
		var in log.Record
		in.SetBody(attribute.StringValue("boom"))
		in.SetSeverity(log.SeverityError)
		in.SetErr(errors.New("boom"))
		got := l.newRecord(t.Context(), in)

		var gotAttrs []attribute.KeyValue
		got.WalkAttributes(func(kv attribute.KeyValue) bool {
			gotAttrs = append(gotAttrs, kv)
			return true
		})

		assert.Len(t, gotAttrs, 2)
		assert.Contains(t, gotAttrs, attribute.String(string(semconv.ExceptionTypeKey), "*errors.errorString"))
		assert.Contains(t, gotAttrs, attribute.String(string(semconv.ExceptionMessageKey), "boom"))
	})

	t.Run("OneSlotLeft", func(t *testing.T) {
		var in log.Record
		in.SetBody(attribute.StringValue("boom"))
		in.SetSeverity(log.SeverityError)
		in.SetErr(errors.New("boom"))
		in.AddAttributes(attribute.String("k1", "v1"))

		lLimited := newLogger(NewLoggerProvider(WithAttributeCountLimit(2)), instrumentation.Scope{})
		got := lLimited.newRecord(t.Context(), in)

		var gotType, gotMessage string
		got.WalkAttributes(func(kv attribute.KeyValue) bool {
			switch kv.Key {
			case semconv.ExceptionTypeKey:
				gotType = kv.Value.AsString()
			case semconv.ExceptionMessageKey:
				gotMessage = kv.Value.AsString()
			}
			return true
		})

		assert.Empty(t, gotType)
		assert.Equal(t, "boom", gotMessage)
		assert.Equal(t, 1, got.DroppedAttributes())
	})

	t.Run("NoSlotsLeft", func(t *testing.T) {
		var in log.Record
		in.SetBody(attribute.StringValue("boom"))
		in.SetSeverity(log.SeverityError)
		in.SetErr(errors.New("boom"))
		in.AddAttributes(attribute.String("k1", "v1"))
		lLimited := newLogger(NewLoggerProvider(WithAttributeCountLimit(1)), instrumentation.Scope{})
		got := lLimited.newRecord(t.Context(), in)

		var gotType, gotMessage string
		got.WalkAttributes(func(kv attribute.KeyValue) bool {
			switch kv.Key {
			case semconv.ExceptionTypeKey:
				gotType = kv.Value.AsString()
			case semconv.ExceptionMessageKey:
				gotMessage = kv.Value.AsString()
			}
			return true
		})

		assert.Empty(t, gotType)
		assert.Empty(t, gotMessage)
		assert.Equal(t, 2, got.DroppedAttributes())
	})

	t.Run("EmptyMessageWithNoSlotsLeft", func(t *testing.T) {
		err := &errWithType{typ: "custom.type"}
		var in log.Record
		in.SetErr(err)
		lLimited := newLogger(NewLoggerProvider(WithAttributeCountLimit(0)), instrumentation.Scope{})
		got := lLimited.newRecord(t.Context(), in)

		assert.Zero(t, got.AttributesLen())
		assert.Equal(t, 1, got.DroppedAttributes())
		assert.False(t, err.typeCalled)
	})

	t.Run("CallerProvidedAttributesWithNoSlotsLeft", func(t *testing.T) {
		var in log.Record
		in.SetErr(errors.New("boom"))
		in.AddAttributes(
			exceptionMessageKey.String("message"),
			exceptionTypeKey.String("type"),
		)
		lLimited := newLogger(NewLoggerProvider(WithAttributeCountLimit(0)), instrumentation.Scope{})
		got := lLimited.newRecord(t.Context(), in)

		assert.Zero(t, got.AttributesLen())
		assert.Equal(t, 2, got.DroppedAttributes())
	})

	t.Run("CallerProvidedTypeFillsCapacity", func(t *testing.T) {
		var in log.Record
		in.SetErr(errors.New("boom"))
		in.AddAttributes(exceptionTypeKey.String("type"))
		lLimited := newLogger(NewLoggerProvider(WithAttributeCountLimit(1)), instrumentation.Scope{})
		got := lLimited.newRecord(t.Context(), in)

		assert.Equal(t, 1, got.AttributesLen())
		assert.Equal(t, 1, got.DroppedAttributes())
		got.WalkAttributes(func(kv attribute.KeyValue) bool {
			assert.Equal(t, exceptionTypeKey, kv.Key)
			assert.Equal(t, "type", kv.Value.AsString())
			return true
		})
	})
}

type ptrRecvErr struct{ msg string }

func (e *ptrRecvErr) Error() string { return e.msg }

type ptrRecvErrType struct{ typ string }

func (*ptrRecvErrType) Error() string       { return "boom" }
func (e *ptrRecvErrType) ErrorType() string { return e.typ }

type valueRecvErr struct{}

func (valueRecvErr) Error() string { return "boom" }

type nilSafeErr struct{}

func (*nilSafeErr) Error() string { return "nil-safe" }

type panicErr struct{}

func (panicErr) Error() string { panic("boom") }

type nilPanicErr struct{}

func (nilPanicErr) Error() string { panic(nil) }

func TestNewRecordTypedNilError(t *testing.T) {
	const pkg = "*log."
	testcases := []struct {
		name string
		err  error
		want []attribute.KeyValue
	}{
		{
			name: "pointer receiver Error",
			err:  (*ptrRecvErr)(nil),
			want: []attribute.KeyValue{exceptionTypeKey.String(pkg + "ptrRecvErr")},
		},
		{
			name: "pointer receiver ErrorType",
			err:  (*ptrRecvErrType)(nil),
			want: []attribute.KeyValue{
				exceptionMessageKey.String("boom"),
				exceptionTypeKey.String(pkg + "ptrRecvErrType"),
			},
		},
		{
			name: "value receiver Error",
			err:  (*valueRecvErr)(nil),
			want: []attribute.KeyValue{exceptionTypeKey.String(pkg + "valueRecvErr")},
		},
		{
			name: "nil-safe Error",
			err:  (*nilSafeErr)(nil),
			want: []attribute.KeyValue{
				exceptionMessageKey.String("nil-safe"),
				exceptionTypeKey.String(pkg + "nilSafeErr"),
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLogger(NewLoggerProvider(), instrumentation.Scope{})
			var r log.Record
			r.SetErr(tc.err)

			var got []attribute.KeyValue
			require.NotPanics(t, func() {
				rec := l.newRecord(t.Context(), r)
				rec.WalkAttributes(func(kv attribute.KeyValue) bool {
					got = append(got, kv)
					return true
				})
			})
			assert.Equal(t, tc.want, got)
		})
	}

	t.Run("other panics propagate", func(t *testing.T) {
		l := newLogger(NewLoggerProvider(), instrumentation.Scope{})
		var r log.Record
		r.SetErr(panicErr{})
		assert.PanicsWithValue(t, "boom", func() { l.newRecord(t.Context(), r) })
	})
}

func TestNewRecordNilPanicPropagates(t *testing.T) {
	// With GODEBUG=panicnil=1, recover returns nil for panic(nil), so a
	// recover-based check cannot tell it apart from a normal return.
	const env = "OTEL_TEST_NEW_RECORD_PANICNIL"
	if os.Getenv(env) != "1" {
		cmd := exec.CommandContext(
			t.Context(),
			os.Args[0],
			"-test.run=^TestNewRecordNilPanicPropagates$",
		)
		cmd.Env = append(os.Environ(), env+"=1", "GODEBUG=panicnil=1")

		output, err := cmd.CombinedOutput()
		require.NoError(t, err, "subprocess output:\n%s", output)
		return
	}

	l := newLogger(NewLoggerProvider(), instrumentation.Scope{})
	for _, err := range []error{nilPanicErr{}, &nilPanicErr{}} {
		var r log.Record
		r.SetErr(err)
		assert.Panics(t, func() { l.newRecord(t.Context(), r) })
	}
}

func TestErrorType(t *testing.T) {
	t.Run("UsesErrorTypeMethod", func(t *testing.T) {
		err := &errWithType{msg: "boom", typ: "custom.type"}
		assert.Equal(t, "custom.type", errorType(err))
	})

	t.Run("FallsBackWhenErrorTypeEmpty", func(t *testing.T) {
		err := &errWithType{msg: "boom", typ: ""}
		assert.Equal(t, "*log.errWithType", errorType(err))
	})

	t.Run("NilError", func(t *testing.T) {
		assert.Empty(t, errorType(nil))
	})

	t.Run("UnnamedType", func(t *testing.T) {
		var err error = struct{ baseErr }{}
		assert.Contains(t, errorType(err), "struct")
	})

	t.Run("FmtWrappedFallsBackToWrappedType", func(t *testing.T) {
		err := fmt.Errorf("wrapped: %w", &errWithType{msg: "boom", typ: ""})
		assert.Equal(t, "*log.errWithType", errorType(err))
	})

	t.Run("CustomWrapperStaysTopLevel", func(t *testing.T) {
		err := wrappedErr{err: &errWithType{msg: "boom", typ: ""}}
		assert.Equal(t, "go.opentelemetry.io/otel/sdk/log.wrappedErr", errorType(err))
	})

	t.Run("FmtWrappedNilError", func(t *testing.T) {
		err := fmt.Errorf("wrapped: %w", nil)
		assert.Equal(t, fmtWrapErrorType.String(), errorType(err))
	})

	t.Run("SingleErrorsJoinFallsBackToWrappedType", func(t *testing.T) {
		err := errors.Join(nil, &errWithType{msg: "boom", typ: ""})
		assert.Equal(t, "*log.errWithType", errorType(err))
	})

	t.Run("InterleavedJoinAndFmtWrappedFallsBackToWrappedType", func(t *testing.T) {
		err := fmt.Errorf("outer: %w", errors.Join(nil, fmt.Errorf("inner: %w", &errWithType{msg: "boom", typ: ""})))
		assert.Equal(t, "*log.errWithType", errorType(err))
	})

	t.Run("MultiErrorsJoinStaysWrapperType", func(t *testing.T) {
		err := errors.Join(&errWithType{msg: "boom", typ: ""}, errors.New("other"))
		assert.Equal(t, errorsJoinType.String(), errorType(err))
	})

	t.Run("CustomMultiWrapperStaysTopLevel", func(t *testing.T) {
		err := multiWrappedErr{errs: []error{&errWithType{msg: "boom", typ: ""}}}
		assert.Equal(t, "go.opentelemetry.io/otel/sdk/log.multiWrappedErr", errorType(err))
	})
}

type errWithType struct {
	msg        string
	typ        string
	typeCalled bool
}

func (e errWithType) Error() string { return e.msg }

func (e *errWithType) ErrorType() string {
	e.typeCalled = true
	return e.typ
}

type baseErr struct{}

func (baseErr) Error() string { return "boom" }

type wrappedErr struct {
	err error
}

func (e wrappedErr) Error() string { return "wrapped: " + e.err.Error() }

func (e wrappedErr) Unwrap() error { return e.err }

type multiWrappedErr struct {
	errs []error
}

func (multiWrappedErr) Error() string { return "multi-wrapped" }

func (e multiWrappedErr) Unwrap() []error { return e.errs }

type derivationError struct{}

func (*derivationError) Error() string {
	return "derived.message"
}

func (*derivationError) ErrorType() string {
	return "derived.type"
}

func TestNewRecordExceptionAttributePrecedence(t *testing.T) {
	l := newLogger(NewLoggerProvider(), instrumentation.Scope{})

	testCases := []struct {
		name           string
		attrs          []attribute.KeyValue
		wantMessage    string
		wantType       string
		wantStacktrace string
	}{
		{
			name: "ExistingMessage",
			attrs: []attribute.KeyValue{
				attribute.String(string(semconv.ExceptionMessageKey), "existing.message"),
			},
			wantMessage: "existing.message",
			wantType:    "derived.type",
		},
		{
			name: "ExistingType",
			attrs: []attribute.KeyValue{
				attribute.String(string(semconv.ExceptionTypeKey), "existing.type"),
			},
			wantMessage: "derived.message",
			wantType:    "existing.type",
		},
		{
			name: "ExistingMessageAndType",
			attrs: []attribute.KeyValue{
				attribute.String(string(semconv.ExceptionMessageKey), "existing.message"),
				attribute.String(string(semconv.ExceptionTypeKey), "existing.type"),
			},
			wantMessage: "existing.message",
			wantType:    "existing.type",
		},
		{
			name: "ExistingStacktrace",
			attrs: []attribute.KeyValue{
				attribute.String(string(semconv.ExceptionStacktraceKey), "existing.stacktrace"),
			},
			wantMessage:    "derived.message",
			wantType:       "derived.type",
			wantStacktrace: "existing.stacktrace",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var r log.Record
			r.SetBody(attribute.StringValue("boom"))
			r.SetSeverity(log.SeverityError)
			r.SetErr(new(derivationError))
			r.AddAttributes(tc.attrs...)

			got := l.newRecord(t.Context(), r)

			var gotType, gotMessage, gotStacktrace string
			got.WalkAttributes(func(kv attribute.KeyValue) bool {
				switch kv.Key {
				case semconv.ExceptionTypeKey:
					gotType = kv.Value.AsString()
				case semconv.ExceptionMessageKey:
					gotMessage = kv.Value.AsString()
				case semconv.ExceptionStacktraceKey:
					gotStacktrace = kv.Value.AsString()
				}
				return true
			})

			assert.Equal(t, tc.wantMessage, gotMessage)
			assert.Equal(t, tc.wantType, gotType)
			assert.Equal(t, tc.wantStacktrace, gotStacktrace)
		})
	}
}

func TestLoggerEnabled(t *testing.T) {
	p0 := newFltrProcessor("0", true)
	p1 := newFltrProcessor("1", true)
	p2WithDisabled := newFltrProcessor("2", false)

	testCases := []struct {
		name             string
		logger           *logger
		ctx              context.Context
		param            log.EnabledParameters
		expected         bool
		expectedP0Params []EnabledParameters
		expectedP1Params []EnabledParameters
		expectedP2Params []EnabledParameters
	}{
		{
			name:     "NoProcessors",
			logger:   newLogger(NewLoggerProvider(), instrumentation.Scope{}),
			ctx:      t.Context(),
			expected: false,
		},
		{
			name: "WithProcessors",
			logger: newLogger(NewLoggerProvider(
				WithProcessor(p0),
				WithProcessor(p1),
			), instrumentation.Scope{Name: "scope"}),
			ctx: t.Context(),
			param: log.EnabledParameters{
				Severity:  log.SeverityInfo,
				EventName: "test_event",
			},
			expected: true,
			expectedP0Params: []EnabledParameters{{
				InstrumentationScope: instrumentation.Scope{Name: "scope"},
				Severity:             log.SeverityInfo,
				EventName:            "test_event",
			}},
			expectedP1Params: nil,
		},
		{
			name: "WithDisabledProcessors",
			logger: newLogger(NewLoggerProvider(
				WithProcessor(p2WithDisabled),
			), instrumentation.Scope{}),
			ctx:              t.Context(),
			expected:         false,
			expectedP2Params: []EnabledParameters{{}},
		},
		{
			name: "ContainsDisabledProcessor",
			logger: newLogger(NewLoggerProvider(
				WithProcessor(p2WithDisabled),
				WithProcessor(p0),
			), instrumentation.Scope{}),
			ctx:              t.Context(),
			expected:         true,
			expectedP2Params: []EnabledParameters{{}},
			expectedP0Params: []EnabledParameters{{}},
		},
		{
			name: "WithNilContext",
			logger: newLogger(NewLoggerProvider(
				WithProcessor(p0),
				WithProcessor(p1),
			), instrumentation.Scope{}),
			ctx:              nil,
			expected:         true,
			expectedP0Params: []EnabledParameters{{}},
			expectedP1Params: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Clean up the records before the test.
			p0.params = nil
			p1.params = nil
			p2WithDisabled.params = nil

			assert.Equal(t, tc.expected, tc.logger.Enabled(tc.ctx, tc.param))
			assert.Equal(t, tc.expectedP0Params, p0.params)
			assert.Equal(t, tc.expectedP1Params, p1.params)
			assert.Equal(t, tc.expectedP2Params, p2WithDisabled.params)
		})
	}
}

func TestLoggerEnabledAfterProviderShutdown(t *testing.T) {
	proc := newFltrProcessor("processor", true)
	provider := NewLoggerProvider(WithProcessor(proc))
	logger := provider.Logger("logger")

	require.True(t, logger.Enabled(t.Context(), log.EnabledParameters{}))
	require.Len(t, proc.params, 1)

	require.NoError(t, provider.Shutdown(t.Context()))
	assert.False(t, logger.Enabled(t.Context(), log.EnabledParameters{}))
	assert.Len(t, proc.params, 1)
}

func TestLoggerObservability(t *testing.T) {
	testCases := []struct {
		name               string
		enabled            bool
		shutdown           bool
		records            []log.Record
		wantLogRecordCount int64
	}{
		{
			name:               "Disabled",
			enabled:            false,
			records:            []log.Record{{}, {}},
			wantLogRecordCount: 0,
		},
		{
			name:               "Enabled",
			enabled:            true,
			records:            []log.Record{{}, {}, {}, {}, {}},
			wantLogRecordCount: 5,
		},
		{
			name:     "EnabledAfterProviderShutdown",
			enabled:  true,
			shutdown: true,
			records:  []log.Record{{}, {}},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			prev := otel.GetMeterProvider()
			t.Cleanup(func() {
				otel.SetMeterProvider(prev)
			})
			// Create ManualReader before enabling observability so it does not
			// record its own collection metrics into mp.
			r := sdkmetric.NewManualReader()
			mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(r))
			otel.SetMeterProvider(mp)

			t.Setenv("OTEL_GO_X_OBSERVABILITY", strconv.FormatBool(tc.enabled))
			provider := NewLoggerProvider()
			l := provider.Logger("logger")
			if tc.shutdown {
				require.NoError(t, provider.Shutdown(t.Context()))
			}

			for _, record := range tc.records {
				l.Emit(t.Context(), record)
			}

			gotMetrics := new(metricdata.ResourceMetrics)
			assert.NoError(t, r.Collect(t.Context(), gotMetrics))
			if tc.wantLogRecordCount == 0 {
				assert.Empty(t, gotMetrics.ScopeMetrics)
				return
			}

			require.Len(t, gotMetrics.ScopeMetrics, 1)
			sm := gotMetrics.ScopeMetrics[0]
			assert.Equal(t, instrumentation.Scope{
				Name:      "go.opentelemetry.io/otel/sdk/log",
				Version:   sdk.Version(),
				SchemaURL: semconv.SchemaURL,
			}, sm.Scope)

			wantMetric := metricdata.Metrics{
				Name:        otelconv.SDKLogCreated{}.Name(),
				Description: otelconv.SDKLogCreated{}.Description(),
				Unit:        otelconv.SDKLogCreated{}.Unit(),
				Data: metricdata.Sum[int64]{
					DataPoints:  []metricdata.DataPoint[int64]{{Value: tc.wantLogRecordCount}},
					Temporality: metricdata.CumulativeTemporality,
					IsMonotonic: true,
				},
			}
			metricdatatest.AssertEqual(t, wantMetric, sm.Metrics[0], metricdatatest.IgnoreTimestamp())
		})
	}
}

func TestLoggerObservabilityCountsBeforeFiltering(t *testing.T) {
	original := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(original) })
	// Create ManualReader before enabling observability so it does not
	// record its own collection metrics into mp.
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetMeterProvider(mp)

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")

	createdCount := func() int64 {
		var rm metricdata.ResourceMetrics
		require.NoError(t, reader.Collect(t.Context(), &rm))
		for _, sm := range rm.ScopeMetrics {
			for _, m := range sm.Metrics {
				if m.Name == (otelconv.SDKLogCreated{}).Name() {
					assert.Equal(t, "https://opentelemetry.io/schemas/1.45.0", sm.Scope.SchemaURL)
					sum := m.Data.(metricdata.Sum[int64])
					require.Len(t, sum.DataPoints, 1)
					return sum.DataPoints[0].Value
				}
			}
		}
		return 0
	}

	var processed int64
	proc := newProcessor("filter")
	proc.enabledFunc = func(context.Context, EnabledParameters) bool { return false }
	proc.onEmitFunc = func(context.Context, *Record) error {
		processed++
		assert.Equal(t, processed, createdCount(), "count records before a processor can drop them")
		return nil
	}
	l := NewLoggerProvider(WithProcessor(proc)).Logger("logger")

	assert.False(t, l.Enabled(t.Context(), log.EnabledParameters{}))
	assert.Zero(t, createdCount(), "an Enabled check does not submit a record")

	// Directly emitted records count even when processors filter them out.
	l.Emit(t.Context(), log.Record{})
	l.Emit(t.Context(), log.Record{})
	assert.Equal(t, int64(2), processed)
	assert.Equal(t, int64(2), createdCount())
}

func TestFirstLoggerObservabilityErrorHandled(t *testing.T) {
	errHandler := otel.GetErrorHandler()
	t.Cleanup(func() {
		otel.SetErrorHandler(errHandler)
	})

	var errs []error
	var p *LoggerProvider
	var handling bool
	eh := otel.ErrorHandlerFunc(func(e error) {
		errs = append(errs, e)
		if handling {
			return
		}
		handling = true
		defer func() { handling = false }()
		p.Logger("diagnostics")
	})
	otel.SetErrorHandler(eh)

	orig := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(orig) })
	otel.SetMeterProvider(&errMeterProvider{err: assert.AnError})

	t.Setenv("OTEL_GO_X_OBSERVABILITY", "true")
	p = NewLoggerProvider()
	p.Logger("test")
	require.Len(t, errs, 1)
	assert.ErrorIs(t, errs[0], assert.AnError)

	p.Logger("retry")
	require.Len(t, errs, 2)
	assert.ErrorIs(t, errs[1], assert.AnError)
}

type errMeterProvider struct {
	metric.MeterProvider

	err error
}

func (mp *errMeterProvider) Meter(string, ...metric.MeterOption) metric.Meter {
	return &errMeter{err: mp.err}
}

type errMeter struct {
	metric.Meter

	err error
}

func (m *errMeter) Int64Counter(string, ...metric.Int64CounterOption) (metric.Int64Counter, error) {
	return nil, m.err
}

func (m *errMeter) Int64UpDownCounter(string, ...metric.Int64UpDownCounterOption) (metric.Int64UpDownCounter, error) {
	return nil, m.err
}
