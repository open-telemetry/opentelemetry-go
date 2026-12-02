// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package attribute_test

import (
	"fmt"

	"go.opentelemetry.io/otel/attribute"
)

func ExampleDefaultEncoder() {
	// Backslashes, equal signs and commas are escaped with a backslash.
	set := attribute.NewSet(attribute.String("key", "a,b=c"))

	fmt.Println(set.Encoded(attribute.DefaultEncoder()))
	// Output:
	// key=a\,b\=c
}
