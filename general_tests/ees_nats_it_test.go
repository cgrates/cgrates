//go:build integration
// +build integration

// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package general_tests

import (
	"context"
	"encoding/json"
	"os/exec"
	"testing"
	"time"

	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/sessions"
	"github.com/cgrates/cgrates/utils"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

func TestNatsEEs(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaInternal:
	case utils.MetaMySQL, utils.MetaRedis, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	cmd := exec.Command("nats-server", "-js", "-sd", t.TempDir())
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill() })

	ng := engine.TestEngine{
		ConfigJSON: `{
"rates": {
	"enabled": true
},
"sessions": {
	"enabled": true,
	"conns": {
		"*rates": [{"connIDs": ["*internal"]}],
		"*ees": [{"connIDs": ["*internal"]}]
	}
},
"ees": {
	"enabled": true,
	"exporters": [
		{
			"id": "nats_exporter",
			"type": "*natsJSONMap",
			"exportPath": "nats://127.0.0.1:4222",
			"synchronous": true,
			"failedPostsDir": "*none",
			"opts": {
				"natsSubject": "cdrs",
				"natsJetStream": true
			},
			"fields": [
				{"tag": "CLI", "path": "*exp.CLI", "type": "*variable", "value": "~*req.CLI"},
				{"tag": "Destination", "path": "*exp.Destination", "type": "*variable", "value": "~*req.Destination"},
				{"tag": "Category", "path": "*exp.Category", "type": "*variable", "value": "~*req.Category"},
				{"tag": "CostLog", "path": "*exp.CostLog", "type": "*generic", "value": "~*opts.*ratesCost"}
			]
		}
	]
}
}`,
		TpFiles: map[string]string{
			utils.RatesCsv: `#Tenant,ID,FilterIDs,Weights,MinCost,MaxCost,MaxCostStrategy,RateID,RateFilterIDs,RateActivationStart,RateWeights,RateBlocker,RateIntervalStart,RateFixedFee,RateRecurrentFee,RateUnit,RateIncrement
cgrates.org,RP1,,,0,0,,RT_MIN,,* * * * *,,false,0s,,0.1,1s,1m`,
		},
		DBCfg:    engine.InternalDBCfg,
		Encoding: utils.MetaJSON,
	}
	client, cfg := ng.Run(t)
	engine.WaitForServiceStart(t, client, utils.SessionS, cfg.GeneralCfg().ConnectTimeout)

	nc, err := nats.Connect("nats://localhost:4222")
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	_, err = js.CreateStream(context.Background(), jetstream.StreamConfig{
		Name:     "stream",
		Subjects: []string{"cdrs"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := nc.Flush(); err != nil {
		t.Fatal(err)
	}

	var reply sessions.V1ProcessEventReply
	if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
		&utils.CGREvent{
			Tenant: "cgrates.org",
			ID:     utils.GenUUID(),
			Event: map[string]any{
				"CLI":             "1001",
				utils.Destination: "1002",
				utils.Category:    "Customer",
				utils.Usage:       60 * time.Second,
			},
			APIOpts: map[string]any{
				utils.MetaOriginID: "originID1",
				utils.MetaRates:    true,
				utils.MetaEEs:      true,
			},
		}, &reply); err != nil {
		t.Fatal(err)
	}
	if reply.RatesCost[utils.MetaPrimary] != 6 {
		t.Errorf("expected Cost 6, received %v", reply.RatesCost)
	}
	if rplExp := reply.EventExporters[utils.MetaPrimary]; len(rplExp) != 1 || rplExp[0] != "nats_exporter" {
		t.Errorf("expected a nats_exporter, received %v", reply.EventExporters)
	}

	cons, err := js.CreateOrUpdateConsumer(context.Background(), "stream", jetstream.ConsumerConfig{})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := cons.Next()
	if err != nil {
		t.Fatal(err)
	}
	var output struct {
		CLI         string
		Destination string
		Category    string
		CostLog     *utils.RateProfileCost
	}
	if err := json.Unmarshal(msg.Data(), &output); err != nil {
		t.Fatal(err)
	}
	if output.CLI != "1001" || output.Destination != "1002" || output.Category != "Customer" {
		t.Errorf("wrong fields in %s", msg.Data())
	}
	expCostLog := &utils.RateProfileCost{
		ID:      "RP1",
		Cost:    utils.NewDecimal(6, 0),
		MinCost: utils.NewDecimal(0, 0),
		MaxCost: utils.NewDecimal(0, 0),
		CostIntervals: []*utils.RateSIntervalCost{
			{
				Increments: []*utils.RateSIncrementCost{
					{
						Usage:             utils.NewDecimal(int64(time.Minute), 0),
						RateID:            "23434223",
						RateIntervalIndex: 0,
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},
		Rates: map[string]*utils.IntervalRate{
			"23434223": {
				IntervalStart: utils.NewDecimal(0, 0),
				FixedFee:      utils.NewDecimal(0, 0),
				RecurrentFee:  utils.NewDecimal(1, 1),
				Unit:          utils.NewDecimal(int64(time.Second), 0),
				Increment:     utils.NewDecimal(int64(time.Minute), 0),
			},
		},
	}
	if output.CostLog == nil || !expCostLog.Equals(output.CostLog) {
		t.Errorf("expected CostLog %s, received %s", utils.ToJSON(expCostLog), msg.Data())
	}
}
