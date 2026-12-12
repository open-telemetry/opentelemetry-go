// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package internal

import (
	"fmt"
	"strconv"
)

// PartialSuccess represents an OTLP partial-success response. Use
// `errors.Is(err, PartialSuccess{})` to test whether an error passed to the
// OTel error handler belongs to this category.
type PartialSuccess struct {
	ErrorMessage  string
	RejectedItems int64
	RejectedKind  string
}

var _ error = PartialSuccess{}

// Error implements the error interface.
func (ps PartialSuccess) Error() string {
	msg := "empty message"
	if ps.ErrorMessage != "" {
		// The message is chosen by the export destination and reaches the
		// diagnostic log unaltered. Quote it so control characters cannot
		// forge log records.
		msg = strconv.Quote(ps.ErrorMessage)
	}
	return fmt.Sprintf("OTLP partial success: %s (%d %s rejected)", msg, ps.RejectedItems, ps.RejectedKind)
}

// Is supports matching with errors.Is.
func (PartialSuccess) Is(err error) bool {
	_, ok := err.(PartialSuccess)
	return ok
}

// ErrorType returns the semantic convention error.type value for partial-success rejections.
func (PartialSuccess) ErrorType() string {
	return "rejected"
}

// LogPartialSuccessError returns an error describing a partial-success
// response for the log signal.
func LogPartialSuccessError(itemsRejected int64, errorMessage string) error {
	return PartialSuccess{
		ErrorMessage:  errorMessage,
		RejectedItems: itemsRejected,
		RejectedKind:  "logs",
	}
}
