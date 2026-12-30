// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package actions

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cgrates/birpc"
	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

type mockClientConn struct {
	calls map[string]func(context.Context, any, any) error
}

func (mCC *mockClientConn) Call(ctx context.Context, serviceMethod string, args any, reply any) (err error) {
	if call, has := mCC.calls[serviceMethod]; has {
		return call(ctx, args, reply)
	}
	return utils.ErrUnsupporteServiceMethod
}
func TestActionsAPIs(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltrs := engine.NewFilterS(cfg, nil, dm)
	aS := NewActionS(cfg, cacheS, fltrs, dm, nil)
	if err := dm.SetActionProfile(context.Background(),
		&utils.ActionProfile{
			Tenant:    "cgrates.org",
			ID:        "actPrfID",
			FilterIDs: []string{"*string:~*req.Account:1001"},
			Schedule:  "@monthly",
			Actions: []*utils.APAction{
				{
					ID:   "actID",
					Type: utils.MetaLog,
				},
			},
		}, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
		ID: "EventTest",
		APIOpts: map[string]any{
			utils.OptsActionsProfileIDs: []string{"actPrfID"},
		},
	}

	var reply string
	if err := aS.V1ScheduleActions(context.Background(), ev, &reply); err != nil {
		t.Error(err)
	} else if reply != utils.OK {
		t.Errorf("expected: <%+v>, \nreceived: <%+v>", utils.OK, reply)
	}

	if err := aS.V1ExecuteActions(context.Background(), ev, &reply); err != nil {
		t.Error(err)
	} else if reply != utils.OK {
		t.Errorf("expected: <%+v>, \nreceived: <%+v>", utils.OK, reply)
	}
}

func TestActionsExecuteActionsResetTH(t *testing.T) {
	ctx := context.Background()
	const tenant, profileID = "cgrates.org", "ACTP_RESET_THRESHOLDS"
	cfg := config.NewDefaultCGRConfig()
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	thresholdConn := utils.ConcatenatedKey(utils.MetaInternal, utils.MetaThresholds)
	cfg.ActionSCfg().Conns[utils.MetaThresholds] = []*config.DynamicConns{{ConnIDs: []string{thresholdConn}}}
	locker := engine.NewLocker(cfg)
	dataDB, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Fatal(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltrs := engine.NewFilterS(cfg, nil, dm)

	wantOpts := map[string]any{
		utils.OptsActionsProfileIDs: []string{profileID},
		utils.MetaEventSource:       utils.MetaActions,
	}
	var resetIDs []string
	rpcInternal := make(chan birpc.ClientConnector, 1)
	rpcInternal <- &mockClientConn{calls: map[string]func(context.Context, any, any) error{
		utils.ThresholdSv1ResetThreshold: func(_ context.Context, args, _ any) error {
			req := args.(*utils.TenantIDWithAPIOpts)
			if req.Tenant != tenant || !reflect.DeepEqual(req.APIOpts, wantOpts) {
				return fmt.Errorf("unexpected reset request: %s", utils.ToJSON(req))
			}
			resetIDs = append(resetIDs, req.ID)
			return nil
		},
	}}
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	cM.AddInternalConn(thresholdConn, utils.ThresholdSv1, rpcInternal)
	aS := NewActionS(cfg, cacheS, fltrs, dm, cM)
	t.Cleanup(aS.Shutdown)

	for _, id := range []string{
		"THD_1001_1",
		"THD_1001_DAILY_1",
		"THD_1001_DAILY_2",
		"THD_1001_MONTHLY_1",
		"THD_1001:EXTRA",
	} {
		if err := dm.SetThresholdProfile(ctx, &utils.ThresholdProfile{Tenant: tenant, ID: id, MinHits: 1}, false); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{
		"THD_1001_DAILY_0",
		"THD_1001_MONTHLY_0",
	} {
		if err := dm.SetThresholdProfile(ctx, &utils.ThresholdProfile{Tenant: tenant, ID: id}, false); err != nil {
			t.Fatal(err)
		}
	}
	minHitsFilter := &engine.Filter{
		Tenant: tenant,
		ID:     "FLTR_MIN_HITS",
		Rules: []*engine.FilterRule{{
			Type:    utils.MetaGreaterOrEqual,
			Element: "~*thresholds.MinHits",
			Values:  []string{"1"},
		}},
	}
	if err := dm.SetFilter(ctx, minHitsFilter, true); err != nil {
		t.Fatal(err)
	}
	actPrf := &utils.ActionProfile{
		Tenant: tenant,
		ID:     profileID,
		Actions: []*utils.APAction{
			{ID: "ACT_RESET", Type: utils.MetaResetThreshold},
		},
		Targets: map[string]utils.StringSet{
			utils.MetaThresholds: {
				"THD_1001_1":       {},
				"THD_1001_DAILY_0": {},
			},
			utils.MetaFilters: {
				minHitsFilter.ID: {},
				"*prefix:~*thresholds.ID:THD_<~*req.Account>_<~*req.Period>_|~*req.LinkedThreshold": {},
			},
		},
	}
	if err := dm.SetActionProfile(ctx, actPrf, true); err != nil {
		t.Fatal(err)
	}

	// THD_1001_1 is configured and also matches *filters, so it should only reset once
	ev := &utils.CGREvent{
		Tenant: tenant,
		ID:     "reset-thresholds",
		Event: map[string]any{
			utils.AccountField: "1001",
			"Period":           "DAILY",
			"LinkedThreshold":  "THD_1001_1",
		},
		APIOpts: map[string]any{utils.OptsActionsProfileIDs: []string{profileID}},
	}
	var reply string
	if err := aS.V1ExecuteActions(ctx, ev, &reply); err != nil || reply != utils.OK {
		t.Fatalf("ExecuteActions: reply %q, err %v", reply, err)
	}
	slices.Sort(resetIDs)
	want := []string{
		"THD_1001_1",
		"THD_1001_DAILY_0",
		"THD_1001_DAILY_1",
		"THD_1001_DAILY_2",
	}
	if !slices.Equal(resetIDs, want) {
		t.Errorf("first reset: got %v, want %v", resetIDs, want)
	}

	// configured targets were removed on the first run
	resetIDs = nil
	ev.Event["Period"] = "MONTHLY"
	ev.Event["LinkedThreshold"] = "THD_1001:EXTRA"
	if err := aS.V1ExecuteActions(ctx, ev, &reply); err != nil || reply != utils.OK {
		t.Fatalf("ExecuteActions: reply %q, err %v", reply, err)
	}
	slices.Sort(resetIDs)
	want = []string{
		"THD_1001:EXTRA",
		"THD_1001_MONTHLY_1",
	}
	if !slices.Equal(resetIDs, want) {
		t.Errorf("second reset: got %v, want %v", resetIDs, want)
	}
}

func TestActionsExecuteActionsResetSQ(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	cfg.ActionSCfg().Conns[utils.MetaStats] = []*config.DynamicConns{{ConnIDs: []string{utils.ConcatenatedKey(utils.MetaInternal, utils.MetaStats)}}}
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltrs := engine.NewFilterS(cfg, nil, dm)

	expArgs := &utils.TenantIDWithAPIOpts{
		TenantID: &utils.TenantID{
			Tenant: "cgrates.org",
			ID:     "SQ_ID",
		},
		APIOpts: map[string]any{
			utils.OptsActionsProfileIDs: []string{"actPrfID"},
			utils.MetaEventSource:       utils.MetaActions,
		},
	}
	var executed bool
	cc := &mockClientConn{
		calls: map[string]func(ctx context.Context, args any, reply any) error{
			utils.StatSv1ResetStatQueue: func(ctx context.Context, args, reply any) error {
				if !reflect.DeepEqual(args, expArgs) {
					return fmt.Errorf("expected: <%+v>,\nreceived: <%+v>",
						utils.ToJSON(expArgs), utils.ToJSON(args))
				}
				executed = true
				return nil
			},
		},
	}
	rpcInternal := make(chan birpc.ClientConnector, 1)
	rpcInternal <- cc
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	cM.AddInternalConn(utils.ConcatenatedKey(utils.MetaInternal, utils.MetaStats), utils.StatSv1, rpcInternal)

	aS := NewActionS(cfg, cacheS, fltrs, dm, cM)

	// Set ActionProfile
	actPrf := &utils.ActionProfile{
		Tenant: "cgrates.org",
		ID:     "actPrfID",
		Actions: []*utils.APAction{
			{
				ID:   "actID",
				Type: utils.MetaResetStatQueue,
			},
		},
		Targets: map[string]utils.StringSet{
			utils.MetaStats: {
				"SQ_ID": struct{}{},
			},
		},
	}
	if err := dm.SetActionProfile(context.Background(), actPrf, true); err != nil {
		t.Error(err)
	}

	// ExecuteActions with ResetStatQueue
	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "EventExecuteActions",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
		APIOpts: map[string]any{
			utils.OptsActionsProfileIDs: []string{"actPrfID"},
			utils.MetaEventSource:       utils.MetaActions,
		},
	}

	var reply string
	if err := aS.V1ExecuteActions(context.Background(), ev,
		&reply); err != nil {
		t.Error(err)
	} else if reply != utils.OK {
		t.Error("Unexpected reply returned:", reply)
	}

	// Check if ResetStatQueue has been executed
	if !executed {
		t.Errorf("ResetStatQueue hasn't been executed")
	}

	dm.DB()[utils.MetaDefault].Flush(utils.EmptyString)
}

func TestActionsExecuteActionsSetBalance(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	cfg.ActionSCfg().Conns[utils.MetaAccounts] = []*config.DynamicConns{{ConnIDs: []string{utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAccounts)}}}
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltrs := engine.NewFilterS(cfg, nil, dm)

	expArgs := &utils.ArgsActSetBalance{
		Tenant:    "cgrates.org",
		AccountID: "ACC_ID",
		Diktats:   []*utils.BalDiktat{},
		Reset:     true,
		APIOpts: map[string]any{
			utils.MetaEventSource: utils.MetaActions,
		},
	}
	var executed bool
	cc := &mockClientConn{
		calls: map[string]func(ctx context.Context, args any, reply any) error{
			utils.AccountSv1ActionSetBalance: func(ctx context.Context, args, reply any) error {
				if !reflect.DeepEqual(args, expArgs) {
					return fmt.Errorf("expected: <%+v>,\nreceived: <%+v>",
						utils.ToJSON(expArgs), utils.ToJSON(args))
				}
				executed = true
				return nil
			},
		},
	}
	rpcInternal := make(chan birpc.ClientConnector, 1)
	rpcInternal <- cc
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	cM.AddInternalConn(utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAccounts), utils.AccountSv1, rpcInternal)

	aS := NewActionS(cfg, cacheS, fltrs, dm, cM)

	// Set ActionProfile
	actPrf := &utils.ActionProfile{
		Tenant: "cgrates.org",
		ID:     "actPrfID",
		Actions: []*utils.APAction{
			{
				ID:   "actID",
				Type: utils.MetaSetBalance,
			},
		},
		Targets: map[string]utils.StringSet{
			utils.MetaAccounts: {
				"ACC_ID": struct{}{},
			},
		},
	}

	var reply string
	if err := dm.SetActionProfile(context.Background(), actPrf, true); err != nil {
		t.Error(err)
	}

	// ExecuteActions with SetBalance
	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "EventExecuteActions",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
		APIOpts: map[string]any{
			utils.OptsActionsProfileIDs: []string{"actPrfID"},
			utils.MetaEventSource:       utils.MetaActions,
		},
	}

	if err := aS.V1ExecuteActions(context.Background(), ev,
		&reply); err != nil {
		t.Error(err)
	} else if reply != utils.OK {
		t.Error("Unexpected reply returned:", reply)
	}

	// Check if SetBalance has been executed
	if !executed {
		t.Errorf("SetBalance hasn't been executed")
	}

	dm.DB()[utils.MetaDefault].Flush(utils.EmptyString)
}
func TestActionsExecuteActionsAddBalance(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	cfg.ActionSCfg().Conns[utils.MetaAccounts] = []*config.DynamicConns{{ConnIDs: []string{utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAccounts)}}}
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltrs := engine.NewFilterS(cfg, nil, dm)

	expArgs := &utils.ArgsActSetBalance{
		Tenant:    "cgrates.org",
		AccountID: "ACC_ID",
		Diktats:   []*utils.BalDiktat{},
		Reset:     false,
		APIOpts: map[string]any{
			utils.MetaEventSource: utils.MetaActions,
		},
	}
	var executed bool
	cc := &mockClientConn{
		calls: map[string]func(ctx context.Context, args any, reply any) error{
			utils.AccountSv1ActionSetBalance: func(ctx context.Context, args, reply any) error {
				if !reflect.DeepEqual(args, expArgs) {
					return fmt.Errorf("expected: <%+v>,\nreceived: <%+v>",
						utils.ToJSON(expArgs), utils.ToJSON(args))
				}
				executed = true
				return nil
			},
		},
	}
	rpcInternal := make(chan birpc.ClientConnector, 1)
	rpcInternal <- cc
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	cM.AddInternalConn(utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAccounts), utils.AccountSv1, rpcInternal)

	aS := NewActionS(cfg, cacheS, fltrs, dm, cM)

	// Set ActionProfile
	actPrf := &utils.ActionProfile{
		Tenant: "cgrates.org",
		ID:     "actPrfID",
		Actions: []*utils.APAction{
			{
				ID:   "actID",
				Type: utils.MetaAddBalance,
			},
		},
		Targets: map[string]utils.StringSet{
			utils.MetaAccounts: {
				"ACC_ID": struct{}{},
			},
		},
	}

	if err := dm.SetActionProfile(context.Background(), actPrf,
		true); err != nil {
		t.Error(err)
	}

	// ExecuteActions with AddBalance
	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "EventExecuteActions",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
		APIOpts: map[string]any{
			utils.OptsActionsProfileIDs: []string{"actPrfID"},
			utils.MetaEventSource:       utils.MetaThresholds,
		},
	}
	var reply string
	if err := aS.V1ExecuteActions(context.Background(), ev,
		&reply); err != nil {
		t.Error(err)
	} else if reply != utils.OK {
		t.Error("Unexpected reply returned:", reply)
	}

	// Check if AddBalance has been executed
	if !executed {
		t.Errorf("AddBalance hasn't been executed")
	}

	dm.DB()[utils.MetaDefault].Flush(utils.EmptyString)
}

func TestActionsExecuteActionsLog(t *testing.T) {
	tmpLogger := utils.Logger
	defer func() {
		utils.Logger = tmpLogger
	}()
	var buf bytes.Buffer
	utils.Logger = utils.NewStdLoggerWithWriter(&buf, "", 6)

	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltrs := engine.NewFilterS(cfg, nil, dm)

	type actionExport struct {
		actionID string
		eeIDs    []string
	}
	var exports []actionExport
	rpcInternal := make(chan birpc.ClientConnector, 1)
	rpcInternal <- &mockClientConn{
		calls: map[string]func(context.Context, any, any) error{
			utils.EeSv1ProcessEvent: func(_ context.Context, args, _ any) error {
				ev := args.(*utils.CGREventWithEeIDs)
				start := ev.Event[utils.StartTime].(time.Time)
				end := ev.Event[utils.EndTime].(time.Time)
				if start.IsZero() || end.Before(start) ||
					ev.Event[utils.ProcessingTime] != end.Sub(start) {
					t.Errorf("unexpected action timing: %v", ev.Event)
				}
				exports = append(exports, actionExport{
					actionID: ev.Event[utils.ActionID].(string),
					eeIDs:    ev.EeIDs,
				})
				return nil
			},
		},
	}
	connID := utils.ConcatenatedKey(utils.MetaInternal, utils.MetaEEs)
	cfg.ActionSCfg().Conns[utils.MetaEEs] = []*config.DynamicConns{{ConnIDs: []string{connID}}}
	cm := engine.NewConnManager(cfg)
	cm.SetCache(cacheS)
	cm.AddInternalConn(connID, utils.EeSv1, rpcInternal)
	aS := NewActionS(cfg, cacheS, fltrs, dm, cm)

	// Set ActionProfile
	actPrf := &utils.ActionProfile{
		Tenant: "cgrates.org",
		ID:     "actPrfID",
		Actions: []*utils.APAction{
			{
				ID:   "default",
				Type: utils.MetaLog,
			},
			{
				ID:    "selected",
				Type:  utils.MetaLog,
				EeIDs: []string{"ee1", "ee2"},
			},
			{
				ID:    "no_export",
				Type:  utils.MetaLog,
				EeIDs: []string{utils.MetaNone},
			},
		},
	}

	var reply string
	if err := dm.SetActionProfile(context.Background(), actPrf,
		true); err != nil {
		t.Error(err)
	}
	// ExecuteActions with Log
	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "EventExecuteActions",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
		APIOpts: map[string]any{
			utils.OptsActionsProfileIDs: []string{"actPrfID"},
		},
	}

	if err := aS.V1ExecuteActions(context.Background(), ev,
		&reply); err != nil {
		t.Error(err)
	} else if reply != utils.OK {
		t.Error("Unexpected reply returned:", reply)
	}

	want := []actionExport{
		{"default", nil},
		{"selected", []string{"ee1", "ee2"}},
	}
	if !reflect.DeepEqual(exports, want) {
		t.Errorf("action exports: got %v, want %v", exports, want)
	}

	// Check if the log action was executed
	expected := `,"*opts":{"*actionsProfileIDs":["actPrfID"]},"*req":{"Account":"1001"}}`
	if rcv := buf.String(); !strings.Contains(rcv, expected) {
		t.Errorf("Expected log: %s to be included in %s", expected, rcv)
	}

	dm.DB()[utils.MetaDefault].Flush(utils.EmptyString)
}

func TestActionsExecuteActionsLogURs(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	cfg.ActionSCfg().Conns[utils.MetaEEs] = []*config.DynamicConns{{ConnIDs: []string{utils.ConcatenatedKey(utils.MetaInternal, utils.EEs)}}}
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltrs := engine.NewFilterS(cfg, nil, dm)

	// expArgs := &utils.CGREvent{
	// 	Flags: []string{utils.ConcatenatedKey(utils.MetaChargers, utils.FalseStr)}, // do not try to get the chargers for urLog
	// 	CGREvent: *utils.NMAsCGREvent(utils.NewOrderedNavigableMap(), "cgrates.org",
	// 		utils.NestingSep, utils.MapStorage{}),
	// }
	var executed bool
	cc := &mockClientConn{
		calls: map[string]func(ctx context.Context, args any, reply any) error{
			utils.EeSv1ProcessEvent: func(ctx context.Context, args, reply any) error {
				// if !reflect.DeepEqual(args, expArgs) {
				// 	return fmt.Errorf("expected: <%+v>,\nreceived: <%+v>",
				// 		utils.ToJSON(expArgs), utils.ToJSON(args))
				// }
				if args.(*utils.CGREventWithEeIDs).Event[utils.Source] == utils.MetaURLog {
					executed = true
				}
				return nil
			},
		},
	}
	rpcInternal := make(chan birpc.ClientConnector, 1)
	rpcInternal <- cc
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	cM.AddInternalConn(utils.ConcatenatedKey(utils.MetaInternal, utils.EEs), utils.EeSv1, rpcInternal)

	aS := NewActionS(cfg, cacheS, fltrs, dm, cM)

	// Set ActionProfile
	actPrf := &utils.ActionProfile{
		Tenant: "cgrates.org",
		ID:     "actPrfID",
		Actions: []*utils.APAction{
			{
				ID:   "actID",
				Type: utils.MetaURLog,
			},
		},
	}

	var reply string
	if err := dm.SetActionProfile(context.Background(), actPrf,
		true); err != nil {
		t.Error(err)
	}

	// ExecuteActions with URLog
	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "EventExecuteActions",
		Event: map[string]any{
			utils.AccountField: "1001",
			utils.Tenant:       "cgrates.org",
			utils.BalanceType:  utils.MetaConcrete,
			utils.Cost:         0.15,
			utils.ActionType:   utils.MetaTopUp,
		},
		APIOpts: map[string]any{
			utils.OptsActionsProfileIDs: []string{"actPrfID"},
		},
	}

	if err := aS.V1ExecuteActions(context.Background(), ev,
		&reply); err != nil {
		t.Error(err)
	} else if reply != utils.OK {
		t.Error("Unexpected reply returned:", reply)
	}

	// Check if EEs ProcessEvent has been executed
	if !executed {
		t.Errorf("URLog hasn't been executed")
	}

	dm.DB()[utils.MetaDefault].Flush(utils.EmptyString)
}

func TestActionsExecuteActionsRemBalance(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	cfg.ActionSCfg().Conns[utils.MetaAccounts] = []*config.DynamicConns{{ConnIDs: []string{utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAccounts)}}}
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltrs := engine.NewFilterS(cfg, nil, dm)

	expArgs := &utils.ArgsActRemoveBalances{
		Tenant:     "cgrates.org",
		AccountID:  "ACC_ID",
		BalanceIDs: []string{},
		APIOpts: map[string]any{
			utils.MetaEventSource: utils.MetaActions,
		},
	}
	var executed bool
	cc := &mockClientConn{
		calls: map[string]func(ctx context.Context, args any, reply any) error{
			utils.AccountSv1ActionRemoveBalance: func(ctx context.Context, args, reply any) error {
				if !reflect.DeepEqual(args, expArgs) {
					return fmt.Errorf("expected: <%+v>,\nreceived: <%+v>",
						utils.ToJSON(expArgs), utils.ToJSON(args))
				}
				executed = true
				return nil
			},
		},
	}
	rpcInternal := make(chan birpc.ClientConnector, 1)
	rpcInternal <- cc
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	cM.AddInternalConn(utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAccounts), utils.AccountSv1, rpcInternal)

	aS := NewActionS(cfg, cacheS, fltrs, dm, cM)

	// Set ActionProfile
	actPrf := &utils.ActionProfile{
		Tenant: "cgrates.org",
		ID:     "actPrfID",
		Actions: []*utils.APAction{
			{
				ID:   "actID",
				Type: utils.MetaRemBalance,
			},
		},
		Targets: map[string]utils.StringSet{
			utils.MetaAccounts: {
				"ACC_ID": struct{}{},
			},
		},
	}

	var reply string
	if err := dm.SetActionProfile(context.Background(), actPrf,
		true); err != nil {
		t.Error(err)
	}

	// ExecuteActions with RemBalance
	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "EventExecuteActions",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
		APIOpts: map[string]any{
			utils.OptsActionsProfileIDs: []string{"actPrfID"},
		},
	}

	if err := aS.V1ExecuteActions(context.Background(), ev,
		&reply); err != nil {
		t.Error(err)
	} else if reply != utils.OK {
		t.Error("Unexpected reply returned:", reply)
	}

	// Check if RemoveBalance has been executed
	if !executed {
		t.Errorf("RemoveBalance hasn't been executed")
	}

	dm.DB()[utils.MetaDefault].Flush(utils.EmptyString)
}
