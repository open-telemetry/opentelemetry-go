// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package attribute_test

import (
	"fmt"

	"go.opentelemetry.io/otel/attribute"
)

func ExampleSet_Filter() {
	set := attribute.NewSet(attribute.String("A", "a"), attribute.String("B", "b"))
	filter := attribute.NewAllowKeysFilter("A")

	filtered, removed := set.Filter(filter)

	fmt.Println(set.Len())
	fmt.Println(filtered.Len())
	fmt.Println(removed[0].Key)

	// Output:
	// 2
	// 1
	// B
}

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

func ExampleDefaultEncoder() {
	// Backslashes, equal signs and commas are escaped with a backslash.
	set := attribute.NewSet(attribute.String("key", "a,b=c"))

	fmt.Println(set.Encoded(attribute.DefaultEncoder()))
	// Output:
	// key=a\,b\=c
}
