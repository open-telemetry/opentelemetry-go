// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package profile

import (
	"math"
	"slices"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/profile/internal/attrnorm"
	"go.opentelemetry.io/otel/sdk/profile/profiledata"
)

const (
	// Default collection-boundary attribute limits matching sdk/trace and sdk/log.
	defaultAttributeCountLimit      = 128
	defaultAttributeValueDepthLimit = 64
)

// normalizeResourceProfiles enforces OpenTelemetry Profiles collection-boundary
// attribute invariants on rp without mutating producer-owned slices or structs.
//
// Top-level keys in Profile, Sample, Location, and Mapping attribute slices are
// deduplicated with last-value-wins semantics (preserving the winning Unit)
// before applying the 128-attribute count limit and 64-level nested map/slice
// depth limit. Scope.Attributes applies the same 64-level depth limit and
// nested map deduplication. Modified shared *Location and *Mapping pointers are
// cloned once per batch so pointer identity stays intact across samples.
func normalizeResourceProfiles(rp *profiledata.ResourceProfiles) {
	if rp == nil || len(rp.ScopeProfiles) == 0 {
		return
	}

	var locClones map[*profiledata.Location]*profiledata.Location
	var mapClones map[*profiledata.Mapping]*profiledata.Mapping

	normalizeMapping := func(m *profiledata.Mapping) (*profiledata.Mapping, bool) {
		if m == nil {
			return nil, false
		}
		if cloned, ok := mapClones[m]; ok {
			return cloned, cloned != m
		}
		attrs, _, changed := normalizeAttributes(m.Attributes)
		if !changed {
			if mapClones != nil {
				mapClones[m] = m
			}
			return m, false
		}
		if mapClones == nil {
			mapClones = make(map[*profiledata.Mapping]*profiledata.Mapping)
		}
		cp := *m
		cp.Attributes = attrs
		mapClones[m] = &cp
		return &cp, true
	}

	normalizeLocation := func(loc *profiledata.Location) (*profiledata.Location, bool) {
		if loc == nil {
			return nil, false
		}
		if cloned, ok := locClones[loc]; ok {
			return cloned, cloned != loc
		}
		newMap, mapChanged := normalizeMapping(loc.Mapping)
		attrs, _, attrsChanged := normalizeAttributes(loc.Attributes)
		if !mapChanged && !attrsChanged {
			if locClones != nil {
				locClones[loc] = loc
			}
			return loc, false
		}
		if locClones == nil {
			locClones = make(map[*profiledata.Location]*profiledata.Location)
		}
		cp := *loc
		cp.Mapping = newMap
		cp.Attributes = attrs
		locClones[loc] = &cp
		return &cp, true
	}

	for i := range rp.ScopeProfiles {
		sp := &rp.ScopeProfiles[i]
		if normSet, depthLimited, deduped := attrnorm.SetDedupLimitDepth(
			sp.Scope.Attributes,
			defaultAttributeValueDepthLimit,
		); depthLimited || deduped {
			sp.Scope.Attributes = normSet
		}

		var profilesCopy []profiledata.Profile
		for j := range sp.Profiles {
			p := &sp.Profiles[j]

			profAttrs, profDropped, profAttrsChanged := normalizeAttributes(p.Attributes)

			var samplesCopy []profiledata.Sample
			for k := range p.Samples {
				s := &p.Samples[k]
				sampAttrs, _, sampAttrsChanged := normalizeAttributes(s.Attributes)

				var stackCopy []*profiledata.Location
				for l, loc := range s.Stack {
					newLoc, locChanged := normalizeLocation(loc)
					if locChanged {
						if stackCopy == nil {
							stackCopy = slices.Clone(s.Stack)
						}
						stackCopy[l] = newLoc
					}
				}

				if sampAttrsChanged || stackCopy != nil {
					if samplesCopy == nil {
						samplesCopy = slices.Clone(p.Samples)
					}
					if sampAttrsChanged {
						samplesCopy[k].Attributes = sampAttrs
					}
					if stackCopy != nil {
						samplesCopy[k].Stack = stackCopy
					}
				}
			}

			if profAttrsChanged || profDropped > 0 || samplesCopy != nil {
				if profilesCopy == nil {
					profilesCopy = slices.Clone(sp.Profiles)
				}
				if profAttrsChanged {
					profilesCopy[j].Attributes = profAttrs
				}
				if profDropped > 0 {
					profilesCopy[j].DroppedAttributesCount = addUint32Saturating(
						profilesCopy[j].DroppedAttributesCount,
						profDropped,
					)
				}
				if samplesCopy != nil {
					profilesCopy[j].Samples = samplesCopy
				}
			}
		}
		if profilesCopy != nil {
			sp.Profiles = profilesCopy
		}
	}
}

func addUint32Saturating(a, b uint32) uint32 {
	if a > math.MaxUint32-b {
		return math.MaxUint32
	}
	return a + b
}

func normalizeAttributes(attrs []profiledata.Attribute) ([]profiledata.Attribute, uint32, bool) {
	n := len(attrs)
	if n == 0 {
		return attrs, 0, false
	}
	if n == 1 {
		v, depthLimited, deduped := attrnorm.ValueDedupLimitDepth(
			attrs[0].Value,
			defaultAttributeValueDepthLimit,
		)
		if !depthLimited && !deduped {
			return attrs, 0, false
		}
		return []profiledata.Attribute{{
			Key:   attrs[0].Key,
			Value: v,
			Unit:  attrs[0].Unit,
		}}, 0, true
	}

	// Fast path for small attribute slices (the common case for runtime
	// profiles) when all keys are unique and all values are already clean.
	if n <= 8 {
		needsCopy := false
		for i := range n {
			for j := range i {
				if attrs[j].Key == attrs[i].Key {
					needsCopy = true
					break
				}
			}
			if needsCopy {
				break
			}
			_, depthLimited, deduped := attrnorm.ValueDedupLimitDepth(
				attrs[i].Value,
				defaultAttributeValueDepthLimit,
			)
			if depthLimited || deduped {
				needsCopy = true
				break
			}
		}
		if !needsCopy {
			return attrs, 0, false
		}
	}

	// Deduplicate top-level keys (last-value-wins, preserving the winning
	// entry's Unit) before enforcing the count limit so duplicate overwrites do
	// not count toward Profile.DroppedAttributesCount.
	keyPos := make(map[attribute.Key]int, n)
	hasDup := false
	for _, a := range attrs {
		if _, exists := keyPos[a.Key]; exists {
			hasDup = true
			break
		}
		keyPos[a.Key] = len(keyPos)
	}

	if !hasDup && n <= defaultAttributeCountLimit {
		var out []profiledata.Attribute
		for i, a := range attrs {
			v, depthLimited, deduped := attrnorm.ValueDedupLimitDepth(
				a.Value,
				defaultAttributeValueDepthLimit,
			)
			if depthLimited || deduped {
				if out == nil {
					out = slices.Clone(attrs)
				}
				out[i].Value = v
			}
		}
		if out == nil {
			return attrs, 0, false
		}
		return out, 0, true
	}

	var dedup []profiledata.Attribute
	var dropped uint32
	if hasDup {
		clear(keyPos)
		dedup = make([]profiledata.Attribute, 0, min(n, defaultAttributeCountLimit))
		for _, a := range attrs {
			if pos, exists := keyPos[a.Key]; exists {
				dedup[pos] = a
				continue
			}
			keyPos[a.Key] = len(dedup)
			dedup = append(dedup, a)
		}
		if len(dedup) > defaultAttributeCountLimit {
			dropped = uint32(len(dedup) - defaultAttributeCountLimit) //nolint:gosec // Bounded by slice length.
			dedup = dedup[:defaultAttributeCountLimit]
		}
	} else {
		dropped = uint32(n - defaultAttributeCountLimit) //nolint:gosec // Bounded by slice length.
		dedup = slices.Clone(attrs[:defaultAttributeCountLimit])
	}

	for i := range dedup {
		v, depthLimited, deduped := attrnorm.ValueDedupLimitDepth(
			dedup[i].Value,
			defaultAttributeValueDepthLimit,
		)
		if depthLimited || deduped {
			dedup[i].Value = v
		}
	}
	return dedup, dropped, true
}
