// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package trace

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

func TestParentBasedDefaultLocalParentSampled(t *testing.T) {
	sampler := ParentBased(AlwaysSample())
	traceID, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	spanID, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	parentCtx := trace.ContextWithSpanContext(
		t.Context(),
		trace.NewSpanContext(trace.SpanContextConfig{
			TraceID:    traceID,
			SpanID:     spanID,
			TraceFlags: trace.FlagsSampled,
		}),
	)
	if sampler.ShouldSample(SamplingParameters{ParentContext: parentCtx}).Decision != RecordAndSample {
		t.Error("Sampling decision should be RecordAndSample")
	}
}

func TestParentBasedDefaultLocalParentNotSampled(t *testing.T) {
	sampler := ParentBased(AlwaysSample())
	traceID, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	spanID, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	parentCtx := trace.ContextWithSpanContext(
		t.Context(),
		trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: traceID,
			SpanID:  spanID,
		}),
	)
	if sampler.ShouldSample(SamplingParameters{ParentContext: parentCtx}).Decision != Drop {
		t.Error("Sampling decision should be Drop")
	}
}

func TestParentBasedWithNoParent(t *testing.T) {
	params := SamplingParameters{}

	sampler := ParentBased(AlwaysSample())
	if sampler.ShouldSample(params).Decision != RecordAndSample {
		t.Error("Sampling decision should be RecordAndSample")
	}

	sampler = ParentBased(NeverSample())
	if sampler.ShouldSample(params).Decision != Drop {
		t.Error("Sampling decision should be Drop")
	}
}

func TestParentBasedWithSamplerOptions(t *testing.T) {
	testCases := []struct {
		name                            string
		samplerOption                   ParentBasedSamplerOption
		isParentRemote, isParentSampled bool
		expectedDecision                SamplingDecision
	}{
		{
			"localParentSampled",
			WithLocalParentSampled(NeverSample()),
			false,
			true,
			Drop,
		},
		{
			"localParentNotSampled",
			WithLocalParentNotSampled(AlwaysSample()),
			false,
			false,
			RecordAndSample,
		},
		{
			"remoteParentSampled",
			WithRemoteParentSampled(NeverSample()),
			true,
			true,
			Drop,
		},
		{
			"remoteParentNotSampled",
			WithRemoteParentNotSampled(AlwaysSample()),
			true,
			false,
			RecordAndSample,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			traceID, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
			spanID, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
			pscc := trace.SpanContextConfig{
				TraceID: traceID,
				SpanID:  spanID,
				Remote:  tc.isParentRemote,
			}
			if tc.isParentSampled {
				pscc.TraceFlags = trace.FlagsSampled
			}

			params := SamplingParameters{
				ParentContext: trace.ContextWithSpanContext(
					t.Context(),
					trace.NewSpanContext(pscc),
				),
			}

			sampler := ParentBased(
				nil,
				tc.samplerOption,
			)

			var wantStr, gotStr string
			switch tc.expectedDecision {
			case RecordAndSample:
				wantStr = "RecordAndSample"
			case Drop:
				wantStr = "Drop"
			default:
				wantStr = "unknown"
			}

			actualDecision := sampler.ShouldSample(params).Decision
			switch actualDecision {
			case RecordAndSample:
				gotStr = "RecordAndSample"
			case Drop:
				gotStr = "Drop"
			default:
				gotStr = "unknown"
			}

			assert.Equalf(t, tc.expectedDecision, actualDecision, "want %s, got %s", wantStr, gotStr)
		})
	}
}

func TestParentBasedWithNilSamplerOptions(t *testing.T) {
	sampler := ParentBased(AlwaysSample(),
		WithLocalParentSampled(nil),
		WithLocalParentNotSampled(nil),
		WithRemoteParentSampled(nil),
		WithRemoteParentNotSampled(nil),
	)

	assert.Equal(t, ParentBased(AlwaysSample()).Description(), sampler.Description())
	assert.Equal(
		t,
		RecordAndSample,
		sampler.ShouldSample(parentBasedSamplingParameters(t, false, trace.FlagsSampled)).Decision,
	)
	assert.Equal(t, Drop, sampler.ShouldSample(parentBasedSamplingParameters(t, false, 0)).Decision)
	assert.Equal(
		t,
		RecordAndSample,
		sampler.ShouldSample(parentBasedSamplingParameters(t, true, trace.FlagsSampled)).Decision,
	)
	assert.Equal(t, Drop, sampler.ShouldSample(parentBasedSamplingParameters(t, true, 0)).Decision)
}

func TestParentBasedWithNilSamplerOptionsPreservesCustomSamplers(t *testing.T) {
	opts := []ParentBasedSamplerOption{
		WithLocalParentSampled(NeverSample()),
		WithLocalParentNotSampled(AlwaysSample()),
		WithRemoteParentSampled(NeverSample()),
		WithRemoteParentNotSampled(AlwaysSample()),
	}
	wantDescription := ParentBased(AlwaysSample(), opts...).Description()
	sampler := ParentBased(AlwaysSample(), append(opts,
		WithLocalParentSampled(nil),
		WithLocalParentNotSampled(nil),
		WithRemoteParentSampled(nil),
		WithRemoteParentNotSampled(nil),
	)...)

	assert.Equal(t, wantDescription, sampler.Description())
	assert.Equal(t, Drop, sampler.ShouldSample(parentBasedSamplingParameters(t, false, trace.FlagsSampled)).Decision)
	assert.Equal(t, RecordAndSample, sampler.ShouldSample(parentBasedSamplingParameters(t, false, 0)).Decision)
	assert.Equal(t, Drop, sampler.ShouldSample(parentBasedSamplingParameters(t, true, trace.FlagsSampled)).Decision)
	assert.Equal(t, RecordAndSample, sampler.ShouldSample(parentBasedSamplingParameters(t, true, 0)).Decision)
}

func parentBasedSamplingParameters(t *testing.T, remote bool, flags trace.TraceFlags) SamplingParameters {
	t.Helper()
	traceID, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	spanID, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	config := trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		Remote:     remote,
		TraceFlags: flags,
	}
	return SamplingParameters{
		ParentContext: trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(config)),
	}
}

func TestParentBasedDefaultDescription(t *testing.T) {
	sampler := ParentBased(AlwaysSample())

	expectedDescription := fmt.Sprintf("ParentBased{root:%s,remoteParentSampled:%s,"+
		"remoteParentNotSampled:%s,localParentSampled:%s,localParentNotSampled:%s}",
		AlwaysSample().Description(),
		AlwaysSample().Description(),
		NeverSample().Description(),
		AlwaysSample().Description(),
		NeverSample().Description())

	if sampler.Description() != expectedDescription {
		t.Errorf(
			"Sampler description should be %s, got '%s' instead",
			expectedDescription,
			sampler.Description(),
		)
	}
}

// TraceIDRatioBased sampler requirements state
//
//	"A TraceIDRatioBased sampler with a given sampling rate MUST also sample
//	 all traces that any TraceIDRatioBased sampler with a lower sampling rate
//	 would sample."
func TestTraceIdRatioSamplesInclusively(t *testing.T) {
	const (
		numSamplers = 1000
		numTraces   = 100
	)
	idg := defaultIDGenerator()

	for range numSamplers {
		ratioLo, ratioHi := rand.Float64(), rand.Float64()
		if ratioHi < ratioLo {
			ratioLo, ratioHi = ratioHi, ratioLo
		}
		samplerHi := TraceIDRatioBased(ratioHi)
		samplerLo := TraceIDRatioBased(ratioLo)
		for range numTraces {
			traceID, _ := idg.NewIDs(t.Context())

			params := SamplingParameters{TraceID: traceID}
			if samplerLo.ShouldSample(params).Decision == RecordAndSample {
				require.Equal(t, RecordAndSample, samplerHi.ShouldSample(params).Decision,
					"%s sampled but %s did not", samplerLo.Description(), samplerHi.Description())
			}
		}
	}
}

func TestTracestateIsPassed(t *testing.T) {
	testCases := []struct {
		name    string
		sampler Sampler
	}{
		{
			"notSampled",
			NeverSample(),
		},
		{
			"sampled",
			AlwaysSample(),
		},
		{
			"parentSampled",
			ParentBased(AlwaysSample()),
		},
		{
			"parentNotSampled",
			ParentBased(NeverSample()),
		},
		{
			"traceIDRatioSampler",
			TraceIDRatioBased(.5),
		},
		{
			"alwaysRecordDrop",
			AlwaysRecord(NeverSample()),
		},
		{
			"alwaysRecordSample",
			AlwaysRecord(AlwaysSample()),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			traceState, err := trace.ParseTraceState("k=v")
			if err != nil {
				t.Error(err)
			}

			params := SamplingParameters{
				ParentContext: trace.ContextWithSpanContext(
					t.Context(),
					trace.NewSpanContext(trace.SpanContextConfig{
						TraceState: traceState,
					}),
				),
			}

			require.Equal(t, traceState, tc.sampler.ShouldSample(params).Tracestate, "TraceState is not equal")
		})
	}
}

func TestAlwaysRecordSamplingDecision(t *testing.T) {
	traceID, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	spanID, _ := trace.SpanIDFromHex("00f067aa0ba902b7")

	testCases := []struct {
		name             string
		rootSampler      Sampler
		expectedDecision SamplingDecision
	}{
		{
			name:             "when root sampler decision is RecordAndSample, AlwaysRecord returns RecordAndSample",
			rootSampler:      AlwaysSample(),
			expectedDecision: RecordAndSample,
		},
		{
			name:             "when root sampler decision is Drop, AlwaysRecord returns RecordOnly",
			rootSampler:      NeverSample(),
			expectedDecision: RecordOnly,
		},
		{
			name:             "when root sampler decision is RecordOnly, AlwaysRecord returns RecordOnly",
			rootSampler:      RecordingOnly(),
			expectedDecision: RecordOnly,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			sampler := AlwaysRecord(tc.rootSampler)
			parentCtx := trace.ContextWithSpanContext(
				t.Context(),
				trace.NewSpanContext(trace.SpanContextConfig{
					TraceID:    traceID,
					SpanID:     spanID,
					TraceFlags: trace.FlagsSampled,
				}),
			)
			samplingResult := sampler.ShouldSample(SamplingParameters{ParentContext: parentCtx})
			if samplingResult.Decision != tc.expectedDecision {
				t.Errorf(
					"Sampling decision should be %v, got %v instead",
					tc.expectedDecision,
					samplingResult.Decision,
				)
			}
		})
	}
}

func TestAlwaysRecordDefaultDescription(t *testing.T) {
	sampler := AlwaysRecord(NeverSample())

	expectedDescription := fmt.Sprintf("AlwaysRecord{root:%s}", NeverSample().Description())

	if sampler.Description() != expectedDescription {
		t.Errorf(
			"Sampler description should be %s, got '%s' instead",
			expectedDescription,
			sampler.Description(),
		)
	}
}

type staticResultSampler struct {
	result SamplingResult
}

func (s staticResultSampler) ShouldSample(SamplingParameters) SamplingResult {
	return s.result
}

func (staticResultSampler) Description() string {
	return "staticResultSampler"
}

func TestAlwaysRecordPreservesRootResultOnDrop(t *testing.T) {
	traceID, err := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	require.NoError(t, err)
	spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
	require.NoError(t, err)

	parentState, err := trace.ParseTraceState("parent=1")
	require.NoError(t, err)
	updatedState, err := trace.ParseTraceState("vendor=updated")
	require.NoError(t, err)

	parentCtx := trace.ContextWithSpanContext(
		t.Context(),
		trace.NewSpanContext(trace.SpanContextConfig{
			TraceID:    traceID,
			SpanID:     spanID,
			TraceState: parentState,
		}),
	)
	wantAttrs := []attribute.KeyValue{attribute.String("sample.rule", "drop")}

	t.Run("preserves attributes and modified tracestate", func(t *testing.T) {
		root := staticResultSampler{
			result: SamplingResult{
				Decision:   Drop,
				Attributes: wantAttrs,
				Tracestate: updatedState,
			},
		}

		got := AlwaysRecord(root).ShouldSample(SamplingParameters{ParentContext: parentCtx})
		assert.Equal(t, RecordOnly, got.Decision)
		assert.Equal(t, wantAttrs, got.Attributes)
		assert.Equal(t, updatedState, got.Tracestate)
	})

	t.Run("preserves cleared tracestate", func(t *testing.T) {
		root := staticResultSampler{
			result: SamplingResult{
				Decision:   Drop,
				Attributes: wantAttrs,
				Tracestate: trace.TraceState{},
			},
		}

		got := AlwaysRecord(root).ShouldSample(SamplingParameters{ParentContext: parentCtx})
		assert.Equal(t, RecordOnly, got.Decision)
		assert.Equal(t, wantAttrs, got.Attributes)
		assert.Equal(t, trace.TraceState{}, got.Tracestate)
	})

	t.Run("recorded span receives root attributes and tracestate", func(t *testing.T) {
		root := staticResultSampler{
			result: SamplingResult{
				Decision:   Drop,
				Attributes: wantAttrs,
				Tracestate: updatedState,
			},
		}

		tp := NewTracerProvider(WithSampler(AlwaysRecord(root)))
		t.Cleanup(func() {
			assert.NoError(t, tp.Shutdown(t.Context()))
		})

		_, span := tp.Tracer("test").Start(parentCtx, "op")
		defer span.End()

		assert.True(t, span.IsRecording())
		assert.False(t, span.SpanContext().IsSampled())
		assert.Equal(t, updatedState, span.SpanContext().TraceState())

		ro, ok := span.(ReadOnlySpan)
		require.True(t, ok)
		assert.Equal(t, wantAttrs, ro.Attributes())
	})
}

func TestDescriptions(t *testing.T) {
	assert.Equal(t, "AlwaysOnSampler", AlwaysSample().Description())
	assert.Equal(t, "AlwaysOffSampler", NeverSample().Description())
	assert.Equal(t, "TraceIDRatioBased{0.5}", TraceIDRatioBased(0.5).Description())
	assert.Equal(t, "TraceIDRatioBased{1}", TraceIDRatioBased(1).Description())
	assert.Equal(t, "TraceIDRatioBased{1}", TraceIDRatioBased(1.5).Description())
	assert.Equal(t, "TraceIDRatioBased{0}", TraceIDRatioBased(0).Description())
	assert.Equal(t, "TraceIDRatioBased{0}", TraceIDRatioBased(-0.5).Description())
}

func BenchmarkTraceIDRatioBasedShouldSample(b *testing.B) {
	traceIDSample, err := trace.TraceIDFromHex("00000000000000000000000000000001")
	if err != nil {
		b.Fatalf("trace ID: %v", err)
	}
	traceIDDrop, err := trace.TraceIDFromHex("0000000000000000ffffffffffffffff")
	if err != nil {
		b.Fatalf("trace ID: %v", err)
	}
	spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
	if err != nil {
		b.Fatalf("span ID: %v", err)
	}

	tracestate, err := trace.ParseTraceState("vendor=value")
	if err != nil {
		b.Fatalf("trace state: %v", err)
	}

	parentWithTracestate := trace.ContextWithSpanContext(
		b.Context(),
		trace.NewSpanContext(trace.SpanContextConfig{
			TraceID:    traceIDSample,
			SpanID:     spanID,
			TraceState: tracestate,
		}),
	)

	cases := []struct {
		name    string
		sampler Sampler
		params  SamplingParameters
	}{
		{
			name:    "record and sample",
			sampler: TraceIDRatioBased(0.5),
			params: SamplingParameters{
				ParentContext: b.Context(),
				TraceID:       traceIDSample,
			},
		},
		{
			name:    "drop",
			sampler: TraceIDRatioBased(0.5),
			params: SamplingParameters{
				ParentContext: b.Context(),
				TraceID:       traceIDDrop,
			},
		},
		{
			name:    "record and sample with existing tracestate",
			sampler: TraceIDRatioBased(0.5),
			params: SamplingParameters{
				ParentContext: parentWithTracestate,
				TraceID:       traceIDSample,
			},
		},
		{
			name:    "fraction one fast path",
			sampler: TraceIDRatioBased(1),
			params: SamplingParameters{
				ParentContext: b.Context(),
				TraceID:       traceIDSample,
			},
		},
		{
			name:    "fraction zero fast path",
			sampler: TraceIDRatioBased(0),
			params: SamplingParameters{
				ParentContext: b.Context(),
				TraceID:       traceIDDrop,
			},
		},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = tc.sampler.ShouldSample(tc.params)
			}
		})
	}
}
