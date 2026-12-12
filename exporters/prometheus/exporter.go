// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package prometheus

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/otlptranslator"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/prometheus/internal/counter"
	"go.opentelemetry.io/otel/exporters/prometheus/internal/observ"
	"go.opentelemetry.io/otel/internal/global"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
)

const (
	targetInfoDescription = "Target metadata"

	scopeLabelPrefix  = "otel_scope_"
	scopeNameLabel    = scopeLabelPrefix + "name"
	scopeVersionLabel = scopeLabelPrefix + "version"
	scopeSchemaLabel  = scopeLabelPrefix + "schema_url"
	// metrics from the prometehus bridge are ignored because this produces
	// errors. Users should directly register prometheus metrics with the
	// Registerer, rather than round-tripping them through the bridge and
	// exporter.
	bridgeScopeName = "go.opentelemetry.io/contrib/bridges/prometheus"

	// maxLinearScanAttrs is the maximum attribute.Set size for which sanitized
	// label collision detection uses a linear slice scan before falling back to
	// a key-to-index map.
	maxLinearScanAttrs = 64

	// replacementChar replaces invalid UTF-8 in label names and values.
	replacementChar = "\uFFFD"
)

var metricsPool = sync.Pool{
	New: func() any {
		return &metricdata.ResourceMetrics{}
	},
}

// Exporter is a Prometheus Exporter that embeds the OTel metric.Reader
// interface for easy instantiation with a MeterProvider.
type Exporter struct {
	metric.Reader
}

// MarshalLog returns logging data about the Exporter.
func (e *Exporter) MarshalLog() any {
	const t = "Prometheus exporter"

	if r, ok := e.Reader.(*metric.ManualReader); ok {
		under := r.MarshalLog()
		if data, ok := under.(struct {
			Type       string
			Registered bool
			Shutdown   bool
		}); ok {
			data.Type = t
			return data
		}
	}

	return struct{ Type string }{Type: t}
}

var _ metric.Reader = &Exporter{}

// keyVals is used to store resource attribute key value pairs.
type keyVals struct {
	keys []string
	vals []string

	// repairedKeys reports whether one of keys holds U+FFFD, in which case
	// repairing a data point attribute key can collide with it.
	repairedKeys bool
}

// labelNamer wraps otlptranslator.LabelNamer with an optional per-scrape cache
// of sanitized label names to avoid repeated allocations for recurring
// attribute keys within a single Collect call.
type labelNamer struct {
	otlptranslator.LabelNamer
	cache map[string]string
}

func (ln labelNamer) build(key string) (string, error) {
	if sanitized, ok := ln.cache[key]; ok {
		return sanitized, nil
	}
	sanitized, err := ln.Build(key)
	if err != nil {
		return "", err
	}
	sanitized = validUTF8(sanitized)
	if ln.cache != nil {
		ln.cache[key] = sanitized
	}
	return sanitized, nil
}

// validUTF8 returns s with any invalid UTF-8 replaced by U+FFFD.
//
// Prometheus label names and values must be valid UTF-8. The client_golang
// registry rejects a whole collection when one of them is not, so a single
// invalid string fails every scrape of the process.
func validUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	return strings.ToValidUTF8(s, replacementChar)
}

// mergeRepairedDups joins the values of the entries from startIdx onward that
// share a key with ";", keeping the first position of each key and dropping the
// duplicates.
//
// Replacing invalid UTF-8 can map distinct attribute keys onto a single label
// name, and duplicate label names invalidate the descriptor. This mirrors how
// the sanitizing paths merge keys that collide after sanitization: the values
// stay in the lexicographical order of the original keys.
func mergeRepairedDups(keys, vals []string, startIdx int) ([]string, []string) {
	var (
		dups   map[int][]string
		keyIdx map[string]int
	)
	if len(keys)-startIdx > maxLinearScanAttrs {
		keyIdx = make(map[string]int, len(keys)-startIdx)
	}
	out := startIdx
	for i := startIdx; i < len(keys); i++ {
		idx := -1
		if keyIdx != nil {
			if j, ok := keyIdx[keys[i]]; ok {
				idx = j
			}
		} else if relIdx := slices.Index(keys[startIdx:out], keys[i]); relIdx >= 0 {
			idx = startIdx + relIdx
		}
		if idx >= 0 {
			if dups == nil {
				dups = make(map[int][]string)
			}
			if existing, ok := dups[idx]; ok {
				dups[idx] = append(existing, vals[i])
			} else {
				dups[idx] = []string{vals[idx], vals[i]}
			}
			continue
		}
		if keyIdx != nil {
			keyIdx[keys[i]] = out
		}
		keys[out], vals[out] = keys[i], vals[i]
		out++
	}
	for idx, v := range dups {
		vals[idx] = strings.Join(v, ";")
	}
	return keys[:out], vals[:out]
}

// seriesDedup drops the data points of one collection whose exported labels
// collide with a point already exported under the same metric name.
//
// Replacing invalid UTF-8 can map distinct attribute sets, scope names or scope
// attributes onto a single series, and the client_golang registry rejects a
// whole collection that contains duplicate series. A collision can cross
// ScopeMetrics, so the state is kept for the whole collection rather than per
// metric. Only labels holding U+FFFD can take part in a collision, so the
// tracker stays dormant, and allocates nothing, while no label was repaired.
type seriesDedup struct {
	seen map[string]map[string]struct{}
}

// skip records a data point with these label names and values and returns the
// error to report when an earlier point of name already exported them.
func (d *seriesDedup) skip(name string, keys, vals []string) error {
	if !hasReplacementChar(keys) && !hasReplacementChar(vals) {
		return nil
	}
	id := seriesID(keys, vals)
	if _, ok := d.seen[name][id]; ok {
		err := fmt.Errorf("%w: %s", errDuplicateSeries, name)
		otel.Handle(err)
		return err
	}
	if d.seen == nil {
		d.seen = make(map[string]map[string]struct{}, 1)
	}
	if d.seen[name] == nil {
		d.seen[name] = make(map[string]struct{}, 2)
	}
	d.seen[name][id] = struct{}{}
	return nil
}

// seriesID encodes label names and values into a key that is equal exactly for
// the label sets Prometheus considers the same series.
//
// Pairs are ordered by name, because repairing a name can reorder the labels of
// a data point relative to another point holding the same labels, and each
// field is length prefixed, because a valid label value may hold any byte
// including the one that would otherwise separate the fields.
func seriesID(keys, vals []string) string {
	order := make([]int, len(keys))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		if c := strings.Compare(keys[a], keys[b]); c != 0 {
			return c
		}
		return strings.Compare(vals[a], vals[b])
	})

	n := 0
	for i, k := range keys {
		n += len(k) + len(vals[i]) + 2*binary.MaxVarintLen64
	}
	b := make([]byte, 0, n)
	for _, i := range order {
		b = binary.AppendUvarint(b, uint64(len(keys[i])))
		b = append(b, keys[i]...)
		b = binary.AppendUvarint(b, uint64(len(vals[i])))
		b = append(b, vals[i]...)
	}
	return string(b)
}

func hasReplacementChar(ss []string) bool {
	for _, s := range ss {
		if strings.Contains(s, replacementChar) {
			return true
		}
	}
	return false
}

// collector is used to implement prometheus.Collector.
type collector struct {
	reader metric.Reader

	disableScopeInfo         bool
	namespace                string
	resourceAttributesFilter attribute.Filter

	mu                sync.Mutex
	disableTargetInfo bool
	targetInfo        prometheus.Metric
	metricFamilies    map[string]*dto.MetricFamily

	resourceKeyValsOnce sync.Once
	resourceKeyVals     keyVals
	resourceKeyValsErr  error

	metricNamer otlptranslator.MetricNamer
	labelNamer  otlptranslator.LabelNamer
	unitNamer   otlptranslator.UnitNamer

	inst *observ.Instrumentation

	bridgeErrorOnce sync.Once
}

func (c *collector) newLabelNamer() labelNamer {
	var cache map[string]string
	if !c.labelNamer.UTF8Allowed {
		cache = make(map[string]string)
	}
	return labelNamer{
		LabelNamer: c.labelNamer,
		cache:      cache,
	}
}

// New returns a Prometheus Exporter.
func New(opts ...Option) (*Exporter, error) {
	cfg := newConfig(opts...)

	// this assumes that the default temporality selector will always return cumulative.
	// we only support cumulative temporality, so building our own reader enforces this.
	// TODO (#3244): Enable some way to configure the reader, but not change temporality.
	reader := metric.NewManualReader(cfg.readerOpts...)

	labelNamer := otlptranslator.LabelNamer{UTF8Allowed: !cfg.translationStrategy.ShouldEscape()}
	escapedNamespace := cfg.namespace
	if escapedNamespace != "" {
		var err error
		// If the namespace needs to be escaped, do that now when creating the new
		// Collector object. The escaping is not persisted in the Config itself.
		escapedNamespace, err = labelNamer.Build(escapedNamespace)
		if err != nil {
			return nil, err
		}
	}

	collector := &collector{
		reader:                   reader,
		disableTargetInfo:        cfg.disableTargetInfo,
		disableScopeInfo:         cfg.disableScopeInfo,
		metricFamilies:           make(map[string]*dto.MetricFamily),
		namespace:                escapedNamespace,
		resourceAttributesFilter: cfg.resourceAttributesFilter,
		metricNamer:              otlptranslator.NewMetricNamer(escapedNamespace, cfg.translationStrategy),
		unitNamer:                otlptranslator.UnitNamer{UTF8Allowed: !cfg.translationStrategy.ShouldEscape()},
		labelNamer:               labelNamer,
	}

	if err := cfg.registerer.Register(collector); err != nil {
		return nil, fmt.Errorf("cannot register the collector: %w", err)
	}

	e := &Exporter{
		Reader: reader,
	}

	var err error
	collector.inst, err = observ.NewInstrumentation(counter.NextExporterID())

	return e, err
}

// Describe implements prometheus.Collector.
func (*collector) Describe(chan<- *prometheus.Desc) {
	// The Opentelemetry SDK doesn't have information on which will exist when the collector
	// is registered. By returning nothing we are an "unchecked" collector in Prometheus,
	// and assume responsibility for consistency of the metrics produced.
	//
	// See https://pkg.go.dev/github.com/prometheus/client_golang@v1.13.0/prometheus#hdr-Custom_Collectors_and_constant_Metrics
}

// Collect implements prometheus.Collector.
//
// This method is safe to call concurrently.
func (c *collector) Collect(ch chan<- prometheus.Metric) {
	var err error
	// Blocked by this issue: Propagate context.Context through Gather and Collect (#1538)
	// https://github.com/prometheus/client_golang/issues/1538.
	ctx := context.TODO()

	if c.inst != nil {
		timer := c.inst.RecordOperationDuration(ctx)
		defer func() { timer.Stop(err) }()
	}

	metrics := metricsPool.Get().(*metricdata.ResourceMetrics)
	defer func() {
		*metrics = metricdata.ResourceMetrics{} // erase fields to allow GC to collect them.
		metricsPool.Put(metrics)
	}()

	err = c.reader.Collect(ctx, metrics)
	if err != nil {
		if errors.Is(err, metric.ErrReaderShutdown) {
			return
		}
		otel.Handle(err)
		if errors.Is(err, metric.ErrReaderNotRegistered) {
			return
		}
	}

	global.Debug("Prometheus exporter export", "Data", metrics)

	var (
		success   int64
		exportErr error
	)
	if c.inst != nil {
		op := c.inst.ExportMetrics(ctx, countDataPoints(metrics))
		defer func() {
			op.End(success, exportErr)
			err = errors.Join(err, exportErr)
		}()
	}

	// Initialize (once) targetInfo and disableTargetInfo.
	func() {
		c.mu.Lock()
		defer c.mu.Unlock()

		if c.targetInfo == nil && !c.disableTargetInfo {
			if metrics.Resource.Len() == 0 {
				c.disableTargetInfo = true
				return
			}
			targetInfo, e := c.createInfoMetric(
				otlptranslator.TargetInfoMetricName,
				targetInfoDescription,
				metrics.Resource,
			)
			if e != nil {
				// If the target info metric is invalid, disable sending it.
				// Join into err (for operation.duration) rather than exportErr because
				// target_info is not counted in countDataPoints and ScopeMetrics still export.
				c.disableTargetInfo = true
				otel.Handle(e)
				err = errors.Join(err, fmt.Errorf("failed to createInfoMetric: %w", e))
				return
			}

			c.targetInfo = targetInfo
		}
	}()

	if !c.disableTargetInfo {
		ch <- c.targetInfo
	}

	if c.resourceAttributesFilter != nil {
		c.resourceKeyValsOnce.Do(func() {
			c.resourceKeyVals, c.resourceKeyValsErr = c.createResourceAttributes(metrics.Resource)
		})
		if c.resourceKeyValsErr != nil {
			otel.Handle(c.resourceKeyValsErr)
			exportErr = errors.Join(
				exportErr,
				fmt.Errorf("failed to createResourceAttributes: %w", c.resourceKeyValsErr),
			)
			return
		}
	}

	ln := c.newLabelNamer()

	// Shared by every metric of this collection: repairing invalid UTF-8 can
	// collide series that belong to different ScopeMetrics.
	var dedup seriesDedup

	for j, scopeMetrics := range metrics.ScopeMetrics {
		if scopeMetrics.Scope.Name == bridgeScopeName {
			c.bridgeErrorOnce.Do(func() {
				otel.Handle(errBridgeNotSupported)
			})
			exportErr = errors.Join(exportErr, errBridgeNotSupported)
			continue
		}
		// resource attributes + (if enabled) scope fields
		n := len(c.resourceKeyVals.keys)
		if !c.disableScopeInfo {
			n += 3 + scopeMetrics.Scope.Attributes.Len()
		}
		kv := keyVals{
			keys: make([]string, 0, n),
			vals: make([]string, 0, n),
		}

		if !c.disableScopeInfo {
			kv.keys = append(kv.keys, scopeNameLabel, scopeVersionLabel, scopeSchemaLabel)
			kv.vals = append(
				kv.vals,
				validUTF8(scopeMetrics.Scope.Name),
				validUTF8(scopeMetrics.Scope.Version),
				validUTF8(scopeMetrics.Scope.SchemaURL),
			)

			var e error
			kv, e = appendScopeAttrs(kv, scopeMetrics.Scope.Attributes, ln)
			if e != nil {
				reportError(ch, nil, e)
				exportErr = errors.Join(
					exportErr,
					fmt.Errorf("failed to translate scope attributes for ScopeMetrics %d: %w", j, e),
				)
				continue
			}
		}

		kv.keys = append(kv.keys, c.resourceKeyVals.keys...)
		kv.vals = append(kv.vals, c.resourceKeyVals.vals...)

		// A repaired scope attribute key can land on the name of another
		// label appended here, and a repaired data point attribute key can
		// land on any of them. Only a name holding U+FFFD can collide with a
		// repaired one.
		if hasReplacementChar(kv.keys) {
			kv.repairedKeys = true
			kv.keys, kv.vals = mergeRepairedDups(kv.keys, kv.vals, 0)
		}

		for k, m := range scopeMetrics.Metrics {
			typ := c.metricType(m)
			if typ == nil {
				reportError(ch, nil, errInvalidMetricType)
				exportErr = errors.Join(exportErr, errInvalidMetricType)
				continue
			}
			name, e := c.getName(m)
			if e != nil {
				reportError(ch, nil, e)
				exportErr = errors.Join(
					exportErr,
					fmt.Errorf("failed to getAttrs for ScopeMetrics %d, Metrics %d: %w", j, k, e),
				)
				continue
			}

			drop, help := c.validateMetrics(name, m.Description, typ)
			if drop {
				reportError(ch, nil, errInvalidMetric)
				exportErr = errors.Join(exportErr, errInvalidMetric)
				continue
			}

			if help != "" {
				m.Description = help
			}

			var n int64
			switch v := m.Data.(type) {
			case metricdata.Histogram[int64]:
				n, e = addHistogramMetric(ch, v, m, name, kv, ln, &dedup)
			case metricdata.Histogram[float64]:
				n, e = addHistogramMetric(ch, v, m, name, kv, ln, &dedup)
			case metricdata.ExponentialHistogram[int64]:
				n, e = addExponentialHistogramMetric(ch, v, m, name, kv, ln, &dedup)
			case metricdata.ExponentialHistogram[float64]:
				n, e = addExponentialHistogramMetric(ch, v, m, name, kv, ln, &dedup)
			case metricdata.Sum[int64]:
				n, e = addSumMetric(ch, v, m, name, kv, ln, &dedup)
			case metricdata.Sum[float64]:
				n, e = addSumMetric(ch, v, m, name, kv, ln, &dedup)
			case metricdata.Gauge[int64]:
				n, e = addGaugeMetric(ch, v, m, name, kv, ln, &dedup)
			case metricdata.Gauge[float64]:
				n, e = addGaugeMetric(ch, v, m, name, kv, ln, &dedup)
			}
			success += n
			if e != nil {
				exportErr = errors.Join(exportErr, e)
			}
		}
	}
}

// countDataPoints counts the total number of data points in a ResourceMetrics.
// Its type switch must cover all [metricdata.Aggregation] types, including
// unsupported types like [metricdata.Summary] that [collector.metricType]
// rejects, so [observ.ExportOp.End] accounts for dropped data points as failed.
func countDataPoints(rm *metricdata.ResourceMetrics) int64 {
	if rm == nil {
		return 0
	}

	var total int64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			switch data := m.Data.(type) {
			case metricdata.Gauge[int64]:
				total += int64(len(data.DataPoints))
			case metricdata.Gauge[float64]:
				total += int64(len(data.DataPoints))
			case metricdata.Sum[int64]:
				total += int64(len(data.DataPoints))
			case metricdata.Sum[float64]:
				total += int64(len(data.DataPoints))
			case metricdata.Histogram[int64]:
				total += int64(len(data.DataPoints))
			case metricdata.Histogram[float64]:
				total += int64(len(data.DataPoints))
			case metricdata.ExponentialHistogram[int64]:
				total += int64(len(data.DataPoints))
			case metricdata.ExponentialHistogram[float64]:
				total += int64(len(data.DataPoints))
			case metricdata.Summary:
				total += int64(len(data.DataPoints))
			}
		}
	}
	return total
}

// downscaleExponentialBucket re-aggregates bucket counts when downscaling to a coarser resolution.
func downscaleExponentialBucket(bucket metricdata.ExponentialBucket, scaleDelta int32) metricdata.ExponentialBucket {
	if len(bucket.Counts) == 0 || scaleDelta < 1 {
		return metricdata.ExponentialBucket{
			Offset: bucket.Offset >> scaleDelta,
			Counts: append([]uint64(nil), bucket.Counts...), // copy slice
		}
	}

	// The new offset is scaled down
	newOffset := bucket.Offset >> scaleDelta

	// Pre-calculate the new bucket count to avoid growing slice
	// Each group of 2^scaleDelta buckets will merge into one bucket
	//nolint:gosec // Length is bounded by slice allocation
	lastBucketIdx := bucket.Offset + int32(len(bucket.Counts)) - 1
	lastNewIdx := lastBucketIdx >> scaleDelta
	newBucketCount := int(lastNewIdx - newOffset + 1)

	if newBucketCount <= 0 {
		return metricdata.ExponentialBucket{
			Offset: newOffset,
			Counts: []uint64{},
		}
	}

	newCounts := make([]uint64, newBucketCount)

	// Merge buckets according to the scale difference
	for i, count := range bucket.Counts {
		if count == 0 {
			continue
		}

		// Calculate which new bucket this count belongs to
		//nolint:gosec // Index is bounded by loop iteration
		originalIdx := bucket.Offset + int32(i)
		newIdx := originalIdx >> scaleDelta

		// Calculate the position in the new counts array
		position := newIdx - newOffset
		//nolint:gosec // Length is bounded by allocation
		if position >= 0 && position < int32(len(newCounts)) {
			newCounts[position] += count
		}
	}

	return metricdata.ExponentialBucket{
		Offset: newOffset,
		Counts: newCounts,
	}
}

func addExponentialHistogramMetric[N int64 | float64](
	ch chan<- prometheus.Metric,
	histogram metricdata.ExponentialHistogram[N],
	m metricdata.Metrics,
	name string,
	kv keyVals,
	labelNamer labelNamer,
	dedup *seriesDedup,
) (int64, error) {
	var (
		err      error
		success  int64
		lastDesc *prometheus.Desc
		lastKeys []string
	)
	for j, dp := range histogram.DataPoints {
		keys, values, e := getAttrsWithKV(dp.Attributes, kv, labelNamer)
		if e != nil {
			reportError(ch, nil, e)
			err = errors.Join(err, fmt.Errorf("failed to getAttrs for histogram.DataPoints %d: %w", j, e))
			continue
		}
		if e := dedup.skip(name, keys, values); e != nil {
			err = errors.Join(err, e)
			continue
		}

		var desc *prometheus.Desc
		desc, lastKeys = getOrReuseDesc(name, m.Description, keys, lastKeys, lastDesc)
		lastDesc = desc

		// Prometheus native histograms support scales in the range [-4, 8]
		scale := dp.Scale
		if scale < -4 {
			// Reject scales below -4 as they cannot be represented in Prometheus
			scaleErr := fmt.Errorf("%w: %d (min -4)", errEHScaleBelowMin, scale)
			reportError(
				ch,
				desc,
				scaleErr,
			)
			err = errors.Join(err, scaleErr)
			continue
		}

		// If scale > 8, we need to downscale the buckets to match the clamped scale
		positiveBucket := dp.PositiveBucket
		negativeBucket := dp.NegativeBucket
		if scale > 8 {
			scaleDelta := scale - 8
			positiveBucket = downscaleExponentialBucket(dp.PositiveBucket, scaleDelta)
			negativeBucket = downscaleExponentialBucket(dp.NegativeBucket, scaleDelta)
			scale = 8
		}

		// From spec: note that Prometheus Native Histograms buckets are indexed by upper boundary while Exponential Histograms are indexed by lower boundary, the result being that the Offset fields are different-by-one.
		positiveBuckets := make(map[int]int64, len(positiveBucket.Counts))
		for i, c := range positiveBucket.Counts {
			if c > math.MaxInt64 {
				e := fmt.Errorf("positive count %d is too large to be represented as int64", c)
				otel.Handle(e)
				err = errors.Join(err, e)
				continue
			}
			positiveBuckets[int(positiveBucket.Offset)+i+1] = int64(c) // nolint: gosec  // Size check above.
		}

		negativeBuckets := make(map[int]int64, len(negativeBucket.Counts))
		for i, c := range negativeBucket.Counts {
			if c > math.MaxInt64 {
				e := fmt.Errorf("negative count %d is too large to be represented as int64", c)
				otel.Handle(e)
				err = errors.Join(err, e)
				continue
			}
			negativeBuckets[int(negativeBucket.Offset)+i+1] = int64(c) // nolint: gosec  // Size check above.
		}

		m, e := prometheus.NewConstNativeHistogram(
			desc,
			dp.Count,
			float64(dp.Sum),
			positiveBuckets,
			negativeBuckets,
			dp.ZeroCount,
			scale,
			dp.ZeroThreshold,
			dp.StartTime,
			values...,
		)
		if e != nil {
			reportError(ch, desc, e)
			err = errors.Join(
				err,
				fmt.Errorf("failed to NewConstNativeHistogram for histogram.DataPoints %d: %w", j, e),
			)
			continue
		}
		m = addExemplars(m, dp.Exemplars, labelNamer)
		ch <- m

		success++
	}
	return success, err
}

func addHistogramMetric[N int64 | float64](
	ch chan<- prometheus.Metric,
	histogram metricdata.Histogram[N],
	m metricdata.Metrics,
	name string,
	kv keyVals,
	labelNamer labelNamer,
	dedup *seriesDedup,
) (int64, error) {
	var (
		err      error
		success  int64
		lastDesc *prometheus.Desc
		lastKeys []string
	)
	for j, dp := range histogram.DataPoints {
		keys, values, e := getAttrsWithKV(dp.Attributes, kv, labelNamer)
		if e != nil {
			reportError(ch, nil, e)
			err = errors.Join(err, fmt.Errorf("failed to getAttrs for histogram.DataPoints %d: %w", j, e))
			continue
		}
		if e := dedup.skip(name, keys, values); e != nil {
			err = errors.Join(err, e)
			continue
		}

		var desc *prometheus.Desc
		desc, lastKeys = getOrReuseDesc(name, m.Description, keys, lastKeys, lastDesc)
		lastDesc = desc
		buckets := make(map[float64]uint64, len(dp.Bounds))

		cumulativeCount := uint64(0)
		for i, bound := range dp.Bounds {
			cumulativeCount += dp.BucketCounts[i]
			buckets[bound] = cumulativeCount
		}
		var pm prometheus.Metric
		if !dp.StartTime.IsZero() {
			pm, e = prometheus.NewConstHistogramWithCreatedTimestamp(
				desc,
				dp.Count,
				float64(dp.Sum),
				buckets,
				dp.StartTime,
				values...,
			)
		} else {
			pm, e = prometheus.NewConstHistogram(desc, dp.Count, float64(dp.Sum), buckets, values...)
		}
		if e != nil {
			reportError(ch, desc, e)
			err = errors.Join(err, fmt.Errorf("failed to NewConstHistogram for histogram.DataPoints %d: %w", j, e))
			continue
		}
		pm = addExemplars(pm, dp.Exemplars, labelNamer)
		ch <- pm

		success++
	}
	return success, err
}

func addSumMetric[N int64 | float64](
	ch chan<- prometheus.Metric,
	sum metricdata.Sum[N],
	m metricdata.Metrics,
	name string,
	kv keyVals,
	labelNamer labelNamer,
	dedup *seriesDedup,
) (int64, error) {
	var (
		err     error
		success int64
	)

	valueType := prometheus.CounterValue
	if !sum.IsMonotonic {
		valueType = prometheus.GaugeValue
	}

	var (
		lastDesc *prometheus.Desc
		lastKeys []string
	)
	for i, dp := range sum.DataPoints {
		keys, values, e := getAttrsWithKV(dp.Attributes, kv, labelNamer)
		if e != nil {
			reportError(ch, nil, e)
			err = errors.Join(err, fmt.Errorf("failed to getAttrs for sum.DataPoints %d: %w", i, e))
			continue
		}
		if e := dedup.skip(name, keys, values); e != nil {
			err = errors.Join(err, e)
			continue
		}

		var desc *prometheus.Desc
		desc, lastKeys = getOrReuseDesc(name, m.Description, keys, lastKeys, lastDesc)
		lastDesc = desc

		var pm prometheus.Metric
		if valueType == prometheus.CounterValue && !dp.StartTime.IsZero() {
			pm, e = prometheus.NewConstMetricWithCreatedTimestamp(
				desc,
				valueType,
				float64(dp.Value),
				dp.StartTime,
				values...,
			)
		} else {
			pm, e = prometheus.NewConstMetric(desc, valueType, float64(dp.Value), values...)
		}
		if e != nil {
			reportError(ch, desc, e)
			err = errors.Join(err, fmt.Errorf("failed to NewConstMetric for sum.DataPoints %d: %w", i, e))
			continue
		}
		// GaugeValues don't support Exemplars at this time
		// https://github.com/prometheus/client_golang/blob/aef8aedb4b6e1fb8ac1c90790645169125594096/prometheus/metric.go#L199
		if valueType != prometheus.GaugeValue {
			pm = addExemplars(pm, dp.Exemplars, labelNamer)
		}
		ch <- pm

		success++
	}
	return success, err
}

func addGaugeMetric[N int64 | float64](
	ch chan<- prometheus.Metric,
	gauge metricdata.Gauge[N],
	m metricdata.Metrics,
	name string,
	kv keyVals,
	labelNamer labelNamer,
	dedup *seriesDedup,
) (int64, error) {
	var (
		err      error
		success  int64
		lastDesc *prometheus.Desc
		lastKeys []string
	)
	for i, dp := range gauge.DataPoints {
		keys, values, e := getAttrsWithKV(dp.Attributes, kv, labelNamer)
		if e != nil {
			reportError(ch, nil, e)
			err = errors.Join(err, fmt.Errorf("failed to getAttrs for gauge.DataPoints %d: %w", i, e))
			continue
		}
		if e := dedup.skip(name, keys, values); e != nil {
			err = errors.Join(err, e)
			continue
		}

		var desc *prometheus.Desc
		desc, lastKeys = getOrReuseDesc(name, m.Description, keys, lastKeys, lastDesc)
		lastDesc = desc
		m, e := prometheus.NewConstMetric(desc, prometheus.GaugeValue, float64(dp.Value), values...)
		if e != nil {
			reportError(ch, desc, e)
			err = errors.Join(err, fmt.Errorf("failed to NewConstMetric for gauge.DataPoints %d: %w", i, e))
			continue
		}
		ch <- m

		success++
	}
	return success, err
}

func getOrReuseDesc(
	name, description string,
	keys, lastKeys []string,
	lastDesc *prometheus.Desc,
) (*prometheus.Desc, []string) {
	if lastDesc != nil && slices.Equal(keys, lastKeys) {
		return lastDesc, lastKeys
	}
	return prometheus.NewDesc(name, description, keys, nil), keys
}

// getAttrs converts the attribute.Set to two lists of matching Prometheus-style
// keys and values.
func getAttrs(attrs attribute.Set, ln otlptranslator.LabelNamer) ([]string, []string, error) {
	return getAttrsWithKV(attrs, keyVals{}, labelNamer{LabelNamer: ln})
}

func getAttrsWithKV(attrs attribute.Set, kv keyVals, labelNamer labelNamer) ([]string, []string, error) {
	if attrs.Len() == 0 {
		return kv.keys, kv.vals, nil
	}
	n := attrs.Len() + len(kv.keys)
	keys := make([]string, 0, n)
	values := make([]string, 0, n)
	itr := attrs.Iter()

	var repaired bool
	if labelNamer.UTF8Allowed {
		// Do not perform sanitization if prometheus supports UTF-8.
		for itr.Next() {
			attr := itr.Attribute()
			key := string(attr.Key)
			if !utf8.ValidString(key) {
				key = strings.ToValidUTF8(key, replacementChar)
				repaired = true
			}
			keys = append(keys, key)
			values = append(values, validUTF8(attr.Value.String()))
		}
	} else {
		// It sanitizes invalid characters and handles duplicate keys
		// (due to sanitization) by concatenating the values in the
		// lexicographical order of the original keys following the spec.
		var (
			dups   map[int][]string
			keyIdx map[string]int
		)
		if attrs.Len() > maxLinearScanAttrs {
			keyIdx = make(map[string]int, attrs.Len())
		}
		for itr.Next() {
			attr := itr.Attribute()
			key, err := labelNamer.build(string(attr.Key))
			if err != nil {
				return nil, nil, err
			}
			val := validUTF8(attr.Value.String())
			idx := -1
			if keyIdx != nil {
				if i, ok := keyIdx[key]; ok {
					idx = i
				}
			} else {
				idx = slices.Index(keys, key)
			}
			if idx >= 0 {
				if dups == nil {
					dups = make(map[int][]string)
				}
				if existing, ok := dups[idx]; ok {
					dups[idx] = append(existing, val)
				} else {
					dups[idx] = []string{values[idx], val}
				}
				continue
			}
			if keyIdx != nil {
				keyIdx[key] = len(keys)
			}
			keys = append(keys, key)
			values = append(values, val)
		}
		for idx, vals := range dups {
			values[idx] = strings.Join(vals, ";")
		}
	}
	// The appended labels take part in the collision: a repaired key can hold
	// the name of one of them just as well as the name of another key of this
	// point.
	merge := repaired || (kv.repairedKeys && hasReplacementChar(keys))
	keys = append(keys, kv.keys...)
	values = append(values, kv.vals...)
	if merge {
		keys, values = mergeRepairedDups(keys, values, 0)
	}
	return keys, values, nil
}

func appendScopeAttrs(kv keyVals, attrs attribute.Set, labelNamer labelNamer) (keyVals, error) {
	if attrs.Len() == 0 {
		return kv, nil
	}
	itr := attrs.Iter()

	if labelNamer.UTF8Allowed {
		startIdx := len(kv.keys)
		var repaired bool
		for itr.Next() {
			attr := itr.Attribute()
			key := string(attr.Key)
			if !utf8.ValidString(key) {
				key = strings.ToValidUTF8(key, replacementChar)
				repaired = true
			}
			if isReservedScopeLabel(key) {
				continue
			}
			kv.keys = append(kv.keys, scopeLabelPrefix+key)
			kv.vals = append(kv.vals, validUTF8(attr.Value.String()))
		}
		if repaired {
			kv.keys, kv.vals = mergeRepairedDups(kv.keys, kv.vals, startIdx)
		}
		return kv, nil
	}

	startIdx := len(kv.keys)
	var (
		dups   map[int][]string
		keyIdx map[string]int
	)
	if attrs.Len() > maxLinearScanAttrs {
		keyIdx = make(map[string]int, attrs.Len())
	}
	for itr.Next() {
		attr := itr.Attribute()
		key, err := labelNamer.build(string(attr.Key))
		if err != nil {
			return kv, err
		}
		if isReservedScopeLabel(key) {
			continue
		}
		scopeKey := scopeLabelPrefix + key
		val := validUTF8(attr.Value.String())
		idx := -1
		if keyIdx != nil {
			if i, ok := keyIdx[scopeKey]; ok {
				idx = i
			}
		} else if relIdx := slices.Index(kv.keys[startIdx:], scopeKey); relIdx >= 0 {
			idx = startIdx + relIdx
		}
		if idx >= 0 {
			if dups == nil {
				dups = make(map[int][]string)
			}
			if existing, ok := dups[idx]; ok {
				dups[idx] = append(existing, val)
			} else {
				dups[idx] = []string{kv.vals[idx], val}
			}
			continue
		}
		if keyIdx != nil {
			keyIdx[scopeKey] = len(kv.keys)
		}
		kv.keys = append(kv.keys, scopeKey)
		kv.vals = append(kv.vals, val)
	}
	for idx, vals := range dups {
		kv.vals[idx] = strings.Join(vals, ";")
	}

	return kv, nil
}

func isReservedScopeLabel(key string) bool {
	switch key {
	case "name", "version", "schema_url":
		return true
	default:
		return false
	}
}

func (c *collector) createInfoMetric(name, description string, res *resource.Resource) (prometheus.Metric, error) {
	keys, values, err := getAttrs(*res.Set(), c.labelNamer)
	if err != nil {
		return nil, err
	}
	desc := prometheus.NewDesc(name, description, keys, nil)
	return prometheus.NewConstMetric(desc, prometheus.GaugeValue, float64(1), values...)
}

// getName returns the sanitized name, translated according to the selected
// TranslationStrategy and namespace option.
func (c *collector) getName(m metricdata.Metrics) (string, error) {
	translatorMetric := otlptranslator.Metric{
		Name: m.Name,
		Unit: m.Unit,
		Type: c.namingMetricType(m),
	}
	return c.metricNamer.Build(translatorMetric)
}

func (*collector) metricType(m metricdata.Metrics) *dto.MetricType {
	switch v := m.Data.(type) {
	case metricdata.ExponentialHistogram[int64], metricdata.ExponentialHistogram[float64]:
		return dto.MetricType_HISTOGRAM.Enum()
	case metricdata.Histogram[int64], metricdata.Histogram[float64]:
		return dto.MetricType_HISTOGRAM.Enum()
	case metricdata.Sum[float64]:
		if v.IsMonotonic {
			return dto.MetricType_COUNTER.Enum()
		}
		return dto.MetricType_GAUGE.Enum()
	case metricdata.Sum[int64]:
		if v.IsMonotonic {
			return dto.MetricType_COUNTER.Enum()
		}
		return dto.MetricType_GAUGE.Enum()
	case metricdata.Gauge[int64], metricdata.Gauge[float64]:
		return dto.MetricType_GAUGE.Enum()
	}
	return nil
}

// namingMetricType provides the metric type for naming purposes.
func (*collector) namingMetricType(m metricdata.Metrics) otlptranslator.MetricType {
	switch v := m.Data.(type) {
	case metricdata.ExponentialHistogram[int64], metricdata.ExponentialHistogram[float64]:
		return otlptranslator.MetricTypeHistogram
	case metricdata.Histogram[int64], metricdata.Histogram[float64]:
		return otlptranslator.MetricTypeHistogram
	case metricdata.Sum[float64]:
		if v.IsMonotonic {
			return otlptranslator.MetricTypeMonotonicCounter
		}
		return otlptranslator.MetricTypeNonMonotonicCounter
	case metricdata.Sum[int64]:
		if v.IsMonotonic {
			return otlptranslator.MetricTypeMonotonicCounter
		}
		return otlptranslator.MetricTypeNonMonotonicCounter
	case metricdata.Gauge[int64], metricdata.Gauge[float64]:
		return otlptranslator.MetricTypeGauge
	case metricdata.Summary:
		return otlptranslator.MetricTypeSummary
	}
	return otlptranslator.MetricTypeUnknown
}

func (c *collector) createResourceAttributes(res *resource.Resource) (keyVals, error) {
	resourceAttrs, _ := res.Set().Filter(c.resourceAttributesFilter)
	resourceKeys, resourceValues, err := getAttrs(resourceAttrs, c.labelNamer)
	if err != nil {
		return keyVals{}, err
	}

	return keyVals{keys: resourceKeys, vals: resourceValues}, nil
}

func (c *collector) validateMetrics(name, description string, metricType *dto.MetricType) (drop bool, help string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	emf, exist := c.metricFamilies[name]

	if !exist {
		c.metricFamilies[name] = &dto.MetricFamily{
			Name: new(name),
			Help: new(description),
			Type: metricType,
		}
		return false, ""
	}

	if emf.GetType() != *metricType {
		global.Error(
			errors.New("instrument type conflict"),
			"Using existing type definition.",
			"instrument", name,
			"existing", emf.GetType(),
			"dropped", *metricType,
		)
		return true, ""
	}
	if emf.GetHelp() != description {
		global.Info(
			"Instrument description conflict, using existing",
			"instrument", name,
			"existing", emf.GetHelp(),
			"dropped", description,
		)
		return false, emf.GetHelp()
	}

	return false, ""
}

func addExemplars[N int64 | float64](
	m prometheus.Metric,
	exemplars []metricdata.Exemplar[N],
	labelNamer labelNamer,
) prometheus.Metric {
	if len(exemplars) == 0 {
		return m
	}
	promExemplars := make([]prometheus.Exemplar, len(exemplars))
	for i, exemplar := range exemplars {
		labels, err := attributesToLabels(exemplar.FilteredAttributes, labelNamer)
		if err != nil {
			otel.Handle(err)
			return m
		}
		traceID := hex.EncodeToString(exemplar.TraceID)
		spanID := hex.EncodeToString(exemplar.SpanID)
		if exemplarLabelRunes(labels, traceID, spanID) > prometheus.ExemplarMaxRunes {
			// The filtered attributes alone, or combined with the trace and
			// span IDs, exceed the limit prometheus client-go enforces on
			// exemplar labels. Drop the filtered attributes so the trace and
			// span IDs, which are the most valuable part of an exemplar, are
			// not lost along with them.
			global.Warn(
				"dropping exemplar filtered attributes: combined exemplar labels exceed the limit",
				"limit", prometheus.ExemplarMaxRunes,
			)
			labels = make(prometheus.Labels, 2)
		}
		// Overwrite any existing trace ID or span ID attributes when present.
		if traceID != "" {
			labels[otlptranslator.ExemplarTraceIDKey] = traceID
		}
		if spanID != "" {
			labels[otlptranslator.ExemplarSpanIDKey] = spanID
		}
		promExemplars[i] = prometheus.Exemplar{
			Value:     float64(exemplar.Value),
			Timestamp: exemplar.Time,
			Labels:    labels,
		}
	}
	metricWithExemplar, err := prometheus.NewMetricWithExemplars(m, promExemplars...)
	if err != nil {
		// If there are errors creating the metric with exemplars, just warn
		// and return the metric without exemplars.
		otel.Handle(err)
		return m
	}
	return metricWithExemplar
}

// exemplarLabelRunes returns the total number of runes in labels plus the
// trace and span ID labels that would be added to it, mirroring the count
// prometheus client-go uses to enforce [prometheus.ExemplarMaxRunes].
func exemplarLabelRunes(labels prometheus.Labels, traceID, spanID string) int {
	var runes int
	if traceID != "" {
		runes += utf8.RuneCountInString(otlptranslator.ExemplarTraceIDKey) + utf8.RuneCountInString(traceID)
	}
	if spanID != "" {
		runes += utf8.RuneCountInString(otlptranslator.ExemplarSpanIDKey) + utf8.RuneCountInString(spanID)
	}
	for k, v := range labels {
		if (k == otlptranslator.ExemplarTraceIDKey && traceID != "") ||
			(k == otlptranslator.ExemplarSpanIDKey && spanID != "") {
			// Already counted above; addExemplars overwrites these keys so
			// counting them again would double-count a collision.
			continue
		}
		runes += utf8.RuneCountInString(k) + utf8.RuneCountInString(v)
	}
	return runes
}

func attributesToLabels(attrs []attribute.KeyValue, labelNamer labelNamer) (prometheus.Labels, error) {
	labels := make(map[string]string, len(attrs)+2)
	for _, attr := range attrs {
		name, err := labelNamer.build(string(attr.Key))
		if err != nil {
			return nil, err
		}
		labels[name] = validUTF8(attr.Value.String())
	}
	return labels, nil
}

func reportError(ch chan<- prometheus.Metric, desc *prometheus.Desc, err error) {
	if desc == nil {
		desc = prometheus.NewInvalidDesc(err)
	}
	ch <- prometheus.NewInvalidMetric(desc, err)
}
