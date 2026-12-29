// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package processcontext

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
	"google.golang.org/protobuf/proto"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
)

func makeResource(t *testing.T, attrs ...attribute.KeyValue) *resource.Resource {
	t.Helper()
	r, err := resource.New(t.Context(), resource.WithAttributes(attrs...))
	require.NoError(t, err)
	return r
}

// readTS reads MonotonicPublishedAtNs from a live mapping without going
// through Shutdown (so the memory is still mapped).
func readTS(mem []byte) uint64 {
	return atomic.LoadUint64((*uint64)(unsafe.Pointer(&mem[offTimestamp])))
}

// readPayload returns a copy of the payload bytes from a live publisher.
func readPayload(p *publisher) []byte {
	sz := int(binary.NativeEndian.Uint32(p.headerMem[offPayloadSz:]))
	var src []byte
	if p.payloadMem != nil {
		src = p.payloadMem[:sz]
	} else {
		src = p.headerMem[headerSize : headerSize+sz]
	}
	out := make([]byte, sz)
	copy(out, src)
	return out
}

func TestNewPublisherSuccess(t *testing.T) {
	r := makeResource(t, attribute.String("service.name", "test"))
	opt := &noopOption{}

	tests := []struct {
		name  string
		opts  []Option
		check func(t *testing.T)
	}{
		{name: "no options"},
		{
			name: "with option",
			opts: []Option{opt},
			check: func(t *testing.T) {
				assert.True(t, opt.applied, "option must be applied via newConfig")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pub, err := NewPublisher(r, tt.opts...)
			require.NoError(t, err)
			require.NotNil(t, pub)
			if tt.check != nil {
				tt.check(t)
			}
			assert.NoError(t, pub.Shutdown(t.Context()))
		})
	}
}

func TestPublisherMappingDiscoverable(t *testing.T) {
	r := makeResource(t, attribute.String("service.name", "discoverable"))
	pub, err := NewPublisher(r)
	require.NoError(t, err)

	found := mappingInMaps()
	assert.NoError(t, pub.Shutdown(t.Context()))
	assert.True(t, found, "OTEL_CTX mapping should appear in /proc/self/maps")
}

func TestPublisherShutdownRemovesMapping(t *testing.T) {
	r := makeResource(t, attribute.String("service.name", "removable"))
	pub, err := NewPublisher(r)
	require.NoError(t, err)
	require.True(t, mappingInMaps(), "mapping must be present before Shutdown")

	require.NoError(t, pub.Shutdown(t.Context()))
	assert.False(t, mappingInMaps(), "mapping must be absent after Shutdown")
}

func TestPublisherHeader(t *testing.T) {
	tests := []struct {
		name  string
		check func(t *testing.T, pub *publisher, r *resource.Resource)
	}{
		{
			name: "signature",
			check: func(t *testing.T, pub *publisher, _ *resource.Resource) {
				assert.Equal(t, []byte("OTEL_CTX"), pub.headerMem[0:8])
			},
		},
		{
			name: "version",
			check: func(t *testing.T, pub *publisher, _ *resource.Resource) {
				assert.Equal(t, uint32(2), binary.NativeEndian.Uint32(pub.headerMem[offVersion:]))
			},
		},
		{
			name: "payload pointer points into mapping",
			check: func(t *testing.T, pub *publisher, _ *resource.Resource) {
				hdr := pub.headerMem
				payloadPtr := binary.NativeEndian.Uint64(hdr[offPayloadPtr:])
				hdrStart := uint64(uintptr(unsafe.Pointer(&hdr[0])))
				hdrEnd := hdrStart + uint64(len(hdr))

				// Small resource: payload fits inline, so PayloadPtr is within the header page.
				assert.GreaterOrEqual(t, payloadPtr, hdrStart+headerSize)
				assert.Less(t, payloadPtr, hdrEnd)
			},
		},
		{
			name: "payload size matches encoded",
			check: func(t *testing.T, pub *publisher, r *resource.Resource) {
				expected, err := encodeProcessContext(r)
				require.NoError(t, err)
				sz := binary.NativeEndian.Uint32(pub.headerMem[offPayloadSz:])
				assert.Equal(t, uint32(len(expected)), sz)
				assert.Equal(t, expected, readPayload(pub))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := makeResource(t, attribute.String("service.name", "header-test"))
			pub, err := NewPublisher(r)
			require.NoError(t, err)
			defer pub.Shutdown(t.Context()) //nolint:errcheck

			tt.check(t, pub.impl, r)
		})
	}
}

func TestPublisherTimestampNonZero(t *testing.T) {
	r := makeResource(t, attribute.String("k", "v"))
	before := monotonicNs()
	pub, err := NewPublisher(r)
	require.NoError(t, err)
	defer pub.Shutdown(t.Context()) //nolint:errcheck

	ts := readTS(pub.impl.headerMem)
	after := monotonicNs()
	assert.GreaterOrEqual(t, ts, before, "timestamp must not predate publisher creation")
	assert.LessOrEqual(t, ts, after, "timestamp must not exceed current time")
}

func TestPublisherUpdate(t *testing.T) {
	r1 := makeResource(t, attribute.String("service.name", "v1"))
	pub, err := NewPublisher(r1)
	require.NoError(t, err)
	defer pub.Shutdown(t.Context()) //nolint:errcheck

	ts1 := readTS(pub.impl.headerMem)

	r2 := makeResource(t, attribute.String("service.name", "v2"))
	require.NoError(t, pub.Update(r2))

	ts2 := readTS(pub.impl.headerMem)
	assert.Greater(t, ts2, ts1, "timestamp must increase on update")

	expected, err := encodeProcessContext(r2)
	require.NoError(t, err)
	sz := binary.NativeEndian.Uint32(pub.impl.headerMem[offPayloadSz:])
	assert.Equal(t, uint32(len(expected)), sz)
	assert.Equal(t, expected, readPayload(pub.impl))
}

func TestPublisherTimestampStrictlyIncreasing(t *testing.T) {
	r := makeResource(t, attribute.String("k", "v"))
	pub, err := NewPublisher(r)
	require.NoError(t, err)
	defer pub.Shutdown(t.Context()) //nolint:errcheck

	prev := readTS(pub.impl.headerMem)
	for i := range 20 {
		require.NoError(t, pub.Update(r))
		ts := readTS(pub.impl.headerMem)
		assert.Greater(t, ts, prev, "iteration %d: timestamp must be strictly increasing", i)
		prev = ts
	}
}

// TestPublisherPayloadSpill verifies that when the updated payload no longer
// fits inline in the header page the publisher spills it to a separate mapping
// while keeping the header mapping address stable.
func TestPublisherPayloadSpill(t *testing.T) {
	r1 := makeResource(t, attribute.String("k", "v"))
	pub, err := NewPublisher(r1)
	require.NoError(t, err)
	defer pub.Shutdown(t.Context()) //nolint:errcheck

	headerAddr := uintptr(unsafe.Pointer(&pub.impl.headerMem[0]))
	assert.Nil(t, pub.impl.payloadMem, "initially no separate payload mapping")

	// Build a resource whose encoded payload exceeds the inline area.
	r2 := spillResource(t)
	payload2, encErr := encodeProcessContext(r2)
	require.NoError(t, encErr)
	require.Greater(t, headerSize+len(payload2), len(pub.impl.headerMem),
		"payload must exceed the inline area")

	require.NoError(t, pub.Update(r2))

	// Header mapping address must be unchanged.
	assert.Equal(t, headerAddr, uintptr(unsafe.Pointer(&pub.impl.headerMem[0])),
		"header mapping address must remain stable after payload spill")

	// A separate payload mapping must now exist.
	require.NotNil(t, pub.impl.payloadMem, "payload must spill to a separate mapping")
	assert.GreaterOrEqual(t, len(pub.impl.payloadMem), len(payload2))

	// PayloadPtr must point into the separate payload mapping.
	payloadPtr := binary.NativeEndian.Uint64(pub.impl.headerMem[offPayloadPtr:])
	pmStart := uint64(uintptr(unsafe.Pointer(&pub.impl.payloadMem[0])))
	pmEnd := pmStart + uint64(len(pub.impl.payloadMem))
	assert.GreaterOrEqual(t, payloadPtr, pmStart)
	assert.Less(t, payloadPtr, pmEnd)

	assert.NotZero(t, readTS(pub.impl.headerMem))
	got := binary.NativeEndian.Uint32(pub.impl.headerMem[offPayloadSz:])
	assert.Equal(t, uint32(len(payload2)), got)
}

func TestPublisherShutdownIdempotent(t *testing.T) {
	r := makeResource(t, attribute.String("k", "v"))
	pub, err := NewPublisher(r)
	require.NoError(t, err)

	assert.NoError(t, pub.Shutdown(t.Context()))
	// Second Shutdown must not panic or error.
	assert.NoError(t, pub.Shutdown(t.Context()))
}

func TestPublisherUpdateAfterShutdown(t *testing.T) {
	r := makeResource(t, attribute.String("k", "v"))
	pub, err := NewPublisher(r)
	require.NoError(t, err)
	require.NoError(t, pub.Shutdown(t.Context()))

	assert.Error(t, pub.Update(r))
}

func TestPageAlign(t *testing.T) {
	page := pageAlign(1)
	assert.Positive(t, page)

	// Result must be a multiple of the system page size.
	sysPage := unix.Getpagesize()
	assert.Equal(t, 0, page%sysPage, "result must be page-aligned")

	// Already-aligned value should not change.
	assert.Equal(t, page, pageAlign(page))
}

func TestMonotonicNs(t *testing.T) {
	ts := monotonicNs()
	assert.NotZero(t, ts, "monotonicNs must return a non-zero value")

	ts2 := monotonicNs()
	assert.GreaterOrEqual(t, ts2, ts, "subsequent calls must not go backward")
}

func TestAtomicStore64(t *testing.T) {
	mem := make([]byte, 64)
	atomicStore64(mem, 16, 0xDEADBEEFCAFEBABE)
	got := binary.NativeEndian.Uint64(mem[16:])
	assert.Equal(t, uint64(0xDEADBEEFCAFEBABE), got)
}

// TestPrctlSetVMANameFuncError calls the real prctl hook on a region that is
// no longer mapped, which the kernel must reject.
func TestPrctlSetVMANameFuncError(t *testing.T) {
	mem, err := unix.Mmap(-1, 0, pageAlign(1), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANONYMOUS)
	require.NoError(t, err)
	require.NoError(t, unix.Munmap(mem))

	name := []byte("OTEL_CTX\x00")
	assert.Error(t, prctlSetVMANameFunc(unsafe.Pointer(&mem[0]), uintptr(len(mem)), &name[0]))
}

func TestInvalidateTimestamp(t *testing.T) {
	mem := make([]byte, 64)
	atomicStore64(mem, offTimestamp, 42)
	invalidateTimestamp(mem)
	assert.Zero(t, readTS(mem))
}

type noopOption struct{ applied bool }

func (o *noopOption) apply(_ *config) { o.applied = true }

func TestAllocMappingAnonymousFallback(t *testing.T) {
	// Simulate a kernel that lacks memfd_create by injecting a failing stub.
	orig := memfdCreateFunc
	memfdCreateFunc = func(_ string, _ int) (int, error) { return -1, unix.ENOSYS }
	defer func() { memfdCreateFunc = orig }()

	r := makeResource(t, attribute.String("service.name", "anon-fallback"))
	pub, err := NewPublisher(r)
	if err != nil {
		// On kernels without CONFIG_ANON_VMA_NAME, prctl also fails and the
		// function correctly returns "not discoverable".
		t.Logf("anonymous fallback not available on this kernel: %v", err)
		return
	}
	defer pub.Shutdown(t.Context()) //nolint:errcheck

	assert.True(t, mappingInMaps(), "anonymous+prctl mapping must appear in /proc/self/maps")
	assert.NotZero(t, readTS(pub.impl.headerMem))
}

// TestNextTSForcedIncrement covers the branch where the clock value does not
// advance between calls, forcing a counter increment.
func TestNextTSForcedIncrement(t *testing.T) {
	// Set lastTS to a value far in the future so monotonicNs() < lastTS.
	future := monotonicNs() + 1_000_000_000_000 // 1000 seconds from now
	p := &publisher{lastTS: future}

	ts1 := p.nextTS()
	assert.Equal(t, future+1, ts1, "must increment past lastTS when clock is behind")

	ts2 := p.nextTS()
	assert.Equal(t, future+2, ts2, "must keep incrementing")
}

// stubMemfd backs memfdCreateFunc with a temporary file. Tests of the memfd
// error paths then do not depend on kernel support for memfd_create.
func stubMemfd(t *testing.T) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "memfd")
	orig := memfdCreateFunc
	memfdCreateFunc = func(_ string, _ int) (int, error) {
		// Return a raw descriptor because allocMapping closes it.
		return unix.Open(path, unix.O_RDWR|unix.O_CREAT|unix.O_CLOEXEC, 0o600)
	}
	t.Cleanup(func() { memfdCreateFunc = orig })
}

// TestAllocMappingFtruncateError exercises the ftruncate-failure branch in
// allocMapping by injecting a ftruncate error.
func TestAllocMappingFtruncateError(t *testing.T) {
	stubMemfd(t)

	orig := ftruncateFunc
	ftruncateFunc = func(_ int, _ int64) error { return unix.ENOSPC }
	defer func() { ftruncateFunc = orig }()

	_, _, err := allocMapping(pageAlign(1))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ftruncate")
}

// TestAllocMappingMmapMemfdError exercises the mmap-failure branch in
// allocMapping when memfd is available.
func TestAllocMappingMmapMemfdError(t *testing.T) {
	stubMemfd(t)

	orig := mmapFunc
	mmapFunc = func(_ int, _ int64, _, _, _ int) ([]byte, error) {
		return nil, unix.ENOMEM
	}
	defer func() { mmapFunc = orig }()

	_, _, err := allocMapping(pageAlign(1))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "mmap (memfd)")
}

// TestUpdateSpillAllocFails exercises the allocMapping-failure branch in update
// when the payload overflows the inline area and the spill allocation fails.
func TestUpdateSpillAllocFails(t *testing.T) {
	r1 := makeResource(t, attribute.String("k", "v"))
	pub, err := NewPublisher(r1)
	require.NoError(t, err)
	defer pub.Shutdown(t.Context()) //nolint:errcheck

	// Build a resource large enough to exceed the inline area of the header page.
	r2 := spillResource(t)
	payload, encErr := encodeProcessContext(r2)
	require.NoError(t, encErr)
	require.Greater(t, headerSize+len(payload), len(pub.impl.headerMem),
		"payload must exceed the inline area")

	origMemfd := memfdCreateFunc
	memfdCreateFunc = func(_ string, _ int) (int, error) { return -1, unix.ENOSYS }
	origMmap := mmapFunc
	mmapFunc = func(_ int, _ int64, _, _, _ int) ([]byte, error) {
		return nil, unix.ENOMEM
	}
	defer func() {
		memfdCreateFunc = origMemfd
		mmapFunc = origMmap
	}()

	updateErr := pub.Update(r2)
	require.Error(t, updateErr)
	assert.Contains(t, updateErr.Error(), "spill")
}

func TestNameVMA(t *testing.T) {
	tests := []struct {
		name    string
		hookErr error
		wantErr error
	}{
		{name: "success"},
		{name: "error", hookErr: unix.EINVAL, wantErr: unix.EINVAL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orig := prctlSetVMANameFunc
			prctlSetVMANameFunc = func(_ unsafe.Pointer, _ uintptr, _ *byte) error {
				return tt.hookErr
			}
			defer func() { prctlSetVMANameFunc = orig }()

			err := nameVMA(make([]byte, pageAlign(1)))
			if tt.wantErr == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

// TestMonotonicNsFallbackToMonotonic exercises the CLOCK_MONOTONIC fallback
// branch in monotonicNs (lines 256-258) by injecting a failure for
// CLOCK_BOOTTIME.
func TestMonotonicNsFallbackToMonotonic(t *testing.T) {
	orig := clockGettimeFunc
	clockGettimeFunc = func(clockid int32, ts *unix.Timespec) error {
		if clockid == unix.CLOCK_BOOTTIME {
			return unix.EINVAL
		}
		return unix.ClockGettime(clockid, ts)
	}
	defer func() { clockGettimeFunc = orig }()

	ts := monotonicNs()
	assert.NotZero(t, ts, "CLOCK_MONOTONIC fallback must return a non-zero timestamp")
}

// TestMonotonicNsBothClocksFail exercises the final fallback in monotonicNs
// (line 260) by injecting failures for both CLOCK_BOOTTIME and CLOCK_MONOTONIC.
func TestMonotonicNsBothClocksFail(t *testing.T) {
	orig := clockGettimeFunc
	clockGettimeFunc = func(_ int32, _ *unix.Timespec) error { return unix.EINVAL }
	defer func() { clockGettimeFunc = orig }()

	assert.Equal(t, uint64(1), monotonicNs(), "must return 1 when both clocks fail")
}

// mappingInMaps reports whether an OTEL_CTX named mapping is present in
// /proc/self/maps right now.
func mappingInMaps() bool {
	f, err := os.Open("/proc/self/maps")
	if err != nil {
		return false
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if strings.Contains(sc.Text(), "OTEL_CTX") {
			return true
		}
	}
	return false
}

func TestNewPublisherSecondActiveFails(t *testing.T) {
	r := resource.NewSchemaless(attribute.String("service.name", "x"))
	pub, err := NewPublisher(r)
	require.NoError(t, err)

	_, err = NewPublisher(r)
	require.ErrorIs(t, err, errAlreadyActive)

	// Shutdown releases the slot.
	require.NoError(t, pub.Shutdown(t.Context()))
	pub2, err := NewPublisher(r)
	require.NoError(t, err)
	require.NoError(t, pub2.Shutdown(t.Context()))
}

// sizedResource returns a resource whose encoded payload is exactly size
// bytes. It is independent of the system page size.
func sizedResource(t *testing.T, size int) *resource.Resource {
	t.Helper()
	require.LessOrEqual(t, size, MaxPayloadSize)
	n := size
	for range 8 {
		r := makeResource(t, attribute.String("k", strings.Repeat("v", n)))
		payload, err := encodeProcessContext(r)
		require.NoError(t, err)
		if len(payload) == size {
			return r
		}
		n -= len(payload) - size
		require.Positive(t, n)
	}
	t.Fatalf("could not build a resource with a %d byte payload", size)
	return nil
}

// spillResource returns a resource whose payload is the smallest that no
// longer fits inline in a single page, so it must spill to its own mapping.
func spillResource(t *testing.T) *resource.Resource {
	t.Helper()
	return sizedResource(t, pageAlign(1)-headerSize+1)
}

// tooLargeResource returns a resource whose payload exceeds MaxPayloadSize.
func tooLargeResource(t *testing.T) *resource.Resource {
	t.Helper()
	attrs := make([]attribute.KeyValue, 0, 2000)
	for i := range 2000 {
		attrs = append(attrs, attribute.String(
			fmt.Sprintf("key.%04d.padding.padding.padding", i),
			strings.Repeat("value", 15),
		))
	}
	r := makeResource(t, attrs...)
	payload, err := encodeProcessContext(r)
	require.NoError(t, err)
	require.Greater(t, len(payload), MaxPayloadSize)
	return r
}

// failMarshal makes protobuf encoding fail for the duration of the test.
func failMarshal(t *testing.T) {
	t.Helper()
	orig := marshalFunc
	marshalFunc = func(proto.Message) ([]byte, error) { return nil, errors.New("marshal failed") }
	t.Cleanup(func() { marshalFunc = orig })
}

func TestNewPublisherErrors(t *testing.T) {
	noMemfd := func(t *testing.T) {
		orig := memfdCreateFunc
		memfdCreateFunc = func(_ string, _ int) (int, error) { return -1, unix.ENOSYS }
		t.Cleanup(func() { memfdCreateFunc = orig })
	}
	prctlFails := func(t *testing.T) {
		orig := prctlSetVMANameFunc
		prctlSetVMANameFunc = func(_ unsafe.Pointer, _ uintptr, _ *byte) error {
			return unix.EINVAL
		}
		t.Cleanup(func() { prctlSetVMANameFunc = orig })
	}

	tests := []struct {
		name    string
		res     func(t *testing.T) *resource.Resource
		setup   func(t *testing.T)
		wantErr string
	}{
		{
			name:    "payload too large",
			res:     tooLargeResource,
			wantErr: "MaxPayloadSize",
		},
		{
			name: "encode error",
			res: func(t *testing.T) *resource.Resource {
				return makeResource(t, attribute.String("k", "v"))
			},
			setup:   failMarshal,
			wantErr: "marshal failed",
		},
		{
			name: "spill allocation fails",
			res:  spillResource,
			setup: func(t *testing.T) {
				orig := mmapFunc
				calls := 0
				mmapFunc = func(fd int, off int64, length, prot, flags int) ([]byte, error) {
					calls++
					if calls > 1 {
						return nil, unix.ENOMEM
					}
					return orig(fd, off, length, prot, flags)
				}
				t.Cleanup(func() { mmapFunc = orig })
			},
			wantErr: "spill",
		},
		{
			name: "not discoverable",
			res: func(t *testing.T) *resource.Resource {
				return makeResource(t, attribute.String("k", "v"))
			},
			setup:   func(t *testing.T) { noMemfd(t); prctlFails(t) },
			wantErr: "not discoverable",
		},
		{
			name: "memfd_create and mmap fail",
			res: func(t *testing.T) *resource.Resource {
				return makeResource(t, attribute.String("k", "v"))
			},
			setup: func(t *testing.T) {
				noMemfd(t)
				orig := mmapFunc
				mmapFunc = func(_ int, _ int64, _, _, _ int) ([]byte, error) {
					return nil, unix.ENOMEM
				}
				t.Cleanup(func() { mmapFunc = orig })
			},
			wantErr: "mmap (anonymous)",
		},
		{
			name:    "not discoverable with spill",
			res:     spillResource,
			setup:   func(t *testing.T) { noMemfd(t); prctlFails(t) },
			wantErr: "not discoverable",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := tt.res(t)
			if tt.setup != nil {
				tt.setup(t)
			}
			_, err := NewPublisher(r)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assert.False(t, mappingInMaps(), "no mapping may remain after failure")

			assert.False(t, active.Load(), "failed construction must release the active slot")
		})
	}
}

func TestPublisherUpdateErrors(t *testing.T) {
	tests := []struct {
		name  string
		res   func(t *testing.T) *resource.Resource
		setup func(t *testing.T)
	}{
		{name: "payload too large", res: tooLargeResource},
		{
			name: "encode error",
			res: func(t *testing.T) *resource.Resource {
				return makeResource(t, attribute.String("k", "v2"))
			},
			setup: failMarshal,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pub, err := NewPublisher(makeResource(t, attribute.String("k", "v")))
			require.NoError(t, err)
			defer pub.Shutdown(t.Context()) //nolint:errcheck

			r := tt.res(t)
			if tt.setup != nil {
				tt.setup(t)
			}
			assert.Error(t, pub.Update(r))
		})
	}
}

// TestPublisherSpillGrowth verifies an initially spilled payload, then grows
// it past the existing spill mapping so the old mapping is replaced.
func TestPublisherSpillGrowth(t *testing.T) {
	page := pageAlign(1)
	if page >= MaxPayloadSize {
		t.Skip("the first spill mapping already holds the maximum payload")
	}
	pub, err := NewPublisher(spillResource(t))
	require.NoError(t, err)
	defer pub.Shutdown(t.Context()) //nolint:errcheck

	require.NotNil(t, pub.impl.payloadMem, "large initial payload must use a separate mapping")
	oldLen := len(pub.impl.payloadMem)

	r2 := sizedResource(t, oldLen+1)
	payload2, err := encodeProcessContext(r2)
	require.NoError(t, err)
	require.Greater(t, len(payload2), oldLen, "new payload must outgrow the spill mapping")

	require.NoError(t, pub.Update(r2))
	assert.GreaterOrEqual(t, len(pub.impl.payloadMem), len(payload2))
	assert.Equal(t, payload2, readPayload(pub.impl))
}

func TestNewPublisherConcurrentSafe(t *testing.T) {
	r := makeResource(t, attribute.String("k", "v"))

	const goroutines = 16
	var (
		wg      sync.WaitGroup
		start   = make(chan struct{})
		mu      sync.Mutex
		winners []*Publisher
		errs    []error
	)
	for range goroutines {
		wg.Go(func() {
			<-start
			pub, err := NewPublisher(r)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
				return
			}
			winners = append(winners, pub)
		})
	}
	close(start)
	// The winner stays alive until every attempt has finished, so no
	// competitor can succeed after a Shutdown frees the slot.
	wg.Wait()

	require.Len(t, winners, 1)
	require.Len(t, errs, goroutines-1)
	for _, err := range errs {
		assert.ErrorIs(t, err, errAlreadyActive)
	}
	assert.NoError(t, winners[0].Shutdown(t.Context()))
}

func TestPublisherUpdateShutdownConcurrentSafe(t *testing.T) {
	r := makeResource(t, attribute.String("k", "v"))

	pub, err := NewPublisher(r)
	require.NoError(t, err)

	const goroutines = 8
	var (
		wg    sync.WaitGroup
		start = make(chan struct{})
	)
	for range goroutines {
		wg.Go(func() {
			<-start
			// May succeed or fail depending on ordering with Shutdown.
			_ = pub.Update(r)
		})
		wg.Go(func() {
			<-start
			assert.NoError(t, pub.Shutdown(t.Context()))
		})
	}
	close(start)
	wg.Wait()

	// The slot is free and can be reused.
	pub2, err := NewPublisher(r)
	require.NoError(t, err)

	// Repeated shutdown of the old publisher must not release pub2's slot.
	assert.NoError(t, pub.Shutdown(t.Context()))
	_, err = NewPublisher(r)
	require.ErrorIs(t, err, errAlreadyActive)

	assert.NoError(t, pub2.Shutdown(t.Context()))
}
