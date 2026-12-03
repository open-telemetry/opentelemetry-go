// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package metricdata_test

import (
	"fmt"

	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func ExampleExtrema() {
	var unset metricdata.Extrema[int64]
	zero := metricdata.NewExtrema[int64](0)

	value, defined := unset.Value()
	fmt.Println("unset:", value, defined)
	value, defined = zero.Value()
	fmt.Println("zero:", value, defined)

	// Output:
	// unset: 0 false
	// zero: 0 true
}
