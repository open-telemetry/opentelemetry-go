// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

/*
Package profile provides an experimental OpenTelemetry Profiles SDK for Go.

The Profiles signal is currently Alpha in the OpenTelemetry specification
(https://opentelemetry.io/docs/specs/otel/profiles/). This package may change
in backwards-incompatible ways between releases.

The entry point is [NewProfilerProvider], which coordinates [Reader]
implementations ([PeriodicReader] and [ManualReader]) with their attached
[Producer] instances (such as [RuntimeProducer] for Go runtime heap,
allocation, goroutine, and CPU profiles), collecting and exporting
[go.opentelemetry.io/otel/sdk/profile/profiledata.ResourceProfiles] through an
[Exporter].
*/
package profile
