//go:build integration
// +build integration

// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package general_tests

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/cgrates/birpc"
	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/sessions"
	"github.com/cgrates/cgrates/utils"
)

var (
	httpSsPCfgPath string
	httpSsPCfgDIR  string
	httpSsPCfg     *config.CGRConfig
	httpSsPRPC     *birpc.Client
	httpSsPClnt    *http.Client // so we can cache the connection

	httpSsPTests = []func(t *testing.T){
		testHttpSsAcInitCfg,
		testHttpSsAcHttpClnt,
		//testHttpSsAcStartEngine,
		testHttpSsAcRPC,
		testHttpSsAcProvisionData,
		testHttpSsAcAuth,
		testHttpSsAutoChargeStart,
		testHttpSsAutoChargeStop,
		//testHttpSsAcSessionUpdate2,
		//testHttpSsAcSessionUpdate3,
		//testHttpSsAcTerminate,
		//testHttpSsAcStopEngine,
	}
)

func TestHttpSessionsAcIt(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaInternal:
		httpSsPCfgDIR = "httpssp_internal"
	case utils.MetaRedis:
		t.SkipNow()
	case utils.MetaMySQL:
		t.SkipNow()
	case utils.MetaMongo:
		t.SkipNow()
	case utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("Unknown Database type")
	}
	for _, stest := range httpSsPTests {
		t.Run(httpSsPCfgDIR, stest)
	}
}

// // Init config first
func testHttpSsAcInitCfg(t *testing.T) {
	var err error
	if err := os.RemoveAll("/tmp/TestHttpSessionsIt/loader/in"); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll("/tmp/TestHttpSessionsIt/loader/in", 0755); err != nil {
		t.Fatal(err)
	}
	httpSsPCfgPath = path.Join(*utils.DataDir, "conf", "samples", httpSsPCfgDIR)
	httpSsPCfg, err = config.NewCGRConfigFromPath(context.Background(), httpSsPCfgPath)
	if err != nil {
		t.Error(err)
	}
}

// Initialize the HttpClient so we can cache it's connections
func testHttpSsAcHttpClnt(t *testing.T) {
	httpSsPClnt = new(http.Client)
}

// // Start CGR Engine
func testHttpSsAcStartEngine(t *testing.T) {
	if _, err := engine.StopStartEngine(httpSsPCfgPath, *utils.WaitRater); err != nil {
		t.Fatal(err)
	}
}

// // Connect RPC client to rater
func testHttpSsAcRPC(t *testing.T) {
	httpSsPRPC = engine.NewRPCClient(t, httpSsPCfg.ListenCfg(), *utils.Encoding) // We connect over JSON so we can also troubleshoot if needed
}

// testHttpSsAcProvisionAccount will take care about data provisioning for the tests
func testHttpSsAcProvisionData(t *testing.T) {
	var reply string
	if err := httpSsPRPC.Call(context.Background(), utils.AdminSv1SetAccount,
		&utils.AccountWithAPIOpts{
			Account: &utils.Account{
				Tenant:    "cgrates.org",
				ID:        "2343000000000123",
				FilterIDs: []string{"*string:~*req.IMSI:2343000000000123"},
				Balances: map[string]*utils.Balance{
					"VOICE1": {
						ID:      "VOICE1",
						Type:    utils.MetaAbstract,
						Weights: utils.DynamicWeights{{Weight: 5}},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(int64(time.Duration(1*time.Millisecond)), 0),
								RecurrentFee: utils.NewDecimal(0, 0)},
						},
						Units: utils.NewDecimal(int64(time.Duration(3*time.Hour)), 0),
					},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("SetAccount: %v", err)
	}
	var acnt utils.Account
	if err := httpSsPRPC.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
		&acnt); err != nil {
		t.Fatalf("GetAccount: %v", err)
	} else if acnt.Balances["VOICE1"].Units.Compare(utils.NewDecimal(int64(time.Duration(3*time.Hour)), 0)) != 0 {
		t.Error(fmt.Sprintf("Received account: %+v", acnt))
	}
}

func testHttpSsAcAuth(t *testing.T) {
	reqUrl := fmt.Sprintf("http://localhost:2080%s?requestType=Authorization&imsi=2343000000000123&sessionID=uuidTestHttpSs",
		httpSsPCfg.HTTPAgentCfg()[0].URL)
	rply, err := httpSsPClnt.Get(reqUrl)
	if err != nil {
		t.Fatal(err)
	}
	eRply := "MaxUsage=10800000000000"
	if rply, err := io.ReadAll(rply.Body); err != nil {
		t.Error(err)
	} else if strings.HasPrefix(string(rply), "Error") {
		t.Errorf("error: <%s>", strings.TrimSuffix(string(rply), "\n"))
	} else if eRply != strings.TrimSuffix(string(rply), "\n") {
		t.Errorf("expecting: %q, received: %q", eRply, rply)
	}
	rply.Body.Close()
	var acnt utils.Account
	if err := httpSsPRPC.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
		&acnt); err != nil {
		t.Fatalf("GetAccount: %v", err)
	} else if acnt.Balances["VOICE1"].Units.Compare(utils.NewDecimal(int64(time.Duration(3*time.Hour)), 0)) != 0 {
		t.Error(fmt.Sprintf("Received account: %+v", acnt))
	}
}

func testHttpSsAutoChargeStart(t *testing.T) {
	reqUrl := fmt.Sprintf("http://localhost:2080%s?requestType=AutoCharge&imsi=2343000000000123&sessionID=uuidtestHttpSsAc&autoChargeInterval=10ms",
		httpSsPCfg.HTTPAgentCfg()[0].URL)
	_, err := httpSsPClnt.Get(reqUrl)
	if err != nil {
		t.Fatal(err)
	}
	/*
		eRply := "MaxUsage=50"
		if rply, err := io.ReadAll(rply.Body); err != nil {
			t.Error(err)
		} else if strings.HasPrefix(string(rply), "Error") {
			t.Errorf("error: <%s>", strings.TrimSuffix(string(rply), "\n"))
		} else if eRply != strings.TrimSuffix(string(rply), "\n") {
			t.Errorf("expecting: %q, received: %q", eRply, rply)
		}
		rply.Body.Close()
		var aSessions []*sessions.ExternalSession
		if err := httpSsPRPC.Call(context.Background(), utils.SessionSv1GetActiveSessions,
			utils.SessionFilter{}, &aSessions); err != nil {
			t.Error(err)
		} else if len(aSessions) != 1 {
			t.Errorf("Unexpected number of sessions received: %+v", aSessions)
		}

		var acnt utils.Account
		if err := httpSsPRPC.Call(context.Background(), utils.AdminSv1GetAccount,
			&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
			&acnt); err != nil {
			t.Fatalf("GetAccount: %v", err)
		} else if acnt.Balances["VOICE1"].Units.Compare(utils.NewDecimalFromFloat64(950)) != 0 {
			t.Error(fmt.Sprintf("Received account: %+v", acnt))
		}
	*/

	time.Sleep(time.Duration(10 * time.Second))
}

func testHttpSsAutoChargeStop(t *testing.T) {
	reqUrl := fmt.Sprintf("http://localhost:2080%s?requestType=AutoCharge&imsi=2343000000000123&sessionID=uuidtestHttpSsAc&autoChargeInterval=0",
		httpSsPCfg.HTTPAgentCfg()[0].URL)
	_, err := httpSsPClnt.Get(reqUrl)
	if err != nil {
		t.Fatal(err)
	}
	/*
		eRply := "MaxUsage=50"
		if rply, err := io.ReadAll(rply.Body); err != nil {
			t.Error(err)
		} else if strings.HasPrefix(string(rply), "Error") {
			t.Errorf("error: <%s>", strings.TrimSuffix(string(rply), "\n"))
		} else if eRply != strings.TrimSuffix(string(rply), "\n") {
			t.Errorf("expecting: %q, received: %q", eRply, rply)
		}
		rply.Body.Close()
		var aSessions []*sessions.ExternalSession
		if err := httpSsPRPC.Call(context.Background(), utils.SessionSv1GetActiveSessions,
			utils.SessionFilter{}, &aSessions); err != nil {
			t.Error(err)
		} else if len(aSessions) != 1 {
			t.Errorf("Unexpected number of sessions received: %+v", aSessions)
		} else if *aSessions[0].InterimUsage != 50 {
			t.Errorf("Unexpected InterimUsage in session: %+v", aSessions[0])
		} else if aSessions[0].UsageAdjustment != nil && *aSessions[0].UsageAdjustment != 0 {
			t.Errorf("Unexpected UsageAdjustment in session: %+v", aSessions[0])
		} else if *aSessions[0].TotalUsage != 90 {
			t.Errorf("Unexpected TotalUsage in session: %+v", aSessions[0])
		}
		var acnt utils.Account
		if err := httpSsPRPC.Call(context.Background(), utils.AdminSv1GetAccount,
			&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
			&acnt); err != nil {
			t.Fatalf("GetAccount: %v", err)
		} else if acnt.Balances["VOICE1"].Units.Compare(utils.NewDecimalFromFloat64(910)) != 0 {
			t.Error(fmt.Sprintf("Received account: %+v", acnt))
		}
	*/
	//time.Sleep(time.Duration(10 * time.Second))
}

func testHttpSsAcSessionUpdate2(t *testing.T) {
	reqUrl := fmt.Sprintf("http://localhost:2080%s?requestType=SessionUpdate&imsi=2343000000000123&sessionID=uuidtestHttpSsAc&usedUnits=60",
		httpSsPCfg.HTTPAgentCfg()[0].URL)
	rply, err := httpSsPClnt.Get(reqUrl)
	if err != nil {
		t.Fatal(err)
	}
	eRply := "MaxUsage=50"
	if rply, err := io.ReadAll(rply.Body); err != nil {
		t.Error(err)
	} else if strings.HasPrefix(string(rply), "Error") {
		t.Errorf("error: <%s>", strings.TrimSuffix(string(rply), "\n"))
	} else if eRply != strings.TrimSuffix(string(rply), "\n") {
		t.Errorf("expecting: %q, received: %q", eRply, rply)
	}
	rply.Body.Close()
	var aSessions []*sessions.ExternalSession
	if err := httpSsPRPC.Call(context.Background(), utils.SessionSv1GetActiveSessions,
		utils.SessionFilter{}, &aSessions); err != nil {
		t.Error(err)
	} else if len(aSessions) != 1 {
		t.Errorf("Unexpected number of sessions received: %+v", aSessions)
	} else if *aSessions[0].InterimUsage != 50 {
		t.Errorf("Unexpected InterimUsage in session: %+v", aSessions[0])
	} else if *aSessions[0].UsageAdjustment != 0 {
		t.Errorf("Unexpected UsageAdjustment in session: %+v", aSessions[0])
	} else if *aSessions[0].TotalUsage != 150 {
		t.Errorf("Unexpected TotalUsage in session: %+v", aSessions[0])
	}
	var acnt utils.Account
	if err := httpSsPRPC.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
		&acnt); err != nil {
		t.Fatalf("GetAccount: %v", err)
	} else if acnt.Balances["DATA1"].Units.Compare(utils.NewDecimalFromFloat64(850)) != 0 {
		t.Error(fmt.Sprintf("Received account: %+v", acnt))
	}
}

func testHttpSsAcSessionUpdate3(t *testing.T) {
	reqUrl := fmt.Sprintf("http://localhost:2080%s?requestType=SessionUpdate&imsi=2343000000000123&sessionID=uuidtestHttpSsAc&usedUnits=30&totalUnits=250",
		httpSsPCfg.HTTPAgentCfg()[0].URL)
	rply, err := httpSsPClnt.Get(reqUrl)
	if err != nil {
		t.Fatal(err)
	}
	eRply := "MaxUsage=170" // difference between active 130 and  and totalUnits of 250 plus the interimUsage of 50
	if rply, err := io.ReadAll(rply.Body); err != nil {
		t.Error(err)
	} else if strings.HasPrefix(string(rply), "Error") {
		t.Errorf("error: <%s>", strings.TrimSuffix(string(rply), "\n"))
	} else if eRply != strings.TrimSuffix(string(rply), "\n") {
		t.Errorf("expecting: %q, received: %q", eRply, rply)
	}
	rply.Body.Close()
	var aSessions []*sessions.ExternalSession
	if err := httpSsPRPC.Call(context.Background(), utils.SessionSv1GetActiveSessions,
		utils.SessionFilter{}, &aSessions); err != nil {
		t.Error(err)
	} else if len(aSessions) != 1 {
		t.Errorf("Unexpected number of sessions received: %+v", aSessions)
	} else if *aSessions[0].InterimUsage != 170 {
		t.Errorf("Unexpected InterimUsage in session: %+v", aSessions[0])
	} else if *aSessions[0].UsageAdjustment != 0 {
		t.Errorf("Unexpected UsageAdjustment in session: %+v", aSessions[0])
	} else if *aSessions[0].TotalUsage != 300 {
		t.Errorf("Unexpected TotalUsage in session: %+v", aSessions[0])
	}
	var acnt utils.Account
	if err := httpSsPRPC.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
		&acnt); err != nil {
		t.Fatalf("GetAccount: %v", err)
	} else if acnt.Balances["DATA1"].Units.Compare(utils.NewDecimalFromFloat64(700)) != 0 {
		t.Error(fmt.Sprintf("Received account: %+v", acnt))
	}
}

// Should correct the last debit, instead of 150000 have only used 100000, total session should be 200.000
func testHttpSsAcTerminate(t *testing.T) {
	reqUrl := fmt.Sprintf("http://localhost:2080%s?requestType=Terminate&imsi=2343000000000123&destination=491239440004&sessionID=uuidtestHttpSsAc&usedUnits=100&totalUnits=200",
		httpSsPCfg.HTTPAgentCfg()[0].URL)
	rply, err := httpSsPClnt.Get(reqUrl)
	if err != nil {
		t.Fatal(err)
	}
	eRply := "MaxUsage=200" // total session usage
	if rply, err := io.ReadAll(rply.Body); err != nil {
		t.Error(err)
	} else if strings.HasPrefix(string(rply), "Error") {
		t.Errorf("error: <%s>", strings.TrimSuffix(string(rply), "\n"))
	} else if eRply != strings.TrimSuffix(string(rply), "\n") {
		t.Errorf("expecting: %q, received: %q", eRply, rply)
	}
	rply.Body.Close()
	var aSessions []*sessions.ExternalSession
	if err := httpSsPRPC.Call(context.Background(), utils.SessionSv1GetActiveSessions,
		utils.SessionFilter{}, &aSessions); err == nil || err.Error() != utils.NotFoundCaps {
		t.Error(err)
	} else if len(aSessions) != 0 {
		t.Errorf("Unexpected number of sessions received: %+v", aSessions)
	}
	var acnt utils.Account
	if err := httpSsPRPC.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
		&acnt); err != nil {
		t.Fatalf("GetAccount: %v", err)
	} else if acnt.Balances["DATA1"].Units.Compare(utils.NewDecimalFromFloat64(800)) != 0 {
		t.Error(fmt.Sprintf("Received account: %+v", acnt))
	}
}

func testHttpSsAcStopEngine(t *testing.T) {
	if err := engine.KillEngine(*utils.WaitRater); err != nil {
		t.Error(err)
	}
}
