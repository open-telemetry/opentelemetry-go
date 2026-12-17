// Code generated from semantic convention specification. DO NOT EDIT.

// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

// Package systemconv provides types and functionality for OpenTelemetry semantic
// conventions in the "system" namespace.
package systemconv

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/semconv/internal/metricpool"
)

// CPUModeAttr is an attribute conforming to the cpu.mode semantic conventions.
// It represents the mode of the CPU.
type CPUModeAttr string

var (
	// CPUModeUser is the user.
	CPUModeUser CPUModeAttr = "user"
	// CPUModeSystem is the system.
	CPUModeSystem CPUModeAttr = "system"
	// CPUModeNice is the nice.
	CPUModeNice CPUModeAttr = "nice"
	// CPUModeIdle is the idle.
	CPUModeIdle CPUModeAttr = "idle"
	// CPUModeIOWait is the IO Wait.
	CPUModeIOWait CPUModeAttr = "iowait"
	// CPUModeInterrupt is the interrupt.
	CPUModeInterrupt CPUModeAttr = "interrupt"
	// CPUModeSteal is the steal.
	CPUModeSteal CPUModeAttr = "steal"
)

// DiskIODirectionAttr is an attribute conforming to the disk.io.direction
// semantic conventions. It represents the disk IO operation direction.
type DiskIODirectionAttr string

var (
	// DiskIODirectionRead is the standardized value "read" of DiskIODirectionAttr.
	DiskIODirectionRead DiskIODirectionAttr = "read"
	// DiskIODirectionWrite is the standardized value "write" of
	// DiskIODirectionAttr.
	DiskIODirectionWrite DiskIODirectionAttr = "write"
)

// FileLockTypeAttr is an attribute conforming to the file.lock.type semantic
// conventions. It represents the lock type as represented by i.e. [POSIX]'s
// l_type.
//
// [POSIX]: https://pubs.opengroup.org/onlinepubs/9699919799/functions/fcntl.html
type FileLockTypeAttr string

var (
	// FileLockTypeRead is the standardized value "read" of FileLockTypeAttr.
	FileLockTypeRead FileLockTypeAttr = "read"
	// FileLockTypeWrite is the standardized value "write" of FileLockTypeAttr.
	FileLockTypeWrite FileLockTypeAttr = "write"
)

// NetworkConnectionStateAttr is an attribute conforming to the
// network.connection.state semantic conventions. It represents the state of
// network connection.
type NetworkConnectionStateAttr string

var (
	// NetworkConnectionStateClosed is the standardized value "closed" of
	// NetworkConnectionStateAttr.
	NetworkConnectionStateClosed NetworkConnectionStateAttr = "closed"
	// NetworkConnectionStateCloseWait is the standardized value "close_wait" of
	// NetworkConnectionStateAttr.
	NetworkConnectionStateCloseWait NetworkConnectionStateAttr = "close_wait"
	// NetworkConnectionStateClosing is the standardized value "closing" of
	// NetworkConnectionStateAttr.
	NetworkConnectionStateClosing NetworkConnectionStateAttr = "closing"
	// NetworkConnectionStateEstablished is the standardized value "established" of
	// NetworkConnectionStateAttr.
	NetworkConnectionStateEstablished NetworkConnectionStateAttr = "established"
	// NetworkConnectionStateFinWait1 is the standardized value "fin_wait_1" of
	// NetworkConnectionStateAttr.
	NetworkConnectionStateFinWait1 NetworkConnectionStateAttr = "fin_wait_1"
	// NetworkConnectionStateFinWait2 is the standardized value "fin_wait_2" of
	// NetworkConnectionStateAttr.
	NetworkConnectionStateFinWait2 NetworkConnectionStateAttr = "fin_wait_2"
	// NetworkConnectionStateLastAck is the standardized value "last_ack" of
	// NetworkConnectionStateAttr.
	NetworkConnectionStateLastAck NetworkConnectionStateAttr = "last_ack"
	// NetworkConnectionStateListen is the standardized value "listen" of
	// NetworkConnectionStateAttr.
	NetworkConnectionStateListen NetworkConnectionStateAttr = "listen"
	// NetworkConnectionStateSynReceived is the standardized value "syn_received" of
	// NetworkConnectionStateAttr.
	NetworkConnectionStateSynReceived NetworkConnectionStateAttr = "syn_received"
	// NetworkConnectionStateSynSent is the standardized value "syn_sent" of
	// NetworkConnectionStateAttr.
	NetworkConnectionStateSynSent NetworkConnectionStateAttr = "syn_sent"
	// NetworkConnectionStateTimeWait is the standardized value "time_wait" of
	// NetworkConnectionStateAttr.
	NetworkConnectionStateTimeWait NetworkConnectionStateAttr = "time_wait"
)

// NetworkIODirectionAttr is an attribute conforming to the network.io.direction
// semantic conventions. It represents the direction of traffic from the
// perspective of the observing host's physical or virtual network interface. It
// should not be used to represent the logical direction of a stateful connection
// or network flow.
type NetworkIODirectionAttr string

var (
	// NetworkIODirectionTransmit is the standardized value "transmit" of
	// NetworkIODirectionAttr.
	NetworkIODirectionTransmit NetworkIODirectionAttr = "transmit"
	// NetworkIODirectionReceive is the standardized value "receive" of
	// NetworkIODirectionAttr.
	NetworkIODirectionReceive NetworkIODirectionAttr = "receive"
)

// NetworkTransportAttr is an attribute conforming to the network.transport
// semantic conventions. It represents the [OSI transport layer],
// [IANA protocol number] keyword for IP packets, or
// [inter-process communication method].
//
// [OSI transport layer]: https://wikipedia.org/wiki/Transport_layer
// [IANA protocol number]: https://www.iana.org/assignments/protocol-numbers
// [inter-process communication method]: https://wikipedia.org/wiki/Inter-process_communication
type NetworkTransportAttr string

var (
	// NetworkTransportIcmp is the ICMP (IANA protocol 1).
	NetworkTransportIcmp NetworkTransportAttr = "icmp"
	// NetworkTransportIgmp is the IGMP (IANA protocol 2).
	NetworkTransportIgmp NetworkTransportAttr = "igmp"
	// NetworkTransportIPv4 is the IPv4 encapsulation / IP-in-IP (IANA protocol 4).
	NetworkTransportIPv4 NetworkTransportAttr = "ipv4"
	// NetworkTransportTCP is the TCP (IANA protocol 6).
	NetworkTransportTCP NetworkTransportAttr = "tcp"
	// NetworkTransportUDP is the UDP (IANA protocol 17).
	NetworkTransportUDP NetworkTransportAttr = "udp"
	// NetworkTransportDccp is the DCCP (IANA protocol 33).
	NetworkTransportDccp NetworkTransportAttr = "dccp"
	// NetworkTransportIPv6 is the IPv6 encapsulation (IANA protocol 41).
	NetworkTransportIPv6 NetworkTransportAttr = "ipv6"
	// NetworkTransportGre is the GRE (IANA protocol 47).
	NetworkTransportGre NetworkTransportAttr = "gre"
	// NetworkTransportEsp is the IPsec ESP (IANA protocol 50).
	NetworkTransportEsp NetworkTransportAttr = "esp"
	// NetworkTransportAh is the IPsec AH (IANA protocol 51).
	NetworkTransportAh NetworkTransportAttr = "ah"
	// NetworkTransportIPv6Icmp is the ICMPv6 (IANA protocol 58, keyword IPv6-ICMP).
	NetworkTransportIPv6Icmp NetworkTransportAttr = "ipv6-icmp"
	// NetworkTransportEigrp is the EIGRP (IANA protocol 88).
	NetworkTransportEigrp NetworkTransportAttr = "eigrp"
	// NetworkTransportOspfigp is the OSPF (IANA protocol 89, keyword OSPFIGP).
	NetworkTransportOspfigp NetworkTransportAttr = "ospfigp"
	// NetworkTransportPim is the PIM (IANA protocol 103).
	NetworkTransportPim NetworkTransportAttr = "pim"
	// NetworkTransportVrrp is the VRRP (IANA protocol 112).
	NetworkTransportVrrp NetworkTransportAttr = "vrrp"
	// NetworkTransportSctp is the SCTP (IANA protocol 132).
	NetworkTransportSctp NetworkTransportAttr = "sctp"
	// NetworkTransportPipe is the named or anonymous pipe. Not IANA protocol 131
	// (Private IP Encapsulation within IP).
	NetworkTransportPipe NetworkTransportAttr = "pipe"
	// NetworkTransportUnix is the UNIX domain socket.
	NetworkTransportUnix NetworkTransportAttr = "unix"
	// NetworkTransportQUIC is the QUIC transport protocol. Not an IANA protocol
	// number; QUIC typically runs over UDP.
	NetworkTransportQUIC NetworkTransportAttr = "quic"
)

// ProcessStateAttr is an attribute conforming to the process.state semantic
// conventions. It represents the process state, e.g.,
// [Linux Process State Codes].
//
// [Linux Process State Codes]: https://man7.org/linux/man-pages/man1/ps.1.html#PROCESS_STATE_CODES
type ProcessStateAttr string

var (
	// ProcessStateRunning is the standardized value "running" of ProcessStateAttr.
	ProcessStateRunning ProcessStateAttr = "running"
	// ProcessStateSleeping is the standardized value "sleeping" of
	// ProcessStateAttr.
	ProcessStateSleeping ProcessStateAttr = "sleeping"
	// ProcessStateStopped is the standardized value "stopped" of ProcessStateAttr.
	ProcessStateStopped ProcessStateAttr = "stopped"
	// ProcessStateDefunct is the standardized value "defunct" of ProcessStateAttr.
	ProcessStateDefunct ProcessStateAttr = "defunct"
)

// FilesystemStateAttr is an attribute conforming to the system.filesystem.state
// semantic conventions. It represents the filesystem state.
type FilesystemStateAttr string

var (
	// FilesystemStateUsed is the standardized value "used" of FilesystemStateAttr.
	FilesystemStateUsed FilesystemStateAttr = "used"
	// FilesystemStateFree is the standardized value "free" of FilesystemStateAttr.
	FilesystemStateFree FilesystemStateAttr = "free"
	// FilesystemStateReserved is the standardized value "reserved" of
	// FilesystemStateAttr.
	FilesystemStateReserved FilesystemStateAttr = "reserved"
)

// FilesystemTypeAttr is an attribute conforming to the system.filesystem.type
// semantic conventions. It represents the filesystem type.
type FilesystemTypeAttr string

var (
	// FilesystemTypeFat32 is the standardized value "fat32" of FilesystemTypeAttr.
	FilesystemTypeFat32 FilesystemTypeAttr = "fat32"
	// FilesystemTypeExfat is the standardized value "exfat" of FilesystemTypeAttr.
	FilesystemTypeExfat FilesystemTypeAttr = "exfat"
	// FilesystemTypeNtfs is the standardized value "ntfs" of FilesystemTypeAttr.
	FilesystemTypeNtfs FilesystemTypeAttr = "ntfs"
	// FilesystemTypeRefs is the standardized value "refs" of FilesystemTypeAttr.
	FilesystemTypeRefs FilesystemTypeAttr = "refs"
	// FilesystemTypeHfsplus is the standardized value "hfsplus" of
	// FilesystemTypeAttr.
	FilesystemTypeHfsplus FilesystemTypeAttr = "hfsplus"
	// FilesystemTypeExt4 is the standardized value "ext4" of FilesystemTypeAttr.
	FilesystemTypeExt4 FilesystemTypeAttr = "ext4"
)

// MemoryLinuxHugepagesStateAttr is an attribute conforming to the
// system.memory.linux.hugepages.state semantic conventions. It represents the
// Linux HugePages memory state.
type MemoryLinuxHugepagesStateAttr string

var (
	// MemoryLinuxHugepagesStateFree is the standardized value "free" of
	// MemoryLinuxHugepagesStateAttr.
	MemoryLinuxHugepagesStateFree MemoryLinuxHugepagesStateAttr = "free"
	// MemoryLinuxHugepagesStateUsed is the standardized value "used" of
	// MemoryLinuxHugepagesStateAttr.
	MemoryLinuxHugepagesStateUsed MemoryLinuxHugepagesStateAttr = "used"
)

// MemoryLinuxSlabStateAttr is an attribute conforming to the
// system.memory.linux.slab.state semantic conventions. It represents the Linux
// Slab memory state.
type MemoryLinuxSlabStateAttr string

var (
	// MemoryLinuxSlabStateReclaimable is the standardized value "reclaimable" of
	// MemoryLinuxSlabStateAttr.
	MemoryLinuxSlabStateReclaimable MemoryLinuxSlabStateAttr = "reclaimable"
	// MemoryLinuxSlabStateUnreclaimable is the standardized value "unreclaimable"
	// of MemoryLinuxSlabStateAttr.
	MemoryLinuxSlabStateUnreclaimable MemoryLinuxSlabStateAttr = "unreclaimable"
)

// MemoryStateAttr is an attribute conforming to the system.memory.state semantic
// conventions. It represents the memory state.
type MemoryStateAttr string

var (
	// MemoryStateUsed is the actual used virtual memory in bytes.
	MemoryStateUsed MemoryStateAttr = "used"
	// MemoryStateAvailable is an estimate of how much memory is available for
	// starting new applications, without causing swapping.
	MemoryStateAvailable MemoryStateAttr = "available"
)

// PagingDirectionAttr is an attribute conforming to the system.paging.direction
// semantic conventions. It represents the paging access direction.
type PagingDirectionAttr string

var (
	// PagingDirectionIn is the standardized value "in" of PagingDirectionAttr.
	PagingDirectionIn PagingDirectionAttr = "in"
	// PagingDirectionOut is the standardized value "out" of PagingDirectionAttr.
	PagingDirectionOut PagingDirectionAttr = "out"
)

// PagingFaultTypeAttr is an attribute conforming to the system.paging.fault.type
// semantic conventions. It represents the paging fault type.
type PagingFaultTypeAttr string

var (
	// PagingFaultTypeMajor is the standardized value "major" of
	// PagingFaultTypeAttr.
	PagingFaultTypeMajor PagingFaultTypeAttr = "major"
	// PagingFaultTypeMinor is the standardized value "minor" of
	// PagingFaultTypeAttr.
	PagingFaultTypeMinor PagingFaultTypeAttr = "minor"
)

// PagingStateAttr is an attribute conforming to the system.paging.state semantic
// conventions. It represents the memory paging state.
type PagingStateAttr string

var (
	// PagingStateUsed is the standardized value "used" of PagingStateAttr.
	PagingStateUsed PagingStateAttr = "used"
	// PagingStateFree is the standardized value "free" of PagingStateAttr.
	PagingStateFree PagingStateAttr = "free"
)

// CPUFrequency is an instrument used to record metric values conforming to the
// "system.cpu.frequency" semantic conventions. It represents the operating
// frequency of the logical CPU in Hertz.
//
// Stability: Development
type CPUFrequency struct {
	metric.Int64Gauge
}

var newCPUFrequencyOpts = []metric.Int64GaugeOption{
	metric.WithDescription("Operating frequency of the logical CPU in Hertz."),
	metric.WithUnit("Hz"),
}

// NewCPUFrequency returns a new CPUFrequency instrument.
//
// Stability: Development
func NewCPUFrequency(
	m metric.Meter,
	opt ...metric.Int64GaugeOption,
) (CPUFrequency, error) {
	// Check if the meter is nil.
	if m == nil {
		return CPUFrequency{noop.Int64Gauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newCPUFrequencyOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newCPUFrequencyOpts...)
	}

	i, err := m.Int64Gauge(
		"system.cpu.frequency",
		opt...,
	)
	if err != nil {
		return CPUFrequency{noop.Int64Gauge{}}, err
	}
	return CPUFrequency{i}, nil
}

// Inst returns the underlying metric instrument.
func (m CPUFrequency) Inst() metric.Int64Gauge {
	return m.Int64Gauge
}

// Name returns the semantic convention name of the instrument.
func (CPUFrequency) Name() string {
	return "system.cpu.frequency"
}

// Unit returns the semantic convention unit of the instrument
func (CPUFrequency) Unit() string {
	return "Hz"
}

// Description returns the semantic convention description of the instrument
func (CPUFrequency) Description() string {
	return "Operating frequency of the logical CPU in Hertz."
}

// Record records val to the current distribution for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m CPUFrequency) Record(
	ctx context.Context,
	val int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64Gauge.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64Gauge.Record(ctx, val)
		return
	}

	o := metricpool.RecordOptions()
	defer metricpool.PutRecordOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64Gauge.Record(ctx, val, *o...)
}

// RecordSet records val to the current distribution for set.
func (m CPUFrequency) RecordSet(ctx context.Context, val int64, set attribute.Set) {
	if !m.Int64Gauge.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64Gauge.Record(ctx, val)
		return
	}

	o := metricpool.RecordOptions()
	defer metricpool.PutRecordOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64Gauge.Record(ctx, val, *o...)
}

// AttrCPULogicalNumber returns an optional attribute for the
// "cpu.logical_number" semantic convention. It represents the identifier of a
// logical execution target (CPU) as seen by the operating system, in the range
// [0..n-1].
func (CPUFrequency) AttrCPULogicalNumber(val int) attribute.KeyValue {
	return attribute.Int("cpu.logical_number", val)
}

// CPUFrequencyObservable is an instrument used to record metric values
// conforming to the "system.cpu.frequency" semantic conventions. It represents
// the operating frequency of the logical CPU in Hertz.
//
// Stability: Development
type CPUFrequencyObservable struct {
	metric.Int64ObservableGauge
}

var newCPUFrequencyObservableOpts = []metric.Int64ObservableGaugeOption{
	metric.WithDescription("Operating frequency of the logical CPU in Hertz."),
	metric.WithUnit("Hz"),
}

// NewCPUFrequencyObservable returns a new CPUFrequencyObservable instrument.
//
// Stability: Development
func NewCPUFrequencyObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableGaugeOption,
) (CPUFrequencyObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return CPUFrequencyObservable{noop.Int64ObservableGauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newCPUFrequencyObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newCPUFrequencyObservableOpts...)
	}

	i, err := m.Int64ObservableGauge(
		"system.cpu.frequency",
		opt...,
	)
	if err != nil {
		return CPUFrequencyObservable{noop.Int64ObservableGauge{}}, err
	}
	return CPUFrequencyObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m CPUFrequencyObservable) Inst() metric.Int64ObservableGauge {
	return m.Int64ObservableGauge
}

// Name returns the semantic convention name of the instrument.
func (CPUFrequencyObservable) Name() string {
	return "system.cpu.frequency"
}

// Unit returns the semantic convention unit of the instrument
func (CPUFrequencyObservable) Unit() string {
	return "Hz"
}

// Description returns the semantic convention description of the instrument
func (CPUFrequencyObservable) Description() string {
	return "Operating frequency of the logical CPU in Hertz."
}

// AttrCPULogicalNumber returns an optional attribute for the
// "cpu.logical_number" semantic convention. It represents the identifier of a
// logical execution target (CPU) as seen by the operating system, in the range
// [0..n-1].
func (CPUFrequencyObservable) AttrCPULogicalNumber(val int) attribute.KeyValue {
	return attribute.Int("cpu.logical_number", val)
}

// CPULinuxPressureSomeTime is an instrument used to record metric values
// conforming to the "system.cpu.linux.pressure.some_time" semantic conventions.
// It represents the total time in which at least some runnable tasks were
// delayed due to a lack of CPU.
//
// Stability: Development
type CPULinuxPressureSomeTime struct {
	metric.Float64Counter
}

var newCPULinuxPressureSomeTimeOpts = []metric.Float64CounterOption{
	metric.WithDescription("Total time in which at least some runnable tasks were delayed due to a lack of CPU."),
	metric.WithUnit("s"),
}

// NewCPULinuxPressureSomeTime returns a new CPULinuxPressureSomeTime instrument.
//
// Stability: Development
func NewCPULinuxPressureSomeTime(
	m metric.Meter,
	opt ...metric.Float64CounterOption,
) (CPULinuxPressureSomeTime, error) {
	// Check if the meter is nil.
	if m == nil {
		return CPULinuxPressureSomeTime{noop.Float64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newCPULinuxPressureSomeTimeOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newCPULinuxPressureSomeTimeOpts...)
	}

	i, err := m.Float64Counter(
		"system.cpu.linux.pressure.some_time",
		opt...,
	)
	if err != nil {
		return CPULinuxPressureSomeTime{noop.Float64Counter{}}, err
	}
	return CPULinuxPressureSomeTime{i}, nil
}

// Inst returns the underlying metric instrument.
func (m CPULinuxPressureSomeTime) Inst() metric.Float64Counter {
	return m.Float64Counter
}

// Name returns the semantic convention name of the instrument.
func (CPULinuxPressureSomeTime) Name() string {
	return "system.cpu.linux.pressure.some_time"
}

// Unit returns the semantic convention unit of the instrument
func (CPULinuxPressureSomeTime) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (CPULinuxPressureSomeTime) Description() string {
	return "Total time in which at least some runnable tasks were delayed due to a lack of CPU."
}

// Add adds incr to the existing count for attrs.
//
// Read from the `total` field of the `some` line in `/proc/pressure/cpu`, which
// is reported in microseconds and SHOULD be converted to seconds.
// See Linux [Pressure Stall Information (PSI)] for details.
//
// The kernel also reports a `full` line for CPU, but it is undefined at the
// system level and always zero, so no `full` metric is defined for CPU.
//
// [Pressure Stall Information (PSI)]: https://docs.kernel.org/accounting/psi.html
func (m CPULinuxPressureSomeTime) Add(ctx context.Context, incr float64, attrs ...attribute.KeyValue) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Read from the `total` field of the `some` line in `/proc/pressure/cpu`, which
// is reported in microseconds and SHOULD be converted to seconds.
// See Linux [Pressure Stall Information (PSI)] for details.
//
// The kernel also reports a `full` line for CPU, but it is undefined at the
// system level and always zero, so no `full` metric is defined for CPU.
//
// [Pressure Stall Information (PSI)]: https://docs.kernel.org/accounting/psi.html
func (m CPULinuxPressureSomeTime) AddSet(ctx context.Context, incr float64, set attribute.Set) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// CPULinuxPressureSomeTimeObservable is an instrument used to record metric
// values conforming to the "system.cpu.linux.pressure.some_time" semantic
// conventions. It represents the total time in which at least some runnable
// tasks were delayed due to a lack of CPU.
//
// Stability: Development
type CPULinuxPressureSomeTimeObservable struct {
	metric.Float64ObservableCounter
}

var newCPULinuxPressureSomeTimeObservableOpts = []metric.Float64ObservableCounterOption{
	metric.WithDescription("Total time in which at least some runnable tasks were delayed due to a lack of CPU."),
	metric.WithUnit("s"),
}

// NewCPULinuxPressureSomeTimeObservable returns a new
// CPULinuxPressureSomeTimeObservable instrument.
//
// Stability: Development
func NewCPULinuxPressureSomeTimeObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableCounterOption,
) (CPULinuxPressureSomeTimeObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return CPULinuxPressureSomeTimeObservable{noop.Float64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newCPULinuxPressureSomeTimeObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newCPULinuxPressureSomeTimeObservableOpts...)
	}

	i, err := m.Float64ObservableCounter(
		"system.cpu.linux.pressure.some_time",
		opt...,
	)
	if err != nil {
		return CPULinuxPressureSomeTimeObservable{noop.Float64ObservableCounter{}}, err
	}
	return CPULinuxPressureSomeTimeObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m CPULinuxPressureSomeTimeObservable) Inst() metric.Float64ObservableCounter {
	return m.Float64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (CPULinuxPressureSomeTimeObservable) Name() string {
	return "system.cpu.linux.pressure.some_time"
}

// Unit returns the semantic convention unit of the instrument
func (CPULinuxPressureSomeTimeObservable) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (CPULinuxPressureSomeTimeObservable) Description() string {
	return "Total time in which at least some runnable tasks were delayed due to a lack of CPU."
}

// CPULogicalCount is an instrument used to record metric values conforming to
// the "system.cpu.logical.count" semantic conventions. It represents the reports
// the number of logical (virtual) processor cores created by the operating
// system to manage multitasking.
//
// Stability: Development
type CPULogicalCount struct {
	metric.Int64UpDownCounter
}

var newCPULogicalCountOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Reports the number of logical (virtual) processor cores created by the operating system to manage multitasking."),
	metric.WithUnit("{cpu}"),
}

// NewCPULogicalCount returns a new CPULogicalCount instrument.
//
// Stability: Development
func NewCPULogicalCount(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (CPULogicalCount, error) {
	// Check if the meter is nil.
	if m == nil {
		return CPULogicalCount{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newCPULogicalCountOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newCPULogicalCountOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.cpu.logical.count",
		opt...,
	)
	if err != nil {
		return CPULogicalCount{noop.Int64UpDownCounter{}}, err
	}
	return CPULogicalCount{i}, nil
}

// Inst returns the underlying metric instrument.
func (m CPULogicalCount) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (CPULogicalCount) Name() string {
	return "system.cpu.logical.count"
}

// Unit returns the semantic convention unit of the instrument
func (CPULogicalCount) Unit() string {
	return "{cpu}"
}

// Description returns the semantic convention description of the instrument
func (CPULogicalCount) Description() string {
	return "Reports the number of logical (virtual) processor cores created by the operating system to manage multitasking."
}

// Add adds incr to the existing count for attrs.
//
// Calculated by multiplying the number of sockets by the number of cores per
// socket, and then by the number of threads per core
func (m CPULogicalCount) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Calculated by multiplying the number of sockets by the number of cores per
// socket, and then by the number of threads per core
func (m CPULogicalCount) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// CPULogicalCountObservable is an instrument used to record metric values
// conforming to the "system.cpu.logical.count" semantic conventions. It
// represents the reports the number of logical (virtual) processor cores created
// by the operating system to manage multitasking.
//
// Stability: Development
type CPULogicalCountObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newCPULogicalCountObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Reports the number of logical (virtual) processor cores created by the operating system to manage multitasking."),
	metric.WithUnit("{cpu}"),
}

// NewCPULogicalCountObservable returns a new CPULogicalCountObservable
// instrument.
//
// Stability: Development
func NewCPULogicalCountObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (CPULogicalCountObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return CPULogicalCountObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newCPULogicalCountObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newCPULogicalCountObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.cpu.logical.count",
		opt...,
	)
	if err != nil {
		return CPULogicalCountObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return CPULogicalCountObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m CPULogicalCountObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (CPULogicalCountObservable) Name() string {
	return "system.cpu.logical.count"
}

// Unit returns the semantic convention unit of the instrument
func (CPULogicalCountObservable) Unit() string {
	return "{cpu}"
}

// Description returns the semantic convention description of the instrument
func (CPULogicalCountObservable) Description() string {
	return "Reports the number of logical (virtual) processor cores created by the operating system to manage multitasking."
}

// CPUPhysicalCount is an instrument used to record metric values conforming to
// the "system.cpu.physical.count" semantic conventions. It represents the
// reports the number of actual physical processor cores on the hardware.
//
// Stability: Development
type CPUPhysicalCount struct {
	metric.Int64UpDownCounter
}

var newCPUPhysicalCountOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Reports the number of actual physical processor cores on the hardware."),
	metric.WithUnit("{cpu}"),
}

// NewCPUPhysicalCount returns a new CPUPhysicalCount instrument.
//
// Stability: Development
func NewCPUPhysicalCount(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (CPUPhysicalCount, error) {
	// Check if the meter is nil.
	if m == nil {
		return CPUPhysicalCount{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newCPUPhysicalCountOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newCPUPhysicalCountOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.cpu.physical.count",
		opt...,
	)
	if err != nil {
		return CPUPhysicalCount{noop.Int64UpDownCounter{}}, err
	}
	return CPUPhysicalCount{i}, nil
}

// Inst returns the underlying metric instrument.
func (m CPUPhysicalCount) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (CPUPhysicalCount) Name() string {
	return "system.cpu.physical.count"
}

// Unit returns the semantic convention unit of the instrument
func (CPUPhysicalCount) Unit() string {
	return "{cpu}"
}

// Description returns the semantic convention description of the instrument
func (CPUPhysicalCount) Description() string {
	return "Reports the number of actual physical processor cores on the hardware."
}

// Add adds incr to the existing count for attrs.
//
// Calculated by multiplying the number of sockets by the number of cores per
// socket
func (m CPUPhysicalCount) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Calculated by multiplying the number of sockets by the number of cores per
// socket
func (m CPUPhysicalCount) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// CPUPhysicalCountObservable is an instrument used to record metric values
// conforming to the "system.cpu.physical.count" semantic conventions. It
// represents the reports the number of actual physical processor cores on the
// hardware.
//
// Stability: Development
type CPUPhysicalCountObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newCPUPhysicalCountObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Reports the number of actual physical processor cores on the hardware."),
	metric.WithUnit("{cpu}"),
}

// NewCPUPhysicalCountObservable returns a new CPUPhysicalCountObservable
// instrument.
//
// Stability: Development
func NewCPUPhysicalCountObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (CPUPhysicalCountObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return CPUPhysicalCountObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newCPUPhysicalCountObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newCPUPhysicalCountObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.cpu.physical.count",
		opt...,
	)
	if err != nil {
		return CPUPhysicalCountObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return CPUPhysicalCountObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m CPUPhysicalCountObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (CPUPhysicalCountObservable) Name() string {
	return "system.cpu.physical.count"
}

// Unit returns the semantic convention unit of the instrument
func (CPUPhysicalCountObservable) Unit() string {
	return "{cpu}"
}

// Description returns the semantic convention description of the instrument
func (CPUPhysicalCountObservable) Description() string {
	return "Reports the number of actual physical processor cores on the hardware."
}

// CPUTime is an instrument used to record metric values conforming to the
// "system.cpu.time" semantic conventions. It represents the seconds each logical
// CPU spent on each mode.
//
// Stability: Development
type CPUTime struct {
	metric.Float64ObservableCounter
}

var newCPUTimeOpts = []metric.Float64ObservableCounterOption{
	metric.WithDescription("Seconds each logical CPU spent on each mode."),
	metric.WithUnit("s"),
}

// NewCPUTime returns a new CPUTime instrument.
//
// Stability: Development
func NewCPUTime(
	m metric.Meter,
	opt ...metric.Float64ObservableCounterOption,
) (CPUTime, error) {
	// Check if the meter is nil.
	if m == nil {
		return CPUTime{noop.Float64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newCPUTimeOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newCPUTimeOpts...)
	}

	i, err := m.Float64ObservableCounter(
		"system.cpu.time",
		opt...,
	)
	if err != nil {
		return CPUTime{noop.Float64ObservableCounter{}}, err
	}
	return CPUTime{i}, nil
}

// Inst returns the underlying metric instrument.
func (m CPUTime) Inst() metric.Float64ObservableCounter {
	return m.Float64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (CPUTime) Name() string {
	return "system.cpu.time"
}

// Unit returns the semantic convention unit of the instrument
func (CPUTime) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (CPUTime) Description() string {
	return "Seconds each logical CPU spent on each mode."
}

// AttrCPUMode returns an optional attribute for the "cpu.mode" semantic
// convention. It represents the mode of the CPU.
func (CPUTime) AttrCPUMode(val CPUModeAttr) attribute.KeyValue {
	return attribute.String("cpu.mode", string(val))
}

// AttrCPULogicalNumber returns an optional attribute for the
// "cpu.logical_number" semantic convention. It represents the identifier of a
// logical execution target (CPU) as seen by the operating system, in the range
// [0..n-1].
func (CPUTime) AttrCPULogicalNumber(val int) attribute.KeyValue {
	return attribute.Int("cpu.logical_number", val)
}

// CPUUtilization is an instrument used to record metric values conforming to the
// "system.cpu.utilization" semantic conventions. It represents the for each
// logical CPU, the utilization is calculated as the change in cumulative CPU
// time (cpu.time) over a measurement interval, divided by the elapsed time.
//
// Stability: Development
type CPUUtilization struct {
	metric.Float64Gauge
}

var newCPUUtilizationOpts = []metric.Float64GaugeOption{
	metric.WithDescription("For each logical CPU, the utilization is calculated as the change in cumulative CPU time (cpu.time) over a measurement interval, divided by the elapsed time."),
	metric.WithUnit("1"),
}

// NewCPUUtilization returns a new CPUUtilization instrument.
//
// Stability: Development
func NewCPUUtilization(
	m metric.Meter,
	opt ...metric.Float64GaugeOption,
) (CPUUtilization, error) {
	// Check if the meter is nil.
	if m == nil {
		return CPUUtilization{noop.Float64Gauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newCPUUtilizationOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newCPUUtilizationOpts...)
	}

	i, err := m.Float64Gauge(
		"system.cpu.utilization",
		opt...,
	)
	if err != nil {
		return CPUUtilization{noop.Float64Gauge{}}, err
	}
	return CPUUtilization{i}, nil
}

// Inst returns the underlying metric instrument.
func (m CPUUtilization) Inst() metric.Float64Gauge {
	return m.Float64Gauge
}

// Name returns the semantic convention name of the instrument.
func (CPUUtilization) Name() string {
	return "system.cpu.utilization"
}

// Unit returns the semantic convention unit of the instrument
func (CPUUtilization) Unit() string {
	return "1"
}

// Description returns the semantic convention description of the instrument
func (CPUUtilization) Description() string {
	return "For each logical CPU, the utilization is calculated as the change in cumulative CPU time (cpu.time) over a measurement interval, divided by the elapsed time."
}

// Record records val to the current distribution for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m CPUUtilization) Record(
	ctx context.Context,
	val float64,
	attrs ...attribute.KeyValue,
) {
	if !m.Float64Gauge.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Gauge.Record(ctx, val)
		return
	}

	o := metricpool.RecordOptions()
	defer metricpool.PutRecordOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Float64Gauge.Record(ctx, val, *o...)
}

// RecordSet records val to the current distribution for set.
func (m CPUUtilization) RecordSet(ctx context.Context, val float64, set attribute.Set) {
	if !m.Float64Gauge.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Gauge.Record(ctx, val)
		return
	}

	o := metricpool.RecordOptions()
	defer metricpool.PutRecordOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Gauge.Record(ctx, val, *o...)
}

// AttrCPUMode returns an optional attribute for the "cpu.mode" semantic
// convention. It represents the mode of the CPU.
func (CPUUtilization) AttrCPUMode(val CPUModeAttr) attribute.KeyValue {
	return attribute.String("cpu.mode", string(val))
}

// AttrCPULogicalNumber returns an optional attribute for the
// "cpu.logical_number" semantic convention. It represents the identifier of a
// logical execution target (CPU) as seen by the operating system, in the range
// [0..n-1].
func (CPUUtilization) AttrCPULogicalNumber(val int) attribute.KeyValue {
	return attribute.Int("cpu.logical_number", val)
}

// CPUUtilizationObservable is an instrument used to record metric values
// conforming to the "system.cpu.utilization" semantic conventions. It represents
// the for each logical CPU, the utilization is calculated as the change in
// cumulative CPU time (cpu.time) over a measurement interval, divided by the
// elapsed time.
//
// Stability: Development
type CPUUtilizationObservable struct {
	metric.Float64ObservableGauge
}

var newCPUUtilizationObservableOpts = []metric.Float64ObservableGaugeOption{
	metric.WithDescription("For each logical CPU, the utilization is calculated as the change in cumulative CPU time (cpu.time) over a measurement interval, divided by the elapsed time."),
	metric.WithUnit("1"),
}

// NewCPUUtilizationObservable returns a new CPUUtilizationObservable instrument.
//
// Stability: Development
func NewCPUUtilizationObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableGaugeOption,
) (CPUUtilizationObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return CPUUtilizationObservable{noop.Float64ObservableGauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newCPUUtilizationObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newCPUUtilizationObservableOpts...)
	}

	i, err := m.Float64ObservableGauge(
		"system.cpu.utilization",
		opt...,
	)
	if err != nil {
		return CPUUtilizationObservable{noop.Float64ObservableGauge{}}, err
	}
	return CPUUtilizationObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m CPUUtilizationObservable) Inst() metric.Float64ObservableGauge {
	return m.Float64ObservableGauge
}

// Name returns the semantic convention name of the instrument.
func (CPUUtilizationObservable) Name() string {
	return "system.cpu.utilization"
}

// Unit returns the semantic convention unit of the instrument
func (CPUUtilizationObservable) Unit() string {
	return "1"
}

// Description returns the semantic convention description of the instrument
func (CPUUtilizationObservable) Description() string {
	return "For each logical CPU, the utilization is calculated as the change in cumulative CPU time (cpu.time) over a measurement interval, divided by the elapsed time."
}

// AttrCPUMode returns an optional attribute for the "cpu.mode" semantic
// convention. It represents the mode of the CPU.
func (CPUUtilizationObservable) AttrCPUMode(val CPUModeAttr) attribute.KeyValue {
	return attribute.String("cpu.mode", string(val))
}

// AttrCPULogicalNumber returns an optional attribute for the
// "cpu.logical_number" semantic convention. It represents the identifier of a
// logical execution target (CPU) as seen by the operating system, in the range
// [0..n-1].
func (CPUUtilizationObservable) AttrCPULogicalNumber(val int) attribute.KeyValue {
	return attribute.Int("cpu.logical_number", val)
}

// DiskIO is an instrument used to record metric values conforming to the
// "system.disk.io" semantic conventions. It represents the disk bytes
// transferred.
//
// Stability: Development
type DiskIO struct {
	metric.Int64Counter
}

var newDiskIOOpts = []metric.Int64CounterOption{
	metric.WithDescription("Disk bytes transferred."),
	metric.WithUnit("By"),
}

// NewDiskIO returns a new DiskIO instrument.
//
// Stability: Development
func NewDiskIO(
	m metric.Meter,
	opt ...metric.Int64CounterOption,
) (DiskIO, error) {
	// Check if the meter is nil.
	if m == nil {
		return DiskIO{noop.Int64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newDiskIOOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newDiskIOOpts...)
	}

	i, err := m.Int64Counter(
		"system.disk.io",
		opt...,
	)
	if err != nil {
		return DiskIO{noop.Int64Counter{}}, err
	}
	return DiskIO{i}, nil
}

// Inst returns the underlying metric instrument.
func (m DiskIO) Inst() metric.Int64Counter {
	return m.Int64Counter
}

// Name returns the semantic convention name of the instrument.
func (DiskIO) Name() string {
	return "system.disk.io"
}

// Unit returns the semantic convention unit of the instrument
func (DiskIO) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (DiskIO) Description() string {
	return "Disk bytes transferred."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m DiskIO) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m DiskIO) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64Counter.Add(ctx, incr, *o...)
}

// AttrDiskIODirection returns an optional attribute for the "disk.io.direction"
// semantic convention. It represents the disk IO operation direction.
func (DiskIO) AttrDiskIODirection(val DiskIODirectionAttr) attribute.KeyValue {
	return attribute.String("disk.io.direction", string(val))
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (DiskIO) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// DiskIOObservable is an instrument used to record metric values conforming to
// the "system.disk.io" semantic conventions. It represents the disk bytes
// transferred.
//
// Stability: Development
type DiskIOObservable struct {
	metric.Int64ObservableCounter
}

var newDiskIOObservableOpts = []metric.Int64ObservableCounterOption{
	metric.WithDescription("Disk bytes transferred."),
	metric.WithUnit("By"),
}

// NewDiskIOObservable returns a new DiskIOObservable instrument.
//
// Stability: Development
func NewDiskIOObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableCounterOption,
) (DiskIOObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return DiskIOObservable{noop.Int64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newDiskIOObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newDiskIOObservableOpts...)
	}

	i, err := m.Int64ObservableCounter(
		"system.disk.io",
		opt...,
	)
	if err != nil {
		return DiskIOObservable{noop.Int64ObservableCounter{}}, err
	}
	return DiskIOObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m DiskIOObservable) Inst() metric.Int64ObservableCounter {
	return m.Int64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (DiskIOObservable) Name() string {
	return "system.disk.io"
}

// Unit returns the semantic convention unit of the instrument
func (DiskIOObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (DiskIOObservable) Description() string {
	return "Disk bytes transferred."
}

// AttrDiskIODirection returns an optional attribute for the "disk.io.direction"
// semantic convention. It represents the disk IO operation direction.
func (DiskIOObservable) AttrDiskIODirection(val DiskIODirectionAttr) attribute.KeyValue {
	return attribute.String("disk.io.direction", string(val))
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (DiskIOObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// DiskIOTime is an instrument used to record metric values conforming to the
// "system.disk.io_time" semantic conventions. It represents the time disk spent
// activated.
//
// Stability: Development
type DiskIOTime struct {
	metric.Float64Counter
}

var newDiskIOTimeOpts = []metric.Float64CounterOption{
	metric.WithDescription("Time disk spent activated."),
	metric.WithUnit("s"),
}

// NewDiskIOTime returns a new DiskIOTime instrument.
//
// Stability: Development
func NewDiskIOTime(
	m metric.Meter,
	opt ...metric.Float64CounterOption,
) (DiskIOTime, error) {
	// Check if the meter is nil.
	if m == nil {
		return DiskIOTime{noop.Float64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newDiskIOTimeOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newDiskIOTimeOpts...)
	}

	i, err := m.Float64Counter(
		"system.disk.io_time",
		opt...,
	)
	if err != nil {
		return DiskIOTime{noop.Float64Counter{}}, err
	}
	return DiskIOTime{i}, nil
}

// Inst returns the underlying metric instrument.
func (m DiskIOTime) Inst() metric.Float64Counter {
	return m.Float64Counter
}

// Name returns the semantic convention name of the instrument.
func (DiskIOTime) Name() string {
	return "system.disk.io_time"
}

// Unit returns the semantic convention unit of the instrument
func (DiskIOTime) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (DiskIOTime) Description() string {
	return "Time disk spent activated."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
//
// The real elapsed time ("wall clock") used in the I/O path (time from
// operations running in parallel are not counted). Measured as:
//
//   - Linux: Field 13 from [procfs-diskstats]
//   - Windows: The complement of
//     ["Disk% Idle Time"]
//     performance counter: `uptime * (100 - "Disk\% Idle Time") / 100`
//
//
// [procfs-diskstats]: https://www.kernel.org/doc/Documentation/ABI/testing/procfs-diskstats
// ["Disk% Idle Time"]: https://learn.microsoft.com/archive/blogs/askcore/windows-performance-monitor-disk-counters-explained#windows-performance-monitor-disk-counters-explained
func (m DiskIOTime) Add(
	ctx context.Context,
	incr float64,
	attrs ...attribute.KeyValue,
) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Float64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// The real elapsed time ("wall clock") used in the I/O path (time from
// operations running in parallel are not counted). Measured as:
//
//   - Linux: Field 13 from [procfs-diskstats]
//   - Windows: The complement of
//     ["Disk% Idle Time"]
//     performance counter: `uptime * (100 - "Disk\% Idle Time") / 100`
//
//
// [procfs-diskstats]: https://www.kernel.org/doc/Documentation/ABI/testing/procfs-diskstats
// ["Disk% Idle Time"]: https://learn.microsoft.com/archive/blogs/askcore/windows-performance-monitor-disk-counters-explained#windows-performance-monitor-disk-counters-explained
func (m DiskIOTime) AddSet(ctx context.Context, incr float64, set attribute.Set) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (DiskIOTime) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// DiskIOTimeObservable is an instrument used to record metric values conforming
// to the "system.disk.io_time" semantic conventions. It represents the time disk
// spent activated.
//
// Stability: Development
type DiskIOTimeObservable struct {
	metric.Float64ObservableCounter
}

var newDiskIOTimeObservableOpts = []metric.Float64ObservableCounterOption{
	metric.WithDescription("Time disk spent activated."),
	metric.WithUnit("s"),
}

// NewDiskIOTimeObservable returns a new DiskIOTimeObservable instrument.
//
// Stability: Development
func NewDiskIOTimeObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableCounterOption,
) (DiskIOTimeObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return DiskIOTimeObservable{noop.Float64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newDiskIOTimeObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newDiskIOTimeObservableOpts...)
	}

	i, err := m.Float64ObservableCounter(
		"system.disk.io_time",
		opt...,
	)
	if err != nil {
		return DiskIOTimeObservable{noop.Float64ObservableCounter{}}, err
	}
	return DiskIOTimeObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m DiskIOTimeObservable) Inst() metric.Float64ObservableCounter {
	return m.Float64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (DiskIOTimeObservable) Name() string {
	return "system.disk.io_time"
}

// Unit returns the semantic convention unit of the instrument
func (DiskIOTimeObservable) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (DiskIOTimeObservable) Description() string {
	return "Time disk spent activated."
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (DiskIOTimeObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// DiskLimit is an instrument used to record metric values conforming to the
// "system.disk.limit" semantic conventions. It represents the total storage
// capacity of the disk.
//
// Stability: Development
type DiskLimit struct {
	metric.Int64UpDownCounter
}

var newDiskLimitOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("The total storage capacity of the disk."),
	metric.WithUnit("By"),
}

// NewDiskLimit returns a new DiskLimit instrument.
//
// Stability: Development
func NewDiskLimit(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (DiskLimit, error) {
	// Check if the meter is nil.
	if m == nil {
		return DiskLimit{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newDiskLimitOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newDiskLimitOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.disk.limit",
		opt...,
	)
	if err != nil {
		return DiskLimit{noop.Int64UpDownCounter{}}, err
	}
	return DiskLimit{i}, nil
}

// Inst returns the underlying metric instrument.
func (m DiskLimit) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (DiskLimit) Name() string {
	return "system.disk.limit"
}

// Unit returns the semantic convention unit of the instrument
func (DiskLimit) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (DiskLimit) Description() string {
	return "The total storage capacity of the disk."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m DiskLimit) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m DiskLimit) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (DiskLimit) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// DiskLimitObservable is an instrument used to record metric values conforming
// to the "system.disk.limit" semantic conventions. It represents the total
// storage capacity of the disk.
//
// Stability: Development
type DiskLimitObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newDiskLimitObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("The total storage capacity of the disk."),
	metric.WithUnit("By"),
}

// NewDiskLimitObservable returns a new DiskLimitObservable instrument.
//
// Stability: Development
func NewDiskLimitObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (DiskLimitObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return DiskLimitObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newDiskLimitObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newDiskLimitObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.disk.limit",
		opt...,
	)
	if err != nil {
		return DiskLimitObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return DiskLimitObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m DiskLimitObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (DiskLimitObservable) Name() string {
	return "system.disk.limit"
}

// Unit returns the semantic convention unit of the instrument
func (DiskLimitObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (DiskLimitObservable) Description() string {
	return "The total storage capacity of the disk."
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (DiskLimitObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// DiskMerged is an instrument used to record metric values conforming to the
// "system.disk.merged" semantic conventions. It represents the number of disk
// reads/writes merged into single physical disk access operations.
//
// Stability: Development
type DiskMerged struct {
	metric.Int64Counter
}

var newDiskMergedOpts = []metric.Int64CounterOption{
	metric.WithDescription("The number of disk reads/writes merged into single physical disk access operations."),
	metric.WithUnit("{operation}"),
}

// NewDiskMerged returns a new DiskMerged instrument.
//
// Stability: Development
func NewDiskMerged(
	m metric.Meter,
	opt ...metric.Int64CounterOption,
) (DiskMerged, error) {
	// Check if the meter is nil.
	if m == nil {
		return DiskMerged{noop.Int64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newDiskMergedOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newDiskMergedOpts...)
	}

	i, err := m.Int64Counter(
		"system.disk.merged",
		opt...,
	)
	if err != nil {
		return DiskMerged{noop.Int64Counter{}}, err
	}
	return DiskMerged{i}, nil
}

// Inst returns the underlying metric instrument.
func (m DiskMerged) Inst() metric.Int64Counter {
	return m.Int64Counter
}

// Name returns the semantic convention name of the instrument.
func (DiskMerged) Name() string {
	return "system.disk.merged"
}

// Unit returns the semantic convention unit of the instrument
func (DiskMerged) Unit() string {
	return "{operation}"
}

// Description returns the semantic convention description of the instrument
func (DiskMerged) Description() string {
	return "The number of disk reads/writes merged into single physical disk access operations."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m DiskMerged) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m DiskMerged) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64Counter.Add(ctx, incr, *o...)
}

// AttrDiskIODirection returns an optional attribute for the "disk.io.direction"
// semantic convention. It represents the disk IO operation direction.
func (DiskMerged) AttrDiskIODirection(val DiskIODirectionAttr) attribute.KeyValue {
	return attribute.String("disk.io.direction", string(val))
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (DiskMerged) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// DiskMergedObservable is an instrument used to record metric values conforming
// to the "system.disk.merged" semantic conventions. It represents the number of
// disk reads/writes merged into single physical disk access operations.
//
// Stability: Development
type DiskMergedObservable struct {
	metric.Int64ObservableCounter
}

var newDiskMergedObservableOpts = []metric.Int64ObservableCounterOption{
	metric.WithDescription("The number of disk reads/writes merged into single physical disk access operations."),
	metric.WithUnit("{operation}"),
}

// NewDiskMergedObservable returns a new DiskMergedObservable instrument.
//
// Stability: Development
func NewDiskMergedObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableCounterOption,
) (DiskMergedObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return DiskMergedObservable{noop.Int64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newDiskMergedObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newDiskMergedObservableOpts...)
	}

	i, err := m.Int64ObservableCounter(
		"system.disk.merged",
		opt...,
	)
	if err != nil {
		return DiskMergedObservable{noop.Int64ObservableCounter{}}, err
	}
	return DiskMergedObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m DiskMergedObservable) Inst() metric.Int64ObservableCounter {
	return m.Int64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (DiskMergedObservable) Name() string {
	return "system.disk.merged"
}

// Unit returns the semantic convention unit of the instrument
func (DiskMergedObservable) Unit() string {
	return "{operation}"
}

// Description returns the semantic convention description of the instrument
func (DiskMergedObservable) Description() string {
	return "The number of disk reads/writes merged into single physical disk access operations."
}

// AttrDiskIODirection returns an optional attribute for the "disk.io.direction"
// semantic convention. It represents the disk IO operation direction.
func (DiskMergedObservable) AttrDiskIODirection(val DiskIODirectionAttr) attribute.KeyValue {
	return attribute.String("disk.io.direction", string(val))
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (DiskMergedObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// DiskOperationTime is an instrument used to record metric values conforming to
// the "system.disk.operation_time" semantic conventions. It represents the sum
// of the time each operation took to complete.
//
// Stability: Development
type DiskOperationTime struct {
	metric.Float64Counter
}

var newDiskOperationTimeOpts = []metric.Float64CounterOption{
	metric.WithDescription("Sum of the time each operation took to complete."),
	metric.WithUnit("s"),
}

// NewDiskOperationTime returns a new DiskOperationTime instrument.
//
// Stability: Development
func NewDiskOperationTime(
	m metric.Meter,
	opt ...metric.Float64CounterOption,
) (DiskOperationTime, error) {
	// Check if the meter is nil.
	if m == nil {
		return DiskOperationTime{noop.Float64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newDiskOperationTimeOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newDiskOperationTimeOpts...)
	}

	i, err := m.Float64Counter(
		"system.disk.operation_time",
		opt...,
	)
	if err != nil {
		return DiskOperationTime{noop.Float64Counter{}}, err
	}
	return DiskOperationTime{i}, nil
}

// Inst returns the underlying metric instrument.
func (m DiskOperationTime) Inst() metric.Float64Counter {
	return m.Float64Counter
}

// Name returns the semantic convention name of the instrument.
func (DiskOperationTime) Name() string {
	return "system.disk.operation_time"
}

// Unit returns the semantic convention unit of the instrument
func (DiskOperationTime) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (DiskOperationTime) Description() string {
	return "Sum of the time each operation took to complete."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
//
// Because it is the sum of time each request took, parallel-issued requests each
// contribute to make the count grow. Measured as:
//
//   - Linux: Fields 7 & 11 from [procfs-diskstats]
//   - Windows: "Avg. Disk sec/Read" perf counter multiplied by "Disk Reads/sec"
//     perf counter (similar for Writes)
//
//
// [procfs-diskstats]: https://www.kernel.org/doc/Documentation/ABI/testing/procfs-diskstats
func (m DiskOperationTime) Add(
	ctx context.Context,
	incr float64,
	attrs ...attribute.KeyValue,
) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Float64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Because it is the sum of time each request took, parallel-issued requests each
// contribute to make the count grow. Measured as:
//
//   - Linux: Fields 7 & 11 from [procfs-diskstats]
//   - Windows: "Avg. Disk sec/Read" perf counter multiplied by "Disk Reads/sec"
//     perf counter (similar for Writes)
//
//
// [procfs-diskstats]: https://www.kernel.org/doc/Documentation/ABI/testing/procfs-diskstats
func (m DiskOperationTime) AddSet(ctx context.Context, incr float64, set attribute.Set) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// AttrDiskIODirection returns an optional attribute for the "disk.io.direction"
// semantic convention. It represents the disk IO operation direction.
func (DiskOperationTime) AttrDiskIODirection(val DiskIODirectionAttr) attribute.KeyValue {
	return attribute.String("disk.io.direction", string(val))
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (DiskOperationTime) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// DiskOperationTimeObservable is an instrument used to record metric values
// conforming to the "system.disk.operation_time" semantic conventions. It
// represents the sum of the time each operation took to complete.
//
// Stability: Development
type DiskOperationTimeObservable struct {
	metric.Float64ObservableCounter
}

var newDiskOperationTimeObservableOpts = []metric.Float64ObservableCounterOption{
	metric.WithDescription("Sum of the time each operation took to complete."),
	metric.WithUnit("s"),
}

// NewDiskOperationTimeObservable returns a new DiskOperationTimeObservable
// instrument.
//
// Stability: Development
func NewDiskOperationTimeObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableCounterOption,
) (DiskOperationTimeObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return DiskOperationTimeObservable{noop.Float64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newDiskOperationTimeObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newDiskOperationTimeObservableOpts...)
	}

	i, err := m.Float64ObservableCounter(
		"system.disk.operation_time",
		opt...,
	)
	if err != nil {
		return DiskOperationTimeObservable{noop.Float64ObservableCounter{}}, err
	}
	return DiskOperationTimeObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m DiskOperationTimeObservable) Inst() metric.Float64ObservableCounter {
	return m.Float64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (DiskOperationTimeObservable) Name() string {
	return "system.disk.operation_time"
}

// Unit returns the semantic convention unit of the instrument
func (DiskOperationTimeObservable) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (DiskOperationTimeObservable) Description() string {
	return "Sum of the time each operation took to complete."
}

// AttrDiskIODirection returns an optional attribute for the "disk.io.direction"
// semantic convention. It represents the disk IO operation direction.
func (DiskOperationTimeObservable) AttrDiskIODirection(val DiskIODirectionAttr) attribute.KeyValue {
	return attribute.String("disk.io.direction", string(val))
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (DiskOperationTimeObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// DiskOperations is an instrument used to record metric values conforming to the
// "system.disk.operations" semantic conventions. It represents the disk
// operations count.
//
// Stability: Development
type DiskOperations struct {
	metric.Int64Counter
}

var newDiskOperationsOpts = []metric.Int64CounterOption{
	metric.WithDescription("Disk operations count."),
	metric.WithUnit("{operation}"),
}

// NewDiskOperations returns a new DiskOperations instrument.
//
// Stability: Development
func NewDiskOperations(
	m metric.Meter,
	opt ...metric.Int64CounterOption,
) (DiskOperations, error) {
	// Check if the meter is nil.
	if m == nil {
		return DiskOperations{noop.Int64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newDiskOperationsOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newDiskOperationsOpts...)
	}

	i, err := m.Int64Counter(
		"system.disk.operations",
		opt...,
	)
	if err != nil {
		return DiskOperations{noop.Int64Counter{}}, err
	}
	return DiskOperations{i}, nil
}

// Inst returns the underlying metric instrument.
func (m DiskOperations) Inst() metric.Int64Counter {
	return m.Int64Counter
}

// Name returns the semantic convention name of the instrument.
func (DiskOperations) Name() string {
	return "system.disk.operations"
}

// Unit returns the semantic convention unit of the instrument
func (DiskOperations) Unit() string {
	return "{operation}"
}

// Description returns the semantic convention description of the instrument
func (DiskOperations) Description() string {
	return "Disk operations count."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m DiskOperations) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m DiskOperations) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64Counter.Add(ctx, incr, *o...)
}

// AttrDiskIODirection returns an optional attribute for the "disk.io.direction"
// semantic convention. It represents the disk IO operation direction.
func (DiskOperations) AttrDiskIODirection(val DiskIODirectionAttr) attribute.KeyValue {
	return attribute.String("disk.io.direction", string(val))
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (DiskOperations) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// DiskOperationsObservable is an instrument used to record metric values
// conforming to the "system.disk.operations" semantic conventions. It represents
// the disk operations count.
//
// Stability: Development
type DiskOperationsObservable struct {
	metric.Int64ObservableCounter
}

var newDiskOperationsObservableOpts = []metric.Int64ObservableCounterOption{
	metric.WithDescription("Disk operations count."),
	metric.WithUnit("{operation}"),
}

// NewDiskOperationsObservable returns a new DiskOperationsObservable instrument.
//
// Stability: Development
func NewDiskOperationsObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableCounterOption,
) (DiskOperationsObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return DiskOperationsObservable{noop.Int64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newDiskOperationsObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newDiskOperationsObservableOpts...)
	}

	i, err := m.Int64ObservableCounter(
		"system.disk.operations",
		opt...,
	)
	if err != nil {
		return DiskOperationsObservable{noop.Int64ObservableCounter{}}, err
	}
	return DiskOperationsObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m DiskOperationsObservable) Inst() metric.Int64ObservableCounter {
	return m.Int64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (DiskOperationsObservable) Name() string {
	return "system.disk.operations"
}

// Unit returns the semantic convention unit of the instrument
func (DiskOperationsObservable) Unit() string {
	return "{operation}"
}

// Description returns the semantic convention description of the instrument
func (DiskOperationsObservable) Description() string {
	return "Disk operations count."
}

// AttrDiskIODirection returns an optional attribute for the "disk.io.direction"
// semantic convention. It represents the disk IO operation direction.
func (DiskOperationsObservable) AttrDiskIODirection(val DiskIODirectionAttr) attribute.KeyValue {
	return attribute.String("disk.io.direction", string(val))
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (DiskOperationsObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// FilesystemLimit is an instrument used to record metric values conforming to
// the "system.filesystem.limit" semantic conventions. It represents the total
// storage capacity of the filesystem.
//
// Stability: Development
type FilesystemLimit struct {
	metric.Int64UpDownCounter
}

var newFilesystemLimitOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("The total storage capacity of the filesystem."),
	metric.WithUnit("By"),
}

// NewFilesystemLimit returns a new FilesystemLimit instrument.
//
// Stability: Development
func NewFilesystemLimit(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (FilesystemLimit, error) {
	// Check if the meter is nil.
	if m == nil {
		return FilesystemLimit{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newFilesystemLimitOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newFilesystemLimitOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.filesystem.limit",
		opt...,
	)
	if err != nil {
		return FilesystemLimit{noop.Int64UpDownCounter{}}, err
	}
	return FilesystemLimit{i}, nil
}

// Inst returns the underlying metric instrument.
func (m FilesystemLimit) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (FilesystemLimit) Name() string {
	return "system.filesystem.limit"
}

// Unit returns the semantic convention unit of the instrument
func (FilesystemLimit) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (FilesystemLimit) Description() string {
	return "The total storage capacity of the filesystem."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m FilesystemLimit) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m FilesystemLimit) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the identifier for the device where the
// filesystem resides.
func (FilesystemLimit) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// AttrFilesystemMode returns an optional attribute for the
// "system.filesystem.mode" semantic convention. It represents the filesystem
// mode.
func (FilesystemLimit) AttrFilesystemMode(val string) attribute.KeyValue {
	return attribute.String("system.filesystem.mode", val)
}

// AttrFilesystemMountpoint returns an optional attribute for the
// "system.filesystem.mountpoint" semantic convention. It represents the
// filesystem mount path.
func (FilesystemLimit) AttrFilesystemMountpoint(val string) attribute.KeyValue {
	return attribute.String("system.filesystem.mountpoint", val)
}

// AttrFilesystemType returns an optional attribute for the
// "system.filesystem.type" semantic convention. It represents the filesystem
// type.
func (FilesystemLimit) AttrFilesystemType(val FilesystemTypeAttr) attribute.KeyValue {
	return attribute.String("system.filesystem.type", string(val))
}

// FilesystemLimitObservable is an instrument used to record metric values
// conforming to the "system.filesystem.limit" semantic conventions. It
// represents the total storage capacity of the filesystem.
//
// Stability: Development
type FilesystemLimitObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newFilesystemLimitObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("The total storage capacity of the filesystem."),
	metric.WithUnit("By"),
}

// NewFilesystemLimitObservable returns a new FilesystemLimitObservable
// instrument.
//
// Stability: Development
func NewFilesystemLimitObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (FilesystemLimitObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return FilesystemLimitObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newFilesystemLimitObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newFilesystemLimitObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.filesystem.limit",
		opt...,
	)
	if err != nil {
		return FilesystemLimitObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return FilesystemLimitObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m FilesystemLimitObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (FilesystemLimitObservable) Name() string {
	return "system.filesystem.limit"
}

// Unit returns the semantic convention unit of the instrument
func (FilesystemLimitObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (FilesystemLimitObservable) Description() string {
	return "The total storage capacity of the filesystem."
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the identifier for the device where the
// filesystem resides.
func (FilesystemLimitObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// AttrFilesystemMode returns an optional attribute for the
// "system.filesystem.mode" semantic convention. It represents the filesystem
// mode.
func (FilesystemLimitObservable) AttrFilesystemMode(val string) attribute.KeyValue {
	return attribute.String("system.filesystem.mode", val)
}

// AttrFilesystemMountpoint returns an optional attribute for the
// "system.filesystem.mountpoint" semantic convention. It represents the
// filesystem mount path.
func (FilesystemLimitObservable) AttrFilesystemMountpoint(val string) attribute.KeyValue {
	return attribute.String("system.filesystem.mountpoint", val)
}

// AttrFilesystemType returns an optional attribute for the
// "system.filesystem.type" semantic convention. It represents the filesystem
// type.
func (FilesystemLimitObservable) AttrFilesystemType(val FilesystemTypeAttr) attribute.KeyValue {
	return attribute.String("system.filesystem.type", string(val))
}

// FilesystemLockCount is an instrument used to record metric values conforming
// to the "system.filesystem.lock.count" semantic conventions. It represents the
// filesystem lock counts.
//
// Stability: Development
type FilesystemLockCount struct {
	metric.Int64UpDownCounter
}

var newFilesystemLockCountOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Filesystem lock counts."),
	metric.WithUnit("{lock}"),
}

// NewFilesystemLockCount returns a new FilesystemLockCount instrument.
//
// Stability: Development
func NewFilesystemLockCount(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (FilesystemLockCount, error) {
	// Check if the meter is nil.
	if m == nil {
		return FilesystemLockCount{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newFilesystemLockCountOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newFilesystemLockCountOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.filesystem.lock.count",
		opt...,
	)
	if err != nil {
		return FilesystemLockCount{noop.Int64UpDownCounter{}}, err
	}
	return FilesystemLockCount{i}, nil
}

// Inst returns the underlying metric instrument.
func (m FilesystemLockCount) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (FilesystemLockCount) Name() string {
	return "system.filesystem.lock.count"
}

// Unit returns the semantic convention unit of the instrument
func (FilesystemLockCount) Unit() string {
	return "{lock}"
}

// Description returns the semantic convention description of the instrument
func (FilesystemLockCount) Description() string {
	return "Filesystem lock counts."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m FilesystemLockCount) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m FilesystemLockCount) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AttrFileLockMechanism returns an optional attribute for the
// "file.lock.mechanism" semantic convention. It represents the lock mechanism
// such as noted by [POSIX].
//
// [POSIX]: https://pubs.opengroup.org/onlinepubs/9699919799/functions/fcntl.html
func (FilesystemLockCount) AttrFileLockMechanism(val string) attribute.KeyValue {
	return attribute.String("file.lock.mechanism", val)
}

// AttrFileLockMode returns an optional attribute for the "file.lock.mode"
// semantic convention. It represents the mode of lock or operation such as
// documented by [POSIX].
//
// [POSIX]: https://pubs.opengroup.org/onlinepubs/9699919799/functions/fcntl.html
func (FilesystemLockCount) AttrFileLockMode(val string) attribute.KeyValue {
	return attribute.String("file.lock.mode", val)
}

// AttrFileLockType returns an optional attribute for the "file.lock.type"
// semantic convention. It represents the lock type as represented by i.e.
// [POSIX]'s l_type.
//
// [POSIX]: https://pubs.opengroup.org/onlinepubs/9699919799/functions/fcntl.html
func (FilesystemLockCount) AttrFileLockType(val FileLockTypeAttr) attribute.KeyValue {
	return attribute.String("file.lock.type", string(val))
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS-specific identifier for the device
// where the file resides.
func (FilesystemLockCount) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// FilesystemLockCountObservable is an instrument used to record metric values
// conforming to the "system.filesystem.lock.count" semantic conventions. It
// represents the filesystem lock counts.
//
// Stability: Development
type FilesystemLockCountObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newFilesystemLockCountObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Filesystem lock counts."),
	metric.WithUnit("{lock}"),
}

// NewFilesystemLockCountObservable returns a new FilesystemLockCountObservable
// instrument.
//
// Stability: Development
func NewFilesystemLockCountObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (FilesystemLockCountObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return FilesystemLockCountObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newFilesystemLockCountObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newFilesystemLockCountObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.filesystem.lock.count",
		opt...,
	)
	if err != nil {
		return FilesystemLockCountObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return FilesystemLockCountObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m FilesystemLockCountObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (FilesystemLockCountObservable) Name() string {
	return "system.filesystem.lock.count"
}

// Unit returns the semantic convention unit of the instrument
func (FilesystemLockCountObservable) Unit() string {
	return "{lock}"
}

// Description returns the semantic convention description of the instrument
func (FilesystemLockCountObservable) Description() string {
	return "Filesystem lock counts."
}

// AttrFileLockMechanism returns an optional attribute for the
// "file.lock.mechanism" semantic convention. It represents the lock mechanism
// such as noted by [POSIX].
//
// [POSIX]: https://pubs.opengroup.org/onlinepubs/9699919799/functions/fcntl.html
func (FilesystemLockCountObservable) AttrFileLockMechanism(val string) attribute.KeyValue {
	return attribute.String("file.lock.mechanism", val)
}

// AttrFileLockMode returns an optional attribute for the "file.lock.mode"
// semantic convention. It represents the mode of lock or operation such as
// documented by [POSIX].
//
// [POSIX]: https://pubs.opengroup.org/onlinepubs/9699919799/functions/fcntl.html
func (FilesystemLockCountObservable) AttrFileLockMode(val string) attribute.KeyValue {
	return attribute.String("file.lock.mode", val)
}

// AttrFileLockType returns an optional attribute for the "file.lock.type"
// semantic convention. It represents the lock type as represented by i.e.
// [POSIX]'s l_type.
//
// [POSIX]: https://pubs.opengroup.org/onlinepubs/9699919799/functions/fcntl.html
func (FilesystemLockCountObservable) AttrFileLockType(val FileLockTypeAttr) attribute.KeyValue {
	return attribute.String("file.lock.type", string(val))
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS-specific identifier for the device
// where the file resides.
func (FilesystemLockCountObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// FilesystemUsage is an instrument used to record metric values conforming to
// the "system.filesystem.usage" semantic conventions. It represents the reports
// a filesystem's space usage across different states.
//
// Stability: Development
type FilesystemUsage struct {
	metric.Int64UpDownCounter
}

var newFilesystemUsageOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Reports a filesystem's space usage across different states."),
	metric.WithUnit("By"),
}

// NewFilesystemUsage returns a new FilesystemUsage instrument.
//
// Stability: Development
func NewFilesystemUsage(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (FilesystemUsage, error) {
	// Check if the meter is nil.
	if m == nil {
		return FilesystemUsage{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newFilesystemUsageOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newFilesystemUsageOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.filesystem.usage",
		opt...,
	)
	if err != nil {
		return FilesystemUsage{noop.Int64UpDownCounter{}}, err
	}
	return FilesystemUsage{i}, nil
}

// Inst returns the underlying metric instrument.
func (m FilesystemUsage) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (FilesystemUsage) Name() string {
	return "system.filesystem.usage"
}

// Unit returns the semantic convention unit of the instrument
func (FilesystemUsage) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (FilesystemUsage) Description() string {
	return "Reports a filesystem's space usage across different states."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
//
// The sum of all `system.filesystem.usage` values over the different
// `system.filesystem.state` attributes
// SHOULD equal the total storage capacity of the filesystem, that is
// `system.filesystem.limit`.
func (m FilesystemUsage) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// The sum of all `system.filesystem.usage` values over the different
// `system.filesystem.state` attributes
// SHOULD equal the total storage capacity of the filesystem, that is
// `system.filesystem.limit`.
func (m FilesystemUsage) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the identifier for the device where the
// filesystem resides.
func (FilesystemUsage) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// AttrFilesystemMode returns an optional attribute for the
// "system.filesystem.mode" semantic convention. It represents the filesystem
// mode.
func (FilesystemUsage) AttrFilesystemMode(val string) attribute.KeyValue {
	return attribute.String("system.filesystem.mode", val)
}

// AttrFilesystemMountpoint returns an optional attribute for the
// "system.filesystem.mountpoint" semantic convention. It represents the
// filesystem mount path.
func (FilesystemUsage) AttrFilesystemMountpoint(val string) attribute.KeyValue {
	return attribute.String("system.filesystem.mountpoint", val)
}

// AttrFilesystemState returns an optional attribute for the
// "system.filesystem.state" semantic convention. It represents the filesystem
// state.
func (FilesystemUsage) AttrFilesystemState(val FilesystemStateAttr) attribute.KeyValue {
	return attribute.String("system.filesystem.state", string(val))
}

// AttrFilesystemType returns an optional attribute for the
// "system.filesystem.type" semantic convention. It represents the filesystem
// type.
func (FilesystemUsage) AttrFilesystemType(val FilesystemTypeAttr) attribute.KeyValue {
	return attribute.String("system.filesystem.type", string(val))
}

// FilesystemUsageObservable is an instrument used to record metric values
// conforming to the "system.filesystem.usage" semantic conventions. It
// represents the reports a filesystem's space usage across different states.
//
// Stability: Development
type FilesystemUsageObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newFilesystemUsageObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Reports a filesystem's space usage across different states."),
	metric.WithUnit("By"),
}

// NewFilesystemUsageObservable returns a new FilesystemUsageObservable
// instrument.
//
// Stability: Development
func NewFilesystemUsageObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (FilesystemUsageObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return FilesystemUsageObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newFilesystemUsageObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newFilesystemUsageObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.filesystem.usage",
		opt...,
	)
	if err != nil {
		return FilesystemUsageObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return FilesystemUsageObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m FilesystemUsageObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (FilesystemUsageObservable) Name() string {
	return "system.filesystem.usage"
}

// Unit returns the semantic convention unit of the instrument
func (FilesystemUsageObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (FilesystemUsageObservable) Description() string {
	return "Reports a filesystem's space usage across different states."
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the identifier for the device where the
// filesystem resides.
func (FilesystemUsageObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// AttrFilesystemMode returns an optional attribute for the
// "system.filesystem.mode" semantic convention. It represents the filesystem
// mode.
func (FilesystemUsageObservable) AttrFilesystemMode(val string) attribute.KeyValue {
	return attribute.String("system.filesystem.mode", val)
}

// AttrFilesystemMountpoint returns an optional attribute for the
// "system.filesystem.mountpoint" semantic convention. It represents the
// filesystem mount path.
func (FilesystemUsageObservable) AttrFilesystemMountpoint(val string) attribute.KeyValue {
	return attribute.String("system.filesystem.mountpoint", val)
}

// AttrFilesystemState returns an optional attribute for the
// "system.filesystem.state" semantic convention. It represents the filesystem
// state.
func (FilesystemUsageObservable) AttrFilesystemState(val FilesystemStateAttr) attribute.KeyValue {
	return attribute.String("system.filesystem.state", string(val))
}

// AttrFilesystemType returns an optional attribute for the
// "system.filesystem.type" semantic convention. It represents the filesystem
// type.
func (FilesystemUsageObservable) AttrFilesystemType(val FilesystemTypeAttr) attribute.KeyValue {
	return attribute.String("system.filesystem.type", string(val))
}

// FilesystemUtilization is an instrument used to record metric values conforming
// to the "system.filesystem.utilization" semantic conventions. It represents the
// fraction of filesystem bytes used.
//
// Stability: Development
type FilesystemUtilization struct {
	metric.Float64Gauge
}

var newFilesystemUtilizationOpts = []metric.Float64GaugeOption{
	metric.WithDescription("Fraction of filesystem bytes used."),
	metric.WithUnit("1"),
}

// NewFilesystemUtilization returns a new FilesystemUtilization instrument.
//
// Stability: Development
func NewFilesystemUtilization(
	m metric.Meter,
	opt ...metric.Float64GaugeOption,
) (FilesystemUtilization, error) {
	// Check if the meter is nil.
	if m == nil {
		return FilesystemUtilization{noop.Float64Gauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newFilesystemUtilizationOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newFilesystemUtilizationOpts...)
	}

	i, err := m.Float64Gauge(
		"system.filesystem.utilization",
		opt...,
	)
	if err != nil {
		return FilesystemUtilization{noop.Float64Gauge{}}, err
	}
	return FilesystemUtilization{i}, nil
}

// Inst returns the underlying metric instrument.
func (m FilesystemUtilization) Inst() metric.Float64Gauge {
	return m.Float64Gauge
}

// Name returns the semantic convention name of the instrument.
func (FilesystemUtilization) Name() string {
	return "system.filesystem.utilization"
}

// Unit returns the semantic convention unit of the instrument
func (FilesystemUtilization) Unit() string {
	return "1"
}

// Description returns the semantic convention description of the instrument
func (FilesystemUtilization) Description() string {
	return "Fraction of filesystem bytes used."
}

// Record records val to the current distribution for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m FilesystemUtilization) Record(
	ctx context.Context,
	val float64,
	attrs ...attribute.KeyValue,
) {
	if !m.Float64Gauge.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Gauge.Record(ctx, val)
		return
	}

	o := metricpool.RecordOptions()
	defer metricpool.PutRecordOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Float64Gauge.Record(ctx, val, *o...)
}

// RecordSet records val to the current distribution for set.
func (m FilesystemUtilization) RecordSet(ctx context.Context, val float64, set attribute.Set) {
	if !m.Float64Gauge.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Gauge.Record(ctx, val)
		return
	}

	o := metricpool.RecordOptions()
	defer metricpool.PutRecordOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Gauge.Record(ctx, val, *o...)
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the identifier for the device where the
// filesystem resides.
func (FilesystemUtilization) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// AttrFilesystemMode returns an optional attribute for the
// "system.filesystem.mode" semantic convention. It represents the filesystem
// mode.
func (FilesystemUtilization) AttrFilesystemMode(val string) attribute.KeyValue {
	return attribute.String("system.filesystem.mode", val)
}

// AttrFilesystemMountpoint returns an optional attribute for the
// "system.filesystem.mountpoint" semantic convention. It represents the
// filesystem mount path.
func (FilesystemUtilization) AttrFilesystemMountpoint(val string) attribute.KeyValue {
	return attribute.String("system.filesystem.mountpoint", val)
}

// AttrFilesystemState returns an optional attribute for the
// "system.filesystem.state" semantic convention. It represents the filesystem
// state.
func (FilesystemUtilization) AttrFilesystemState(val FilesystemStateAttr) attribute.KeyValue {
	return attribute.String("system.filesystem.state", string(val))
}

// AttrFilesystemType returns an optional attribute for the
// "system.filesystem.type" semantic convention. It represents the filesystem
// type.
func (FilesystemUtilization) AttrFilesystemType(val FilesystemTypeAttr) attribute.KeyValue {
	return attribute.String("system.filesystem.type", string(val))
}

// FilesystemUtilizationObservable is an instrument used to record metric values
// conforming to the "system.filesystem.utilization" semantic conventions. It
// represents the fraction of filesystem bytes used.
//
// Stability: Development
type FilesystemUtilizationObservable struct {
	metric.Float64ObservableGauge
}

var newFilesystemUtilizationObservableOpts = []metric.Float64ObservableGaugeOption{
	metric.WithDescription("Fraction of filesystem bytes used."),
	metric.WithUnit("1"),
}

// NewFilesystemUtilizationObservable returns a new
// FilesystemUtilizationObservable instrument.
//
// Stability: Development
func NewFilesystemUtilizationObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableGaugeOption,
) (FilesystemUtilizationObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return FilesystemUtilizationObservable{noop.Float64ObservableGauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newFilesystemUtilizationObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newFilesystemUtilizationObservableOpts...)
	}

	i, err := m.Float64ObservableGauge(
		"system.filesystem.utilization",
		opt...,
	)
	if err != nil {
		return FilesystemUtilizationObservable{noop.Float64ObservableGauge{}}, err
	}
	return FilesystemUtilizationObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m FilesystemUtilizationObservable) Inst() metric.Float64ObservableGauge {
	return m.Float64ObservableGauge
}

// Name returns the semantic convention name of the instrument.
func (FilesystemUtilizationObservable) Name() string {
	return "system.filesystem.utilization"
}

// Unit returns the semantic convention unit of the instrument
func (FilesystemUtilizationObservable) Unit() string {
	return "1"
}

// Description returns the semantic convention description of the instrument
func (FilesystemUtilizationObservable) Description() string {
	return "Fraction of filesystem bytes used."
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the identifier for the device where the
// filesystem resides.
func (FilesystemUtilizationObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// AttrFilesystemMode returns an optional attribute for the
// "system.filesystem.mode" semantic convention. It represents the filesystem
// mode.
func (FilesystemUtilizationObservable) AttrFilesystemMode(val string) attribute.KeyValue {
	return attribute.String("system.filesystem.mode", val)
}

// AttrFilesystemMountpoint returns an optional attribute for the
// "system.filesystem.mountpoint" semantic convention. It represents the
// filesystem mount path.
func (FilesystemUtilizationObservable) AttrFilesystemMountpoint(val string) attribute.KeyValue {
	return attribute.String("system.filesystem.mountpoint", val)
}

// AttrFilesystemState returns an optional attribute for the
// "system.filesystem.state" semantic convention. It represents the filesystem
// state.
func (FilesystemUtilizationObservable) AttrFilesystemState(val FilesystemStateAttr) attribute.KeyValue {
	return attribute.String("system.filesystem.state", string(val))
}

// AttrFilesystemType returns an optional attribute for the
// "system.filesystem.type" semantic convention. It represents the filesystem
// type.
func (FilesystemUtilizationObservable) AttrFilesystemType(val FilesystemTypeAttr) attribute.KeyValue {
	return attribute.String("system.filesystem.type", string(val))
}

// IOLinuxPressureFullTime is an instrument used to record metric values
// conforming to the "system.io.linux.pressure.full_time" semantic conventions.
// It represents the total time in which all non-idle tasks were stalled
// simultaneously waiting for IO.
//
// Stability: Development
type IOLinuxPressureFullTime struct {
	metric.Float64Counter
}

var newIOLinuxPressureFullTimeOpts = []metric.Float64CounterOption{
	metric.WithDescription("Total time in which all non-idle tasks were stalled simultaneously waiting for IO."),
	metric.WithUnit("s"),
}

// NewIOLinuxPressureFullTime returns a new IOLinuxPressureFullTime instrument.
//
// Stability: Development
func NewIOLinuxPressureFullTime(
	m metric.Meter,
	opt ...metric.Float64CounterOption,
) (IOLinuxPressureFullTime, error) {
	// Check if the meter is nil.
	if m == nil {
		return IOLinuxPressureFullTime{noop.Float64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newIOLinuxPressureFullTimeOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newIOLinuxPressureFullTimeOpts...)
	}

	i, err := m.Float64Counter(
		"system.io.linux.pressure.full_time",
		opt...,
	)
	if err != nil {
		return IOLinuxPressureFullTime{noop.Float64Counter{}}, err
	}
	return IOLinuxPressureFullTime{i}, nil
}

// Inst returns the underlying metric instrument.
func (m IOLinuxPressureFullTime) Inst() metric.Float64Counter {
	return m.Float64Counter
}

// Name returns the semantic convention name of the instrument.
func (IOLinuxPressureFullTime) Name() string {
	return "system.io.linux.pressure.full_time"
}

// Unit returns the semantic convention unit of the instrument
func (IOLinuxPressureFullTime) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (IOLinuxPressureFullTime) Description() string {
	return "Total time in which all non-idle tasks were stalled simultaneously waiting for IO."
}

// Add adds incr to the existing count for attrs.
//
// Read from the `total` field of the `full` line in `/proc/pressure/io`, which
// is reported in microseconds and SHOULD be converted to seconds.
// See Linux [Pressure Stall Information (PSI)] for details.
//
// The `full` time is a subset of the time reported by
// `system.io.linux.pressure.some_time`.
//
// [Pressure Stall Information (PSI)]: https://docs.kernel.org/accounting/psi.html
func (m IOLinuxPressureFullTime) Add(ctx context.Context, incr float64, attrs ...attribute.KeyValue) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Read from the `total` field of the `full` line in `/proc/pressure/io`, which
// is reported in microseconds and SHOULD be converted to seconds.
// See Linux [Pressure Stall Information (PSI)] for details.
//
// The `full` time is a subset of the time reported by
// `system.io.linux.pressure.some_time`.
//
// [Pressure Stall Information (PSI)]: https://docs.kernel.org/accounting/psi.html
func (m IOLinuxPressureFullTime) AddSet(ctx context.Context, incr float64, set attribute.Set) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// IOLinuxPressureFullTimeObservable is an instrument used to record metric
// values conforming to the "system.io.linux.pressure.full_time" semantic
// conventions. It represents the total time in which all non-idle tasks were
// stalled simultaneously waiting for IO.
//
// Stability: Development
type IOLinuxPressureFullTimeObservable struct {
	metric.Float64ObservableCounter
}

var newIOLinuxPressureFullTimeObservableOpts = []metric.Float64ObservableCounterOption{
	metric.WithDescription("Total time in which all non-idle tasks were stalled simultaneously waiting for IO."),
	metric.WithUnit("s"),
}

// NewIOLinuxPressureFullTimeObservable returns a new
// IOLinuxPressureFullTimeObservable instrument.
//
// Stability: Development
func NewIOLinuxPressureFullTimeObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableCounterOption,
) (IOLinuxPressureFullTimeObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return IOLinuxPressureFullTimeObservable{noop.Float64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newIOLinuxPressureFullTimeObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newIOLinuxPressureFullTimeObservableOpts...)
	}

	i, err := m.Float64ObservableCounter(
		"system.io.linux.pressure.full_time",
		opt...,
	)
	if err != nil {
		return IOLinuxPressureFullTimeObservable{noop.Float64ObservableCounter{}}, err
	}
	return IOLinuxPressureFullTimeObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m IOLinuxPressureFullTimeObservable) Inst() metric.Float64ObservableCounter {
	return m.Float64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (IOLinuxPressureFullTimeObservable) Name() string {
	return "system.io.linux.pressure.full_time"
}

// Unit returns the semantic convention unit of the instrument
func (IOLinuxPressureFullTimeObservable) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (IOLinuxPressureFullTimeObservable) Description() string {
	return "Total time in which all non-idle tasks were stalled simultaneously waiting for IO."
}

// IOLinuxPressureSomeTime is an instrument used to record metric values
// conforming to the "system.io.linux.pressure.some_time" semantic conventions.
// It represents the total time in which at least some non-idle tasks were
// stalled waiting for IO.
//
// Stability: Development
type IOLinuxPressureSomeTime struct {
	metric.Float64Counter
}

var newIOLinuxPressureSomeTimeOpts = []metric.Float64CounterOption{
	metric.WithDescription("Total time in which at least some non-idle tasks were stalled waiting for IO."),
	metric.WithUnit("s"),
}

// NewIOLinuxPressureSomeTime returns a new IOLinuxPressureSomeTime instrument.
//
// Stability: Development
func NewIOLinuxPressureSomeTime(
	m metric.Meter,
	opt ...metric.Float64CounterOption,
) (IOLinuxPressureSomeTime, error) {
	// Check if the meter is nil.
	if m == nil {
		return IOLinuxPressureSomeTime{noop.Float64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newIOLinuxPressureSomeTimeOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newIOLinuxPressureSomeTimeOpts...)
	}

	i, err := m.Float64Counter(
		"system.io.linux.pressure.some_time",
		opt...,
	)
	if err != nil {
		return IOLinuxPressureSomeTime{noop.Float64Counter{}}, err
	}
	return IOLinuxPressureSomeTime{i}, nil
}

// Inst returns the underlying metric instrument.
func (m IOLinuxPressureSomeTime) Inst() metric.Float64Counter {
	return m.Float64Counter
}

// Name returns the semantic convention name of the instrument.
func (IOLinuxPressureSomeTime) Name() string {
	return "system.io.linux.pressure.some_time"
}

// Unit returns the semantic convention unit of the instrument
func (IOLinuxPressureSomeTime) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (IOLinuxPressureSomeTime) Description() string {
	return "Total time in which at least some non-idle tasks were stalled waiting for IO."
}

// Add adds incr to the existing count for attrs.
//
// Read from the `total` field of the `some` line in `/proc/pressure/io`, which
// is reported in microseconds and SHOULD be converted to seconds.
// See Linux [Pressure Stall Information (PSI)] for details.
//
// [Pressure Stall Information (PSI)]: https://docs.kernel.org/accounting/psi.html
func (m IOLinuxPressureSomeTime) Add(ctx context.Context, incr float64, attrs ...attribute.KeyValue) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Read from the `total` field of the `some` line in `/proc/pressure/io`, which
// is reported in microseconds and SHOULD be converted to seconds.
// See Linux [Pressure Stall Information (PSI)] for details.
//
// [Pressure Stall Information (PSI)]: https://docs.kernel.org/accounting/psi.html
func (m IOLinuxPressureSomeTime) AddSet(ctx context.Context, incr float64, set attribute.Set) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// IOLinuxPressureSomeTimeObservable is an instrument used to record metric
// values conforming to the "system.io.linux.pressure.some_time" semantic
// conventions. It represents the total time in which at least some non-idle
// tasks were stalled waiting for IO.
//
// Stability: Development
type IOLinuxPressureSomeTimeObservable struct {
	metric.Float64ObservableCounter
}

var newIOLinuxPressureSomeTimeObservableOpts = []metric.Float64ObservableCounterOption{
	metric.WithDescription("Total time in which at least some non-idle tasks were stalled waiting for IO."),
	metric.WithUnit("s"),
}

// NewIOLinuxPressureSomeTimeObservable returns a new
// IOLinuxPressureSomeTimeObservable instrument.
//
// Stability: Development
func NewIOLinuxPressureSomeTimeObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableCounterOption,
) (IOLinuxPressureSomeTimeObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return IOLinuxPressureSomeTimeObservable{noop.Float64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newIOLinuxPressureSomeTimeObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newIOLinuxPressureSomeTimeObservableOpts...)
	}

	i, err := m.Float64ObservableCounter(
		"system.io.linux.pressure.some_time",
		opt...,
	)
	if err != nil {
		return IOLinuxPressureSomeTimeObservable{noop.Float64ObservableCounter{}}, err
	}
	return IOLinuxPressureSomeTimeObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m IOLinuxPressureSomeTimeObservable) Inst() metric.Float64ObservableCounter {
	return m.Float64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (IOLinuxPressureSomeTimeObservable) Name() string {
	return "system.io.linux.pressure.some_time"
}

// Unit returns the semantic convention unit of the instrument
func (IOLinuxPressureSomeTimeObservable) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (IOLinuxPressureSomeTimeObservable) Description() string {
	return "Total time in which at least some non-idle tasks were stalled waiting for IO."
}

// IrqLinuxPressureFullTime is an instrument used to record metric values
// conforming to the "system.irq.linux.pressure.full_time" semantic conventions.
// It represents the total time in which all non-idle tasks were stalled due to
// IRQ or softirq handling.
//
// Stability: Development
type IrqLinuxPressureFullTime struct {
	metric.Float64Counter
}

var newIrqLinuxPressureFullTimeOpts = []metric.Float64CounterOption{
	metric.WithDescription("Total time in which all non-idle tasks were stalled due to IRQ or softirq handling."),
	metric.WithUnit("s"),
}

// NewIrqLinuxPressureFullTime returns a new IrqLinuxPressureFullTime instrument.
//
// Stability: Development
func NewIrqLinuxPressureFullTime(
	m metric.Meter,
	opt ...metric.Float64CounterOption,
) (IrqLinuxPressureFullTime, error) {
	// Check if the meter is nil.
	if m == nil {
		return IrqLinuxPressureFullTime{noop.Float64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newIrqLinuxPressureFullTimeOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newIrqLinuxPressureFullTimeOpts...)
	}

	i, err := m.Float64Counter(
		"system.irq.linux.pressure.full_time",
		opt...,
	)
	if err != nil {
		return IrqLinuxPressureFullTime{noop.Float64Counter{}}, err
	}
	return IrqLinuxPressureFullTime{i}, nil
}

// Inst returns the underlying metric instrument.
func (m IrqLinuxPressureFullTime) Inst() metric.Float64Counter {
	return m.Float64Counter
}

// Name returns the semantic convention name of the instrument.
func (IrqLinuxPressureFullTime) Name() string {
	return "system.irq.linux.pressure.full_time"
}

// Unit returns the semantic convention unit of the instrument
func (IrqLinuxPressureFullTime) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (IrqLinuxPressureFullTime) Description() string {
	return "Total time in which all non-idle tasks were stalled due to IRQ or softirq handling."
}

// Add adds incr to the existing count for attrs.
//
// Read from the `total` field of the `full` line in `/proc/pressure/irq`, which
// is reported in microseconds and SHOULD be converted to seconds.
// See Linux [Pressure Stall Information (PSI)] for details.
//
// IRQ pressure only reports a `full` line. `/proc/pressure/irq` is only
// available on kernels built with `CONFIG_IRQ_TIME_ACCOUNTING` (Linux 6.1 or
// later).
//
// [Pressure Stall Information (PSI)]: https://docs.kernel.org/accounting/psi.html
func (m IrqLinuxPressureFullTime) Add(ctx context.Context, incr float64, attrs ...attribute.KeyValue) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Read from the `total` field of the `full` line in `/proc/pressure/irq`, which
// is reported in microseconds and SHOULD be converted to seconds.
// See Linux [Pressure Stall Information (PSI)] for details.
//
// IRQ pressure only reports a `full` line. `/proc/pressure/irq` is only
// available on kernels built with `CONFIG_IRQ_TIME_ACCOUNTING` (Linux 6.1 or
// later).
//
// [Pressure Stall Information (PSI)]: https://docs.kernel.org/accounting/psi.html
func (m IrqLinuxPressureFullTime) AddSet(ctx context.Context, incr float64, set attribute.Set) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// IrqLinuxPressureFullTimeObservable is an instrument used to record metric
// values conforming to the "system.irq.linux.pressure.full_time" semantic
// conventions. It represents the total time in which all non-idle tasks were
// stalled due to IRQ or softirq handling.
//
// Stability: Development
type IrqLinuxPressureFullTimeObservable struct {
	metric.Float64ObservableCounter
}

var newIrqLinuxPressureFullTimeObservableOpts = []metric.Float64ObservableCounterOption{
	metric.WithDescription("Total time in which all non-idle tasks were stalled due to IRQ or softirq handling."),
	metric.WithUnit("s"),
}

// NewIrqLinuxPressureFullTimeObservable returns a new
// IrqLinuxPressureFullTimeObservable instrument.
//
// Stability: Development
func NewIrqLinuxPressureFullTimeObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableCounterOption,
) (IrqLinuxPressureFullTimeObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return IrqLinuxPressureFullTimeObservable{noop.Float64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newIrqLinuxPressureFullTimeObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newIrqLinuxPressureFullTimeObservableOpts...)
	}

	i, err := m.Float64ObservableCounter(
		"system.irq.linux.pressure.full_time",
		opt...,
	)
	if err != nil {
		return IrqLinuxPressureFullTimeObservable{noop.Float64ObservableCounter{}}, err
	}
	return IrqLinuxPressureFullTimeObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m IrqLinuxPressureFullTimeObservable) Inst() metric.Float64ObservableCounter {
	return m.Float64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (IrqLinuxPressureFullTimeObservable) Name() string {
	return "system.irq.linux.pressure.full_time"
}

// Unit returns the semantic convention unit of the instrument
func (IrqLinuxPressureFullTimeObservable) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (IrqLinuxPressureFullTimeObservable) Description() string {
	return "Total time in which all non-idle tasks were stalled due to IRQ or softirq handling."
}

// MemoryLimit is an instrument used to record metric values conforming to the
// "system.memory.limit" semantic conventions. It represents the total virtual
// memory available in the system.
//
// Stability: Development
type MemoryLimit struct {
	metric.Int64UpDownCounter
}

var newMemoryLimitOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Total virtual memory available in the system."),
	metric.WithUnit("By"),
}

// NewMemoryLimit returns a new MemoryLimit instrument.
//
// Stability: Development
func NewMemoryLimit(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (MemoryLimit, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLimit{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLimitOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLimitOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.memory.limit",
		opt...,
	)
	if err != nil {
		return MemoryLimit{noop.Int64UpDownCounter{}}, err
	}
	return MemoryLimit{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLimit) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLimit) Name() string {
	return "system.memory.limit"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLimit) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLimit) Description() string {
	return "Total virtual memory available in the system."
}

// Add adds incr to the existing count for attrs.
func (m MemoryLimit) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m MemoryLimit) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// MemoryLimitObservable is an instrument used to record metric values conforming
// to the "system.memory.limit" semantic conventions. It represents the total
// virtual memory available in the system.
//
// Stability: Development
type MemoryLimitObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryLimitObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Total virtual memory available in the system."),
	metric.WithUnit("By"),
}

// NewMemoryLimitObservable returns a new MemoryLimitObservable instrument.
//
// Stability: Development
func NewMemoryLimitObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryLimitObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLimitObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLimitObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLimitObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.limit",
		opt...,
	)
	if err != nil {
		return MemoryLimitObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryLimitObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLimitObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLimitObservable) Name() string {
	return "system.memory.limit"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLimitObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLimitObservable) Description() string {
	return "Total virtual memory available in the system."
}

// MemoryLinuxAvailable is an instrument used to record metric values conforming
// to the "system.memory.linux.available" semantic conventions. It represents an
// estimate of how much memory is available for starting new applications,
// without causing swapping.
//
// Stability: Development
type MemoryLinuxAvailable struct {
	metric.Int64UpDownCounter
}

var newMemoryLinuxAvailableOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("An estimate of how much memory is available for starting new applications, without causing swapping."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxAvailable returns a new MemoryLinuxAvailable instrument.
//
// Stability: Development
func NewMemoryLinuxAvailable(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (MemoryLinuxAvailable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxAvailable{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxAvailableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxAvailableOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.memory.linux.available",
		opt...,
	)
	if err != nil {
		return MemoryLinuxAvailable{noop.Int64UpDownCounter{}}, err
	}
	return MemoryLinuxAvailable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxAvailable) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxAvailable) Name() string {
	return "system.memory.linux.available"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxAvailable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxAvailable) Description() string {
	return "An estimate of how much memory is available for starting new applications, without causing swapping."
}

// Add adds incr to the existing count for attrs.
//
// This is equivalent to the `system.memory.usage` metric with `state=available`
// .
// Linux starting from 3.14 exports "available" memory. It takes "free" memory as
// a baseline, and then factors in kernel-specific values.
// This is supposed to be more accurate than just "free" memory.
// For reference, see the calculations [here].
// See also `MemAvailable` in [/proc/meminfo].
//
// [here]: https://superuser.com/a/980821?link-check=no&last-validated=2026-11-04
// [/proc/meminfo]: https://man7.org/linux/man-pages/man5/proc.5.html
func (m MemoryLinuxAvailable) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// This is equivalent to the `system.memory.usage` metric with `state=available`
// .
// Linux starting from 3.14 exports "available" memory. It takes "free" memory as
// a baseline, and then factors in kernel-specific values.
// This is supposed to be more accurate than just "free" memory.
// For reference, see the calculations [here].
// See also `MemAvailable` in [/proc/meminfo].
//
// [here]: https://superuser.com/a/980821?link-check=no&last-validated=2026-11-04
// [/proc/meminfo]: https://man7.org/linux/man-pages/man5/proc.5.html
func (m MemoryLinuxAvailable) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// MemoryLinuxAvailableObservable is an instrument used to record metric values
// conforming to the "system.memory.linux.available" semantic conventions. It
// represents an estimate of how much memory is available for starting new
// applications, without causing swapping.
//
// Stability: Development
type MemoryLinuxAvailableObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryLinuxAvailableObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("An estimate of how much memory is available for starting new applications, without causing swapping."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxAvailableObservable returns a new MemoryLinuxAvailableObservable
// instrument.
//
// Stability: Development
func NewMemoryLinuxAvailableObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryLinuxAvailableObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxAvailableObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxAvailableObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxAvailableObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.linux.available",
		opt...,
	)
	if err != nil {
		return MemoryLinuxAvailableObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryLinuxAvailableObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxAvailableObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxAvailableObservable) Name() string {
	return "system.memory.linux.available"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxAvailableObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxAvailableObservable) Description() string {
	return "An estimate of how much memory is available for starting new applications, without causing swapping."
}

// MemoryLinuxBuffers is an instrument used to record metric values conforming to
// the "system.memory.linux.buffers" semantic conventions. It represents the
// memory used by kernel buffers.
//
// Stability: Development
type MemoryLinuxBuffers struct {
	metric.Int64UpDownCounter
}

var newMemoryLinuxBuffersOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Memory used by kernel buffers."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxBuffers returns a new MemoryLinuxBuffers instrument.
//
// Stability: Development
func NewMemoryLinuxBuffers(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (MemoryLinuxBuffers, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxBuffers{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxBuffersOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxBuffersOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.memory.linux.buffers",
		opt...,
	)
	if err != nil {
		return MemoryLinuxBuffers{noop.Int64UpDownCounter{}}, err
	}
	return MemoryLinuxBuffers{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxBuffers) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxBuffers) Name() string {
	return "system.memory.linux.buffers"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxBuffers) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxBuffers) Description() string {
	return "Memory used by kernel buffers."
}

// Add adds incr to the existing count for attrs.
//
// Equivalent of `buffers` from [`free` command] or
// `Buffers` from [`/proc/meminfo`].
//
// [`free` command]: https://man7.org/linux/man-pages/man1/free.1.html
// [`/proc/meminfo`]: https://man7.org/linux/man-pages/man5/proc.5.html
func (m MemoryLinuxBuffers) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Equivalent of `buffers` from [`free` command] or
// `Buffers` from [`/proc/meminfo`].
//
// [`free` command]: https://man7.org/linux/man-pages/man1/free.1.html
// [`/proc/meminfo`]: https://man7.org/linux/man-pages/man5/proc.5.html
func (m MemoryLinuxBuffers) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// MemoryLinuxBuffersObservable is an instrument used to record metric values
// conforming to the "system.memory.linux.buffers" semantic conventions. It
// represents the memory used by kernel buffers.
//
// Stability: Development
type MemoryLinuxBuffersObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryLinuxBuffersObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Memory used by kernel buffers."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxBuffersObservable returns a new MemoryLinuxBuffersObservable
// instrument.
//
// Stability: Development
func NewMemoryLinuxBuffersObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryLinuxBuffersObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxBuffersObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxBuffersObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxBuffersObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.linux.buffers",
		opt...,
	)
	if err != nil {
		return MemoryLinuxBuffersObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryLinuxBuffersObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxBuffersObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxBuffersObservable) Name() string {
	return "system.memory.linux.buffers"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxBuffersObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxBuffersObservable) Description() string {
	return "Memory used by kernel buffers."
}

// MemoryLinuxCached is an instrument used to record metric values conforming to
// the "system.memory.linux.cached" semantic conventions. It represents the
// memory used by the page cache.
//
// Stability: Development
type MemoryLinuxCached struct {
	metric.Int64UpDownCounter
}

var newMemoryLinuxCachedOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Memory used by the page cache."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxCached returns a new MemoryLinuxCached instrument.
//
// Stability: Development
func NewMemoryLinuxCached(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (MemoryLinuxCached, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxCached{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxCachedOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxCachedOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.memory.linux.cached",
		opt...,
	)
	if err != nil {
		return MemoryLinuxCached{noop.Int64UpDownCounter{}}, err
	}
	return MemoryLinuxCached{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxCached) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxCached) Name() string {
	return "system.memory.linux.cached"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxCached) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxCached) Description() string {
	return "Memory used by the page cache."
}

// Add adds incr to the existing count for attrs.
//
// Corresponds to `Cached` from [`/proc/meminfo`].
// Note that the `cache` column of the [`free` command]
// also includes reclaimable slab memory (`SReclaimable`), which is reported by
// `system.memory.linux.slab.usage`.
//
// [`/proc/meminfo`]: https://man7.org/linux/man-pages/man5/proc.5.html
// [`free` command]: https://man7.org/linux/man-pages/man1/free.1.html
func (m MemoryLinuxCached) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Corresponds to `Cached` from [`/proc/meminfo`].
// Note that the `cache` column of the [`free` command]
// also includes reclaimable slab memory (`SReclaimable`), which is reported by
// `system.memory.linux.slab.usage`.
//
// [`/proc/meminfo`]: https://man7.org/linux/man-pages/man5/proc.5.html
// [`free` command]: https://man7.org/linux/man-pages/man1/free.1.html
func (m MemoryLinuxCached) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// MemoryLinuxCachedObservable is an instrument used to record metric values
// conforming to the "system.memory.linux.cached" semantic conventions. It
// represents the memory used by the page cache.
//
// Stability: Development
type MemoryLinuxCachedObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryLinuxCachedObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Memory used by the page cache."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxCachedObservable returns a new MemoryLinuxCachedObservable
// instrument.
//
// Stability: Development
func NewMemoryLinuxCachedObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryLinuxCachedObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxCachedObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxCachedObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxCachedObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.linux.cached",
		opt...,
	)
	if err != nil {
		return MemoryLinuxCachedObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryLinuxCachedObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxCachedObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxCachedObservable) Name() string {
	return "system.memory.linux.cached"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxCachedObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxCachedObservable) Description() string {
	return "Memory used by the page cache."
}

// MemoryLinuxFree is an instrument used to record metric values conforming to
// the "system.memory.linux.free" semantic conventions. It represents the
// physical memory left completely unused by the system, excluding memory used by
// buffers and the page cache.
//
// Stability: Development
type MemoryLinuxFree struct {
	metric.Int64UpDownCounter
}

var newMemoryLinuxFreeOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Physical memory left completely unused by the system, excluding memory used by buffers and the page cache."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxFree returns a new MemoryLinuxFree instrument.
//
// Stability: Development
func NewMemoryLinuxFree(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (MemoryLinuxFree, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxFree{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxFreeOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxFreeOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.memory.linux.free",
		opt...,
	)
	if err != nil {
		return MemoryLinuxFree{noop.Int64UpDownCounter{}}, err
	}
	return MemoryLinuxFree{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxFree) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxFree) Name() string {
	return "system.memory.linux.free"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxFree) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxFree) Description() string {
	return "Physical memory left completely unused by the system, excluding memory used by buffers and the page cache."
}

// Add adds incr to the existing count for attrs.
//
// Equivalent of `free` from [`free` command] or
// `MemFree` from [`/proc/meminfo`].
// This value does not reflect the memory available for starting new
// applications, see `system.memory.linux.available` instead.
//
// [`free` command]: https://man7.org/linux/man-pages/man1/free.1.html
// [`/proc/meminfo`]: https://man7.org/linux/man-pages/man5/proc.5.html
func (m MemoryLinuxFree) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Equivalent of `free` from [`free` command] or
// `MemFree` from [`/proc/meminfo`].
// This value does not reflect the memory available for starting new
// applications, see `system.memory.linux.available` instead.
//
// [`free` command]: https://man7.org/linux/man-pages/man1/free.1.html
// [`/proc/meminfo`]: https://man7.org/linux/man-pages/man5/proc.5.html
func (m MemoryLinuxFree) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// MemoryLinuxFreeObservable is an instrument used to record metric values
// conforming to the "system.memory.linux.free" semantic conventions. It
// represents the physical memory left completely unused by the system, excluding
// memory used by buffers and the page cache.
//
// Stability: Development
type MemoryLinuxFreeObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryLinuxFreeObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Physical memory left completely unused by the system, excluding memory used by buffers and the page cache."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxFreeObservable returns a new MemoryLinuxFreeObservable
// instrument.
//
// Stability: Development
func NewMemoryLinuxFreeObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryLinuxFreeObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxFreeObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxFreeObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxFreeObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.linux.free",
		opt...,
	)
	if err != nil {
		return MemoryLinuxFreeObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryLinuxFreeObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxFreeObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxFreeObservable) Name() string {
	return "system.memory.linux.free"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxFreeObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxFreeObservable) Description() string {
	return "Physical memory left completely unused by the system, excluding memory used by buffers and the page cache."
}

// MemoryLinuxHugepagesLimit is an instrument used to record metric values
// conforming to the "system.memory.linux.hugepages.limit" semantic conventions.
// It represents the total number of hugepages available.
//
// Stability: Development
type MemoryLinuxHugepagesLimit struct {
	metric.Int64UpDownCounter
}

var newMemoryLinuxHugepagesLimitOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Total number of hugepages available."),
	metric.WithUnit("{page}"),
}

// NewMemoryLinuxHugepagesLimit returns a new MemoryLinuxHugepagesLimit
// instrument.
//
// Stability: Development
func NewMemoryLinuxHugepagesLimit(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (MemoryLinuxHugepagesLimit, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxHugepagesLimit{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxHugepagesLimitOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxHugepagesLimitOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.memory.linux.hugepages.limit",
		opt...,
	)
	if err != nil {
		return MemoryLinuxHugepagesLimit{noop.Int64UpDownCounter{}}, err
	}
	return MemoryLinuxHugepagesLimit{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxHugepagesLimit) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxHugepagesLimit) Name() string {
	return "system.memory.linux.hugepages.limit"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxHugepagesLimit) Unit() string {
	return "{page}"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxHugepagesLimit) Description() string {
	return "Total number of hugepages available."
}

// Add adds incr to the existing count for attrs.
func (m MemoryLinuxHugepagesLimit) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m MemoryLinuxHugepagesLimit) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// MemoryLinuxHugepagesLimitObservable is an instrument used to record metric
// values conforming to the "system.memory.linux.hugepages.limit" semantic
// conventions. It represents the total number of hugepages available.
//
// Stability: Development
type MemoryLinuxHugepagesLimitObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryLinuxHugepagesLimitObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Total number of hugepages available."),
	metric.WithUnit("{page}"),
}

// NewMemoryLinuxHugepagesLimitObservable returns a new
// MemoryLinuxHugepagesLimitObservable instrument.
//
// Stability: Development
func NewMemoryLinuxHugepagesLimitObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryLinuxHugepagesLimitObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxHugepagesLimitObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxHugepagesLimitObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxHugepagesLimitObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.linux.hugepages.limit",
		opt...,
	)
	if err != nil {
		return MemoryLinuxHugepagesLimitObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryLinuxHugepagesLimitObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxHugepagesLimitObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxHugepagesLimitObservable) Name() string {
	return "system.memory.linux.hugepages.limit"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxHugepagesLimitObservable) Unit() string {
	return "{page}"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxHugepagesLimitObservable) Description() string {
	return "Total number of hugepages available."
}

// MemoryLinuxHugepagesPageSize is an instrument used to record metric values
// conforming to the "system.memory.linux.hugepages.page_size" semantic
// conventions. It represents the system hugepage size in bytes.
//
// Stability: Development
type MemoryLinuxHugepagesPageSize struct {
	metric.Int64UpDownCounter
}

var newMemoryLinuxHugepagesPageSizeOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("System hugepage size in bytes."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxHugepagesPageSize returns a new MemoryLinuxHugepagesPageSize
// instrument.
//
// Stability: Development
func NewMemoryLinuxHugepagesPageSize(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (MemoryLinuxHugepagesPageSize, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxHugepagesPageSize{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxHugepagesPageSizeOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxHugepagesPageSizeOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.memory.linux.hugepages.page_size",
		opt...,
	)
	if err != nil {
		return MemoryLinuxHugepagesPageSize{noop.Int64UpDownCounter{}}, err
	}
	return MemoryLinuxHugepagesPageSize{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxHugepagesPageSize) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxHugepagesPageSize) Name() string {
	return "system.memory.linux.hugepages.page_size"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxHugepagesPageSize) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxHugepagesPageSize) Description() string {
	return "System hugepage size in bytes."
}

// Add adds incr to the existing count for attrs.
func (m MemoryLinuxHugepagesPageSize) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m MemoryLinuxHugepagesPageSize) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// MemoryLinuxHugepagesPageSizeObservable is an instrument used to record metric
// values conforming to the "system.memory.linux.hugepages.page_size" semantic
// conventions. It represents the system hugepage size in bytes.
//
// Stability: Development
type MemoryLinuxHugepagesPageSizeObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryLinuxHugepagesPageSizeObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("System hugepage size in bytes."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxHugepagesPageSizeObservable returns a new
// MemoryLinuxHugepagesPageSizeObservable instrument.
//
// Stability: Development
func NewMemoryLinuxHugepagesPageSizeObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryLinuxHugepagesPageSizeObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxHugepagesPageSizeObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxHugepagesPageSizeObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxHugepagesPageSizeObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.linux.hugepages.page_size",
		opt...,
	)
	if err != nil {
		return MemoryLinuxHugepagesPageSizeObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryLinuxHugepagesPageSizeObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxHugepagesPageSizeObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxHugepagesPageSizeObservable) Name() string {
	return "system.memory.linux.hugepages.page_size"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxHugepagesPageSizeObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxHugepagesPageSizeObservable) Description() string {
	return "System hugepage size in bytes."
}

// MemoryLinuxHugepagesReserved is an instrument used to record metric values
// conforming to the "system.memory.linux.hugepages.reserved" semantic
// conventions. It represents the number of reserved hugepages.
//
// Stability: Development
type MemoryLinuxHugepagesReserved struct {
	metric.Int64UpDownCounter
}

var newMemoryLinuxHugepagesReservedOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Number of reserved hugepages."),
	metric.WithUnit("{page}"),
}

// NewMemoryLinuxHugepagesReserved returns a new MemoryLinuxHugepagesReserved
// instrument.
//
// Stability: Development
func NewMemoryLinuxHugepagesReserved(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (MemoryLinuxHugepagesReserved, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxHugepagesReserved{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxHugepagesReservedOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxHugepagesReservedOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.memory.linux.hugepages.reserved",
		opt...,
	)
	if err != nil {
		return MemoryLinuxHugepagesReserved{noop.Int64UpDownCounter{}}, err
	}
	return MemoryLinuxHugepagesReserved{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxHugepagesReserved) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxHugepagesReserved) Name() string {
	return "system.memory.linux.hugepages.reserved"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxHugepagesReserved) Unit() string {
	return "{page}"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxHugepagesReserved) Description() string {
	return "Number of reserved hugepages."
}

// Add adds incr to the existing count for attrs.
//
// Hugepages for which a commitment to allocate has been made, but no allocation
// has yet been made.
// This is reported as a separate metric rather than a `usage` state because
// reserved pages are already counted in `free` pages.
// They represent a subset of free pages that cannot be used for non-reserved
// allocations.
func (m MemoryLinuxHugepagesReserved) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Hugepages for which a commitment to allocate has been made, but no allocation
// has yet been made.
// This is reported as a separate metric rather than a `usage` state because
// reserved pages are already counted in `free` pages.
// They represent a subset of free pages that cannot be used for non-reserved
// allocations.
func (m MemoryLinuxHugepagesReserved) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// MemoryLinuxHugepagesReservedObservable is an instrument used to record metric
// values conforming to the "system.memory.linux.hugepages.reserved" semantic
// conventions. It represents the number of reserved hugepages.
//
// Stability: Development
type MemoryLinuxHugepagesReservedObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryLinuxHugepagesReservedObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Number of reserved hugepages."),
	metric.WithUnit("{page}"),
}

// NewMemoryLinuxHugepagesReservedObservable returns a new
// MemoryLinuxHugepagesReservedObservable instrument.
//
// Stability: Development
func NewMemoryLinuxHugepagesReservedObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryLinuxHugepagesReservedObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxHugepagesReservedObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxHugepagesReservedObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxHugepagesReservedObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.linux.hugepages.reserved",
		opt...,
	)
	if err != nil {
		return MemoryLinuxHugepagesReservedObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryLinuxHugepagesReservedObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxHugepagesReservedObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxHugepagesReservedObservable) Name() string {
	return "system.memory.linux.hugepages.reserved"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxHugepagesReservedObservable) Unit() string {
	return "{page}"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxHugepagesReservedObservable) Description() string {
	return "Number of reserved hugepages."
}

// MemoryLinuxHugepagesSurplus is an instrument used to record metric values
// conforming to the "system.memory.linux.hugepages.surplus" semantic
// conventions. It represents the number of surplus hugepages.
//
// Stability: Development
type MemoryLinuxHugepagesSurplus struct {
	metric.Int64UpDownCounter
}

var newMemoryLinuxHugepagesSurplusOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Number of surplus hugepages."),
	metric.WithUnit("{page}"),
}

// NewMemoryLinuxHugepagesSurplus returns a new MemoryLinuxHugepagesSurplus
// instrument.
//
// Stability: Development
func NewMemoryLinuxHugepagesSurplus(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (MemoryLinuxHugepagesSurplus, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxHugepagesSurplus{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxHugepagesSurplusOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxHugepagesSurplusOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.memory.linux.hugepages.surplus",
		opt...,
	)
	if err != nil {
		return MemoryLinuxHugepagesSurplus{noop.Int64UpDownCounter{}}, err
	}
	return MemoryLinuxHugepagesSurplus{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxHugepagesSurplus) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxHugepagesSurplus) Name() string {
	return "system.memory.linux.hugepages.surplus"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxHugepagesSurplus) Unit() string {
	return "{page}"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxHugepagesSurplus) Description() string {
	return "Number of surplus hugepages."
}

// Add adds incr to the existing count for attrs.
//
// Overcommitted hugepages beyond the persistent pool.
// This is reported as a separate metric rather than a `usage` state because
// surplus pages can be in either `used` or `free` state.
// Including them in `usage` would break the convention that `usage` states sum
// to the `limit`.
func (m MemoryLinuxHugepagesSurplus) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Overcommitted hugepages beyond the persistent pool.
// This is reported as a separate metric rather than a `usage` state because
// surplus pages can be in either `used` or `free` state.
// Including them in `usage` would break the convention that `usage` states sum
// to the `limit`.
func (m MemoryLinuxHugepagesSurplus) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// MemoryLinuxHugepagesSurplusObservable is an instrument used to record metric
// values conforming to the "system.memory.linux.hugepages.surplus" semantic
// conventions. It represents the number of surplus hugepages.
//
// Stability: Development
type MemoryLinuxHugepagesSurplusObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryLinuxHugepagesSurplusObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Number of surplus hugepages."),
	metric.WithUnit("{page}"),
}

// NewMemoryLinuxHugepagesSurplusObservable returns a new
// MemoryLinuxHugepagesSurplusObservable instrument.
//
// Stability: Development
func NewMemoryLinuxHugepagesSurplusObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryLinuxHugepagesSurplusObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxHugepagesSurplusObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxHugepagesSurplusObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxHugepagesSurplusObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.linux.hugepages.surplus",
		opt...,
	)
	if err != nil {
		return MemoryLinuxHugepagesSurplusObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryLinuxHugepagesSurplusObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxHugepagesSurplusObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxHugepagesSurplusObservable) Name() string {
	return "system.memory.linux.hugepages.surplus"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxHugepagesSurplusObservable) Unit() string {
	return "{page}"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxHugepagesSurplusObservable) Description() string {
	return "Number of surplus hugepages."
}

// MemoryLinuxHugepagesUsage is an instrument used to record metric values
// conforming to the "system.memory.linux.hugepages.usage" semantic conventions.
// It represents the number of hugepages in use by state.
//
// Stability: Development
type MemoryLinuxHugepagesUsage struct {
	metric.Int64UpDownCounter
}

var newMemoryLinuxHugepagesUsageOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Number of hugepages in use by state."),
	metric.WithUnit("{page}"),
}

// NewMemoryLinuxHugepagesUsage returns a new MemoryLinuxHugepagesUsage
// instrument.
//
// Stability: Development
func NewMemoryLinuxHugepagesUsage(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (MemoryLinuxHugepagesUsage, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxHugepagesUsage{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxHugepagesUsageOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxHugepagesUsageOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.memory.linux.hugepages.usage",
		opt...,
	)
	if err != nil {
		return MemoryLinuxHugepagesUsage{noop.Int64UpDownCounter{}}, err
	}
	return MemoryLinuxHugepagesUsage{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxHugepagesUsage) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxHugepagesUsage) Name() string {
	return "system.memory.linux.hugepages.usage"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxHugepagesUsage) Unit() string {
	return "{page}"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxHugepagesUsage) Description() string {
	return "Number of hugepages in use by state."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m MemoryLinuxHugepagesUsage) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m MemoryLinuxHugepagesUsage) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AttrMemoryLinuxHugepagesState returns an optional attribute for the
// "system.memory.linux.hugepages.state" semantic convention. It represents the
// Linux HugePages memory state.
func (MemoryLinuxHugepagesUsage) AttrMemoryLinuxHugepagesState(val MemoryLinuxHugepagesStateAttr) attribute.KeyValue {
	return attribute.String("system.memory.linux.hugepages.state", string(val))
}

// MemoryLinuxHugepagesUsageObservable is an instrument used to record metric
// values conforming to the "system.memory.linux.hugepages.usage" semantic
// conventions. It represents the number of hugepages in use by state.
//
// Stability: Development
type MemoryLinuxHugepagesUsageObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryLinuxHugepagesUsageObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Number of hugepages in use by state."),
	metric.WithUnit("{page}"),
}

// NewMemoryLinuxHugepagesUsageObservable returns a new
// MemoryLinuxHugepagesUsageObservable instrument.
//
// Stability: Development
func NewMemoryLinuxHugepagesUsageObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryLinuxHugepagesUsageObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxHugepagesUsageObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxHugepagesUsageObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxHugepagesUsageObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.linux.hugepages.usage",
		opt...,
	)
	if err != nil {
		return MemoryLinuxHugepagesUsageObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryLinuxHugepagesUsageObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxHugepagesUsageObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxHugepagesUsageObservable) Name() string {
	return "system.memory.linux.hugepages.usage"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxHugepagesUsageObservable) Unit() string {
	return "{page}"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxHugepagesUsageObservable) Description() string {
	return "Number of hugepages in use by state."
}

// AttrMemoryLinuxHugepagesState returns an optional attribute for the
// "system.memory.linux.hugepages.state" semantic convention. It represents the
// Linux HugePages memory state.
func (MemoryLinuxHugepagesUsageObservable) AttrMemoryLinuxHugepagesState(val MemoryLinuxHugepagesStateAttr) attribute.KeyValue {
	return attribute.String("system.memory.linux.hugepages.state", string(val))
}

// MemoryLinuxHugepagesUtilization is an instrument used to record metric values
// conforming to the "system.memory.linux.hugepages.utilization" semantic
// conventions. It represents the percentage of hugepages in use by state.
//
// Stability: Development
type MemoryLinuxHugepagesUtilization struct {
	metric.Float64Gauge
}

var newMemoryLinuxHugepagesUtilizationOpts = []metric.Float64GaugeOption{
	metric.WithDescription("Percentage of hugepages in use by state."),
	metric.WithUnit("1"),
}

// NewMemoryLinuxHugepagesUtilization returns a new
// MemoryLinuxHugepagesUtilization instrument.
//
// Stability: Development
func NewMemoryLinuxHugepagesUtilization(
	m metric.Meter,
	opt ...metric.Float64GaugeOption,
) (MemoryLinuxHugepagesUtilization, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxHugepagesUtilization{noop.Float64Gauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxHugepagesUtilizationOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxHugepagesUtilizationOpts...)
	}

	i, err := m.Float64Gauge(
		"system.memory.linux.hugepages.utilization",
		opt...,
	)
	if err != nil {
		return MemoryLinuxHugepagesUtilization{noop.Float64Gauge{}}, err
	}
	return MemoryLinuxHugepagesUtilization{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxHugepagesUtilization) Inst() metric.Float64Gauge {
	return m.Float64Gauge
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxHugepagesUtilization) Name() string {
	return "system.memory.linux.hugepages.utilization"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxHugepagesUtilization) Unit() string {
	return "1"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxHugepagesUtilization) Description() string {
	return "Percentage of hugepages in use by state."
}

// Record records val to the current distribution for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m MemoryLinuxHugepagesUtilization) Record(
	ctx context.Context,
	val float64,
	attrs ...attribute.KeyValue,
) {
	if !m.Float64Gauge.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Gauge.Record(ctx, val)
		return
	}

	o := metricpool.RecordOptions()
	defer metricpool.PutRecordOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Float64Gauge.Record(ctx, val, *o...)
}

// RecordSet records val to the current distribution for set.
func (m MemoryLinuxHugepagesUtilization) RecordSet(ctx context.Context, val float64, set attribute.Set) {
	if !m.Float64Gauge.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Gauge.Record(ctx, val)
		return
	}

	o := metricpool.RecordOptions()
	defer metricpool.PutRecordOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Gauge.Record(ctx, val, *o...)
}

// AttrMemoryLinuxHugepagesState returns an optional attribute for the
// "system.memory.linux.hugepages.state" semantic convention. It represents the
// Linux HugePages memory state.
func (MemoryLinuxHugepagesUtilization) AttrMemoryLinuxHugepagesState(val MemoryLinuxHugepagesStateAttr) attribute.KeyValue {
	return attribute.String("system.memory.linux.hugepages.state", string(val))
}

// MemoryLinuxHugepagesUtilizationObservable is an instrument used to record
// metric values conforming to the "system.memory.linux.hugepages.utilization"
// semantic conventions. It represents the percentage of hugepages in use by
// state.
//
// Stability: Development
type MemoryLinuxHugepagesUtilizationObservable struct {
	metric.Float64ObservableGauge
}

var newMemoryLinuxHugepagesUtilizationObservableOpts = []metric.Float64ObservableGaugeOption{
	metric.WithDescription("Percentage of hugepages in use by state."),
	metric.WithUnit("1"),
}

// NewMemoryLinuxHugepagesUtilizationObservable returns a new
// MemoryLinuxHugepagesUtilizationObservable instrument.
//
// Stability: Development
func NewMemoryLinuxHugepagesUtilizationObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableGaugeOption,
) (MemoryLinuxHugepagesUtilizationObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxHugepagesUtilizationObservable{noop.Float64ObservableGauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxHugepagesUtilizationObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxHugepagesUtilizationObservableOpts...)
	}

	i, err := m.Float64ObservableGauge(
		"system.memory.linux.hugepages.utilization",
		opt...,
	)
	if err != nil {
		return MemoryLinuxHugepagesUtilizationObservable{noop.Float64ObservableGauge{}}, err
	}
	return MemoryLinuxHugepagesUtilizationObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxHugepagesUtilizationObservable) Inst() metric.Float64ObservableGauge {
	return m.Float64ObservableGauge
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxHugepagesUtilizationObservable) Name() string {
	return "system.memory.linux.hugepages.utilization"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxHugepagesUtilizationObservable) Unit() string {
	return "1"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxHugepagesUtilizationObservable) Description() string {
	return "Percentage of hugepages in use by state."
}

// AttrMemoryLinuxHugepagesState returns an optional attribute for the
// "system.memory.linux.hugepages.state" semantic convention. It represents the
// Linux HugePages memory state.
func (MemoryLinuxHugepagesUtilizationObservable) AttrMemoryLinuxHugepagesState(val MemoryLinuxHugepagesStateAttr) attribute.KeyValue {
	return attribute.String("system.memory.linux.hugepages.state", string(val))
}

// MemoryLinuxPressureFullTime is an instrument used to record metric values
// conforming to the "system.memory.linux.pressure.full_time" semantic
// conventions. It represents the total time in which all non-idle tasks were
// stalled simultaneously due to a lack of memory.
//
// Stability: Development
type MemoryLinuxPressureFullTime struct {
	metric.Float64Counter
}

var newMemoryLinuxPressureFullTimeOpts = []metric.Float64CounterOption{
	metric.WithDescription("Total time in which all non-idle tasks were stalled simultaneously due to a lack of memory."),
	metric.WithUnit("s"),
}

// NewMemoryLinuxPressureFullTime returns a new MemoryLinuxPressureFullTime
// instrument.
//
// Stability: Development
func NewMemoryLinuxPressureFullTime(
	m metric.Meter,
	opt ...metric.Float64CounterOption,
) (MemoryLinuxPressureFullTime, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxPressureFullTime{noop.Float64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxPressureFullTimeOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxPressureFullTimeOpts...)
	}

	i, err := m.Float64Counter(
		"system.memory.linux.pressure.full_time",
		opt...,
	)
	if err != nil {
		return MemoryLinuxPressureFullTime{noop.Float64Counter{}}, err
	}
	return MemoryLinuxPressureFullTime{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxPressureFullTime) Inst() metric.Float64Counter {
	return m.Float64Counter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxPressureFullTime) Name() string {
	return "system.memory.linux.pressure.full_time"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxPressureFullTime) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxPressureFullTime) Description() string {
	return "Total time in which all non-idle tasks were stalled simultaneously due to a lack of memory."
}

// Add adds incr to the existing count for attrs.
//
// Read from the `total` field of the `full` line in `/proc/pressure/memory`,
// which is reported in microseconds and SHOULD be converted to seconds.
// See Linux [Pressure Stall Information (PSI)] for details.
//
// The `full` time is a subset of the time reported by
// `system.memory.linux.pressure.some_time`.
//
// [Pressure Stall Information (PSI)]: https://docs.kernel.org/accounting/psi.html
func (m MemoryLinuxPressureFullTime) Add(ctx context.Context, incr float64, attrs ...attribute.KeyValue) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Read from the `total` field of the `full` line in `/proc/pressure/memory`,
// which is reported in microseconds and SHOULD be converted to seconds.
// See Linux [Pressure Stall Information (PSI)] for details.
//
// The `full` time is a subset of the time reported by
// `system.memory.linux.pressure.some_time`.
//
// [Pressure Stall Information (PSI)]: https://docs.kernel.org/accounting/psi.html
func (m MemoryLinuxPressureFullTime) AddSet(ctx context.Context, incr float64, set attribute.Set) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// MemoryLinuxPressureFullTimeObservable is an instrument used to record metric
// values conforming to the "system.memory.linux.pressure.full_time" semantic
// conventions. It represents the total time in which all non-idle tasks were
// stalled simultaneously due to a lack of memory.
//
// Stability: Development
type MemoryLinuxPressureFullTimeObservable struct {
	metric.Float64ObservableCounter
}

var newMemoryLinuxPressureFullTimeObservableOpts = []metric.Float64ObservableCounterOption{
	metric.WithDescription("Total time in which all non-idle tasks were stalled simultaneously due to a lack of memory."),
	metric.WithUnit("s"),
}

// NewMemoryLinuxPressureFullTimeObservable returns a new
// MemoryLinuxPressureFullTimeObservable instrument.
//
// Stability: Development
func NewMemoryLinuxPressureFullTimeObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableCounterOption,
) (MemoryLinuxPressureFullTimeObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxPressureFullTimeObservable{noop.Float64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxPressureFullTimeObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxPressureFullTimeObservableOpts...)
	}

	i, err := m.Float64ObservableCounter(
		"system.memory.linux.pressure.full_time",
		opt...,
	)
	if err != nil {
		return MemoryLinuxPressureFullTimeObservable{noop.Float64ObservableCounter{}}, err
	}
	return MemoryLinuxPressureFullTimeObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxPressureFullTimeObservable) Inst() metric.Float64ObservableCounter {
	return m.Float64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxPressureFullTimeObservable) Name() string {
	return "system.memory.linux.pressure.full_time"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxPressureFullTimeObservable) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxPressureFullTimeObservable) Description() string {
	return "Total time in which all non-idle tasks were stalled simultaneously due to a lack of memory."
}

// MemoryLinuxPressureSomeTime is an instrument used to record metric values
// conforming to the "system.memory.linux.pressure.some_time" semantic
// conventions. It represents the total time in which at least some non-idle
// tasks were stalled due to a lack of memory.
//
// Stability: Development
type MemoryLinuxPressureSomeTime struct {
	metric.Float64Counter
}

var newMemoryLinuxPressureSomeTimeOpts = []metric.Float64CounterOption{
	metric.WithDescription("Total time in which at least some non-idle tasks were stalled due to a lack of memory."),
	metric.WithUnit("s"),
}

// NewMemoryLinuxPressureSomeTime returns a new MemoryLinuxPressureSomeTime
// instrument.
//
// Stability: Development
func NewMemoryLinuxPressureSomeTime(
	m metric.Meter,
	opt ...metric.Float64CounterOption,
) (MemoryLinuxPressureSomeTime, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxPressureSomeTime{noop.Float64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxPressureSomeTimeOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxPressureSomeTimeOpts...)
	}

	i, err := m.Float64Counter(
		"system.memory.linux.pressure.some_time",
		opt...,
	)
	if err != nil {
		return MemoryLinuxPressureSomeTime{noop.Float64Counter{}}, err
	}
	return MemoryLinuxPressureSomeTime{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxPressureSomeTime) Inst() metric.Float64Counter {
	return m.Float64Counter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxPressureSomeTime) Name() string {
	return "system.memory.linux.pressure.some_time"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxPressureSomeTime) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxPressureSomeTime) Description() string {
	return "Total time in which at least some non-idle tasks were stalled due to a lack of memory."
}

// Add adds incr to the existing count for attrs.
//
// Read from the `total` field of the `some` line in `/proc/pressure/memory`,
// which is reported in microseconds and SHOULD be converted to seconds.
// See Linux [Pressure Stall Information (PSI)] for details.
//
// [Pressure Stall Information (PSI)]: https://docs.kernel.org/accounting/psi.html
func (m MemoryLinuxPressureSomeTime) Add(ctx context.Context, incr float64, attrs ...attribute.KeyValue) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Read from the `total` field of the `some` line in `/proc/pressure/memory`,
// which is reported in microseconds and SHOULD be converted to seconds.
// See Linux [Pressure Stall Information (PSI)] for details.
//
// [Pressure Stall Information (PSI)]: https://docs.kernel.org/accounting/psi.html
func (m MemoryLinuxPressureSomeTime) AddSet(ctx context.Context, incr float64, set attribute.Set) {
	if !m.Float64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Counter.Add(ctx, incr, *o...)
}

// MemoryLinuxPressureSomeTimeObservable is an instrument used to record metric
// values conforming to the "system.memory.linux.pressure.some_time" semantic
// conventions. It represents the total time in which at least some non-idle
// tasks were stalled due to a lack of memory.
//
// Stability: Development
type MemoryLinuxPressureSomeTimeObservable struct {
	metric.Float64ObservableCounter
}

var newMemoryLinuxPressureSomeTimeObservableOpts = []metric.Float64ObservableCounterOption{
	metric.WithDescription("Total time in which at least some non-idle tasks were stalled due to a lack of memory."),
	metric.WithUnit("s"),
}

// NewMemoryLinuxPressureSomeTimeObservable returns a new
// MemoryLinuxPressureSomeTimeObservable instrument.
//
// Stability: Development
func NewMemoryLinuxPressureSomeTimeObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableCounterOption,
) (MemoryLinuxPressureSomeTimeObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxPressureSomeTimeObservable{noop.Float64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxPressureSomeTimeObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxPressureSomeTimeObservableOpts...)
	}

	i, err := m.Float64ObservableCounter(
		"system.memory.linux.pressure.some_time",
		opt...,
	)
	if err != nil {
		return MemoryLinuxPressureSomeTimeObservable{noop.Float64ObservableCounter{}}, err
	}
	return MemoryLinuxPressureSomeTimeObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxPressureSomeTimeObservable) Inst() metric.Float64ObservableCounter {
	return m.Float64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxPressureSomeTimeObservable) Name() string {
	return "system.memory.linux.pressure.some_time"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxPressureSomeTimeObservable) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxPressureSomeTimeObservable) Description() string {
	return "Total time in which at least some non-idle tasks were stalled due to a lack of memory."
}

// MemoryLinuxShared is an instrument used to record metric values conforming to
// the "system.memory.linux.shared" semantic conventions. It represents the
// shared memory used (mostly by tmpfs).
//
// Stability: Development
type MemoryLinuxShared struct {
	metric.Int64UpDownCounter
}

var newMemoryLinuxSharedOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Shared memory used (mostly by tmpfs)."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxShared returns a new MemoryLinuxShared instrument.
//
// Stability: Development
func NewMemoryLinuxShared(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (MemoryLinuxShared, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxShared{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxSharedOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxSharedOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.memory.linux.shared",
		opt...,
	)
	if err != nil {
		return MemoryLinuxShared{noop.Int64UpDownCounter{}}, err
	}
	return MemoryLinuxShared{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxShared) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxShared) Name() string {
	return "system.memory.linux.shared"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxShared) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxShared) Description() string {
	return "Shared memory used (mostly by tmpfs)."
}

// Add adds incr to the existing count for attrs.
//
// Equivalent of `shared` from [`free` command] or
// `Shmem` from [`/proc/meminfo`]"
//
// [`free` command]: https://man7.org/linux/man-pages/man1/free.1.html
// [`/proc/meminfo`]: https://man7.org/linux/man-pages/man5/proc.5.html
func (m MemoryLinuxShared) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Equivalent of `shared` from [`free` command] or
// `Shmem` from [`/proc/meminfo`]"
//
// [`free` command]: https://man7.org/linux/man-pages/man1/free.1.html
// [`/proc/meminfo`]: https://man7.org/linux/man-pages/man5/proc.5.html
func (m MemoryLinuxShared) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// MemoryLinuxSharedObservable is an instrument used to record metric values
// conforming to the "system.memory.linux.shared" semantic conventions. It
// represents the shared memory used (mostly by tmpfs).
//
// Stability: Development
type MemoryLinuxSharedObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryLinuxSharedObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Shared memory used (mostly by tmpfs)."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxSharedObservable returns a new MemoryLinuxSharedObservable
// instrument.
//
// Stability: Development
func NewMemoryLinuxSharedObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryLinuxSharedObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxSharedObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxSharedObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxSharedObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.linux.shared",
		opt...,
	)
	if err != nil {
		return MemoryLinuxSharedObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryLinuxSharedObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxSharedObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxSharedObservable) Name() string {
	return "system.memory.linux.shared"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxSharedObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxSharedObservable) Description() string {
	return "Shared memory used (mostly by tmpfs)."
}

// MemoryLinuxSlabUsage is an instrument used to record metric values conforming
// to the "system.memory.linux.slab.usage" semantic conventions. It represents
// the reports the memory used by the Linux kernel for managing caches of
// frequently used objects.
//
// Stability: Development
type MemoryLinuxSlabUsage struct {
	metric.Int64UpDownCounter
}

var newMemoryLinuxSlabUsageOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Reports the memory used by the Linux kernel for managing caches of frequently used objects."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxSlabUsage returns a new MemoryLinuxSlabUsage instrument.
//
// Stability: Development
func NewMemoryLinuxSlabUsage(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (MemoryLinuxSlabUsage, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxSlabUsage{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxSlabUsageOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxSlabUsageOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.memory.linux.slab.usage",
		opt...,
	)
	if err != nil {
		return MemoryLinuxSlabUsage{noop.Int64UpDownCounter{}}, err
	}
	return MemoryLinuxSlabUsage{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxSlabUsage) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxSlabUsage) Name() string {
	return "system.memory.linux.slab.usage"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxSlabUsage) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxSlabUsage) Description() string {
	return "Reports the memory used by the Linux kernel for managing caches of frequently used objects."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
//
// The sum over the `reclaimable` and `unreclaimable` state values in
// `memory.linux.slab.usage` SHOULD be equal to the total slab memory available
// on the system.
// Note that the total slab memory is not constant and may vary over time.
// See also the [Slab allocator] and `Slab` in [/proc/meminfo].
//
// [Slab allocator]: https://blogs.oracle.com/linux/post/understanding-linux-kernel-memory-statistics
// [/proc/meminfo]: https://man7.org/linux/man-pages/man5/proc.5.html
func (m MemoryLinuxSlabUsage) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// The sum over the `reclaimable` and `unreclaimable` state values in
// `memory.linux.slab.usage` SHOULD be equal to the total slab memory available
// on the system.
// Note that the total slab memory is not constant and may vary over time.
// See also the [Slab allocator] and `Slab` in [/proc/meminfo].
//
// [Slab allocator]: https://blogs.oracle.com/linux/post/understanding-linux-kernel-memory-statistics
// [/proc/meminfo]: https://man7.org/linux/man-pages/man5/proc.5.html
func (m MemoryLinuxSlabUsage) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AttrMemoryLinuxSlabState returns an optional attribute for the
// "system.memory.linux.slab.state" semantic convention. It represents the Linux
// Slab memory state.
func (MemoryLinuxSlabUsage) AttrMemoryLinuxSlabState(val MemoryLinuxSlabStateAttr) attribute.KeyValue {
	return attribute.String("system.memory.linux.slab.state", string(val))
}

// MemoryLinuxSlabUsageObservable is an instrument used to record metric values
// conforming to the "system.memory.linux.slab.usage" semantic conventions. It
// represents the reports the memory used by the Linux kernel for managing caches
// of frequently used objects.
//
// Stability: Development
type MemoryLinuxSlabUsageObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryLinuxSlabUsageObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Reports the memory used by the Linux kernel for managing caches of frequently used objects."),
	metric.WithUnit("By"),
}

// NewMemoryLinuxSlabUsageObservable returns a new MemoryLinuxSlabUsageObservable
// instrument.
//
// Stability: Development
func NewMemoryLinuxSlabUsageObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryLinuxSlabUsageObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryLinuxSlabUsageObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryLinuxSlabUsageObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryLinuxSlabUsageObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.linux.slab.usage",
		opt...,
	)
	if err != nil {
		return MemoryLinuxSlabUsageObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryLinuxSlabUsageObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryLinuxSlabUsageObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryLinuxSlabUsageObservable) Name() string {
	return "system.memory.linux.slab.usage"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryLinuxSlabUsageObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryLinuxSlabUsageObservable) Description() string {
	return "Reports the memory used by the Linux kernel for managing caches of frequently used objects."
}

// AttrMemoryLinuxSlabState returns an optional attribute for the
// "system.memory.linux.slab.state" semantic convention. It represents the Linux
// Slab memory state.
func (MemoryLinuxSlabUsageObservable) AttrMemoryLinuxSlabState(val MemoryLinuxSlabStateAttr) attribute.KeyValue {
	return attribute.String("system.memory.linux.slab.state", string(val))
}

// MemoryUsage is an instrument used to record metric values conforming to the
// "system.memory.usage" semantic conventions. It represents the reports memory
// by state.
//
// Stability: Development
type MemoryUsage struct {
	metric.Int64ObservableUpDownCounter
}

var newMemoryUsageOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Reports memory by state."),
	metric.WithUnit("By"),
}

// NewMemoryUsage returns a new MemoryUsage instrument.
//
// Stability: Development
func NewMemoryUsage(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (MemoryUsage, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryUsage{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryUsageOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryUsageOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.memory.usage",
		opt...,
	)
	if err != nil {
		return MemoryUsage{noop.Int64ObservableUpDownCounter{}}, err
	}
	return MemoryUsage{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryUsage) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (MemoryUsage) Name() string {
	return "system.memory.usage"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryUsage) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (MemoryUsage) Description() string {
	return "Reports memory by state."
}

// AttrMemoryState returns an optional attribute for the "system.memory.state"
// semantic convention. It represents the memory state.
func (MemoryUsage) AttrMemoryState(val MemoryStateAttr) attribute.KeyValue {
	return attribute.String("system.memory.state", string(val))
}

// MemoryUtilization is an instrument used to record metric values conforming to
// the "system.memory.utilization" semantic conventions. It represents the
// fraction of memory bytes by state.
//
// Stability: Development
type MemoryUtilization struct {
	metric.Float64ObservableGauge
}

var newMemoryUtilizationOpts = []metric.Float64ObservableGaugeOption{
	metric.WithDescription("Fraction of memory bytes by state."),
	metric.WithUnit("1"),
}

// NewMemoryUtilization returns a new MemoryUtilization instrument.
//
// Stability: Development
func NewMemoryUtilization(
	m metric.Meter,
	opt ...metric.Float64ObservableGaugeOption,
) (MemoryUtilization, error) {
	// Check if the meter is nil.
	if m == nil {
		return MemoryUtilization{noop.Float64ObservableGauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newMemoryUtilizationOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newMemoryUtilizationOpts...)
	}

	i, err := m.Float64ObservableGauge(
		"system.memory.utilization",
		opt...,
	)
	if err != nil {
		return MemoryUtilization{noop.Float64ObservableGauge{}}, err
	}
	return MemoryUtilization{i}, nil
}

// Inst returns the underlying metric instrument.
func (m MemoryUtilization) Inst() metric.Float64ObservableGauge {
	return m.Float64ObservableGauge
}

// Name returns the semantic convention name of the instrument.
func (MemoryUtilization) Name() string {
	return "system.memory.utilization"
}

// Unit returns the semantic convention unit of the instrument
func (MemoryUtilization) Unit() string {
	return "1"
}

// Description returns the semantic convention description of the instrument
func (MemoryUtilization) Description() string {
	return "Fraction of memory bytes by state."
}

// AttrMemoryState returns an optional attribute for the "system.memory.state"
// semantic convention. It represents the memory state.
func (MemoryUtilization) AttrMemoryState(val MemoryStateAttr) attribute.KeyValue {
	return attribute.String("system.memory.state", string(val))
}

// NetworkConnectionCount is an instrument used to record metric values
// conforming to the "system.network.connection.count" semantic conventions. It
// represents the number of connections.
//
// Stability: Development
type NetworkConnectionCount struct {
	metric.Int64UpDownCounter
}

var newNetworkConnectionCountOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("The number of connections."),
	metric.WithUnit("{connection}"),
}

// NewNetworkConnectionCount returns a new NetworkConnectionCount instrument.
//
// Stability: Development
func NewNetworkConnectionCount(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (NetworkConnectionCount, error) {
	// Check if the meter is nil.
	if m == nil {
		return NetworkConnectionCount{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newNetworkConnectionCountOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newNetworkConnectionCountOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.network.connection.count",
		opt...,
	)
	if err != nil {
		return NetworkConnectionCount{noop.Int64UpDownCounter{}}, err
	}
	return NetworkConnectionCount{i}, nil
}

// Inst returns the underlying metric instrument.
func (m NetworkConnectionCount) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (NetworkConnectionCount) Name() string {
	return "system.network.connection.count"
}

// Unit returns the semantic convention unit of the instrument
func (NetworkConnectionCount) Unit() string {
	return "{connection}"
}

// Description returns the semantic convention description of the instrument
func (NetworkConnectionCount) Description() string {
	return "The number of connections."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m NetworkConnectionCount) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m NetworkConnectionCount) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AttrNetworkConnectionState returns an optional attribute for the
// "network.connection.state" semantic convention. It represents the state of
// network connection.
func (NetworkConnectionCount) AttrNetworkConnectionState(val NetworkConnectionStateAttr) attribute.KeyValue {
	return attribute.String("network.connection.state", string(val))
}

// AttrNetworkInterfaceName returns an optional attribute for the
// "network.interface.name" semantic convention. It represents the network
// interface name.
func (NetworkConnectionCount) AttrNetworkInterfaceName(val string) attribute.KeyValue {
	return attribute.String("network.interface.name", val)
}

// AttrNetworkTransport returns an optional attribute for the "network.transport"
// semantic convention. It represents the [OSI transport layer],
// [IANA protocol number] keyword for IP packets, or
// [inter-process communication method].
//
// [OSI transport layer]: https://wikipedia.org/wiki/Transport_layer
// [IANA protocol number]: https://www.iana.org/assignments/protocol-numbers
// [inter-process communication method]: https://wikipedia.org/wiki/Inter-process_communication
func (NetworkConnectionCount) AttrNetworkTransport(val NetworkTransportAttr) attribute.KeyValue {
	return attribute.String("network.transport", string(val))
}

// NetworkConnectionCountObservable is an instrument used to record metric values
// conforming to the "system.network.connection.count" semantic conventions. It
// represents the number of connections.
//
// Stability: Development
type NetworkConnectionCountObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newNetworkConnectionCountObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("The number of connections."),
	metric.WithUnit("{connection}"),
}

// NewNetworkConnectionCountObservable returns a new
// NetworkConnectionCountObservable instrument.
//
// Stability: Development
func NewNetworkConnectionCountObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (NetworkConnectionCountObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return NetworkConnectionCountObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newNetworkConnectionCountObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newNetworkConnectionCountObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.network.connection.count",
		opt...,
	)
	if err != nil {
		return NetworkConnectionCountObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return NetworkConnectionCountObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m NetworkConnectionCountObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (NetworkConnectionCountObservable) Name() string {
	return "system.network.connection.count"
}

// Unit returns the semantic convention unit of the instrument
func (NetworkConnectionCountObservable) Unit() string {
	return "{connection}"
}

// Description returns the semantic convention description of the instrument
func (NetworkConnectionCountObservable) Description() string {
	return "The number of connections."
}

// AttrNetworkConnectionState returns an optional attribute for the
// "network.connection.state" semantic convention. It represents the state of
// network connection.
func (NetworkConnectionCountObservable) AttrNetworkConnectionState(val NetworkConnectionStateAttr) attribute.KeyValue {
	return attribute.String("network.connection.state", string(val))
}

// AttrNetworkInterfaceName returns an optional attribute for the
// "network.interface.name" semantic convention. It represents the network
// interface name.
func (NetworkConnectionCountObservable) AttrNetworkInterfaceName(val string) attribute.KeyValue {
	return attribute.String("network.interface.name", val)
}

// AttrNetworkTransport returns an optional attribute for the "network.transport"
// semantic convention. It represents the [OSI transport layer],
// [IANA protocol number] keyword for IP packets, or
// [inter-process communication method].
//
// [OSI transport layer]: https://wikipedia.org/wiki/Transport_layer
// [IANA protocol number]: https://www.iana.org/assignments/protocol-numbers
// [inter-process communication method]: https://wikipedia.org/wiki/Inter-process_communication
func (NetworkConnectionCountObservable) AttrNetworkTransport(val NetworkTransportAttr) attribute.KeyValue {
	return attribute.String("network.transport", string(val))
}

// NetworkErrors is an instrument used to record metric values conforming to the
// "system.network.errors" semantic conventions. It represents the count of
// network errors detected.
//
// Stability: Development
type NetworkErrors struct {
	metric.Int64Counter
}

var newNetworkErrorsOpts = []metric.Int64CounterOption{
	metric.WithDescription("Count of network errors detected."),
	metric.WithUnit("{error}"),
}

// NewNetworkErrors returns a new NetworkErrors instrument.
//
// Stability: Development
func NewNetworkErrors(
	m metric.Meter,
	opt ...metric.Int64CounterOption,
) (NetworkErrors, error) {
	// Check if the meter is nil.
	if m == nil {
		return NetworkErrors{noop.Int64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newNetworkErrorsOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newNetworkErrorsOpts...)
	}

	i, err := m.Int64Counter(
		"system.network.errors",
		opt...,
	)
	if err != nil {
		return NetworkErrors{noop.Int64Counter{}}, err
	}
	return NetworkErrors{i}, nil
}

// Inst returns the underlying metric instrument.
func (m NetworkErrors) Inst() metric.Int64Counter {
	return m.Int64Counter
}

// Name returns the semantic convention name of the instrument.
func (NetworkErrors) Name() string {
	return "system.network.errors"
}

// Unit returns the semantic convention unit of the instrument
func (NetworkErrors) Unit() string {
	return "{error}"
}

// Description returns the semantic convention description of the instrument
func (NetworkErrors) Description() string {
	return "Count of network errors detected."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
//
// Measured as:
//
//   - Linux: the `errs` column in `/proc/net/dev` ([source]).
//   - Windows: [`InErrors`/`OutErrors`]
//     from [`GetIfEntry2`].
//
//
// [source]: https://web.archive.org/web/20180321091318/http://www.onlamp.com/pub/a/linux/2000/11/16/LinuxAdmin.html
// [`InErrors`/`OutErrors`]: https://docs.microsoft.com/windows/win32/api/netioapi/ns-netioapi-mib_if_row2
// [`GetIfEntry2`]: https://docs.microsoft.com/windows/win32/api/netioapi/nf-netioapi-getifentry2
func (m NetworkErrors) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Measured as:
//
//   - Linux: the `errs` column in `/proc/net/dev` ([source]).
//   - Windows: [`InErrors`/`OutErrors`]
//     from [`GetIfEntry2`].
//
//
// [source]: https://web.archive.org/web/20180321091318/http://www.onlamp.com/pub/a/linux/2000/11/16/LinuxAdmin.html
// [`InErrors`/`OutErrors`]: https://docs.microsoft.com/windows/win32/api/netioapi/ns-netioapi-mib_if_row2
// [`GetIfEntry2`]: https://docs.microsoft.com/windows/win32/api/netioapi/nf-netioapi-getifentry2
func (m NetworkErrors) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64Counter.Add(ctx, incr, *o...)
}

// AttrNetworkInterfaceName returns an optional attribute for the
// "network.interface.name" semantic convention. It represents the network
// interface name.
func (NetworkErrors) AttrNetworkInterfaceName(val string) attribute.KeyValue {
	return attribute.String("network.interface.name", val)
}

// AttrNetworkIODirection returns an optional attribute for the
// "network.io.direction" semantic convention. It represents the direction of
// traffic from the perspective of the observing host's physical or virtual
// network interface. It should not be used to represent the logical direction of
// a stateful connection or network flow.
func (NetworkErrors) AttrNetworkIODirection(val NetworkIODirectionAttr) attribute.KeyValue {
	return attribute.String("network.io.direction", string(val))
}

// NetworkErrorsObservable is an instrument used to record metric values
// conforming to the "system.network.errors" semantic conventions. It represents
// the count of network errors detected.
//
// Stability: Development
type NetworkErrorsObservable struct {
	metric.Int64ObservableCounter
}

var newNetworkErrorsObservableOpts = []metric.Int64ObservableCounterOption{
	metric.WithDescription("Count of network errors detected."),
	metric.WithUnit("{error}"),
}

// NewNetworkErrorsObservable returns a new NetworkErrorsObservable instrument.
//
// Stability: Development
func NewNetworkErrorsObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableCounterOption,
) (NetworkErrorsObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return NetworkErrorsObservable{noop.Int64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newNetworkErrorsObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newNetworkErrorsObservableOpts...)
	}

	i, err := m.Int64ObservableCounter(
		"system.network.errors",
		opt...,
	)
	if err != nil {
		return NetworkErrorsObservable{noop.Int64ObservableCounter{}}, err
	}
	return NetworkErrorsObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m NetworkErrorsObservable) Inst() metric.Int64ObservableCounter {
	return m.Int64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (NetworkErrorsObservable) Name() string {
	return "system.network.errors"
}

// Unit returns the semantic convention unit of the instrument
func (NetworkErrorsObservable) Unit() string {
	return "{error}"
}

// Description returns the semantic convention description of the instrument
func (NetworkErrorsObservable) Description() string {
	return "Count of network errors detected."
}

// AttrNetworkInterfaceName returns an optional attribute for the
// "network.interface.name" semantic convention. It represents the network
// interface name.
func (NetworkErrorsObservable) AttrNetworkInterfaceName(val string) attribute.KeyValue {
	return attribute.String("network.interface.name", val)
}

// AttrNetworkIODirection returns an optional attribute for the
// "network.io.direction" semantic convention. It represents the direction of
// traffic from the perspective of the observing host's physical or virtual
// network interface. It should not be used to represent the logical direction of
// a stateful connection or network flow.
func (NetworkErrorsObservable) AttrNetworkIODirection(val NetworkIODirectionAttr) attribute.KeyValue {
	return attribute.String("network.io.direction", string(val))
}

// NetworkIO is an instrument used to record metric values conforming to the
// "system.network.io" semantic conventions. It represents the number of bytes
// transmitted and received.
//
// Stability: Development
type NetworkIO struct {
	metric.Int64ObservableCounter
}

var newNetworkIOOpts = []metric.Int64ObservableCounterOption{
	metric.WithDescription("The number of bytes transmitted and received."),
	metric.WithUnit("By"),
}

// NewNetworkIO returns a new NetworkIO instrument.
//
// Stability: Development
func NewNetworkIO(
	m metric.Meter,
	opt ...metric.Int64ObservableCounterOption,
) (NetworkIO, error) {
	// Check if the meter is nil.
	if m == nil {
		return NetworkIO{noop.Int64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newNetworkIOOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newNetworkIOOpts...)
	}

	i, err := m.Int64ObservableCounter(
		"system.network.io",
		opt...,
	)
	if err != nil {
		return NetworkIO{noop.Int64ObservableCounter{}}, err
	}
	return NetworkIO{i}, nil
}

// Inst returns the underlying metric instrument.
func (m NetworkIO) Inst() metric.Int64ObservableCounter {
	return m.Int64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (NetworkIO) Name() string {
	return "system.network.io"
}

// Unit returns the semantic convention unit of the instrument
func (NetworkIO) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (NetworkIO) Description() string {
	return "The number of bytes transmitted and received."
}

// AttrNetworkInterfaceName returns an optional attribute for the
// "network.interface.name" semantic convention. It represents the network
// interface name.
func (NetworkIO) AttrNetworkInterfaceName(val string) attribute.KeyValue {
	return attribute.String("network.interface.name", val)
}

// AttrNetworkIODirection returns an optional attribute for the
// "network.io.direction" semantic convention. It represents the direction of
// traffic from the perspective of the observing host's physical or virtual
// network interface. It should not be used to represent the logical direction of
// a stateful connection or network flow.
func (NetworkIO) AttrNetworkIODirection(val NetworkIODirectionAttr) attribute.KeyValue {
	return attribute.String("network.io.direction", string(val))
}

// NetworkPacketCount is an instrument used to record metric values conforming to
// the "system.network.packet.count" semantic conventions. It represents the
// number of packets transferred.
//
// Stability: Development
type NetworkPacketCount struct {
	metric.Int64Counter
}

var newNetworkPacketCountOpts = []metric.Int64CounterOption{
	metric.WithDescription("The number of packets transferred."),
	metric.WithUnit("{packet}"),
}

// NewNetworkPacketCount returns a new NetworkPacketCount instrument.
//
// Stability: Development
func NewNetworkPacketCount(
	m metric.Meter,
	opt ...metric.Int64CounterOption,
) (NetworkPacketCount, error) {
	// Check if the meter is nil.
	if m == nil {
		return NetworkPacketCount{noop.Int64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newNetworkPacketCountOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newNetworkPacketCountOpts...)
	}

	i, err := m.Int64Counter(
		"system.network.packet.count",
		opt...,
	)
	if err != nil {
		return NetworkPacketCount{noop.Int64Counter{}}, err
	}
	return NetworkPacketCount{i}, nil
}

// Inst returns the underlying metric instrument.
func (m NetworkPacketCount) Inst() metric.Int64Counter {
	return m.Int64Counter
}

// Name returns the semantic convention name of the instrument.
func (NetworkPacketCount) Name() string {
	return "system.network.packet.count"
}

// Unit returns the semantic convention unit of the instrument
func (NetworkPacketCount) Unit() string {
	return "{packet}"
}

// Description returns the semantic convention description of the instrument
func (NetworkPacketCount) Description() string {
	return "The number of packets transferred."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m NetworkPacketCount) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m NetworkPacketCount) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64Counter.Add(ctx, incr, *o...)
}

// AttrNetworkIODirection returns an optional attribute for the
// "network.io.direction" semantic convention. It represents the direction of
// traffic from the perspective of the observing host's physical or virtual
// network interface. It should not be used to represent the logical direction of
// a stateful connection or network flow.
func (NetworkPacketCount) AttrNetworkIODirection(val NetworkIODirectionAttr) attribute.KeyValue {
	return attribute.String("network.io.direction", string(val))
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (NetworkPacketCount) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// NetworkPacketCountObservable is an instrument used to record metric values
// conforming to the "system.network.packet.count" semantic conventions. It
// represents the number of packets transferred.
//
// Stability: Development
type NetworkPacketCountObservable struct {
	metric.Int64ObservableCounter
}

var newNetworkPacketCountObservableOpts = []metric.Int64ObservableCounterOption{
	metric.WithDescription("The number of packets transferred."),
	metric.WithUnit("{packet}"),
}

// NewNetworkPacketCountObservable returns a new NetworkPacketCountObservable
// instrument.
//
// Stability: Development
func NewNetworkPacketCountObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableCounterOption,
) (NetworkPacketCountObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return NetworkPacketCountObservable{noop.Int64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newNetworkPacketCountObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newNetworkPacketCountObservableOpts...)
	}

	i, err := m.Int64ObservableCounter(
		"system.network.packet.count",
		opt...,
	)
	if err != nil {
		return NetworkPacketCountObservable{noop.Int64ObservableCounter{}}, err
	}
	return NetworkPacketCountObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m NetworkPacketCountObservable) Inst() metric.Int64ObservableCounter {
	return m.Int64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (NetworkPacketCountObservable) Name() string {
	return "system.network.packet.count"
}

// Unit returns the semantic convention unit of the instrument
func (NetworkPacketCountObservable) Unit() string {
	return "{packet}"
}

// Description returns the semantic convention description of the instrument
func (NetworkPacketCountObservable) Description() string {
	return "The number of packets transferred."
}

// AttrNetworkIODirection returns an optional attribute for the
// "network.io.direction" semantic convention. It represents the direction of
// traffic from the perspective of the observing host's physical or virtual
// network interface. It should not be used to represent the logical direction of
// a stateful connection or network flow.
func (NetworkPacketCountObservable) AttrNetworkIODirection(val NetworkIODirectionAttr) attribute.KeyValue {
	return attribute.String("network.io.direction", string(val))
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the OS level identifier for a device, such
// as disk, partition or network interface.
func (NetworkPacketCountObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// NetworkPacketDropped is an instrument used to record metric values conforming
// to the "system.network.packet.dropped" semantic conventions. It represents the
// count of packets that are dropped or discarded even though there was no error.
//
// Stability: Development
type NetworkPacketDropped struct {
	metric.Int64Counter
}

var newNetworkPacketDroppedOpts = []metric.Int64CounterOption{
	metric.WithDescription("Count of packets that are dropped or discarded even though there was no error."),
	metric.WithUnit("{packet}"),
}

// NewNetworkPacketDropped returns a new NetworkPacketDropped instrument.
//
// Stability: Development
func NewNetworkPacketDropped(
	m metric.Meter,
	opt ...metric.Int64CounterOption,
) (NetworkPacketDropped, error) {
	// Check if the meter is nil.
	if m == nil {
		return NetworkPacketDropped{noop.Int64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newNetworkPacketDroppedOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newNetworkPacketDroppedOpts...)
	}

	i, err := m.Int64Counter(
		"system.network.packet.dropped",
		opt...,
	)
	if err != nil {
		return NetworkPacketDropped{noop.Int64Counter{}}, err
	}
	return NetworkPacketDropped{i}, nil
}

// Inst returns the underlying metric instrument.
func (m NetworkPacketDropped) Inst() metric.Int64Counter {
	return m.Int64Counter
}

// Name returns the semantic convention name of the instrument.
func (NetworkPacketDropped) Name() string {
	return "system.network.packet.dropped"
}

// Unit returns the semantic convention unit of the instrument
func (NetworkPacketDropped) Unit() string {
	return "{packet}"
}

// Description returns the semantic convention description of the instrument
func (NetworkPacketDropped) Description() string {
	return "Count of packets that are dropped or discarded even though there was no error."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
//
// Measured as:
//
//   - Linux: the `drop` column in `/proc/net/dev` ([source])
//   - Windows: [`InDiscards`/`OutDiscards`]
//     from [`GetIfEntry2`]
//
//
// [source]: https://web.archive.org/web/20180321091318/http://www.onlamp.com/pub/a/linux/2000/11/16/LinuxAdmin.html
// [`InDiscards`/`OutDiscards`]: https://docs.microsoft.com/windows/win32/api/netioapi/ns-netioapi-mib_if_row2
// [`GetIfEntry2`]: https://docs.microsoft.com/windows/win32/api/netioapi/nf-netioapi-getifentry2
func (m NetworkPacketDropped) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// Measured as:
//
//   - Linux: the `drop` column in `/proc/net/dev` ([source])
//   - Windows: [`InDiscards`/`OutDiscards`]
//     from [`GetIfEntry2`]
//
//
// [source]: https://web.archive.org/web/20180321091318/http://www.onlamp.com/pub/a/linux/2000/11/16/LinuxAdmin.html
// [`InDiscards`/`OutDiscards`]: https://docs.microsoft.com/windows/win32/api/netioapi/ns-netioapi-mib_if_row2
// [`GetIfEntry2`]: https://docs.microsoft.com/windows/win32/api/netioapi/nf-netioapi-getifentry2
func (m NetworkPacketDropped) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64Counter.Add(ctx, incr, *o...)
}

// AttrNetworkInterfaceName returns an optional attribute for the
// "network.interface.name" semantic convention. It represents the network
// interface name.
func (NetworkPacketDropped) AttrNetworkInterfaceName(val string) attribute.KeyValue {
	return attribute.String("network.interface.name", val)
}

// AttrNetworkIODirection returns an optional attribute for the
// "network.io.direction" semantic convention. It represents the direction of
// traffic from the perspective of the observing host's physical or virtual
// network interface. It should not be used to represent the logical direction of
// a stateful connection or network flow.
func (NetworkPacketDropped) AttrNetworkIODirection(val NetworkIODirectionAttr) attribute.KeyValue {
	return attribute.String("network.io.direction", string(val))
}

// NetworkPacketDroppedObservable is an instrument used to record metric values
// conforming to the "system.network.packet.dropped" semantic conventions. It
// represents the count of packets that are dropped or discarded even though
// there was no error.
//
// Stability: Development
type NetworkPacketDroppedObservable struct {
	metric.Int64ObservableCounter
}

var newNetworkPacketDroppedObservableOpts = []metric.Int64ObservableCounterOption{
	metric.WithDescription("Count of packets that are dropped or discarded even though there was no error."),
	metric.WithUnit("{packet}"),
}

// NewNetworkPacketDroppedObservable returns a new NetworkPacketDroppedObservable
// instrument.
//
// Stability: Development
func NewNetworkPacketDroppedObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableCounterOption,
) (NetworkPacketDroppedObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return NetworkPacketDroppedObservable{noop.Int64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newNetworkPacketDroppedObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newNetworkPacketDroppedObservableOpts...)
	}

	i, err := m.Int64ObservableCounter(
		"system.network.packet.dropped",
		opt...,
	)
	if err != nil {
		return NetworkPacketDroppedObservable{noop.Int64ObservableCounter{}}, err
	}
	return NetworkPacketDroppedObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m NetworkPacketDroppedObservable) Inst() metric.Int64ObservableCounter {
	return m.Int64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (NetworkPacketDroppedObservable) Name() string {
	return "system.network.packet.dropped"
}

// Unit returns the semantic convention unit of the instrument
func (NetworkPacketDroppedObservable) Unit() string {
	return "{packet}"
}

// Description returns the semantic convention description of the instrument
func (NetworkPacketDroppedObservable) Description() string {
	return "Count of packets that are dropped or discarded even though there was no error."
}

// AttrNetworkInterfaceName returns an optional attribute for the
// "network.interface.name" semantic convention. It represents the network
// interface name.
func (NetworkPacketDroppedObservable) AttrNetworkInterfaceName(val string) attribute.KeyValue {
	return attribute.String("network.interface.name", val)
}

// AttrNetworkIODirection returns an optional attribute for the
// "network.io.direction" semantic convention. It represents the direction of
// traffic from the perspective of the observing host's physical or virtual
// network interface. It should not be used to represent the logical direction of
// a stateful connection or network flow.
func (NetworkPacketDroppedObservable) AttrNetworkIODirection(val NetworkIODirectionAttr) attribute.KeyValue {
	return attribute.String("network.io.direction", string(val))
}

// PagingFaults is an instrument used to record metric values conforming to the
// "system.paging.faults" semantic conventions. It represents the number of page
// faults.
//
// Stability: Development
type PagingFaults struct {
	metric.Int64Counter
}

var newPagingFaultsOpts = []metric.Int64CounterOption{
	metric.WithDescription("The number of page faults."),
	metric.WithUnit("{fault}"),
}

// NewPagingFaults returns a new PagingFaults instrument.
//
// Stability: Development
func NewPagingFaults(
	m metric.Meter,
	opt ...metric.Int64CounterOption,
) (PagingFaults, error) {
	// Check if the meter is nil.
	if m == nil {
		return PagingFaults{noop.Int64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newPagingFaultsOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newPagingFaultsOpts...)
	}

	i, err := m.Int64Counter(
		"system.paging.faults",
		opt...,
	)
	if err != nil {
		return PagingFaults{noop.Int64Counter{}}, err
	}
	return PagingFaults{i}, nil
}

// Inst returns the underlying metric instrument.
func (m PagingFaults) Inst() metric.Int64Counter {
	return m.Int64Counter
}

// Name returns the semantic convention name of the instrument.
func (PagingFaults) Name() string {
	return "system.paging.faults"
}

// Unit returns the semantic convention unit of the instrument
func (PagingFaults) Unit() string {
	return "{fault}"
}

// Description returns the semantic convention description of the instrument
func (PagingFaults) Description() string {
	return "The number of page faults."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m PagingFaults) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m PagingFaults) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64Counter.Add(ctx, incr, *o...)
}

// AttrPagingFaultType returns an optional attribute for the
// "system.paging.fault.type" semantic convention. It represents the paging fault
// type.
func (PagingFaults) AttrPagingFaultType(val PagingFaultTypeAttr) attribute.KeyValue {
	return attribute.String("system.paging.fault.type", string(val))
}

// PagingFaultsObservable is an instrument used to record metric values
// conforming to the "system.paging.faults" semantic conventions. It represents
// the number of page faults.
//
// Stability: Development
type PagingFaultsObservable struct {
	metric.Int64ObservableCounter
}

var newPagingFaultsObservableOpts = []metric.Int64ObservableCounterOption{
	metric.WithDescription("The number of page faults."),
	metric.WithUnit("{fault}"),
}

// NewPagingFaultsObservable returns a new PagingFaultsObservable instrument.
//
// Stability: Development
func NewPagingFaultsObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableCounterOption,
) (PagingFaultsObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return PagingFaultsObservable{noop.Int64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newPagingFaultsObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newPagingFaultsObservableOpts...)
	}

	i, err := m.Int64ObservableCounter(
		"system.paging.faults",
		opt...,
	)
	if err != nil {
		return PagingFaultsObservable{noop.Int64ObservableCounter{}}, err
	}
	return PagingFaultsObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m PagingFaultsObservable) Inst() metric.Int64ObservableCounter {
	return m.Int64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (PagingFaultsObservable) Name() string {
	return "system.paging.faults"
}

// Unit returns the semantic convention unit of the instrument
func (PagingFaultsObservable) Unit() string {
	return "{fault}"
}

// Description returns the semantic convention description of the instrument
func (PagingFaultsObservable) Description() string {
	return "The number of page faults."
}

// AttrPagingFaultType returns an optional attribute for the
// "system.paging.fault.type" semantic convention. It represents the paging fault
// type.
func (PagingFaultsObservable) AttrPagingFaultType(val PagingFaultTypeAttr) attribute.KeyValue {
	return attribute.String("system.paging.fault.type", string(val))
}

// PagingOperations is an instrument used to record metric values conforming to
// the "system.paging.operations" semantic conventions. It represents the number
// of paging operations.
//
// Stability: Development
type PagingOperations struct {
	metric.Int64Counter
}

var newPagingOperationsOpts = []metric.Int64CounterOption{
	metric.WithDescription("The number of paging operations."),
	metric.WithUnit("{operation}"),
}

// NewPagingOperations returns a new PagingOperations instrument.
//
// Stability: Development
func NewPagingOperations(
	m metric.Meter,
	opt ...metric.Int64CounterOption,
) (PagingOperations, error) {
	// Check if the meter is nil.
	if m == nil {
		return PagingOperations{noop.Int64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newPagingOperationsOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newPagingOperationsOpts...)
	}

	i, err := m.Int64Counter(
		"system.paging.operations",
		opt...,
	)
	if err != nil {
		return PagingOperations{noop.Int64Counter{}}, err
	}
	return PagingOperations{i}, nil
}

// Inst returns the underlying metric instrument.
func (m PagingOperations) Inst() metric.Int64Counter {
	return m.Int64Counter
}

// Name returns the semantic convention name of the instrument.
func (PagingOperations) Name() string {
	return "system.paging.operations"
}

// Unit returns the semantic convention unit of the instrument
func (PagingOperations) Unit() string {
	return "{operation}"
}

// Description returns the semantic convention description of the instrument
func (PagingOperations) Description() string {
	return "The number of paging operations."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m PagingOperations) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m PagingOperations) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64Counter.Add(ctx, incr, *o...)
}

// AttrPagingDirection returns an optional attribute for the
// "system.paging.direction" semantic convention. It represents the paging access
// direction.
func (PagingOperations) AttrPagingDirection(val PagingDirectionAttr) attribute.KeyValue {
	return attribute.String("system.paging.direction", string(val))
}

// AttrPagingFaultType returns an optional attribute for the
// "system.paging.fault.type" semantic convention. It represents the paging fault
// type.
func (PagingOperations) AttrPagingFaultType(val PagingFaultTypeAttr) attribute.KeyValue {
	return attribute.String("system.paging.fault.type", string(val))
}

// PagingOperationsObservable is an instrument used to record metric values
// conforming to the "system.paging.operations" semantic conventions. It
// represents the number of paging operations.
//
// Stability: Development
type PagingOperationsObservable struct {
	metric.Int64ObservableCounter
}

var newPagingOperationsObservableOpts = []metric.Int64ObservableCounterOption{
	metric.WithDescription("The number of paging operations."),
	metric.WithUnit("{operation}"),
}

// NewPagingOperationsObservable returns a new PagingOperationsObservable
// instrument.
//
// Stability: Development
func NewPagingOperationsObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableCounterOption,
) (PagingOperationsObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return PagingOperationsObservable{noop.Int64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newPagingOperationsObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newPagingOperationsObservableOpts...)
	}

	i, err := m.Int64ObservableCounter(
		"system.paging.operations",
		opt...,
	)
	if err != nil {
		return PagingOperationsObservable{noop.Int64ObservableCounter{}}, err
	}
	return PagingOperationsObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m PagingOperationsObservable) Inst() metric.Int64ObservableCounter {
	return m.Int64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (PagingOperationsObservable) Name() string {
	return "system.paging.operations"
}

// Unit returns the semantic convention unit of the instrument
func (PagingOperationsObservable) Unit() string {
	return "{operation}"
}

// Description returns the semantic convention description of the instrument
func (PagingOperationsObservable) Description() string {
	return "The number of paging operations."
}

// AttrPagingDirection returns an optional attribute for the
// "system.paging.direction" semantic convention. It represents the paging access
// direction.
func (PagingOperationsObservable) AttrPagingDirection(val PagingDirectionAttr) attribute.KeyValue {
	return attribute.String("system.paging.direction", string(val))
}

// AttrPagingFaultType returns an optional attribute for the
// "system.paging.fault.type" semantic convention. It represents the paging fault
// type.
func (PagingOperationsObservable) AttrPagingFaultType(val PagingFaultTypeAttr) attribute.KeyValue {
	return attribute.String("system.paging.fault.type", string(val))
}

// PagingUsage is an instrument used to record metric values conforming to the
// "system.paging.usage" semantic conventions. It represents the UNIX swap or
// windows pagefile usage.
//
// Stability: Development
type PagingUsage struct {
	metric.Int64UpDownCounter
}

var newPagingUsageOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("UNIX swap or windows pagefile usage."),
	metric.WithUnit("By"),
}

// NewPagingUsage returns a new PagingUsage instrument.
//
// Stability: Development
func NewPagingUsage(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (PagingUsage, error) {
	// Check if the meter is nil.
	if m == nil {
		return PagingUsage{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newPagingUsageOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newPagingUsageOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.paging.usage",
		opt...,
	)
	if err != nil {
		return PagingUsage{noop.Int64UpDownCounter{}}, err
	}
	return PagingUsage{i}, nil
}

// Inst returns the underlying metric instrument.
func (m PagingUsage) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (PagingUsage) Name() string {
	return "system.paging.usage"
}

// Unit returns the semantic convention unit of the instrument
func (PagingUsage) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (PagingUsage) Description() string {
	return "UNIX swap or windows pagefile usage."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m PagingUsage) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m PagingUsage) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the unique identifier for the device
// responsible for managing paging operations.
func (PagingUsage) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// AttrPagingState returns an optional attribute for the "system.paging.state"
// semantic convention. It represents the memory paging state.
func (PagingUsage) AttrPagingState(val PagingStateAttr) attribute.KeyValue {
	return attribute.String("system.paging.state", string(val))
}

// PagingUsageObservable is an instrument used to record metric values conforming
// to the "system.paging.usage" semantic conventions. It represents the UNIX swap
// or windows pagefile usage.
//
// Stability: Development
type PagingUsageObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newPagingUsageObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("UNIX swap or windows pagefile usage."),
	metric.WithUnit("By"),
}

// NewPagingUsageObservable returns a new PagingUsageObservable instrument.
//
// Stability: Development
func NewPagingUsageObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (PagingUsageObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return PagingUsageObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newPagingUsageObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newPagingUsageObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.paging.usage",
		opt...,
	)
	if err != nil {
		return PagingUsageObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return PagingUsageObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m PagingUsageObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (PagingUsageObservable) Name() string {
	return "system.paging.usage"
}

// Unit returns the semantic convention unit of the instrument
func (PagingUsageObservable) Unit() string {
	return "By"
}

// Description returns the semantic convention description of the instrument
func (PagingUsageObservable) Description() string {
	return "UNIX swap or windows pagefile usage."
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the unique identifier for the device
// responsible for managing paging operations.
func (PagingUsageObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// AttrPagingState returns an optional attribute for the "system.paging.state"
// semantic convention. It represents the memory paging state.
func (PagingUsageObservable) AttrPagingState(val PagingStateAttr) attribute.KeyValue {
	return attribute.String("system.paging.state", string(val))
}

// PagingUtilization is an instrument used to record metric values conforming to
// the "system.paging.utilization" semantic conventions. It represents the swap
// (UNIX) or pagefile (windows) utilization.
//
// Stability: Development
type PagingUtilization struct {
	metric.Float64Gauge
}

var newPagingUtilizationOpts = []metric.Float64GaugeOption{
	metric.WithDescription("Swap (UNIX) or pagefile (windows) utilization."),
	metric.WithUnit("1"),
}

// NewPagingUtilization returns a new PagingUtilization instrument.
//
// Stability: Development
func NewPagingUtilization(
	m metric.Meter,
	opt ...metric.Float64GaugeOption,
) (PagingUtilization, error) {
	// Check if the meter is nil.
	if m == nil {
		return PagingUtilization{noop.Float64Gauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newPagingUtilizationOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newPagingUtilizationOpts...)
	}

	i, err := m.Float64Gauge(
		"system.paging.utilization",
		opt...,
	)
	if err != nil {
		return PagingUtilization{noop.Float64Gauge{}}, err
	}
	return PagingUtilization{i}, nil
}

// Inst returns the underlying metric instrument.
func (m PagingUtilization) Inst() metric.Float64Gauge {
	return m.Float64Gauge
}

// Name returns the semantic convention name of the instrument.
func (PagingUtilization) Name() string {
	return "system.paging.utilization"
}

// Unit returns the semantic convention unit of the instrument
func (PagingUtilization) Unit() string {
	return "1"
}

// Description returns the semantic convention description of the instrument
func (PagingUtilization) Description() string {
	return "Swap (UNIX) or pagefile (windows) utilization."
}

// Record records val to the current distribution for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m PagingUtilization) Record(
	ctx context.Context,
	val float64,
	attrs ...attribute.KeyValue,
) {
	if !m.Float64Gauge.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Gauge.Record(ctx, val)
		return
	}

	o := metricpool.RecordOptions()
	defer metricpool.PutRecordOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Float64Gauge.Record(ctx, val, *o...)
}

// RecordSet records val to the current distribution for set.
func (m PagingUtilization) RecordSet(ctx context.Context, val float64, set attribute.Set) {
	if !m.Float64Gauge.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Gauge.Record(ctx, val)
		return
	}

	o := metricpool.RecordOptions()
	defer metricpool.PutRecordOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Gauge.Record(ctx, val, *o...)
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the unique identifier for the device
// responsible for managing paging operations.
func (PagingUtilization) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// AttrPagingState returns an optional attribute for the "system.paging.state"
// semantic convention. It represents the memory paging state.
func (PagingUtilization) AttrPagingState(val PagingStateAttr) attribute.KeyValue {
	return attribute.String("system.paging.state", string(val))
}

// PagingUtilizationObservable is an instrument used to record metric values
// conforming to the "system.paging.utilization" semantic conventions. It
// represents the swap (UNIX) or pagefile (windows) utilization.
//
// Stability: Development
type PagingUtilizationObservable struct {
	metric.Float64ObservableGauge
}

var newPagingUtilizationObservableOpts = []metric.Float64ObservableGaugeOption{
	metric.WithDescription("Swap (UNIX) or pagefile (windows) utilization."),
	metric.WithUnit("1"),
}

// NewPagingUtilizationObservable returns a new PagingUtilizationObservable
// instrument.
//
// Stability: Development
func NewPagingUtilizationObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableGaugeOption,
) (PagingUtilizationObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return PagingUtilizationObservable{noop.Float64ObservableGauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newPagingUtilizationObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newPagingUtilizationObservableOpts...)
	}

	i, err := m.Float64ObservableGauge(
		"system.paging.utilization",
		opt...,
	)
	if err != nil {
		return PagingUtilizationObservable{noop.Float64ObservableGauge{}}, err
	}
	return PagingUtilizationObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m PagingUtilizationObservable) Inst() metric.Float64ObservableGauge {
	return m.Float64ObservableGauge
}

// Name returns the semantic convention name of the instrument.
func (PagingUtilizationObservable) Name() string {
	return "system.paging.utilization"
}

// Unit returns the semantic convention unit of the instrument
func (PagingUtilizationObservable) Unit() string {
	return "1"
}

// Description returns the semantic convention description of the instrument
func (PagingUtilizationObservable) Description() string {
	return "Swap (UNIX) or pagefile (windows) utilization."
}

// AttrDeviceName returns an optional attribute for the "system.device.name"
// semantic convention. It represents the unique identifier for the device
// responsible for managing paging operations.
func (PagingUtilizationObservable) AttrDeviceName(val string) attribute.KeyValue {
	return attribute.String("system.device.name", val)
}

// AttrPagingState returns an optional attribute for the "system.paging.state"
// semantic convention. It represents the memory paging state.
func (PagingUtilizationObservable) AttrPagingState(val PagingStateAttr) attribute.KeyValue {
	return attribute.String("system.paging.state", string(val))
}

// ProcessCount is an instrument used to record metric values conforming to the
// "system.process.count" semantic conventions. It represents the total number of
// processes in each state.
//
// Stability: Development
type ProcessCount struct {
	metric.Int64UpDownCounter
}

var newProcessCountOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("Total number of processes in each state."),
	metric.WithUnit("{process}"),
}

// NewProcessCount returns a new ProcessCount instrument.
//
// Stability: Development
func NewProcessCount(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (ProcessCount, error) {
	// Check if the meter is nil.
	if m == nil {
		return ProcessCount{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newProcessCountOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newProcessCountOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.process.count",
		opt...,
	)
	if err != nil {
		return ProcessCount{noop.Int64UpDownCounter{}}, err
	}
	return ProcessCount{i}, nil
}

// Inst returns the underlying metric instrument.
func (m ProcessCount) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (ProcessCount) Name() string {
	return "system.process.count"
}

// Unit returns the semantic convention unit of the instrument
func (ProcessCount) Unit() string {
	return "{process}"
}

// Description returns the semantic convention description of the instrument
func (ProcessCount) Description() string {
	return "Total number of processes in each state."
}

// Add adds incr to the existing count for attrs.
//
// All additional attrs passed are included in the recorded value.
func (m ProcessCount) Add(
	ctx context.Context,
	incr int64,
	attrs ...attribute.KeyValue,
) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(
		*o,
		metric.WithAttributes(
			attrs...,
		),
	)

	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m ProcessCount) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AttrProcessState returns an optional attribute for the "process.state"
// semantic convention. It represents the process state, e.g.,
// [Linux Process State Codes].
//
// [Linux Process State Codes]: https://man7.org/linux/man-pages/man1/ps.1.html#PROCESS_STATE_CODES
func (ProcessCount) AttrProcessState(val ProcessStateAttr) attribute.KeyValue {
	return attribute.String("process.state", string(val))
}

// ProcessCountObservable is an instrument used to record metric values
// conforming to the "system.process.count" semantic conventions. It represents
// the total number of processes in each state.
//
// Stability: Development
type ProcessCountObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newProcessCountObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("Total number of processes in each state."),
	metric.WithUnit("{process}"),
}

// NewProcessCountObservable returns a new ProcessCountObservable instrument.
//
// Stability: Development
func NewProcessCountObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (ProcessCountObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return ProcessCountObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newProcessCountObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newProcessCountObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.process.count",
		opt...,
	)
	if err != nil {
		return ProcessCountObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return ProcessCountObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m ProcessCountObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (ProcessCountObservable) Name() string {
	return "system.process.count"
}

// Unit returns the semantic convention unit of the instrument
func (ProcessCountObservable) Unit() string {
	return "{process}"
}

// Description returns the semantic convention description of the instrument
func (ProcessCountObservable) Description() string {
	return "Total number of processes in each state."
}

// AttrProcessState returns an optional attribute for the "process.state"
// semantic convention. It represents the process state, e.g.,
// [Linux Process State Codes].
//
// [Linux Process State Codes]: https://man7.org/linux/man-pages/man1/ps.1.html#PROCESS_STATE_CODES
func (ProcessCountObservable) AttrProcessState(val ProcessStateAttr) attribute.KeyValue {
	return attribute.String("process.state", string(val))
}

// ProcessCreated is an instrument used to record metric values conforming to the
// "system.process.created" semantic conventions. It represents the total number
// of processes created over uptime of the host.
//
// Stability: Development
type ProcessCreated struct {
	metric.Int64Counter
}

var newProcessCreatedOpts = []metric.Int64CounterOption{
	metric.WithDescription("Total number of processes created over uptime of the host."),
	metric.WithUnit("{process}"),
}

// NewProcessCreated returns a new ProcessCreated instrument.
//
// Stability: Development
func NewProcessCreated(
	m metric.Meter,
	opt ...metric.Int64CounterOption,
) (ProcessCreated, error) {
	// Check if the meter is nil.
	if m == nil {
		return ProcessCreated{noop.Int64Counter{}}, nil
	}

	if len(opt) == 0 {
		opt = newProcessCreatedOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newProcessCreatedOpts...)
	}

	i, err := m.Int64Counter(
		"system.process.created",
		opt...,
	)
	if err != nil {
		return ProcessCreated{noop.Int64Counter{}}, err
	}
	return ProcessCreated{i}, nil
}

// Inst returns the underlying metric instrument.
func (m ProcessCreated) Inst() metric.Int64Counter {
	return m.Int64Counter
}

// Name returns the semantic convention name of the instrument.
func (ProcessCreated) Name() string {
	return "system.process.created"
}

// Unit returns the semantic convention unit of the instrument
func (ProcessCreated) Unit() string {
	return "{process}"
}

// Description returns the semantic convention description of the instrument
func (ProcessCreated) Description() string {
	return "Total number of processes created over uptime of the host."
}

// Add adds incr to the existing count for attrs.
func (m ProcessCreated) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64Counter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
func (m ProcessCreated) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64Counter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64Counter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64Counter.Add(ctx, incr, *o...)
}

// ProcessCreatedObservable is an instrument used to record metric values
// conforming to the "system.process.created" semantic conventions. It represents
// the total number of processes created over uptime of the host.
//
// Stability: Development
type ProcessCreatedObservable struct {
	metric.Int64ObservableCounter
}

var newProcessCreatedObservableOpts = []metric.Int64ObservableCounterOption{
	metric.WithDescription("Total number of processes created over uptime of the host."),
	metric.WithUnit("{process}"),
}

// NewProcessCreatedObservable returns a new ProcessCreatedObservable instrument.
//
// Stability: Development
func NewProcessCreatedObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableCounterOption,
) (ProcessCreatedObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return ProcessCreatedObservable{noop.Int64ObservableCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newProcessCreatedObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newProcessCreatedObservableOpts...)
	}

	i, err := m.Int64ObservableCounter(
		"system.process.created",
		opt...,
	)
	if err != nil {
		return ProcessCreatedObservable{noop.Int64ObservableCounter{}}, err
	}
	return ProcessCreatedObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m ProcessCreatedObservable) Inst() metric.Int64ObservableCounter {
	return m.Int64ObservableCounter
}

// Name returns the semantic convention name of the instrument.
func (ProcessCreatedObservable) Name() string {
	return "system.process.created"
}

// Unit returns the semantic convention unit of the instrument
func (ProcessCreatedObservable) Unit() string {
	return "{process}"
}

// Description returns the semantic convention description of the instrument
func (ProcessCreatedObservable) Description() string {
	return "Total number of processes created over uptime of the host."
}

// ProcessLimit is an instrument used to record metric values conforming to the
// "system.process.limit" semantic conventions. It represents the maximum number
// of concurrent processes/tasks allowed by the operating system.
//
// Stability: Development
type ProcessLimit struct {
	metric.Int64UpDownCounter
}

var newProcessLimitOpts = []metric.Int64UpDownCounterOption{
	metric.WithDescription("The maximum number of concurrent processes/tasks allowed by the operating system."),
	metric.WithUnit("{thread}"),
}

// NewProcessLimit returns a new ProcessLimit instrument.
//
// Stability: Development
func NewProcessLimit(
	m metric.Meter,
	opt ...metric.Int64UpDownCounterOption,
) (ProcessLimit, error) {
	// Check if the meter is nil.
	if m == nil {
		return ProcessLimit{noop.Int64UpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newProcessLimitOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newProcessLimitOpts...)
	}

	i, err := m.Int64UpDownCounter(
		"system.process.limit",
		opt...,
	)
	if err != nil {
		return ProcessLimit{noop.Int64UpDownCounter{}}, err
	}
	return ProcessLimit{i}, nil
}

// Inst returns the underlying metric instrument.
func (m ProcessLimit) Inst() metric.Int64UpDownCounter {
	return m.Int64UpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (ProcessLimit) Name() string {
	return "system.process.limit"
}

// Unit returns the semantic convention unit of the instrument
func (ProcessLimit) Unit() string {
	return "{thread}"
}

// Description returns the semantic convention description of the instrument
func (ProcessLimit) Description() string {
	return "The maximum number of concurrent processes/tasks allowed by the operating system."
}

// Add adds incr to the existing count for attrs.
//
// On Linux, this corresponds to `/proc/sys/kernel/pid_max` or
// `/proc/sys/kernel/threads-max`.
// A per-user process limit may also be retrieved via `getrlimit(RLIMIT_NPROC)`.
// On BSD-like systems, this corresponds to `sysctl kern.maxproc`. This metric is
// unsupported on Windows systems.
func (m ProcessLimit) Add(ctx context.Context, incr int64, attrs ...attribute.KeyValue) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// AddSet adds incr to the existing count for set.
//
// On Linux, this corresponds to `/proc/sys/kernel/pid_max` or
// `/proc/sys/kernel/threads-max`.
// A per-user process limit may also be retrieved via `getrlimit(RLIMIT_NPROC)`.
// On BSD-like systems, this corresponds to `sysctl kern.maxproc`. This metric is
// unsupported on Windows systems.
func (m ProcessLimit) AddSet(ctx context.Context, incr int64, set attribute.Set) {
	if !m.Int64UpDownCounter.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Int64UpDownCounter.Add(ctx, incr)
		return
	}

	o := metricpool.AddOptions()
	defer metricpool.PutAddOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Int64UpDownCounter.Add(ctx, incr, *o...)
}

// ProcessLimitObservable is an instrument used to record metric values
// conforming to the "system.process.limit" semantic conventions. It represents
// the maximum number of concurrent processes/tasks allowed by the operating
// system.
//
// Stability: Development
type ProcessLimitObservable struct {
	metric.Int64ObservableUpDownCounter
}

var newProcessLimitObservableOpts = []metric.Int64ObservableUpDownCounterOption{
	metric.WithDescription("The maximum number of concurrent processes/tasks allowed by the operating system."),
	metric.WithUnit("{thread}"),
}

// NewProcessLimitObservable returns a new ProcessLimitObservable instrument.
//
// Stability: Development
func NewProcessLimitObservable(
	m metric.Meter,
	opt ...metric.Int64ObservableUpDownCounterOption,
) (ProcessLimitObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return ProcessLimitObservable{noop.Int64ObservableUpDownCounter{}}, nil
	}

	if len(opt) == 0 {
		opt = newProcessLimitObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newProcessLimitObservableOpts...)
	}

	i, err := m.Int64ObservableUpDownCounter(
		"system.process.limit",
		opt...,
	)
	if err != nil {
		return ProcessLimitObservable{noop.Int64ObservableUpDownCounter{}}, err
	}
	return ProcessLimitObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m ProcessLimitObservable) Inst() metric.Int64ObservableUpDownCounter {
	return m.Int64ObservableUpDownCounter
}

// Name returns the semantic convention name of the instrument.
func (ProcessLimitObservable) Name() string {
	return "system.process.limit"
}

// Unit returns the semantic convention unit of the instrument
func (ProcessLimitObservable) Unit() string {
	return "{thread}"
}

// Description returns the semantic convention description of the instrument
func (ProcessLimitObservable) Description() string {
	return "The maximum number of concurrent processes/tasks allowed by the operating system."
}

// Uptime is an instrument used to record metric values conforming to the
// "system.uptime" semantic conventions. It represents the time the system has
// been running.
//
// Stability: Development
type Uptime struct {
	metric.Float64Gauge
}

var newUptimeOpts = []metric.Float64GaugeOption{
	metric.WithDescription("The time the system has been running."),
	metric.WithUnit("s"),
}

// NewUptime returns a new Uptime instrument.
//
// Stability: Development
func NewUptime(
	m metric.Meter,
	opt ...metric.Float64GaugeOption,
) (Uptime, error) {
	// Check if the meter is nil.
	if m == nil {
		return Uptime{noop.Float64Gauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newUptimeOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newUptimeOpts...)
	}

	i, err := m.Float64Gauge(
		"system.uptime",
		opt...,
	)
	if err != nil {
		return Uptime{noop.Float64Gauge{}}, err
	}
	return Uptime{i}, nil
}

// Inst returns the underlying metric instrument.
func (m Uptime) Inst() metric.Float64Gauge {
	return m.Float64Gauge
}

// Name returns the semantic convention name of the instrument.
func (Uptime) Name() string {
	return "system.uptime"
}

// Unit returns the semantic convention unit of the instrument
func (Uptime) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (Uptime) Description() string {
	return "The time the system has been running."
}

// Record records val to the current distribution for attrs.
//
// Instrumentations SHOULD use a gauge with type `double` and measure uptime in
// seconds as a floating point number with the highest precision available.
// The actual accuracy would depend on the instrumentation and operating system.
func (m Uptime) Record(ctx context.Context, val float64, attrs ...attribute.KeyValue) {
	if !m.Float64Gauge.Enabled(ctx) {
		return
	}
	if len(attrs) == 0 {
		m.Float64Gauge.Record(ctx, val)
		return
	}

	o := metricpool.RecordOptions()
	defer metricpool.PutRecordOptions(o)

	*o = append(*o, metric.WithAttributes(attrs...))
	m.Float64Gauge.Record(ctx, val, *o...)
}

// RecordSet records val to the current distribution for set.
//
// Instrumentations SHOULD use a gauge with type `double` and measure uptime in
// seconds as a floating point number with the highest precision available.
// The actual accuracy would depend on the instrumentation and operating system.
func (m Uptime) RecordSet(ctx context.Context, val float64, set attribute.Set) {
	if !m.Float64Gauge.Enabled(ctx) {
		return
	}
	if set.Len() == 0 {
		m.Float64Gauge.Record(ctx, val)
		return
	}

	o := metricpool.RecordOptions()
	defer metricpool.PutRecordOptions(o)

	*o = append(*o, metric.WithAttributeSet(set))
	m.Float64Gauge.Record(ctx, val, *o...)
}

// UptimeObservable is an instrument used to record metric values conforming to
// the "system.uptime" semantic conventions. It represents the time the system
// has been running.
//
// Stability: Development
type UptimeObservable struct {
	metric.Float64ObservableGauge
}

var newUptimeObservableOpts = []metric.Float64ObservableGaugeOption{
	metric.WithDescription("The time the system has been running."),
	metric.WithUnit("s"),
}

// NewUptimeObservable returns a new UptimeObservable instrument.
//
// Stability: Development
func NewUptimeObservable(
	m metric.Meter,
	opt ...metric.Float64ObservableGaugeOption,
) (UptimeObservable, error) {
	// Check if the meter is nil.
	if m == nil {
		return UptimeObservable{noop.Float64ObservableGauge{}}, nil
	}

	if len(opt) == 0 {
		opt = newUptimeObservableOpts
	} else {
		opt = append(opt[:len(opt):len(opt)], newUptimeObservableOpts...)
	}

	i, err := m.Float64ObservableGauge(
		"system.uptime",
		opt...,
	)
	if err != nil {
		return UptimeObservable{noop.Float64ObservableGauge{}}, err
	}
	return UptimeObservable{i}, nil
}

// Inst returns the underlying metric instrument.
func (m UptimeObservable) Inst() metric.Float64ObservableGauge {
	return m.Float64ObservableGauge
}

// Name returns the semantic convention name of the instrument.
func (UptimeObservable) Name() string {
	return "system.uptime"
}

// Unit returns the semantic convention unit of the instrument
func (UptimeObservable) Unit() string {
	return "s"
}

// Description returns the semantic convention description of the instrument
func (UptimeObservable) Description() string {
	return "The time the system has been running."
}
