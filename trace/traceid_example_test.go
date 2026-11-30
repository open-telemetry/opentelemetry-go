// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package trace_test

import (
	"fmt"

	"go.opentelemetry.io/otel/trace"
)

func ExampleTraceIDFromHex() {
	// A valid lowercase 32-character hex TraceID is parsed successfully.
	tid, err := trace.TraceIDFromHex("0102030405060708090a0b0c0d0e0f10")
	fmt.Println("valid:", tid.IsValid(), "err:", err != nil)

	// An all-zero TraceID is rejected as invalid.
	_, err = trace.TraceIDFromHex("00000000000000000000000000000000")
	fmt.Println("zero rejected:", err != nil)
	// Output:
	// valid: true err: false
	// zero rejected: true
}
