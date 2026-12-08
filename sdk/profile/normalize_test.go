// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package profile_test

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/profile"
	"go.opentelemetry.io/otel/sdk/profile/profiledata"
)

func deepNestedMap(depth int) attribute.Value {
	v := attribute.StringValue("leaf")
	for range depth {
		v = attribute.MapValue(attribute.KeyValue{Key: "k", Value: v})
	}
	return v
}

func makeUniqueAttrs(n int) []profiledata.Attribute {
	attrs := make([]profiledata.Attribute, n)
	for i := range n {
		attrs[i] = profiledata.Attribute{
			Key:   attribute.Key(fmt.Sprintf("k%03d", i)),
			Value: attribute.Int64Value(int64(i)),
		}
	}
	return attrs
}

func TestCollectionBoundaryAttributeNormalization(t *testing.T) {
	t.Run("dedup_last_wins_preserves_unit_and_pointer_identity", func(t *testing.T) {
		sharedMap := &profiledata.Mapping{
			Filename: "/bin/app",
			Attributes: []profiledata.Attribute{
				{Key: "dup", Value: attribute.Int64Value(1), Unit: "bytes"},
				{Key: "dup", Value: attribute.Int64Value(2), Unit: "KiBy"},
			},
		}
		sharedLoc := &profiledata.Location{
			Mapping: sharedMap,
			Address: 0x100,
			Attributes: []profiledata.Attribute{
				{Key: "frame", Value: attribute.StringValue("old")},
				{Key: "frame", Value: attribute.StringValue("new")},
			},
		}
		cleanLoc := &profiledata.Location{
			Address:    0x200,
			Attributes: []profiledata.Attribute{{Key: "ok", Value: attribute.StringValue("yes")}},
		}

		// Nested map with duplicate keys and depth > 64 inside Scope, Profile, and Sample.
		dupMap := attribute.MapValue(
			attribute.String("inner", "first"),
			attribute.String("inner", "second"),
		)
		tooDeep := deepNestedMap(70)

		producerSPS := []profiledata.ScopeProfiles{
			{
				Scope: instrumentation.Scope{
					Name: "norm-scope",
					Attributes: attribute.NewSet(
						attribute.KeyValue{Key: "scope.map", Value: dupMap},
						attribute.KeyValue{Key: "scope.deep", Value: tooDeep},
					),
				},
				Profiles: []profiledata.Profile{
					{
						SampleType: profiledata.ValueType{Type: "cpu", Unit: "ns"},
						Attributes: []profiledata.Attribute{
							{Key: "p", Value: attribute.Int64Value(1), Unit: "ms"},
							{Key: "p", Value: attribute.Int64Value(2), Unit: "s"},
							{Key: "nested", Value: dupMap},
							{Key: "deep", Value: tooDeep},
						},
						Samples: []profiledata.Sample{
							{
								Stack:  []*profiledata.Location{sharedLoc, nil, cleanLoc},
								Values: []int64{10},
								Attributes: []profiledata.Attribute{
									{Key: "s", Value: attribute.StringValue("a")},
									{Key: "s", Value: attribute.StringValue("b")},
									{Key: "s.nested", Value: dupMap},
								},
							},
							{
								Stack:  []*profiledata.Location{sharedLoc, cleanLoc},
								Values: []int64{20},
							},
						},
					},
				},
			},
		}

		mr := profile.NewManualReader(profile.WithProducer(&stubProducer{sps: producerSPS}))
		pp := profile.NewProfilerProvider(profile.WithReader(mr))
		t.Cleanup(func() { _ = pp.Shutdown(t.Context()) })

		var rp profiledata.ResourceProfiles
		require.NoError(t, mr.Collect(t.Context(), &rp))
		require.Len(t, rp.ScopeProfiles, 1)

		// Scope.Attributes deduplicated nested maps and capped depth without mutating producer input.
		gotScopeMap, ok := rp.ScopeProfiles[0].Scope.Attributes.Value("scope.map")
		require.True(t, ok)
		assert.Equal(t, []attribute.KeyValue{attribute.String("inner", "second")}, gotScopeMap.AsMap())
		origScopeMap, _ := producerSPS[0].Scope.Attributes.Value("scope.map")
		assert.Len(t, origScopeMap.AsMap(), 2, "producer Scope.Attributes must not be mutated")

		gotProf := rp.ScopeProfiles[0].Profiles[0]
		assert.Zero(t, gotProf.DroppedAttributesCount, "duplicate overwrites must not count as dropped")
		require.Len(t, gotProf.Attributes, 3)
		assert.Equal(t, profiledata.Attribute{
			Key:   "p",
			Value: attribute.Int64Value(2),
			Unit:  "s",
		}, gotProf.Attributes[0])
		assert.Equal(
			t,
			[]attribute.KeyValue{attribute.String("inner", "second")},
			gotProf.Attributes[1].Value.AsMap(),
		)

		// Producer-owned slices and structs must remain completely untouched.
		assert.Len(t, producerSPS[0].Profiles[0].Attributes, 4)
		assert.Len(t, sharedLoc.Attributes, 2)
		assert.Len(t, sharedMap.Attributes, 2)

		// Shared *Location and *Mapping pointers must be cloned once per batch so
		// pointer identity across samples stays intact.
		gotLoc0 := gotProf.Samples[0].Stack[0]
		gotLoc1 := gotProf.Samples[1].Stack[0]
		assert.Same(t, gotLoc0, gotLoc1, "shared modified *Location must be cloned once per batch")
		assert.NotSame(t, sharedLoc, gotLoc0)
		assert.Same(t, gotLoc0.Mapping, gotLoc1.Mapping)
		assert.NotSame(t, sharedMap, gotLoc0.Mapping)
		assert.Equal(t, []profiledata.Attribute{
			{Key: "dup", Value: attribute.Int64Value(2), Unit: "KiBy"},
		}, gotLoc0.Mapping.Attributes)
		assert.Equal(t, []profiledata.Attribute{
			{Key: "frame", Value: attribute.StringValue("new")},
		}, gotLoc0.Attributes)

		// Unmodified cleanLoc must be reused directly without cloning.
		assert.Same(t, cleanLoc, gotProf.Samples[0].Stack[2])
		assert.Nil(t, gotProf.Samples[0].Stack[1])

		// Sample attributes deduplicated.
		require.Len(t, gotProf.Samples[0].Attributes, 2)
		assert.Equal(t, attribute.StringValue("b"), gotProf.Samples[0].Attributes[0].Value)
		assert.Equal(
			t,
			[]attribute.KeyValue{attribute.String("inner", "second")},
			gotProf.Samples[0].Attributes[1].Value.AsMap(),
		)
	})

	t.Run("attribute_count_limit_128_and_dropped_counter", func(t *testing.T) {
		// 130 attributes with 2 duplicates = 128 unique -> 0 dropped.
		exact128 := append(makeUniqueAttrs(128),
			profiledata.Attribute{Key: "k000", Value: attribute.Int64Value(999)},
			profiledata.Attribute{Key: "k001", Value: attribute.Int64Value(888)},
		)
		// 131 unique attributes -> 128 kept, 3 dropped.
		unique131 := makeUniqueAttrs(131)
		// 130 attributes with 1 duplicate = 129 unique -> 128 kept, 1 dropped (+ existing counter).
		dup129 := append(makeUniqueAttrs(129),
			profiledata.Attribute{Key: "k010", Value: attribute.Int64Value(777)},
		)
		// Single attribute with nested duplicate map (len == 1 path) and >8 unique clean attrs with 1 nested map.
		oneNested := []profiledata.Attribute{
			{
				Key: "m",
				Value: attribute.MapValue(
					attribute.String("x", "1"),
					attribute.String("x", "2"),
				),
			},
		}
		tenWithNested := append(makeUniqueAttrs(9), oneNested...)
		tenClean := makeUniqueAttrs(10)

		producerSPS := []profiledata.ScopeProfiles{
			{
				Scope: instrumentation.Scope{Name: "limits"},
				Profiles: []profiledata.Profile{
					{
						SampleType: profiledata.ValueType{Type: "samples", Unit: "count"},
						Attributes: exact128,
						Samples: []profiledata.Sample{
							{Values: []int64{1}, Attributes: unique131},
							{Values: []int64{2}, Attributes: oneNested},
							{Values: []int64{3}, Attributes: tenWithNested},
							{Values: []int64{4}, Attributes: tenClean},
						},
					},
					{
						SampleType:             profiledata.ValueType{Type: "samples", Unit: "count"},
						DroppedAttributesCount: 5,
						Attributes:             unique131,
					},
					{
						SampleType:             profiledata.ValueType{Type: "samples", Unit: "count"},
						DroppedAttributesCount: math.MaxUint32,
						Attributes:             dup129,
					},
				},
			},
		}

		// Verify through PeriodicReader export path as well.
		exp := &recordingExporter{}
		pr := profile.NewPeriodicReader(
			exp,
			profile.WithInterval(time.Hour),
			profile.WithProducer(&stubProducer{sps: producerSPS}),
		)
		pp := profile.NewProfilerProvider(profile.WithReader(pr))
		t.Cleanup(func() { _ = pp.Shutdown(t.Context()) })

		require.NoError(t, pp.ForceFlush(t.Context()))
		require.Equal(t, 1, exp.count())

		profs := exp.exported[0].ScopeProfiles[0].Profiles
		require.Len(t, profs, 3)

		// Profile 0: 128 unique after dedup -> 0 dropped.
		assert.Len(t, profs[0].Attributes, 128)
		assert.Equal(t, uint32(0), profs[0].DroppedAttributesCount)
		assert.Equal(t, int64(999), profs[0].Attributes[0].Value.AsInt64())

		// Sample 0: truncated to 128 silently.
		assert.Len(t, profs[0].Samples[0].Attributes, 128)
		// Sample 1: single nested map deduplicated.
		assert.Equal(
			t,
			[]attribute.KeyValue{attribute.String("x", "2")},
			profs[0].Samples[1].Attributes[0].Value.AsMap(),
		)
		// Sample 2: >8 unique attrs with 1 nested map deduplicated.
		assert.Equal(
			t,
			[]attribute.KeyValue{attribute.String("x", "2")},
			profs[0].Samples[2].Attributes[9].Value.AsMap(),
		)
		// Sample 3: >8 unique clean scalar attrs kept intact.
		assert.Len(t, profs[0].Samples[3].Attributes, 10)

		// Profile 1: 5 existing + 3 truncated = 8.
		assert.Len(t, profs[1].Attributes, 128)
		assert.Equal(t, uint32(8), profs[1].DroppedAttributesCount)

		// Profile 2: saturates at math.MaxUint32 without wrapping.
		assert.Len(t, profs[2].Attributes, 128)
		assert.Equal(t, uint32(math.MaxUint32), profs[2].DroppedAttributesCount)
	})
}
