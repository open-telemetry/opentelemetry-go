// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package trace

import (
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
)

// endingSpan wraps a recordingSpan that has stopped recording (endTime set)
// and is handed to span processor OnEnding callbacks. It is the only way to
// mutate a span once the span has stopped recording; its mutating methods
// check recordingSpan.ending instead of isRecording so that processors can
// still modify the span while OnEnding callbacks run. Once they have returned
// the mutating methods are no-ops.
type endingSpan struct {
	*recordingSpan
}

var _ ReadWriteSpan = endingSpan{}

// IsRecording returns true only while OnEnding callbacks are running. A span
// retained past the callback is immutable and reports false.
func (s endingSpan) IsRecording() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ending
}

// End is a no-op: the span is already in the process of ending.
func (endingSpan) End(...trace.SpanEndOption) {}

// SetStatus sets the status of the span.
func (s endingSpan) SetStatus(code codes.Code, description string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ending {
		return
	}
	s.setStatus(code, description)
}

// SetAttributes sets attributes on the span.
func (s endingSpan) SetAttributes(attributes ...attribute.KeyValue) {
	if len(attributes) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ending {
		return
	}
	s.setAttributes(attributes...)
}

// SetName sets the name of the span.
func (s endingSpan) SetName(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ending {
		return
	}
	s.setName(name)
}

// AddEvent adds an event to the span.
func (s endingSpan) AddEvent(name string, o ...trace.EventOption) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ending {
		return
	}
	s.addEvent(name, o...)
}

// AddLink adds a link to the span.
func (s endingSpan) AddLink(link trace.Link) {
	if !link.SpanContext.IsValid() && len(link.Attributes) == 0 &&
		link.SpanContext.TraceState().Len() == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ending {
		return
	}
	s.addLink(link)
}

// RecordError records an error event on the span.
func (s endingSpan) RecordError(err error, opts ...trace.EventOption) {
	if err == nil {
		return
	}
	// err.Error() is caller-controlled and may call back into this span.
	// Build the event options before acquiring s.mu to avoid deadlock.
	opts = append(opts, trace.WithAttributes(
		semconv.ExceptionType(typeStr(err)),
		semconv.ExceptionMessage(err.Error()),
	))
	c := trace.NewEventConfig(opts...)
	if c.StackTrace() {
		opts = append(opts, trace.WithAttributes(
			semconv.ExceptionStacktrace(recordStackTrace()),
		))
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ending {
		return
	}
	s.addEvent(semconv.ExceptionEventName, opts...)
}
