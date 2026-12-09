// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package processcontext

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/unix"

	"go.opentelemetry.io/otel/sdk/resource"
)

// Header layout — 32 bytes
//
//	[0:8]   Signature              [8]byte  "OTEL_CTX"
//	[8:12]  Version                uint32   2
//	[12:16] PayloadSize            uint32
//	[16:24] MonotonicPublishedAtNs uint64   written last (seqlock)
//	[24:32] PayloadPtr             uint64   virtual address of payload
const (
	headerSize    = 32
	signatureStr  = "OTEL_CTX"
	formatVersion = uint32(2)

	offVersion    = 8
	offPayloadSz  = 12
	offTimestamp  = 16
	offPayloadPtr = 24

	// PR_SET_VMA names an anonymous VMA region (Linux 5.17+ CONFIG_ANON_VMA_NAME).
	prSetVMA     = 0x53564d41
	prSetVMAAnon = 0

	// MFD_NOEXEC_SEAL seals the memfd against making it executable (Linux 6.3+).
	mfdNoExecSeal = 0x8
)

type publisher struct {
	mu         sync.Mutex
	headerMem  []byte // always one OS page and contains the 32-byte header and, while it fits, inline payload
	payloadMem []byte // non-nil after the payload outgrows the inline area
	lastTS     uint64
	closed     bool
}

// active reports whether a publisher currently owns the process context. The
// specification requires that at most one process context is active per
// process.
var active atomic.Bool

var errAlreadyActive = errors.New("processcontext: a process context is already published for this process")

func newPublisher(r *resource.Resource, cfg config) (p *publisher, err error) {
	if !active.CompareAndSwap(false, true) {
		return nil, errAlreadyActive
	}
	defer func() {
		if err != nil {
			active.Store(false)
		}
	}()
	return newPublisherLocked(r, cfg)
}

func newPublisherLocked(r *resource.Resource, _ config) (*publisher, error) {
	payload, err := encodeProcessContext(r)
	if err != nil {
		return nil, err
	}
	if len(payload) > MaxPayloadSize {
		return nil, fmt.Errorf(
			"processcontext: payload %d bytes exceeds MaxPayloadSize (%d)",
			len(payload), MaxPayloadSize,
		)
	}

	// Always allocate exactly one page for the header mapping. Its address
	// never changes, allowing external readers to cache it safely.
	headerMem, hasMemfd, err := allocMapping(pageAlign(headerSize))
	if err != nil {
		return nil, err
	}

	p := &publisher{headerMem: headerMem}

	// If the initial payload doesn't fit in the inline area of the header page,
	// allocate a separate payload mapping immediately.
	if headerSize+len(payload) > len(headerMem) {
		payloadMem, _, err := allocMapping(pageAlign(len(payload)))
		if err != nil {
			_ = unix.Munmap(headerMem)
			return nil, fmt.Errorf("processcontext: spill: %w", err)
		}
		p.payloadMem = payloadMem
	}

	p.writeInitial(payload)

	// nameVMA is called last: a profiler that hooks prctl to detect publication
	// must see a fully-initialized mapping.
	prctlErr := nameVMA(headerMem)
	if !hasMemfd && prctlErr != nil {
		_ = unix.Munmap(headerMem)
		if p.payloadMem != nil {
			_ = unix.Munmap(p.payloadMem)
		}
		return nil, errors.New(
			"processcontext: mapping not discoverable: memfd_create and prctl PR_SET_VMA both failed",
		)
	}

	return p, nil
}

func (p *publisher) update(r *resource.Resource) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return errors.New("processcontext: publisher is shut down")
	}

	payload, err := encodeProcessContext(r)
	if err != nil {
		return err
	}
	if len(payload) > MaxPayloadSize {
		return fmt.Errorf("processcontext: payload %d bytes exceeds MaxPayloadSize (%d)", len(payload), MaxPayloadSize)
	}

	// When the payload no longer fits in the inline area and the existing
	// separate mapping (if any) is also too small, allocate a larger one.
	// The header mapping address never changes, preserving cached reader state.
	if headerSize+len(payload) > len(p.headerMem) && (p.payloadMem == nil || len(payload) > len(p.payloadMem)) {
		newPayloadMem, _, err := allocMapping(pageAlign(len(payload)))
		if err != nil {
			return fmt.Errorf("processcontext: spill: %w", err)
		}
		oldPayloadMem := p.payloadMem
		p.payloadMem = newPayloadMem

		// Seqlock update protocol: zero timestamp -> write fields -> new timestamp.
		invalidateTimestamp(p.headerMem)
		p.writePayload(payload)
		atomicStore64(p.headerMem, offTimestamp, p.nextTS())

		// Release the old separate mapping only after the seqlock timestamp is
		// live. Any reader that raced on the old pointer will have retried.
		if oldPayloadMem != nil {
			_ = unix.Munmap(oldPayloadMem)
		}
	} else {
		// Payload fits inline or in the existing separate mapping.
		invalidateTimestamp(p.headerMem)
		p.writePayload(payload)
		atomicStore64(p.headerMem, offTimestamp, p.nextTS())
	}

	_ = nameVMA(p.headerMem) // re-name per spec update protocol
	return nil
}

func (p *publisher) shutdown() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return
	}
	p.closed = true
	defer active.Store(false)
	atomicStore64(p.headerMem, offTimestamp, 0)
	_ = unix.Munmap(p.headerMem)
	p.headerMem = nil
	if p.payloadMem != nil {
		_ = unix.Munmap(p.payloadMem)
		p.payloadMem = nil
	}
}

// writeInitial populates the header and payload on a freshly-zeroed mapping.
// Timestamp is written last to atomically signal readiness to readers.
func (p *publisher) writeInitial(payload []byte) {
	copy(p.headerMem[0:8], signatureStr)
	binary.NativeEndian.PutUint32(p.headerMem[offVersion:], formatVersion)
	p.writePayload(payload)
	atomicStore64(p.headerMem, offTimestamp, p.nextTS())
}

// writePayload updates PayloadSize, PayloadPtr, and the payload bytes.
// When p.payloadMem is non-nil the payload is written there; otherwise it is
// written inline into headerMem immediately after the header.
// Caller must hold p.mu (or be in newPublisher before p is shared).
func (p *publisher) writePayload(payload []byte) {
	// len(payload) is always <= MaxPayloadSize (65536), checked by callers.
	sz := uint32(len(payload)) //nolint:gosec // G115: bounded by MaxPayloadSize check
	binary.NativeEndian.PutUint32(p.headerMem[offPayloadSz:], sz)

	var dest []byte
	if p.payloadMem != nil {
		dest = p.payloadMem
	} else {
		dest = p.headerMem[headerSize:]
	}
	copy(dest, payload)

	// PayloadPtr is a virtual address in this process that external readers use.
	addr := uint64(uintptr(unsafe.Pointer(&dest[0])))
	atomicStore64(p.headerMem, offPayloadPtr, addr)
}

// nextTS returns a monotonically strictly increasing timestamp. Must be called
// with p.mu held (or before p is exposed to other goroutines).
func (p *publisher) nextTS() uint64 {
	ts := monotonicNs()
	if ts <= p.lastTS {
		ts = p.lastTS + 1
	}
	p.lastTS = ts
	return ts
}

// memfdCreateFunc is the syscall used to create a sealed file descriptor.
// Overridable in tests to exercise the anonymous-mapping fallback path.
var memfdCreateFunc = unix.MemfdCreate

// ftruncateFunc sets the size of a file descriptor. Overridable in tests.
var ftruncateFunc = unix.Ftruncate

// mmapFunc creates a memory mapping. Overridable in tests.
var mmapFunc = unix.Mmap

// clockGettimeFunc reads a clock value. Overridable in tests to exercise
// clock-fallback paths in monotonicNs.
var clockGettimeFunc = unix.ClockGettime

// prctlSetVMANameFunc issues prctl(PR_SET_VMA, PR_SET_VMA_ANON_NAME) for the
// region [addr, addr+length) with the given NUL-terminated name. Overridable
// in tests to exercise the nameVMA success and error paths without kernel
// dependency.
//
// The hook takes pointer-typed arguments, and the default implementation
// converts them to uintptr directly in the unix.Syscall6 call expression. That
// is the form for which the compiler keeps the referenced memory alive and
// unmoved until the syscall returns. Converting earlier or passing a uintptr
// through a function variable would lose that guarantee.
var prctlSetVMANameFunc = func(addr unsafe.Pointer, length uintptr, name *byte) error {
	_, _, errno := unix.Syscall6(
		unix.SYS_PRCTL,
		prSetVMA,
		prSetVMAAnon,
		uintptr(addr),
		length,
		uintptr(unsafe.Pointer(name)),
		0,
	)
	if errno != 0 {
		return errno
	}
	return nil
}

// allocMapping creates the mmap'd region. It tries memfd first. On failure
// falls back to a MAP_PRIVATE|MAP_ANONYMOUS mapping. Returns whether memfd
// was used so the caller can decide whether prctl is required for
// discoverability.
func allocMapping(size int) (mem []byte, hasMemfd bool, err error) {
	fd, fdErr := memfdCreateFunc("OTEL_CTX", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING|mfdNoExecSeal)
	if fdErr != nil {
		fd, fdErr = memfdCreateFunc("OTEL_CTX", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	}
	if fdErr == nil {
		hasMemfd = true
		if err = ftruncateFunc(fd, int64(size)); err != nil {
			_ = unix.Close(fd)
			return nil, false, fmt.Errorf("processcontext: ftruncate: %w", err)
		}
		mem, err = mmapFunc(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE)
		_ = unix.Close(fd)
		if err != nil {
			return nil, false, fmt.Errorf("processcontext: mmap (memfd): %w", err)
		}
	} else {
		mem, err = mmapFunc(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANONYMOUS)
		if err != nil {
			return nil, false, fmt.Errorf("processcontext: mmap (anonymous): %w", err)
		}
	}
	// MADV_DONTFORK prevents child processes from inheriting a stale copy of
	// this mapping after fork. The specification lists it as a required step,
	// so a failure means publication has failed.
	if err = unix.Madvise(mem, unix.MADV_DONTFORK); err != nil {
		_ = unix.Munmap(mem)
		return nil, false, fmt.Errorf("processcontext: madvise MADV_DONTFORK: %w", err)
	}
	return mem, hasMemfd, nil
}

// nameVMA calls prctl(PR_SET_VMA, PR_SET_VMA_ANON_NAME) to name the mapping
// so external readers can discover it via /proc/<pid>/maps. Requires Linux
// 5.17+ with CONFIG_ANON_VMA_NAME.
func nameVMA(mem []byte) error {
	name := append([]byte("OTEL_CTX"), 0) // NUL-terminated
	return prctlSetVMANameFunc(unsafe.Pointer(&mem[0]), uintptr(len(mem)), &name[0])
}

// invalidateTimestamp zeroes the timestamp to tell readers an update is in
// progress. A plain atomic store is only a release operation on weakly ordered
// architectures such as arm64. It orders earlier accesses but lets the payload
// writes that follow become visible before the zero. The spec's update
// protocol requires the zero to be visible first, so use an atomic swap, which
// is acquire-release and keeps later writes from moving above it.
func invalidateTimestamp(mem []byte) {
	atomic.SwapUint64((*uint64)(unsafe.Pointer(&mem[offTimestamp])), 0)
}

// atomicStore64 writes v to mem[off:off+8] with sequential-consistency
// semantics. mem[off] must be 8-byte aligned (guaranteed for offTimestamp=16
// and offPayloadPtr=24 when mem is page-aligned from mmap).
func atomicStore64(mem []byte, off int, v uint64) {
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&mem[off])), v)
}

// monotonicNs returns the current CLOCK_BOOTTIME value in nanoseconds,
// falling back to CLOCK_MONOTONIC if unavailable.
func monotonicNs() uint64 {
	var ts unix.Timespec
	if clockGettimeFunc(unix.CLOCK_BOOTTIME, &ts) == nil {
		// Sec and Nsec are always non-negative for elapsed-time clocks.
		return uint64(ts.Sec)*1_000_000_000 + uint64(ts.Nsec) //nolint:gosec // G115: non-negative clock values
	}
	if clockGettimeFunc(unix.CLOCK_MONOTONIC, &ts) == nil {
		return uint64(ts.Sec)*1_000_000_000 + uint64(ts.Nsec) //nolint:gosec // G115: non-negative clock values
	}
	// This path should never be reached on any modern Linux kernel.
	return 1
}

func pageAlign(n int) int {
	page := unix.Getpagesize()
	return (n + page - 1) &^ (page - 1)
}
