// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x

import sdkmetric "go.opentelemetry.io/otel/sdk/metric"

type finishingOption struct {
	sdkmetric.Option
}

// Experimental prevents the SDK from applying the embedded stable option.
func (finishingOption) Experimental() {}

func (finishingOption) FinishEnabled() bool { return true }

// WithFinish enables experimental exact-attribute Finish support on supported
// synchronous instruments created by a MeterProvider.
//
// All synchronous instrument types expose the experimental Finisher interface.
// Finish is supported for Sum aggregation on Counter, UpDownCounter, and
// Histogram instruments, LastValue aggregation on Gauge instruments, and
// explicit bucket Histogram aggregation on all synchronous instruments.
// Finish is a no-op for other aggregations, including exponential Histograms.
//
// Combining this option with other experimental MeterProvider meter options
// (such as [WithBinding] or [WithMeterConfigurator]) is not yet supported.
func WithFinish() sdkmetric.Option {
	return finishingOption{}
}
