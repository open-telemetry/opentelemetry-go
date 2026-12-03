// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package trace_test

import (
	"fmt"

	"go.opentelemetry.io/otel/trace"
)

func ExampleTraceFlags_WithSampled() {
	original := trace.FlagsRandom
	returned := original.WithSampled(true)

	fmt.Println("original sampled:", original.IsSampled())
	fmt.Println("original random:", original.IsRandom())
	fmt.Println("returned sampled:", returned.IsSampled())
	fmt.Println("returned random:", returned.IsRandom())
	// Output:
	// original sampled: false
	// original random: true
	// returned sampled: true
	// returned random: true
}
