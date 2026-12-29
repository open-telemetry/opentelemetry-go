// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package global

import (
	"context"
	"sync"
	"sync/atomic"

	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/embedded"
)

type loggerProvider struct {
	embedded.LoggerProvider

	mu       sync.Mutex
	loggers  map[il]*logger
	delegate log.LoggerProvider
}

// This is a compile-time guarantee that loggerProvider implements LoggerProvider.
var _ log.LoggerProvider = (*loggerProvider)(nil)

func (p *loggerProvider) Logger(name string, options ...log.LoggerOption) log.Logger {
	p.mu.Lock()
	if delegate := p.delegate; delegate != nil {
		p.mu.Unlock()
		return delegate.Logger(name, options...)
	}
	defer p.mu.Unlock()

	cfg := log.NewLoggerConfig(options...)
	key := il{
		name:    name,
		version: cfg.InstrumentationVersion(),
		schema:  cfg.SchemaURL(),
		attrs:   cfg.InstrumentationAttributes(),
	}

	if p.loggers == nil {
		l := &logger{name: name, options: options}
		p.loggers = map[il]*logger{key: l}
		return l
	}

	if l, ok := p.loggers[key]; ok {
		return l
	}

	l := &logger{name: name, options: options}
	p.loggers[key] = l
	return l
}

func (p *loggerProvider) setDelegate(provider log.LoggerProvider) {
	p.mu.Lock()
	p.delegate = provider
	loggersSnapshot := p.loggers
	p.loggers = nil // Only set logger delegates once.
	p.mu.Unlock()

	for _, l := range loggersSnapshot {
		l.setDelegate(provider)
	}
}

type logger struct {
	embedded.Logger

	name    string
	options []log.LoggerOption

	delegate atomic.Value // log.Logger
}

// This is a compile-time guarantee that logger implements Logger.
var _ log.Logger = (*logger)(nil)

func (l *logger) Emit(ctx context.Context, r log.Record) {
	if del, ok := l.delegate.Load().(log.Logger); ok {
		del.Emit(ctx, r)
	}
}

func (l *logger) Enabled(ctx context.Context, param log.EnabledParameters) bool {
	var enabled bool
	if del, ok := l.delegate.Load().(log.Logger); ok {
		enabled = del.Enabled(ctx, param)
	}
	return enabled
}

func (l *logger) setDelegate(provider log.LoggerProvider) {
	l.delegate.Store(provider.Logger(l.name, l.options...))
}
