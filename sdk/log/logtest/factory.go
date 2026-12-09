// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

// Package logtest is a testing helper package.
package logtest

import (
	"reflect"
	"time"
	"unsafe"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/trace"
)

// RecordFactory is used to facilitate unit testing implementations of
// [go.opentelemetry.io/otel/sdk/log.Exporter]
// and [go.opentelemetry.io/otel/sdk/log.Processor].
//
// Do not use RecordFactory to create records in production code.
type RecordFactory struct {
	EventName         string
	Timestamp         time.Time
	ObservedTimestamp time.Time
	Severity          log.Severity
	SeverityText      string
	Body              attribute.Value
	Attributes        []attribute.KeyValue
	TraceID           trace.TraceID
	SpanID            trace.SpanID
	TraceFlags        trace.TraceFlags

	Resource             *resource.Resource
	InstrumentationScope *instrumentation.Scope

	DroppedAttributes int
}

// NewRecord returns a [sdklog.Record] configured from the values of f.
//
// NewRecord disables attribute count, value length, and value depth limits for
// the returned test record. In contrast, the [sdklog.LoggerProvider] production
// defaults limit attribute count to 128 and value depth to 64; value length is
// unlimited by default.
func (f RecordFactory) NewRecord() sdklog.Record {
	// r needs to be addressable for set() below.
	r := new(sdklog.Record)

	// Set to unlimited so attributes are set exactly and later test mutations
	// do not inherit the zero-value Record's truncation behavior.
	set(r, "attributeCountLimit", -1)
	set(r, "attributeValueLengthLimit", -1)
	set(r, "attributeValueDepthLimit", -1)

	r.SetEventName(f.EventName)
	r.SetTimestamp(f.Timestamp)
	r.SetObservedTimestamp(f.ObservedTimestamp)
	r.SetSeverity(f.Severity)
	r.SetSeverityText(f.SeverityText)
	r.SetBody(f.Body)
	r.SetAttributes(f.Attributes...)
	r.SetTraceID(f.TraceID)
	r.SetSpanID(f.SpanID)
	r.SetTraceFlags(f.TraceFlags)

	set(r, "resource", f.Resource)
	set(r, "scope", f.InstrumentationScope)
	set(r, "dropped", f.DroppedAttributes)

	return *r
}

func set(r *sdklog.Record, name string, value any) {
	rVal := reflect.ValueOf(r).Elem()
	rf := rVal.FieldByName(name)
	rf = reflect.NewAt(rf.Type(), unsafe.Pointer(rf.UnsafeAddr())).
		Elem()
		// nolint: gosec  // conversion of uintptr -> unsafe.Pointer.
	rf.Set(reflect.ValueOf(value))
}
