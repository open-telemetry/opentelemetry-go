// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package trace

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTraceStateParse_AllBytesAndErrorPrecedence(t *testing.T) {
	isLower := func(b byte) bool { return b >= 'a' && b <= 'z' }
	isDigit := func(b byte) bool { return b >= '0' && b <= '9' }
	isKeyRem := func(b byte) bool {
		return isLower(b) || isDigit(b) || b == '_' || b == '-' || b == '*' || b == '/'
	}
	isValChar := func(b byte) bool { return b >= 0x20 && b <= 0x7e && b != ',' && b != '=' }
	isValLast := func(b byte) bool { return b >= 0x21 && b <= 0x7e && b != ',' && b != '=' }

	t.Run("all_256_bytes_validation", func(t *testing.T) {
		var zero TraceState
		for b := range 256 {
			c := byte(b)
			s := string([]byte{c})

			// Simple key first char (via Insert so OWS/delimiters are not stripped).
			_, err := zero.Insert(s+"a", "1")
			assert.Equal(t, isLower(c), err == nil, "simple key first byte 0x%02x", b)

			// Simple key remain char (exclude '@' which creates tenant@system).
			if c != '@' {
				_, err = zero.Insert("a"+s, "1")
				assert.Equal(t, isKeyRem(c), err == nil, "simple key remain byte 0x%02x", b)
			}

			// Tenant first char (exclude '@').
			if c != '@' {
				_, err = zero.Insert(s+"a@sys", "1")
				assert.Equal(t, isLower(c) || isDigit(c), err == nil, "tenant first byte 0x%02x", b)
			}

			// System first char (exclude '@').
			if c != '@' {
				_, err = zero.Insert("ten@"+s+"a", "1")
				assert.Equal(t, isLower(c), err == nil, "system first byte 0x%02x", b)
			}

			// Value middle char.
			_, err = zero.Insert("k", "a"+s+"z")
			assert.Equal(t, isValChar(c), err == nil, "value middle byte 0x%02x", b)

			// Value last char.
			_, err = zero.Insert("k", "a"+s)
			assert.Equal(t, isValLast(c), err == nil, "value last byte 0x%02x", b)
		}
	})

	t.Run("boundary_lengths", func(t *testing.T) {
		maxSimpleKey := "a" + strings.Repeat("b", 255)
		ts, err := ParseTraceState(maxSimpleKey + "=" + strings.Repeat("x", 256))
		require.NoError(t, err)
		assert.Equal(t, strings.Repeat("x", 256), ts.Get(maxSimpleKey))

		_, err = ParseTraceState(maxSimpleKey + "c=1")
		assert.ErrorIs(t, err, errInvalidMember)

		_, err = ParseTraceState("a=" + strings.Repeat("x", 257))
		assert.ErrorIs(t, err, errInvalidMember)

		maxTenantKey := "0" + strings.Repeat("t", 240) + "@a" + strings.Repeat("s", 13)
		ts, err = ParseTraceState(maxTenantKey + "=ok")
		require.NoError(t, err)
		assert.Equal(t, "ok", ts.Get(maxTenantKey))

		_, err = ParseTraceState("0" + strings.Repeat("t", 241) + "@a=ok")
		assert.ErrorIs(t, err, errInvalidMember)

		_, err = ParseTraceState("0@a" + strings.Repeat("s", 14) + "=ok")
		assert.ErrorIs(t, err, errInvalidMember)
	})

	t.Run("error_precedence_and_raw_member_formatting", func(t *testing.T) {
		base32 := maxMembers.String()

		// Missing '=' delimiter preserves raw untrimmed member text.
		_, err := ParseTraceState("  missing_delimiter")
		require.ErrorIs(t, err, errInvalidMember)
		assert.Equal(t, "failed to parse tracestate: invalid tracestate list-member:   missing_delimiter", err.Error())

		// 33rd member invalid -> errInvalidMember (not errMemberNumber).
		_, err = ParseTraceState(base32 + ",  INVALID=1")
		require.ErrorIs(t, err, errInvalidMember)
		assert.Equal(t, "failed to parse tracestate: invalid tracestate list-member:   INVALID=1", err.Error())

		// 33rd member duplicate of 1st -> errDuplicate (not errMemberNumber).
		_, err = ParseTraceState(base32 + ",key1=new")
		require.ErrorIs(t, err, errDuplicate)
		assert.Equal(t, "failed to parse tracestate: duplicate list-member in tracestate", err.Error())

		// 33rd member valid & unique -> errMemberNumber.
		_, err = ParseTraceState(base32 + ",key33=v33")
		require.ErrorIs(t, err, errMemberNumber)
		assert.Equal(t, "failed to parse tracestate: too many list-members in tracestate", err.Error())

		// 32 members with interleaved and trailing OWS-only segments -> valid.
		ts, err := ParseTraceState(" , \t , " + base32 + ", \t , ")
		require.NoError(t, err)
		assert.Equal(t, maxMembers, ts)

		// OWS-only with multiple commas -> empty zero TraceState.
		empty, err := ParseTraceState(" , \t ,  ")
		require.NoError(t, err)
		assert.Equal(t, TraceState{}, empty)
	})
}

func TestTraceStateDeleteAndInsert_EdgeCases(t *testing.T) {
	// Deleting from empty returns empty.
	assert.Equal(t, 0, (TraceState{}).Delete("k").Len())

	// Deleting the only member yields an empty TraceState without mutating the original.
	single, err := ParseTraceState("only=1")
	require.NoError(t, err)
	afterDel := single.Delete("only")
	assert.Equal(t, 0, afterDel.Len())
	assert.Empty(t, afterDel.String())
	assert.Empty(t, afterDel.Get("only"))
	assert.Equal(t, "1", single.Get("only"))

	// Delete first, middle, last, and absent on 32-member TraceState.
	assert.Equal(t, 31, maxMembers.Delete("key1").Len())
	assert.Empty(t, maxMembers.Delete("key1").Get("key1"))
	assert.Equal(t, 31, maxMembers.Delete("key16").Len())
	assert.Empty(t, maxMembers.Delete("key16").Get("key16"))
	assert.Equal(t, 31, maxMembers.Delete("key32").Len())
	assert.Empty(t, maxMembers.Delete("key32").Get("key32"))
	assert.Equal(t, maxMembers, maxMembers.Delete("missing"))

	// Insert same head key+value returns equal TraceState and keeps original intact.
	same, err := maxMembers.Insert("key1", "value1")
	require.NoError(t, err)
	assert.Equal(t, maxMembers, same)

	// Insert same head key with new value updates value without mutating original.
	updated, err := maxMembers.Insert("key1", "updated")
	require.NoError(t, err)
	assert.Equal(t, "updated", updated.Get("key1"))
	assert.Equal(t, "value1", maxMembers.Get("key1"))
	assert.Equal(t, 32, updated.Len())

	// Insert existing last key moves it to front without dropping any member.
	moved, err := maxMembers.Insert("key32", "moved")
	require.NoError(t, err)
	assert.Equal(t, 32, moved.Len())
	assert.Equal(t, "moved", moved.Get("key32"))
	assert.Equal(t, "value1", moved.Get("key1"))
	assert.True(t, strings.HasPrefix(moved.String(), "key32=moved,key1=value1,"))
}

func TestParseTraceState_BoundedAllocs(t *testing.T) {
	max32 := maxMembers.String()
	tooMany33 := max32 + ",key33=v33"
	for _, tc := range []struct {
		name      string
		in        string
		wantErr   bool
		maxAllocs float64
	}{
		{
			name:      "three_keys",
			in:        "some-key-name/one=someValue1,some-key-name/two=someValue2,some-key-name/three=someValue3",
			maxAllocs: 1,
		},
		{
			name:      "five_members",
			in:        "foo=1,bar=2,rojo=1,congo=2,baz=3",
			maxAllocs: 1,
		},
		{
			name:      "maximum_32_members",
			in:        max32,
			maxAllocs: 1,
		},
		{
			name:      "too_many_33_members",
			in:        tooMany33,
			wantErr:   true,
			maxAllocs: 0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(20, func() {
				ts, err := ParseTraceState(tc.in)
				if tc.wantErr {
					if err == nil {
						t.Fatalf("ParseTraceState(%s) expected error", tc.name)
					}
					return
				}
				if err != nil || ts.Len() == 0 {
					t.Fatalf("ParseTraceState(%s) len=%d err=%v", tc.name, ts.Len(), err)
				}
			})
			assert.LessOrEqual(t, allocs, tc.maxAllocs,
				"ParseTraceState(%s) allocated %.1f times, want <= %.1f", tc.name, allocs, tc.maxAllocs)
		})
	}
}

var sinkTS TraceState

func TestTraceStateDeleteAndInsert_ZeroAllocNoOp(t *testing.T) {
	single, err := ParseTraceState("only=1")
	require.NoError(t, err)

	t.Run("delete_absent_key", func(t *testing.T) {
		allocs := testing.AllocsPerRun(20, func() {
			sinkTS = maxMembers.Delete("absent")
			if sinkTS.Len() != maxListMembers {
				t.Fatalf("Delete(absent) len=%d", sinkTS.Len())
			}
		})
		assert.Zero(t, allocs)
	})

	t.Run("delete_only_member", func(t *testing.T) {
		allocs := testing.AllocsPerRun(20, func() {
			sinkTS = single.Delete("only")
			if sinkTS.Len() != 0 {
				t.Fatalf("Delete(only) len=%d", sinkTS.Len())
			}
		})
		assert.Zero(t, allocs)
	})

	t.Run("insert_unchanged_head", func(t *testing.T) {
		allocs := testing.AllocsPerRun(20, func() {
			var err error
			sinkTS, err = maxMembers.Insert("key1", "value1")
			if err != nil || sinkTS.Len() != maxListMembers {
				t.Fatalf("Insert(head) len=%d err=%v", sinkTS.Len(), err)
			}
		})
		assert.Zero(t, allocs)
	})
}

func BenchmarkParseTraceStateScaled(b *testing.B) {
	makeHeader := func(n int) string {
		parts := make([]string, n)
		for i := range n {
			parts[i] = fmt.Sprintf("vendor-%02d@tenant=val-%02d-abcdef123456", i+1, i+1)
		}
		return strings.Join(parts, ",")
	}
	for _, tc := range []struct {
		name    string
		in      string
		wantErr bool
	}{
		{name: "1_member", in: makeHeader(1)},
		{name: "3_members", in: makeHeader(3)},
		{name: "8_members", in: makeHeader(8)},
		{name: "32_members", in: makeHeader(32)},
		{name: "33_members_err", in: makeHeader(33), wantErr: true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				_, err := ParseTraceState(tc.in)
				if (err != nil) != tc.wantErr {
					b.Fatalf("ParseTraceState(%s) err=%v wantErr=%v", tc.name, err, tc.wantErr)
				}
			}
		})
	}
}

func BenchmarkTraceStateDelete(b *testing.B) {
	single, err := ParseTraceState("only=1")
	require.NoError(b, err)

	b.Run("absent_32_members", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			sinkTS = maxMembers.Delete("absent")
		}
	})
	b.Run("hit_middle_32_members", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			sinkTS = maxMembers.Delete("key16")
		}
	})
	b.Run("delete_only_member", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			sinkTS = single.Delete("only")
		}
	})
}
