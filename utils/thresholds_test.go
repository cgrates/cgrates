// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package utils

import (
	"reflect"
	"testing"
	"time"
)

func TestThresholdProfileSet(t *testing.T) {
	th := ThresholdProfile{}
	exp := ThresholdProfile{
		Tenant:    "cgrates.org",
		ID:        "ID",
		FilterIDs: []string{"fltr1", "*string:~*req.Account:1001"},
		Weights: DynamicWeights{
			{
				Weight: 10.0,
			},
		},
		MaxHits:          10,
		MinHits:          10,
		MinSleep:         10,
		Blocker:          true,
		Async:            true,
		ActionProfileIDs: []string{"acc1"},
	}
	if err := th.Set([]string{}, "", false); err != ErrWrongPath {
		t.Error(err)
	}
	if err := th.Set([]string{"NotAField"}, "", false); err != ErrWrongPath {
		t.Error(err)
	}
	if err := th.Set([]string{"NotAField", "1"}, "", false); err != ErrWrongPath {
		t.Error(err)
	}

	if err := th.Set([]string{Tenant}, "cgrates.org", false); err != nil {
		t.Error(err)
	}
	if err := th.Set([]string{ID}, "ID", false); err != nil {
		t.Error(err)
	}
	if err := th.Set([]string{FilterIDs}, "fltr1;*string:~*req.Account:1001", false); err != nil {
		t.Error(err)
	}
	if err := th.Set([]string{Weights}, ";10", false); err != nil {
		t.Error(err)
	}
	if err := th.Set([]string{MaxHits}, 10, false); err != nil {
		t.Error(err)
	}
	if err := th.Set([]string{MinHits}, 10, false); err != nil {
		t.Error(err)
	}
	if err := th.Set([]string{MinSleep}, 10, false); err != nil {
		t.Error(err)
	}

	if err := th.Set([]string{Blocker}, true, false); err != nil {
		t.Error(err)
	}
	if err := th.Set([]string{Async}, true, false); err != nil {
		t.Error(err)
	}
	if err := th.Set([]string{ActionProfileIDs}, "acc1", false); err != nil {
		t.Error(err)
	}
	if !reflect.DeepEqual(exp, th) {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(th))
	}
}

func TestThresholdProfileAsInterface(t *testing.T) {
	tp := ThresholdProfile{
		Tenant:    "cgrates.org",
		ID:        "ID",
		FilterIDs: []string{"fltr1", "*string:~*req.Account:1001"},
		Weights: DynamicWeights{
			{
				Weight: 10.0,
			},
		},
		MaxHits:          10,
		MinHits:          10,
		MinSleep:         10,
		Blocker:          true,
		Async:            true,
		ActionProfileIDs: []string{"acc1"},
	}
	if _, err := tp.FieldAsInterface(nil); err != ErrNotFound {
		t.Fatal(err)
	}
	if _, err := tp.FieldAsInterface([]string{"field"}); err != ErrNotFound {
		t.Fatal(err)
	}
	if _, err := tp.FieldAsInterface([]string{"field", ""}); err != ErrNotFound {
		t.Fatal(err)
	}
	if val, err := tp.FieldAsInterface([]string{Tenant}); err != nil {
		t.Fatal(err)
	} else if exp := "cgrates.org"; exp != val {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}
	if val, err := tp.FieldAsInterface([]string{ID}); err != nil {
		t.Fatal(err)
	} else if exp := ID; exp != val {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}
	if val, err := tp.FieldAsInterface([]string{FilterIDs}); err != nil {
		t.Fatal(err)
	} else if exp := tp.FilterIDs; !reflect.DeepEqual(exp, val) {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}
	if val, err := tp.FieldAsInterface([]string{FilterIDs + "[0]"}); err != nil {
		t.Fatal(err)
	} else if exp := tp.FilterIDs[0]; exp != val {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}
	if val, err := tp.FieldAsInterface([]string{Weights}); err != nil {
		t.Fatal(err)
	} else if exp := tp.Weights; !reflect.DeepEqual(exp, val) {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}
	if val, err := tp.FieldAsInterface([]string{ActionProfileIDs}); err != nil {
		t.Fatal(err)
	} else if exp := tp.ActionProfileIDs; !reflect.DeepEqual(exp, val) {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}
	if val, err := tp.FieldAsInterface([]string{ActionProfileIDs + "[0]"}); err != nil {
		t.Fatal(err)
	} else if exp := tp.ActionProfileIDs[0]; exp != val {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}

	if val, err := tp.FieldAsInterface([]string{MaxHits}); err != nil {
		t.Fatal(err)
	} else if exp := tp.MaxHits; !reflect.DeepEqual(exp, val) {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}
	if val, err := tp.FieldAsInterface([]string{MinHits}); err != nil {
		t.Fatal(err)
	} else if exp := tp.MinHits; !reflect.DeepEqual(exp, val) {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}
	if val, err := tp.FieldAsInterface([]string{MinSleep}); err != nil {
		t.Fatal(err)
	} else if exp := tp.MinSleep; !reflect.DeepEqual(exp, val) {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}
	if val, err := tp.FieldAsInterface([]string{Blocker}); err != nil {
		t.Fatal(err)
	} else if exp := tp.Blocker; !reflect.DeepEqual(exp, val) {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}
	if val, err := tp.FieldAsInterface([]string{Async}); err != nil {
		t.Fatal(err)
	} else if exp := tp.Async; !reflect.DeepEqual(exp, val) {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}

	if _, err := tp.FieldAsString([]string{""}); err != ErrNotFound {
		t.Fatal(err)
	}
	if val, err := tp.FieldAsString([]string{ID}); err != nil {
		t.Fatal(err)
	} else if exp := "ID"; exp != val {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}
	if val, exp := tp.String(), ToJSON(tp); exp != val {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(val))
	}
}

func TestThresholdProfileMerge(t *testing.T) {
	dp := &ThresholdProfile{}
	exp := &ThresholdProfile{
		Tenant:    "cgrates.org",
		ID:        "ID",
		FilterIDs: []string{"fltr1", "*string:~*req.Account:1001"},
		Weights: DynamicWeights{
			{
				Weight: 10.0,
			},
		},
		MaxHits:          10,
		MinHits:          10,
		MinSleep:         10,
		Blocker:          true,
		Async:            true,
		ActionProfileIDs: []string{"acc1"},
	}
	if dp.Merge(&ThresholdProfile{
		Tenant:    "cgrates.org",
		ID:        "ID",
		FilterIDs: []string{"fltr1", "*string:~*req.Account:1001"},
		Weights: DynamicWeights{
			{
				Weight: 10.0,
			},
		},
		MaxHits:          10,
		MinHits:          10,
		MinSleep:         10,
		Blocker:          true,
		Async:            true,
		ActionProfileIDs: []string{"acc1"},
	}); !reflect.DeepEqual(exp, dp) {
		t.Errorf("Expected %v \n but received \n %v", ToJSON(exp), ToJSON(dp))
	}
}

func TestThresholdsProfileSet(t *testing.T) {
	tests := []struct {
		name      string
		path      []string
		val       any
		expectErr bool
	}{
		{
			name:      "Set Tenant",
			path:      []string{Tenant},
			val:       "cgrates.org",
			expectErr: false,
		},
		{
			name:      "Set ID",
			path:      []string{ID},
			val:       "TH001",
			expectErr: false,
		},
		{
			name:      "Set Blocker true",
			path:      []string{Blocker},
			val:       true,
			expectErr: false,
		},
		{
			name:      "Set Async true",
			path:      []string{Async},
			val:       "true",
			expectErr: false,
		},
		{
			name:      "Set MaxHits",
			path:      []string{MaxHits},
			val:       99,
			expectErr: false,
		},
		{
			name:      "Set MinHits",
			path:      []string{MinHits},
			val:       "10",
			expectErr: false,
		},
		{
			name:      "Set MinSleep",
			path:      []string{MinSleep},
			val:       "2s",
			expectErr: false,
		},
		{
			name:      "Append FilterIDs",
			path:      []string{FilterIDs},
			val:       []string{"flt1", "flt2"},
			expectErr: false,
		},
		{
			name:      "Append ActionProfileIDs",
			path:      []string{ActionProfileIDs},
			val:       []string{"act1"},
			expectErr: false,
		},
		{
			name:      "Append EeIDs",
			path:      []string{EeIDs},
			val:       []string{"ee1"},
			expectErr: false,
		},
		{
			name:      "Invalid path",
			path:      []string{"Invalid"},
			val:       "test",
			expectErr: true,
		},
		{
			name:      "Append AttributeIDs",
			path:      []string{AttributeIDs},
			val:       "attr1",
			expectErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tp := &ThresholdProfile{}
			err := tp.Set(tc.path, tc.val, false)
			if (err != nil) != tc.expectErr {
				t.Errorf("expected error=%v, got %v", tc.expectErr, err)
			}

		})
	}
}

func TestThresholdProfileClone(t *testing.T) {
	orig := &ThresholdProfile{
		Tenant:           "cgrates.org",
		ID:               "THRESHOLD_TEST",
		FilterIDs:        []string{"*string:~*req.Account:1001", "*string:~*req.Subject:1001"},
		MaxHits:          100,
		MinHits:          5,
		MinSleep:         10 * time.Second,
		Blocker:          true,
		Weights:          DynamicWeights{&DynamicWeight{Weight: 20.0}},
		ActionProfileIDs: []string{"ACT_LOG", "ACT_MAIL", "ACT_CDR"},
		Async:            true,
		EeIDs:            []string{"EE1", "EE2"},
		AttributeIDs:     []string{"attr1", "attr2"},
	}

	cloned := orig.Clone()

	if cloned == nil {
		t.Errorf("Expected cloned ThresholdProfile, got nil")
		return
	}

	if cloned.Tenant != orig.Tenant {
		t.Errorf("Tenant mismatch: got %s, want %s", cloned.Tenant, orig.Tenant)
	}
	if cloned.ID != orig.ID {
		t.Errorf("ID mismatch: got %s, want %s", cloned.ID, orig.ID)
	}
	if cloned.MaxHits != orig.MaxHits {
		t.Errorf("MaxHits mismatch: got %d, want %d", cloned.MaxHits, orig.MaxHits)
	}
	if cloned.MinHits != orig.MinHits {
		t.Errorf("MinHits mismatch: got %d, want %d", cloned.MinHits, orig.MinHits)
	}
	if cloned.MinSleep != orig.MinSleep {
		t.Errorf("MinSleep mismatch: got %v, want %v", cloned.MinSleep, orig.MinSleep)
	}
	if cloned.Blocker != orig.Blocker {
		t.Errorf("Blocker mismatch: got %v, want %v", cloned.Blocker, orig.Blocker)
	}
	if cloned.Async != orig.Async {
		t.Errorf("Async mismatch: got %v, want %v", cloned.Async, orig.Async)
	}

	if !reflect.DeepEqual(cloned.FilterIDs, orig.FilterIDs) {
		t.Errorf("FilterIDs mismatch: got %v, want %v", cloned.FilterIDs, orig.FilterIDs)
	}
	if !reflect.DeepEqual(cloned.ActionProfileIDs, orig.ActionProfileIDs) {
		t.Errorf("ActionProfileIDs mismatch: got %v, want %v", cloned.ActionProfileIDs, orig.ActionProfileIDs)
	}
	if !reflect.DeepEqual(cloned.Weights, orig.Weights) {
		t.Errorf("Weights mismatch: got %v, want %v", cloned.Weights, orig.Weights)
	}
	if len(cloned.Weights) > 0 && cloned.Weights[0] == orig.Weights[0] {
		t.Errorf("Weights not deep copied")
	}
	if !reflect.DeepEqual(cloned.EeIDs, orig.EeIDs) {
		t.Errorf("EeIDs mismatch: got %v, want %v", cloned.EeIDs, orig.EeIDs)
	}
	if !reflect.DeepEqual(cloned.AttributeIDs, orig.AttributeIDs) {
		t.Errorf("AttributeIDs mismatch: got %v, want %v", cloned.AttributeIDs, orig.AttributeIDs)
	}

	var nilTP *ThresholdProfile
	nilClone := nilTP.Clone()
	if nilClone != nil {
		t.Errorf("Expected nil from Clone on nil receiver, got: %+v", nilClone)
	}
}

func TestThresholdClone(t *testing.T) {
	orig := &Threshold{
		Tenant: "cgrates.org",
		ID:     "TH001",
		Hits:   42,
		Snooze: time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC),
	}

	cloned := orig.Clone()

	if cloned == nil {
		t.Errorf("Expected non-nil clone")
		return
	}

	if cloned.Tenant != orig.Tenant {
		t.Errorf("Tenant mismatch: got %s, want %s", cloned.Tenant, orig.Tenant)
	}
	if cloned.ID != orig.ID {
		t.Errorf("ID mismatch: got %s, want %s", cloned.ID, orig.ID)
	}
	if cloned.Hits != orig.Hits {
		t.Errorf("Hits mismatch: got %d, want %d", cloned.Hits, orig.Hits)
	}
	if cloned.Snooze != orig.Snooze {
		t.Errorf("Snooze mismatch: got %v, want %v", cloned.Snooze, orig.Snooze)
	}

	var nilThreshold *Threshold
	nilClone := nilThreshold.Clone()
	if nilClone != nil {
		t.Errorf("Expected nil from Clone on nil receiver, got: %+v", nilClone)
	}
}

func TestThresholdProfileFieldAsInterface(t *testing.T) {
	tp := &ThresholdProfile{
		Tenant:           "cgrates.org",
		ID:               "THRESHOLD_TEST",
		FilterIDs:        []string{"flt1", "flt2"},
		MaxHits:          100,
		MinHits:          10,
		MinSleep:         5 * time.Second,
		Blocker:          true,
		Weights:          DynamicWeights{&DynamicWeight{Weight: 1.23}},
		ActionProfileIDs: []string{"act1", "act2"},
		Async:            true,
		EeIDs:            []string{"ee1", "ee2"},
		AttributeIDs:     []string{"attr1", "attr2"},
	}

	tests := []struct {
		name    string
		path    []string
		want    any
		wantErr bool
	}{
		{
			name:    "Tenant",
			path:    []string{Tenant},
			want:    "cgrates.org",
			wantErr: false,
		},
		{
			name:    "ID",
			path:    []string{ID},
			want:    "THRESHOLD_TEST",
			wantErr: false,
		},
		{
			name:    "FilterIDs",
			path:    []string{FilterIDs},
			want:    []string{"flt1", "flt2"},
			wantErr: false,
		},
		{
			name:    "FilterIDs[1]",
			path:    []string{"FilterIDs[1]"},
			want:    "flt2",
			wantErr: false,
		},
		{
			name:    "ActionProfileIDs",
			path:    []string{ActionProfileIDs},
			want:    []string{"act1", "act2"},
			wantErr: false,
		},
		{
			name:    "ActionProfileIDs[0]",
			path:    []string{"ActionProfileIDs[0]"},
			want:    "act1",
			wantErr: false,
		},
		{
			name:    "EeIDs",
			path:    []string{EeIDs},
			want:    []string{"ee1", "ee2"},
			wantErr: false,
		},
		{
			name:    "EeIDs[1]",
			path:    []string{"EeIDs[1]"},
			want:    "ee2",
			wantErr: false,
		},
		{
			name:    "MaxHits",
			path:    []string{MaxHits},
			want:    100,
			wantErr: false,
		},
		{
			name:    "MinHits",
			path:    []string{MinHits},
			want:    10,
			wantErr: false,
		},
		{
			name:    "MinSleep",
			path:    []string{MinSleep},
			want:    5 * time.Second,
			wantErr: false,
		},
		{
			name:    "Blocker",
			path:    []string{Blocker},
			want:    true,
			wantErr: false,
		},
		{
			name:    "Async",
			path:    []string{Async},
			want:    true,
			wantErr: false,
		},
		{
			name:    "Weights",
			path:    []string{Weights},
			want:    tp.Weights,
			wantErr: false,
		},
		{
			name:    "AttributeIDs",
			path:    []string{AttributeIDs},
			want:    []string{"attr1", "attr2"},
			wantErr: false,
		},
		{
			name:    "Unknown field",
			path:    []string{"UnknownField"},
			want:    nil,
			wantErr: true,
		},
		{
			name:    "Out of range index",
			path:    []string{"EeIDs[10]"},
			want:    nil,
			wantErr: true,
		},
		{
			name:    "Invalid path length",
			path:    []string{"FilterIDs", "Extra"},
			want:    nil,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tp.FieldAsInterface(tc.path)
			if (err != nil) != tc.wantErr {
				t.Errorf("Expected error: %v, got: %v", tc.wantErr, err)
				return
			}
			if !tc.wantErr && !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Got value %v (%T), expected %v (%T)", got, got, tc.want, tc.want)
			}
		})
	}
}

func TestThresholdProfileTenantID(t *testing.T) {
	tp := &ThresholdProfile{
		Tenant:    "cgrates.org",
		ID:        "THD_ACNT_1001",
		FilterIDs: []string{"*string:~*req.Account:1001"},
		MaxHits:   1,
		MinHits:   1,
		MinSleep:  1 * time.Second,
		Blocker:   true,
		Weights: DynamicWeights{
			&DynamicWeight{Weight: 20.0},
		},
		ActionProfileIDs: []string{"ACT_LOG_WARNING"},
		Async:            true,
		EeIDs:            []string{"eeID1", "eeID2"},
	}
	want := "cgrates.org:THD_ACNT_1001"

	got := tp.TenantID()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Expected %v, recieved %v", want, got)
	}
}

func TestThresholdProfileAsMapStringInterface(t *testing.T) {
	tests := []struct {
		name string
		tp   *ThresholdProfile
		want map[string]any
	}{
		{
			tp: &ThresholdProfile{
				Tenant:           "cgrates.org",
				ID:               "TH1",
				FilterIDs:        []string{"*string:~*req.Subject:1001"},
				MaxHits:          100,
				MinHits:          5,
				MinSleep:         10 * time.Second,
				Blocker:          true,
				Weights:          DynamicWeights{&DynamicWeight{Weight: 20.0}},
				ActionProfileIDs: []string{"ACT_CDR"},
				Async:            true,
				EeIDs:            []string{"EE1"},
				AttributeIDs:     []string{"attr1"},
				Opts:             map[string]any{"key1": "val1"},
				Message:          "msg1",
			},
			want: map[string]any{
				Tenant:           "cgrates.org",
				ID:               "TH1",
				FilterIDs:        []string{"*string:~*req.Subject:1001"},
				MaxHits:          100,
				MinHits:          5,
				MinSleep:         10 * time.Second,
				Blocker:          true,
				Weights:          DynamicWeights{&DynamicWeight{Weight: 20.0}},
				ActionProfileIDs: []string{"ACT_CDR"},
				Async:            true,
				EeIDs:            []string{"EE1"},
				AttributeIDs:     []string{"attr1"},
				Opts:             map[string]any{"key1": "val1"},
				Message:          "msg1",
			},
		},
		{
			tp:   nil,
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.tp.AsMapStringInterface()
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Expected %v, recieved %v", tt.want, got)
			}
		})
	}
}

func TestMapStringInterfaceToThresholdProfile(t *testing.T) {
	tests := []struct {
		name    string
		m       map[string]any
		tp      *ThresholdProfile
		wantErr string
	}{
		{
			m: map[string]any{
				Tenant:           "cgrates.org",
				ID:               "THRESHOLD_TEST",
				FilterIDs:        []string{"*string:~*req.Account:1002"},
				MaxHits:          float64(100),
				MinHits:          float64(5),
				MinSleep:         "10s",
				Blocker:          true,
				Weights:          DynamicWeights{&DynamicWeight{Weight: 20.0}},
				ActionProfileIDs: []string{"ACT_LOG"},
				Async:            true,
				EeIDs:            []string{"EE1", "EE2"},
				AttributeIDs:     []string{"attr1", "attr2"},
			},
			tp: &ThresholdProfile{
				Tenant:           "cgrates.org",
				ID:               "THRESHOLD_TEST",
				FilterIDs:        []string{"*string:~*req.Account:1002"},
				MaxHits:          100,
				MinHits:          5,
				MinSleep:         10 * time.Second,
				Blocker:          true,
				Weights:          DynamicWeights{&DynamicWeight{Weight: 20.0}},
				ActionProfileIDs: []string{"ACT_LOG"},
				Async:            true,
				EeIDs:            []string{"EE1", "EE2"},
				AttributeIDs:     []string{"attr1", "attr2"},
			},
		},
		{
			name: "ThresholdProfile with nil fields",
			m: map[string]any{
				Tenant:           "cgrates.org",
				ID:               "THRESHOLD_TEST",
				FilterIDs:        nil,
				MaxHits:          float64(100),
				MinHits:          float64(5),
				MinSleep:         "10s",
				Blocker:          true,
				Weights:          DynamicWeights{&DynamicWeight{Weight: 20.0}},
				ActionProfileIDs: nil,
				Async:            true,
				EeIDs:            nil,
				AttributeIDs:     nil,
			},
			tp: &ThresholdProfile{
				Tenant:           "cgrates.org",
				ID:               "THRESHOLD_TEST",
				FilterIDs:        nil,
				MaxHits:          100,
				MinHits:          5,
				MinSleep:         10 * time.Second,
				Blocker:          true,
				Weights:          DynamicWeights{&DynamicWeight{Weight: 20.0}},
				ActionProfileIDs: nil,
				Async:            true,
				EeIDs:            nil,
				AttributeIDs:     nil,
			},
		},
		{
			name: "MinSleep as float64",
			m: map[string]any{
				MinSleep: float64(10 * time.Second),
			},
			tp: &ThresholdProfile{
				MinSleep: 10 * time.Second,
			},
		},
		{
			name: "Error case",
			m: map[string]any{
				MinSleep: "10ss",
			},
			tp:      nil,
			wantErr: `time: unknown unit "ss" in duration "10ss"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MapStringInterfaceToThresholdProfile(tt.m)
			if err != nil && err.Error() != tt.wantErr {
				t.Errorf("Expected %v, recieved %v", tt.wantErr, err)
			}

			if !reflect.DeepEqual(got, tt.tp) {
				t.Errorf("Expected %v, recieved %v", got, tt.tp)
			}
		})
	}
}

func TestThresholdTenantID(t *testing.T) {
	tp := &Threshold{
		Tenant: "cgrates.org",
		ID:     "TH001",
		Hits:   42,
		Snooze: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	}
	want := "cgrates.org:TH001"

	got := tp.TenantID()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Expected %v, recieved %v", want, got)
	}
}

func TestThresholdAsMapStringInterface(t *testing.T) {
	tests := []struct {
		name string
		th   *Threshold
		want map[string]any
	}{
		{
			th: &Threshold{
				Tenant: "cgrates.org",
				ID:     "TH001",
				Hits:   42,
				Snooze: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
			},
			want: map[string]any{
				Tenant: "cgrates.org",
				ID:     "TH001",
				Hits:   42,
				Snooze: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
			},
		},
		{
			th:   nil,
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.th.AsMapStringInterface()
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Expected %v, recieved %v", tt.want, got)
			}
		})
	}
}

func TestMapStringInterfaceToThreshold(t *testing.T) {
	tests := []struct {
		name string
		m    map[string]any
		want *Threshold
	}{
		{
			m: map[string]any{
				Tenant: "cgrates.org",
				ID:     "TH001",
				Hits:   float64(42),
				Snooze: "2026-01-01T12:00:01Z",
			},
			want: &Threshold{
				Tenant: "cgrates.org",
				ID:     "TH001",
				Hits:   42,
				Snooze: time.Date(2026, 1, 1, 12, 0, 1, 0, time.UTC),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MapStringInterfaceToThreshold(tt.m)
			if err != nil {
				t.Error(err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Expected %v, recieved %v", tt.want, got)
			}
		})
	}
}

func TestThresholdLockKey(t *testing.T) {
	tenant := "cgrates.org"
	id := "01"
	expected := "*thresholds:cgrates.org:01"

	result := ThresholdLockKey(tenant, id)
	if result != expected {
		t.Errorf("ThresholdLockKey(%q, %q) = %v; want %v", tenant, id, result, expected)
	}
}

func TestThresholdProfileOpts(t *testing.T) {
	tp := &ThresholdProfile{Tenant: "cgrates.org", ID: "TH_1"}
	if err := tp.Set([]string{Opts}, "key0:conn1;key1:val1", false); err != nil {
		t.Fatal(err)
	}
	if err := tp.Set([]string{Opts, "key2"}, "val2", false); err != nil {
		t.Fatal(err)
	}
	exp := map[string]any{"key0": "conn1", "key1": "val1", "key2": "val2"}
	if !reflect.DeepEqual(tp.Opts, exp) {
		t.Errorf("expected %s, received %s", ToJSON(exp), ToJSON(tp.Opts))
	}
	if rcv, err := tp.FieldAsInterface([]string{Opts, "key2"}); err != nil {
		t.Error(err)
	} else if rcv != "val2" {
		t.Errorf("expected %q, received %v", "val2", rcv)
	}
	clone := tp.Clone()
	if !reflect.DeepEqual(tp, clone) {
		t.Errorf("expected %s, received %s", ToJSON(tp), ToJSON(clone))
	}
	clone.Opts["key1"] = "changed"
	if tp.Opts["key1"] != "val1" {
		t.Error("clone shares the opts of the profile")
	}
	tp.Merge(&ThresholdProfile{Opts: map[string]any{"key1": "merged"}})
	if tp.Opts["key1"] != "merged" || tp.Opts["key2"] != "val2" {
		t.Errorf("opts not merged: %s", ToJSON(tp.Opts))
	}
	if rcv, err := MapStringInterfaceToThresholdProfile(tp.AsMapStringInterface()); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(rcv.Opts, tp.Opts) {
		t.Errorf("expected %s, received %s", ToJSON(tp.Opts), ToJSON(rcv.Opts))
	}
}

func TestThresholdProfileMessage(t *testing.T) {
	tp := &ThresholdProfile{Tenant: "cgrates.org", ID: "TH_1"}
	if err := tp.Set([]string{Message}, "data:exhausted", false); err != nil {
		t.Fatal(err)
	}
	if tp.Message != "data:exhausted" {
		t.Errorf("expected message set, received: %q", tp.Message)
	}
	if rcv, err := tp.FieldAsInterface([]string{Message}); err != nil {
		t.Error(err)
	} else if rcv != "data:exhausted" {
		t.Errorf("expected %q, received %v", "data:exhausted", rcv)
	}
	if clone := tp.Clone(); !reflect.DeepEqual(tp, clone) {
		t.Errorf("expected %s, received %s", ToJSON(tp), ToJSON(clone))
	}
	tp.Merge(&ThresholdProfile{})
	if tp.Message != "data:exhausted" {
		t.Errorf("message overwritten by an empty one: %q", tp.Message)
	}
	tp.Merge(&ThresholdProfile{Message: "data_quota:valid"})
	if tp.Message != "data_quota:valid" {
		t.Errorf("message not merged: %q", tp.Message)
	}
	mp := tp.AsMapStringInterface() // the profile as decoded out of JSON
	if mp[Message] != "data_quota:valid" {
		t.Errorf("unexpected map: %s", ToJSON(mp))
	}
	if rcv, err := MapStringInterfaceToThresholdProfile(mp); err != nil {
		t.Error(err)
	} else if rcv.Message != "data_quota:valid" {
		t.Errorf("unexpected profile: %s", ToJSON(rcv))
	}
}
