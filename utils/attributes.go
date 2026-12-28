// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package utils

import (
	"fmt"
	"strings"
)

// AttributeProfile defines the configuration of attributes for processing.
type AttributeProfile struct {
	Tenant     string
	ID         string
	FilterIDs  []string
	Weights    DynamicWeights
	Blockers   DynamicBlockers // Blockers flag to stop processing on multiple runs
	Attributes []*Attribute
}

// Clone method for AttributeProfile struct
func (ap *AttributeProfile) Clone() *AttributeProfile {
	if ap == nil {
		return nil
	}
	clone := &AttributeProfile{
		Tenant: ap.Tenant,
		ID:     ap.ID,
	}
	if ap.FilterIDs != nil {
		clone.FilterIDs = make([]string, len(ap.FilterIDs))
		copy(clone.FilterIDs, ap.FilterIDs)
	}
	if ap.Attributes != nil {
		clone.Attributes = make([]*Attribute, len(ap.Attributes))
		for i, attr := range ap.Attributes {
			clone.Attributes[i] = attr.Clone()
		}
	}
	if ap.Weights != nil {
		clone.Weights = ap.Weights.Clone()
	}
	if ap.Blockers != nil {
		clone.Blockers = ap.Blockers.Clone()
	}
	return clone
}

// AttributeProfileWithAPIOpts wraps AttributeProfile with APIOpts.
type AttributeProfileWithAPIOpts struct {
	*AttributeProfile
	APIOpts map[string]any
}

// NewAttributeFromInline parses an inline rule into a compiled AttributeProfile.
func NewAttributeFromInline(tenant, inlnRule string) (attr *AttributeProfile, err error) {
	attr = &AttributeProfile{
		Tenant: tenant,
		ID:     inlnRule,
	}
	for _, rule := range strings.Split(inlnRule, InfieldSep) {
		ruleSplt := SplitPath(rule, InInFieldSep[0], 3)
		if len(ruleSplt) < 3 {
			return nil, fmt.Errorf("inline parse error for string: <%s>", rule)
		}
		var vals RSRParsers
		if vals, err = NewRSRParsers(ruleSplt[2], ANDSep); err != nil {
			return nil, err
		}
		if len(ruleSplt[1]) == 0 {
			err = fmt.Errorf("empty path in inline AttributeProfile <%s>", inlnRule)
			return
		}
		attr.Attributes = append(attr.Attributes, &Attribute{
			Path:  ruleSplt[1],
			Type:  ruleSplt[0],
			Value: vals,
		})
	}
	return
}

// compileSubstitutes processes all attribute value substitutes for the profile.
func (ap *AttributeProfile) compileSubstitutes() (err error) {
	for _, attr := range ap.Attributes {
		if err = attr.Value.Compile(); err != nil {
			return
		}
	}
	return
}

// Compile is a wrapper for convenience setting up the AttributeProfile.
func (ap *AttributeProfile) Compile() error {
	return ap.compileSubstitutes()
}

// TenantID returns the concatenated tenant and ID.
func (ap *AttributeProfile) TenantID() string {
	return ConcatenatedKey(ap.Tenant, ap.ID)
}

// TenantIDInline returns the ID for inline processing, keeping meta prefixes
// intact.
func (ap *AttributeProfile) TenantIDInline() string {
	if strings.HasPrefix(ap.ID, Meta) {
		return ap.ID
	}
	return ap.TenantID()
}

// Set implements the profile interface, setting values in AttributeProfile
// based on path.
func (ap *AttributeProfile) Set(path []string, val any, newBranch bool) (err error) {
	switch len(path) {
	case 1:
		switch path[0] {
		case Tenant:
			ap.Tenant = IfaceAsString(val)
		case ID:
			ap.ID = IfaceAsString(val)
		case FilterIDs:
			var valA []string
			valA, err = IfaceAsStringSlice(val)
			ap.FilterIDs = append(ap.FilterIDs, valA...)
		case Blockers:
			if val != EmptyString {
				ap.Blockers, err = NewDynamicBlockersFromString(IfaceAsString(val), InfieldSep, ANDSep)
			}
		case Weights:
			if val != EmptyString {
				ap.Weights, err = NewDynamicWeightsFromString(IfaceAsString(val), InfieldSep, ANDSep)
			}
		default:
			return ErrWrongPath
		}
	case 2:
		if path[0] != Attributes {
			return ErrWrongPath
		}
		if len(ap.Attributes) == 0 || newBranch {
			ap.Attributes = append(ap.Attributes, new(Attribute))
		}
		switch path[1] {
		case FilterIDs:
			var valA []string
			valA, err = IfaceAsStringSlice(val)
			ap.Attributes[len(ap.Attributes)-1].FilterIDs = append(ap.Attributes[len(ap.Attributes)-1].FilterIDs, valA...)
		case Blockers:
			if val != EmptyString {
				ap.Attributes[len(ap.Attributes)-1].Blockers, err = NewDynamicBlockersFromString(IfaceAsString(val), InfieldSep, ANDSep)
			}
		case Path:
			ap.Attributes[len(ap.Attributes)-1].Path = IfaceAsString(val)
		case Type:
			ap.Attributes[len(ap.Attributes)-1].Type = IfaceAsString(val)
		case Value:
			ap.Attributes[len(ap.Attributes)-1].Value, err = NewRSRParsers(IfaceAsString(val), RSRSep)
		default:
			return ErrWrongPath
		}
	default:
		return ErrWrongPath
	}
	return
}

// Merge implements the profile interface, merging values from another AttributeProfile.
func (ap *AttributeProfile) Merge(v2 any) {
	vi := v2.(*AttributeProfile)
	if len(vi.Tenant) != 0 {
		ap.Tenant = vi.Tenant
	}
	if len(vi.ID) != 0 {
		ap.ID = vi.ID
	}
	ap.FilterIDs = append(ap.FilterIDs, vi.FilterIDs...)
	for _, attr := range vi.Attributes {
		if attr.Type != EmptyString {
			ap.Attributes = append(ap.Attributes, attr)
		}
	}
	if vi.Blockers != nil {
		ap.Blockers = append(ap.Blockers, vi.Blockers...)
	}
	if vi.Weights != nil {
		ap.Weights = append(ap.Weights, vi.Weights...)
	}
}

// String implements the DataProvider interface, returning the AttributeProfile in JSON format.
func (ap *AttributeProfile) String() string { return ToJSON(ap) }

// FieldAsString implements the DataProvider interface, retrieving field value as string.
func (ap *AttributeProfile) FieldAsString(fldPath []string) (_ string, err error) {
	var val any
	if val, err = ap.FieldAsInterface(fldPath); err != nil {
		return
	}
	return IfaceAsString(val), nil
}

// FieldAsInterface implements the DataProvider interface, retrieving field value as interface.
func (ap *AttributeProfile) FieldAsInterface(fldPath []string) (_ any, err error) {
	if len(fldPath) == 1 {
		switch fldPath[0] {
		default:
			fld, idx := GetPathIndex(fldPath[0])
			if idx != nil {
				switch fld {
				case Attributes:
					if *idx < len(ap.Attributes) {
						return ap.Attributes[*idx], nil
					}
				case FilterIDs:
					if *idx < len(ap.FilterIDs) {
						return ap.FilterIDs[*idx], nil
					}
				}
			}
			return nil, ErrNotFound
		case Tenant:
			return ap.Tenant, nil
		case ID:
			return ap.ID, nil
		case FilterIDs:
			return ap.FilterIDs, nil
		case Blockers:
			return ap.Blockers, nil
		case Weights:
			return ap.Weights, nil
		case Attributes:
			return ap.Attributes, nil
		}
	}
	if len(fldPath) == 0 {
		return nil, ErrNotFound
	}
	fld, idx := GetPathIndex(fldPath[0])
	if fld != Attributes || idx == nil {
		return nil, ErrNotFound
	}
	if *idx >= len(ap.Attributes) {
		return nil, ErrNotFound
	}
	return ap.Attributes[*idx].FieldAsInterface(fldPath[1:])
}

// Attribute defines a single attribute.
type Attribute struct {
	FilterIDs []string
	Blockers  DynamicBlockers // Blockers flag to stop processing on multiple attributes from a profile
	Path      string
	Type      string
	Value     RSRParsers
}

// Clone method for Attribute
func (a *Attribute) Clone() *Attribute {
	if a == nil {
		return nil
	}
	clone := &Attribute{
		Path: a.Path,
		Type: a.Type,
	}
	if a.FilterIDs != nil {
		clone.FilterIDs = make([]string, len(a.FilterIDs))
		copy(clone.FilterIDs, a.FilterIDs)
	}
	if a.Value != nil {
		clone.Value = make(RSRParsers, len(a.Value))
		copy(clone.Value, a.Value.Clone())
	}
	if a.Blockers != nil {
		clone.Blockers = a.Blockers.Clone()
	}
	return clone
}

// String returns the Attribute in JSON format.
func (a *Attribute) String() string { return ToJSON(a) }

// FieldAsString retrieves field value as string from Attribute.
func (a *Attribute) FieldAsString(fldPath []string) (_ string, err error) {
	var val any
	if val, err = a.FieldAsInterface(fldPath); err != nil {
		return
	}
	return IfaceAsString(val), nil
}

// FieldAsInterface retrieves field value as interface from Attribute.
func (a *Attribute) FieldAsInterface(fldPath []string) (_ any, err error) {
	if len(fldPath) != 1 {
		return nil, ErrNotFound
	}
	switch fldPath[0] {
	default:
		fld, idx := GetPathIndex(fldPath[0])
		if idx != nil &&
			fld == FilterIDs &&
			*idx < len(a.FilterIDs) {
			return a.FilterIDs[*idx], nil
		}
		return nil, ErrNotFound
	case FilterIDs:
		return a.FilterIDs, nil
	case Blockers:
		return a.Blockers, nil
	case Path:
		return a.Path, nil
	case Type:
		return a.Type, nil
	case Value:
		return a.Value.GetRule(), nil
	}
}

// APIAttributeProfile represents the external representation used by APIs.
type APIAttributeProfile struct {
	Tenant    string
	ID        string
	FilterIDs []string
	Blockers  DynamicBlockers
	//Blocker    bool // blocker flag to stop processing on multiple runs
	Weights    DynamicWeights
	Attributes []*ExternalAttribute
}

// ExternalAttribute represents the API-facing attribute structure.
type ExternalAttribute struct {
	FilterIDs []string
	Blockers  DynamicBlockers
	Path      string
	Type      string
	Value     any // a string, or an array of strings for *list
}

func (a *ExternalAttribute) valueParsers() (RSRParsers, error) {
	if a.Value == nil || a.Value == "" {
		return nil, NewErrMandatoryIeMissing("Value")
	}
	if a.Type != MetaList {
		value, ok := a.Value.(string)
		if !ok {
			return nil, fmt.Errorf("expected a string for attribute Value, got %T", a.Value)
		}
		return NewRSRParsers(value, InfieldSep)
	}

	var rules []string
	switch value := a.Value.(type) {
	case []string:
		rules = value
	case []any: // JSON-RPC requests decode Value as []any.
		rules = make([]string, len(value))
		for i, item := range value {
			rule, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("expected a string for %s Value[%d], got %T", MetaList, i, item)
			}
			rules[i] = rule
		}
	default:
		return nil, fmt.Errorf("expected an array of strings for %s Value, got %T", MetaList, a.Value)
	}
	// Each element is one rule, even when it contains the RSR separator.
	return NewRSRParsersFromSlice(rules)
}

// APIAttributeProfileWithAPIOpts wraps APIAttributeProfile with APIOpts.
type APIAttributeProfileWithAPIOpts struct {
	*APIAttributeProfile
	APIOpts map[string]any
}

// NewAPIAttributeProfile creates an external representation from an AttributeProfile.
func NewAPIAttributeProfile(attr *AttributeProfile) (ext *APIAttributeProfile) {
	ext = &APIAttributeProfile{
		Tenant:     attr.Tenant,
		ID:         attr.ID,
		FilterIDs:  attr.FilterIDs,
		Attributes: make([]*ExternalAttribute, len(attr.Attributes)),
		Weights:    attr.Weights,
		Blockers:   attr.Blockers,
	}
	for i, at := range attr.Attributes {
		var value any
		if at.Type == MetaList {
			value = at.Value.AsStringSlice()
		} else {
			value = at.Value.GetRule()
		}
		ext.Attributes[i] = &ExternalAttribute{
			FilterIDs: at.FilterIDs,
			Blockers:  at.Blockers,
			Path:      at.Path,
			Type:      at.Type,
			Value:     value,
		}
	}
	return
}

// AsAttributeProfile converts the external attribute format to the actual AttributeProfile.
func (ext *APIAttributeProfile) AsAttributeProfile() (attr *AttributeProfile, err error) {
	attr = new(AttributeProfile)
	if len(ext.Attributes) == 0 {
		return nil, NewErrMandatoryIeMissing("Attributes")
	}
	attr.Attributes = make([]*Attribute, len(ext.Attributes))
	for i, extAttr := range ext.Attributes {
		if extAttr.Path == EmptyString {
			return nil, NewErrMandatoryIeMissing("Path")
		}
		attr.Attributes[i] = new(Attribute)
		if attr.Attributes[i].Value, err = extAttr.valueParsers(); err != nil {
			return nil, err
		}
		attr.Attributes[i].Blockers = extAttr.Blockers
		attr.Attributes[i].Type = extAttr.Type
		attr.Attributes[i].FilterIDs = extAttr.FilterIDs
		attr.Attributes[i].Path = extAttr.Path
	}
	attr.Tenant = ext.Tenant
	attr.ID = ext.ID
	attr.FilterIDs = ext.FilterIDs
	attr.Blockers = ext.Blockers
	attr.Weights = ext.Weights
	return
}

// AsMapStringInterface converts AttributeProfile struct to map[string]any
func (ap *AttributeProfile) AsMapStringInterface() map[string]any {
	if ap == nil {
		return nil
	}
	return map[string]any{
		Tenant:     ap.Tenant,
		ID:         ap.ID,
		FilterIDs:  ap.FilterIDs,
		Weights:    ap.Weights,
		Blockers:   ap.Blockers,
		Attributes: ap.Attributes,
	}
}

// MapStringInterfaceToAttributeProfile converts map[string]any to AttributeProfile struct
func MapStringInterfaceToAttributeProfile(m map[string]any) (ap *AttributeProfile, err error) {
	ap = &AttributeProfile{}
	if v, ok := m[Tenant].(string); ok {
		ap.Tenant = v
	}
	if v, ok := m[ID].(string); ok {
		ap.ID = v
	}
	ap.FilterIDs = InterfaceToStringSlice(m[FilterIDs])
	ap.Weights = InterfaceToDynamicWeights(m[Weights])
	ap.Blockers = InterfaceToDynamicBlockers(m[Blockers])
	ap.Attributes = InterfaceToAttributes(m[Attributes])
	return
}

// InterfaceToAttributes converts interface{} to []*Attribute
func InterfaceToAttributes(v any) []*Attribute {
	if v == nil {
		return nil
	}
	attrs, ok := v.([]any)
	if !ok {
		return nil
	}
	attributes := make([]*Attribute, 0, len(attrs))
	for _, attrIface := range attrs {
		attrMap, ok := attrIface.(map[string]any)
		if !ok {
			continue
		}
		attr := &Attribute{}
		attr.FilterIDs = InterfaceToStringSlice(attrMap[FilterIDs])
		attr.Blockers = InterfaceToDynamicBlockers(attrMap[Blockers])
		if path, ok := attrMap[Path].(string); ok {
			attr.Path = path
		}
		if typ, ok := attrMap[Type].(string); ok {
			attr.Type = typ
		}
		if valueIface, ok := attrMap[Value]; ok {
			attr.Value = InterfaceToRSRParsers(valueIface)
		}
		attributes = append(attributes, attr)
	}
	return attributes
}

// ProcessEventReply is the reply to processEvent.
type AttributesProcessEventReply struct {
	AlteredFields []*FieldsAltered
	CGREvent      *CGREvent
	Blocker       bool `json:"-"` // internally used to stop further processRuns
}

// FieldsAltered holds the fields altered by a matched profile.
type FieldsAltered struct {
	MatchedProfileID string
	Fields           []string
}

// Digest returns the altered fields serialized as
// fldName1:fldVal1,fldName2:fldVal2.
func (r *AttributesProcessEventReply) Digest() (rplyDigest string) {
	for _, altered := range r.AlteredFields {
		for _, fldName := range altered.Fields {
			fldName = strings.TrimPrefix(fldName, MetaReq+NestingSep)
			if _, has := r.CGREvent.Event[fldName]; !has {
				continue //maybe removed
			}
			if rplyDigest != "" {
				rplyDigest += FieldsSep
			}
			fldStrVal, _ := r.CGREvent.FieldAsString(fldName)
			rplyDigest += fldName + InInFieldSep + fldStrVal
		}
	}
	return
}
