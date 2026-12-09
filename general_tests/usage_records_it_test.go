//go:build integration

// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package general_tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/ers"
	"github.com/cgrates/cgrates/sessions"
	"github.com/cgrates/cgrates/utils"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestUsageRecordsSessionDebit(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaInternal:
	case utils.MetaMySQL, utils.MetaRedis, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	exports := make(chan map[string]any, 1)
	exportServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var event map[string]any
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			t.Errorf("decoding export body: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		exports <- event
	}))
	defer exportServer.Close()

	cfgJSON := fmt.Sprintf(`{
"admins": {
	"enabled": true
},
"rates": {
	"enabled": true
},
"accounts": {
	"enabled": true,
	"conns": {
		"*rates": [{"connIDs": ["*localhost"]}]
	}
},
"sessions": {
	"enabled": true,
	"conns": {
		"*accounts": [{"connIDs": ["*localhost"]}],
		"*rates": [{"connIDs": ["*localhost"]}],
		"*ees": [{"connIDs": ["*localhost"]}]
	}
},
"ees": {
	"enabled": true,
	"exporters": [
		{
			"id": "ur_export",
			"type": "*httpJSONMap",
			"exportPath": "%s",
			"synchronous": true,
			"fields": [
				{"tag": "AccountsCost", "path": "*exp.*accountsCost", "type": "*variable", "value": "~*opts.*accountsCost"},
				{"tag": "URID", "path": "*exp.*urID", "type": "*variable", "value": "~*opts.*urID"},
				{"tag": "UR", "path": "*exp.*ur", "type": "*variable", "value": "~*opts.*ur"}
			]
		}
	]
},
"httpAgent": [
	{
		"id": "usage_records",
		"url": "/usage-records",
		"conns": {
			"*sessions": [{"connIDs": ["*localhost"]}]
		},
		"requestPayload": "*url",
		"replyPayload": "*text",
		"requestProcessors": [
			{
				"id": "usage_record",
				"flags": ["*sessions"],
				"requestFields": [
					{"tag": "Account", "path": "*cgreq.Account", "type": "*variable", "value": "~*req.account", "mandatory": true},
					{"tag": "CGRID", "path": "*opts.*cgrID", "type": "*variable", "value": "~*req.sessionID"},
					{"tag": "URID", "path": "*opts.*urID", "type": "*variable", "value": "~*req.sessionID"},
					{"tag": "TotalUsage", "path": "*opts.*totalUsage", "type": "*variable", "value": "~*req.usage"},
					{"tag": "Session", "path": "*opts.*session", "type": "*constant", "value": "true"},
					{"tag": "Terminate", "path": "*opts.*terminate", "type": "*constant", "value": "true"},
					{"tag": "Rates", "path": "*opts.*rates", "type": "*constant", "value": "true"},
					{"tag": "Accounts", "path": "*opts.*accounts", "type": "*constant", "value": "true"},
					{"tag": "Debit", "path": "*opts.*debit", "type": "*constant", "value": "true"},
					{"tag": "UR", "path": "*opts.*ur", "type": "*constant", "value": "true"},
					{"tag": "EEs", "path": "*opts.*ees", "type": "*constant", "value": "true"}
				],
				"replyFields": [
					{
						"tag": "Error",
						"path": "*rep.Error",
						"type": "*variable",
						"value": "~*cgrep.Error",
						"filters": ["*notempty:~*cgrep.Error:"],
						"blocker": true
					},
					{"tag": "OK", "path": "*rep.OK", "type": "*constant", "value": "1"}
				]
			}
		]
	}
]
}`, exportServer.URL)

	testEngine := engine.TestEngine{
		ConfigJSON: cfgJSON,
		DBCfg:      engine.InternalDBCfg,
		Encoding:   *utils.Encoding,
	}
	client, cfg := testEngine.Run(t)
	usageRecordsURL := "http://" + cfg.ListenCfg().HTTPListen + "/usage-records"

	if err := client.Call(context.Background(), utils.AdminSv1SetRateProfile,
		&utils.APIRateProfile{
			RateProfile: &utils.RateProfile{
				ID: "RP_USAGE_RECORD",
				Rates: map[string]*utils.Rate{
					"RT_USAGE_RECORD": {
						ID: "RT_USAGE_RECORD",
						IntervalRates: []*utils.IntervalRate{
							{
								IntervalStart: utils.NewDecimal(0, 0),
								RecurrentFee:  utils.NewDecimal(1, 0),
								Unit:          utils.NewDecimal(int64(time.Minute), 0),
								Increment:     utils.NewDecimal(int64(time.Minute), 0),
							},
						},
					},
				},
			},
		}, new(string)); err != nil {
		t.Fatalf("AdminSv1SetRateProfile unexpected err: %v", err)
	}
	if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
		&utils.AccountWithAPIOpts{
			Account: &utils.Account{
				ID:        "1001",
				FilterIDs: []string{"*string:~*req.Account:1001"},
				Balances: map[string]*utils.Balance{
					"MONETARY": {
						ID:    "MONETARY",
						Type:  utils.MetaConcrete,
						Units: utils.NewDecimal(10, 0),
					},
				},
			},
		}, new(string)); err != nil {
		t.Fatalf("AdminSv1SetAccount unexpected err: %v", err)
	}
	usageRecordID := utils.Sha1("usage-record-debit")
	resp, err := (&http.Client{Timeout: 5 * time.Second}).PostForm(usageRecordsURL, url.Values{
		"account":   {"1001"},
		"sessionID": {usageRecordID},
		"usage":     {"1m"},
	})
	if err != nil {
		t.Fatalf("PostForm unexpected err: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected HTTP status %s: %s", resp.Status, body)
	}
	if !strings.Contains(string(body), "OK=1") {
		t.Fatalf("unexpected reply body: %s", body)
	}

	var account utils.Account
	if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{
			TenantID: &utils.TenantID{ID: "1001"},
		}, &account); err != nil {
		t.Fatalf("AdminSv1GetAccount unexpected err: %v", err)
	}
	units := account.Balances["MONETARY"].Units
	if units == nil || units.Compare(utils.NewDecimal(9, 0)) != 0 {
		t.Errorf("unexpected monetary balance: %v, want 9", units)
	}

	var event map[string]any
	select {
	case event = <-exports:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for EEs export")
	}
	if !utils.OptAsBool(event, utils.MetaUR) {
		t.Errorf("unexpected *ur in export: %v", event[utils.MetaUR])
	}
	if got := utils.IfaceAsString(event[utils.MetaURID]); got != usageRecordID {
		t.Errorf("unexpected %s in export: %q, want %q", utils.MetaURID, got, usageRecordID)
	}
	var accountsCost utils.EventCharges
	if err := json.Unmarshal([]byte(utils.IfaceAsString(event[utils.MetaAccountsCost])), &accountsCost); err != nil {
		t.Fatalf("decoding *accountsCost: %v", err)
	}
	if accountsCost.Concretes == nil || accountsCost.Concretes.Compare(utils.NewDecimal(1, 0)) != 0 {
		t.Errorf("unexpected *accountsCost.Concretes: %v, want 1", accountsCost.Concretes)
	}
}

func TestUsageRecordsHTTPAttribute(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaInternal:
	case utils.MetaMySQL, utils.MetaRedis, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	attributeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = io.WriteString(w, `{"ID":"discount"}`)
	}))
	defer attributeServer.Close()

	cfgJSON := `{
"admins": {
	"enabled": true
},
"attributes": {
	"enabled": true,
	"opts": {
		"*profileIDs": [{"values": ["ATTR_PLAN", "ATTR_RATE"]}],
		"*processRuns": [{"value": "2"}]
	}
},
"rates": {
	"enabled": true
},
"accounts": {
	"enabled": true,
	"conns": {
		"*rates": [{"connIDs": ["*localhost"]}]
	}
},
"sessions": {
	"enabled": true,
	"conns": {
		"*attributes": [{"connIDs": ["*localhost"]}],
		"*accounts": [{"connIDs": ["*localhost"]}],
		"*rates": [{"connIDs": ["*localhost"]}]
	}
},
"httpAgent": [
	{
		"id": "usage_records",
		"url": "/usage-records",
		"conns": {
			"*sessions": [{"connIDs": ["*localhost"]}]
		},
		"requestPayload": "*url",
		"replyPayload": "*text",
		"requestProcessors": [
			{
				"id": "usage_record",
				"flags": ["*sessions"],
				"requestFields": [
					{"tag": "Account", "path": "*cgreq.Account", "type": "*variable", "value": "~*req.account", "mandatory": true},
					{"tag": "AnswerTime", "path": "*cgreq.AnswerTime", "type": "*variable", "value": "~*req.answerTime", "mandatory": true},
					{"tag": "OriginID", "path": "*opts.*originID", "type": "*variable", "value": "~*req.recordID", "mandatory": true},
					{"tag": "Usage", "path": "*opts.*usage", "type": "*variable", "value": "~*req.usage", "mandatory": true},
					{"tag": "Attributes", "path": "*opts.*attributes", "type": "*constant", "value": "true"},
					{"tag": "Rates", "path": "*opts.*rates", "type": "*constant", "value": "true"},
					{"tag": "Accounts", "path": "*opts.*accounts", "type": "*constant", "value": "true"},
					{"tag": "Debit", "path": "*opts.*debit", "type": "*constant", "value": "true"},
					{"tag": "UR", "path": "*opts.*ur", "type": "*constant", "value": "true"},
					{"tag": "BlockerError", "path": "*opts.*blockerError", "type": "*constant", "value": "true"}
				],
				"replyFields": [
					{
						"tag": "Error",
						"path": "*rep.Error",
						"type": "*variable",
						"value": "~*cgrep.Error",
						"filters": ["*notempty:~*cgrep.Error:"],
						"blocker": true
					},
					{"tag": "OK", "path": "*rep.OK", "type": "*constant", "value": "1"}
				]
			}
		]
	}
]
}`

	testEngine := engine.TestEngine{
		ConfigJSON: cfgJSON,
		DBCfg:      engine.InternalDBCfg,
		Encoding:   *utils.Encoding,
	}
	client, cfg := testEngine.Run(t)
	usageRecordsURL := "http://" + cfg.ListenCfg().HTTPListen + "/usage-records"

	httpAttributeType := utils.MetaHTTP + utils.HashtagSep + utils.IdxStart + attributeServer.URL + utils.IdxEnd
	attributeProfiles := []*utils.APIAttributeProfile{
		{
			ID: "ATTR_PLAN",
			Attributes: []*utils.ExternalAttribute{
				{
					Path:  "*req.Subscriber.Plan",
					Type:  httpAttributeType,
					Value: "~*req.Account",
				},
			},
		},
		{
			ID:        "ATTR_RATE",
			FilterIDs: []string{"*string:~*req.Subscriber.Plan.ID:discount"},
			Attributes: []*utils.ExternalAttribute{
				{
					Path:  "*req.RateGroup",
					Type:  utils.MetaVariable,
					Value: "~*req.Subscriber.Plan.ID",
				},
			},
		},
	}
	for _, profile := range attributeProfiles {
		if err := client.Call(context.Background(), utils.AdminSv1SetAttributeProfile,
			&utils.APIAttributeProfileWithAPIOpts{APIAttributeProfile: profile}, new(string)); err != nil {
			t.Fatalf("AdminSv1SetAttributeProfile %s: %v", profile.ID, err)
		}
	}

	if err := client.Call(context.Background(), utils.AdminSv1SetRateProfile,
		&utils.APIRateProfile{
			RateProfile: &utils.RateProfile{
				ID: "RP_TEST",
				Rates: map[string]*utils.Rate{
					"RT_DEFAULT": {
						ID:      "RT_DEFAULT",
						Weights: utils.DynamicWeights{{Weight: 0}},
						IntervalRates: []*utils.IntervalRate{
							{
								IntervalStart: utils.NewDecimal(0, 0),
								RecurrentFee:  utils.NewDecimal(1, 0),
								Unit:          utils.NewDecimal(int64(time.Minute), 0),
								Increment:     utils.NewDecimal(int64(time.Minute), 0),
							},
						},
					},
					"RT_DISCOUNT": {
						ID:        "RT_DISCOUNT",
						FilterIDs: []string{"*string:~*req.RateGroup:discount"},
						Weights:   utils.DynamicWeights{{Weight: 10}},
						IntervalRates: []*utils.IntervalRate{
							{
								IntervalStart: utils.NewDecimal(0, 0),
								RecurrentFee:  utils.NewDecimal(5, 1),
								Unit:          utils.NewDecimal(int64(time.Minute), 0),
								Increment:     utils.NewDecimal(int64(time.Minute), 0),
							},
						},
					},
				},
			},
		}, new(string)); err != nil {
		t.Fatalf("AdminSv1SetRateProfile: %v", err)
	}
	if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
		&utils.AccountWithAPIOpts{
			Account: &utils.Account{
				ID:        "test",
				FilterIDs: []string{"*string:~*req.Account:test"},
				Balances: map[string]*utils.Balance{
					"JAN": {
						ID:    "JAN",
						Type:  utils.MetaConcrete,
						Units: utils.NewDecimal(10, 0),
						FilterIDs: []string{
							"*string:~*req.Subscriber.Plan.ID:discount",
							"*ai:~*req.AnswerTime:2026-01-01T00:00:00Z|2026-02-01T00:00:00Z",
						},
					},
					"FEB": {
						ID:    "FEB",
						Type:  utils.MetaConcrete,
						Units: utils.NewDecimal(10, 0),
						FilterIDs: []string{
							"*string:~*req.Subscriber.Plan.ID:discount",
							"*ai:~*req.AnswerTime:2026-02-01T00:00:00Z|2026-03-01T00:00:00Z",
						},
					},
				},
			},
		}, new(string)); err != nil {
		t.Fatalf("AdminSv1SetAccount: %v", err)
	}

	records := []struct {
		id         string
		answerTime string
		usage      string
	}{
		{
			id:         "february",
			answerTime: "2026-02-15T10:00:00Z",
			usage:      "2m",
		},
		{
			id:         "january",
			answerTime: "2026-01-15T10:00:00Z",
			usage:      "1m",
		},
	}
	httpClient := &http.Client{Timeout: 5 * time.Second}
	for _, record := range records {
		resp, err := httpClient.PostForm(usageRecordsURL, url.Values{
			"account":    {"test"},
			"recordID":   {record.id},
			"answerTime": {record.answerTime},
			"usage":      {record.usage},
		})
		if err != nil {
			t.Fatalf("PostForm %s: %v", record.id, err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PostForm %s returned %s: %s", record.id, resp.Status, body)
		}
		if !strings.Contains(string(body), "OK=1") {
			t.Fatalf("PostForm %s returned %q", record.id, body)
		}
	}

	var account utils.Account
	if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{
			TenantID: &utils.TenantID{ID: "test"},
		}, &account); err != nil {
		t.Fatalf("AdminSv1GetAccount: %v", err)
	}
	wantBalances := []struct {
		id    string
		units *utils.Decimal
	}{
		{id: "JAN", units: utils.NewDecimal(95, 1)},
		{id: "FEB", units: utils.NewDecimal(9, 0)},
	}
	for _, want := range wantBalances {
		balance := account.Balances[want.id]
		if balance == nil || balance.Units == nil || balance.Units.Compare(want.units) != 0 {
			t.Errorf("%s balance = %v, want %v", want.id, balance, want.units)
		}
	}
}

func TestUsageRecordsRerating(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaMySQL:
	case utils.MetaInternal, utils.MetaRedis, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	testEngine := engine.TestEngine{
		ConfigJSON: `{
"admins": {
	"enabled": true,
	"conns": {
		"*ers": [{"connIDs": ["*localhost"]}]
	}
},
"rates": {
	"enabled": true
},
"accounts": {
	"enabled": true,
	"conns": {
		"*rates": [{"connIDs": ["*localhost"]}]
	}
},
"sessions": {
	"enabled": true,
	"conns": {
		"*accounts": [{"connIDs": ["*localhost"]}],
		"*rates": [{"connIDs": ["*localhost"]}],
		"*ees": [{"connIDs": ["*localhost"]}]
	}
},
"ees": {
	"enabled": true,
	"exporters": [
		{
			"id": "usage_records",
			"type": "*cgrur",
			"exportPath": "*mysql://cgrates:CGRateS.org@127.0.0.1:3306",
			"opts": {
				"sqlDBName": "cgrates",
				"sqlTableName": "urs"
			},
			"synchronous": true,
			"blocker": true,
			"attempts": 1,
			"failedPostsDir": "*none"
		}
	]
},
"ers": {
	"enabled": true,
	"conns": {
		"*sessions": [{"connIDs": ["*localhost"]}]
	},
	"readers": [
		{
			"id": "cgrur",
			"runDelay": "0",
			"type": "*cgrur",
			"sourcePath": "*mysql://cgrates:CGRateS.org@127.0.0.1:3306",
			"processedPath": "",
			"flags": ["*sessions"],
			"opts": {
				"sqlDBName": "cgrates",
				"sqlTableName": "urs"
			},
			"fields": [
				{"tag": "Refund", "path": "*opts.*refund", "type": "*constant", "value": "true"},
				{"tag": "BlockerError", "path": "*opts.*blockerError", "type": "*constant", "value": "true"}
			]
		},
		{
			"id": "GetURs",
			"concurrentRequests": 1,
			"runDelay": "0",
			"type": "*cgrur",
			"sourcePath": "*mysql://cgrates:CGRateS.org@127.0.0.1:3306",
			"processedPath": "",
			"flags": ["*sessions"],
			"fields": [
				{"tag": "NoRate", "path": "*opts.*rates", "type": "*constant", "value": "false"}, // make sure we dont rate what we get
				{"tag": "NoRefund", "path": "*opts.*refund", "type": "*constant", "value": "false"},
				{"tag": "NoDebit", "path": "*opts.*debit", "type": "*constant", "value": "false"},
				{"tag": "NoEEs", "path": "*opts.*ees", "type": "*constant", "value": "false"},
			],
			"opts": {
				"sqlDBName": "cgrates",
				"sqlTableName": "urs"
			},
		},
		{
			"id": "RemoveURs",
			"runDelay": "0",
			"concurrentRequests": 1,
			"type": "*cgrur",
			"sourcePath": "*mysql://cgrates:CGRateS.org@127.0.0.1:3306",
			"processedPath": "*delete", // delete the UR after finding/reading it
			"flags": ["*sessions"],
			"fields": [
				{"tag": "NoRate", "path": "*opts.*rates", "type": "*constant", "value": "false"}, // make sure we dont rate what we get
				{"tag": "NoRefund", "path": "*opts.*refund", "type": "*constant", "value": "false"},
				{"tag": "NoDebit", "path": "*opts.*debit", "type": "*constant", "value": "false"},
				{"tag": "NoEEs", "path": "*opts.*ees", "type": "*constant", "value": "false"},
			],
			"opts": {
				"sqlDBName": "cgrates",
				"sqlTableName": "urs"
			},
		},
	]
},
"httpAgent": [
	{
		"id": "usage_records",
		"url": "/usage-records",
		"conns": {
			"*sessions": [{"connIDs": ["*localhost"]}]
		},
		"requestPayload": "*url",
		"replyPayload": "*text",
		"requestProcessors": [
			{
				"id": "usage_record",
				"flags": ["*sessions"],
				"requestFields": [
					{"tag": "Account", "path": "*cgreq.Account", "type": "*variable", "value": "~*req.account", "mandatory": true},
					{"tag": "OriginID", "path": "*opts.*originID", "type": "*variable", "value": "~*req.urID", "mandatory": true},
					{"tag": "URID", "path": "*opts.*urID", "type": "*variable", "value": "~*req.urID", "mandatory": true},
					{"tag": "Usage", "path": "*opts.*usage", "type": "*variable", "value": "~*req.usage", "mandatory": true},
					{"tag": "Rates", "path": "*opts.*rates", "type": "*constant", "value": "true"},
					{"tag": "Accounts", "path": "*opts.*accounts", "type": "*constant", "value": "true"},
					{"tag": "Debit", "path": "*opts.*debit", "type": "*constant", "value": "true"},
					{"tag": "UR", "path": "*opts.*ur", "type": "*constant", "value": "true"},
					{"tag": "EEs", "path": "*opts.*ees", "type": "*constant", "value": "true"}
				],
				"replyFields": [
					{
						"tag": "Error",
						"path": "*rep.Error",
						"type": "*variable",
						"value": "~*cgrep.Error",
						"filters": ["*notempty:~*cgrep.Error:"],
						"blocker": true
					},
					{"tag": "OK", "path": "*rep.OK", "type": "*constant", "value": "1"}
				]
			}
		]
	}
]
}`,
		DBCfg:            engine.MySQLDBCfg,
		Encoding:         *utils.Encoding,
		GracefulShutdown: true,
	}
	client, cfg := testEngine.Run(t)
	usageRecordsURL := "http://" + cfg.ListenCfg().HTTPListen + "/usage-records"
	db, err := gorm.Open(mysql.Open(fmt.Sprintf(dbConnString, "cgrates")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	setRate := func(cost int64) {
		t.Helper()
		if err := client.Call(context.Background(), utils.AdminSv1SetRateProfile,
			&utils.APIRateProfile{
				RateProfile: &utils.RateProfile{
					ID: "RP_USAGE_RECORD",
					Rates: map[string]*utils.Rate{
						"RT_USAGE_RECORD": {
							ID: "RT_USAGE_RECORD",
							IntervalRates: []*utils.IntervalRate{
								{
									IntervalStart: utils.NewDecimal(0, 0),
									RecurrentFee:  utils.NewDecimal(cost, 0),
									Unit:          utils.NewDecimal(int64(time.Minute), 0),
									Increment:     utils.NewDecimal(int64(time.Minute), 0),
								},
							},
						},
					},
				},
				APIOpts: map[string]any{utils.MetaRateSOverwrite: true},
			}, new(string)); err != nil {
			t.Fatal(err)
		}
	}
	setRate(1)

	for _, accountID := range []string{"1001", "1002"} {
		if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
			&utils.AccountWithAPIOpts{
				Account: &utils.Account{
					ID:        accountID,
					FilterIDs: []string{fmt.Sprintf("*string:~*req.Account:%s", accountID)},
					Balances: map[string]*utils.Balance{
						"MONETARY": {
							ID:    "MONETARY",
							Type:  utils.MetaConcrete,
							Units: utils.NewDecimal(10, 0),
						},
					},
				},
			}, new(string)); err != nil {
			t.Fatal(err)
		}
	}

	records := []struct {
		account string
		urID    string
	}{
		{account: "1001", urID: "usage-record-1001-1"},
		{account: "1001", urID: "usage-record-1001-2"},
		{account: "1002", urID: "usage-record-1002-1"},
		{account: "1002", urID: "usage-record-1002-2"},
	}
	httpClient := &http.Client{Timeout: 5 * time.Second}
	for _, record := range records {
		resp, err := httpClient.PostForm(usageRecordsURL, url.Values{
			"account": {record.account},
			"urID":    {record.urID},
			"usage":   {"1m"},
		})
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PostForm returned %s: %s", resp.Status, body)
		}
		if !strings.Contains(string(body), "OK=1") {
			t.Fatalf("PostForm returned %q", body)
		}
	}

	type usageRecord struct {
		account string
		cost    *utils.Decimal
	}
	getURs := func() map[string]usageRecord {
		t.Helper()
		var rows []*sessions.V1ProcessEventReply
		if err := client.Call(context.Background(), utils.ErSv1ProcessReaderEvents,
			&ers.V1RunReaderParams{
				ReaderID: "GetURs", // call reader that  only gets urs without refunding/rerating
			}, &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != len(records) {
			t.Fatalf("got %v URs, \nwant %v", utils.ToJSON(rows), records)
		}
		urs := make(map[string]usageRecord, len(rows))
		for _, ur := range rows {
			urID := utils.IfaceAsString(ur.UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaURID])
			if urID == "" {
				t.Fatal("UR has no *urID")
			}
			if _, has := urs[urID]; has {
				t.Fatalf("duplicate *urID %q", urID)
			}
			value, has := ur.UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaAccountsCost]
			if !has {
				t.Fatalf("UR %q has no *accountsCost", urID)
			}
			b, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			var accountsCost utils.EventCharges
			if err := json.Unmarshal(b, &accountsCost); err != nil {
				t.Fatal(err)
			}
			urs[urID] = usageRecord{
				account: utils.IfaceAsString(ur.UsageRecords[utils.MetaPrimary].Event[utils.AccountField]),
				cost:    accountsCost.Concretes,
			}
		}
		return urs
	}
	checkURs := func(want map[string]int64) {
		t.Helper()
		urs := getURs()
		for _, record := range records {
			ur, has := urs[record.urID]
			if !has {
				t.Errorf("UR %q not found", record.urID)
				continue
			}
			if ur.account != record.account {
				t.Errorf("%s Account = %q, want %q", record.urID, ur.account, record.account)
			}
			cost := want[record.account]
			if ur.cost == nil || ur.cost.Compare(utils.NewDecimal(cost, 0)) != 0 {
				t.Errorf("%s *accountsCost.Concretes = %v, want %d", record.urID, ur.cost, cost)
			}
		}
	}
	checkBalance := func(accountID string, want int64) {
		t.Helper()
		var account utils.Account
		if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{ID: accountID},
			}, &account); err != nil {
			t.Fatal(err)
		}
		balance := account.Balances["MONETARY"]
		if balance == nil || balance.Units == nil || balance.Units.Compare(utils.NewDecimal(want, 0)) != 0 {
			t.Errorf("%s balance = %v, want %d", accountID, balance, want)
		}
	}

	checkURs(map[string]int64{"1001": 1, "1002": 1})
	checkBalance("1001", 8)
	checkBalance("1002", 8)

	setRate(2)
	if err := client.Call(context.Background(), utils.ErSv1RunReader,
		&ers.V1RunReaderParams{
			ReaderID: "cgrur",
			Filters:  []string{"*string:~*req.event.Account:1001"},
		}, new(string)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		urs := getURs()
		for _, record := range records {
			if record.account != "1001" {
				continue
			}
			ur := urs[record.urID]
			if ur.cost == nil || ur.cost.Compare(utils.NewDecimal(2, 0)) != 0 {
				return false
			}
		}
		return true
	}, "not all URs for 1001 cost 2", 5*time.Second)

	checkURs(map[string]int64{"1001": 2, "1002": 1})
	checkBalance("1001", 6)
	checkBalance("1002", 8)
	// make sure cost is 1 for the urs that will be left over
	urs := getURs()
	if ur, has := urs["usage-record-1002-1"]; has {
		if ur.cost == nil || ur.cost.Compare(utils.NewDecimal(1, 0)) != 0 {
			t.Errorf("expected <%v>, received <%v>", utils.NewDecimal(2, 0), utils.ToJSON(ur.cost))
		}
	} else {
		t.Errorf("expected 1002 UR, received <%v>", urs)
	}
	if ur, has := urs["usage-record-1002-2"]; has {
		if ur.cost == nil || ur.cost.Compare(utils.NewDecimal(1, 0)) != 0 {
			t.Errorf("expected <%v>, received <%v>", utils.NewDecimal(2, 0), utils.ToJSON(ur.cost))
		}
	} else {
		t.Errorf("expected 1002 UR, received <%v>", urs)
	}
	// remove UsageRecords matching event.Account:1001 using ProcessReaderEvents
	var rows []*sessions.V1ProcessEventReply
	if err := client.Call(context.Background(), utils.ErSv1ProcessReaderEvents,
		&ers.V1RunReaderParams{
			ReaderID: "RemoveURs", // call reader that gets urs and deletes them without refunding/rerating
			Filters:  []string{"*string:~*req.event.Account:1001"},
		}, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d URs, want %d", len(rows), 2)
	}
	records = records[2:]
	urs = getURs()
	if ur, has := urs["usage-record-1002-1"]; has {
		if ur.cost == nil || ur.cost.Compare(utils.NewDecimal(1, 0)) != 0 {
			t.Errorf("expected <%v>, received <%v>", utils.NewDecimal(2, 0), utils.ToJSON(ur.cost))
		}
	} else {
		t.Errorf("expected 1002 UR, received <%v>", urs)
	}
	if ur, has := urs["usage-record-1002-2"]; has {
		if ur.cost == nil || ur.cost.Compare(utils.NewDecimal(1, 0)) != 0 {
			t.Errorf("expected <%v>, received <%v>", utils.NewDecimal(2, 0), utils.ToJSON(ur.cost))
		}
	} else {
		t.Errorf("expected 1002 UR, received <%v>", urs)
	}

	// remove UsageRecords matching event.Account:1002 using RunReader
	var reply string
	if err := client.Call(context.Background(), utils.ErSv1RunReader,
		&ers.V1RunReaderParams{
			ReaderID: "RemoveURs", // call reader that gets urs and deletes them without refunding/rerating
			Filters:  []string{"*string:~*req.event.Account:1002"},
		}, &reply); err != nil {
		t.Fatal(err)
	}
	records = []struct{ account, urID string }{}
	urs = getURs()
	if len(urs) != 0 {
		t.Fatalf("expected 0 UR, got <%v>", urs)
	}
}

func TestUsageRecordsGetURsRerating(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaMySQL:
	case utils.MetaInternal, utils.MetaRedis, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	testEngine := engine.TestEngine{
		ConfigJSON: `{
"logger": {
	"level": 7,	
},
"admins": {
	"enabled": true,
	"conns": {
		"*ers": [{"connIDs": ["*localhost"]}],
	}
},
"rates": {
	"enabled": true
},
"accounts": {
	"enabled": true,
	"conns": {
		"*rates": [{"connIDs": ["*localhost"]}]
	}
},
"sessions": {
	"enabled": true,
	"conns": {
		"*accounts": [{"connIDs": ["*localhost"]}],
		"*rates": [{"connIDs": ["*localhost"]}],
		"*ees": [{"connIDs": ["*localhost"]}]
	}
},
"ees": {
	"enabled": true,
	"exporters": [
		{
			"id": "usage_records",
			"type": "*cgrur",
			"exportPath": "*mysql://cgrates:CGRateS.org@127.0.0.1:3306",
			"opts": {
				"sqlDBName": "cgrates",
				"sqlTableName": "urs"
			},
			"synchronous": true,
			"blocker": true,
			"attempts": 1,
			"failedPostsDir": "*none"
		}
	]
},
"ers": {
	"enabled": true,
	"conns": {
		"*sessions": [{"connIDs": ["*localhost"]}]
	},
	"readers": [
		{
			"id": "cgrur",
			"runDelay": "0",
			"type": "*cgrur",
			"sourcePath": "*mysql://cgrates:CGRateS.org@127.0.0.1:3306",
			"processedPath": "",
			"flags": ["*sessions"],
			"opts": {
				"sqlDBName": "cgrates",
				"sqlTableName": "urs"
			},
			"fields": [
				{"tag": "Refund", "path": "*opts.*refund", "type": "*constant", "value": "true"},
				{"tag": "BlockerError", "path": "*opts.*blockerError", "type": "*constant", "value": "true"}
			]
		},
		{
			"id": "GetURs",
			"runDelay": "0",
			"concurrentRequests": 1,
			"type": "*cgrur",
			"sourcePath": "*mysql://cgrates:CGRateS.org@127.0.0.1:3306",
			"processedPath": "",
			"flags": ["*sessions"],
			"fields": [
				{"tag": "NoRate", "path": "*opts.*rates", "type": "*constant", "value": "false"}, // make sure we dont rate what we get
				{"tag": "NoRefund", "path": "*opts.*refund", "type": "*constant", "value": "false"},
				{"tag": "NoDebit", "path": "*opts.*debit", "type": "*constant", "value": "false"},
				{"tag": "NoEEs", "path": "*opts.*ees", "type": "*constant", "value": "false"},
			],
			"opts": {
				"sqlDBName": "cgrates",
				"sqlTableName": "urs"
			},
		},
		{
			"id": "RemoveURs",
			"runDelay": "0",
			"concurrentRequests": 1,
			"type": "*cgrur",
			"sourcePath": "*mysql://cgrates:CGRateS.org@127.0.0.1:3306",
			"processedPath": "*delete", // delete the UR after finding/reading it
			"flags": ["*dryRun"],
			"opts": {
				"sqlDBName": "cgrates",
				"sqlTableName": "urs"
			},
		},
	]
},
"httpAgent": [
	{
		"id": "usage_records",
		"url": "/usage-records",
		"conns": {
			"*sessions": [{"connIDs": ["*localhost"]}]
		},
		"requestPayload": "*url",
		"replyPayload": "*text",
		"requestProcessors": [
			{
				"id": "usage_record",
				"flags": ["*sessions"],
				"requestFields": [
					{"tag": "Account", "path": "*cgreq.Account", "type": "*variable", "value": "~*req.account", "mandatory": true},
					{"tag": "OriginID", "path": "*opts.*originID", "type": "*variable", "value": "~*req.urID", "mandatory": true},
					{"tag": "URID", "path": "*opts.*urID", "type": "*variable", "value": "~*req.urID", "mandatory": true},
					{"tag": "Usage", "path": "*opts.*usage", "type": "*variable", "value": "~*req.usage", "mandatory": true},
					{"tag": "Rates", "path": "*opts.*rates", "type": "*constant", "value": "true"},
					{"tag": "Accounts", "path": "*opts.*accounts", "type": "*constant", "value": "true"},
					{"tag": "Debit", "path": "*opts.*debit", "type": "*constant", "value": "true"},
					{"tag": "UR", "path": "*opts.*ur", "type": "*constant", "value": "true"},
					{"tag": "EEs", "path": "*opts.*ees", "type": "*constant", "value": "true"}
				],
				"replyFields": [
					{
						"tag": "Error",
						"path": "*rep.Error",
						"type": "*variable",
						"value": "~*cgrep.Error",
						"filters": ["*notempty:~*cgrep.Error:"],
						"blocker": true
					},
					{"tag": "OK", "path": "*rep.OK", "type": "*constant", "value": "1"}
				]
			}
		]
	}
]
}`,
		DBCfg:            engine.MySQLDBCfg,
		Encoding:         *utils.Encoding,
		GracefulShutdown: true,
	}
	client, cfg := testEngine.Run(t)
	usageRecordsURL := "http://" + cfg.ListenCfg().HTTPListen + "/usage-records"

	setRate := func(cost int64) {
		t.Helper()
		if err := client.Call(context.Background(), utils.AdminSv1SetRateProfile,
			&utils.APIRateProfile{
				RateProfile: &utils.RateProfile{
					ID: "RP_USAGE_RECORD",
					Rates: map[string]*utils.Rate{
						"RT_USAGE_RECORD": {
							ID: "RT_USAGE_RECORD",
							IntervalRates: []*utils.IntervalRate{
								{
									IntervalStart: utils.NewDecimal(0, 0),
									RecurrentFee:  utils.NewDecimal(cost, 0),
									Unit:          utils.NewDecimal(int64(time.Minute), 0),
									Increment:     utils.NewDecimal(int64(time.Minute), 0),
								},
							},
						},
					},
				},
				APIOpts: map[string]any{utils.MetaRateSOverwrite: true},
			}, new(string)); err != nil {
			t.Fatal(err)
		}
	}
	setRate(1)

	for _, accountID := range []string{"1001", "1002"} {
		if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
			&utils.AccountWithAPIOpts{
				Account: &utils.Account{
					ID:        accountID,
					FilterIDs: []string{fmt.Sprintf("*string:~*req.Account:%s", accountID)},
					Balances: map[string]*utils.Balance{
						"MONETARY": {
							ID:    "MONETARY",
							Type:  utils.MetaConcrete,
							Units: utils.NewDecimal(10, 0),
						},
					},
				},
			}, new(string)); err != nil {
			t.Fatal(err)
		}
	}

	records := []struct {
		account string
		urID    string
	}{
		{account: "1001", urID: "usage-record-1001-1"},
		{account: "1001", urID: "usage-record-1001-2"},
		{account: "1002", urID: "usage-record-1002-1"},
		{account: "1002", urID: "usage-record-1002-2"},
	}
	httpClient := &http.Client{Timeout: 5 * time.Second}
	for _, record := range records {
		resp, err := httpClient.PostForm(usageRecordsURL, url.Values{
			"account": {record.account},
			"urID":    {record.urID},
			"usage":   {"1m"},
		})
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PostForm returned %s: %s", resp.Status, body)
		}
		if !strings.Contains(string(body), "OK=1") {
			t.Fatalf("PostForm returned %q", body)
		}
	}

	type usageRecord struct {
		account string
		cost    *utils.Decimal
	}
	getURs := func() map[string]usageRecord {
		t.Helper()
		var rows []*sessions.V1ProcessEventReply
		if err := client.Call(context.Background(), utils.ErSv1ProcessReaderEvents,
			&ers.V1RunReaderParams{
				ReaderID: "GetURs", // call reader that only gets urs without refunding/rerating
			}, &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != len(records) {
			t.Fatalf("got %d URs, want %d", len(rows), len(records))
		}
		urs := make(map[string]usageRecord, len(rows))
		for _, ur := range rows {
			urID := utils.IfaceAsString(ur.UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaURID])
			if urID == "" {
				t.Fatal("UR has no *urID")
			}
			if _, has := urs[urID]; has {
				t.Fatalf("duplicate *urID %q", urID)
			}
			value, has := ur.UsageRecords[utils.MetaPrimary].APIOpts[utils.MetaAccountsCost]
			if !has {
				t.Fatalf("UR %q has no *accountsCost", urID)
			}
			b, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			var accountsCost utils.EventCharges
			if err := json.Unmarshal(b, &accountsCost); err != nil {
				t.Fatal(err)
			}
			urs[urID] = usageRecord{
				account: utils.IfaceAsString(ur.UsageRecords[utils.MetaPrimary].Event[utils.AccountField]),
				cost:    accountsCost.Concretes,
			}
		}
		return urs
	}
	checkURs := func(want map[string]int64) {
		t.Helper()
		urs := getURs()
		for _, record := range records {
			ur, has := urs[record.urID]
			if !has {
				t.Errorf("UR %q not found", record.urID)
				continue
			}
			if ur.account != record.account {
				t.Errorf("%s Account = %q, want %q", record.urID, ur.account, record.account)
			}
			cost := want[record.account]
			if ur.cost == nil || ur.cost.Compare(utils.NewDecimal(cost, 0)) != 0 {
				t.Errorf("%s *accountsCost.Concretes = %v, want %d", record.urID, ur.cost, cost)
			}
		}
	}
	checkBalance := func(accountID string, want int64) {
		t.Helper()
		var account utils.Account
		if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{ID: accountID},
			}, &account); err != nil {
			t.Fatal(err)
		}
		balance := account.Balances["MONETARY"]
		if balance == nil || balance.Units == nil || balance.Units.Compare(utils.NewDecimal(want, 0)) != 0 {
			t.Errorf("%s balance = %v, want %d", accountID, balance, want)
		}
	}

	checkURs(map[string]int64{"1001": 1, "1002": 1})
	checkBalance("1001", 8)
	checkBalance("1002", 8)

	setRate(2)
	if err := client.Call(context.Background(), utils.ErSv1ProcessReaderEvents,
		&ers.V1RunReaderParams{
			ReaderID: "cgrur", // reader that gets and refunds/rerates URs
			Filters:  []string{"*string:~*req.event.Account:1001"},
		}, new([]*sessions.V1ProcessEventReply)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		urs := getURs()
		for _, record := range records {
			if record.account != "1001" {
				continue
			}
			ur := urs[record.urID]
			if ur.cost == nil || ur.cost.Compare(utils.NewDecimal(2, 0)) != 0 {
				return false
			}
		}
		return true
	}, "not all URs for 1001 cost 2", 5*time.Second)

	checkURs(map[string]int64{"1001": 2, "1002": 1})
	checkBalance("1001", 6)
	checkBalance("1002", 8)
	// remove all UsageRecords using RunReader
	var reply string
	if err := client.Call(context.Background(), utils.ErSv1RunReader,
		&ers.V1RunReaderParams{
			ReaderID: "RemoveURs", // call reader that gets urs and deletes them without refunding/rerating
		}, &reply); err != nil {
		t.Fatal(err)
	}
	records = []struct{ account, urID string }{}
	urs := getURs()
	if len(urs) != 0 {
		t.Fatalf("expected 0 UR, got <%v>", urs)
	}
}
