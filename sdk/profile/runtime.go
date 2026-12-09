// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package profile

import (
	"bytes"
	"context"
	"fmt"
	runtimepprof "runtime/pprof"
	"sync"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/profile/internal/pprof"
	"go.opentelemetry.io/otel/sdk/profile/profiledata"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

const runtimeScopePrefix = "go.opentelemetry.io/otel/sdk/profile/runtime/"

type runtimeProducerConfig struct {
	heap      bool
	allocs    bool
	goroutine bool
	cpu       bool
}

func defaultRuntimeProducerConfig() runtimeProducerConfig {
	return runtimeProducerConfig{
		heap:      true,
		allocs:    true,
		goroutine: true,
	}
}

// RuntimeProducerOption configures a [RuntimeProducer].
type RuntimeProducerOption interface {
	applyRuntime(runtimeProducerConfig) runtimeProducerConfig
}

type runtimeProducerOptionFunc func(runtimeProducerConfig) runtimeProducerConfig

func (f runtimeProducerOptionFunc) applyRuntime(c runtimeProducerConfig) runtimeProducerConfig {
	return f(c)
}

// WithoutHeapProfile disables live heap (inuse_space and inuse_objects) profile
// collection.
func WithoutHeapProfile() RuntimeProducerOption {
	return runtimeProducerOptionFunc(func(c runtimeProducerConfig) runtimeProducerConfig {
		c.heap = false
		return c
	})
}

// WithoutAllocsProfile disables allocation (alloc_space and alloc_objects)
// interval-delta profile collection and skips retaining a baseline heap
// snapshot between collections.
func WithoutAllocsProfile() RuntimeProducerOption {
	return runtimeProducerOptionFunc(func(c runtimeProducerConfig) runtimeProducerConfig {
		c.allocs = false
		return c
	})
}

// WithoutGoroutineProfile disables goroutine stack snapshot collection.
func WithoutGoroutineProfile() RuntimeProducerOption {
	return runtimeProducerOptionFunc(func(c runtimeProducerConfig) runtimeProducerConfig {
		c.goroutine = false
		return c
	})
}

// WithCPUProfile enables continuous in-process CPU profiling via
// [runtime/pprof.StartCPUProfile]. Because the Go runtime permits only one
// active CPU profiler per process, CPU profiling is disabled by default.
func WithCPUProfile() RuntimeProducerOption {
	return runtimeProducerOptionFunc(func(c runtimeProducerConfig) runtimeProducerConfig {
		c.cpu = true
		return c
	})
}

// RuntimeProducer collects profiles from the Go runtime via [runtime/pprof] and
// converts them into [profiledata.ScopeProfiles].
//
// By default, RuntimeProducer collects live heap, allocation (interval delta),
// and goroutine profiles without mutating global Go runtime profiling rates or
// claiming the single process-wide CPU profiler. CPU profiling can be enabled
// via [WithCPUProfile], and default profile kinds can be disabled via
// [WithoutHeapProfile], [WithoutAllocsProfile], and [WithoutGoroutineProfile].
// Samples carrying valid "otel.trace_id" and "otel.span_id" pprof string labels
// are converted into [profiledata.Link].
//
// Call [RuntimeProducer.Shutdown] (or attach the producer to a [Reader] via
// [WithProducer], which shuts it down during reader shutdown) to stop CPU
// profiling and release retained buffers and baselines.
type RuntimeProducer struct {
	cfg      runtimeProducerConfig
	buildIDs *pprof.BuildIDCache

	mu         sync.Mutex
	shutdown   bool
	buf        bytes.Buffer
	cpuBufs    [2]bytes.Buffer
	cpuBufIdx  int
	cpuActive  bool
	prevAllocs *pprof.Profile
}

var (
	_ Producer           = (*RuntimeProducer)(nil)
	_ producerShutdowner = (*RuntimeProducer)(nil)
)

// NewRuntimeProducer creates and starts a [RuntimeProducer] configured with
// opts.
func NewRuntimeProducer(opts ...RuntimeProducerOption) *RuntimeProducer {
	cfg := defaultRuntimeProducerConfig()
	for _, opt := range opts {
		if opt != nil {
			cfg = opt.applyRuntime(cfg)
		}
	}

	rp := &RuntimeProducer{
		cfg:      cfg,
		buildIDs: pprof.NewBuildIDCache(),
	}

	if cfg.allocs {
		// Capture an initial heap baseline at construction so the first Produce
		// emits allocations since construction, even for short-lived processes.
		if p, err := rp.snapshotLookup("heap"); err == nil {
			rp.prevAllocs = p
		}
	}

	if cfg.cpu {
		if err := runtimepprof.StartCPUProfile(&rp.cpuBufs[rp.cpuBufIdx]); err != nil {
			otel.Handle(fmt.Errorf("sdk/profile: start CPU profile: %w", err))
		} else {
			rp.cpuActive = true
		}
	}

	return rp
}

// Produce collects all enabled Go runtime profiles and returns them as
// [profiledata.ScopeProfiles], one per non-empty profile kind.
//
// This method is safe to call concurrently.
func (rp *RuntimeProducer) Produce(ctx context.Context) ([]profiledata.ScopeProfiles, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	rp.mu.Lock()
	defer rp.mu.Unlock()

	if rp.shutdown {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var out []profiledata.ScopeProfiles
	var err error

	if rp.cfg.cpu {
		sp, e := rp.collectCPU()
		if e != nil {
			err = joinErrors(err, e)
		}
		if len(sp.Profiles) > 0 {
			out = append(out, sp)
		}
	}

	if rp.cfg.heap || rp.cfg.allocs {
		if e := ctx.Err(); e != nil {
			return out, joinErrors(err, e)
		}
		sps, e := rp.collectHeapAndAllocs()
		if e != nil {
			err = joinErrors(err, e)
		}
		out = append(out, sps...)
	}

	if rp.cfg.goroutine {
		if e := ctx.Err(); e != nil {
			return out, joinErrors(err, e)
		}
		sp, e := rp.collectGoroutine()
		if e != nil {
			err = joinErrors(err, e)
		}
		if len(sp.Profiles) > 0 {
			out = append(out, sp)
		}
	}

	return out, err
}

// Shutdown stops CPU profiling (if started by this RuntimeProducer) and
// releases retained buffers and baselines, even if ctx is already canceled.
//
// Calling Shutdown more than once is safe and performs no action.
func (rp *RuntimeProducer) Shutdown(context.Context) error {
	rp.mu.Lock()
	defer rp.mu.Unlock()

	if rp.shutdown {
		return nil
	}
	rp.shutdown = true

	if rp.cpuActive {
		runtimepprof.StopCPUProfile()
		rp.cpuActive = false
	}
	rp.buf = bytes.Buffer{}
	rp.cpuBufs = [2]bytes.Buffer{}
	rp.prevAllocs = nil
	return nil
}

func (rp *RuntimeProducer) snapshotLookup(name string) (*pprof.Profile, error) {
	prof := runtimepprof.Lookup(name)
	if prof == nil {
		return nil, fmt.Errorf("sdk/profile: unknown runtime pprof profile %q", name)
	}
	rp.buf.Reset()
	if err := prof.WriteTo(&rp.buf, 0); err != nil {
		return nil, fmt.Errorf("sdk/profile: write %s profile: %w", name, err)
	}
	parsed, err := pprof.Parse(rp.buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("sdk/profile: parse %s profile: %w", name, err)
	}
	return parsed, nil
}

func (rp *RuntimeProducer) collectCPU() (profiledata.ScopeProfiles, error) {
	if !rp.cpuActive {
		// Retry starting CPU profiling if a previous external profiler finished.
		rp.cpuBufs[rp.cpuBufIdx].Reset()
		if err := runtimepprof.StartCPUProfile(&rp.cpuBufs[rp.cpuBufIdx]); err != nil {
			return profiledata.ScopeProfiles{}, fmt.Errorf("sdk/profile: start CPU profile: %w", err)
		}
		rp.cpuActive = true
		return profiledata.ScopeProfiles{}, nil
	}

	runtimepprof.StopCPUProfile()
	rp.cpuActive = false

	// Restart CPU profiling into the alternate buffer before parsing so CPU
	// profiling stays active during gzip/protobuf decoding.
	finished := &rp.cpuBufs[rp.cpuBufIdx]
	rp.cpuBufIdx ^= 1
	next := &rp.cpuBufs[rp.cpuBufIdx]
	next.Reset()

	var restartErr error
	if err := runtimepprof.StartCPUProfile(next); err != nil {
		restartErr = fmt.Errorf("sdk/profile: restart CPU profile: %w", err)
	} else {
		rp.cpuActive = true
	}

	parsed, parseErr := pprof.Parse(finished.Bytes())
	finished.Reset()

	if parseErr != nil {
		return profiledata.ScopeProfiles{}, joinErrors(
			fmt.Errorf("sdk/profile: parse cpu profile: %w", parseErr),
			restartErr,
		)
	}

	profs, scopeAttrs := pprof.Convert(parsed, pprof.ConvertOptions{
		DefaultSampleType: "cpu",
		BuildIDs:          rp.buildIDs,
	})
	return makeRuntimeScopeProfiles("cpu", profs, scopeAttrs), restartErr
}

func (rp *RuntimeProducer) collectHeapAndAllocs() ([]profiledata.ScopeProfiles, error) {
	cur, err := rp.snapshotLookup("heap")
	if err != nil {
		return nil, err
	}

	var out []profiledata.ScopeProfiles
	if rp.cfg.heap {
		profs, scopeAttrs := pprof.Convert(cur, pprof.ConvertOptions{
			SampleTypes:       []string{"inuse_space", "inuse_objects"},
			DefaultSampleType: "inuse_space",
			BuildIDs:          rp.buildIDs,
			Instantaneous:     true,
		})
		if len(profs) > 0 {
			out = append(out, makeRuntimeScopeProfiles("heap", profs, scopeAttrs))
		}
	}

	if rp.cfg.allocs {
		if rp.prevAllocs == nil {
			// Store the snapshot as the baseline and omit the allocs scope
			// instead of emitting cumulative counts since process start.
			rp.prevAllocs = cur
		} else {
			delta := pprof.Delta(rp.prevAllocs, cur)
			rp.prevAllocs = cur
			profs, scopeAttrs := pprof.Convert(delta, pprof.ConvertOptions{
				SampleTypes:       []string{"alloc_space", "alloc_objects"},
				DefaultSampleType: "alloc_space",
				BuildIDs:          rp.buildIDs,
			})
			if len(profs) > 0 {
				out = append(out, makeRuntimeScopeProfiles("allocs", profs, scopeAttrs))
			}
		}
	}

	return out, nil
}

func (rp *RuntimeProducer) collectGoroutine() (profiledata.ScopeProfiles, error) {
	cur, err := rp.snapshotLookup("goroutine")
	if err != nil {
		return profiledata.ScopeProfiles{}, err
	}
	profs, scopeAttrs := pprof.Convert(cur, pprof.ConvertOptions{
		BuildIDs:      rp.buildIDs,
		Instantaneous: true,
	})
	return makeRuntimeScopeProfiles("goroutine", profs, scopeAttrs), nil
}

func makeRuntimeScopeProfiles(
	kind string,
	profs []profiledata.Profile,
	scopeAttrs []attribute.KeyValue,
) profiledata.ScopeProfiles {
	if len(profs) == 0 {
		return profiledata.ScopeProfiles{}
	}
	return profiledata.ScopeProfiles{
		Scope: instrumentation.Scope{
			Name:       runtimeScopePrefix + kind,
			Version:    version(),
			SchemaURL:  semconv.SchemaURL,
			Attributes: attribute.NewSet(scopeAttrs...),
		},
		Profiles: profs,
	}
}
