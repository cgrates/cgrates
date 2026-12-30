//go:build integration

// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package general_tests

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestActionExportWithTwoAccounts(t *testing.T) {
	var dbCfg engine.DBCfg
	var exporter, exportPath string
	switch *utils.DBType {
	case utils.MetaInternal:
		dbCfg = engine.InternalDBCfg
		exporter, exportPath = utils.MetaFileCSV, t.TempDir()
	case utils.MetaMySQL:
		dbCfg = engine.MySQLDBCfg
		exporter, exportPath = utils.MetaCgrur, "mysql://cgrates:CGRateS.org@127.0.0.1:3306"
	case utils.MetaRedis, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	// Start *sum with 0.0 so it accepts fractional Units even when Initial is an integer.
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
        "type": %q,
        "exportPath": %q,
        "synchronous": true,
        "filters": ["*string:~*opts.*eventType:ActionExecuted"],
        "fields": [
          {
            "tag": "Account",
            "path": "*exp.Account",
            "type": "*variable",
            "value": "~*req.TargetID"
          },
          {
            "tag": "ActionProfileID",
            "path": "*exp.ActionProfileID",
            "type": "*variable",
            "value": "~*req.ActionProfileID"
          },
          {
            "tag": "ActionID",
            "path": "*exp.ActionID",
            "type": "*variable",
            "value": "~*req.ActionID"
          },
          {
            "tag": "ActionType",
            "path": "*exp.ActionType",
            "type": "*variable",
            "value": "~*req.ActionType"
          },
          {
            "tag": "BalanceID",
            "path": "*exp.BalanceID",
            "type": "*variable",
            "value": "~*req.ActionResult.BalanceSummaries.monetary.ID"
          },
          {
            "tag": "Cost",
            "path": "*exp.Cost",
            "type": "*sum",
            "value": "0.0;~*req.ActionResult.BalanceSummaries.monetary.Initial;~*req.ActionResult.BalanceSummaries.monetary.Units{*multiply:-1}"
          },
          {
            "tag": "UnitsBefore",
            "path": "*exp.UnitsBefore",
            "type": "*generic",
            "value": "~*req.ActionResult.BalanceSummaries.monetary.Initial"
          },
          {
            "tag": "UnitsAfter",
            "path": "*exp.UnitsAfter",
            "type": "*generic",
            "value": "~*req.ActionResult.BalanceSummaries.monetary.Units"
          }
        ]
      }
    ]
  }
}`, exporter, exportPath),
		DBCfg:            dbCfg,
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
					ID:    "debit_fee",
					Type:  utils.MetaAddBalance,
					EeIDs: []string{"fees"},
					Diktats: []*utils.APDiktat{
						{
							ID: "fee",
							Opts: map[string]any{
								utils.MetaBalancePath:  "*balance.monetary.Units",
								utils.MetaBalanceValue: -6,
							},
						},
						{
							ID: "bonus",
							Opts: map[string]any{
								utils.MetaBalancePath:  "*balance.bonus.Units",
								utils.MetaBalanceValue: 10,
							},
						},
					},
				},
				{
					ID:    "reset_data",
					Type:  utils.MetaSetBalance,
					EeIDs: []string{utils.MetaNone},
					Diktats: []*utils.APDiktat{
						{
							ID: "reset",
							Opts: map[string]any{
								utils.MetaBalancePath:  "*balance.data.Units",
								utils.MetaBalanceValue: 100,
							},
						},
					},
				},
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
			utils.AccountField: "pool1",
			utils.Cost:         9, // actual fee is 6
		},
	}, &reply); err != nil {
		t.Fatal(err)
	}

	wantUnits := map[string]int64{
		"monetary": 4,
		"bonus":    10,
		"data":     100,
	}
	for id := range pools {
		var account utils.Account
		if err := client.Call(ctx, utils.AdminSv1GetAccount, &utils.TenantIDWithAPIOpts{
			TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: id},
		}, &account); err != nil {
			t.Fatal(err)
		}
		for balance, want := range wantUnits {
			bal := account.Balances[balance]
			if bal == nil {
				t.Fatalf("%s: missing balance %s", id, balance)
			}
			if bal.Units.Compare(utils.NewDecimal(want, 0)) != 0 {
				t.Errorf("%s %s: got %s, want %d", id, balance, bal.Units, want)
			}
		}
	}

	if exporter == utils.MetaCgrur {
		// *cgrur stores the event from ActionS, not the fields configured above.
		db, err := gorm.Open(mysql.Open(fmt.Sprintf(dbConnString, "cgrates")), &gorm.Config{})
		if err != nil {
			t.Fatal(err)
		}
		sqlDB, err := db.DB()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = sqlDB.Close() })
		var records []utils.URSQLTable
		if err := db.Order("JSON_VALUE(event, '$.TargetID')").Find(&records).Error; err != nil {
			t.Fatal(err)
		}
		if len(records) != 2 {
			t.Fatalf("got %d usage records, want 2", len(records))
		}
		for i, id := range []string{"pool1", "pool2"} {
			event := records[i].Event
			result, _ := event[utils.ActionResult].(map[string]any)
			if event[utils.ActionID] != "debit_fee" || event[utils.TargetID] != id || result[utils.ID] != id {
				t.Errorf("unexpected fee record for %s: %s", id, utils.ToJSON(event))
			}
			if _, has := event[utils.AccountField]; has {
				t.Errorf("%s: unexpected Account in action event: %s", id, utils.ToJSON(event))
			}
			want := map[string]any{
				"monetary": map[string]any{
					utils.ID:      "monetary",
					utils.Type:    utils.MetaConcrete,
					utils.Initial: 10.0,
					utils.Units:   4.0,
				},
				"bonus": map[string]any{
					utils.ID:      "bonus",
					utils.Type:    utils.MetaConcrete,
					utils.Initial: 0.0,
					utils.Units:   10.0,
				},
			}
			if got := result[utils.BalanceSummaries]; !reflect.DeepEqual(got, want) {
				t.Errorf("%s balance summaries: got %s, want %s", id, utils.ToJSON(got), utils.ToJSON(want))
			}
		}
		return
	}

	ng.Stop(t) // flush the csv exporter
	files, err := filepath.Glob(filepath.Join(exportPath, "*.csv"))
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
	want := []string{
		"pool1,RENEW,debit_fee,*addBalance,monetary,6,10,4",
		"pool2,RENEW,debit_fee,*addBalance,monetary,6,10,4",
	}
	if !slices.Equal(got, want) {
		t.Errorf("fee records: got %q, want %q", got, want)
	}
}
