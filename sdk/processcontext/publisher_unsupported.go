// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package processcontext

import "go.opentelemetry.io/otel/sdk/resource"

// publisher is a no-op: the specification requires publication to be treated
// as a no-op where it is unsupported.
type publisher struct{}

func newPublisher(_ *resource.Resource, _ config) (*publisher, error) {
	return &publisher{}, nil
}

func (p *publisher) update(_ *resource.Resource) error { return nil }

func (p *publisher) shutdown() {}
