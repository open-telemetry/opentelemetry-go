// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package resource

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReader(t *testing.T) {
	reader := &hostIDReaderWindows{}
	result, err := reader.read()

	require.NoError(t, err)
	require.NotEmpty(t, result)
}

func TestHostIDFromMachineGUID(t *testing.T) {
	for _, test := range []struct {
		name string
		guid string
		err  error
		want string
	}{
		{name: "valid", guid: "6ba7b810-9dad-11d1-80b4-00c04fd430c8", want: "6ba7b810-9dad-11d1-80b4-00c04fd430c8"},
		{name: "padded", guid: "  6ba7b810-9dad-11d1-80b4-00c04fd430c8\r\n", want: "6ba7b810-9dad-11d1-80b4-00c04fd430c8"},
		{name: "empty", guid: ""},
		{name: "whitespace only", guid: " \t\r\n"},
		{name: "read error", err: errors.New("no key")},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := hostIDFromMachineGUID(func() (string, error) { return test.guid, test.err })
			if test.want == "" {
				require.Error(t, err)
				require.Empty(t, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
}
