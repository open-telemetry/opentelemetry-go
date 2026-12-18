// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package env

import (
	"strconv"
	"testing"

	"github.com/go-logr/logr/funcr"
	"github.com/stretchr/testify/assert"

	"go.opentelemetry.io/otel/internal/global"
)

func TestEnvParse(t *testing.T) {
	testCases := []struct {
		name     string
		keys     []string
		f        func(int) int
		positive bool
	}{
		{
			name:     "BatchSpanProcessorScheduleDelay",
			keys:     []string{BatchSpanProcessorScheduleDelayKey},
			f:        BatchSpanProcessorScheduleDelay,
			positive: true,
		},

		{
			name: "BatchSpanProcessorExportTimeout",
			keys: []string{BatchSpanProcessorExportTimeoutKey},
			f:    BatchSpanProcessorExportTimeout,
		},

		{
			name:     "BatchSpanProcessorMaxQueueSize",
			keys:     []string{BatchSpanProcessorMaxQueueSizeKey},
			f:        BatchSpanProcessorMaxQueueSize,
			positive: true,
		},

		{
			name:     "BatchSpanProcessorMaxExportBatchSize",
			keys:     []string{BatchSpanProcessorMaxExportBatchSizeKey},
			f:        BatchSpanProcessorMaxExportBatchSize,
			positive: true,
		},

		{
			name: "SpanAttributeValueLength",
			keys: []string{SpanAttributeValueLengthKey, AttributeValueLengthKey},
			f:    SpanAttributeValueLength,
		},

		{
			name: "SpanAttributeCount",
			keys: []string{SpanAttributeCountKey, AttributeCountKey},
			f:    SpanAttributeCount,
		},

		{
			name: "SpanEventCount",
			keys: []string{SpanEventCountKey},
			f:    SpanEventCount,
		},

		{
			name: "SpanEventAttributeCount",
			keys: []string{SpanEventAttributeCountKey},
			f:    SpanEventAttributeCount,
		},

		{
			name: "SpanLinkCount",
			keys: []string{SpanLinkCountKey},
			f:    SpanLinkCount,
		},

		{
			name: "SpanLinkAttributeCount",
			keys: []string{SpanLinkAttributeCountKey},
			f:    SpanLinkAttributeCount,
		},
	}

	const (
		defVal    = 500
		envVal    = 2500
		envValStr = "2500"
		invalid   = "localhost"
		empty     = ""
	)

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			for _, key := range tc.keys {
				t.Run(key, func(t *testing.T) {
					assert.Equal(t, defVal, tc.f(defVal), "environment variable unset")

					t.Setenv(key, envValStr)
					assert.Equal(t, envVal, tc.f(defVal), "environment variable set/valid")

					t.Setenv(key, invalid)
					assert.Equal(t, defVal, tc.f(defVal), "invalid value")

					t.Setenv(key, empty)
					assert.Equal(t, defVal, tc.f(defVal), "empty value")

					t.Setenv(key, "0")
					if tc.positive {
						assert.Equal(t, defVal, tc.f(defVal), "zero value")
						t.Setenv(key, "-1")
						assert.Equal(t, defVal, tc.f(defVal), "negative value")
					} else {
						assert.Equal(t, 0, tc.f(defVal), "zero value")
					}
				})
			}
		})
	}
}

func TestPositiveIntWarningRedaction(t *testing.T) {
	for _, value := range []string{"-123456789", "0"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv(BatchSpanProcessorMaxQueueSizeKey, value)
			var output string
			original := global.GetLogger()
			global.SetLogger(funcr.New(func(_, message string) { output += message }, funcr.Options{Verbosity: 1}))
			t.Cleanup(func() { global.SetLogger(original) })
			assert.Equal(t, 7, BatchSpanProcessorMaxQueueSize(7))
			assert.Contains(t, output, BatchSpanProcessorMaxQueueSizeKey)
			assert.NotContains(t, output, value)
		})
	}
}

func TestBatchSpanProcessorScheduleDelayRange(t *testing.T) {
	const defVal = 5000
	type delayCase struct {
		name  string
		value string
		want  int
	}
	tests := []delayCase{
		{name: "negative", value: "-1", want: defVal},
		{name: "valid", value: "250", want: 250},
	}
	if strconv.IntSize >= 64 {
		largest := maxDurationMillis
		tests = append(tests,
			delayCase{name: "negative that wraps when converted", value: "-211750175222111943", want: defVal},
			delayCase{name: "largest value that fits", value: strconv.FormatInt(largest, 10), want: int(largest)},
			delayCase{name: "smallest value that overflows", value: strconv.FormatInt(largest+1, 10), want: defVal},
			delayCase{name: "overflow that wraps to a positive duration", value: "18446744073710", want: defVal},
			delayCase{name: "overflow that wraps to a negative duration", value: "9223372036854775807", want: defVal},
		)
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(BatchSpanProcessorScheduleDelayKey, test.value)
			assert.Equal(t, test.want, BatchSpanProcessorScheduleDelay(defVal))
		})
	}
}

func TestScheduleDelayWarningRedaction(t *testing.T) {
	for _, value := range []string{"-123456789", "0"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv(BatchSpanProcessorScheduleDelayKey, value)
			var output string
			original := global.GetLogger()
			global.SetLogger(funcr.New(func(_, message string) { output += message }, funcr.Options{Verbosity: 1}))
			t.Cleanup(func() { global.SetLogger(original) })
			assert.Equal(t, 7, BatchSpanProcessorScheduleDelay(7))
			assert.Contains(t, output, BatchSpanProcessorScheduleDelayKey)
			assert.NotContains(t, output, value)
		})
	}
}
