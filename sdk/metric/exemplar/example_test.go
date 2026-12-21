// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package exemplar_test

import (
	"fmt"

	"go.opentelemetry.io/otel/sdk/metric/exemplar"
)

func ExampleNewValue() {
	i := exemplar.NewValue[int64](42)
	f := exemplar.NewValue[float64](0.5)

	fmt.Println(i.Int64(), f.Float64())
	// A wrong-type accessor returns zero.
	fmt.Println(i.Float64(), f.Int64())

	// Output:
	// 42 0.5
	// 0 0
}
