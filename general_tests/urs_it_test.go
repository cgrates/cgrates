//go:build integration
// +build integration

// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package general_tests

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/ers"
	"github.com/cgrates/cgrates/loaders"
	"github.com/cgrates/cgrates/sessions"
	"github.com/cgrates/cgrates/utils"
)

func TestURsIT(t *testing.T) {
	// unfinished
	t.Skip("to be redone when we are able to store URs in dbs other than SQL")
	tpPath := "/tmp/tps/urs/TestURsProcessEvent"
	csvFiles := map[string]string{

		// How to disable charging for a specific event?
		utils.ChargersCsv: `#Tenant,ID,FilterIDs,Weights,Blockers,RunID,AttributeIDs
#cgrates.org,Raw,,;20,,raw,*constant:*req.RequestType:*none
cgrates.org,CustomerCharges,,;20,,CustomerCharges,*none`,

		utils.RatesCsv: `#Tenant,ID,FilterIDs,Weights,MinCost,MaxCost,MaxCostStrategy,RateID,RateFilterIDs,RateActivationStart,RateWeights,RateBlocker,RateIntervalStart,RateFixedFee,RateRecurrentFee,RateUnit,RateIncrement
cgrates.org,DEFAULT_RATE,,;0,0,0,*free,RT_ALWAYS,,"* * * * *",;0,false,0s,,0.1,1s,1s`,
	}

	err := os.MkdirAll(tpPath, 0755)
	if err != nil {
		t.Fatalf("could not create folder %s: %v", tpPath, err)
	}
	defer os.RemoveAll(tpPath)

	for fileName, content := range csvFiles {
		filePath := path.Join(tpPath, fileName)
		err = os.WriteFile(filePath, []byte(content), 0644)
		if err != nil {
			t.Fatalf("could not write to file %s: %v", filePath, err)
		}
	}

	cfgContent := `{

"logger": {
	"level": 7
},

"db": {
	"dbConns": {
		"*default": {	
%s
		},
	},
},

"rates": {
	"enabled": true
},

"cdrs": {
	"enabled": true,
	"conns": {
		"*attributes": [{"connIDs": ["*internal"]}],
		"*chargers": [{"connIDs": ["*localhost"]}],
		"*rates": [{"connIDs": ["*localhost"]}]
	},
},

"attributes": {
	"enabled": true
},

"chargers": {
	"enabled": true,
	"conns": {
		"*attributes": [{"connIDs": ["*localhost"]}]
	},
},

"admins": {
	"enabled": true
},

"loaders": [
	{
		"id": "*default",
		"enabled": true,
		"tenant": "cgrates.org",
		"lockfilePath": ".cgr.lck",
		"tpInPath": "%s",
		"tpOutPath": ""
	}
]

}
`
	var dbcfg string
	switch *utils.DBType {
	case utils.MetaInternal:
		dbcfg = `			"dbType": "*internal",
			"stringIndexedFields": ["*opts.*originID"],
			"opts":{
				"internalDBRewriteInterval": "0s",
				"internalDBDumpInterval": "0s"
			}`
	case utils.MetaMySQL, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	case utils.MetaRedis:
		dbcfg = `			"dbType": "*redis",
			"dbHost": "127.0.0.1",
			"dbPort": 6379,
			"dbName": "10",
			"stringIndexedFields": ["*opts.*originID"],`
	default:
		t.Fatal("unknown dbtype")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if fmt.Sprintf(cfgContent, dbcfg, tpPath) == utils.EmptyString {
		t.Fatal("content should not be empty")
	}
	cfgPath := fmt.Sprintf("/tmp/config%d", rand.Int63n(10000))
	err = os.MkdirAll(cfgPath, 0755)
	if err != nil {
		t.Fatal(err)
	}
	removeFunc := func() {
		os.RemoveAll(cfgPath)
	}
	filePath := filepath.Join(cfgPath, "cgrates.json")
	err = os.WriteFile(filePath, fmt.Appendf(nil, cfgContent, dbcfg, tpPath), 0644)
	if err != nil {
		removeFunc()
		t.Fatal(err)
	}
	cfg, err := config.NewCGRConfigFromPath(ctx, cfgPath)
	if err != nil {
		removeFunc()
		t.Fatal(err)
	}

	defer removeFunc()

	// Flush DBs.
	if err := engine.InitDB(cfg); err != nil {
		t.Fatal(err)
	}

	if _, err := engine.StopStartEngine(cfgPath, *utils.WaitRater); err != nil {
		t.Fatal(err)
	}
	defer engine.KillEngine(*utils.WaitRater)

	client := engine.NewRPCClient(t, cfg.ListenCfg(), *utils.Encoding)

	var reply map[string]int
	err = client.Call(context.Background(), utils.LoaderSv1Run,
		&loaders.ArgsProcessFolder{
			APIOpts: map[string]any{
				utils.MetaCache:       utils.MetaNone,
				utils.MetaStopOnError: false,
			},
		}, &reply)
	if err != nil {
		t.Fatal(err)
	}

	// t.Run("ProcessCDR1", func(t *testing.T) {
	// 	args := &utils.CGREvent{
	// 		Tenant: "cgrates.org",
	// 		Event: map[string]any{
	// 			utils.AccountField: "1001",
	// 			utils.Destination:  "1002",
	// 		},
	// 		APIOpts: map[string]any{
	// 			utils.MetaOriginID:   "processCDR1",
	// 			utils.MetaUsage:      20 * time.Second,
	// 			utils.MetaChargers:   true,
	// 			utils.MetaRates:      true,
	// 			// utils.OptsCDRsExport: false,
	// 		},
	// 	}

	// 	var reply []*utils.EventsWithOpts
	// 	if err := client.Call(context.Background(), utils.CDRsV1ProcessEventWithGet, args,
	// 		&reply); err != nil {
	// 		t.Error(err)
	// 	}
	// 	if len(reply) != 1 {
	// 		t.Fatal("expecting only 1 event")
	// 	}
	// 	if reply[0].Opts[utils.MetaCost] != 2. {
	// 		t.Errorf("expected %v, received: %v", 2., reply[0].Opts[utils.MetaCost])
	// 	}
	// })

	// t.Run("ProcessCDR2", func(t *testing.T) {
	// 	args := &utils.CGREvent{
	// 		Tenant: "cgrates.org",
	// 		Event: map[string]any{
	// 			utils.AccountField: "1001",
	// 			utils.Destination:  "1002",
	// 		},
	// 		APIOpts: map[string]any{
	// 			utils.MetaOriginID:   "processCDR2",
	// 			utils.MetaUsage:      45 * time.Second,
	// 			utils.MetaChargers:   true,
	// 			utils.MetaRates:      true,
	// 			utils.OptsCDRsExport: false,
	// 		},
	// 	}

	// 	var reply []*utils.EventsWithOpts
	// 	if err := client.Call(context.Background(), utils.CDRsV1ProcessEventWithGet, args,
	// 		&reply); err != nil {
	// 		t.Error(err)
	// 	}
	// 	if len(reply) != 1 {
	// 		t.Fatal("expecting only 1 event")
	// 	}
	// 	if reply[0].Opts[utils.MetaCost] != 4.5 {
	// 		t.Errorf("expected %v, received: %v", 4.5, reply[0].Opts[utils.MetaCost])
	// 	}
	// })

	// t.Run("ProcessCDR2ErrExists", func(t *testing.T) {
	// 	args := &utils.CGREvent{
	// 		Tenant: "cgrates.org",
	// 		Event: map[string]any{
	// 			utils.AccountField: "1001",
	// 			utils.Destination:  "1002",
	// 		},
	// 		APIOpts: map[string]any{
	// 			utils.MetaOriginID:   "processCDR2",
	// 			utils.MetaUsage:      time.Minute + 10*time.Second,
	// 			utils.MetaChargers:   true,
	// 			utils.MetaRates:      true,
	// 			utils.OptsCDRsExport: false,
	// 		},
	// 	}

	// 	var reply string
	// 	if err := client.Call(context.Background(), utils.CDRsV1ProcessEvent, args,
	// 		&reply); err == nil || !strings.Contains(err.Error(), "EXISTS") {
	// 		t.Errorf("expecting an %v error, received %v", utils.ErrExists, err)
	// 	}
	// })

	// t.Run("ProcessCDR2Update", func(t *testing.T) {
	// 	args := &utils.CGREvent{
	// 		Tenant: "cgrates.org",
	// 		Event: map[string]any{
	// 			utils.AccountField: "1001",
	// 			utils.Destination:  "1002",
	// 		},
	// 		APIOpts: map[string]any{
	// 			utils.MetaOriginID:   "processCDR2",
	// 			utils.MetaUsage:      time.Minute + 10*time.Second,
	// 			utils.MetaChargers:   true,
	// 			utils.MetaRates:      true,
	// 			utils.MetaRerate:     true,
	// 			utils.OptsCDRsExport: false,
	// 		},
	// 	}

	// 	var reply []*utils.EventsWithOpts
	// 	if err := client.Call(context.Background(), utils.CDRsV1ProcessEventWithGet, args,
	// 		&reply); err != nil {
	// 		t.Error(err)
	// 	}
	// 	if len(reply) != 1 {
	// 		t.Fatal("expecting only 1 event")
	// 	}
	// 	if reply[0].Opts[utils.MetaCost] != 7. {
	// 		t.Errorf("expected %v, received: %v", 7., reply[0].Opts[utils.MetaCost])
	// 	}
	// })

	t.Run("GetURs", func(t *testing.T) {
		args := &ers.V1RunReaderParams{
			Tenant: "cgrates.org",
			ID:     "GetURs1",
		}

		var urs []*sessions.V1ProcessEventReply
		if err := client.Call(context.Background(), utils.ErSv1ProcessReaderEvents, args,
			&urs); err != nil {
			t.Error(err)
		}
		if *utils.DBType == utils.MetaRedis {
			sort.Slice(urs, func(i, j int) bool {
				return urs[i].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaCost].(string) < urs[j].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaCost].(string)
			})
			if urs[0].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaCost] != "2.0" ||
				urs[0].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaOriginID] != "processCDR1" {
				t.Errorf("expected first cdr to have originID %s and cost 2, received %s and %#v",
					"processCDR1",
					urs[0].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaOriginID], urs[0].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaCost])
			}
			if urs[1].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaCost] != "7.0" ||
				urs[1].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaOriginID] != "processCDR2" {
				t.Errorf("expected first cdr to have originID %s and cost 7, received %s and %#v",
					"processCDR1",
					urs[1].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaOriginID], urs[1].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaCost])
			}
		} else {
			sort.Slice(urs, func(i, j int) bool {
				return urs[i].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaCost].(float64) < urs[j].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaCost].(float64)
			})
			if urs[0].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaCost] != 2. ||
				urs[0].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaOriginID] != "processCDR1" {
				t.Errorf("expected first cdr to have originID %s and cost %.2f, received %s and %.1f",
					"processCDR1", 2.,
					urs[0].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaOriginID], urs[0].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaCost])
			}
			if urs[1].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaCost] != 7. ||
				urs[1].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaOriginID] != "processCDR2" {
				t.Errorf("expected first cdr to have originID %s and cost %.2f, received %s and %.1f",
					"processCDR1", 7.,
					urs[1].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaOriginID], urs[1].UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaCost])
			}
		}
	})

	t.Run("RemoveURs", func(t *testing.T) {
		args := &ers.V1RunReaderParams{
			Tenant: "cgrates.org",
			ID:     "RemoveURs1",
		}

		var reply string
		if err := client.Call(context.Background(), utils.AdminSv1RemoveURs, args,
			&reply); err != nil {
			t.Error(err)
		} else if reply != utils.OK {
			t.Errorf("expected reply <%v>, received <%v>", utils.OK, reply)
		}

		args = &ers.V1RunReaderParams{
			Tenant:  "cgrates.org",
			ID:      "GetURs1",
			Filters: []string{"*string:*opts.*originID:processCDR1", "*string:*opts.*originID:processCDR2"},
		}

		experr := "retrieving CDRs failed: NOT_FOUND"
		var urs []*sessions.V1ProcessEventReply
		if err := client.Call(context.Background(), utils.ErSv1ProcessReaderEvents, args,
			&urs); err == nil || err.Error() != experr {
			t.Errorf("expected err <%v>, received <%v>", experr, err)
		}

	})
}
