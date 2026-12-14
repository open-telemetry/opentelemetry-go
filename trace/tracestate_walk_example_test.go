// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package trace_test

import (
	"fmt"

	"go.opentelemetry.io/otel/trace"
)

func ExampleTraceState_Walk() {
	ts, err := trace.ParseTraceState("a=one,b=two")
	if err != nil {
		panic(err)
	}

	visited := 0
	ts.Walk(func(_, _ string) bool {
		visited++
		return false // Returning false stops the walk.
	})

	fmt.Println("visited:", visited)
	// Output:
	// visited: 1
}
