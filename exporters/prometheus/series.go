// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package prometheus

import (
	"errors"
	"slices"
	"strconv"

	"go.opentelemetry.io/otel/internal/global"
)

var errDuplicateSeries = errors.New("duplicate Prometheus series dropped")

// seriesTracker detects label sets that collide after translation to Prometheus.
// A nil tracker accepts all series.
type seriesTracker map[string]struct{}

func (s seriesTracker) accept(name string, keys, values []string) bool {
	if s == nil {
		return true
	}
	labels := make([]string, len(keys))
	var size int
	for i, key := range keys {
		label := strconv.AppendQuote(nil, key)
		label = strconv.AppendQuote(label, values[i])
		labels[i] = string(label)
		size += len(label)
	}
	slices.Sort(labels)
	buf := strconv.AppendQuote(make([]byte, 0, len(name)+2+size), name)
	for _, label := range labels {
		buf = append(buf, label...)
	}
	key := string(buf)
	if _, ok := s[key]; ok {
		global.Warn("dropping duplicate Prometheus series from overlapping metric streams", "metric", name)
		return false
	}
	s[key] = struct{}{}
	return true
}
