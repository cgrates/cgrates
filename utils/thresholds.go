// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package utils

import (
	"maps"
	"strings"
	"time"
)

// ThresholdProfile represents the user configuration for the threshold
type ThresholdProfile struct {
	Tenant           string
	ID               string
	FilterIDs        []string
	MaxHits          int
	MinHits          int
	MinSleep         time.Duration
	Opts             map[string]any // options passed to the actions when the threshold is triggered
	Message          string         // message passed to the actions when the threshold is triggered
	Blocker          bool           // blocker flag to stop processing on filters matched
	Weights          DynamicWeights // Weight to sort the thresholds
	AttributeIDs     []string
	ActionProfileIDs []string
	Async            bool
	EeIDs            []string
}

// Clone clones *ThresholdProfile
func (tp *ThresholdProfile) Clone() *ThresholdProfile {
	if tp == nil {
		return nil
	}
	clone := &ThresholdProfile{
		Tenant:   tp.Tenant,
		ID:       tp.ID,
		MaxHits:  tp.MaxHits,
		MinHits:  tp.MinHits,
		MinSleep: tp.MinSleep,
		Message:  tp.Message,
		Blocker:  tp.Blocker,
		Async:    tp.Async,
	}
	if tp.FilterIDs != nil {
		clone.FilterIDs = make([]string, len(tp.FilterIDs))
		copy(clone.FilterIDs, tp.FilterIDs)
	}
	if tp.Opts != nil {
		clone.Opts = maps.Clone(tp.Opts)
	}
	if tp.ActionProfileIDs != nil {
		clone.ActionProfileIDs = make([]string, len(tp.ActionProfileIDs))
		copy(clone.ActionProfileIDs, tp.ActionProfileIDs)
	}
	if tp.Weights != nil {
		clone.Weights = tp.Weights.Clone()
	}
	if tp.EeIDs != nil {
		clone.EeIDs = make([]string, len(tp.EeIDs))
		copy(clone.EeIDs, tp.EeIDs)
	}
	if tp.AttributeIDs != nil {
		clone.AttributeIDs = make([]string, len(tp.AttributeIDs))
		copy(clone.AttributeIDs, tp.AttributeIDs)
	}
	return clone
}

// TenantID returns the concatenated key between tenant and ID
func (tp *ThresholdProfile) TenantID() string {
	return ConcatenatedKey(tp.Tenant, tp.ID)
}

func (tp *ThresholdProfile) Set(path []string, val any, _ bool) error {
	if len(path) == 0 {
		return ErrWrongPath
	}
	if len(path) != 1 {
		if path[0] != Opts {
			return ErrWrongPath
		}
		if tp.Opts == nil {
			tp.Opts = make(map[string]any)
		}
		return MapStorage(tp.Opts).Set(path[1:], val)
	}
	var err error
	switch path[0] {
	default:
		if strings.HasPrefix(path[0], Opts) &&
			path[0][4] == '[' && path[0][len(path[0])-1] == ']' {
			if tp.Opts == nil {
				tp.Opts = make(map[string]any)
			}
			tp.Opts[path[0][5:len(path[0])-1]] = val
			return nil
		}
		return ErrWrongPath
	case Tenant:
		tp.Tenant = IfaceAsString(val)
	case ID:
		tp.ID = IfaceAsString(val)
	case FilterIDs:
		var valA []string
		valA, err = IfaceAsStringSlice(val)
		tp.FilterIDs = append(tp.FilterIDs, valA...)
	case MaxHits:
		if val != "" {
			tp.MaxHits, err = IfaceAsInt(val)
		}
	case MinHits:
		if val != "" {
			tp.MinHits, err = IfaceAsInt(val)
		}
	case MinSleep:
		tp.MinSleep, err = IfaceAsDuration(val)
	case Opts:
		tp.Opts, err = NewMapFromCSV(IfaceAsString(val))
	case Message:
		tp.Message = IfaceAsString(val)
	case Blocker:
		tp.Blocker, err = IfaceAsBool(val)
	case Weights:
		if val != "" {
			tp.Weights, err = NewDynamicWeightsFromString(IfaceAsString(val), InfieldSep, ANDSep)
		}
	case AttributeIDs:
		var valA []string
		valA, err = IfaceAsStringSlice(val)
		tp.AttributeIDs = append(tp.AttributeIDs, valA...)
	case ActionProfileIDs:
		var valA []string
		valA, err = IfaceAsStringSlice(val)
		tp.ActionProfileIDs = append(tp.ActionProfileIDs, valA...)
	case Async:
		tp.Async, err = IfaceAsBool(val)
	case EeIDs:
		var valA []string
		valA, err = IfaceAsStringSlice(val)
		tp.EeIDs = append(tp.EeIDs, valA...)
	}
	return err
}

func (tp *ThresholdProfile) Merge(v2 any) {
	vi := v2.(*ThresholdProfile)
	if len(vi.Tenant) != 0 {
		tp.Tenant = vi.Tenant
	}
	if len(vi.ID) != 0 {
		tp.ID = vi.ID
	}
	tp.FilterIDs = append(tp.FilterIDs, vi.FilterIDs...)
	tp.ActionProfileIDs = append(tp.ActionProfileIDs, vi.ActionProfileIDs...)
	tp.EeIDs = append(tp.EeIDs, vi.EeIDs...)
	tp.AttributeIDs = append(tp.AttributeIDs, vi.AttributeIDs...)
	if vi.Blocker {
		tp.Blocker = vi.Blocker
	}
	if vi.Async {
		tp.Async = vi.Async
	}
	tp.Weights = append(tp.Weights, vi.Weights...)
	if vi.MaxHits != 0 {
		tp.MaxHits = vi.MaxHits
	}
	if vi.MinHits != 0 {
		tp.MinHits = vi.MinHits
	}
	if vi.MinSleep != 0 {
		tp.MinSleep = vi.MinSleep
	}
	if len(vi.Opts) != 0 {
		if tp.Opts == nil {
			tp.Opts = make(map[string]any, len(vi.Opts))
		}
		maps.Copy(tp.Opts, vi.Opts)
	}
	if len(vi.Message) != 0 {
		tp.Message = vi.Message
	}
}

func (tp *ThresholdProfile) String() string { return ToJSON(tp) }
func (tp *ThresholdProfile) FieldAsString(fldPath []string) (string, error) {
	val, err := tp.FieldAsInterface(fldPath)
	if err != nil {
		return "", err
	}
	return IfaceAsString(val), nil
}
func (tp *ThresholdProfile) FieldAsInterface(fldPath []string) (any, error) {
	if len(fldPath) == 0 {
		return nil, ErrNotFound
	}
	if len(fldPath) != 1 {
		if fldPath[0] != Opts {
			return nil, ErrNotFound
		}
		return MapStorage(tp.Opts).FieldAsInterface(fldPath[1:])
	}
	switch fldPath[0] {
	default:
		fld, idx := GetPathIndex(fldPath[0])
		if idx != nil {
			switch fld {
			case ActionProfileIDs:
				if *idx < len(tp.ActionProfileIDs) {
					return tp.ActionProfileIDs[*idx], nil
				}
			case EeIDs:
				if *idx < len(tp.EeIDs) {
					return tp.EeIDs[*idx], nil
				}
			case FilterIDs:
				if *idx < len(tp.FilterIDs) {
					return tp.FilterIDs[*idx], nil
				}
			}
		}
		return nil, ErrNotFound
	case Tenant:
		return tp.Tenant, nil
	case ID:
		return tp.ID, nil
	case FilterIDs:
		return tp.FilterIDs, nil
	case MaxHits:
		return tp.MaxHits, nil
	case MinHits:
		return tp.MinHits, nil
	case MinSleep:
		return tp.MinSleep, nil
	case Opts:
		return tp.Opts, nil
	case Message:
		return tp.Message, nil
	case Blocker:
		return tp.Blocker, nil
	case Weights:
		return tp.Weights, nil
	case AttributeIDs:
		return tp.AttributeIDs, nil
	case ActionProfileIDs:
		return tp.ActionProfileIDs, nil
	case Async:
		return tp.Async, nil
	case EeIDs:
		return tp.EeIDs, nil
	}
}

// AsMapStringInterface converts ThresholdProfile struct to map[string]any
func (tp *ThresholdProfile) AsMapStringInterface() map[string]any {
	if tp == nil {
		return nil
	}
	return map[string]any{
		Tenant:           tp.Tenant,
		ID:               tp.ID,
		FilterIDs:        tp.FilterIDs,
		MaxHits:          tp.MaxHits,
		MinHits:          tp.MinHits,
		MinSleep:         tp.MinSleep,
		Opts:             tp.Opts,
		Message:          tp.Message,
		Blocker:          tp.Blocker,
		Weights:          tp.Weights,
		AttributeIDs:     tp.AttributeIDs,
		ActionProfileIDs: tp.ActionProfileIDs,
		Async:            tp.Async,
		EeIDs:            tp.EeIDs,
	}
}

// ThresholdProfileWithAPIOpts is used in replicatorV1 for dispatcher
type ThresholdProfileWithAPIOpts struct {
	*ThresholdProfile
	APIOpts map[string]any
}

// MapStringInterfaceToThresholdProfile converts map[string]any to ThresholdProfile struct
func MapStringInterfaceToThresholdProfile(m map[string]any) (*ThresholdProfile, error) {
	tp := &ThresholdProfile{}
	if v, ok := m[Tenant].(string); ok {
		tp.Tenant = v
	}
	if v, ok := m[ID].(string); ok {
		tp.ID = v
	}
	tp.FilterIDs = InterfaceToStringSlice(m[FilterIDs])
	if v, ok := m[MaxHits].(float64); ok {
		tp.MaxHits = int(v)
	}
	if v, ok := m[MinHits].(float64); ok {
		tp.MinHits = int(v)
	}
	if v, ok := m[MinSleep].(string); ok {
		dur, err := time.ParseDuration(v)
		if err != nil {
			return nil, err
		}
		tp.MinSleep = dur
	} else if v, ok := m[MinSleep].(float64); ok { // for -1 cases
		tp.MinSleep = time.Duration(v)
	}
	if v, ok := m[Opts].(map[string]any); ok {
		tp.Opts = v
	}
	if v, ok := m[Message].(string); ok {
		tp.Message = v
	}
	if v, ok := m[Blocker].(bool); ok {
		tp.Blocker = v
	}
	tp.Weights = InterfaceToDynamicWeights(m[Weights])
	tp.ActionProfileIDs = InterfaceToStringSlice(m[ActionProfileIDs])
	if v, ok := m[Async].(bool); ok {
		tp.Async = v
	}
	tp.EeIDs = InterfaceToStringSlice(m[EeIDs])
	tp.AttributeIDs = InterfaceToStringSlice(m[AttributeIDs])
	return tp, nil
}

// Threshold is the unit matched by filters
type Threshold struct {
	Tenant string
	ID     string
	Hits   int       // number of hits for this threshold
	Snooze time.Time // prevent threshold to run too early
}

// Clone clones *Threshold
func (t *Threshold) Clone() *Threshold {
	if t == nil {
		return nil
	}
	clone := &Threshold{
		Tenant: t.Tenant,
		ID:     t.ID,
		Hits:   t.Hits,
		Snooze: t.Snooze,
	}
	return clone
}

// TenantID returns the concatenated key between tenant and ID
func (t *Threshold) TenantID() string {
	return ConcatenatedKey(t.Tenant, t.ID)
}

// AsMapStringInterface converts Threshold struct to map[string]any
func (t *Threshold) AsMapStringInterface() map[string]any {
	if t == nil {
		return nil
	}
	return map[string]any{
		Tenant: t.Tenant,
		ID:     t.ID,
		Hits:   t.Hits,
		Snooze: t.Snooze,
	}
}

// ThresholdWithAPIOpts is used in replicatorV1 for dispatcher
type ThresholdWithAPIOpts struct {
	*Threshold
	APIOpts map[string]any
}

// MapStringInterfaceToThreshold converts map[string]any to Threshold struct
func MapStringInterfaceToThreshold(m map[string]any) (*Threshold, error) {
	th := &Threshold{}
	if v, ok := m[Tenant].(string); ok {
		th.Tenant = v
	}
	if v, ok := m[ID].(string); ok {
		th.ID = v
	}
	if v, ok := m[Hits].(float64); ok {
		th.Hits = int(v)
	}
	if v, ok := m[Snooze].(string); ok {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			th.Snooze = t
		}
	}
	return th, nil
}

// ThresholdLockKey returns the ID used to lock a threshold with guardian.
func ThresholdLockKey(tnt, id string) string {
	return ConcatenatedKey(CacheThresholds, tnt, id)
}
