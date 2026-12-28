//go:build integration

// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package general_tests

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

func TestURLogWithTwoAccounts(t *testing.T) {
	t.Skip("manual test")

	switch *utils.DBType {
	case utils.MetaInternal:
	case utils.MetaMySQL, utils.MetaRedis, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	exportDir := t.TempDir()
	ng := engine.TestEngine{
		ConfigJSON: fmt.Sprintf(`{
  "admins": {
    "enabled": true
  },
  "accounts": {
    "enabled": true
  },
  "actions": {
    "enabled": true,
    "conns": {
      "*accounts": [
        {
          "connIDs": [
            "*localhost"
          ]
        }
      ],
      "*ees": [
        {
          "connIDs": [
            "*localhost"
          ]
        }
      ]
    }
  },
  "ees": {
    "enabled": true,
    "exporters": [
      {
        "id": "fees",
        "type": "*fileCSV",
        "exportPath": %q,
        "synchronous": true,
        "fields": [
          {
            "tag": "Account",
            "path": "*exp.Account",
            "type": "*variable",
            "value": "~*req.Account"
          },
          {
            "tag": "Cost",
            "path": "*exp.Cost",
            "type": "*variable",
            "value": "~*req.Cost"
          }
        ]
      }
    ]
  }
}`, exportDir),
		DBCfg:            engine.InternalDBCfg,
		GracefulShutdown: true,
	}
	client, _ := ng.Run(t)
	ctx := context.Background()
	var reply string
	pools := utils.StringSet{"pool1": {}, "pool2": {}}
	for id := range pools {
		if err := client.Call(ctx, utils.AdminSv1SetAccount, &utils.AccountWithAPIOpts{
			Account: &utils.Account{
				Tenant: "cgrates.org",
				ID:     id,
				Balances: map[string]*utils.Balance{
					"monetary": {
						ID:    "monetary",
						Type:  utils.MetaConcrete,
						Units: utils.NewDecimal(10, 0),
					},
				},
			},
		}, &reply); err != nil {
			t.Fatal(err)
		}
	}

	if err := client.Call(ctx, utils.AdminSv1SetActionProfile, &utils.ActionProfileWithAPIOpts{
		ActionProfile: &utils.ActionProfile{
			Tenant:  "cgrates.org",
			ID:      "RENEW",
			Targets: map[string]utils.StringSet{utils.MetaAccounts: pools},
			Actions: []*utils.APAction{
				{
					ID:   "debit_fee",
					Type: utils.MetaAddBalance,
					Diktats: []*utils.APDiktat{
						{
							ID: "fee",
							Opts: map[string]any{
								utils.MetaBalancePath:  "*balance.monetary.Units",
								utils.MetaBalanceValue: -6,
							},
						},
					},
				},
				{ID: "log_fee", Type: utils.MetaURLog},
			},
		},
	}, &reply); err != nil {
		t.Fatal(err)
	}

	if err := client.Call(ctx, utils.ActionSv1ExecuteActions, &utils.CGREvent{
		Tenant: "cgrates.org",
		APIOpts: map[string]any{
			utils.OptsActionsProfileIDs: []string{"RENEW"},
		},
		Event: map[string]any{
			utils.Tenant:       "cgrates.org",
			utils.AccountField: "pool1",
			utils.Cost:         9, // actual fee is 6
			utils.BalanceType:  utils.MetaConcrete,
			utils.ActionType:   utils.MetaAddBalance,
		},
	}, &reply); err != nil {
		t.Fatal(err)
	}

	for id := range pools {
		var account utils.Account
		if err := client.Call(ctx, utils.AdminSv1GetAccount, &utils.TenantIDWithAPIOpts{
			TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: id},
		}, &account); err != nil {
			t.Fatal(err)
		}
		units := account.Balances["monetary"].Units
		if units.Compare(utils.NewDecimal(4, 0)) != 0 {
			t.Errorf("%s balance: got %s, want 4", id, units)
		}
	}

	ng.Stop(t) // flush the csv exporter
	files, err := filepath.Glob(filepath.Join(exportDir, "*.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("got %d CSV files, want 1", len(files))
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSpace(string(data)), "\n")
	slices.Sort(got)
	want := []string{"pool1,6", "pool2,6"}
	if !slices.Equal(got, want) {
		t.Errorf("fee records (Account,Cost): got %q, want %q", got, want)
	}
}
