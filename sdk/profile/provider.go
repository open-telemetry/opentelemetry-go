// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package profile

import (
	"context"
	"sync"
	"sync/atomic"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/sdk/profile/profiledata"
	"go.opentelemetry.io/otel/sdk/resource"
)

type config struct {
	res     *resource.Resource
	readers []Reader
}

func newConfig(options []Option) config {
	var c config
	for _, o := range options {
		if o != nil {
			c = o.apply(c)
		}
	}
	if c.res == nil {
		c.res = resource.Default()
	}
	return c
}

// Option applies configuration to a [ProfilerProvider].
type Option interface {
	apply(config) config
}

type optionFunc func(config) config

func (f optionFunc) apply(c config) config { return f(c) }

// WithResource associates a [resource.Resource] with all profiles produced by
// the [ProfilerProvider]. The passed resource is merged with
// [resource.Environment] using [resource.Merge], where res takes precedence.
// By default, [resource.Default] is used.
func WithResource(res *resource.Resource) Option {
	return optionFunc(func(c config) config {
		var err error
		c.res, err = resource.Merge(resource.Environment(), res)
		if err != nil {
			otel.Handle(err)
		}
		return c
	})
}

// WithReader registers a [Reader] with the [ProfilerProvider]. Nil readers are
// ignored.
func WithReader(r Reader) Option {
	return optionFunc(func(c config) config {
		if r != nil {
			c.readers = append(c.readers, r)
		}
		return c
	})
}

// ProfilerProvider coordinates [Reader] pipelines sharing a single
// [resource.Resource].
type ProfilerProvider struct {
	res     *resource.Resource
	readers []Reader

	stopped      atomic.Bool
	shutdownOnce sync.Once
}

// NewProfilerProvider returns a new configured [ProfilerProvider].
func NewProfilerProvider(options ...Option) *ProfilerProvider {
	cfg := newConfig(options)
	pp := &ProfilerProvider{
		res:     cfg.res,
		readers: cfg.readers,
	}

	sp := providerProducer{res: cfg.res}
	for _, r := range pp.readers {
		r.register(sp)
	}
	return pp
}

type providerProducer struct {
	res *resource.Resource
}

func (p providerProducer) produce(_ context.Context, rp *profiledata.ResourceProfiles) error {
	rp.Resource = p.res
	rp.ScopeProfiles = rp.ScopeProfiles[:0]
	return nil
}

// ForceFlush flushes all registered [Reader] instances that implement
// ForceFlush(context.Context) error.
//
// This method is safe to call concurrently.
func (pp *ProfilerProvider) ForceFlush(ctx context.Context) error {
	if pp.stopped.Load() {
		return nil
	}
	var err error
	for _, r := range pp.readers {
		if f, ok := r.(interface{ ForceFlush(context.Context) error }); ok {
			err = joinErrors(err, f.ForceFlush(ctx))
		}
	}
	return err
}

// Shutdown flushes and shuts down all registered [Reader] instances and their
// attached producers. Subsequent calls perform no operation and return nil.
//
// This method is safe to call concurrently.
func (pp *ProfilerProvider) Shutdown(ctx context.Context) error {
	var err error
	pp.shutdownOnce.Do(func() {
		pp.stopped.Store(true)
		for _, r := range pp.readers {
			err = joinErrors(err, r.Shutdown(ctx))
		}
	})
	return err
}
