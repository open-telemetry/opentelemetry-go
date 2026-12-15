// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package processcontext

import (
	otlpcommon "go.opentelemetry.io/proto/otlp/common/v1"
	processcontextpb "go.opentelemetry.io/proto/otlp/processcontext/v1development"
	otlpresource "go.opentelemetry.io/proto/otlp/resource/v1"
	"google.golang.org/protobuf/proto"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
)

// marshalFunc serializes a protobuf message. Overridable in tests to exercise
// encoding failures, which valid input cannot otherwise trigger.
var marshalFunc = proto.Marshal

// encodeProcessContext serializes r as a ProcessContext protobuf message.
func encodeProcessContext(r *resource.Resource) ([]byte, error) {
	msg := &processcontextpb.ProcessContext{
		Resource: &otlpresource.Resource{
			Attributes: resourceToOTLPAttrs(r),
		},
	}
	return marshalFunc(msg)
}

func resourceToOTLPAttrs(r *resource.Resource) []*otlpcommon.KeyValue {
	iter := r.Iter()
	d := newKVDeduper(iter.Len())
	for iter.Next() {
		a := iter.Attribute()
		d.add(string(a.Key), attrValueToOTLP(a.Value))
	}
	return d.kvs
}

// kvDeduper builds a key-value list with unique keys. Keys are normalized to
// valid UTF-8, which can make distinct keys collide; the last value wins.
type kvDeduper struct {
	kvs   []*otlpcommon.KeyValue
	index map[string]int
}

func newKVDeduper(n int) *kvDeduper {
	return &kvDeduper{
		kvs:   make([]*otlpcommon.KeyValue, 0, n),
		index: make(map[string]int, n),
	}
}

func (d *kvDeduper) add(key string, val *otlpcommon.AnyValue) {
	key = validUTF8(key)
	if i, ok := d.index[key]; ok {
		d.kvs[i].Value = val
		return
	}
	d.index[key] = len(d.kvs)
	d.kvs = append(d.kvs, &otlpcommon.KeyValue{Key: key, Value: val})
}

func attrValueToOTLP(v attribute.Value) *otlpcommon.AnyValue {
	av := new(otlpcommon.AnyValue)
	switch v.Type() {
	case attribute.STRING:
		setString(av, v.AsString())
	case attribute.BOOL:
		av.Value = &otlpcommon.AnyValue_BoolValue{BoolValue: v.AsBool()}
	case attribute.INT64:
		av.Value = &otlpcommon.AnyValue_IntValue{IntValue: v.AsInt64()}
	case attribute.FLOAT64:
		av.Value = &otlpcommon.AnyValue_DoubleValue{DoubleValue: v.AsFloat64()}
	case attribute.STRINGSLICE:
		ss := v.AsStringSlice()
		vals := make([]*otlpcommon.AnyValue, len(ss))
		for i, s := range ss {
			elem := new(otlpcommon.AnyValue)
			setString(elem, s)
			vals[i] = elem
		}
		av.Value = &otlpcommon.AnyValue_ArrayValue{ArrayValue: &otlpcommon.ArrayValue{Values: vals}}
	case attribute.BOOLSLICE:
		bs := v.AsBoolSlice()
		vals := make([]*otlpcommon.AnyValue, len(bs))
		for i, b := range bs {
			vals[i] = &otlpcommon.AnyValue{Value: &otlpcommon.AnyValue_BoolValue{BoolValue: b}}
		}
		av.Value = &otlpcommon.AnyValue_ArrayValue{ArrayValue: &otlpcommon.ArrayValue{Values: vals}}
	case attribute.INT64SLICE:
		is := v.AsInt64Slice()
		vals := make([]*otlpcommon.AnyValue, len(is))
		for i, n := range is {
			vals[i] = &otlpcommon.AnyValue{Value: &otlpcommon.AnyValue_IntValue{IntValue: n}}
		}
		av.Value = &otlpcommon.AnyValue_ArrayValue{ArrayValue: &otlpcommon.ArrayValue{Values: vals}}
	case attribute.FLOAT64SLICE:
		fs := v.AsFloat64Slice()
		vals := make([]*otlpcommon.AnyValue, len(fs))
		for i, f := range fs {
			vals[i] = &otlpcommon.AnyValue{Value: &otlpcommon.AnyValue_DoubleValue{DoubleValue: f}}
		}
		av.Value = &otlpcommon.AnyValue_ArrayValue{ArrayValue: &otlpcommon.ArrayValue{Values: vals}}
	case attribute.BYTESLICE:
		av.Value = &otlpcommon.AnyValue_BytesValue{BytesValue: v.AsByteSlice()}
	case attribute.SLICE:
		elems := v.AsSlice()
		vals := make([]*otlpcommon.AnyValue, len(elems))
		for i, e := range elems {
			vals[i] = attrValueToOTLP(e)
		}
		av.Value = &otlpcommon.AnyValue_ArrayValue{ArrayValue: &otlpcommon.ArrayValue{Values: vals}}
	case attribute.MAP:
		kvs := v.AsMap()
		d := newKVDeduper(len(kvs))
		for _, kv := range kvs {
			d.add(string(kv.Key), attrValueToOTLP(kv.Value))
		}
		av.Value = &otlpcommon.AnyValue_KvlistValue{
			KvlistValue: &otlpcommon.KeyValueList{Values: d.kvs},
		}
	case attribute.EMPTY:
		// Value field stays nil; an empty value is a valid value.
	}
	return av
}
