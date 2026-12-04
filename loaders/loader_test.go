// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package loaders

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/cgrates/birpc"
	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
	"github.com/cgrates/ltcache"
	"github.com/cgrates/rpcclient"
)

func TestRemoveFromDB(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	dm.SetCache(cacheS)
	for _, lType := range []string{utils.MetaAttributes, utils.MetaResources, utils.MetaFilters, utils.MetaStats,
		utils.MetaThresholds, utils.MetaRoutes, utils.MetaChargers,
		utils.MetaRateProfiles, utils.MetaActionProfiles, utils.MetaAccounts} {
		if err := removeFromDB(context.Background(), dm, lType, true, false, profileTest{utils.Tenant: "cgrates.org", utils.ID: "ID"}); err != utils.ErrNotFound &&
			err != utils.ErrDSPProfileNotFound && err != utils.ErrDSPHostNotFound {
			t.Error(err)
		}
	}
	if err := removeFromDB(context.Background(), dm, utils.MetaRateProfiles, true, true, &utils.RateProfile{Tenant: "cgrates.org", ID: "ID", Rates: map[string]*utils.Rate{"RT1": {}}}); err != utils.ErrNotFound {
		t.Error(err)
	}
	if err := removeFromDB(context.Background(), dm, utils.EmptyString, true, false, profileTest{utils.Tenant: "cgrates.org", utils.ID: "ID"}); err != nil {
		t.Error(err)
	}
}

func testDryRunWithData(lType string, data profile) (string, error) {
	tmpLogger := utils.Logger
	defer func() {
		utils.Logger = tmpLogger
	}()
	var buf bytes.Buffer
	utils.Logger = utils.NewStdLoggerWithWriter(&buf, "", 7)

	err := dryRun(context.Background(), lType, "test", data)
	return buf.String(), err
}

func testDryRun(t *testing.T, lType string) string {
	buf, err := testDryRunWithData(lType, profileTest{
		utils.Tenant: "cgrates.org",
		utils.ID:     "ID",
	})
	if err != nil {
		t.Fatal(lType, err)
	}
	return buf
}

func newOrderNavMap(mp utils.MapStorage) (o *utils.OrderedNavigableMap) {
	o = utils.NewOrderedNavigableMap()
	for k, v := range mp {
		o.SetAsSlice(utils.NewFullPath(k), []*utils.DataNode{utils.NewLeafNode(v)})
	}
	return
}
func TestDryRun(t *testing.T) {
	if expLog, rplyLog := "[INFO] <LoaderS-test> DRY_RUN: AttributeProfile: {\"ID\":\"ID\",\"Tenant\":\"cgrates.org\"}",
		testDryRun(t, utils.MetaAttributes); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}
	if expLog, rplyLog := "[INFO] <LoaderS-test> DRY_RUN: ResourceProfile: {\"ID\":\"ID\",\"Tenant\":\"cgrates.org\"}",
		testDryRun(t, utils.MetaResources); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}

	if rplyLog, err := testDryRunWithData(utils.MetaFilters, &engine.Filter{
		Tenant: "cgrates.org",
		ID:     "ID",
	}); err != nil {
		t.Fatal(err)
	} else if expLog := "[INFO] <LoaderS-test> DRY_RUN: Filter: {\"Tenant\":\"cgrates.org\",\"ID\":\"ID\",\"Rules\":[]}"; !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}

	if expLog, rplyLog := "[INFO] <LoaderS-test> DRY_RUN: StatsQueueProfile: {\"ID\":\"ID\",\"Tenant\":\"cgrates.org\"}",
		testDryRun(t, utils.MetaStats); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}
	if expLog, rplyLog := "[INFO] <LoaderS-test> DRY_RUN: ThresholdProfile: {\"ID\":\"ID\",\"Tenant\":\"cgrates.org\"}",
		testDryRun(t, utils.MetaThresholds); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}
	if expLog, rplyLog := "[INFO] <LoaderS-test> DRY_RUN: RouteProfile: {\"ID\":\"ID\",\"Tenant\":\"cgrates.org\"}",
		testDryRun(t, utils.MetaRoutes); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}
	if expLog, rplyLog := "[INFO] <LoaderS-test> DRY_RUN: ChargerProfile: {\"ID\":\"ID\",\"Tenant\":\"cgrates.org\"}",
		testDryRun(t, utils.MetaChargers); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}

	if expLog, rplyLog := "[INFO] <LoaderS-test> DRY_RUN: RateProfile: {\"ID\":\"ID\",\"Tenant\":\"cgrates.org\"}",
		testDryRun(t, utils.MetaRateProfiles); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}
	if expLog, rplyLog := "[INFO] <LoaderS-test> DRY_RUN: ActionProfile: {\"ID\":\"ID\",\"Tenant\":\"cgrates.org\"}",
		testDryRun(t, utils.MetaActionProfiles); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}
	if expLog, rplyLog := "[INFO] <LoaderS-test> DRY_RUN: Accounts: {\"ID\":\"ID\",\"Tenant\":\"cgrates.org\"}",
		testDryRun(t, utils.MetaAccounts); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}

	expErrMsg := `empty RSRParser in rule: <>`
	if _, err := testDryRunWithData(utils.MetaFilters, &engine.Filter{
		Tenant: "cgrates.org",
		ID:     "ID",
		Rules:  []*engine.FilterRule{{}},
	}); err == nil || err.Error() != expErrMsg {
		t.Errorf("Expected: %v, received: %v", expErrMsg, err)
	}
}

func TestSetToDBWithDBError(t *testing.T) {
	if err := setToDB(context.Background(), nil, utils.MetaAttributes, newProfileFunc(utils.MetaAttributes)(), true, false); err != utils.ErrNoDatabaseConn {
		t.Fatal(err)
	}

	if err := setToDB(context.Background(), nil, utils.MetaResources, newProfileFunc(utils.MetaResources)(), true, false); err != utils.ErrNoDatabaseConn {
		t.Fatal(err)
	}
	if err := setToDB(context.Background(), nil, utils.MetaStats, newProfileFunc(utils.MetaStats)(), true, false); err != utils.ErrNoDatabaseConn {
		t.Fatal(err)
	}
	if err := setToDB(context.Background(), nil, utils.MetaThresholds, newProfileFunc(utils.MetaThresholds)(), true, false); err != utils.ErrNoDatabaseConn {
		t.Fatal(err)
	}

	if err := setToDB(context.Background(), nil, utils.MetaChargers, newProfileFunc(utils.MetaChargers)(), true, false); err != utils.ErrNoDatabaseConn {
		t.Fatal(err)
	}

	if err := setToDB(context.Background(), nil, utils.MetaActionProfiles, newProfileFunc(utils.MetaActionProfiles)(), true, false); err != utils.ErrNoDatabaseConn {
		t.Fatal(err)
	}

	if err := setToDB(context.Background(), nil, utils.MetaFilters, newProfileFunc(utils.MetaFilters)(), true, false); err != utils.ErrNoDatabaseConn {
		t.Fatal(err)
	}
	if err := setToDB(context.Background(), nil, utils.MetaRoutes, newProfileFunc(utils.MetaRoutes)(), true, false); err != utils.ErrNoDatabaseConn {
		t.Fatal(err)
	}

	if err := setToDB(context.Background(), nil, utils.MetaRateProfiles, newProfileFunc(utils.MetaRateProfiles)(), true, false); err != utils.ErrNoDatabaseConn {
		t.Fatal(err)
	}
	if err := setToDB(context.Background(), nil, utils.MetaAccounts, newProfileFunc(utils.MetaAccounts)(), true, false); err != utils.ErrNoDatabaseConn {
		t.Fatal(err)
	}

	expErrMsg := `empty RSRParser in rule: <>`
	if err := setToDB(context.Background(), nil, utils.MetaFilters, &engine.Filter{Rules: []*engine.FilterRule{{Type: "*"}}}, true, false); err == nil || err.Error() != expErrMsg {
		t.Errorf("Expected: %v, received: %v", expErrMsg, err)
	}
}

func TestSetToDB(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	dm.SetCache(cacheS)
	v1 := &utils.AttributeProfile{Tenant: "cgrates.org", ID: "ID"}
	if err := setToDB(context.Background(), dm, utils.MetaAttributes, v1, true, false); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID", true, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(v1, prf) {
		t.Errorf("Expected: %v, received: %v", utils.ToJSON(v1), utils.ToJSON(prf))
	}

	v2 := &utils.ResourceProfile{Tenant: "cgrates.org", ID: "ID"}
	if err := setToDB(context.Background(), dm, utils.MetaResources, v2, true, false); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetResourceProfile(context.Background(), "cgrates.org", "ID", true, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(v2, prf) {
		t.Errorf("Expected: %v, received: %v", utils.ToJSON(v2), utils.ToJSON(prf))
	}

	v3 := &utils.StatQueueProfile{Tenant: "cgrates.org", ID: "ID"}
	if err := setToDB(context.Background(), dm, utils.MetaStats, v3, true, false); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetStatQueueProfile(context.Background(), "cgrates.org", "ID", true, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(v3, prf) {
		t.Errorf("Expected: %v, received: %v", utils.ToJSON(v3), utils.ToJSON(prf))
	}

	v4 := &utils.ThresholdProfile{Tenant: "cgrates.org", ID: "ID"}
	if err := setToDB(context.Background(), dm, utils.MetaThresholds, v4, true, false); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetThresholdProfile(context.Background(), "cgrates.org", "ID", true, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(v4, prf) {
		t.Errorf("Expected: %v, received: %v", utils.ToJSON(v4), utils.ToJSON(prf))
	}

	v5 := &utils.ChargerProfile{Tenant: "cgrates.org", ID: "ID"}
	if err := setToDB(context.Background(), dm, utils.MetaChargers, v5, true, false); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetChargerProfile(context.Background(), "cgrates.org", "ID", true, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(v5, prf) {
		t.Errorf("Expected: %v, received: %v", utils.ToJSON(v5), utils.ToJSON(prf))
	}

	v7 := &utils.ActionProfile{Tenant: "cgrates.org", ID: "ID", Targets: map[string]utils.StringSet{}}
	if err := setToDB(context.Background(), dm, utils.MetaActionProfiles, v7, true, false); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetActionProfile(context.Background(), "cgrates.org", "ID", true, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(v7, prf) {
		t.Errorf("Expected: %v, received: %v", utils.ToJSON(v7), utils.ToJSON(prf))
	}

	v8 := &engine.Filter{Tenant: "cgrates.org", ID: "ID", Rules: make([]*engine.FilterRule, 0)}
	v8.Compile()
	if err := setToDB(context.Background(), dm, utils.MetaFilters, v8, true, false); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetFilter(context.Background(), "cgrates.org", "ID", true, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(v8, prf) {
		t.Errorf("Expected: %v, received: %v", utils.ToJSON(v8), utils.ToJSON(prf))
	}

	v9 := &utils.RouteProfile{Tenant: "cgrates.org", ID: "ID"}
	if err := setToDB(context.Background(), dm, utils.MetaRoutes, v9, true, false); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetRouteProfile(context.Background(), "cgrates.org", "ID", true, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(v9, prf) {
		t.Errorf("Expected: %v, received: %v", utils.ToJSON(v9), utils.ToJSON(prf))
	}

	v11 := &utils.RateProfile{Tenant: "cgrates.org", ID: "ID", Rates: map[string]*utils.Rate{}, MinCost: utils.NewDecimal(0, 0), MaxCost: utils.NewDecimal(0, 0)}
	if err := setToDB(context.Background(), dm, utils.MetaRateProfiles, v11, true, false); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetRateProfile(context.Background(), "cgrates.org", "ID", true, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(v11, prf) {
		t.Errorf("Expected: %v, received: %v", utils.ToJSON(v11), utils.ToJSON(prf))
	}

	v12 := &utils.Account{Tenant: "cgrates.org", ID: "ID", Balances: map[string]*utils.Balance{}, Opts: make(map[string]any)}
	if err := setToDB(context.Background(), dm, utils.MetaAccounts, v12, true, false); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetAccount(context.Background(), "cgrates.org", "ID"); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(v12, prf) {
		t.Errorf("Expected: %v, received: %v", utils.ToJSON(v12), utils.ToJSON(prf))
	}

	v13 := &utils.RateProfile{Tenant: "cgrates.org", ID: "ID", Rates: map[string]*utils.Rate{}, MinCost: utils.NewDecimal(0, 0), MaxCost: utils.NewDecimal(0, 0)}
	if err := setToDB(context.Background(), dm, utils.MetaRateProfiles, v13, true, true); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetRateProfile(context.Background(), "cgrates.org", "ID", true, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(v13, prf) {
		t.Errorf("Expected: %v, received: %v", utils.ToJSON(v13), utils.ToJSON(prf))
	}
}

func TestLoaderProcess(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, cM, locker)
	dm.SetCache(cacheS)
	fS := engine.NewFilterS(cfg, cM, dm)
	cache := map[string]*ltcache.Cache{}
	for k, cfg := range cfg.LoaderCfg()[0].Cache {
		cache[k] = ltcache.NewCache(cfg.Limit, cfg.TTL, cfg.StaticTTL, nil, nil)
	}
	ld := newLoader(cfg, cfg.LoaderCfg()[0], dm, cache, fS, cM, nil, locker)
	expLd := &loader{
		cfg:       cfg,
		ldrCfg:    cfg.LoaderCfg()[0],
		dm:        dm,
		filterS:   fS,
		connMgr:   cM,
		dataCache: cache,
		locker:    newLoaderLocker(cfg.LoaderCfg()[0].GetLockFilePath(), cfg.LoaderCfg()[0].ID, locker),
	}
	if !reflect.DeepEqual(expLd, ld) {
		t.Errorf("Expected: %+v, received: %+v", expLd, ld)
	}

	expErrMsg := `unsupported loader action: <"notSupported">`
	if err := ld.process(context.Background(), nil, utils.MetaAttributes, "notSupported",
		map[string]any{utils.MetaCache: utils.MetaNone}, true, false); err == nil || err.Error() != expErrMsg {
		t.Errorf("Expected: %v, received: %v", expErrMsg, err)
	}

	if err := ld.process(context.Background(), nil, utils.MetaAttributes, utils.MetaParse,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, false); err != nil {
		t.Error(err)
	}

	tmpLogger := utils.Logger
	defer func() {
		utils.Logger = tmpLogger
	}()
	var buf bytes.Buffer
	utils.Logger = utils.NewStdLoggerWithWriter(&buf, "", 7)

	if err := ld.process(context.Background(), profileTest{utils.Tenant: "cgrates.org", utils.ID: "ID"}, utils.MetaAttributes, utils.MetaDryRun,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, false); err != nil {
		t.Error(err)
	}

	if expLog, rplyLog := "[INFO] <LoaderS-*default> DRY_RUN: AttributeProfile: {\"ID\":\"ID\",\"Tenant\":\"cgrates.org\"}",
		buf.String(); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}

	v1 := &utils.AttributeProfile{Tenant: "cgrates.org", ID: "ID"}
	if err := ld.process(context.Background(), v1, utils.MetaAttributes, utils.MetaStore,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, false); err != nil {
		t.Error(err)
	}
	if prf, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID", true, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(v1, prf) {
		t.Errorf("Expected: %v, received: %v", utils.ToJSON(v1), utils.ToJSON(prf))
	}
	if err := ld.process(context.Background(), v1, utils.MetaAttributes, utils.MetaRemove,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, false); err != nil {
		t.Error(err)
	}
	if _, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != utils.ErrNotFound {
		t.Fatal(err)
	}
	if err := ld.process(context.Background(), v1, utils.MetaAttributes, utils.MetaRemove,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, false); !errors.Is(err, utils.ErrNotFound) {
		t.Errorf("second removal returned %v, want wrapped %v", err, utils.ErrNotFound)
	} else if want := "*remove *attributes <cgrates.org:ID>: NOT_FOUND"; err.Error() != want {
		t.Errorf("second removal returned %q, want %q", err, want)
	}
}

func TestLoaderStoreRemove(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	loaderCfg := cfg.LoaderCfg()[0]
	loaderCfg.Enabled = true
	loaderCfg.LockFilePath = utils.MetaMemory
	loaderCfg.TpInDir = t.TempDir()
	loaderCfg.TpOutDir = ""
	loaderCfg.Action = utils.MetaStore
	loaderCfg.Opts.Cache = utils.MetaNone

	data := make([]*config.LoaderDataType, 0, 2)
	for _, dataType := range loaderCfg.Data {
		if dataType.Type == utils.MetaFilters || dataType.Type == utils.MetaResources {
			data = append(data, dataType)
		}
	}
	if len(data) != 2 {
		t.Fatalf("found %d filter/resource data types, want 2", len(data))
	}
	loaderCfg.Data = data

	if err := os.WriteFile(path.Join(loaderCfg.TpInDir, utils.FiltersCsv),
		[]byte("cgrates.org,FLTR_RES,*string,~*req.Account,1001\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path.Join(loaderCfg.TpInDir, utils.ResourcesCsv),
		[]byte("cgrates.org,RES,FLTR_RES,;10,1m,1,,false,false,\n"), 0644); err != nil {
		t.Fatal(err)
	}

	locker := engine.NewLocker(cfg)
	cache := engine.NewCacheS(cfg, nil, nil, nil, locker)
	connMgr := engine.NewConnManager(cfg)
	connMgr.SetCache(cache)
	internalDB, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Fatal(err)
	}
	dbConn := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: internalDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbConn, cfg, connMgr, locker)
	dm.SetCache(cache)
	filters := engine.NewFilterS(cfg, connMgr, dm)
	loader := NewLoaderS(cfg, dm, filters, connMgr, locker)
	args := &ArgsProcessFolder{APIOpts: map[string]any{
		utils.MetaCache:       utils.MetaNone,
		utils.MetaForceLock:   true,
		utils.MetaStopOnError: true,
		utils.MetaWithIndex:   true,
	}}

	var reply map[string]int
	if err := loader.V1Run(context.Background(), args, &reply); err != nil {
		t.Fatal(err)
	}
	if _, err := dm.GetResourceProfile(context.Background(), utils.CGRateSorg, "RES",
		false, false, utils.NonTransactional); err != nil {
		t.Fatal(err)
	}
	if _, err := dm.GetFilter(context.Background(), utils.CGRateSorg, "FLTR_RES",
		false, false, utils.NonTransactional); err != nil {
		t.Fatal(err)
	}

	loaderCfg.Action = utils.MetaRemove
	if err := loader.V1Run(context.Background(), args, &reply); err != nil {
		t.Fatal(err)
	}
	if _, err := dm.GetResourceProfile(context.Background(), utils.CGRateSorg, "RES",
		false, false, utils.NonTransactional); err != utils.ErrNotFound {
		t.Errorf("resource profile removal returned %v, want %v", err, utils.ErrNotFound)
	}
	if _, err := dm.GetResource(context.Background(), utils.CGRateSorg, "RES",
		false, false, utils.NonTransactional); err != utils.ErrNotFound {
		t.Errorf("resource removal returned %v, want %v", err, utils.ErrNotFound)
	}
	if _, err := dm.GetFilter(context.Background(), utils.CGRateSorg, "FLTR_RES",
		false, false, utils.NonTransactional); err != utils.ErrNotFound {
		t.Errorf("filter removal returned %v, want %v", err, utils.ErrNotFound)
	}
}

type ccMock map[string]func(ctx context.Context, args any, reply any) error

func (ccM ccMock) Call(ctx context.Context, serviceMethod string, args any, reply any) (err error) {
	if call, has := ccM[serviceMethod]; has {
		return call(ctx, args, reply)
	}
	return rpcclient.ErrUnsupporteServiceMethod
}

func TestLoaderProcessCallCahe(t *testing.T) {
	var reloadCache, clearCache any
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	connID := utils.ConcatenatedKey(utils.MetaInternal, utils.MetaCache)
	tntID := "cgrates.org:ID"
	iCh := make(chan birpc.ClientConnector, 1)
	iCh <- ccMock{
		utils.CacheSv1ReloadCache: func(_ context.Context, args, _ any) error { reloadCache = args; return nil },
		utils.CacheSv1Clear:       func(_ context.Context, args, _ any) error { clearCache = args; return nil },
	}
	cM.AddInternalConn(connID, utils.CacheSv1, iCh)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, cM, locker)
	dm.SetCache(cacheS)
	fS := engine.NewFilterS(cfg, cM, dm)
	cache := map[string]*ltcache.Cache{}
	for k, cfg := range cfg.LoaderCfg()[0].Cache {
		cache[k] = ltcache.NewCache(cfg.Limit, cfg.TTL, cfg.StaticTTL, nil, nil)
	}
	ld := newLoader(cfg, cfg.LoaderCfg()[0], dm, cache, fS, cM, []string{connID}, locker)
	{
		v := &utils.AttributeProfile{Tenant: "cgrates.org", ID: "ID"}
		if err := ld.process(context.Background(), v, utils.MetaAttributes, utils.MetaStore,
			map[string]any{utils.MetaCache: utils.MetaReload}, true, false); err != nil {
			t.Error(err)
		}
		if prf, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
			t.Fatal(err)
		} else if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
		expReload := &utils.AttrReloadCacheWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			AttributeProfileIDs: []string{tntID}}
		if !reflect.DeepEqual(expReload, reloadCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expReload), utils.ToJSON(reloadCache))
		}
		expClear := &utils.AttrCacheIDsWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			CacheIDs: []string{utils.CacheAttributeFilterIndexes}}
		if !reflect.DeepEqual(expClear, clearCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expClear), utils.ToJSON(clearCache))
		}
	}
	{
		v := &utils.ResourceProfile{Tenant: "cgrates.org", ID: "ID"}
		if err := ld.process(context.Background(), v, utils.MetaResources, utils.MetaStore,
			map[string]any{utils.MetaCache: utils.MetaReload}, true, false); err != nil {
			t.Error(err)
		}
		if prf, err := dm.GetResourceProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
			t.Fatal(err)
		} else if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
		expReload := &utils.AttrReloadCacheWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			ResourceProfileIDs: []string{tntID}, ResourceIDs: []string{tntID}}
		if !reflect.DeepEqual(expReload, reloadCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expReload), utils.ToJSON(reloadCache))
		}
		expClear := &utils.AttrCacheIDsWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			CacheIDs: []string{utils.CacheResourceFilterIndexes}}
		if !reflect.DeepEqual(expClear, clearCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expClear), utils.ToJSON(clearCache))
		}
	}
	{
		v := &utils.StatQueueProfile{Tenant: "cgrates.org", ID: "ID"}
		if err := ld.process(context.Background(), v, utils.MetaStats, utils.MetaStore,
			map[string]any{utils.MetaCache: utils.MetaReload}, true, false); err != nil {
			t.Error(err)
		}
		if prf, err := dm.GetStatQueueProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
			t.Fatal(err)
		} else if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
		expReload := &utils.AttrReloadCacheWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			StatsQueueProfileIDs: []string{tntID}, StatsQueueIDs: []string{tntID}}
		if !reflect.DeepEqual(expReload, reloadCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expReload), utils.ToJSON(reloadCache))
		}
		expClear := &utils.AttrCacheIDsWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			CacheIDs: []string{utils.CacheStatFilterIndexes}}
		if !reflect.DeepEqual(expClear, clearCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expClear), utils.ToJSON(clearCache))
		}
	}

	{
		v := &utils.ThresholdProfile{Tenant: "cgrates.org", ID: "ID"}
		if err := ld.process(context.Background(), v, utils.MetaThresholds, utils.MetaStore,
			map[string]any{utils.MetaCache: utils.MetaReload}, true, false); err != nil {
			t.Error(err)
		}
		if prf, err := dm.GetThresholdProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
			t.Fatal(err)
		} else if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
		expReload := &utils.AttrReloadCacheWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			ThresholdProfileIDs: []string{tntID}, ThresholdIDs: []string{tntID}}
		if !reflect.DeepEqual(expReload, reloadCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expReload), utils.ToJSON(reloadCache))
		}
		expClear := &utils.AttrCacheIDsWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			CacheIDs: []string{utils.CacheThresholdFilterIndexes}}
		if !reflect.DeepEqual(expClear, clearCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expClear), utils.ToJSON(clearCache))
		}
	}

	{
		v := &utils.RouteProfile{Tenant: "cgrates.org", ID: "ID"}
		if err := ld.process(context.Background(), v, utils.MetaRoutes, utils.MetaStore,
			map[string]any{utils.MetaCache: utils.MetaReload}, true, false); err != nil {
			t.Error(err)
		}
		if prf, err := dm.GetRouteProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
			t.Fatal(err)
		} else if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
		expReload := &utils.AttrReloadCacheWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			RouteProfileIDs: []string{tntID}}
		if !reflect.DeepEqual(expReload, reloadCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expReload), utils.ToJSON(reloadCache))
		}
		expClear := &utils.AttrCacheIDsWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			CacheIDs: []string{utils.CacheRouteFilterIndexes}}
		if !reflect.DeepEqual(expClear, clearCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expClear), utils.ToJSON(clearCache))
		}
	}

	{
		v := &utils.ChargerProfile{Tenant: "cgrates.org", ID: "ID"}
		if err := ld.process(context.Background(), v, utils.MetaChargers, utils.MetaStore,
			map[string]any{utils.MetaCache: utils.MetaReload}, true, false); err != nil {
			t.Error(err)
		}
		if prf, err := dm.GetChargerProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
			t.Fatal(err)
		} else if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
		expReload := &utils.AttrReloadCacheWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			ChargerProfileIDs: []string{tntID}}
		if !reflect.DeepEqual(expReload, reloadCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expReload), utils.ToJSON(reloadCache))
		}
		expClear := &utils.AttrCacheIDsWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			CacheIDs: []string{utils.CacheChargerFilterIndexes}}
		if !reflect.DeepEqual(expClear, clearCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expClear), utils.ToJSON(clearCache))
		}
	}

	{
		v := &utils.RateProfile{Tenant: "cgrates.org", ID: "ID", Rates: map[string]*utils.Rate{}, MinCost: utils.NewDecimal(0, 0), MaxCost: utils.NewDecimal(0, 0)}
		if err := ld.process(context.Background(), v, utils.MetaRateProfiles, utils.MetaStore,
			map[string]any{utils.MetaCache: utils.MetaReload}, true, false); err != nil {
			t.Error(err)
		}
		if prf, err := dm.GetRateProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
			t.Fatal(err)
		} else if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
		expReload := &utils.AttrReloadCacheWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			RateProfileIDs: []string{tntID}}
		if !reflect.DeepEqual(expReload, reloadCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expReload), utils.ToJSON(reloadCache))
		}
		expClear := &utils.AttrCacheIDsWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			CacheIDs: []string{utils.CacheRateProfilesFilterIndexes, utils.CacheRateFilterIndexes}}
		if !reflect.DeepEqual(expClear, clearCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expClear), utils.ToJSON(clearCache))
		}
	}

	{
		v := &utils.ActionProfile{Tenant: "cgrates.org", ID: "ID", Targets: map[string]utils.StringSet{}}
		if err := ld.process(context.Background(), v, utils.MetaActionProfiles, utils.MetaStore,
			map[string]any{utils.MetaCache: utils.MetaReload}, true, false); err != nil {
			t.Error(err)
		}
		if prf, err := dm.GetActionProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
			t.Fatal(err)
		} else if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
		expReload := &utils.AttrReloadCacheWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			ActionProfileIDs: []string{tntID}}
		if !reflect.DeepEqual(expReload, reloadCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expReload), utils.ToJSON(reloadCache))
		}
		expClear := &utils.AttrCacheIDsWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			CacheIDs: []string{utils.CacheActionProfiles, utils.CacheActionProfilesFilterIndexes}}
		if !reflect.DeepEqual(expClear, clearCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expClear), utils.ToJSON(clearCache))
		}
	}

	reloadCache, clearCache = nil, nil

	{
		v := &engine.Filter{Tenant: "cgrates.org", ID: "ID", Rules: make([]*engine.FilterRule, 0)}
		if err := ld.process(context.Background(), v, utils.MetaFilters, utils.MetaStore,
			map[string]any{utils.MetaCache: utils.MetaReload}, true, false); err != nil {
			t.Error(err)
		}
		if prf, err := dm.GetFilter(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
			t.Fatal(err)
		} else if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
		exp := &utils.AttrReloadCacheWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
			FilterIDs: []string{tntID}}
		if !reflect.DeepEqual(exp, reloadCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(exp), utils.ToJSON(reloadCache))
		}
		if !reflect.DeepEqual(nil, clearCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(nil), utils.ToJSON(clearCache))
		}
	}

	reloadCache, clearCache = nil, nil

	{
		v := &utils.Account{Tenant: "cgrates.org", ID: "ID", Balances: map[string]*utils.Balance{}, Opts: make(map[string]any)}
		if err := ld.process(context.Background(), v, utils.MetaAccounts, utils.MetaStore,
			map[string]any{utils.MetaCache: utils.MetaReload}, true, false); err != nil {
			t.Error(err)
		}
		if prf, err := dm.GetAccount(context.Background(), "cgrates.org", "ID"); err != nil {
			t.Fatal(err)
		} else if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
		expReload := &utils.AttrReloadCacheWithAPIOpts{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
		}
		if !reflect.DeepEqual(expReload, reloadCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expReload), utils.ToJSON(reloadCache))
		}
		expClear := &utils.AttrCacheIDsWithAPIOpts{
			CacheIDs: []string{utils.CacheAccounts, utils.CacheAccountsFilterIndexes},
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaReload,
				utils.MetaEventSource: utils.MetaCaches,
			},
		}
		if !reflect.DeepEqual(expClear, clearCache) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(expClear), utils.ToJSON(clearCache))
		}
	}
}

func TestLoaderProcessData(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, cM, locker)
	dm.SetCache(cacheS)
	fS := engine.NewFilterS(cfg, cM, dm)
	cache := map[string]*ltcache.Cache{}
	for k, cfg := range cfg.LoaderCfg()[0].Cache {
		cache[k] = ltcache.NewCache(cfg.Limit, cfg.TTL, cfg.StaticTTL, nil, nil)
	}
	ld := newLoader(cfg, cfg.LoaderCfg()[0], dm, cache, fS, cM, nil, locker)

	fc := []*config.FCTemplate{
		{Path: utils.Tenant, Type: utils.MetaVariable, Value: utils.NewRSRParsersMustCompile("~*req.0", utils.RSRConstSep)},
		{Path: utils.ID, Type: utils.MetaVariable, Value: utils.NewRSRParsersMustCompile("~*req.1", utils.RSRConstSep)},
	}
	for _, f := range fc {
		f.ComputePath()
	}
	if _, err := ld.processData(context.Background(), NewStringCSV(`cgrates.org,ID
cgrates.org,ID2`, utils.CSVSep, -1), fc, utils.MetaAttributes, utils.MetaStore,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, false); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else {
		v := &utils.AttributeProfile{Tenant: "cgrates.org", ID: "ID"}
		if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
	}
	if prf, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID2", false, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else {
		v := &utils.AttributeProfile{Tenant: "cgrates.org", ID: "ID2"}
		if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
	}
}

type mockReader struct{}

func (mockReader) Read([]byte) (int, error) { return 0, utils.ErrNotFound }

func TestLoaderProcessDataErrors(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, cM, locker)
	dm.SetCache(cacheS)
	fS := engine.NewFilterS(cfg, cM, dm)
	cache := map[string]*ltcache.Cache{}
	for k, cfg := range cfg.LoaderCfg()[0].Cache {
		cache[k] = ltcache.NewCache(cfg.Limit, cfg.TTL, cfg.StaticTTL, nil, nil)
	}
	ld := newLoader(cfg, cfg.LoaderCfg()[0], dm, cache, fS, cM, nil, locker)

	fc := []*config.FCTemplate{
		{Filters: []string{"*string"}},
	}
	for _, f := range fc {
		f.ComputePath()
	}
	expErrMsg := "inline parse error for string: <*string>"
	if _, err := ld.processData(context.Background(), NewStringCSV(`cgrates.org,ID
cgrates.org,ID2`, utils.CSVSep, -1), fc, utils.MetaAttributes, utils.MetaStore,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, false); err == nil || err.Error() != expErrMsg {
		t.Errorf("Expected: %q, received: %v", expErrMsg, err)
	}

	fc = []*config.FCTemplate{
		{Path: utils.Tenant, Type: utils.MetaVariable, Value: utils.NewRSRParsersMustCompile("~*req.0", utils.RSRConstSep)},
		{Path: utils.ID, Type: utils.MetaVariable, Value: utils.NewRSRParsersMustCompile("~*req.1", utils.RSRConstSep)},
	}
	for _, f := range fc {
		f.ComputePath()
	}
	expErrMsg = `unsupported loader action: <"notSupported">`
	if _, err := ld.processData(context.Background(), NewStringCSV(`cgrates.org,ID
cgrates.org,ID2`, utils.CSVSep, -1), fc, utils.MetaAttributes, "notSupported",
		map[string]any{utils.MetaCache: utils.MetaNone}, true, false); err == nil || err.Error() != expErrMsg {
		t.Errorf("Expected: %q, received: %v", expErrMsg, err)
	}

	if _, err := ld.processData(context.Background(), &CSVFile{csvRdr: csv.NewReader(mockReader{})}, fc, utils.MetaAttributes, "notSupported",
		map[string]any{utils.MetaCache: utils.MetaNone}, true, false); err != utils.ErrNotFound {
		t.Errorf("Expected: %q, received: %v", utils.ErrNotFound, err)
	}
}

func TestLoaderProcessFileURL(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, cM, locker)
	dm.SetCache(cacheS)
	fS := engine.NewFilterS(cfg, cM, dm)
	cache := map[string]*ltcache.Cache{}
	for k, cfg := range cfg.LoaderCfg()[0].Cache {
		cache[k] = ltcache.NewCache(cfg.Limit, cfg.TTL, cfg.StaticTTL, nil, nil)
	}
	ld := newLoader(cfg, cfg.LoaderCfg()[0], dm, cache, fS, cM, nil, locker)

	fc := []*config.FCTemplate{
		{Path: utils.Tenant, Type: utils.MetaVariable, Value: utils.NewRSRParsersMustCompile("~*req.0", utils.RSRConstSep)},
		{Path: utils.ID, Type: utils.MetaVariable, Value: utils.NewRSRParsersMustCompile("~*req.1", utils.RSRConstSep)},
	}
	for _, f := range fc {
		f.ComputePath()
	}

	mux := http.NewServeMux()
	mux.Handle("/ok/", http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { rw.Write([]byte(`cgrates.org,ID`)) }))
	s := httptest.NewServer(mux)
	defer s.Close()
	runtime.Gosched()

	if _, err := ld.processFile(context.Background(), &config.LoaderDataType{
		Type:     utils.MetaAttributes,
		Filename: utils.AttributesCsv,
		Fields:   fc,
	}, s.URL+"/ok", utils.EmptyString, utils.MetaStore,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, urlProvider{cfg: cfg}); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else {
		v := &utils.AttributeProfile{Tenant: "cgrates.org", ID: "ID"}
		if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
	}

	if _, err := ld.processFile(context.Background(), &config.LoaderDataType{
		Type:     utils.MetaAttributes,
		Filename: utils.AttributesCsv,
		Fields:   fc,
	}, s.URL+"/notFound", utils.EmptyString, utils.MetaStore,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, urlProvider{cfg: cfg}); err != utils.ErrNotFound {
		t.Errorf("Expected: %v, received: %v", utils.ErrNotFound, err)
	}

}

func TestLoaderProcessIFile(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, cM, locker)
	dm.SetCache(cacheS)
	fS := engine.NewFilterS(cfg, cM, dm)
	cache := map[string]*ltcache.Cache{}
	for k, cfg := range cfg.LoaderCfg()[0].Cache {
		cache[k] = ltcache.NewCache(cfg.Limit, cfg.TTL, cfg.StaticTTL, nil, nil)
	}
	fc := []*config.FCTemplate{
		{Path: utils.Tenant, Type: utils.MetaVariable, Value: utils.NewRSRParsersMustCompile("~*req.0", utils.RSRConstSep)},
		{Path: utils.ID, Type: utils.MetaVariable, Value: utils.NewRSRParsersMustCompile("~*req.1", utils.RSRConstSep)},
	}
	for _, f := range fc {
		f.ComputePath()
	}
	tmpIn, err := os.MkdirTemp(utils.EmptyString, "TestLoaderProcessIFileIn")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpIn)
	tmpOut, err := os.MkdirTemp(utils.EmptyString, "TestLoaderProcessIFileOut")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpOut)
	ld := newLoader(cfg, &config.LoaderSCfg{
		ID:       "test",
		Enabled:  true,
		TpInDir:  tmpIn,
		TpOutDir: tmpOut,
		Data: []*config.LoaderDataType{
			{
				Type:     utils.MetaAttributes,
				Filename: utils.AttributesCsv,
				Fields:   fc,
			},
		},
		FieldSeparator: utils.FieldsSep,
		Action:         utils.MetaStore,
		Opts: &config.LoaderSOptsCfg{
			WithIndex: true,
			Cache:     utils.MetaNone,
		},
	}, dm, cache, fS, cM, nil, locker)
	expErrMsg := fmt.Sprintf(`rename %s/Chargers.csv %s/Chargers.csv: no such file or directory`, tmpIn, tmpOut)
	if err := ld.processIFile(utils.ChargersCsv); err == nil || err.Error() != expErrMsg {
		t.Errorf("Expected: %v, received: %v", expErrMsg, err)
	}

	f, err := os.Create(path.Join(tmpIn, utils.AttributesCsv))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`cgrates.org,ID`); err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ld.processIFile(utils.AttributesCsv); err != nil {
		t.Fatal(err)
	}
	if prf, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else {
		v := &utils.AttributeProfile{Tenant: "cgrates.org", ID: "ID"}
		if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
	}

	if _, err := os.Stat(path.Join(tmpIn, utils.AttributesCsv)); err == nil {
		t.Errorf("Expected file to be moved")
	} else if !os.IsNotExist(err) {
		t.Error(err)
	}
	if _, err := os.Stat(path.Join(tmpOut, utils.AttributesCsv)); err != nil {
		t.Errorf("Expected file to be moved")
	}

	ld.locker = loaderLocker{path: path.Join(t.TempDir(), "missing", ".lck")}
	if err := ld.processIFile(utils.AttributesCsv); !os.IsNotExist(err) {
		t.Fatalf("expected not-exist error, got %v", err)
	}
}

func TestLoaderProcessFolder(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, cM, locker)
	dm.SetCache(cacheS)
	fS := engine.NewFilterS(cfg, cM, dm)
	cache := map[string]*ltcache.Cache{}
	for k, cfg := range cfg.LoaderCfg()[0].Cache {
		cache[k] = ltcache.NewCache(cfg.Limit, cfg.TTL, cfg.StaticTTL, nil, nil)
	}
	fc := []*config.FCTemplate{
		{Path: utils.Tenant, Type: utils.MetaVariable, Value: utils.NewRSRParsersMustCompile("~*req.0", utils.RSRConstSep)},
		{Path: utils.ID, Type: utils.MetaVariable, Value: utils.NewRSRParsersMustCompile("~*req.1", utils.RSRConstSep)},
	}
	for _, f := range fc {
		f.ComputePath()
	}
	tmpIn, err := os.MkdirTemp(utils.EmptyString, "TestLoaderProcessFolderIn")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpIn)
	tmpOut, err := os.MkdirTemp(utils.EmptyString, "TestLoaderProcessFolderOut")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpOut)
	ld := newLoader(cfg, &config.LoaderSCfg{
		ID:       "test",
		Enabled:  true,
		TpInDir:  tmpIn,
		TpOutDir: tmpOut,
		Data: []*config.LoaderDataType{
			{
				Type:     utils.MetaAttributes,
				Filename: utils.AttributesCsv,
				Fields:   fc,
			},
		},
		FieldSeparator: utils.FieldsSep,
		Action:         utils.MetaStore,
		Opts: &config.LoaderSOptsCfg{
			WithIndex: true,
			Cache:     utils.MetaNone,
		},
	}, dm, cache, fS, cM, nil, locker)

	f, err := os.Create(path.Join(tmpIn, utils.AttributesCsv))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`cgrates.org,ID`); err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	f, err = os.Create(path.Join(tmpIn, utils.ChargersCsv))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`cgrates.org,ID`); err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ld.processFolder(context.Background(), utils.EmptyString,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, true); err != nil {
		t.Fatal(err)
	}

	if prf, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != nil {
		t.Fatal(err)
	} else {
		v := &utils.AttributeProfile{Tenant: "cgrates.org", ID: "ID"}
		if !reflect.DeepEqual(v, prf) {
			t.Errorf("Expected: %v, received: %v", utils.ToJSON(v), utils.ToJSON(prf))
		}
	}

	if _, err := os.Stat(path.Join(tmpIn, utils.AttributesCsv)); err == nil {
		t.Errorf("Expected file to be moved")
	} else if !os.IsNotExist(err) {
		t.Error(err)
	}
	if _, err := os.Stat(path.Join(tmpOut, utils.AttributesCsv)); err != nil {
		t.Errorf("Expected file to be moved")
	}

	if _, err := os.Stat(path.Join(tmpIn, utils.ChargersCsv)); err == nil {
		t.Errorf("Expected file to be moved")
	} else if !os.IsNotExist(err) {
		t.Error(err)
	}
	if _, err := os.Stat(path.Join(tmpOut, utils.ChargersCsv)); err != nil {
		t.Errorf("Expected file to be moved")
	}

	ld.locker = loaderLocker{path: path.Join(t.TempDir(), "missing", ".lck")}
	if _, err := ld.processFolder(context.Background(), utils.EmptyString,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, true); !os.IsNotExist(err) {
		t.Fatalf("expected not-exist error, got %v", err)
	}

	ld.locker = loaderLocker{}
	ld.ldrCfg.TpInDir = "http://localhost:0"
	expErrMsg := `path:"http://localhost:0/Attributes.csv" is not reachable`
	if _, err := ld.processFolder(context.Background(), utils.EmptyString,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, true); err == nil || err.Error() != expErrMsg {
		t.Errorf("Expected: %v, received: %v", expErrMsg, err)
	}
}

func TestLoaderProcessFolderErrors(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, cM, locker)
	dm.SetCache(cacheS)
	fS := engine.NewFilterS(cfg, cM, dm)
	cache := map[string]*ltcache.Cache{}
	for k, cfg := range cfg.LoaderCfg()[0].Cache {
		cache[k] = ltcache.NewCache(cfg.Limit, cfg.TTL, cfg.StaticTTL, nil, nil)
	}
	fc := []*config.FCTemplate{
		{Filters: []string{"*string"}},
	}
	for _, f := range fc {
		f.ComputePath()
	}
	tmpIn, err := os.MkdirTemp(utils.EmptyString, "TestLoaderProcessFolderErrorsIn")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpIn)
	tmpOut, err := os.MkdirTemp(utils.EmptyString, "TestLoaderProcessFolderErrorsOut")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpOut)
	ld := newLoader(cfg, &config.LoaderSCfg{
		ID:       "test",
		Enabled:  true,
		TpInDir:  tmpIn,
		TpOutDir: tmpOut,
		Data: []*config.LoaderDataType{
			{
				Type:     utils.MetaAttributes,
				Filename: utils.AttributesCsv,
				Fields:   fc,
			},
		},
		FieldSeparator: utils.FieldsSep,
		Action:         utils.MetaStore,
		Opts: &config.LoaderSOptsCfg{
			WithIndex: true,
			Cache:     utils.MetaNone,
		},
	}, dm, cache, fS, cM, nil, locker)

	f, err := os.Create(path.Join(tmpIn, utils.AttributesCsv))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`cgrates.org,ID`); err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	expErrMsg := "inline parse error for string: <*string>"
	if _, err := ld.processFolder(context.Background(), utils.EmptyString,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, true); err == nil || err.Error() != expErrMsg {
		t.Errorf("Expected: %v, received: %v", expErrMsg, err)
	}

	if _, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != utils.ErrNotFound {
		t.Fatal(err)
	}

	if _, err := os.Stat(path.Join(tmpIn, utils.AttributesCsv)); err != nil {
		t.Errorf("Expected file to not be moved because of template error: %v", err)
	}

	tmpLogger := utils.Logger
	defer func() {
		utils.Logger = tmpLogger
	}()
	var buf bytes.Buffer
	utils.Logger = utils.NewStdLoggerWithWriter(&buf, "", 7)

	if _, err := ld.processFolder(context.Background(), utils.EmptyString,
		map[string]any{utils.MetaCache: utils.MetaNone}, true, false); err != nil {
		t.Fatal(err)
	}

	if _, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != utils.ErrNotFound {
		t.Fatal(err)
	}

	if expLog, rplyLog := "<LoaderS-test> loaderType: <*attributes> cannot open files, err: inline parse error for string: <*string>",
		buf.String(); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}
}

func TestLoaderMoveUnprocessedFilesErrors(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	ld := newLoader(cfg, &config.LoaderSCfg{
		ID:      "test",
		Enabled: true,
		TpInDir: "notAFolder",
	}, nil, nil, nil, nil, nil, engine.NewLocker(cfg))

	expErrMsg := "open notAFolder: no such file or directory"
	if err := ld.moveUnprocessedFiles(ld.ldrCfg.TpInDir); err == nil || err.Error() != expErrMsg {
		t.Errorf("Expected: %v, received: %v", expErrMsg, err)
	}
	tmpIn, err := os.MkdirTemp(utils.EmptyString, "TestLoaderMoveUnprocessedFilesErrorsIn")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpIn)
	ld.ldrCfg.TpInDir = tmpIn
	ld.ldrCfg.TpOutDir = "notAFolder"
	f, err := os.Create(path.Join(tmpIn, utils.AttributesCsv))
	if err != nil {
		t.Fatal(err)
	}

	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	expErrMsg = fmt.Sprintf("rename %s/Attributes.csv notAFolder/Attributes.csv: no such file or directory", tmpIn)
	if err := ld.moveUnprocessedFiles(ld.ldrCfg.TpInDir); err == nil || err.Error() != expErrMsg {
		t.Errorf("Expected: %v, received: %v", expErrMsg, err)
	}
}

func TestLoaderHandleFolder(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	ld := newLoader(cfg, &config.LoaderSCfg{
		ID:       "test",
		Enabled:  true,
		RunDelay: time.Nanosecond,
		TpInDir:  "/tmp/TestLoaderHandleFolder",
		Opts:     &config.LoaderSOptsCfg{},
	}, nil, nil, nil, nil, nil, engine.NewLocker(cfg))
	ld.locker = loaderLocker{}
	stop := make(chan struct{})
	close(stop)

	tmpLogger := utils.Logger
	defer func() {
		utils.Logger = tmpLogger
	}()
	var buf bytes.Buffer
	utils.Logger = utils.NewStdLoggerWithWriter(&buf, "", 7)

	ld.handleFolder(stop)

	if expLog, rplyLog := "[INFO] <LoaderS-test> stop monitoring path </tmp/TestLoaderHandleFolder>",
		buf.String(); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}
}

func TestLoaderListenAndServe(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	ld := newLoader(cfg, &config.LoaderSCfg{
		ID:       "test",
		Enabled:  true,
		RunDelay: time.Nanosecond,
		TpInDir:  "/tmp/TestLoaderListenAndServe",
		Opts:     &config.LoaderSOptsCfg{},
	}, nil, nil, nil, nil, nil, engine.NewLocker(cfg))
	ld.locker = loaderLocker{}
	stop := make(chan struct{})
	close(stop)

	tmpLogger := utils.Logger
	defer func() {
		utils.Logger = tmpLogger
	}()
	var buf bytes.Buffer
	utils.Logger = utils.NewStdLoggerWithWriter(&buf, "", 7)

	ld.ListenAndServe(stop)
	runtime.Gosched()
	time.Sleep(time.Nanosecond)
	if expLog, rplyLog := "[INFO] Starting <LoaderS-test>",
		buf.String(); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}
}

func TestLoaderListenAndServeI(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	ld := newLoader(cfg, &config.LoaderSCfg{
		ID:       "test",
		Enabled:  true,
		TpInDir:  "/tmp/TestLoaderListenAndServeI",
		RunDelay: -1,
		Opts:     &config.LoaderSOptsCfg{},
	}, nil, nil, nil, nil, nil, engine.NewLocker(cfg))
	ld.locker = loaderLocker{}
	stop := make(chan struct{})
	close(stop)

	tmpLogger := utils.Logger
	defer func() {
		utils.Logger = tmpLogger
	}()
	var buf bytes.Buffer
	utils.Logger = utils.NewStdLoggerWithWriter(&buf, "", 7)

	ld.ListenAndServe(stop)
	runtime.Gosched()
	time.Sleep(time.Nanosecond)
	if expLog, rplyLog := "[INFO] Starting <LoaderS-test>",
		buf.String(); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}
}

func TestLoaderProcessZipErrors(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	cM := engine.NewConnManager(cfg)
	cM.SetCache(cacheS)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, cM, locker)
	dm.SetCache(cacheS)
	fS := engine.NewFilterS(cfg, cM, dm)
	cache := map[string]*ltcache.Cache{}
	for k, cfg := range cfg.LoaderCfg()[0].Cache {
		cache[k] = ltcache.NewCache(cfg.Limit, cfg.TTL, cfg.StaticTTL, nil, nil)
	}
	fc := []*config.FCTemplate{
		{Filters: []string{"*string"}},
	}
	for _, f := range fc {
		f.ComputePath()
	}

	ld := newLoader(cfg, &config.LoaderSCfg{
		ID:       "test",
		Enabled:  true,
		TpInDir:  utils.EmptyString,
		TpOutDir: utils.EmptyString,
		Data: []*config.LoaderDataType{
			{
				Type:     utils.MetaAttributes,
				Filename: utils.AttributesCsv,
				Fields:   fc,
			},
		},
		FieldSeparator: utils.FieldsSep,
		Action:         utils.MetaStore,
		Opts: &config.LoaderSOptsCfg{
			WithIndex: true,
			Cache:     utils.MetaNone,
		},
	}, dm, cache, fS, cM, nil, locker)
	bufz := new(bytes.Buffer)
	w := zip.NewWriter(bufz)
	f, err := w.Create(utils.AttributesCsv)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(`cgrates.org,ID`)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(bufz.Bytes()), int64(bufz.Len()))
	if err != nil {
		t.Fatal(err)
	}

	expErrMsg := "inline parse error for string: <*string>"
	if err := ld.processZip(context.Background(),
		map[string]any{utils.MetaCache: utils.MetaNone}, true, true, r); err == nil || err.Error() != expErrMsg {
		t.Errorf("Expected: %v, received: %v", expErrMsg, err)
	}

	if _, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != utils.ErrNotFound {
		t.Fatal(err)
	}

	tmpLogger := utils.Logger
	defer func() {
		utils.Logger = tmpLogger
	}()
	var buf bytes.Buffer
	utils.Logger = utils.NewStdLoggerWithWriter(&buf, "", 7)
	if err := ld.processZip(context.Background(),
		map[string]any{utils.MetaCache: utils.MetaNone}, true, false, r); err != nil {
		t.Fatal(err)
	}

	if _, err := dm.GetAttributeProfile(context.Background(), "cgrates.org", "ID", false, true, utils.NonTransactional); err != utils.ErrNotFound {
		t.Fatal(err)
	}

	if expLog, rplyLog := "<LoaderS-test> loaderType: <*attributes> cannot open files, err: inline parse error for string: <*string>",
		buf.String(); !strings.Contains(rplyLog, expLog) {
		t.Errorf("Expected %+q, received %+q", expLog, rplyLog)
	}

	ld.locker = loaderLocker{path: path.Join(t.TempDir(), "missing", ".lck")}
	if err := ld.processZip(context.Background(),
		map[string]any{utils.MetaCache: utils.MetaNone}, true, true, r); !os.IsNotExist(err) {
		t.Fatalf("expected not-exist error, got %v", err)
	}

}

func TestSetToDBRateProfileDuplicateSequentialFilterIDs(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Fatal(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	dm.SetCache(cacheS)

	rp := &utils.RateProfile{
		Tenant: "cgrates.org",
		ID:     "RP1",
		FilterIDs: []string{
			"*string:~*req.Account:1001", "*string:~*req.Account:1001",
			"*string:~*req.Subject:1002", "*string:~*req.Subject:1002", "*string:~*req.Subject:1002",
			"*string:~*req.Destination:1001",
		},
		Rates: map[string]*utils.Rate{
			"RT1": {
				ID: "RT1",
				IntervalRates: []*utils.IntervalRate{
					{
						IntervalStart: utils.NewDecimal(0, 0),
						Unit:          utils.NewDecimal(60, 0),
						Increment:     utils.NewDecimal(60, 0),
					},
				},
			},
		},
	}

	if len(rp.FilterIDs) != 6 {
		t.Fatalf("Expected 6 FilterIDs before setToDB, got %d", len(rp.FilterIDs))
	}

	if err := setToDB(context.Background(), dm, utils.MetaRateProfiles, rp, true, false); err != nil {
		t.Fatal(err)
	}

	expectedFilterIDs := []string{
		"*string:~*req.Account:1001",
		"*string:~*req.Subject:1002",
		"*string:~*req.Destination:1001",
	}

	if !reflect.DeepEqual(rp.FilterIDs, expectedFilterIDs) {
		t.Errorf("Expected FilterIDs after setToDB: %v, received: %v", expectedFilterIDs, rp.FilterIDs)
	}

	if len(rp.FilterIDs) != 3 {
		t.Errorf("Expected 3 FilterIDs after compacting, got %d", len(rp.FilterIDs))
	}

	retrieved, err := dm.GetRateProfile(context.Background(), "cgrates.org", "RP1", true, true, utils.NonTransactional)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(retrieved.FilterIDs, expectedFilterIDs) {
		t.Errorf("Expected FilterIDs in DB: %v, received: %v", expectedFilterIDs, retrieved.FilterIDs)
	}
}

func TestSetToDBChargerProfileDuplicateSequentialFilterIDs(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Fatal(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	dm.SetCache(cacheS)

	cp := &utils.ChargerProfile{
		Tenant: "cgrates.org",
		ID:     "cp1",
		FilterIDs: []string{
			"*string:~*req.Account:1001", "*string:~*req.Account:1001",
			"*string:~*req.Subject:1002", "*string:~*req.Subject:1002", "*string:~*req.Subject:1002",
			"*string:~*req.Destination:1001",
		},
		RunID:        "*rated",
		AttributeIDs: []string{"ATTR_TEST"},
		Weights: utils.DynamicWeights{
			{
				Weight: 20,
			},
		},
		Blockers: utils.DynamicBlockers{
			{
				Blocker: false,
			},
		},
	}

	if len(cp.FilterIDs) != 6 {
		t.Fatalf("Expected 6 FilterIDs before setToDB, got %d", len(cp.FilterIDs))
	}

	if err := setToDB(context.Background(), dm, utils.MetaChargers, cp, true, false); err != nil {
		t.Fatal(err)
	}

	expectedFilterIDs := []string{
		"*string:~*req.Account:1001",
		"*string:~*req.Subject:1002",
		"*string:~*req.Destination:1001",
	}

	if !reflect.DeepEqual(cp.FilterIDs, expectedFilterIDs) {
		t.Errorf("Expected FilterIDs after setToDB: %v, received: %v", expectedFilterIDs, cp.FilterIDs)
	}

	if len(cp.FilterIDs) != 3 {
		t.Errorf("Expected 3 FilterIDs after compacting, got %d", len(cp.FilterIDs))
	}

	retrieved, err := dm.GetChargerProfile(
		context.Background(),
		"cgrates.org",
		"cp1",
		true,
		true,
		utils.NonTransactional,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(retrieved.FilterIDs, expectedFilterIDs) {
		t.Errorf("Expected FilterIDs in DB: %v, received: %v", expectedFilterIDs, retrieved.FilterIDs)
	}
}
