// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package baggage_test

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/baggage"
)

func ExampleBaggage_SetMember() {
	orig, err := baggage.Parse("tenant=old")
	if err != nil {
		panic(err)
	}

	m, err := baggage.NewMember("tenant", "new")
	if err != nil {
		panic(err)
	}

	updated, err := orig.SetMember(m)
	if err != nil {
		panic(err)
	}

	fmt.Println(orig)
	fmt.Println(updated)
	// Output:
	// tenant=old
	// tenant=new
}

func ExampleNewMemberRaw() {
	m, err := baggage.NewMemberRaw("greeting", "hello, world")
	if err != nil {
		panic(err)
	}

	fmt.Println(m.Value())
	fmt.Println(m.String())
	// Output:
	// hello, world
	// greeting=hello%2C%20world
}

func ExampleContextWithoutBaggage() {
	b, err := baggage.Parse("tenant=acme")
	if err != nil {
		panic(err)
	}

	ctx := baggage.ContextWithBaggage(context.Background(), b)
	derived := baggage.ContextWithoutBaggage(ctx)

	fmt.Println(baggage.FromContext(ctx).Len())
	fmt.Println(baggage.FromContext(derived).Len())
	// Output:
	// 1
	// 0
}

func ExampleProperty_Value() {
	keyOnly, err := baggage.NewKeyProperty("flag")
	if err != nil {
		panic(err)
	}

	empty, err := baggage.NewKeyValuePropertyRaw("note", "")
	if err != nil {
		panic(err)
	}

	_, ok := keyOnly.Value()
	fmt.Println(ok)

	_, ok = empty.Value()
	fmt.Println(ok)
	// Output:
	// false
	// true
}
