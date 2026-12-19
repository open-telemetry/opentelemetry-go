// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package resource

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

func TestDetectOnePair(t *testing.T) {
	t.Setenv(resourceAttrKey, "key=value")

	detector := &fromEnv{}
	res, err := detector.Detect(t.Context())
	require.NoError(t, err)
	assert.Equal(t, NewSchemaless(attribute.String("key", "value")), res)
}

func TestDetectURIEncodingOnePair(t *testing.T) {
	t.Setenv(resourceAttrKey, "key=x+y+z?q=123")

	detector := &fromEnv{}
	res, err := detector.Detect(t.Context())
	require.NoError(t, err)
	assert.Equal(t, NewSchemaless(attribute.String("key", "x+y+z?q=123")), res)
}

func TestDetectMultiPairs(t *testing.T) {
	t.Setenv("x", "1")
	t.Setenv(resourceAttrKey, "key=value, k = v , a= x, a=z, b=c%2Fd")

	detector := &fromEnv{}
	res, err := detector.Detect(t.Context())
	require.NoError(t, err)
	assert.Equal(t, NewSchemaless(
		attribute.String("key", "value"),
		attribute.String("k", "v"),
		attribute.String("a", "x"),
		attribute.String("a", "z"),
		attribute.String("b", "c/d"),
	), res)
}

func TestDetectURIEncodingMultiPairs(t *testing.T) {
	t.Setenv("x", "1")
	t.Setenv(resourceAttrKey, "key=x+y+z,namespace=localhost/test&verify")
	detector := &fromEnv{}
	res, err := detector.Detect(t.Context())
	require.NoError(t, err)
	assert.Equal(t, NewSchemaless(
		attribute.String("key", "x+y+z"),
		attribute.String("namespace", "localhost/test&verify"),
	), res)
}

func TestEmpty(t *testing.T) {
	t.Setenv(resourceAttrKey, "   ")
	detector := &fromEnv{}
	res, err := detector.Detect(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Empty(), res)
}

func TestNoResourceAttributesSet(t *testing.T) {
	t.Setenv(svcNameKey, "bar")
	detector := &fromEnv{}
	res, err := detector.Detect(t.Context())
	require.NoError(t, err)
	assert.Equal(t, res, NewSchemaless(
		semconv.ServiceName("bar"),
	))
}

func TestMissingValueError(t *testing.T) {
	t.Setenv(resourceAttrKey, "key=value,key")
	detector := &fromEnv{}
	res, err := detector.Detect(t.Context())
	assert.Error(t, err)
	assert.Equal(t, errMissingValue, err)
	assert.Equal(t, res, NewSchemaless(
		attribute.String("key", "value"),
	))
}

func TestDetectEmptyKeyError(t *testing.T) {
	tests := []struct {
		name string
		env  string
		want []attribute.KeyValue
	}{
		{
			name: "empty key",
			env:  "=dropped",
		},
		{
			name: "whitespace-only key",
			env:  "valid=1,   =dropped",
			want: []attribute.KeyValue{
				attribute.String("valid", "1"),
			},
		},
		{
			name: "empty key preserves valid attributes",
			env:  "valid=1,=dropped,other=2",
			want: []attribute.KeyValue{
				attribute.String("valid", "1"),
				attribute.String("other", "2"),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(resourceAttrKey, tt.env)
			t.Setenv(svcNameKey, "")

			res, err := (&fromEnv{}).Detect(t.Context())
			require.ErrorIs(t, err, ErrPartialResource)
			require.ErrorIs(t, err, errMissingKey)
			assert.NotErrorIs(t, err, errMissingValue)
			assert.Equal(t, NewSchemaless(tt.want...), res)
		})
	}
}

func TestNewWithFromEnvEmptyKey(t *testing.T) {
	t.Setenv(resourceAttrKey, "a=1,=x")
	t.Setenv(svcNameKey, "")

	res, err := New(t.Context(), WithFromEnv())
	require.ErrorIs(t, err, ErrPartialResource)
	require.ErrorIs(t, err, errMissingKey)
	assert.Equal(t, NewSchemaless(attribute.String("a", "1")), res)
}

func TestInvalidPercentDecoding(t *testing.T) {
	t.Setenv(resourceAttrKey, "key=%invalid")
	detector := &fromEnv{}
	res, err := detector.Detect(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, NewSchemaless(
		attribute.String("key", "%invalid"),
	), res)
}

func TestDetectServiceNameFromEnv(t *testing.T) {
	t.Setenv(resourceAttrKey, "key=value,service.name=foo")
	t.Setenv(svcNameKey, "bar")
	detector := &fromEnv{}
	res, err := detector.Detect(t.Context())
	require.NoError(t, err)
	assert.Equal(t, res, NewSchemaless(
		attribute.String("key", "value"),
		semconv.ServiceName("bar"),
	))
}

func TestResourceErrorRedaction(t *testing.T) {
	const secret = "sentinel-credential"

	t.Run("missing value", func(t *testing.T) {
		t.Setenv(resourceAttrKey, "key=value,"+secret)
		_, err := (&fromEnv{}).Detect(t.Context())
		require.Error(t, err)
		assert.NotContains(t, err.Error(), secret)
	})

	t.Run("missing key", func(t *testing.T) {
		t.Setenv(resourceAttrKey, "="+secret)
		_, err := (&fromEnv{}).Detect(t.Context())
		require.Error(t, err)
		assert.NotContains(t, err.Error(), secret)
	})

	t.Run("invalid encoding", func(t *testing.T) {
		t.Setenv(resourceAttrKey, "key="+secret+"%XX")
		var handled []error
		original := otel.GetErrorHandler()
		otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { handled = append(handled, err) }))
		t.Cleanup(func() { otel.SetErrorHandler(original) })
		_, _ = (&fromEnv{}).Detect(t.Context())
		require.NotEmpty(t, handled)
		for _, err := range handled {
			assert.NotContains(t, err.Error(), secret)
		}
	})
}

func TestInvalidPercentDecodingTrimsValue(t *testing.T) {
	t.Setenv(resourceAttrKey, "key= %invalid ,k=v")
	t.Setenv(svcNameKey, "")
	detector := &fromEnv{}
	res, err := detector.Detect(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, NewSchemaless(
		attribute.String("key", "%invalid"),
		attribute.String("k", "v"),
	), res)
}
