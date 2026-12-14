// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package trace_test

import (
	"fmt"

	"go.opentelemetry.io/otel/trace"
)

func ExampleTraceState_Insert() {
	original, err := trace.ParseTraceState("a=1,b=2")
	if err != nil {
		panic(err)
	}

	returned, err := original.Insert("b", "3")
	if err != nil {
		panic(err)
	}

	fmt.Println("original:", original)
	fmt.Println("returned:", returned)
	// Output:
	// original: a=1,b=2
	// returned: b=3,a=1
}
