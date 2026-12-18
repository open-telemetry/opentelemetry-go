// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package prometheus

import (
	"slices"
	"strconv"

	"go.opentelemetry.io/otel/internal/global"
)

// seriesTracker detects label sets that collide after translation to Prometheus.
// A nil tracker accepts all series.
type seriesTracker map[string]struct{}

func (s seriesTracker) accept(name string, keys, values []string) bool {
	if s == nil {
		return true
	}
	labels := make([]string, len(keys))
	for i, key := range keys {
		label := strconv.AppendQuote(nil, key)
		label = strconv.AppendQuote(label, values[i])
		labels[i] = string(label)
	}
	slices.Sort(labels)
	key := string(strconv.AppendQuote(nil, name))
	for _, label := range labels {
		key += label
	}
	if _, ok := s[key]; ok {
		global.Warn("dropping duplicate Prometheus series from overlapping metric streams", "metric", name)
		return false
	}
	s[key] = struct{}{}
	return true
}
