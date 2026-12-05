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
	httpSsAcCfgPath       string
	httpSsAcCfgDIR        string
	httpSsAcCfg           *config.CGRConfig
	httpSsAcRPC           *birpc.Client
	httpSsAcClnt          *http.Client   // so we can cache the connection
	httpSsAcRefVoiceUnits *utils.Decimal // So we can check the evolution among tests

	httpSsPTests = []func(t *testing.T){
		testHttpSsAcInitCfg,
		testHttpSsAcHttpClnt,
		testHttpSsAcStartEngine,
		testHttpSsAcRPC,
		testHttpSsAcProvisionData,
		testHttpSsAcAuth,
		testHttpSsAutoChargeStart,
		testHttpSsAutoChargeStop,
		testHttpSsACManualDebit,
		testHttpSsAutoChargeResume,
		testHttpSsAcTerminate,
		testHttpSsAcStopEngine,
	}
)

func TestHttpSessionsAcIt(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaInternal:
		httpSsAcCfgDIR = "httpssp_internal"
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
		t.Run(httpSsAcCfgDIR, stest)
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
	httpSsAcCfgPath = path.Join(*utils.DataDir, "conf", "samples", httpSsAcCfgDIR)
	httpSsAcCfg, err = config.NewCGRConfigFromPath(context.Background(), httpSsAcCfgPath)
	if err != nil {
		t.Error(err)
	}
}

// Initialize the HttpClient so we can cache it's connections
func testHttpSsAcHttpClnt(t *testing.T) {
	httpSsAcClnt = new(http.Client)
}

// // Start CGR Engine
func testHttpSsAcStartEngine(t *testing.T) {
	if _, err := engine.StopStartEngine(httpSsAcCfgPath, *utils.WaitRater); err != nil {
		t.Fatal(err)
	}
}

// // Connect RPC client to rater
func testHttpSsAcRPC(t *testing.T) {
	httpSsAcRPC = engine.NewRPCClient(t, httpSsAcCfg.ListenCfg(), *utils.Encoding) // We connect over JSON so we can also troubleshoot if needed
}

// testHttpSsAcProvisionAccount will take care about data provisioning for the tests
func testHttpSsAcProvisionData(t *testing.T) {
	httpSsAcRefAcnt := &utils.Account{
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
	}
	httpSsAcRefVoiceUnits = httpSsAcRefAcnt.Balances["VOICE1"].Units
	var reply string
	if err := httpSsAcRPC.Call(context.Background(), utils.AdminSv1SetAccount,
		&utils.AccountWithAPIOpts{
			Account: httpSsAcRefAcnt,
		},
		&reply); err != nil {
		t.Fatalf("SetAccount: %v", err)
	}
	var acnt utils.Account
	if err := httpSsAcRPC.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
		&acnt); err != nil {
		t.Fatalf("GetAccount: %v", err)
	} else if acnt.Balances["VOICE1"].Units.Compare(httpSsAcRefVoiceUnits) != 0 {
		t.Error(fmt.Sprintf("Received account: %+v", acnt))
	}
}

func testHttpSsAcAuth(t *testing.T) {
	reqUrl := fmt.Sprintf("http://localhost:2080%s?requestType=Authorization&imsi=2343000000000123&sessionID=uuidTestHttpSs",
		httpSsAcCfg.HTTPAgentCfg()[0].URL)
	rply, err := httpSsAcClnt.Get(reqUrl)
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
	if err := httpSsAcRPC.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
		&acnt); err != nil {
		t.Fatalf("GetAccount: %v", err)
	} else if acnt.Balances["VOICE1"].Units.Compare(httpSsAcRefVoiceUnits) != 0 {
		t.Error(fmt.Sprintf("Received account: %+v", acnt))
	}
}

func testHttpSsAutoChargeStart(t *testing.T) {
	reqUrl := fmt.Sprintf("http://localhost:2080%s?requestType=AutoCharge&imsi=2343000000000123&sessionID=uuidtestHttpSsAc&autoChargeInterval=10ms",
		httpSsAcCfg.HTTPAgentCfg()[0].URL)
	rply, err := httpSsAcClnt.Get(reqUrl)
	if err != nil {
		t.Fatal(err)
	}

	eRply := ""
	if rply, err := io.ReadAll(rply.Body); err != nil {
		t.Error(err)
	} else if strings.HasPrefix(string(rply), "Error") {
		t.Errorf("error: <%s>", strings.TrimSuffix(string(rply), "\n"))
	} else if eRply != strings.TrimSuffix(string(rply), "\n") {
		t.Errorf("expecting: %q, received: %q", eRply, rply)
	}
	rply.Body.Close()
	time.Sleep(time.Duration(time.Millisecond))

	// Make sure teh TotalUsage and AutoChargeInterval are properly operated
	var aSessions []*sessions.ExternalSession
	if err := httpSsAcRPC.Call(context.Background(), utils.SessionSv1GetActiveSessions,
		utils.SessionFilter{}, &aSessions); err != nil {
		t.Error(err)
	} else if len(aSessions) != 1 {
		t.Errorf("Unexpected number of sessions received: %+v", aSessions)
	} else if *aSessions[0].TotalUsage < int64(10*time.Duration(time.Millisecond)) {
		t.Errorf("Unexpected TotalUsage in session: %+v", aSessions[0])
	} else if aSessions[0].AutoChargeInterval != time.Duration(10*time.Millisecond) {
		t.Errorf("Unexpected AutoChargeInterval in session: %+v", aSessions[0])
	}
}

func testHttpSsAutoChargeStop(t *testing.T) {
	reqUrl := fmt.Sprintf("http://localhost:2080%s?requestType=AutoCharge&imsi=2343000000000123&sessionID=uuidtestHttpSsAc&autoChargeInterval=0",
		httpSsAcCfg.HTTPAgentCfg()[0].URL)
	rply, err := httpSsAcClnt.Get(reqUrl)
	if err != nil {
		t.Fatal(err)
	}

	eRply := ""
	if rply, err := io.ReadAll(rply.Body); err != nil {
		t.Error(err)
	} else if strings.HasPrefix(string(rply), "Error") {
		t.Errorf("error: <%s>", strings.TrimSuffix(string(rply), "\n"))
	} else if eRply != strings.TrimSuffix(string(rply), "\n") {
		t.Errorf("expecting: %q, received: %q", eRply, rply)
	}
	rply.Body.Close()
	// Make sure teh TotalUsage and AutoChargeInterval are properly operated
	var aSessions []*sessions.ExternalSession
	if err := httpSsAcRPC.Call(context.Background(), utils.SessionSv1GetActiveSessions,
		utils.SessionFilter{}, &aSessions); err != nil {
		t.Error(err)
	} else if len(aSessions) != 1 {
		t.Errorf("Unexpected number of sessions received: %+v", aSessions)
	} else if *aSessions[0].TotalUsage < int64(10*time.Duration(time.Millisecond)) {
		t.Errorf("Unexpected TotalUsage in session: %+v", aSessions[0])
	} else if aSessions[0].AutoChargeInterval != time.Duration(0) {
		t.Errorf("Unexpected AutoChargeInterval in session: %+v", aSessions[0])
	}
	// Make sure the balance was properly deducted from account
	var acnt utils.Account
	if err := httpSsAcRPC.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
		&acnt); err != nil {
		t.Fatalf("GetAccount: %v", err)
	} else if acnt.Balances["VOICE1"].Units.Compare(
		utils.SubstractDecimal(httpSsAcRefVoiceUnits,
			utils.NewDecimal(*aSessions[0].TotalUsage, 0))) != 0 {
		t.Error(fmt.Sprintf("Received account: %+v", acnt))
	} else {
		httpSsAcRefVoiceUnits = acnt.Balances["VOICE1"].Units
	}

}

func testHttpSsACManualDebit(t *testing.T) {
	reqUrl := fmt.Sprintf("http://localhost:2080%s?requestType=ManualDebit&imsi=2343000000000123&sessionID=uuidtestHttpSsAc&interimUsage=10s",
		httpSsAcCfg.HTTPAgentCfg()[0].URL)
	rply, err := httpSsAcClnt.Get(reqUrl)
	if err != nil {
		t.Fatal(err)
	}

	eRply := "MaxUsage=10"
	if rply, err := io.ReadAll(rply.Body); err != nil {
		t.Error(err)
	} else if strings.HasPrefix(string(rply), "Error") {
		t.Errorf("error: <%s>", strings.TrimSuffix(string(rply), "\n"))
	} else if eRply != strings.TrimSuffix(string(rply), "\n") {
		t.Errorf("expecting: %q, received: %q", eRply, rply)
	}
	rply.Body.Close()
	// Make sure the TotalUsage and AutoChargeInterval are properly operated
	var aSessions []*sessions.ExternalSession
	if err := httpSsAcRPC.Call(context.Background(), utils.SessionSv1GetActiveSessions,
		utils.SessionFilter{}, &aSessions); err != nil {
		t.Error(err)
	} else if len(aSessions) != 1 {
		t.Errorf("Unexpected number of sessions received: %+v", aSessions)
	} else if *aSessions[0].TotalUsage < int64(10*time.Duration(time.Second)) {
		t.Errorf("Unexpected TotalUsage in session: %+v", aSessions[0])
	} else if aSessions[0].AutoChargeInterval != time.Duration(0) {
		t.Errorf("Unexpected AutoChargeInterval in session: %+v", aSessions[0])
	}
	// Make sure the balance was properly deducted from account
	var acnt utils.Account
	if err := httpSsAcRPC.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
		&acnt); err != nil {
		t.Fatalf("GetAccount: %v", err)
	} else if acnt.Balances["VOICE1"].Units.Compare(
		utils.SubstractDecimal(httpSsAcRefVoiceUnits,
			utils.NewDecimal(int64(10*time.Second), 0))) != 0 {
		t.Error(fmt.Sprintf("Received account: %+v", acnt))
	} else {
		httpSsAcRefVoiceUnits = acnt.Balances["VOICE1"].Units
	}

}

func testHttpSsAutoChargeResume(t *testing.T) {
	reqUrl := fmt.Sprintf("http://localhost:2080%s?requestType=AutoCharge&imsi=2343000000000123&sessionID=uuidtestHttpSsAc&autoChargeInterval=20ms",
		httpSsAcCfg.HTTPAgentCfg()[0].URL)
	rply, err := httpSsAcClnt.Get(reqUrl)
	if err != nil {
		t.Fatal(err)
	}

	eRply := ""
	if rply, err := io.ReadAll(rply.Body); err != nil {
		t.Error(err)
	} else if strings.HasPrefix(string(rply), "Error") {
		t.Errorf("error: <%s>", strings.TrimSuffix(string(rply), "\n"))
	} else if eRply != strings.TrimSuffix(string(rply), "\n") {
		t.Errorf("expecting: %q, received: %q", eRply, rply)
	}
	rply.Body.Close()
	time.Sleep(time.Duration(time.Millisecond))

	// Make sure teh TotalUsage and AutoChargeInterval are properly operated
	var aSessions []*sessions.ExternalSession
	if err := httpSsAcRPC.Call(context.Background(), utils.SessionSv1GetActiveSessions,
		utils.SessionFilter{}, &aSessions); err != nil {
		t.Error(err)
	} else if len(aSessions) != 1 {
		t.Errorf("Unexpected number of sessions received: %+v", aSessions)
	} else if *aSessions[0].TotalUsage < int64(10*time.Duration(time.Second)) {
		t.Errorf("Unexpected TotalUsage in session: %+v", aSessions[0])
	} else if aSessions[0].AutoChargeInterval != time.Duration(20*time.Millisecond) {
		t.Errorf("Unexpected AutoChargeInterval in session: %+v", aSessions[0])
	}

	// Make sure the balance was properly deducted from account
	var acnt utils.Account
	if err := httpSsAcRPC.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
		&acnt); err != nil {
		t.Fatalf("GetAccount: %v", err)
	} else if acnt.Balances["VOICE1"].Units.Compare(httpSsAcRefVoiceUnits) == 0 { // Should be different than last time
		t.Error(fmt.Sprintf("Received account: %+v", acnt))
	} else {
		httpSsAcRefVoiceUnits = acnt.Balances["VOICE1"].Units
	}
	time.Sleep(time.Duration(5 * time.Second))
}

// Should correct the last debit, instead of 150000 have only used 100000, total session should be 200.000
func testHttpSsAcTerminate(t *testing.T) {
	reqUrl := fmt.Sprintf("http://localhost:2080%s?requestType=Terminate&imsi=2343000000000123&destination=491239440004&sessionID=uuidtestHttpSsAc&totalUsage=5s",
		httpSsAcCfg.HTTPAgentCfg()[0].URL)
	_, err := httpSsAcClnt.Get(reqUrl)
	if err != nil {
		t.Fatal(err)
	}
	/*eRply := "TotalUsage=200" // total session usage
	if rply, err := io.ReadAll(rply.Body); err != nil {
		t.Error(err)
	} else if strings.HasPrefix(string(rply), "Error") {
		t.Errorf("error: <%s>", strings.TrimSuffix(string(rply), "\n"))
	} else if eRply != strings.TrimSuffix(string(rply), "\n") {
		t.Errorf("expecting: %q, received: %q", eRply, rply)
	}
	rply.Body.Close()
	*/
	var aSessions []*sessions.ExternalSession
	if err := httpSsAcRPC.Call(context.Background(), utils.SessionSv1GetActiveSessions,
		utils.SessionFilter{}, &aSessions); err == nil || err.Error() != utils.NotFoundCaps {
		t.Error(err)
	} else if len(aSessions) != 0 {
		t.Errorf("Unexpected number of sessions received: %+v", aSessions)
	}
	var acnt utils.Account
	if err := httpSsAcRPC.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "2343000000000123"}},
		&acnt); err != nil {
		t.Fatalf("GetAccount: %v", err)
	} else if acnt.Balances["VOICE1"].Units.Compare(utils.NewDecimal(int64(time.Duration(3*time.Hour)-time.Duration(5*time.Second)), 0)) != 0 {
		t.Error(fmt.Sprintf("Received account: %+v", acnt))
	}
}

func testHttpSsAcStopEngine(t *testing.T) {
	if err := engine.KillEngine(*utils.WaitRater); err != nil {
		t.Error(err)
	}
}
