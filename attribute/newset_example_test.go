// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package attribute_test

import (
	"fmt"

	"go.opentelemetry.io/otel/attribute"
)

func ExampleNewSet() {
	// The same key is supplied twice: the last value wins.
	set := attribute.NewSet(
		attribute.String("env", "staging"),
		attribute.String("env", "production"),
	)

	value, _ := set.Value("env")
	fmt.Println(set.Len())
	fmt.Println(value.AsString())
	// Output:
	// 1
	// production
}
