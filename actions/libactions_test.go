// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package actions

import (
	"context"
	"reflect"
	"testing"

	"github.com/cgrates/cgrates/utils"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
)

func TestFilterAndSortDiktats(t *testing.T) {
	filters := engine.NewFilterS(config.NewDefaultCGRConfig(), nil, nil)
	data := utils.MapStorage{utils.MetaReq: map[string]any{utils.AccountField: "1001"}}
	diktats := []*utils.APDiktat{
		{ID: "low", Weights: utils.DynamicWeights{{Weight: 10}}},
		{ID: "filtered", FilterIDs: []string{"*string:~*req.Account:1002"}},
		{ID: "high", Weights: utils.DynamicWeights{{Weight: 20}}},
	}
	got, err := filterAndSortDiktats(context.Background(), utils.CGRateSorg, diktats, filters, data)
	if err != nil {
		t.Fatal(err)
	}
	if want := []*utils.APDiktat{diktats[2], diktats[0]}; !reflect.DeepEqual(got, want) {
		t.Errorf("Expected %+v, received %+v", want, got)
	}
	if diktats[0].ID != "low" || diktats[1].ID != "filtered" || diktats[2].ID != "high" {
		t.Errorf("Input diktats were reordered: %+v", diktats)
	}
	if empty, err := filterAndSortDiktats(context.Background(), utils.CGRateSorg, nil, filters, data); err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("Expected an empty non-nil slice, received %+v, error: %v", empty, err)
	}
}

func TestACExecuteURLog(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, nil)

	actCfg := []*utils.APAction{
		{Type: "not_a_type"},
	}

	expectedErr := "unsupported action type: <not_a_type>"
	if _, err := newActionersFromActions(context.Background(), new(utils.CGREvent), cfg, cacheS, fltr, dm, nil,
		actCfg, utils.CGRateSorg); err == nil || err.Error() != expectedErr {
		t.Errorf("Expected %+v, received %+v", expectedErr, err)
	}

	actCfg = []*utils.APAction{
		{Type: utils.MetaURLog},
		{Type: utils.MetaHTTPPost},
		{Type: utils.MetaExport},
		{Type: utils.MetaResetStatQueue},
		{Type: utils.MetaResetThreshold},
		{Type: utils.MetaAddBalance},
		{Type: utils.MetaSetBalance},
		{Type: utils.MetaRemBalance},
		{Type: utils.MetaDynamicThreshold},
		{Type: utils.MetaDynamicStats},
		{Type: utils.MetaDynamicAttribute},
		{Type: utils.MetaDynamicResource},
	}

	actHttp, err := newActHTTPPost(context.Background(), cfg.GeneralCfg().DefaultTenant, new(utils.CGREvent), cacheS, new(engine.FilterS),
		cfg, &utils.APAction{Type: utils.MetaHTTPPost})
	if err != nil {
		t.Error(err)
	}

	expectedActs := []actioner{
		&actURLog{cfg, cacheS, fltr, nil, &utils.APAction{Type: utils.MetaURLog}},
		actHttp,
		&actExport{utils.CGRateSorg, cfg, nil, fltr, &utils.APAction{Type: utils.MetaExport}},
		&actResetStat{utils.CGRateSorg, cfg, nil, fltr, &utils.APAction{Type: utils.MetaResetStatQueue}},
		&actResetThreshold{utils.CGRateSorg, cfg, fltr, nil, &utils.APAction{Type: utils.MetaResetThreshold}},
		&actSetBalance{cfg, nil, fltr, &utils.APAction{Type: utils.MetaAddBalance}, utils.CGRateSorg, false},
		&actSetBalance{cfg, nil, fltr, &utils.APAction{Type: utils.MetaSetBalance}, utils.CGRateSorg, true},
		&actRemBalance{cfg, nil, fltr, &utils.APAction{Type: utils.MetaRemBalance}, utils.CGRateSorg},
		&actDynamicThreshold{cfg, nil, fltr, &utils.APAction{Type: utils.MetaDynamicThreshold}, utils.CGRateSorg, new(utils.CGREvent)},
		&actDynamicStats{cfg, nil, fltr, &utils.APAction{Type: utils.MetaDynamicStats}, utils.CGRateSorg, new(utils.CGREvent)},
		&actDynamicAttribute{cfg, nil, fltr, &utils.APAction{Type: utils.MetaDynamicAttribute}, utils.CGRateSorg, new(utils.CGREvent)},
		&actDynamicResource{cfg, nil, fltr, &utils.APAction{Type: utils.MetaDynamicResource}, utils.CGRateSorg, new(utils.CGREvent)},
	}

	acts, err := newActionersFromActions(context.Background(), new(utils.CGREvent), cfg, cacheS, fltr, dm, nil, actCfg, utils.CGRateSorg)
	if err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(acts, expectedActs) {
		t.Errorf("Expected %+v, received %+v", expectedActs, acts)
	}
}

func TestACActionTarget(t *testing.T) {
	if rcv := actionTarget(utils.MetaResetStatQueue); rcv != utils.MetaStats {
		t.Errorf("Expected %+v, received %+v", utils.MetaStats, rcv)
	}
	if rcv := actionTarget(utils.MetaResetThreshold); rcv != utils.MetaThresholds {
		t.Errorf("Expected %+v, received %+v", utils.MetaThresholds, rcv)
	}
	if rcv := actionTarget(utils.MetaAddBalance); rcv != utils.MetaAccounts {
		t.Errorf("Expected %+v, received %+v", utils.MetaAccounts, rcv)
	}
	if rcv := actionTarget("not_a_target"); rcv != utils.MetaNone {
		t.Errorf("Expected %+v, received %+v", utils.MetaNone, rcv)
	}
}

func TestActionTarget(t *testing.T) {
	tests := []struct {
		name string
		act  string
		want string
	}{
		{
			name: "ResetStatQueue",
			act:  utils.MetaResetStatQueue,
			want: utils.MetaStats,
		},
		{
			name: "DynamicStats",
			act:  utils.MetaDynamicStats,
			want: utils.MetaStats,
		},
		{
			name: "ResetThreshold",
			act:  utils.MetaResetThreshold,
			want: utils.MetaThresholds,
		},
		{
			name: "DynamicThreshold",
			act:  utils.MetaDynamicThreshold,
			want: utils.MetaThresholds,
		},
		{
			name: "AddBalance",
			act:  utils.MetaAddBalance,
			want: utils.MetaAccounts,
		},
		{
			name: "SetBalance",
			act:  utils.MetaSetBalance,
			want: utils.MetaAccounts,
		},
		{
			name: "RemBalance",
			act:  utils.MetaRemBalance,
			want: utils.MetaAccounts,
		},
		{
			name: "DynamicAttribute",
			act:  utils.MetaDynamicAttribute,
			want: utils.MetaAttributes,
		},
		{
			name: "DynamicResource",
			act:  utils.MetaDynamicResource,
			want: utils.MetaResources,
		},
		{
			name: "DynamicTrend",
			act:  utils.MetaDynamicTrend,
			want: utils.MetaTrends,
		},
		{
			name: "DynamicRanking",
			act:  utils.MetaDynamicRanking,
			want: utils.MetaRankings,
		},
		{
			name: "DynamicFilter",
			act:  utils.MetaDynamicFilter,
			want: utils.MetaFilters,
		},
		{
			name: "DynamicRoute",
			act:  utils.MetaDynamicRoute,
			want: utils.MetaRoutes,
		},
		{
			name: "DynamicRate",
			act:  utils.MetaDynamicRate,
			want: utils.MetaRates,
		},
		{
			name: "DynamicIP",
			act:  utils.MetaDynamicIP,
			want: utils.MetaIPs,
		},
		{
			name: "DynamicAction",
			act:  utils.MetaDynamicAction,
			want: utils.MetaActions,
		},
		{
			name: "UnknownAction",
			act:  "unknown",
			want: utils.MetaNone,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := actionTarget(tt.act); got != tt.want {
				t.Errorf("actionTarget(%q) = %q, want %q", tt.act, got, tt.want)
			}
		})
	}
}

func TestMatchThresholdTargets(t *testing.T) {
	ctx := t.Context()
	const tenant = "cgrates.org"
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	db, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Fatal(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: db}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cache := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cache)
	aS := NewActionS(cfg, cache, engine.NewFilterS(cfg, nil, dm), dm, nil)
	t.Cleanup(aS.Shutdown)

	// Store profiles without creating runtime thresholds.
	for _, id := range []string{
		"THD_1001_DATA_1",
		"THD_1001_DATA_2",
		"THD_1002_DATA_1",
	} {
		if err := db.SetThresholdProfileDrv(ctx, &utils.ThresholdProfile{Tenant: tenant, ID: id}); err != nil {
			t.Fatal(err)
		}
	}

	data := utils.MapStorage{
		utils.MetaReq: map[string]any{
			utils.AccountField: "1001",
			utils.BalanceID:    "DATA",
		},
	}
	profile := &utils.ActionProfile{
		Tenant: tenant,
		Targets: map[string]utils.StringSet{
			utils.MetaFilters: {
				"*prefix:~*thresholds.ID:THD_<~*req.Account>_<~*req.BalanceID>_": {},
			},
		},
	}
	got, err := aS.matchThresholdTargets(ctx, profile, data)
	if err != nil {
		t.Fatal(err)
	}
	want := utils.StringSet{
		"THD_1001_DATA_1": {},
		"THD_1001_DATA_2": {},
	}
	if !got.Equals(want) {
		t.Errorf("matchThresholdTargets returned %v, want %v", got, want)
	}
}

func TestNewActioner(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, nil)

	ctx := context.Background()
	cgrEv := new(utils.CGREvent)
	connMgr := new(engine.ConnManager)
	tnt := utils.CGRateSorg

	tests := []struct {
		name    string
		aCfg    *utils.APAction
		wantErr string
	}{
		{
			name:    "UnsupportedAction",
			aCfg:    &utils.APAction{Type: "not_a_type"},
			wantErr: "unsupported action type: <not_a_type>",
		},
		{
			name: "MetaLog",
			aCfg: &utils.APAction{Type: utils.MetaLog},
		},
		{
			name: "URLog",
			aCfg: &utils.APAction{Type: utils.MetaURLog},
		},
		{
			name: "MetaHTTPPost",
			aCfg: &utils.APAction{Type: utils.MetaHTTPPost},
		},
		{
			name: "MetaExport",
			aCfg: &utils.APAction{Type: utils.MetaExport},
		},
		{
			name: "MetaResetStatQueue",
			aCfg: &utils.APAction{Type: utils.MetaResetStatQueue},
		},
		{
			name: "MetaResetThreshold",
			aCfg: &utils.APAction{Type: utils.MetaResetThreshold},
		},
		{
			name: "MetaAddBalance",
			aCfg: &utils.APAction{Type: utils.MetaAddBalance},
		},
		{
			name: "MetaSetBalance",
			aCfg: &utils.APAction{Type: utils.MetaSetBalance},
		},
		{
			name: "MetaRemBalance",
			aCfg: &utils.APAction{Type: utils.MetaRemBalance},
		},
		{
			name: "MetaDynamicThreshold",
			aCfg: &utils.APAction{Type: utils.MetaDynamicThreshold},
		},
		{
			name: "MetaDynamicStats",
			aCfg: &utils.APAction{Type: utils.MetaDynamicStats},
		},
		{
			name: "MetaDynamicAttribute",
			aCfg: &utils.APAction{Type: utils.MetaDynamicAttribute},
		},
		{
			name: "MetaDynamicResource",
			aCfg: &utils.APAction{Type: utils.MetaDynamicResource},
		},
		{
			name: "MetaDynamicTrend",
			aCfg: &utils.APAction{Type: utils.MetaDynamicTrend},
		},
		{
			name: "MetaDynamicRanking",
			aCfg: &utils.APAction{Type: utils.MetaDynamicRanking},
		},
		{
			name: "MetaDynamicFilter",
			aCfg: &utils.APAction{Type: utils.MetaDynamicFilter},
		},
		{
			name: "MetaDynamicRoute",
			aCfg: &utils.APAction{Type: utils.MetaDynamicRoute},
		},
		{
			name: "MetaDynamicRate",
			aCfg: &utils.APAction{Type: utils.MetaDynamicRate},
		},
		{
			name: "MetaDynamicIP",
			aCfg: &utils.APAction{Type: utils.MetaDynamicIP},
		},
		{
			name: "MetaDynamicAction",
			aCfg: &utils.APAction{Type: utils.MetaDynamicAction},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			act, err := newActioner(ctx, cgrEv, cfg, cacheS, fltr, dm, connMgr, tt.aCfg, tnt)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Errorf("Expected error: %q, got: %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}
			if act == nil {
				t.Errorf("Expected non-nil action, got nil")
			}
		})
	}
}
