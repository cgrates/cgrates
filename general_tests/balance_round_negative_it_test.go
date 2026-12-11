//go:build integration
// +build integration

// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package general_tests

import (
	"path"
	"testing"

	"github.com/cgrates/birpc"
	"github.com/cgrates/birpc/context"
	v1 "github.com/cgrates/cgrates/apier/v1"
	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

var (
	roundNegCfgPath string
	roundNegCfg     *config.CGRConfig
	roundNegRpc     *birpc.Client
	roundNegConfDIR string
	roundNegDelay   int

	sTestsRoundNeg = []func(t *testing.T){
		testRoundNegLoadConfig,
		testRoundNegInitDataDb,
		testRoundNegResetStorDb,
		testRoundNegStartEngine,
		testRoundNegRpcConn,
		testRoundNegSetBalance,
		testRoundNegDebitBalance,
		testRoundNegStopEngine,
	}
)

func TestRoundNegativeIT(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaInternal:
		roundNegConfDIR = "tutinternal"
	case utils.MetaMySQL:
		roundNegConfDIR = "tutmysql"
	case utils.MetaMongo:
		roundNegConfDIR = "tutmongo"
	case utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("Unknown Database type")
	}
	for _, stest := range sTestsRoundNeg {
		t.Run(roundNegConfDIR, stest)
	}
}

func testRoundNegLoadConfig(t *testing.T) {
	var err error
	roundNegCfgPath = path.Join(*utils.DataDir, "conf", "samples", roundNegConfDIR)
	if roundNegCfg, err = config.NewCGRConfigFromPath(roundNegCfgPath); err != nil {
		t.Fatal(err)
	}
	roundNegDelay = 1000
}

func testRoundNegInitDataDb(t *testing.T) {
	if err := engine.InitDataDB(roundNegCfg); err != nil {
		t.Fatal(err)
	}
}

func testRoundNegResetStorDb(t *testing.T) {
	if err := engine.InitStorDb(roundNegCfg); err != nil {
		t.Fatal(err)
	}
}

func testRoundNegStartEngine(t *testing.T) {
	if _, err := engine.StopStartEngine(roundNegCfgPath, roundNegDelay); err != nil {
		t.Fatal(err)
	}
}

func testRoundNegRpcConn(t *testing.T) {
	roundNegRpc = engine.NewRPCClient(t, roundNegCfg.ListenCfg())
}

func testRoundNegSetBalance(t *testing.T) {
	attrSetBalance := utils.AttrSetBalance{
		Tenant:      "cgrates.org",
		Account:     "testRoundNegative",
		BalanceType: utils.MetaMonetary,
		Value:       5,
		Balance: map[string]any{
			utils.ID:     "testRoundNegative",
			utils.Weight: 10,
		},
	}
	var reply string
	if err := roundNegRpc.Call(context.Background(), utils.APIerSv2SetBalance, attrSetBalance, &reply); err != nil {
		t.Fatal(err)
	} else if reply != utils.OK {
		t.Errorf("Received: %s", reply)
	}

	if err := roundNegRpc.Call(context.Background(), utils.APIerSv1DebitBalance, &v1.AttrAddBalance{
		Tenant:      "cgrates.org",
		Account:     "testRoundNegative",
		BalanceType: utils.MetaMonetary,
		Value:       10,
	}, &reply); err != nil {
		t.Fatal(err)
	} else if reply != utils.OK {
		t.Errorf("Received: %s", reply)
	}

	expected := -5.0
	var acc *engine.Account
	if err := roundNegRpc.Call(context.Background(), utils.APIerSv2GetAccount,
		&utils.AttrGetAccount{Tenant: "cgrates.org", Account: "testRoundNegative"},
		&acc); err != nil {
		t.Fatal(err)
	} else if _, has := acc.BalanceMap[utils.MetaMonetary]; !has {
		t.Fatal("Unexpected balance returned: ", utils.ToJSON(acc.BalanceMap))
	} else if rply := acc.BalanceMap[utils.MetaMonetary].GetTotalValue(); rply != expected {
		t.Fatalf("Expecting: %v, received: %v", expected, rply)
	}
}

func testRoundNegDebitBalance(t *testing.T) {
	for i, expected := range []float64{-5.4, -5.8, -6.2, -6.6, -7.0} {
		var reply string
		if err := roundNegRpc.Call(context.Background(), utils.APIerSv1DebitBalance, &v1.AttrAddBalance{
			Tenant:      "cgrates.org",
			Account:     "testRoundNegative",
			BalanceType: utils.MetaMonetary,
			Value:       0.4,
		}, &reply); err != nil {
			t.Fatal(err)
		} else if reply != utils.OK {
			t.Errorf("Received: %s", reply)
		}

		var acc *engine.Account
		if err := roundNegRpc.Call(context.Background(), utils.APIerSv2GetAccount,
			&utils.AttrGetAccount{Tenant: "cgrates.org", Account: "testRoundNegative"},
			&acc); err != nil {
			t.Fatal(err)
		} else if _, has := acc.BalanceMap[utils.MetaMonetary]; !has {
			t.Fatal("Unexpected balance returned: ", utils.ToJSON(acc.BalanceMap))
		} else if rply := acc.BalanceMap[utils.MetaMonetary].GetTotalValue(); rply != expected {
			t.Errorf("Debit %d: expecting balance %v, received %v", i+1, expected, rply)
		}
	}
}

func testRoundNegStopEngine(t *testing.T) {
	if err := engine.KillEngine(roundNegDelay); err != nil {
		t.Error(err)
	}
}
