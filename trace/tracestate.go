// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package trace

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	maxListMembers = 32

	listDelimiters  = ","
	memberDelimiter = "="

	errInvalidKey    errorConst = "invalid tracestate key"
	errInvalidValue  errorConst = "invalid tracestate value"
	errInvalidMember errorConst = "invalid tracestate list-member"
	errMemberNumber  errorConst = "too many list-members in tracestate"
	errDuplicate     errorConst = "duplicate list-member in tracestate"
)

var (
	errParseDuplicate    = fmt.Errorf("failed to parse tracestate: %w", errDuplicate)
	errParseMemberNumber = fmt.Errorf("failed to parse tracestate: %w", errMemberNumber)
)

type member struct {
	Key   string
	Value string
}

// validKeyRemainChar reports whether a byte is allowed after the first
// character of a W3C Trace Context key part: lcalpha / DIGIT / "_" / "-" / "*" / "/".
var validKeyRemainChar = [256]bool{
	'*': true, '-': true, '/': true,
	'0': true, '1': true, '2': true, '3': true, '4': true,
	'5': true, '6': true, '7': true, '8': true, '9': true,
	'_': true,
	'a': true, 'b': true, 'c': true, 'd': true, 'e': true,
	'f': true, 'g': true, 'h': true, 'i': true, 'j': true,
	'k': true, 'l': true, 'm': true, 'n': true, 'o': true,
	'p': true, 'q': true, 'r': true, 's': true, 't': true,
	'u': true, 'v': true, 'w': true, 'x': true, 'y': true,
	'z': true,
}

// validValueChar reports whether a byte is a W3C Trace Context value chr:
// %x20-2B / %x2D-3C / %x3E-7E (printable ASCII excluding ',' and '=').
var validValueChar = [256]bool{
	0x20: true, 0x21: true, 0x22: true, 0x23: true, 0x24: true, 0x25: true,
	0x26: true, 0x27: true, 0x28: true, 0x29: true, 0x2a: true, 0x2b: true,
	0x2d: true, 0x2e: true, 0x2f: true, 0x30: true, 0x31: true, 0x32: true,
	0x33: true, 0x34: true, 0x35: true, 0x36: true, 0x37: true, 0x38: true,
	0x39: true, 0x3a: true, 0x3b: true, 0x3c: true, 0x3e: true, 0x3f: true,
	0x40: true, 0x41: true, 0x42: true, 0x43: true, 0x44: true, 0x45: true,
	0x46: true, 0x47: true, 0x48: true, 0x49: true, 0x4a: true, 0x4b: true,
	0x4c: true, 0x4d: true, 0x4e: true, 0x4f: true, 0x50: true, 0x51: true,
	0x52: true, 0x53: true, 0x54: true, 0x55: true, 0x56: true, 0x57: true,
	0x58: true, 0x59: true, 0x5a: true, 0x5b: true, 0x5c: true, 0x5d: true,
	0x5e: true, 0x5f: true, 0x60: true, 0x61: true, 0x62: true, 0x63: true,
	0x64: true, 0x65: true, 0x66: true, 0x67: true, 0x68: true, 0x69: true,
	0x6a: true, 0x6b: true, 0x6c: true, 0x6d: true, 0x6e: true, 0x6f: true,
	0x70: true, 0x71: true, 0x72: true, 0x73: true, 0x74: true, 0x75: true,
	0x76: true, 0x77: true, 0x78: true, 0x79: true, 0x7a: true, 0x7b: true,
	0x7c: true, 0x7d: true, 0x7e: true,
}

// based on the W3C Trace Context specification
//
//	value    = (0*255(chr)) nblk-chr
//	nblk-chr = %x21-2B / %x2D-3C / %x3E-7E
//	chr      = %x20 / nblk-chr
//
// see https://www.w3.org/TR/trace-context-1/#value
func checkValue(val string) bool {
	n := len(val)
	if n == 0 || n > 256 {
		return false
	}
	last := val[n-1]
	if last == ' ' || !validValueChar[last] {
		return false
	}
	for i := range n - 1 {
		if !validValueChar[val[i]] {
			return false
		}
	}
	return true
}

func checkKeyRemain(key string) bool {
	for i := range len(key) {
		if !validKeyRemainChar[key[i]] {
			return false
		}
	}
	return true
}

// according to
//
//	simple-key = lcalpha (0*255( lcalpha / DIGIT / "_" / "-"/ "*" / "/" ))
//	system-id = lcalpha (0*13( lcalpha / DIGIT / "_" / "-"/ "*" / "/" ))
//
// param n is remain part length, should be 255 in simple-key or 13 in system-id.
func checkKeyPart(key string, n int) bool {
	if key == "" || len(key)-1 > n {
		return false
	}
	first := key[0]
	return first >= 'a' && first <= 'z' && checkKeyRemain(key[1:])
}

func isAlphaNumASCII(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

// according to
//
//	tenant-id = ( lcalpha / DIGIT ) 0*240( lcalpha / DIGIT / "_" / "-"/ "*" / "/" )
//
// param n is remain part length, should be 240 exactly.
func checkKeyTenant(key string, n int) bool {
	if key == "" || len(key)-1 > n {
		return false
	}
	return isAlphaNumASCII(key[0]) && checkKeyRemain(key[1:])
}

// based on the W3C Trace Context specification
//
//	key = simple-key / multi-tenant-key
//	simple-key = lcalpha (0*255( lcalpha / DIGIT / "_" / "-"/ "*" / "/" ))
//	multi-tenant-key = tenant-id "@" system-id
//	tenant-id = ( lcalpha / DIGIT ) (0*240( lcalpha / DIGIT / "_" / "-"/ "*" / "/" ))
//	system-id = lcalpha (0*13( lcalpha / DIGIT / "_" / "-"/ "*" / "/" ))
//	lcalpha    = %x61-7A ; a-z
//
// see https://www.w3.org/TR/trace-context-1/#tracestate-header.
func checkKey(key string) bool {
	tenant, system, ok := strings.Cut(key, "@")
	if !ok {
		return checkKeyPart(key, 255)
	}
	return checkKeyTenant(tenant, 240) && checkKeyPart(system, 13)
}

func newMember(key, value string) (member, error) {
	if !checkKey(key) {
		return member{}, errInvalidKey
	}
	if !checkValue(value) {
		return member{}, errInvalidValue
	}
	return member{Key: key, Value: value}, nil
}

// String encodes member into a string compliant with the W3C Trace Context
// specification.
func (m member) String() string {
	return m.Key + "=" + m.Value
}

// TraceState provides additional vendor-specific trace identification
// information across different distributed tracing systems. It represents an
// immutable list consisting of key/value pairs, each pair is referred to as a
// list-member.
//
// TraceState conforms to the W3C Trace Context specification
// (https://www.w3.org/TR/trace-context-1). All operations that create or copy
// a TraceState do so by validating all input and will only produce TraceState
// that conform to the specification. Specifically, this means that all
// list-member's key/value pairs are valid, no duplicate list-members exist,
// and the maximum number of list-members (32) is not exceeded.
type TraceState struct { //nolint:revive // revive complains about stutter of `trace.TraceState`
	// list is the members in order.
	list []member
}

var _ json.Marshaler = TraceState{}

// ParseTraceState attempts to decode a TraceState from the passed
// string. It returns an error if the input is invalid according to the W3C
// Trace Context specification.
func ParseTraceState(ts string) (TraceState, error) {
	if ts == "" {
		return TraceState{}, nil
	}
	raw, rest, hasMore := strings.Cut(ts, listDelimiters)
	if !hasMore {
		m, ok, err := parseMemberRaw(raw)
		if err != nil {
			return TraceState{}, err
		}
		if !ok {
			return TraceState{}, nil
		}
		return TraceState{list: []member{m}}, nil
	}
	return parseTraceStateMulti(raw, rest)
}

func parseMemberRaw(raw string) (member, bool, error) {
	trimmed := trimLeftOWS(raw)
	if trimmed == "" {
		return member{}, false, nil
	}
	key, val, ok := strings.Cut(trimmed, memberDelimiter)
	if !ok {
		return member{}, false, fmt.Errorf("failed to parse tracestate: %w: %s", errInvalidMember, raw)
	}
	val = trimRightOWS(val)
	if !checkKey(key) || !checkValue(val) {
		return member{}, false, fmt.Errorf("failed to parse tracestate: %w: %s", errInvalidMember, raw)
	}
	return member{Key: key, Value: val}, true, nil
}

func parseTraceStateMulti(raw, ts string) (TraceState, error) {
	var members [maxListMembers]member
	n := 0
	for {
		m, ok, err := parseMemberRaw(raw)
		if err != nil {
			return TraceState{}, err
		}
		if ok {
			// maxListMembers is 32, so a linear scan avoids allocating a deduplication map.
			for i := range n {
				if members[i].Key == m.Key {
					return TraceState{}, errParseDuplicate
				}
			}
			if n == maxListMembers {
				return TraceState{}, errParseMemberNumber
			}
			members[n] = m
			n++
		}
		if ts == "" {
			break
		}
		raw, ts, _ = strings.Cut(ts, listDelimiters)
	}

	if n == 0 {
		return TraceState{}, nil
	}
	list := make([]member, n)
	copy(list, members[:n])
	return TraceState{list: list}, nil
}

// MarshalJSON marshals the TraceState into JSON.
func (ts TraceState) MarshalJSON() ([]byte, error) {
	return json.Marshal(ts.String())
}

// String encodes the TraceState into a string compliant with the W3C
// Trace Context specification. The returned string will be invalid if the
// TraceState contains any invalid members.
func (ts TraceState) String() string {
	if len(ts.list) == 0 {
		return ""
	}
	var n int
	n += len(ts.list)     // member delimiters: '='
	n += len(ts.list) - 1 // list delimiters: ','
	for _, mem := range ts.list {
		n += len(mem.Key)
		n += len(mem.Value)
	}

	var sb strings.Builder
	sb.Grow(n)
	_, _ = sb.WriteString(ts.list[0].Key)
	_ = sb.WriteByte('=')
	_, _ = sb.WriteString(ts.list[0].Value)
	for i := 1; i < len(ts.list); i++ {
		_ = sb.WriteByte(listDelimiters[0])
		_, _ = sb.WriteString(ts.list[i].Key)
		_ = sb.WriteByte('=')
		_, _ = sb.WriteString(ts.list[i].Value)
	}
	return sb.String()
}

// Get returns the value paired with key from the corresponding TraceState
// list-member if it exists, otherwise an empty string is returned.
func (ts TraceState) Get(key string) string {
	for _, member := range ts.list {
		if member.Key == key {
			return member.Value
		}
	}

	return ""
}

// Walk walks all key value pairs in the TraceState by calling f
// Iteration stops if f returns false.
func (ts TraceState) Walk(f func(key, value string) bool) {
	for _, m := range ts.list {
		if !f(m.Key, m.Value) {
			break
		}
	}
}

// Insert adds a new list-member defined by the key/value pair to the
// TraceState. If a list-member already exists for the given key, that
// list-member's value is updated. The new or updated list-member is always
// moved to the beginning of the TraceState as specified by the W3C Trace
// Context specification.
//
// If key or value are invalid according to the W3C Trace Context
// specification an error is returned with the original TraceState.
//
// If adding a new list-member means the TraceState would have more members
// than is allowed, the new list-member will be inserted and the right-most
// list-member will be dropped in the returned TraceState.
func (ts TraceState) Insert(key, value string) (TraceState, error) {
	m, err := newMember(key, value)
	if err != nil {
		return ts, err
	}
	n := len(ts.list)
	found := n
	for i := range ts.list {
		if ts.list[i].Key == key {
			found = i
			break
		}
	}
	if found == 0 && n > 0 && ts.list[0].Value == value {
		return ts, nil
	}
	cTS := TraceState{}
	if found == n && n < maxListMembers {
		cTS.list = make([]member, n+1)
	} else {
		cTS.list = make([]member, n)
	}
	cTS.list[0] = m
	// When the number of members exceeds capacity, drop the "right-most".
	copy(cTS.list[1:], ts.list[0:found])
	if found < n {
		copy(cTS.list[1+found:], ts.list[found+1:])
	}
	return cTS, nil
}

// Delete returns a copy of the TraceState with the list-member identified by
// key removed.
func (ts TraceState) Delete(key string) TraceState {
	for i := range ts.list {
		if ts.list[i].Key != key {
			continue
		}
		if len(ts.list) == 1 {
			return TraceState{}
		}
		members := make([]member, len(ts.list)-1)
		copy(members, ts.list[:i])
		copy(members[i:], ts.list[i+1:])
		return TraceState{list: members}
	}
	return ts
}

// Len returns the number of list-members in the TraceState.
func (ts TraceState) Len() int {
	return len(ts.list)
}

func trimLeftOWS(s string) string {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return s[i:]
}

func trimRightOWS(s string) string {
	i := len(s)
	for i > 0 && (s[i-1] == ' ' || s[i-1] == '\t') {
		i--
	}
	return s[:i]
}
