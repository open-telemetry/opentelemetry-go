// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package tracetransform

import (
	"testing"

	"github.com/stretchr/testify/assert"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	"google.golang.org/protobuf/proto"

	"go.opentelemetry.io/otel/attribute"
)

type attributeTest struct {
	attrs    []attribute.KeyValue
	expected []*commonpb.KeyValue
}

func TestAttributes(t *testing.T) {
	for _, test := range []attributeTest{
		{nil, nil},
		{
			[]attribute.KeyValue{
				attribute.Int("int to int", 123),
				attribute.Int64("int64 to int64", 1234567),
				attribute.Float64("float64 to double", 1.61),
				attribute.String("string to string", "string"),
				attribute.ByteSlice("bytes to bytes", []byte("bytes")),
				attribute.Slice(
					"slice to array",
					attribute.BoolValue(true),
					attribute.ByteSliceValue([]byte("bytes")),
					attribute.SliceValue(attribute.IntValue(2), attribute.Value{}),
				),
				attribute.Map(
					"map to kvlist",
					attribute.String("string", "string"),
					attribute.Int("number", 2),
					attribute.ByteSlice("bytes", []byte("bytes")),
					attribute.Slice(
						"slice",
						attribute.BoolValue(true),
						attribute.MapValue(attribute.String("inner", "value")),
					),
					attribute.Map("nested", attribute.Bool("ok", true)),
					attribute.KeyValue{Key: "empty"},
				),
				attribute.Bool("bool to bool", true),
				{Key: "empty to empty"},
			},
			[]*commonpb.KeyValue{
				{
					Key: "int to int",
					Value: &commonpb.AnyValue{
						Value: &commonpb.AnyValue_IntValue{
							IntValue: 123,
						},
					},
				},
				{
					Key: "int64 to int64",
					Value: &commonpb.AnyValue{
						Value: &commonpb.AnyValue_IntValue{
							IntValue: 1234567,
						},
					},
				},
				{
					Key: "float64 to double",
					Value: &commonpb.AnyValue{
						Value: &commonpb.AnyValue_DoubleValue{
							DoubleValue: 1.61,
						},
					},
				},
				{
					Key: "string to string",
					Value: &commonpb.AnyValue{
						Value: &commonpb.AnyValue_StringValue{
							StringValue: "string",
						},
					},
				},
				{
					Key: "bytes to bytes",
					Value: &commonpb.AnyValue{
						Value: &commonpb.AnyValue_BytesValue{
							BytesValue: []byte("bytes"),
						},
					},
				},
				{
					Key: "slice to array",
					Value: &commonpb.AnyValue{
						Value: &commonpb.AnyValue_ArrayValue{
							ArrayValue: &commonpb.ArrayValue{
								Values: []*commonpb.AnyValue{
									{
										Value: &commonpb.AnyValue_BoolValue{
											BoolValue: true,
										},
									},
									{
										Value: &commonpb.AnyValue_BytesValue{
											BytesValue: []byte("bytes"),
										},
									},
									{
										Value: &commonpb.AnyValue_ArrayValue{
											ArrayValue: &commonpb.ArrayValue{
												Values: []*commonpb.AnyValue{
													{
														Value: &commonpb.AnyValue_IntValue{
															IntValue: 2,
														},
													},
													{},
												},
											},
										},
									},
								},
							},
						},
					},
				},
				{
					Key: "map to kvlist",
					Value: &commonpb.AnyValue{
						Value: &commonpb.AnyValue_KvlistValue{
							KvlistValue: &commonpb.KeyValueList{
								Values: []*commonpb.KeyValue{
									{
										Key: "bytes",
										Value: &commonpb.AnyValue{
											Value: &commonpb.AnyValue_BytesValue{
												BytesValue: []byte("bytes"),
											},
										},
									},
									{
										Key:   "empty",
										Value: &commonpb.AnyValue{},
									},
									{
										Key: "nested",
										Value: &commonpb.AnyValue{
											Value: &commonpb.AnyValue_KvlistValue{
												KvlistValue: &commonpb.KeyValueList{
													Values: []*commonpb.KeyValue{
														{
															Key: "ok",
															Value: &commonpb.AnyValue{
																Value: &commonpb.AnyValue_BoolValue{
																	BoolValue: true,
																},
															},
														},
													},
												},
											},
										},
									},
									{
										Key: "number",
										Value: &commonpb.AnyValue{
											Value: &commonpb.AnyValue_IntValue{
												IntValue: 2,
											},
										},
									},
									{
										Key: "slice",
										Value: &commonpb.AnyValue{
											Value: &commonpb.AnyValue_ArrayValue{
												ArrayValue: &commonpb.ArrayValue{
													Values: []*commonpb.AnyValue{
														{
															Value: &commonpb.AnyValue_BoolValue{
																BoolValue: true,
															},
														},
														{
															Value: &commonpb.AnyValue_KvlistValue{
																KvlistValue: &commonpb.KeyValueList{
																	Values: []*commonpb.KeyValue{
																		{
																			Key: "inner",
																			Value: &commonpb.AnyValue{
																				Value: &commonpb.AnyValue_StringValue{
																					StringValue: "value",
																				},
																			},
																		},
																	},
																},
															},
														},
													},
												},
											},
										},
									},
									{
										Key: "string",
										Value: &commonpb.AnyValue{
											Value: &commonpb.AnyValue_StringValue{
												StringValue: "string",
											},
										},
									},
								},
							},
						},
					},
				},
				{
					Key: "bool to bool",
					Value: &commonpb.AnyValue{
						Value: &commonpb.AnyValue_BoolValue{
							BoolValue: true,
						},
					},
				},
				{
					Key:   "empty to empty",
					Value: &commonpb.AnyValue{},
				},
			},
		},
	} {
		got := KeyValues(test.attrs)
		if !assert.Len(t, got, len(test.expected)) {
			continue
		}
		for i, actual := range got {
			if a, ok := actual.Value.Value.(*commonpb.AnyValue_DoubleValue); ok {
				e, ok := test.expected[i].Value.Value.(*commonpb.AnyValue_DoubleValue)
				if !ok {
					t.Errorf("expected AnyValue_DoubleValue, got %T", test.expected[i].Value.Value)
					continue
				}
				if !assert.InDelta(t, e.DoubleValue, a.DoubleValue, 0.01) {
					continue
				}
				e.DoubleValue = a.DoubleValue
			}
			assert.Equal(t, test.expected[i], actual)
		}
	}
}

func TestArrayAttributes(t *testing.T) {
	// Array KeyValue supports only arrays of primitive types:
	// "bool", "int", "int64",
	// "float64", "string",
	for _, test := range []attributeTest{
		{nil, nil},
		{
			[]attribute.KeyValue{
				{
					Key:   attribute.Key("empty"),
					Value: attribute.Value{},
				},
			},
			[]*commonpb.KeyValue{
				{
					Key:   "empty",
					Value: &commonpb.AnyValue{},
				},
			},
		},
		{
			[]attribute.KeyValue{
				attribute.BoolSlice("bool slice to bool array", []bool{true, false}),
				attribute.IntSlice("int slice to int64 array", []int{1, 2, 3}),
				attribute.Int64Slice("int64 slice to int64 array", []int64{1, 2, 3}),
				attribute.Float64Slice("float64 slice to double array", []float64{1.11, 2.22, 3.33}),
				attribute.StringSlice("string slice to string array", []string{"foo", "bar", "baz"}),
			},
			[]*commonpb.KeyValue{
				newOTelBoolArray("bool slice to bool array", []bool{true, false}),
				newOTelIntArray("int slice to int64 array", []int64{1, 2, 3}),
				newOTelIntArray("int64 slice to int64 array", []int64{1, 2, 3}),
				newOTelDoubleArray("float64 slice to double array", []float64{1.11, 2.22, 3.33}),
				newOTelStringArray("string slice to string array", []string{"foo", "bar", "baz"}),
			},
		},
	} {
		actualArrayAttributes := KeyValues(test.attrs)
		expectedArrayAttributes := test.expected
		if !assert.Len(t, actualArrayAttributes, len(expectedArrayAttributes)) {
			continue
		}

		for i, actualArrayAttr := range actualArrayAttributes {
			expectedArrayAttr := expectedArrayAttributes[i]
			expectedKey, actualKey := expectedArrayAttr.Key, actualArrayAttr.Key
			if !assert.Equal(t, expectedKey, actualKey) {
				continue
			}

			expected := expectedArrayAttr.Value.GetArrayValue()
			actual := actualArrayAttr.Value.GetArrayValue()
			if expected == nil {
				assert.Nil(t, actual)
				continue
			}
			if assert.NotNil(t, actual, "expected not nil for %s", actualKey) {
				assertExpectedArrayValues(t, expected.Values, actual.Values)
			}
		}
	}
}

func assertExpectedArrayValues(t *testing.T, expectedValues, actualValues []*commonpb.AnyValue) {
	for i, actual := range actualValues {
		expected := expectedValues[i]
		if a, ok := actual.Value.(*commonpb.AnyValue_DoubleValue); ok {
			e, ok := expected.Value.(*commonpb.AnyValue_DoubleValue)
			if !ok {
				t.Errorf("expected AnyValue_DoubleValue, got %T", expected.Value)
				continue
			}
			if !assert.InDelta(t, e.DoubleValue, a.DoubleValue, 0.01) {
				continue
			}
			e.DoubleValue = a.DoubleValue
		}
		assert.Equal(t, expected, actual)
	}
}

func newOTelBoolArray(key string, values []bool) *commonpb.KeyValue {
	arrayValues := []*commonpb.AnyValue{}
	for _, b := range values {
		arrayValues = append(arrayValues, &commonpb.AnyValue{
			Value: &commonpb.AnyValue_BoolValue{
				BoolValue: b,
			},
		})
	}

	return newOTelArray(key, arrayValues)
}

func newOTelIntArray(key string, values []int64) *commonpb.KeyValue {
	arrayValues := []*commonpb.AnyValue{}

	for _, i := range values {
		arrayValues = append(arrayValues, &commonpb.AnyValue{
			Value: &commonpb.AnyValue_IntValue{
				IntValue: i,
			},
		})
	}

	return newOTelArray(key, arrayValues)
}

func newOTelDoubleArray(key string, values []float64) *commonpb.KeyValue {
	arrayValues := []*commonpb.AnyValue{}

	for _, d := range values {
		arrayValues = append(arrayValues, &commonpb.AnyValue{
			Value: &commonpb.AnyValue_DoubleValue{
				DoubleValue: d,
			},
		})
	}

	return newOTelArray(key, arrayValues)
}

func newOTelStringArray(key string, values []string) *commonpb.KeyValue {
	arrayValues := []*commonpb.AnyValue{}

	for _, s := range values {
		arrayValues = append(arrayValues, &commonpb.AnyValue{
			Value: &commonpb.AnyValue_StringValue{
				StringValue: s,
			},
		})
	}

	return newOTelArray(key, arrayValues)
}

func newOTelArray(key string, arrayValues []*commonpb.AnyValue) *commonpb.KeyValue {
	return &commonpb.KeyValue{
		Key: key,
		Value: &commonpb.AnyValue{
			Value: &commonpb.AnyValue_ArrayValue{
				ArrayValue: &commonpb.ArrayValue{
					Values: arrayValues,
				},
			},
		},
	}
}

func TestInvalidUTF8(t *testing.T) {
	const invalid = "test-\xff"

	attrs := []attribute.KeyValue{
		attribute.String("string", invalid),
		attribute.String("valid", "test-é"),
		attribute.StringSlice("string slice", []string{"ok", invalid}),
		attribute.Slice("slice", attribute.StringValue(invalid)),
		attribute.Map("map", attribute.String("inner", invalid)),
		attribute.String("key-\xff", "value"),
	}
	got := KeyValues(attrs)

	bytesOf := func(s string) *commonpb.AnyValue {
		return &commonpb.AnyValue{Value: &commonpb.AnyValue_BytesValue{BytesValue: []byte(s)}}
	}
	stringOf := func(s string) *commonpb.AnyValue {
		return &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: s}}
	}
	arrayOf := func(vs ...*commonpb.AnyValue) *commonpb.AnyValue {
		return &commonpb.AnyValue{Value: &commonpb.AnyValue_ArrayValue{
			ArrayValue: &commonpb.ArrayValue{Values: vs},
		}}
	}
	want := []*commonpb.KeyValue{
		{Key: "string", Value: bytesOf(invalid)},
		{Key: "valid", Value: stringOf("test-é")},
		{Key: "string slice", Value: arrayOf(stringOf("ok"), bytesOf(invalid))},
		{Key: "slice", Value: arrayOf(bytesOf(invalid))},
		{Key: "map", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_KvlistValue{
			KvlistValue: &commonpb.KeyValueList{Values: []*commonpb.KeyValue{
				{Key: "inner", Value: bytesOf(invalid)},
			}},
		}}},
		{Key: "key-�", Value: stringOf("value")},
	}
	assert.Equal(t, want, got)

	// The exported request must be encodable.
	_, err := proto.Marshal(&commonpb.KeyValueList{Values: got})
	assert.NoError(t, err)
}
