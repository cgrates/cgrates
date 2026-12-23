//go:build integration
// +build integration

// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package sessions

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/cgrates/birpc"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

func TestSessionSv1ProcessEventRoutes(t *testing.T) {
	var dbcfg engine.DBCfg
	switch *utils.DBType {
	case utils.MetaInternal:
		dbcfg = engine.InternalDBCfg
	case utils.MetaRedis:
		dbcfg = engine.RedisDBCfg
	case utils.MetaMySQL:
		dbcfg = engine.MySQLDBCfg
	case utils.MetaMongo:
		dbcfg = engine.MongoDBCfg
	case utils.MetaPostgres:
		dbcfg = engine.PostgresDBCfg
	default:
		t.Fatal("unsupported dbtype value")
	}

	ng := engine.TestEngine{
		ConfigJSON: `{
            "logger": {
                "level": 7
            },
            "sessions": {
                "enabled": true,
                "conns": {
                    "*routes": [{"connIDs": ["*localhost"]}]
                }
            },
            "routes": {
                "enabled": true,
                "indexedSelects": true,
                "stringIndexedFields": ["*req.Account"]
            },
            "chargers": {
                "enabled": true
            },
            "admins": {
                "enabled": true
            }
            }`,
		DBCfg:    dbcfg,
		Encoding: *utils.Encoding,
		// LogBuffer: new(bytes.Buffer),
	}

	client, _ := ng.Run(t)

	// t.Cleanup(func() {
	// 	if ng.LogBuffer != nil {
	// 		fmt.Println(ng.LogBuffer)
	// 	}
	// })

	engine.WaitForServiceStart(t, client, utils.AdminS, time.Second)
	var reply string
	if err := client.Call(context.Background(), utils.AdminSv1SetFilter,
		&engine.FilterWithAPIOpts{
			Filter: &engine.Filter{
				Tenant: "cgrates.org",
				ID:     "FLTR_DEST_1003",
				Rules: []*engine.FilterRule{
					{
						Type:    utils.MetaString,
						Element: "~*req.Destination",
						Values:  []string{"1003"},
					},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetFilter failed: %v", err)
	}

	if err := client.Call(context.Background(), utils.AdminSv1SetRouteProfile,
		&utils.RouteProfileWithAPIOpts{
			RouteProfile: &utils.RouteProfile{
				Tenant:    "cgrates.org",
				ID:        "ROUTE_ACNT_1001",
				FilterIDs: []string{"*string:~*req.Account:1001"},
				Weights: utils.DynamicWeights{
					{Weight: 0},
				},
				Sorting: utils.MetaWeight,
				Routes: []*utils.Route{
					{
						ID:        "vendor1",
						FilterIDs: []string{"FLTR_DEST_1003"},
						Weights:   utils.DynamicWeights{{Weight: 10}},
						Blockers:  utils.DynamicBlockers{{Blocker: false}},
					},
					{
						ID:       "vendor2",
						Weights:  utils.DynamicWeights{{Weight: 20}},
						Blockers: utils.DynamicBlockers{{Blocker: false}},
					},
					{
						ID:       "vendor3",
						Weights:  utils.DynamicWeights{{Weight: 40}},
						Blockers: utils.DynamicBlockers{{Blocker: false}},
					},
					{
						ID:       "vendor4",
						Weights:  utils.DynamicWeights{{Weight: 35}},
						Blockers: utils.DynamicBlockers{{Blocker: false}},
					},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetRouteProfile failed: %v", err)
	}

	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       "cgrates.org",
				ID:           "CGR_DEFAULT",
				RunID:        utils.MetaDefault,
				AttributeIDs: []string{utils.MetaNone},
				Weights: utils.DynamicWeights{
					{Weight: 0},
				},
				Blockers: utils.DynamicBlockers{
					{Blocker: false},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile failed: %v", err)
	}

	t.Run("noFlags", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noFlags",
				APIOpts: map[string]any{
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
				},
			}, &rply)

		if err != nil {
			t.Fatalf("ProcessEvent failed without Routes flags: %v", err)
		}
		if len(rply.RouteProfiles) > 0 {
			t.Errorf("RouteProfiles should be empty without *routes flag, got: %v", rply.RouteProfiles)
		}
	})

	t.Run("noMatchingProfileBlockerError", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noMatchingProfileBlockerError",
				APIOpts: map[string]any{
					utils.MetaRoutes:          true,
					utils.OptsSesBlockerError: true,
					utils.MetaOriginID:        "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "9999",
					utils.Destination:  "9999",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
				},
			}, &rply)

		if err == nil {
			t.Error("expected ROUTES_ERROR:NOT_FOUND, got nil")
		} else if !strings.Contains(err.Error(), "NOT_FOUND") {
			t.Errorf("expected ROUTES_ERROR:NOT_FOUND, got: %v", err)
		}
		if len(rply.RouteProfiles) > 0 {
			t.Errorf("RouteProfiles should be empty on error, got: %v", rply.RouteProfiles)
		}
	})

	t.Run("noMatchingProfileNonBlockerError", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noMatchingProfileNonBlockerError",
				APIOpts: map[string]any{
					utils.MetaRoutes:          true,
					utils.OptsSesBlockerError: false,
					utils.MetaOriginID:        "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "9999",
					utils.Destination:  "9999",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
				},
			}, &rply)

		if err == nil {
			t.Error("expected PARTIALLY_EXECUTED, got nil")
		} else if err.Error() != utils.ErrPartiallyExecuted.Error() {
			t.Errorf("expected PARTIALLY_EXECUTED, got: %v", err)
		}
		if len(rply.RouteProfiles) > 0 {
			t.Errorf("RouteProfiles should be empty on error, got: %v", rply.RouteProfiles)
		}
	})

	t.Run("withRoutesFlag", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "withRoutesFlag",
				APIOpts: map[string]any{
					utils.MetaRoutes:   true,
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
				},
			}, &rply)

		if err != nil {
			t.Fatalf("ProcessEvent failed with *routes flag: %v", err)
		}
		if rply.RouteProfiles == nil {
			t.Fatal("RouteProfiles should not be nil with *routes flag")
		}

		sortedRoutes, ok := rply.RouteProfiles[utils.MetaPrimary]
		if !ok || len(sortedRoutes) == 0 {
			t.Fatal("no RouteProfiles entry for *primary RunID")
		}

		if sortedRoutes[0].ProfileID != "ROUTE_ACNT_1001" {
			t.Errorf("ProfileID = %s, want ROUTE_ACNT_1001", sortedRoutes[0].ProfileID)
		}
		if len(sortedRoutes[0].Routes) == 0 {
			t.Fatal("Expected at least one route in the sorted list")
		}
		if sortedRoutes[0].Routes[0].RouteID != "vendor3" {
			t.Errorf("First RouteID = %s, want vendor3 (highest weight 40)", sortedRoutes[0].Routes[0].RouteID)
		}
	})

	t.Run("withRoutesFlagNoFilterMatch", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "withRoutesFlagNoFilterMatch",
				APIOpts: map[string]any{
					utils.MetaRoutes:   true,
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "2001",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
				},
			}, &rply)

		if err != nil {
			t.Fatalf("ProcessEvent failed: %v", err)
		}
		if rply.RouteProfiles == nil {
			t.Fatal("RouteProfiles should not be nil")
		}

		sortedRoutes, ok := rply.RouteProfiles[utils.MetaPrimary]
		if !ok || len(sortedRoutes) == 0 {
			t.Fatal("no RouteProfiles entry for *primary RunID")
		}

		if len(sortedRoutes[0].Routes) != 3 {
			t.Errorf("Expected 3 routes (vendor1 excluded by filter), got %d", len(sortedRoutes[0].Routes))
		}
		for _, r := range sortedRoutes[0].Routes {
			if r.RouteID == "vendor1" {
				t.Error("vendor1 should be excluded (FLTR_DEST_1003 does not match destination 2001)")
			}
		}
	})
}
func TestSessionSv1ProcessEventStats(t *testing.T) {
	var dbcfg engine.DBCfg
	switch *utils.DBType {
	case utils.MetaInternal:
		dbcfg = engine.InternalDBCfg
	case utils.MetaRedis:
		dbcfg = engine.RedisDBCfg
	case utils.MetaMySQL:
		dbcfg = engine.MySQLDBCfg
	case utils.MetaMongo:
		dbcfg = engine.MongoDBCfg
	case utils.MetaPostgres:
		dbcfg = engine.PostgresDBCfg
	default:
		t.Fatal("unsupported dbtype value")
	}

	ng := engine.TestEngine{
		ConfigJSON: `{
"logger": {
	"level": 7
},
"sessions": {
	"enabled": true,
	"conns": {
		"*stats": [{"tenant":"","filterIDs":[],"connIDs":["*localhost"]}]
	}
},
"stats": {
	"enabled": true,
	"storeInterval": "-1",
	"indexedSelects": true,
	"stringIndexedFields": ["*req.Account"]
},
"chargers": {
	"enabled": true
},
"admins": {
	"enabled": true
}
}`,
		DBCfg:    dbcfg,
		Encoding: *utils.Encoding,
		// LogBuffer: new(bytes.Buffer),
	}

	client, _ := ng.Run(t)

	// t.Cleanup(func() {
	// 	if ng.LogBuffer != nil {
	// 		fmt.Println(ng.LogBuffer)
	// 	}
	// })

	var reply string
	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       "cgrates.org",
				ID:           "CGR_DEFAULT",
				RunID:        utils.MetaDefault,
				AttributeIDs: []string{utils.MetaNone},
				Weights: utils.DynamicWeights{
					{Weight: 0},
				},
				Blockers: utils.DynamicBlockers{
					{Blocker: false},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile failed: %v", err)
	}

	if err := client.Call(context.Background(), utils.AdminSv1SetStatQueueProfile,
		&utils.StatQueueProfileWithAPIOpts{
			StatQueueProfile: &utils.StatQueueProfile{
				Tenant:    "cgrates.org",
				ID:        "SQ_ACNT_1001",
				FilterIDs: []string{"*string:~*req.Account:1001"},
				Weights: utils.DynamicWeights{
					{Weight: 10},
				},
				Blockers: utils.DynamicBlockers{
					{Blocker: false},
				},
				QueueLength:  100,
				TTL:          -1,
				MinItems:     0,
				Stored:       false,
				ThresholdIDs: []string{utils.MetaNone},
				Metrics: []*utils.MetricWithFilters{
					{MetricID: utils.MetaACC},
					{MetricID: utils.MetaTCC},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetStatQueueProfile failed: %v", err)
	}

	t.Run("noFlags", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noFlags",
				APIOpts: map[string]any{
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent failed without *stats flag: %v", err)
		}
		if len(rply.StatQueueIDs) > 0 {
			t.Errorf("StatQueueIDs should be empty without *stats flag, got: %v", rply.StatQueueIDs)
		}

		var metrics map[string]float64
		if err := client.Call(context.Background(), utils.StatSv1GetQueueFloatMetrics,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{
					Tenant: "cgrates.org",
					ID:     "SQ_ACNT_1001",
				},
			}, &metrics); err != nil {
			t.Fatalf("StatSv1GetQueueFloatMetrics failed: %v", err)
		}
		if metrics[utils.MetaACC] != -1 {
			t.Errorf("*acc = %v, want -1 (N/A, no event processed yet)", metrics[utils.MetaACC])
		}
		if metrics[utils.MetaTCC] != -1 {
			t.Errorf("*tcc = %v, want -1 (N/A, no event processed yet)", metrics[utils.MetaTCC])
		}
	})

	t.Run("withStatsFlag", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "withStatsFlag",
				APIOpts: map[string]any{
					utils.MetaStats:    true,
					utils.MetaCost:     0.6,
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent failed with *stats flag: %v", err)
		}
		if rply.StatQueueIDs == nil {
			t.Fatal("StatQueueIDs should not be nil with *stats flag")
		}
		sqIDs, ok := rply.StatQueueIDs[utils.MetaPrimary]
		if !ok || len(sqIDs) == 0 {
			t.Fatalf("expected StatQueueIDs[%s], got: %v", utils.MetaPrimary, rply.StatQueueIDs)
		}
		sort.Strings(sqIDs)
		if !reflect.DeepEqual(sqIDs, []string{"SQ_ACNT_1001"}) {
			t.Errorf("expected: <%+v>, \nreceived: <%+v>", []string{"SQ_ACNT_1001"}, sqIDs)
		}

		var metrics map[string]float64
		if err := client.Call(context.Background(), utils.StatSv1GetQueueFloatMetrics,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{
					Tenant: "cgrates.org",
					ID:     "SQ_ACNT_1001",
				},
			}, &metrics); err != nil {
			t.Fatalf("StatSv1GetQueueFloatMetrics failed: %v", err)
		}
		if metrics[utils.MetaACC] != 0.6 {
			t.Errorf("*acc = %v, want 0.6 (single event)", metrics[utils.MetaACC])
		}
		if metrics[utils.MetaTCC] != 0.6 {
			t.Errorf("*tcc = %v, want 0.6 (single event)", metrics[utils.MetaTCC])
		}
	})

	t.Run("secondEventAccumulatesState", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "secondEvent",
				APIOpts: map[string]any{
					utils.MetaStats:    true,
					utils.MetaCost:     1.2,
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "120s",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent (second event) failed: %v", err)
		}
		if _, ok := rply.StatQueueIDs[utils.MetaPrimary]; !ok {
			t.Fatalf("expected StatQueueIDs[%s] on second event", utils.MetaPrimary)
		}

		var metrics map[string]float64
		if err := client.Call(context.Background(), utils.StatSv1GetQueueFloatMetrics,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{
					Tenant: "cgrates.org",
					ID:     "SQ_ACNT_1001",
				},
			}, &metrics); err != nil {
			t.Fatalf("StatSv1GetQueueFloatMetrics failed: %v", err)
		}
		if metrics[utils.MetaACC] != 0.9 {
			t.Errorf("*acc = %v, want 0.9 (avg of 0.6 and 1.2)", metrics[utils.MetaACC])
		}
		if metrics[utils.MetaTCC] != 1.8 {
			t.Errorf("*tcc = %v, want 1.8 (sum of 0.6 and 1.2)", metrics[utils.MetaTCC])
		}
	})

	t.Run("noMatchingProfileNonBlockerError", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noMatchingProfileNonBlockerError",
				APIOpts: map[string]any{
					utils.MetaStats:           true,
					utils.OptsSesBlockerError: false,
					utils.MetaCost:            9.9,
					utils.MetaOriginID:        "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "9999",
					utils.Destination:  "9999",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply)
		if err == nil {
			t.Error("expected PARTIALLY_EXECUTED, got nil")
		} else if err.Error() != utils.ErrPartiallyExecuted.Error() {
			t.Errorf("expected PARTIALLY_EXECUTED, got: %v", err)
		}
		if len(rply.StatQueueIDs) > 0 {
			t.Errorf("StatQueueIDs should be empty, got: %v", rply.StatQueueIDs)
		}

		var metrics map[string]float64
		if err := client.Call(context.Background(), utils.StatSv1GetQueueFloatMetrics,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{
					Tenant: "cgrates.org",
					ID:     "SQ_ACNT_1001",
				},
			}, &metrics); err != nil {
			t.Fatalf("StatSv1GetQueueFloatMetrics failed: %v", err)
		}
		if metrics[utils.MetaACC] != 0.9 {
			t.Errorf("*acc = %v, want 0.9 (unmatched event must not affect queue)", metrics[utils.MetaACC])
		}
		if metrics[utils.MetaTCC] != 1.8 {
			t.Errorf("*tcc = %v, want 1.8 (unmatched event must not affect queue)", metrics[utils.MetaTCC])
		}
	})

	t.Run("noMatchingProfileBlockerError", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noMatchingProfileBlockerError",
				APIOpts: map[string]any{
					utils.MetaStats:           true,
					utils.OptsSesBlockerError: true,
					utils.MetaCost:            9.9,
					utils.MetaOriginID:        "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "9999",
					utils.Destination:  "9999",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply)
		if err == nil {
			t.Error("expected NOT_FOUND, got nil")
		} else if err.Error() != utils.ErrNotFound.Error() {
			t.Errorf("expected NOT_FOUND, got: %v", err)
		}
		if len(rply.StatQueueIDs) > 0 {
			t.Errorf("StatQueueIDs should be empty on blocker error, got: %v", rply.StatQueueIDs)
		}

		var metrics map[string]float64
		if err := client.Call(context.Background(), utils.StatSv1GetQueueFloatMetrics,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{
					Tenant: "cgrates.org",
					ID:     "SQ_ACNT_1001",
				},
			}, &metrics); err != nil {
			t.Fatalf("StatSv1GetQueueFloatMetrics failed: %v", err)
		}
		if metrics[utils.MetaACC] != 0.9 {
			t.Errorf("*acc = %v, want 0.9 (blocker error must not affect queue)", metrics[utils.MetaACC])
		}
		if metrics[utils.MetaTCC] != 1.8 {
			t.Errorf("*tcc = %v, want 1.8 (blocker error must not affect queue)", metrics[utils.MetaTCC])
		}
	})

	t.Run("withStatsFlagNoFilterMatch", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "withStatsFlagNoFilterMatch",
				APIOpts: map[string]any{
					utils.MetaStats:           true,
					utils.OptsSesBlockerError: false,
					utils.MetaCost:            5.0,
					utils.MetaOriginID:        "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "2002",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply)
		if err == nil {
			t.Error("expected PARTIALLY_EXECUTED, got nil")
		} else if err.Error() != utils.ErrPartiallyExecuted.Error() {
			t.Errorf("expected PARTIALLY_EXECUTED, got: %v", err)
		}
		if len(rply.StatQueueIDs) > 0 {
			t.Errorf("StatQueueIDs should be empty when filter does not match, got: %v", rply.StatQueueIDs)
		}

		var metrics map[string]float64
		if err := client.Call(context.Background(), utils.StatSv1GetQueueFloatMetrics,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{
					Tenant: "cgrates.org",
					ID:     "SQ_ACNT_1001",
				},
			}, &metrics); err != nil {
			t.Fatalf("StatSv1GetQueueFloatMetrics failed: %v", err)
		}
		if metrics[utils.MetaACC] != 0.9 {
			t.Errorf("*acc = %v, want 0.9 (non-matching account must not affect queue)", metrics[utils.MetaACC])
		}
		if metrics[utils.MetaTCC] != 1.8 {
			t.Errorf("*tcc = %v, want 1.8 (non-matching account must not affect queue)", metrics[utils.MetaTCC])
		}
	})

	t.Run("thirdEventFinalState", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "thirdEvent",
				APIOpts: map[string]any{
					utils.MetaStats:    true,
					utils.MetaCost:     0.3,
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "30s",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent (third event) failed: %v", err)
		}
		if _, ok := rply.StatQueueIDs[utils.MetaPrimary]; !ok {
			t.Fatalf("expected StatQueueIDs[%s] on third event", utils.MetaPrimary)
		}

		time.Sleep(50 * time.Millisecond)

		var metrics map[string]float64
		if err := client.Call(context.Background(), utils.StatSv1GetQueueFloatMetrics,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{
					Tenant: "cgrates.org",
					ID:     "SQ_ACNT_1001",
				},
			}, &metrics); err != nil {
			t.Fatalf("StatSv1GetQueueFloatMetrics failed: %v", err)
		}
		if metrics[utils.MetaACC] != 0.7 {
			t.Errorf("*acc = %v, want 0.7 (avg of 0.6, 1.2, 0.3)", metrics[utils.MetaACC])
		}
		if metrics[utils.MetaTCC] != 2.1 {
			t.Errorf("*tcc = %v, want 2.1 (sum of 0.6, 1.2, 0.3)", metrics[utils.MetaTCC])
		}
	})
}
func TestSessionSv1ProcessEventThresholds(t *testing.T) {
	var dbcfg engine.DBCfg
	switch *utils.DBType {
	case utils.MetaInternal:
		dbcfg = engine.InternalDBCfg
	case utils.MetaRedis:
		dbcfg = engine.RedisDBCfg
	case utils.MetaMySQL:
		dbcfg = engine.MySQLDBCfg
	case utils.MetaMongo:
		dbcfg = engine.MongoDBCfg
	case utils.MetaPostgres:
		dbcfg = engine.PostgresDBCfg
	default:
		t.Fatal("unsupported dbtype value")
	}

	ng := engine.TestEngine{
		ConfigJSON: `{
"logger": {
	"level": 7
},
"sessions": {
	"enabled": true,
	"conns": {
		"*thresholds": [{"tenant":"","filterIDs":[],"connIDs":["*localhost"]}]
	}
},
"thresholds": {
	"enabled": true,
	"storeInterval": "-1",
	"indexedSelects": true,
	"stringIndexedFields": ["*req.Account"]
},
"chargers": {
	"enabled": true
},
"admins": {
	"enabled": true
}
}`,
		DBCfg:    dbcfg,
		Encoding: *utils.Encoding,
	}

	client, _ := ng.Run(t)

	var reply string
	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       "cgrates.org",
				ID:           "CGR_DEFAULT",
				RunID:        utils.MetaDefault,
				AttributeIDs: []string{utils.MetaNone},
				Weights: utils.DynamicWeights{
					{Weight: 0},
				},
				Blockers: utils.DynamicBlockers{
					{Blocker: false},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile failed: %v", err)
	}

	if err := client.Call(context.Background(), utils.AdminSv1SetThresholdProfile,
		&utils.ThresholdProfileWithAPIOpts{
			ThresholdProfile: &utils.ThresholdProfile{
				Tenant:    "cgrates.org",
				ID:        "THD_ACNT_1001",
				FilterIDs: []string{"*string:~*req.Account:1001"},
				Weights: utils.DynamicWeights{
					{Weight: 10},
				},
				Blocker: false,
				MaxHits: -1,
				MinHits: 100,
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetThresholdProfile failed: %v", err)
	}

	t.Run("noFlags", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noFlags",
				APIOpts: map[string]any{
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent failed without *thresholds flag: %v", err)
		}
		if len(rply.ThresholdIDs) > 0 {
			t.Errorf("ThresholdIDs should be empty without *thresholds flag, got: %v", rply.ThresholdIDs)
		}
	})

	t.Run("withThresholdsFlag", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "withThresholdsFlag",
				APIOpts: map[string]any{
					utils.MetaThresholds: true,
					utils.MetaOriginID:   "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent failed with *thresholds flag: %v", err)
		}
		if rply.ThresholdIDs == nil {
			t.Fatal("ThresholdIDs should not be nil with *thresholds flag")
		}
		thdIDs, ok := rply.ThresholdIDs[utils.MetaPrimary]
		if !ok || len(thdIDs) == 0 {
			t.Fatalf("expected ThresholdIDs[%s], got: %v", utils.MetaPrimary, rply.ThresholdIDs)
		}
		sort.Strings(thdIDs)
		if !reflect.DeepEqual(thdIDs, []string{"THD_ACNT_1001"}) {
			t.Errorf("expected: <%+v>, \nreceived: <%+v>", []string{"THD_ACNT_1001"}, thdIDs)
		}
	})

	t.Run("noMatchingProfileNonBlockerError", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noMatchingProfileNonBlockerError",
				APIOpts: map[string]any{
					utils.MetaThresholds:      true,
					utils.OptsSesBlockerError: false,
					utils.MetaOriginID:        "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "9999",
					utils.Destination:  "9999",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply)
		if err == nil {
			t.Error("expected PARTIALLY_EXECUTED, got nil")
		} else if err.Error() != utils.ErrPartiallyExecuted.Error() {
			t.Errorf("expected PARTIALLY_EXECUTED, got: %v", err)
		}
		if len(rply.ThresholdIDs) > 0 {
			t.Errorf("ThresholdIDs should be empty, got: %v", rply.ThresholdIDs)
		}
	})

	t.Run("noMatchingProfileBlockerError", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noMatchingProfileBlockerError",
				APIOpts: map[string]any{
					utils.MetaThresholds:      true,
					utils.OptsSesBlockerError: true,
					utils.MetaOriginID:        "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "9999",
					utils.Destination:  "9999",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply)
		if err == nil {
			t.Error("expected NOT_FOUND, got nil")
		} else if err.Error() != utils.ErrNotFound.Error() {
			t.Errorf("expected NOT_FOUND, got: %v", err)
		}
		if len(rply.ThresholdIDs) > 0 {
			t.Errorf("ThresholdIDs should be empty on blocker error, got: %v", rply.ThresholdIDs)
		}
	})

	t.Run("noFilterMatch", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noFilterMatch",
				APIOpts: map[string]any{
					utils.MetaThresholds:      true,
					utils.OptsSesBlockerError: false,
					utils.MetaOriginID:        "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "2002",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply)
		if err == nil {
			t.Error("expected PARTIALLY_EXECUTED, got nil")
		} else if err.Error() != utils.ErrPartiallyExecuted.Error() {
			t.Errorf("expected PARTIALLY_EXECUTED, got: %v", err)
		}
		if len(rply.ThresholdIDs) > 0 {
			t.Errorf("ThresholdIDs should be empty when filter does not match, got: %v", rply.ThresholdIDs)
		}
	})
}

func TestSessionSv1ProcessEventChargerSSessionTerminate(t *testing.T) {

	ng := engine.TestEngine{
		ConfigJSON: `{
"logger": {"level": 7},
"sessions": {
	"enabled": true,
	"conns": {
		"*chargers": [{"connIDs": ["*localhost"]}],
		"*routes":   [{"connIDs": ["*localhost"]}]
	}
},
"chargers": {
	"enabled": true
},
"routes": {
	"enabled": true
},
"admins": {
	"enabled": true
}
}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
		// LogBuffer: new(bytes.Buffer),
	}

	// t.Cleanup(func() {
	// 	if ng.LogBuffer != nil {
	// 		fmt.Println(ng.LogBuffer)
	// 	}
	// })

	client, _ := ng.Run(t)

	var reply string

	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       "cgrates.org",
				ID:           "CGR_DEFAULT",
				RunID:        utils.MetaDefault,
				AttributeIDs: []string{utils.MetaNone},
				Weights:      utils.DynamicWeights{{Weight: 10}},
				Blockers:     utils.DynamicBlockers{{Blocker: false}},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile failed: %v", err)
	}

	if err := client.Call(context.Background(), utils.AdminSv1SetRouteProfile,
		&utils.RouteProfileWithAPIOpts{
			RouteProfile: &utils.RouteProfile{
				Tenant:  "cgrates.org",
				ID:      "ROUTE_ALL",
				Weights: utils.DynamicWeights{{Weight: 10}},
				Sorting: utils.MetaWeight,
				Routes: []*utils.Route{
					{
						ID:       "vendor1",
						Weights:  utils.DynamicWeights{{Weight: 10}},
						Blockers: utils.DynamicBlockers{{Blocker: false}},
					},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetRouteProfile failed: %v", err)
	}

	t.Run("standaloneEventChargersRun", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "standalone1",
				APIOpts: map[string]any{
					utils.MetaChargers: true,
					utils.MetaRoutes:   true,
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent failed: %v", err)
		}
		if _, hasDefault := rply.RouteProfiles[utils.MetaDefault]; !hasDefault {
			t.Errorf("expected RouteProfiles[*default] to exist when ChargerS runs, got: %v", rply.RouteProfiles)
		}
	})

	t.Run("sessionEventChargersSkipped", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "session1",
				APIOpts: map[string]any{
					utils.MetaChargers: true,
					utils.MetaRoutes:   true,
					utils.MetaSession:  true,
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent failed: %v", err)
		}
		if _, hasDefault := rply.RouteProfiles[utils.MetaDefault]; !hasDefault {
			t.Errorf("expected RouteProfiles[*default] to be present")
		}
	})

	t.Run("terminateEventChargersRun", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "terminate1",
				APIOpts: map[string]any{
					utils.MetaChargers:  true,
					utils.MetaRoutes:    true,
					utils.MetaTerminate: true,
					utils.MetaOriginID:  "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent failed: %v", err)
		}
		if _, hasDefault := rply.RouteProfiles[utils.MetaDefault]; !hasDefault {
			t.Errorf("expected RouteProfiles[*default] to be present when ChargerS runs with *terminate=true, got: %v", rply.RouteProfiles)
		}
	})
}

func TestSessionSv1ProcessEventRatesFlag(t *testing.T) {
	var dbcfg engine.DBCfg
	switch *utils.DBType {
	case utils.MetaInternal:
		dbcfg = engine.InternalDBCfg
	case utils.MetaRedis:
		dbcfg = engine.RedisDBCfg
	case utils.MetaMySQL:
		dbcfg = engine.MySQLDBCfg
	case utils.MetaMongo:
		dbcfg = engine.MongoDBCfg
	case utils.MetaPostgres:
		dbcfg = engine.PostgresDBCfg
	default:
		t.Fatal("unsupported dbtype value")
	}

	ng := engine.TestEngine{
		ConfigJSON: `{
			"logger": {"level": 7},
			"sessions": {
				"enabled": true,
				"conns": {
					"*rates":    [{"connIDs": ["*localhost"]}],
					"*chargers": [{"connIDs": ["*localhost"]}]
				}
			},
			"rates": {
				"enabled": true
			},
			"chargers": {
				"enabled": true
			},
			"admins": {
				"enabled": true
			}
		}`,
		DBCfg:    dbcfg,
		Encoding: *utils.Encoding,
	}

	client, _ := ng.Run(t)
	engine.WaitForServiceStart(t, client, utils.AdminS, time.Second)

	var reply string

	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       "cgrates.org",
				ID:           "CGR_DEFAULT",
				RunID:        utils.MetaPrimary,
				AttributeIDs: []string{utils.MetaNone},
				Weights:      utils.DynamicWeights{{Weight: 0}},
				Blockers:     utils.DynamicBlockers{{Blocker: false}},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile failed: %v", err)
	}

	if err := client.Call(context.Background(), utils.AdminSv1SetRateProfile,
		&utils.RateProfileWithAPIOpts{
			RateProfile: &utils.RateProfile{
				Tenant:          "cgrates.org",
				ID:              "RP_1001",
				FilterIDs:       []string{"*string:~*req.Account:1001"},
				Weights:         utils.DynamicWeights{{Weight: 0}},
				MaxCostStrategy: utils.MetaMaxCostDisconnect,
				Rates: map[string]*utils.Rate{
					"RT_DEFAULT": {
						ID:              "RT_DEFAULT",
						FilterIDs:       []string{},
						Weights:         utils.DynamicWeights{{Weight: 0}},
						ActivationTimes: "* * * * *",
						IntervalRates: []*utils.IntervalRate{
							{
								IntervalStart: utils.NewDecimalFromFloat64(0),
								RecurrentFee:  utils.NewDecimalFromFloat64(0.01),
								Unit:          utils.NewDecimalFromFloat64(float64(time.Minute)),
								Increment:     utils.NewDecimalFromFloat64(float64(time.Minute)),
							},
						},
					},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetRateProfile failed: %v", err)
	}

	t.Run("noRatesFlagEmptyReply", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noRatesFlagEmptyReply",
				APIOpts: map[string]any{
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply)

		if err != nil {
			t.Fatalf("ProcessEvent without *rates flag failed: %v", err)
		}
		if len(rply.RatesCost) != 0 {
			t.Errorf("RatesCost should be empty without *rates flag, got: %v", rply.RatesCost)
		}
	})

	t.Run("withRatesFlagPopulatesReply", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "withRatesFlagPopulatesReply",
				APIOpts: map[string]any{
					utils.MetaRates:    true,
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply)

		if err != nil {
			t.Fatalf("ProcessEvent with *rates flag failed: %v", err)
		}
		if len(rply.RatesCost) == 0 {
			t.Fatal("RatesCost should be populated when *rates flag is set")
		}
		cost, ok := rply.RatesCost[utils.MetaPrimary]
		if !ok {
			t.Fatalf("expected *primary runID in RatesCost, got keys: %v", rply.RatesCost)
		}
		if cost != 0.01 {
			t.Errorf("expected cost 0.01 (1min × 0.01/min), got: %v", cost)
		}
	})

	t.Run("noMatchingRateProfileNonBlocker", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noMatchingRateProfileNonBlocker",
				APIOpts: map[string]any{
					utils.MetaRates:           true,
					utils.OptsSesBlockerError: false,
					utils.MetaOriginID:        "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "9999",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply)

		if err == nil {
			t.Error("expected PARTIALLY_EXECUTED error, got nil")
		} else if err.Error() != utils.ErrPartiallyExecuted.Error() {
			t.Errorf("expected PARTIALLY_EXECUTED, got: %v", err)
		}
	})

	t.Run("noMatchingRateProfileBlockerError", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noMatchingRateProfileBlockerError",
				APIOpts: map[string]any{
					utils.MetaRates:           true,
					utils.OptsSesBlockerError: true,
				},
				Event: map[string]any{
					utils.AccountField: "9999",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
					utils.Usage:        "60s",
				},
			}, &rply)

		if err == nil {
			t.Error("expected an error with blocker=true and no matching RateProfile, got nil")
		}
	})
}

func TestSessionSv1ProcessEventAccountsAuthorizeRates(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaInternal:
	case utils.MetaMySQL, utils.MetaRedis, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	ng := engine.TestEngine{
		ConfigJSON: `{
			"logger": {"level": 7},
			"sessions": {
				"enabled": true,
				"conns": {
					"*accounts": [{"ConnIDs": ["*localhost"]}],
					"*rates":    [{"ConnIDs": ["*localhost"]}]
				}
			},
			"accounts": {
				"enabled": true,
				"indexed_selects": true,
				"conns": {
					"*rates": [{"ConnIDs": ["*localhost"]}]
				}
			},
			"rates":  {"enabled": true},
			"admins": {"enabled": true}
		}`,
		TpFiles: map[string]string{
			utils.RatesCsv: `#Tenant,ID,FilterIDs,Weights,MinCost,MaxCost,MaxCostStrategy,RateID,RateFilterIDs,RateActivationStart,RateWeights,RateBlocker,RateIntervalStart,RateFixedFee,RateRecurrentFee,RateUnit,RateIncrement
cgrates.org,RP_SIMPLE,,;10,,,,RT_SIMPLE,*string:~*req.Destination:1002,"* * * * *",;10,false,0s,0,1,1m,1m,`,
		},
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}

	client, _ := ng.Run(t)
	time.Sleep(100 * time.Millisecond)

	t.Run("setAccount", func(t *testing.T) {
		var reply string
		if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
			&utils.AccountWithAPIOpts{
				Account: &utils.Account{
					Tenant:    "cgrates.org",
					ID:        "1001",
					FilterIDs: []string{"*string:~*req.Account:1001"},
					Weights:   utils.DynamicWeights{{Weight: 20}},
					Balances: map[string]*utils.Balance{
						"AbstractBalance": {
							ID:             "AbstractBalance",
							Type:           utils.MetaAbstract,
							Weights:        utils.DynamicWeights{{Weight: 10}},
							Units:          utils.NewDecimal(int64(10*time.Minute), 0),
							RateProfileIDs: []string{"RP_SIMPLE"},
						},
						"ConcreteBalance": {
							ID:      "ConcreteBalance",
							Type:    utils.MetaConcrete,
							Weights: utils.DynamicWeights{{Weight: 5}},
							Units:   utils.NewDecimal(10, 0),
						},
					},
				},
			}, &reply); err != nil {
			t.Fatalf("AdminSv1SetAccount failed: %v", err)
		} else if reply != utils.OK {
			t.Fatalf("AdminSv1SetAccount reply = %s, want OK", reply)
		}
	})
	t.Run("noFlags", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noFlags",
				APIOpts: map[string]any{
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply)
		if err != nil {
			t.Fatalf("ProcessEvent failed without flags: %v", err)
		}
		if len(rply.RatesCost) > 0 {
			t.Errorf("RatesCost should be empty without flags, got: %v", rply.RatesCost)
		}
		if len(rply.AccountsUsage) > 0 {
			t.Errorf("AccountsUsage should be empty without flags, got: %v", rply.AccountsUsage)
		}
	})

	t.Run("accountsAuthorizeFlag", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "accountsAuthorizeFlag",
				APIOpts: map[string]any{
					utils.MetaAccounts:  true,
					utils.MetaAuthorize: true,
					utils.MetaUsage:     10 * time.Minute,
					utils.MetaOriginID:  "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply)
		if err != nil {
			t.Fatalf("ProcessEvent failed with *accounts + *authorize: %v", err)
		}
		usage, ok := rply.AccountsUsage[utils.MetaPrimary]
		if !ok {
			t.Fatal("AccountsUsage missing *primary")
		}
		wantUsage := 10 * time.Minute
		if usage != wantUsage {
			t.Errorf("AccountsUsage[*primary] = %v, want %v",
				time.Duration(usage), time.Duration(wantUsage))
		}
		if len(rply.RatesCost) > 0 {
			t.Errorf("RatesCost should be empty without *rates flag, got: %v", rply.RatesCost)
		}
	})

	t.Run("ratesFlag", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "ratesFlag",
				APIOpts: map[string]any{
					utils.MetaRates:    true,
					utils.MetaUsage:    10 * time.Minute,
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply)
		if err != nil {
			t.Fatalf("ProcessEvent failed with *rates: %v", err)
		}
		cost, ok := rply.RatesCost[utils.MetaPrimary]
		if !ok {
			t.Fatalf("RatesCost missing *primary, got: %v", rply.RatesCost)
		}
		if cost != 10.0 {
			t.Errorf("RatesCost[*primary] = %g, want 10.0", cost)
		}
		if len(rply.AccountsUsage) > 0 {
			t.Errorf("AccountsUsage should be empty without *accounts flag, got: %v", rply.AccountsUsage)
		}
	})

	t.Run("accountsAuthorizeAndRates", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "accountsAuthorizeAndRates",
				APIOpts: map[string]any{
					utils.MetaAccounts:  true,
					utils.MetaAuthorize: true,
					utils.MetaRates:     true,
					utils.MetaUsage:     10 * time.Minute,
					utils.MetaOriginID:  "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply)
		if err != nil {
			t.Fatalf("ProcessEvent failed with *accounts + *authorize + *rates: %v", err)
		}
		usage, ok := rply.AccountsUsage[utils.MetaPrimary]
		if !ok {
			t.Fatal("AccountsUsage missing *primary")
		}
		wantUsage := 10 * time.Minute
		if usage != wantUsage {
			t.Errorf("AccountsUsage[*primary] = %v, want %v", usage, wantUsage)
		}
		cost, ok := rply.RatesCost[utils.MetaPrimary]
		if !ok {
			t.Fatal("RatesCost missing *primary")
		}
		if cost != 10.0 {
			t.Errorf("RatesCost[*primary] = %g, want 10.0", cost)
		}
	})

	t.Run("noMatchingAccount", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noMatchingAccount",
				APIOpts: map[string]any{
					utils.MetaAccounts:  true,
					utils.MetaAuthorize: true,
					utils.MetaUsage:     10 * time.Minute,
					utils.MetaOriginID:  "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "9999",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply)
		if err == nil || err.Error() != utils.ErrPartiallyExecuted.Error() {
			t.Fatalf("expected PARTIALLY_EXECUTED for unknown account, got: %v", err)
		}
	})

	t.Run("noMatchingRate", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noMatchingRate",
				APIOpts: map[string]any{
					utils.MetaRates:    true,
					utils.MetaUsage:    10 * time.Minute,
					utils.MetaOriginID: "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "9999",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply)
		if err == nil {
			t.Fatal("expected error for unmatched destination, got none")
		}
	})
}

func TestSessionSv1ProcessEventMultipleFlags(t *testing.T) {
	ng := engine.TestEngine{
		ConfigJSON: `{
            "logger": {"level": 7},
            "sessions": {
                "enabled": true,
                "conns": {
                    "*attributes": [{"ConnIDs": ["*localhost"]}],
                    "*chargers":   [{"ConnIDs": ["*localhost"]}],
                    "*routes":     [{"ConnIDs": ["*localhost"]}],
                    "*rates":      [{"ConnIDs": ["*localhost"]}],
                    "*accounts":   [{"ConnIDs": ["*localhost"]}],
                    "*resources":  [{"ConnIDs": ["*localhost"]}],
                    "*ips":        [{"ConnIDs": ["*localhost"]}]
                }
            },
            "attributes": {"enabled": true},
            "chargers": {
                "enabled": true,
                "conns": {
                    "*attributes": [{"ConnIDs": ["*localhost"]}]
                }
            },
            "routes":  {"enabled": true},
            "rates":   {"enabled": true},
            "accounts": {
                "enabled": true,
                "conns": {
                    "*rates": [{"ConnIDs": ["*localhost"]}]
                }
            },
            "resources": {"enabled": true},
            "ips":       {"enabled": true},
            "admins":    {"enabled": true}
        }`,
		TpFiles: map[string]string{
			utils.RatesCsv: `#Tenant,ID,FilterIDs,Weights,MinCost,MaxCost,MaxCostStrategy,RateID,RateFilterIDs,RateActivationStart,RateWeights,RateBlocker,RateIntervalStart,RateFixedFee,RateRecurrentFee,RateUnit,RateIncrement
cgrates.org,RP_SIMPLE,,;10,,,,RT_SIMPLE,*string:~*req.Destination:1002,"* * * * *",;10,false,0s,0,1,1m,1m,`,
		},
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}

	client, _ := ng.Run(t)
	time.Sleep(100 * time.Millisecond)

	var reply string

	t.Run("setAttributeProfile", func(t *testing.T) {
		if err := client.Call(context.Background(), utils.AdminSv1SetAttributeProfile,
			&utils.APIAttributeProfileWithAPIOpts{
				APIAttributeProfile: &utils.APIAttributeProfile{
					Tenant:    "cgrates.org",
					ID:        "ATTR_1001",
					FilterIDs: []string{"*string:~*req.Account:1001"},
					Weights:   utils.DynamicWeights{{Weight: 10}},
					Attributes: []*utils.ExternalAttribute{
						{
							Path:  "*req.Subject",
							Type:  utils.MetaConstant,
							Value: "1001",
						},
					},
				},
			}, &reply); err != nil {
			t.Fatalf("AdminSv1SetAttributeProfile failed: %v", err)
		} else if reply != utils.OK {
			t.Fatalf("AdminSv1SetAttributeProfile reply = %s, want OK", reply)
		}
	})

	t.Run("setChargerProfile", func(t *testing.T) {
		if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
			&utils.ChargerProfileWithAPIOpts{
				ChargerProfile: &utils.ChargerProfile{
					Tenant:       "cgrates.org",
					ID:           "DEFAULT",
					Weights:      utils.DynamicWeights{{Weight: 0}},
					RunID:        utils.MetaDefault,
					AttributeIDs: []string{utils.MetaNone},
				},
			}, &reply); err != nil {
			t.Fatalf("AdminSv1SetChargerProfile failed: %v", err)
		} else if reply != utils.OK {
			t.Fatalf("AdminSv1SetChargerProfile reply = %s, want OK", reply)
		}
	})

	t.Run("setRouteProfile", func(t *testing.T) {
		if err := client.Call(context.Background(), utils.AdminSv1SetRouteProfile,
			&utils.RouteProfileWithAPIOpts{
				RouteProfile: &utils.RouteProfile{
					Tenant:    "cgrates.org",
					ID:        "ROUTE_1001",
					FilterIDs: []string{"*string:~*req.Account:1001"},
					Weights:   utils.DynamicWeights{{Weight: 10}},
					Sorting:   utils.MetaWeight,
					Routes: []*utils.Route{
						{
							ID:       "route1",
							Weights:  utils.DynamicWeights{{Weight: 20}},
							Blockers: utils.DynamicBlockers{{Blocker: false}},
						},
					},
				},
			}, &reply); err != nil {
			t.Fatalf("AdminSv1SetRouteProfile failed: %v", err)
		} else if reply != utils.OK {
			t.Fatalf("AdminSv1SetRouteProfile reply = %s, want OK", reply)
		}
	})

	t.Run("setResourceProfile", func(t *testing.T) {
		if err := client.Call(context.Background(), utils.AdminSv1SetResourceProfile,
			&utils.ResourceProfileWithAPIOpts{
				ResourceProfile: &utils.ResourceProfile{
					Tenant:            "cgrates.org",
					ID:                "RES_1001",
					FilterIDs:         []string{"*string:~*req.Account:1001"},
					Weights:           utils.DynamicWeights{{Weight: 10}},
					UsageTTL:          time.Hour,
					Limit:             10,
					AllocationMessage: "RES_1001_ALLOC",
					Blocker:           false,
					Stored:            true,
				},
			}, &reply); err != nil {
			t.Fatalf("AdminSv1SetResourceProfile failed: %v", err)
		} else if reply != utils.OK {
			t.Fatalf("AdminSv1SetResourceProfile reply = %s, want OK", reply)
		}
	})

	t.Run("setIPProfile", func(t *testing.T) {
		if err := client.Call(context.Background(), utils.AdminSv1SetIPProfile,
			&utils.IPProfileWithAPIOpts{
				IPProfile: &utils.IPProfile{
					Tenant:    "cgrates.org",
					ID:        "IP_1001",
					FilterIDs: []string{"*string:~*req.Account:1001"},
					TTL:       10 * time.Minute,
					Pools: []*utils.IPPool{
						{
							ID:      "POOL_1001",
							Range:   "10.10.10.1/32",
							Message: "Allocated by test",
						},
					},
				},
			}, &reply); err != nil {
			t.Fatalf("AdminSv1SetIPProfile failed: %v", err)
		} else if reply != utils.OK {
			t.Fatalf("AdminSv1SetIPProfile reply = %s, want OK", reply)
		}
	})

	t.Run("setAccount", func(t *testing.T) {
		if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
			&utils.AccountWithAPIOpts{
				Account: &utils.Account{
					Tenant:    "cgrates.org",
					ID:        "1001",
					FilterIDs: []string{"*string:~*req.Account:1001"},
					Weights:   utils.DynamicWeights{{Weight: 20}},
					Balances: map[string]*utils.Balance{
						"AbstractBalance": {
							ID:             "AbstractBalance",
							Type:           utils.MetaAbstract,
							Weights:        utils.DynamicWeights{{Weight: 10}},
							Units:          utils.NewDecimal(int64(10*time.Minute), 0),
							RateProfileIDs: []string{"RP_SIMPLE"},
						},
						"ConcreteBalance": {
							ID:      "ConcreteBalance",
							Type:    utils.MetaConcrete,
							Weights: utils.DynamicWeights{{Weight: 5}},
							Units:   utils.NewDecimal(10, 0),
						},
					},
				},
			}, &reply); err != nil {
			t.Fatalf("AdminSv1SetAccount failed: %v", err)
		} else if reply != utils.OK {
			t.Fatalf("AdminSv1SetAccount reply = %s, want OK", reply)
		}
	})

	t.Run("allFlagsOneRequest", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "allFlagsOneRequest",
				APIOpts: map[string]any{
					utils.MetaAttributes:       true,
					utils.MetaChargers:         true,
					utils.MetaRoutes:           true,
					utils.MetaRates:            true,
					utils.MetaAccounts:         true,
					utils.MetaResources:        true,
					utils.MetaIPs:              true,
					utils.MetaAuthorize:        true,
					utils.MetaUsage:            10 * time.Minute,
					utils.MetaOriginID:         "originIDprocessing",
					utils.OptsResourcesUsageID: "resourceUsageTest",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2026-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent allFlagsOneRequest failed: %v", err)
		}
		if len(rply.Attributes) == 0 {
			t.Error("Attributes should be populated")
		}
		if len(rply.RouteProfiles) == 0 {
			t.Error("RouteProfiles should be populated")
		}
		cost, ok := rply.RatesCost[utils.MetaDefault]
		if !ok {
			t.Fatalf("RatesCost missing *default, got: %v", rply.RatesCost)
		}
		if cost != 10.0 {
			t.Errorf("RatesCost[*default] = %g, want 10.0", cost)
		}
		usage, ok := rply.AccountsUsage[utils.MetaDefault]
		if !ok {
			t.Fatalf("AccountsUsage missing *default, got: %v", rply.AccountsUsage)
		}
		if usage != 10*time.Minute {
			t.Errorf("AccountsUsage[*default] = %v, want %v", usage, 10*time.Minute)
		}
		resID, ok := rply.ResourceAllocation[utils.MetaDefault]
		if !ok {
			t.Fatalf("ResourceAllocation missing *default, got: %v", rply.ResourceAllocation)
		}
		if resID != "RES_1001_ALLOC" {
			t.Errorf("ResourceAllocation[*default] = %q, want RES_1001_ALLOC", resID)
		}
		if len(rply.IPsAllocation) == 0 {
			t.Error("IPsAllocation should be populated")
		}
	})
}

func TestSessionSv1ProcessEventEEs(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaInternal:
	case utils.MetaMySQL, utils.MetaRedis, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	ng := engine.TestEngine{
		ConfigJSON: `{
			"logger": {"level": 7},
			"sessions": {
				"enabled": true,
				"conns": {
					"*ees": [{"connIDs": ["*localhost"]}]
				}
			},
			"ees": {
				"enabled": true,
				"exporters": [
					{
						"id": "LogExporter",
						"type": "*log",
						"attempts": 1
					}
				]
			},
			"chargers": {"enabled": true},
			"admins": {"enabled": true}
		}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}
	client, _ := ng.Run(t)
	engine.WaitForServiceStart(t, client, utils.AdminS, time.Second)

	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       "cgrates.org",
				ID:           "CGR_DEFAULT",
				RunID:        utils.MetaDefault,
				AttributeIDs: []string{utils.MetaNone},
				Weights:      utils.DynamicWeights{{Weight: 0}},
				Blockers:     utils.DynamicBlockers{{Blocker: false}},
			},
		}, new(string)); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile failed: %v", err)
	}

	t.Run("noFlag", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noFlag",
				APIOpts: map[string]any{
					utils.MetaOriginID: "OriginID_noFlag",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent failed: %v", err)
		}
		if len(rply.EventExporters) != 0 {
			t.Errorf("EventExporters should be empty without *ees flag, got: %v", rply.EventExporters)
		}
	})

	t.Run("withEEsFlag", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "withEEsFlag",
				APIOpts: map[string]any{
					utils.MetaEEs:      true,
					utils.MetaOriginID: "OriginID_withEEsFlag",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent with *ees flag failed: %v", err)
		}
		if len(rply.EventExporters) == 0 {
			t.Fatal("EventExporters should not be empty with *ees flag")
		}
		for runID, eesIDs := range rply.EventExporters {
			if len(eesIDs) == 0 {
				t.Errorf("runID %q has no exporter IDs", runID)
			}
		}
	})
}

func TestSessionSv1ProcessEventEEsWithRates(t *testing.T) {
	ng := engine.TestEngine{
		ConfigJSON: `{
			"logger": {"level": 7},
			"sessions": {
				"enabled": true,
				"conns": {
					"*accounts": [{"connIDs": ["*localhost"]}],
					"*rates":    [{"connIDs": ["*localhost"]}],
					"*ees":      [{"connIDs": ["*localhost"]}]
				}
			},
			"accounts": {
				"enabled": true,
				"conns": {
					"*rates": [{"connIDs": ["*localhost"]}]
				}
			},
			"rates":  {"enabled": true},
			"ees": {
				"enabled": true,
				"exporters": [
					{
						"id": "LogExporter",
						"type": "*log",
						"attempts": 1
					}
				]
			},
			"chargers": {"enabled": true},
			"admins": {"enabled": true}
		}`,
		TpFiles: map[string]string{
			utils.RatesCsv: `#Tenant,ID,FilterIDs,Weights,MinCost,MaxCost,MaxCostStrategy,RateID,RateFilterIDs,RateActivationStart,RateWeights,RateBlocker,RateIntervalStart,RateFixedFee,RateRecurrentFee,RateUnit,RateIncrement
cgrates.org,RP_SIMPLE,,;10,,,,RT_SIMPLE,*string:~*req.Destination:1002,"* * * * *",;10,false,0s,0,1,1m,1m,`,
		},
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
		// LogBuffer: new(bytes.Buffer),
	}

	// t.Cleanup(func() {
	// 	if ng.LogBuffer != nil {
	// 		fmt.Println(ng.LogBuffer)
	// 	}
	// })

	client, _ := ng.Run(t)
	time.Sleep(100 * time.Millisecond)

	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       "cgrates.org",
				ID:           "CGR_DEFAULT",
				RunID:        utils.MetaDefault,
				AttributeIDs: []string{utils.MetaNone},
				Weights:      utils.DynamicWeights{{Weight: 0}},
				Blockers:     utils.DynamicBlockers{{Blocker: false}},
			},
		}, new(string)); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile failed: %v", err)
	}

	t.Run("setAccount", func(t *testing.T) {
		var reply string
		if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
			&utils.AccountWithAPIOpts{
				Account: &utils.Account{
					Tenant:    "cgrates.org",
					ID:        "1001",
					FilterIDs: []string{"*string:~*req.Account:1001"},
					Weights:   utils.DynamicWeights{{Weight: 20}},
					Balances: map[string]*utils.Balance{
						"AbstractBalance": {
							ID:             "AbstractBalance",
							Type:           utils.MetaAbstract,
							Weights:        utils.DynamicWeights{{Weight: 10}},
							Units:          utils.NewDecimal(int64(10*time.Minute), 0),
							RateProfileIDs: []string{"RP_SIMPLE"},
						},
						"ConcreteBalance": {
							ID:      "ConcreteBalance",
							Type:    utils.MetaConcrete,
							Weights: utils.DynamicWeights{{Weight: 5}},
							Units:   utils.NewDecimal(10, 0),
						},
					},
				},
			}, &reply); err != nil {
			t.Fatalf("AdminSv1SetAccount failed: %v", err)
		} else if reply != utils.OK {
			t.Fatalf("AdminSv1SetAccount reply = %s, want OK", reply)
		}
	})

	t.Run("ratesAndEEs", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "ratesAndEEs",
				APIOpts: map[string]any{
					utils.MetaRates:    true,
					utils.MetaEEs:      true,
					utils.MetaUsage:    10 * time.Minute,
					utils.MetaOriginID: "OriginID_ratesAndEEs",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent with *rates+*ees failed: %v", err)
		}
		cost, ok := rply.RatesCost[utils.MetaPrimary]
		if !ok {
			t.Fatalf("RatesCost missing *primary, got: %v", rply.RatesCost)
		}
		if cost != 10.0 {
			t.Errorf("RatesCost[*primary] = %g, want 10.0", cost)
		}
		if len(rply.EventExporters) == 0 {
			t.Fatal("EventExporters should not be empty with *ees flag")
		}
		for runID, eesIDs := range rply.EventExporters {
			if len(eesIDs) == 0 {
				t.Errorf("runID %q has no exporter IDs", runID)
			}
		}
	})

	t.Run("accountsAuthorizeRatesAndEEs", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "accountsAuthorizeRatesAndEEs",
				APIOpts: map[string]any{
					utils.MetaAccounts:  true,
					utils.MetaAuthorize: true,
					utils.MetaRates:     true,
					utils.MetaEEs:       true,
					utils.MetaUsage:     10 * time.Minute,
					utils.MetaOriginID:  "OriginID_accountsAuthorizeRatesAndEEs",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent with *accounts+*authorize+*rates+*ees failed: %v", err)
		}
		usage, ok := rply.AccountsUsage[utils.MetaPrimary]
		if !ok {
			t.Fatalf("AccountsUsage missing *default, got: %v", rply.AccountsUsage)
		}
		if usage != 10*time.Minute {
			t.Errorf("AccountsUsage[*default] = %v, want %v", usage, 10*time.Minute)
		}
		cost, ok := rply.RatesCost[utils.MetaPrimary]
		if !ok {
			t.Fatalf("RatesCost missing *default, got: %v", rply.RatesCost)
		}
		if cost != 10.0 {
			t.Errorf("RatesCost[*default] = %g, want 10.0", cost)
		}
		if len(rply.EventExporters) == 0 {
			t.Fatal("EventExporters should not be empty with *ees flag")
		}
		for runID, eesIDs := range rply.EventExporters {
			if len(eesIDs) == 0 {
				t.Errorf("runID %q has no exporter IDs", runID)
			}
		}
	})
}

func TestSessionSv1ProcessEventAttributesAndEEs(t *testing.T) {
	var dbcfg engine.DBCfg
	switch *utils.DBType {
	case utils.MetaInternal:
		dbcfg = engine.InternalDBCfg
	case utils.MetaRedis:
		dbcfg = engine.RedisDBCfg
	case utils.MetaMySQL:
		dbcfg = engine.MySQLDBCfg
	case utils.MetaMongo:
		dbcfg = engine.MongoDBCfg
	case utils.MetaPostgres:
		dbcfg = engine.PostgresDBCfg
	default:
		t.Fatal("unsupported dbtype value")
	}

	ng := engine.TestEngine{
		ConfigJSON: `{
			"logger": {"level": 7},
			"sessions": {
				"enabled": true,
				"conns": {
					"*attributes": [{"connIDs": ["*localhost"]}],
					"*ees":        [{"connIDs": ["*localhost"]}]
				}
			},
			"attributes": {"enabled": true},
			"ees": {
				"enabled": true,
				"exporters": [
					{
						"id": "LogExporter",
						"type": "*log",
						"attempts": 1
					}
				]
			},
			"chargers": {"enabled": true},
			"admins": {"enabled": true}
		}`,
		DBCfg:    dbcfg,
		Encoding: *utils.Encoding,
	}
	client, _ := ng.Run(t)

	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       utils.CGRateSorg,
				ID:           "CGR_DEFAULT",
				RunID:        utils.MetaDefault,
				AttributeIDs: []string{utils.MetaNone},
				Weights:      utils.DynamicWeights{{Weight: 0}},
				Blockers:     utils.DynamicBlockers{{Blocker: false}},
			},
		}, new(string)); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile failed: %v", err)
	}

	var reply string

	if err := client.Call(
		context.Background(),
		utils.AdminSv1SetAttributeProfile,
		&utils.APIAttributeProfileWithAPIOpts{
			APIAttributeProfile: &utils.APIAttributeProfile{
				Tenant:    utils.CGRateSorg,
				ID:        "ATTR_MODIFY_ACCOUNT",
				FilterIDs: []string{"*string:~*req.Account:1001"},
				Weights:   utils.DynamicWeights{{Weight: 10}},
				Attributes: []*utils.ExternalAttribute{
					{
						Path:  utils.MetaReq + utils.NestingSep + utils.AccountField,
						Type:  utils.MetaConstant,
						Value: "1002",
					},
				},
			},
		},
		&reply,
	); err != nil {
		t.Fatalf("AdminSv1SetAttributeProfile failed: %v", err)
	}

	t.Run("attributesModifyEvent", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: utils.CGRateSorg,
				ID:     "attributesModifyEvent",
				APIOpts: map[string]any{
					utils.MetaAttributes: true,
					utils.MetaEEs:        true,
					utils.MetaOriginID:   "OriginID_attributesModifyEvent",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent with *attributes+*ees failed: %v", err)
		}
		if len(rply.Attributes) == 0 {
			t.Fatal("Attributes should not be empty with *attributes flag")
		}
		attrRply, ok := rply.Attributes[utils.MetaPrimary]
		if !ok {
			t.Fatalf("Attributes missing *primary runID, got: %v", rply.Attributes)
		}
		if len(attrRply.AlteredFields) == 0 {
			t.Fatal("AlteredFields should not be empty")
		}
		altered := attrRply.AlteredFields[0]
		if altered.MatchedProfileID != utils.ConcatenatedKey(utils.CGRateSorg, "ATTR_MODIFY_ACCOUNT") {
			t.Errorf("MatchedProfileID = %q, want %q", altered.MatchedProfileID,
				utils.ConcatenatedKey(utils.CGRateSorg, "ATTR_MODIFY_ACCOUNT"))
		}
		if !slices.Contains(altered.Fields, utils.MetaReq+utils.NestingSep+utils.AccountField) {
			t.Errorf("expected %q in Fields, got: %v",
				utils.MetaReq+utils.NestingSep+utils.AccountField, altered.Fields)
		}
		if len(rply.EventExporters) == 0 {
			t.Fatal("EventExporters should not be empty with *ees flag")
		}
		for runID, eesIDs := range rply.EventExporters {
			if len(eesIDs) == 0 {
				t.Errorf("runID %q has no exporter IDs", runID)
			}
		}
	})

	t.Run("attributesNoMatch", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: utils.CGRateSorg,
				ID:     "attributesNoMatch",
				APIOpts: map[string]any{
					utils.MetaAttributes: true,
					utils.MetaEEs:        true,
					utils.MetaOriginID:   "OriginID_attributesNoMatch",
				},
				Event: map[string]any{
					utils.AccountField: "9999",
					utils.Destination:  "1003",
					utils.SetupTime:    "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent attributesNoMatch failed: %v", err)
		}
		if rply.Attributes != nil {
			t.Errorf("Attributes should be nil when no profile matches, got: %v", rply.Attributes)
		}
		if len(rply.EventExporters) == 0 {
			t.Fatal("EventExporters should still be populated even when attributes do not match")
		}
		for runID, eesIDs := range rply.EventExporters {
			if len(eesIDs) == 0 {
				t.Errorf("runID %q has no exporter IDs", runID)
			}
		}
	})
}

func TestSessionSv1ProcessEventStatsAndThresholds(t *testing.T) {
	ng := engine.TestEngine{
		ConfigJSON: `{
            "logger": {"level": 7},
            "sessions": {
                "enabled": true,
                "conns": {
                    "*stats":      [{"ConnIDs": ["*localhost"]}],
                    "*thresholds": [{"ConnIDs": ["*localhost"]}],
                    "*ees":        [{"ConnIDs": ["*localhost"]}]
                }
            },
            "stats": {"enabled": true},
            "thresholds": {
                "enabled": true,
                "conns": {
                    "*actions": [{"ConnIDs": ["*localhost"]}]
                }
            },
            "actions": {"enabled": true},
            "ees": {
                "enabled": true,
                "exporters": [
                    {"id": "LogExporter", "type": "*log", "attempts": 1}
                ]
            },
            "chargers": {"enabled": true},
            "admins":   {"enabled": true}
        }`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}

	client, _ := ng.Run(t)
	time.Sleep(100 * time.Millisecond)

	var reply string

	t.Run("setChargerProfile", func(t *testing.T) {
		if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
			&utils.ChargerProfileWithAPIOpts{
				ChargerProfile: &utils.ChargerProfile{
					Tenant:       "cgrates.org",
					ID:           "CGR_DEFAULT",
					RunID:        utils.MetaDefault,
					AttributeIDs: []string{utils.MetaNone},
					Weights:      utils.DynamicWeights{{Weight: 0}},
				},
			}, &reply); err != nil {
			t.Fatalf("AdminSv1SetChargerProfile failed: %v", err)
		} else if reply != utils.OK {
			t.Fatalf("AdminSv1SetChargerProfile reply = %s, want OK", reply)
		}
	})

	t.Run("setStatQueueProfile", func(t *testing.T) {
		if err := client.Call(context.Background(), utils.AdminSv1SetStatQueueProfile,
			&utils.StatQueueProfileWithAPIOpts{
				StatQueueProfile: &utils.StatQueueProfile{
					Tenant:      "cgrates.org",
					ID:          "SQ_1001",
					FilterIDs:   []string{"*string:~*req.Account:1001"},
					Weights:     utils.DynamicWeights{{Weight: 10}},
					QueueLength: 10,
					TTL:         time.Hour,
					Metrics: []*utils.MetricWithFilters{
						{MetricID: utils.MetaTCD},
					},
					Stored: true,
				},
			}, &reply); err != nil {
			t.Fatalf("AdminSv1SetStatQueueProfile failed: %v", err)
		} else if reply != utils.OK {
			t.Fatalf("AdminSv1SetStatQueueProfile reply = %s, want OK", reply)
		}
	})

	t.Run("setThresholdProfile", func(t *testing.T) {
		if err := client.Call(context.Background(), utils.AdminSv1SetThresholdProfile,
			&utils.ThresholdProfileWithAPIOpts{
				ThresholdProfile: &utils.ThresholdProfile{
					Tenant:    "cgrates.org",
					ID:        "THD_1001",
					FilterIDs: []string{"*string:~*req.Account:1001"},
					Weights:   utils.DynamicWeights{{Weight: 10}},
					MaxHits:   -1,
					Async:     true,
				},
			}, &reply); err != nil {
			t.Fatalf("AdminSv1SetThresholdProfile failed: %v", err)
		} else if reply != utils.OK {
			t.Fatalf("AdminSv1SetThresholdProfile reply = %s, want OK", reply)
		}
	})

	t.Run("statsAndThresholdsFlags", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "statsAndThresholdsEvent",
				APIOpts: map[string]any{
					utils.MetaStats:      true,
					utils.MetaThresholds: true,
					utils.MetaEEs:        true,
					utils.MetaOriginID:   "OriginID_statsAndThresholds",
					utils.MetaUsage:      10 * time.Minute,
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.Usage:        10 * time.Minute,
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent with *stats+*thresholds failed: %v", err)
		}
		if len(rply.StatQueueIDs) == 0 {
			t.Error("StatQueueIDs should be populated with *stats flag")
		}
		sqIDs, ok := rply.StatQueueIDs[utils.MetaPrimary]
		if !ok || !slices.Contains(sqIDs, "SQ_1001") {
			t.Errorf("StatQueueIDs = %v, want to contain SQ_1001 under *primary", rply.StatQueueIDs)
		}
		if len(rply.ThresholdIDs) == 0 {
			t.Error("ThresholdIDs should be populated with *thresholds flag")
		}
		thIDs, ok := rply.ThresholdIDs[utils.MetaPrimary]
		if !ok || !slices.Contains(thIDs, "THD_1001") {
			t.Errorf("ThresholdIDs = %v, want to contain THD_1001 under *primary", rply.ThresholdIDs)
		}
		if len(rply.EventExporters) == 0 {
			t.Fatal("EventExporters should not be empty with *ees flag")
		}
	})

	t.Run("noMatchStatsAndThresholds", func(t *testing.T) {
		var rply V1ProcessEventReply
		err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noMatchEvent",
				APIOpts: map[string]any{
					utils.MetaStats:      true,
					utils.MetaThresholds: true,
					utils.MetaOriginID:   "OriginID_noMatch",
				},
				Event: map[string]any{
					utils.AccountField: "9999",
					utils.Destination:  "1002",
					utils.Usage:        10 * time.Minute,
				},
			}, &rply)
		if err != nil {
			t.Logf("ProcessEvent noMatch returned: %v (expected when no profiles match)", err)
		}
		if len(rply.StatQueueIDs) != 0 {
			t.Errorf("StatQueueIDs should be empty when no profile matches, got: %v", rply.StatQueueIDs)
		}
		if len(rply.ThresholdIDs) != 0 {
			t.Errorf("ThresholdIDs should be empty when no profile matches, got: %v", rply.ThresholdIDs)
		}
	})
}

func TestSessionSv1ProcessEventSTerminator(t *testing.T) {
	ng := engine.TestEngine{
		ConfigJSON: `{
"logger": {"level": 7},
"sessions": {
	"enabled": true
}
}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}
	client, _ := ng.Run(t)

	checkActiveSessions := func(t *testing.T, wantCount int) {
		t.Helper()
		var sessions []*ExternalSession
		err := client.Call(context.Background(), utils.SessionSv1GetActiveSessions,
			new(utils.SessionFilter), &sessions)
		if wantCount == 0 {
			if err != nil && err.Error() != utils.ErrNotFound.Error() {
				t.Fatalf("GetActiveSessions unexpected error: %v", err)
			}
		} else if err != nil {
			t.Fatalf("GetActiveSessions unexpected error: %v", err)
		}
		if len(sessions) != wantCount {
			t.Fatalf("GetActiveSessions received %d sessions, want %d: %s",
				len(sessions), wantCount, utils.ToIJSON(sessions))
		}
	}

	t.Run("expiresAfterTTL", func(t *testing.T) {
		originID := "TTLNoUpdate"
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "SessInitTTL",
				APIOpts: map[string]any{
					utils.MetaSession:      true,
					utils.MetaOriginID:     originID,
					utils.OptsSesTTL:       "300ms",
					utils.MetaInterimUsage: 10 * time.Second,
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(*session) failed: %v", err)
		}
		checkActiveSessions(t, 1)
		time.Sleep(500 * time.Millisecond)
		checkActiveSessions(t, 0)
	})

	t.Run("sessionEventResetsTTL", func(t *testing.T) {
		originID := "TTLReset"
		sendSessionEvent := func(t *testing.T, evID string) {
			t.Helper()
			var rply V1ProcessEventReply
			if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
				&utils.CGREvent{
					Tenant: "cgrates.org",
					ID:     evID,
					APIOpts: map[string]any{
						utils.MetaSession:      true,
						utils.MetaOriginID:     originID,
						utils.OptsSesTTL:       "400ms",
						utils.MetaInterimUsage: 10 * time.Second,
					},
					Event: map[string]any{
						utils.AccountField: "1001",
						utils.Destination:  "1002",
						utils.AnswerTime:   "2018-01-07T17:00:00Z",
					},
				}, &rply); err != nil {
				t.Fatalf("ProcessEvent(*session) failed: %v", err)
			}
		}

		sendSessionEvent(t, "createTTLReset")
		checkActiveSessions(t, 1)

		time.Sleep(250 * time.Millisecond)
		sendSessionEvent(t, "updateTTLReset")
		checkActiveSessions(t, 1)

		time.Sleep(250 * time.Millisecond)
		checkActiveSessions(t, 1)

		time.Sleep(300 * time.Millisecond)
		checkActiveSessions(t, 0)
	})

	t.Run("terminateStopsTTL", func(t *testing.T) {
		originID := "TTLTerminate"
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "createTTLTerminate",
				APIOpts: map[string]any{
					utils.MetaSession:      true,
					utils.MetaOriginID:     originID,
					utils.OptsSesTTL:       "300ms",
					utils.MetaInterimUsage: 10 * time.Second,
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(*session) failed: %v", err)
		}
		checkActiveSessions(t, 1)

		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "terminateTTLTerminate",
				APIOpts: map[string]any{
					utils.MetaSession:    true,
					utils.MetaTerminate:  true,
					utils.MetaOriginID:   originID,
					utils.MetaTotalUsage: 5 * time.Second,
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(*terminate) failed: %v", err)
		}
		checkActiveSessions(t, 0)

		time.Sleep(500 * time.Millisecond)
		checkActiveSessions(t, 0)
	})

	t.Run("terminateEmptyCharges", func(t *testing.T) {
		originID := "EmptyCharges"
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "createEmptyCharges",
				APIOpts: map[string]any{
					utils.MetaSession:  true,
					utils.MetaAccounts: true,
					utils.MetaDebit:    true,
					utils.MetaUsage:    0,
					utils.MetaOriginID: originID,
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(*session) failed: %v", err)
		}
		checkActiveSessions(t, 1)

		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "updateEmptyCharges",
				APIOpts: map[string]any{
					utils.MetaSession:      true,
					utils.MetaInterimUsage: 10 * time.Second,
					utils.MetaOriginID:     originID,
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(*session) failed: %v", err)
		}

		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "terminateEmptyCharges",
				APIOpts: map[string]any{
					utils.MetaSession:    true,
					utils.MetaTerminate:  true,
					utils.MetaOriginID:   originID,
					utils.MetaTotalUsage: 5 * time.Second,
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(*terminate) failed: %v", err)
		}
		checkActiveSessions(t, 0)
	})
}

func TestSessionSv1ProcessEventAuthorizeOnly(t *testing.T) {
	ng := engine.TestEngine{
		ConfigJSON: `{
"sessions": {
    "enabled": true,
    "conns": {
        "*chargers": [{"connIDs": ["*localhost"]}],
        "*accounts": [{"connIDs": ["*localhost"]}]
    }
},
"chargers": {
    "enabled": true
},
"accounts": {
    "enabled": true
},
"admins": {
    "enabled": true
}
}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}

	client, _ := ng.Run(t)

	var reply string
	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       "cgrates.org",
				ID:           "DEFAULT",
				RunID:        utils.MetaDefault,
				AttributeIDs: []string{utils.MetaNone},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile: %v", err)
	}

	if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
		&utils.AccountWithAPIOpts{
			Account: &utils.Account{
				Tenant: "cgrates.org",
				ID:     "1001",
				Balances: map[string]*utils.Balance{
					"BAL1": {
						ID:      "BAL1",
						Type:    utils.MetaAbstract,
						Weights: utils.DynamicWeights{{Weight: 5}},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(1, 0),
								RecurrentFee: utils.NewDecimal(0, 0),
							},
						},
						Units: utils.NewDecimalFromFloat64(float64(300 * time.Second)),
					},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetAccount: %v", err)
	}

	t.Run("authorize", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "authorize1",
				APIOpts: map[string]any{
					utils.MetaChargers:  true,
					utils.MetaAccounts:  true,
					utils.MetaAuthorize: true,
					utils.MetaUsage:     90 * time.Second,
					utils.MetaOriginID:  "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(authorize): %v", err)
		}
		usage, ok := rply.AccountsUsage[utils.MetaDefault]
		if !ok {
			t.Fatal("AccountSUsage missing *default")
		}
		if usage != 90*time.Second {
			t.Errorf("AccountsUsage[*default] = %v, want 1m30s", usage)
		}
	})

	var acnt utils.Account
	if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "1001"}},
		&acnt); err != nil {
		t.Fatalf("AdminSv1GetAccount: %v", err)
	} else if want := utils.NewDecimalFromFloat64(float64(300 * time.Second)); acnt.Balances["BAL1"].Units.Compare(want) != 0 {
		t.Errorf("expected balance unchanged at 300s (authorize only, no debit), got: %+v", acnt.Balances["BAL1"].Units)
	}
}

func TestSessionSv1ProcessEventDebitMultiBalanceWeight(t *testing.T) {
	ng := engine.TestEngine{
		ConfigJSON: `{
"sessions": {
    "enabled": true,
    "conns": {
        "*chargers": [{"connIDs": ["*localhost"]}],
        "*accounts": [{"connIDs": ["*localhost"]}]
    }
},
"chargers": {
    "enabled": true
},
"accounts": {
    "enabled": true
},
"admins": {
    "enabled": true
}
}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}

	client, _ := ng.Run(t)

	var reply string
	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       "cgrates.org",
				ID:           "DEFAULT",
				RunID:        utils.MetaDefault,
				AttributeIDs: []string{utils.MetaNone},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile: %v", err)
	}

	if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
		&utils.AccountWithAPIOpts{
			Account: &utils.Account{
				Tenant: "cgrates.org",
				ID:     "1001",
				Balances: map[string]*utils.Balance{
					"BalHigh": {
						ID:      "BalHigh",
						Type:    utils.MetaAbstract,
						Weights: utils.DynamicWeights{{Weight: 20}},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(1, 0),
								RecurrentFee: utils.NewDecimal(0, 0),
							},
						},
						Units: utils.NewDecimalFromFloat64(float64(60 * time.Second)),
					},
					"BalLow": {
						ID:      "BalLow",
						Type:    utils.MetaAbstract,
						Weights: utils.DynamicWeights{{Weight: 10}},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(1, 0),
								RecurrentFee: utils.NewDecimal(0, 0),
							},
						},
						Units: utils.NewDecimalFromFloat64(float64(300 * time.Second)),
					},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetAccount: %v", err)
	}

	t.Run("debit", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "debitMultiBalance1",
				APIOpts: map[string]any{
					utils.MetaChargers: true,
					utils.MetaAccounts: true,
					utils.MetaDebit:    true,
					utils.MetaUsage:    90 * time.Second,
					utils.MetaOriginID: "OriginIDMultiBalance",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(debit): %v", err)
		}
		usage, ok := rply.AccountsUsage[utils.MetaDefault]
		if !ok {
			t.Fatal("AccountSUsage missing *default")
		}
		if usage != 90*time.Second {
			t.Errorf("AccountsUsage[*default] = %v, want 1m30s", usage)
		}
	})

	var acnt utils.Account
	if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "1001"}},
		&acnt); err != nil {
		t.Fatalf("AdminSv1GetAccount: %v", err)
	}

	if want := utils.NewDecimalFromFloat64(0); acnt.Balances["BalHigh"].Units.Compare(want) != 0 {
		t.Errorf("expected BalHigh  consumed to 0, got: %+v", acnt.Balances["BalHigh"].Units)
	}

	if want := utils.NewDecimalFromFloat64(float64(270 * time.Second)); acnt.Balances["BalLow"].Units.Compare(want) != 0 {
		t.Errorf("expected BalLow debited by remainder to 270s, got: %+v", acnt.Balances["BalLow"].Units)
	}
}

func TestSessionSv1ProcessEventAuthorizeInsufficientBalance(t *testing.T) {
	ng := engine.TestEngine{
		ConfigJSON: `{
"sessions": {
    "enabled": true,
    "conns": {
        "*chargers": [{"connIDs": ["*localhost"]}],
        "*accounts": [{"connIDs": ["*localhost"]}]
    }
},
"chargers": {
    "enabled": true
},
"accounts": {
    "enabled": true
},
"admins": {
    "enabled": true
}
}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}
	client, _ := ng.Run(t)

	var reply string
	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       "cgrates.org",
				ID:           "DEFAULT",
				RunID:        utils.MetaDefault,
				AttributeIDs: []string{utils.MetaNone},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile: %v", err)
	}
	if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
		&utils.AccountWithAPIOpts{
			Account: &utils.Account{
				Tenant: "cgrates.org",
				ID:     "1001",
				Balances: map[string]*utils.Balance{
					"BAL1": {
						ID:      "BAL1",
						Type:    utils.MetaAbstract,
						Weights: utils.DynamicWeights{{Weight: 5}},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(1, 0),
								RecurrentFee: utils.NewDecimal(0, 0),
							},
						},
						Units: utils.NewDecimalFromFloat64(float64(50 * time.Second)),
					},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetAccount: %v", err)
	}

	t.Run("authorize", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "authorize1",
				APIOpts: map[string]any{
					utils.MetaChargers:  true,
					utils.MetaAccounts:  true,
					utils.MetaAuthorize: true,
					utils.MetaUsage:     90 * time.Second,
					utils.MetaOriginID:  "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(authorize): %v", err)
		}
		usage, ok := rply.AccountsUsage[utils.MetaDefault]
		if !ok {
			t.Fatal("AccountSUsage missing *default")
		}
		if usage != 50*time.Second {
			t.Errorf("AccountsUsage[*default] = %v, want 50s", usage)
		}
	})

	var acnt utils.Account
	if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "1001"}},
		&acnt); err != nil {
		t.Fatalf("AdminSv1GetAccount: %v", err)
	} else if want := utils.NewDecimalFromFloat64(float64(50 * time.Second)); acnt.Balances["BAL1"].Units.Compare(want) != 0 {
		t.Errorf("expected balance unchanged at 50s, got: %+v", acnt.Balances["BAL1"].Units)
	}
}

func TestSessionSv1ProcessEventDebitConcreteBalanceWithRecurrentFee(t *testing.T) {
	ng := engine.TestEngine{
		ConfigJSON: `{
"sessions": {
    "enabled": true,
    "conns": {
        "*chargers": [{"connIDs": ["*localhost"]}],
        "*accounts": [{"connIDs": ["*localhost"]}]
    }
},
"chargers": {
    "enabled": true
},
"accounts": {
    "enabled": true
},
"admins": {
    "enabled": true
}
}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}
	client, _ := ng.Run(t)

	var reply string
	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       "cgrates.org",
				ID:           "DEFAULT",
				RunID:        utils.MetaDefault,
				AttributeIDs: []string{utils.MetaNone},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile: %v", err)
	}

	if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
		&utils.AccountWithAPIOpts{
			Account: &utils.Account{
				Tenant: "cgrates.org",
				ID:     "1001",
				Balances: map[string]*utils.Balance{
					"MonetaryBal": {
						ID:      "MonetaryBal",
						Type:    utils.MetaConcrete,
						Weights: utils.DynamicWeights{{Weight: 10}},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimalFromFloat64(float64(time.Second)),
								RecurrentFee: utils.NewDecimal(1, 1),
							},
						},
						Units: utils.NewDecimalFromFloat64(10.0),
					},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetAccount: %v", err)
	}

	t.Run("debit", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "concreteBalEvent1",
				APIOpts: map[string]any{
					utils.MetaChargers: true,
					utils.MetaAccounts: true,
					utils.MetaDebit:    true,
					utils.MetaUsage:    60 * time.Second,
					utils.MetaOriginID: "OriginIDConcreteBal",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(debit): %v", err)
		}
	})

	var acnt utils.Account
	if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "1001"}},
		&acnt); err != nil {
		t.Fatalf("AdminSv1GetAccount: %v", err)
	} else if want := utils.NewDecimalFromFloat64(4.00); acnt.Balances["MonetaryBal"].Units.Compare(want) != 0 {
		t.Errorf("expected 4.00 remaining after 60s debit at 0.10/sec, got: %+v", acnt.Balances["MonetaryBal"].Units)
	}
}

func TestSessionSv1ProcessEventTTL(t *testing.T) {
	ng := engine.TestEngine{
		ConfigJSON: `{
"logger": {
        "level": 7
},
"sessions": {
        "enabled": true,
        "conns": {
                "*accounts": [{"connIDs": ["*localhost"]}],
                "*cdrs": [{"connIDs": ["*localhost"]}]
        }
},
"accounts": {
        "enabled": true,
        "indexed_selects": true
},
"cdrs": {
        "enabled": true
},
"admins": {
        "enabled": true 
        }
}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}
	client, _ := ng.Run(t)
	time.Sleep(100 * time.Millisecond)

	t.Run("SetAccount", func(t *testing.T) {
		var reply string
		if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
			&utils.AccountWithAPIOpts{
				Account: &utils.Account{
					Tenant:    "cgrates.org",
					ID:        "1001",
					FilterIDs: []string{"*string:~*req.Account:1001"},
					Balances: map[string]*utils.Balance{
						"DATA1": {
							ID:      "DATA1",
							Type:    utils.MetaAbstract,
							Weights: utils.DynamicWeights{{Weight: 5}},
							CostIncrements: []*utils.CostIncrement{
								{Increment: utils.NewDecimal(1, 0), RecurrentFee: utils.NewDecimal(0, 0)},
							},
							Units: utils.NewDecimalFromFloat64(500),
						},
					},
				},
			}, &reply); err != nil {
			t.Fatalf("SetAccount failed: %v", err)
		}
	})

	t.Run("SessionProcessEventDebit", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "TTLLedgerStart",
				APIOpts: map[string]any{
					utils.MetaSession:      true,
					utils.MetaAccounts:     true,
					utils.MetaDebit:        true,
					utils.MetaOriginID:     "sessionTTL",
					utils.OptsSesTTL:       "300ms",
					utils.MetaInterimUsage: 10,
				},
				Event: map[string]any{
					utils.AccountField: "1001",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(*session start) failed: %v", err)
		}
		var acnt utils.Account
		if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
			&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "1001"}},
			&acnt); err != nil {
			t.Fatalf("GetAccount: %v", err)
		}
		bal, has := acnt.Balances["DATA1"]
		if !has {
			t.Fatalf("balance not found")
		}
		if bal.Units.Compare(utils.NewDecimal(490, 0)) != 0 {
			t.Error("balance debited incorrectly")
		}
	})

	t.Run("SessionProcessEventUpdate", func(t *testing.T) {

		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "TTLLedgerReconcile",
				APIOpts: map[string]any{
					utils.MetaSession:         true,
					utils.MetaAccounts:        true,
					utils.MetaDebit:           true,
					utils.MetaOriginID:        "sessionTTL",
					utils.OptsSesTTL:          "300ms",
					utils.MetaInterimConsumed: 7,
				},
				Event: map[string]any{
					utils.AccountField: 1001,
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(*session reconcile) failed: %v", err)
		}
		var acnt utils.Account
		if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
			&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "1001"}},
			&acnt); err != nil {
			t.Fatalf("GetAccount: %v", err)
		}
		bal, has := acnt.Balances["DATA1"]
		if !has {
			t.Fatalf("balance not found")
		}
		if bal.Units.Compare(utils.NewDecimal(490, 0)) != 0 {
			t.Error("balance debited incorrectly")
		}
	})

	t.Run("SessionTTlExpired", func(t *testing.T) {
		time.Sleep(500 * time.Millisecond)
		var sessions []*ExternalSession
		err := client.Call(context.Background(), utils.SessionSv1GetActiveSessions,
			new(utils.SessionFilter), &sessions)
		if err == nil || err.Error() != utils.ErrNotFound.Error() {
			t.Fatalf("expected %v error got %v", utils.ErrNotFound,
				err)
		}
	})

	t.Run("CheckBalance", func(t *testing.T) {
		var acnt utils.Account
		if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
			&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "1001"}},
			&acnt); err != nil {
			t.Fatalf("GetAccount: %v", err)
		}
		bal, has := acnt.Balances["DATA1"]
		if !has {
			t.Fatalf("balance not found")
		}
		if bal.Units.Compare(utils.NewDecimal(490, 0)) != 0 {
			t.Error("balance debited incorrectly")
		}
	})

}

func TestSessionSv1ProcessEventDebitMultipleAccounts(t *testing.T) {
	var dbCfg engine.DBCfg
	switch *utils.DBType {
	case utils.MetaInternal:
		dbCfg = engine.InternalDBCfg
	case utils.MetaRedis, utils.MetaMySQL, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}
	cfg := `{
                        "logger": {"level": 7},
                        "rates": {
                                "enabled": true
                        },
                        "cdrs": {
                                "enabled": true,
                                "conns": {
                                        "*chargers": [{"connIDs": ["*internal"]}],
                                        "*rates": [{"connIDs": ["*internal"]}]
                                },
                        },
                        "attributes": {
                                "enabled": true,
                        },
                        "chargers": {
                                "enabled": true,
                                "conns": {
                                        "*attributes": [{"connIDs": ["*internal"]}]
                                },
                        },
                        "admins": {
                                "enabled": true
                        },
                        "sessions": {
                                "enabled": true,
                                "conns": {
                                        "*accounts": [{"connIDs": ["*localhost"]}]
                                }
                        },
                        "accounts": {
                                "enabled": true,
                                "indexed_selects": true
                        },
                        "admins": {"enabled": true}
                }`

	ng := engine.TestEngine{
		ConfigJSON: cfg,
		Encoding:   *utils.Encoding,
		DBCfg:      dbCfg,
	}
	client, _ := ng.Run(t)
	time.Sleep(100 * time.Millisecond)

	t.Run("SetAccounts", func(t *testing.T) {
		var reply string
		if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
			&utils.AccountWithAPIOpts{
				Account: &utils.Account{
					Tenant:    "cgrates.org",
					ID:        "1001",
					FilterIDs: []string{"*string:~*req.AccountGroup:GRP1"},
					Weights:   utils.DynamicWeights{{Weight: 50}},
					Balances: map[string]*utils.Balance{
						"DATA1": {
							ID:      "DATA1",
							Type:    utils.MetaAbstract,
							Weights: utils.DynamicWeights{{Weight: 5}},
							CostIncrements: []*utils.CostIncrement{
								{Increment: utils.NewDecimal(1, 0), RecurrentFee: utils.NewDecimal(0, 0)},
							},
							Units: utils.NewDecimalFromFloat64(500),
						},
					},
				},
			}, &reply); err != nil {
			t.Fatalf("SetAccount: %v", err)
		}

		if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
			&utils.AccountWithAPIOpts{
				Account: &utils.Account{
					Tenant:    "cgrates.org",
					ID:        "1002",
					FilterIDs: []string{"*string:~*req.AccountGroup:GRP1"},
					Weights:   utils.DynamicWeights{{Weight: 50}},
					Balances: map[string]*utils.Balance{
						"DATA1": {
							ID:      "DATA1",
							Type:    utils.MetaAbstract,
							Weights: utils.DynamicWeights{{Weight: 5}},
							CostIncrements: []*utils.CostIncrement{
								{Increment: utils.NewDecimal(1, 0), RecurrentFee: utils.NewDecimal(0, 0)},
							},
							Units: utils.NewDecimalFromFloat64(500),
						},
					},
				},
			}, &reply); err != nil {
			t.Fatalf("SetAccount: %v", err)
		}
	})

	t.Run("ProcessEvent", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				APIOpts: map[string]any{
					utils.MetaAccounts: true,
					utils.MetaDebit:    true,
					utils.MetaUsage:    1000,
					utils.MetaOriginID: "testMultipleAccounts",
				},
				Event: map[string]any{
					"AccountGroup": "GRP1",
				},
			}, &rply); err != nil {
			t.Errorf("ProcessEvent failed: %v", err)
		}
	})

	t.Run("CheckBalances", func(t *testing.T) {
		var acnt1, acnt2 utils.Account
		if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
			&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "1001"}},
			&acnt1); err != nil {
			t.Fatalf("GetAccount: %v", err)
		}
		bal1, has := acnt1.Balances["DATA1"]
		if !has {
			t.Fatal("balance not found")
		}
		if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
			&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "1002"}},
			&acnt2); err != nil {
			t.Fatalf("GetAccount: %v", err)
		}
		bal2, has := acnt2.Balances["DATA1"]
		if !has {
			t.Fatal("balance not found")
		}
		if bal1.Units.Compare(utils.NewDecimal(0, 0)) != 0 || bal2.Units.Compare(utils.NewDecimal(0, 0)) != 0 {
			t.Errorf("balances not debited correctly: balance1 = %s, balance2 =%s", bal1.Units.String(), bal2.Units.String())
		}
	})
}

func TestSessionSv1ProcessEventDebitBalanceFallback(t *testing.T) {
	ng := engine.TestEngine{
		ConfigJSON: `{
"sessions": {
    "enabled": true,
    "conns": {
        "*chargers": [{"connIDs": ["*localhost"]}],
        "*accounts": [{"connIDs": ["*localhost"]}]
    }
},
"chargers": {
    "enabled": true
},
"accounts": {
    "enabled": true
},
"admins": {
    "enabled": true
}
}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}
	client, _ := ng.Run(t)

	var reply string
	if err := client.Call(context.Background(), utils.AdminSv1SetChargerProfile,
		&utils.ChargerProfileWithAPIOpts{
			ChargerProfile: &utils.ChargerProfile{
				Tenant:       "cgrates.org",
				ID:           "DEFAULT",
				RunID:        utils.MetaDefault,
				AttributeIDs: []string{utils.MetaNone},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetChargerProfile: %v", err)
	}

	if err := client.Call(context.Background(), utils.AdminSv1SetAccount,
		&utils.AccountWithAPIOpts{
			Account: &utils.Account{
				Tenant: "cgrates.org",
				ID:     "1001",
				Balances: map[string]*utils.Balance{
					"Primary": {
						ID:      "Primary",
						Type:    utils.MetaAbstract,
						Weights: utils.DynamicWeights{{Weight: 10}},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(1, 0),
								RecurrentFee: utils.NewDecimal(0, 0),
							},
						},
						Units: utils.NewDecimalFromFloat64(float64(30 * time.Second)),
					},
					"Secondary": {
						ID:      "Secondary",
						Type:    utils.MetaAbstract,
						Weights: utils.DynamicWeights{{Weight: 5}},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(1, 0),
								RecurrentFee: utils.NewDecimal(0, 0),
							},
						},
						Units: utils.NewDecimalFromFloat64(float64(200 * time.Second)),
					},
				},
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetAccount: %v", err)
	}

	t.Run("debit", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "fallbackEvent1",
				APIOpts: map[string]any{
					utils.MetaChargers: true,
					utils.MetaAccounts: true,
					utils.MetaDebit:    true,
					utils.MetaUsage:    90 * time.Second,
					utils.MetaOriginID: "OriginIDFallback",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(debit): %v", err)
		}
		usage, ok := rply.AccountsUsage[utils.MetaDefault]
		if !ok {
			t.Fatal("AccountsUsage missing *default")
		}
		if usage != 90*time.Second {
			t.Errorf("AccountsUsage[*default] = %v, want 90s", usage)
		}
	})

	var acnt utils.Account
	if err := client.Call(context.Background(), utils.AdminSv1GetAccount,
		&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "1001"}},
		&acnt); err != nil {
		t.Fatalf("AdminSv1GetAccount: %v", err)
	} else {
		if want := utils.NewDecimal(0, 0); acnt.Balances["Primary"].Units.Compare(want) != 0 {
			t.Errorf("expected Primary fully consumed (0s), got: %+v", acnt.Balances["Primary"].Units)
		}
		if want := utils.NewDecimalFromFloat64(float64(140 * time.Second)); acnt.Balances["Secondary"].Units.Compare(want) != 0 {
			t.Errorf("expected Secondary at 140s remaining, got: %+v", acnt.Balances["Secondary"].Units)
		}
	}
}

func TestSessionSv1ProcessEventTTLNoUpdates(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaInternal:
	case utils.MetaMySQL, utils.MetaRedis, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	ng := engine.TestEngine{
		ConfigJSON: `{
"logger": {"level": 7},
"sessions": {
	"enabled": true
}
}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}
	client, _ := ng.Run(t)

	checkActiveSessions := func(t *testing.T, wantCount int) []*ExternalSession {
		t.Helper()
		var sessions []*ExternalSession
		err := client.Call(context.Background(), utils.SessionSv1GetActiveSessions,
			new(utils.SessionFilter), &sessions)
		if wantCount == 0 {
			if err != nil && err.Error() != utils.ErrNotFound.Error() {
				t.Fatalf("GetActiveSessions unexpected error: %v", err)
			}
		} else if err != nil {
			t.Fatalf("GetActiveSessions unexpected error: %v", err)
		}
		if len(sessions) != wantCount {
			t.Fatalf("GetActiveSessions received %d sessions, want %d: %s",
				len(sessions), wantCount, utils.ToIJSON(sessions))
		}
		return sessions
	}

	t.Run("sessionStartedWithTTLNoUpdateExpires", func(t *testing.T) {
		originID := "TTLNoUpdate"
		ttl := 300 * time.Millisecond

		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "SessInitTTLNoUpdate",
				APIOpts: map[string]any{
					utils.MetaSession:      true,
					utils.MetaOriginID:     originID,
					utils.OptsSesTTL:       "300ms",
					utils.MetaInterimUsage: 10 * time.Second,
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
					utils.AnswerTime:   "2018-01-07T17:00:00Z",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(*session) failed: %v", err)
		}

		sessions := checkActiveSessions(t, 1)
		s := sessions[0]

		acc, err := s.CGREvent.FieldAsString(utils.AccountField)
		if err != nil {
			t.Errorf("failed to get Account: %v", err)
		} else if acc != "1001" {
			t.Errorf("expected Account 1001, got %s", acc)
		}

		dst, err := s.CGREvent.FieldAsString(utils.Destination)
		if err != nil {
			t.Errorf("failed to get Destination: %v", err)
		} else if dst != "1002" {
			t.Errorf("expected Destination 1002, got %s", dst)
		}

		if got := s.CGREvent.APIOpts[utils.MetaOriginID]; got != originID {
			t.Errorf("expected OriginID %s, got %v", originID, got)
		}

		time.Sleep(ttl - 100*time.Millisecond)
		checkActiveSessions(t, 1)

		time.Sleep(300 * time.Millisecond)
		checkActiveSessions(t, 0)
	})
}

func TestSessionSv1GetActiveSessionsFilters(t *testing.T) {
	cfg1 := `{
"listen": {
	"rpcJSON": "127.0.0.1:3312",
	"rpcGOB": "127.0.0.1:3313",
	"http": "127.0.0.1:3380"
},

"sessions": {
	"enabled": true,
	"listenBiJSON": "127.0.0.1:3314",
	"conns": {
        "*chargers":   [{"ConnIDs": ["*internal"]}],
                }
},
"attributes": {
	"enabled": true
},

"chargers": {
	"enabled": true,
	"conns": {
		"*attributes": [{"connIDs": ["*internal"]}]
	},
},
}`

	cfg2 := `{
"listen": {
	"rpcJSON": "127.0.0.1:3322",
	"rpcGOB": "127.0.0.1:3323",
	"http": "127.0.0.1:3390"
},
"sessions": {
	"enabled": true,
	"listenBiJSON": "127.0.0.1:3324",
	"sessionIndexes": ["Account"],	
	"conns": {
        "*chargers":   [{"ConnIDs": ["*internal"]}],
                }
},
"attributes": {
	"enabled": true
},

"chargers": {
	"enabled": true,
	"conns": {
		"*attributes": [{"connIDs": ["*internal"]}]
	},
},
}`
	testEngine := engine.TestEngine{
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
		TpFiles: map[string]string{
			utils.ChargersCsv: `#Tenant,ID,FilterIDs,Weights,Blockers,RunID,AttributeIDs
cgrates.org,Charger1,,;20,,Chrg1,*none
cgrates.org,Charger2,,;20,,Chrg2,*constant:*opts.*originID:sessFltr3`,
			utils.AttributesCsv: `#Tenant,ID,FilterIDs,Weights,Blockers,AttributeFilterIDs,AttributeBlockers,Path,Type,Value
cgrates.org,ATTR1,,;10,;false,,,*opts.*originID,*constant,sessFltr3`,
		},
	}

	ng1 := testEngine
	ng1.ConfigJSON = cfg1
	client1, _ := ng1.Run(t)

	ng2 := testEngine
	ng2.ConfigJSON = cfg2
	client2, _ := ng2.Run(t)

	runPerEngine := func(t *testing.T, client *birpc.Client, suffixStr string) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     utils.GenUUID(),
				APIOpts: map[string]any{
					utils.MetaSession:      true,
					utils.MetaOriginID:     "sessFltr1",
					utils.MetaInterimUsage: 10 * time.Second,
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Destination:  "1002",
				},
			}, &rply); err != nil {
			t.Fatal(err)
		}
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     utils.GenUUID(),
				APIOpts: map[string]any{
					utils.MetaSession:      true,
					utils.MetaChargers:     true,
					utils.MetaOriginID:     "sessFltr2",
					utils.MetaInterimUsage: 10 * time.Second,
				},
				Event: map[string]any{
					utils.AccountField: "1002",
					utils.Destination:  "1003",
				},
			}, &rply); err != nil {
			t.Fatal(err)
		}

		t.Run("GetActiveSessionsNoFilters"+suffixStr, func(t *testing.T) {
			var sessions []*ExternalSession
			if err := client.Call(context.Background(), utils.SessionSv1GetActiveSessions,
				&utils.SessionFilter{}, &sessions); err != nil {
				t.Fatal(err)
			}
			var originIDs []string
			for _, s := range sessions {
				originIDs = append(originIDs, s.CGREvent.APIOpts[utils.MetaOriginID].(string))
			}
			slices.Sort(originIDs)
			if want := []string{"sessFltr1", "sessFltr2", "sessFltr3"}; !slices.Equal(originIDs, want) {
				t.Errorf("wrong sessions returned %s", utils.ToIJSON(sessions))
			}
			var count int
			if err := client.Call(context.Background(), utils.SessionSv1GetActiveSessionsCount,
				&utils.SessionFilter{}, &count); err != nil {
				t.Fatal(err)
			} else if count != 3 {
				t.Errorf(" want 3, got %d", count)
			}
		})
		t.Run("GetActiveSessionsFilter"+suffixStr, func(t *testing.T) {
			var sessions []*ExternalSession
			if err := client.Call(context.Background(), utils.SessionSv1GetActiveSessions,
				&utils.SessionFilter{
					Filters: []string{"*string:~*req.Account:1001"},
				}, &sessions); err != nil {
				t.Fatal(err)
			}
			var originIDs []string
			for _, s := range sessions {
				originIDs = append(originIDs, s.CGREvent.APIOpts[utils.MetaOriginID].(string))
			}
			slices.Sort(originIDs)
			if want := []string{"sessFltr1"}; !slices.Equal(originIDs, want) {
				t.Errorf("wrong sessions returned %s", utils.ToIJSON(sessions))
			}
			var count int
			if err := client.Call(context.Background(), utils.SessionSv1GetActiveSessionsCount,
				&utils.SessionFilter{
					Filters: []string{"*string:~*req.Account:1001"},
				}, &count); err != nil {
				t.Fatal(err)
			} else if count != 1 {
				t.Errorf("want 1, got %d", count)
			}
		})

		t.Run("GetActiveSessionsPrefix"+suffixStr, func(t *testing.T) {
			var sessions []*ExternalSession
			if err := client.Call(context.Background(), utils.SessionSv1GetActiveSessions,
				&utils.SessionFilter{
					Filters: []string{"*prefix:~*req.Destination:100"},
				}, &sessions); err != nil {
				t.Fatal(err)
			}
			var originIDs []string
			for _, s := range sessions {
				originIDs = append(originIDs, s.CGREvent.APIOpts[utils.MetaOriginID].(string))
			}
			slices.Sort(originIDs)
			if want := []string{"sessFltr1", "sessFltr2", "sessFltr3"}; !slices.Equal(originIDs, want) {
				t.Errorf("wrong sessions returned %s", utils.ToIJSON(sessions))
			}
			var count int
			if err := client.Call(context.Background(), utils.SessionSv1GetActiveSessionsCount,
				&utils.SessionFilter{
					Filters: []string{"*prefix:~*req.Destination:100"},
				}, &count); err != nil {
				t.Fatal(err)
			} else if count != 3 {
				t.Errorf("want 3, got %d", count)
			}
		})
		t.Run("GetActiveSessionsMultipleFilters"+suffixStr, func(t *testing.T) {
			var sessions []*ExternalSession
			if err := client.Call(context.Background(), utils.SessionSv1GetActiveSessions,
				&utils.SessionFilter{
					Filters: []string{
						"*string:~*req.Account:1002",
						"*string:~*req.Destination:1003",
					},
				}, &sessions); err != nil {
				t.Fatal(err)
			}
			var originIDs []string
			for _, s := range sessions {
				originIDs = append(originIDs, s.CGREvent.APIOpts[utils.MetaOriginID].(string))
			}
			slices.Sort(originIDs)
			if want := []string{"sessFltr2", "sessFltr3"}; !slices.Equal(originIDs, want) {
				t.Errorf("wrong sessions returned %s", utils.ToIJSON(sessions))
			}
			var count int
			if err := client.Call(context.Background(), utils.SessionSv1GetActiveSessionsCount,
				&utils.SessionFilter{
					Filters: []string{
						"*string:~*req.Account:1002",
						"*string:~*req.Destination:1003",
					},
				}, &count); err != nil {
				t.Fatal(err)
			} else if count != 2 {
				t.Errorf("want 2, got %d", count)
			}
		})
	}
	runPerEngine(t, client1, utils.EmptyString)
	runPerEngine(t, client2, "Indexed")
}

func TestSessionSv1ProcessEventAlterIndexedField(t *testing.T) {
	ng := engine.TestEngine{
		ConfigJSON: `{
"sessions": {
	"enabled": true,
	"sessionIndexes": ["Account"],
	 "opts": {
		"*alterableFields": [
			{
				"tenant": "cgrates.org",
				"filterIDs": [],
				"values": ["Account"]
			},
		]
	},
	"conns": {
		"*chargers": [{"connIDs": ["*internal"]}]
	}
},
"attributes": {
	"enabled": true
},
"chargers": {
	"enabled": true,
	"conns": {
		"*attributes": [{"connIDs": ["*internal"]}]
	}
}
}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
		TpFiles: map[string]string{
			utils.ChargersCsv: `#Tenant,ID,FilterIDs,Weights,Blockers,RunID,AttributeIDs
cgrates.org,CHRG_1,,;20,,run1,*none
cgrates.org,CHRG_2,,;20,,run2,ATTR_ACNT_1002`,
			utils.AttributesCsv: `#Tenant,ID,FilterIDs,Weights,Blockers,AttributeFilterIDs,AttributeBlockers,Path,Type,Value
cgrates.org,ATTR_ACNT_1002,,;10,;false,,,*req.Account,*constant,1002`,
		},
	}
	client, _ := ng.Run(t)

	var rply V1ProcessEventReply
	if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
		&utils.CGREvent{
			Tenant: "cgrates.org",
			ID:     utils.GenUUID(),
			APIOpts: map[string]any{
				utils.MetaSession:      true,
				utils.MetaChargers:     true,
				utils.MetaOriginID:     "sessAlter",
				utils.MetaInterimUsage: 10 * time.Second,
			},
			Event: map[string]any{
				utils.AccountField: "1001",
			},
		}, &rply); err != nil {
		t.Fatal(err)
	}

	if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
		&utils.CGREvent{
			Tenant: "cgrates.org",
			ID:     utils.GenUUID(),
			APIOpts: map[string]any{
				utils.MetaSession:      true,
				utils.MetaRunID:        "run2",
				utils.MetaOriginID:     "sessAlter",
				utils.MetaInterimUsage: 10 * time.Second,
			},
			Event: map[string]any{
				utils.AccountField: "1003",
			},
		}, &rply); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		acnt    string
		expRuns map[string]string
	}{
		{
			name:    "AlteredRun",
			acnt:    "1003",
			expRuns: map[string]string{"run2": "1003"},
		},
		{
			name:    "NoMatch",
			acnt:    "1002",
			expRuns: map[string]string{},
		},
		{
			name:    "NonAlteredRun",
			acnt:    "1001",
			expRuns: map[string]string{"run1": "1001"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fltr := &utils.SessionFilter{
				Filters: []string{"*string:~*req.Account:" + tt.acnt},
			}
			var sessions []*ExternalSession
			if err := client.Call(context.Background(), utils.SessionSv1GetActiveSessions,
				fltr, &sessions); err != nil &&
				(len(tt.expRuns) != 0 || err.Error() != utils.ErrNotFound.Error()) {
				t.Fatal(err)
			}
			rcvRuns := make(map[string]string)
			for _, s := range sessions {
				rcvRuns[s.RunID] = utils.IfaceAsString(s.CGREvent.Event[utils.AccountField])
			}
			if !reflect.DeepEqual(tt.expRuns, rcvRuns) {
				t.Errorf("expected runs %s, received %s", utils.ToJSON(tt.expRuns), utils.ToIJSON(sessions))
			}
			var count int
			if err := client.Call(context.Background(), utils.SessionSv1GetActiveSessionsCount,
				fltr, &count); err != nil {
				t.Fatal(err)
			} else if count != len(tt.expRuns) {
				t.Errorf("expected count %d, received %d", len(tt.expRuns), count)
			}
		})
	}
}

func TestSessionSv1ProcessEventResources(t *testing.T) {
	ng := engine.TestEngine{
		ConfigJSON: `{
"logger": { "level": 7 },
"sessions": {
	"enabled": true,
	"conns": {
		"*resources": [{"connIDs": ["*localhost"]}]
	}
},
"resources": {
	"enabled": true,
	"storeInterval": "-1"
},
"admins": { "enabled": true }
}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}
	client, _ := ng.Run(t)

	for _, rp := range []*utils.ResourceProfile{
		{
			Tenant:            "cgrates.org",
			ID:                "RES_1001",
			FilterIDs:         []string{"*string:~*req.Account:1001"},
			Weights:           utils.DynamicWeights{{Weight: 10}},
			UsageTTL:          time.Hour,
			Limit:             2,
			AllocationMessage: "Allocated1001",
			Stored:            true,
		},
		{
			Tenant:            "cgrates.org",
			ID:                "RES_1002",
			FilterIDs:         []string{"*string:~*req.Account:1002"},
			Weights:           utils.DynamicWeights{{Weight: 10}},
			UsageTTL:          time.Hour,
			Limit:             1,
			AllocationMessage: "Allocated1002",
			Stored:            true,
		},
	} {
		var reply string
		if err := client.Call(context.Background(), utils.AdminSv1SetResourceProfile,
			&utils.ResourceProfileWithAPIOpts{ResourceProfile: rp}, &reply); err != nil {
			t.Fatalf("AdminSv1SetResourceProfile %s failed: %v", rp.ID, err)
		}
	}

	t.Run("allocateIncreasesUsage", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "allocateIncreasesUsage",
				APIOpts: map[string]any{
					utils.MetaResourcesAllocateCfg: true,
					utils.OptsResourcesUsageID:     "alloc1",
					utils.OptsResourcesUnits:       1,
					utils.MetaOriginID:             "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
				},
			}, &rply); err != nil {
			t.Fatal(err)
		}
		if msg := rply.ResourceAllocation[utils.MetaPrimary]; msg != "Allocated1001" {
			t.Errorf("unexpected allocation message: %q", msg)
		}

		var rs utils.Resource
		if err := client.Call(context.Background(), utils.ResourceSv1GetResource,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "RES_1001"},
			}, &rs); err != nil {
			t.Fatal(err)
		}
		if usage := rs.TotalUsage(); usage != 1 {
			t.Errorf("RES_1001 usage = %v, want 1", usage)
		}

		rs = utils.Resource{}
		if err := client.Call(context.Background(), utils.ResourceSv1GetResource,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "RES_1002"},
			}, &rs); err != nil {
			t.Fatal(err)
		}
		if usage := rs.TotalUsage(); usage != 0 {
			t.Errorf("RES_1002 usage = %v, want 0", usage)
		}
	})

	t.Run("allocateOverLimitFails", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "allocateOverLimitFails-alloc2",
				APIOpts: map[string]any{
					utils.MetaResourcesAllocateCfg: true,
					utils.OptsResourcesUsageID:     "alloc2",
					utils.OptsResourcesUnits:       1,
					utils.MetaOriginID:             "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
				},
			}, &rply); err != nil {
			t.Fatal(err)
		}

		var rs utils.Resource
		if err := client.Call(context.Background(), utils.ResourceSv1GetResource,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "RES_1001"},
			}, &rs); err != nil {
			t.Fatal(err)
		}
		if usage := rs.TotalUsage(); usage != 2 {
			t.Fatalf("RES_1001 usage = %v, want 2", usage)
		}

		rply = V1ProcessEventReply{}
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "allocateOverLimitFails-alloc3",
				APIOpts: map[string]any{
					utils.MetaResourcesAllocateCfg: true,
					utils.OptsResourcesUsageID:     "alloc3",
					utils.OptsResourcesUnits:       1,
					utils.MetaOriginID:             "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
				},
			}, &rply); err == nil {
			t.Fatal("expected an error when allocating over the limit")
		}

		rs = utils.Resource{}
		if err := client.Call(context.Background(), utils.ResourceSv1GetResource,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "RES_1001"},
			}, &rs); err != nil {
			t.Fatal(err)
		}
		if usage := rs.TotalUsage(); usage != 2 {
			t.Errorf("RES_1001 usage after rejected allocation = %v, want 2", usage)
		}
	})

	t.Run("releaseFreesUnits", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "releaseFreesUnits-release",
				APIOpts: map[string]any{
					utils.MetaResourcesReleaseCfg: true,
					utils.OptsResourcesUsageID:    "alloc1",
					utils.OptsResourcesUnits:      1,
					utils.MetaOriginID:            "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
				},
			}, &rply); err != nil {
			t.Fatal(err)
		}

		var rs utils.Resource
		if err := client.Call(context.Background(), utils.ResourceSv1GetResource,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "RES_1001"},
			}, &rs); err != nil {
			t.Fatal(err)
		}
		if usage := rs.TotalUsage(); usage != 1 {
			t.Fatalf("RES_1001 usage after release = %v, want 1", usage)
		}

		rply = V1ProcessEventReply{}
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "releaseFreesUnits-alloc3",
				APIOpts: map[string]any{
					utils.MetaResourcesAllocateCfg: true,
					utils.OptsResourcesUsageID:     "alloc3",
					utils.OptsResourcesUnits:       1,
					utils.MetaOriginID:             "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
				},
			}, &rply); err != nil {
			t.Errorf("allocation after release failed: %v", err)
		}
	})

	t.Run("profilesAreIndependent", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "profilesAreIndependent-other1",
				APIOpts: map[string]any{
					utils.MetaResourcesAllocateCfg: true,
					utils.OptsResourcesUsageID:     "other1",
					utils.OptsResourcesUnits:       1,
					utils.MetaOriginID:             "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1002",
				},
			}, &rply); err != nil {
			t.Fatal(err)
		}
		if msg := rply.ResourceAllocation[utils.MetaPrimary]; msg != "Allocated1002" {
			t.Errorf("unexpected allocation message: %q", msg)
		}

		rply = V1ProcessEventReply{}
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "profilesAreIndependent-other2",
				APIOpts: map[string]any{
					utils.MetaResourcesAllocateCfg: true,
					utils.OptsResourcesUsageID:     "other2",
					utils.OptsResourcesUnits:       1,
					utils.MetaOriginID:             "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1002",
				},
			}, &rply); err == nil {
			t.Error("expected an error when allocating over the limit of RES_1002")
		}
	})

	t.Run("noMatchingProfile", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "noMatchingProfile",
				APIOpts: map[string]any{
					utils.MetaResourcesAllocateCfg: true,
					utils.OptsResourcesUsageID:     "nomatch",
					utils.OptsResourcesUnits:       1,
					utils.MetaOriginID:             "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "9999",
				},
			}, &rply); err == nil {
			t.Fatal("expected an error when no resource profile matches")
		}
		if msg := rply.ResourceAllocation[utils.MetaPrimary]; msg != "" {
			t.Errorf("expected empty allocation message, got %q", msg)
		}

		var rs utils.Resource
		if err := client.Call(context.Background(), utils.ResourceSv1GetResource,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "RES_1001"},
			}, &rs); err != nil {
			t.Fatal(err)
		}
		if usage := rs.TotalUsage(); usage != 2 {
			t.Errorf("RES_1001 usage = %v, want 2", usage)
		}
		rs = utils.Resource{}
		if err := client.Call(context.Background(), utils.ResourceSv1GetResource,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "RES_1002"},
			}, &rs); err != nil {
			t.Fatal(err)
		}
		if usage := rs.TotalUsage(); usage != 1 {
			t.Errorf("RES_1002 usage = %v, want 1", usage)
		}
	})

	t.Run("cleanup", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "cleanupReleaseAlloc2",
				APIOpts: map[string]any{
					utils.MetaResourcesReleaseCfg: true,
					utils.OptsResourcesUsageID:    "alloc2",
					utils.OptsResourcesUnits:      1,
					utils.MetaOriginID:            "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
				},
			}, &rply); err != nil {
			t.Fatal(err)
		}

		rply = V1ProcessEventReply{}
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "cleanupReleaseAlloc3",
				APIOpts: map[string]any{
					utils.MetaResourcesReleaseCfg: true,
					utils.OptsResourcesUsageID:    "alloc3",
					utils.OptsResourcesUnits:      1,
					utils.MetaOriginID:            "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
				},
			}, &rply); err != nil {
			t.Fatal(err)
		}

		rply = V1ProcessEventReply{}
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "cleanupReleaseOther1",
				APIOpts: map[string]any{
					utils.MetaResourcesReleaseCfg: true,
					utils.OptsResourcesUsageID:    "other1",
					utils.OptsResourcesUnits:      1,
					utils.MetaOriginID:            "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1002",
				},
			}, &rply); err != nil {
			t.Fatal(err)
		}

		var rs utils.Resource
		if err := client.Call(context.Background(), utils.ResourceSv1GetResource,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "RES_1001"},
			}, &rs); err != nil {
			t.Fatal(err)
		}
		if usage := rs.TotalUsage(); usage != 0 {
			t.Errorf("RES_1001 usage after cleanup = %v, want 0", usage)
		}
		rs = utils.Resource{}
		if err := client.Call(context.Background(), utils.ResourceSv1GetResource,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "RES_1002"},
			}, &rs); err != nil {
			t.Fatal(err)
		}
		if usage := rs.TotalUsage(); usage != 0 {
			t.Errorf("RES_1002 usage after cleanup = %v, want 0", usage)
		}
	})
}

func TestSessionSv1ProcessEventNilEvent(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaInternal:
	case utils.MetaRedis, utils.MetaMySQL, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	ng := engine.TestEngine{
		ConfigJSON: `{
"sessions": {
    "enabled": true
}
}`,
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}
	client, _ := ng.Run(t)

	nilEventErr := "MANDATORY_IE_MISSING: [Event]"

	var rply V1ProcessEventReply
	err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
		&utils.CGREvent{
			Tenant: "cgrates.org",
			ID:     "nilEvent",
			Event:  nil,
			APIOpts: map[string]any{
				utils.MetaOriginID: "nilEventOrigin",
			},
		}, &rply)
	if err != nil && err.Error() == nilEventErr {
		t.Errorf("nil Event must not be rejected with <%s>", nilEventErr)
	} else if err != nil {
		t.Errorf("nil Event with APIOpts: unexpected error: %v", err)
	}

	var rply2 V1ProcessEventReply
	err = client.Call(context.Background(), utils.SessionSv1ProcessEvent,
		&utils.CGREvent{
			Tenant:  "cgrates.org",
			ID:      "nilEventNilOpts",
			Event:   nil,
			APIOpts: nil,
		}, &rply2)
	expErr := "MANDATORY_IE_MISSING: [*originID]"
	if err != nil && err.Error() == nilEventErr {
		t.Errorf("nil Event and nil APIOpts must not be rejected with <%s>", nilEventErr)
	} else if err == nil || err.Error() != expErr {
		t.Errorf("nil Event and nil APIOpts: expected <%s>, received <%v>", expErr, err)
	}
}

func TestSessionSv1ProcessEventTTLTemplate(t *testing.T) {
	exports := make(chan map[string]any, 10)
	exportServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var event map[string]any
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			t.Errorf("decoding export body: %v", err)
			return
		}
		exports <- event
	}))
	defer exportServer.Close()

	ng := engine.TestEngine{
		ConfigJSON: fmt.Sprintf(`{
"sessions": {
	"enabled": true,
	"conns": {
		"*rates": [{"connIDs": ["*localhost"]}],
		"*ees": [{"connIDs": ["*localhost"]}]
	},
	"ttlRequestFields": [
		{"tag": "Account", "path": "*cgreq.Account", "type": "*variable", "value": "~*sRuns.*primary.Event.Account"},
		{"tag": "Category", "path": "*cgreq.Category", "type": "*variable", "value": "~*sRuns.*primary.Event.Category"},
		{"tag": "OriginID", "path": "*opts.*originID", "type": "*variable", "value": "~*sRuns.*primary.Opts.*originID"},
		{"tag": "Usage", "path": "*opts.*usage", "type": "*variable", "value": "~*sRuns.*primary.Opts.*usage"},
		{"tag": "Session", "path": "*opts.*session", "type": "*constant", "value": "true"},
		{"tag": "Rates", "path": "*opts.*rates", "type": "*constant", "value": "true"},
		{"tag": "EEs", "path": "*opts.*ees", "type": "*constant", "value": "true"},
		{"tag": "Terminate", "path": "*opts.*terminate", "type": "*constant", "value": "true"}
	]
},
"rates": {
	"enabled": true
},
"ees": {
	"enabled": true,
	"exporters": [
		{
			"id": "ttl_terminate",
			"type": "*httpJSONMap",
			"exportPath": "%s",
			"synchronous": true,
			"fields": [
				{"tag": "Account", "path": "*exp.Account", "type": "*variable", "value": "~*req.Account"},
				{"tag": "Category", "path": "*exp.Category", "type": "*variable", "value": "~*req.Category"},
				{"tag": "Usage", "path": "*exp.Usage", "type": "*variable", "value": "~*opts.*usage{*duration}"},
				{"tag": "OriginID", "path": "*exp.OriginID", "type": "*variable", "value": "~*opts.*originID"},
				{"tag": "RatesCost", "path": "*exp.RatesCost", "type": "*variable", "value": "~*opts.*ratesCost.Cost"}
			]
		}
	]
},
"admins": {
	"enabled": true
}
}`, exportServer.URL),
		TpFiles: map[string]string{
			utils.RatesCsv: `#Tenant,ID,FilterIDs,Weights,MinCost,MaxCost,MaxCostStrategy,RateID,RateFilterIDs,RateActivationStart,RateWeights,RateBlocker,RateIntervalStart,RateFixedFee,RateRecurrentFee,RateUnit,RateIncrement
cgrates.org,RP1,*string:~*req.Account:1001,;0,,,,RT_ALL,,"* * * * *",;0,false,0s,,0.01,1m,1m`,
		},
		DBCfg:    engine.InternalDBCfg,
		Encoding: *utils.Encoding,
	}
	client, _ := ng.Run(t)
	engine.WaitForServiceStart(t, client, utils.AdminS, time.Second)

	t.Run("SessionStart", func(t *testing.T) {
		var rply V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "TTLTemplateStart",
				APIOpts: map[string]any{
					utils.MetaSession:  true,
					utils.MetaOriginID: "sessionTerminateTTL",
					utils.OptsSesTTL:   "300ms",
					utils.MetaUsage:    "60s",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
					utils.Category:     "Customer",
				},
			}, &rply); err != nil {
			t.Fatalf("ProcessEvent(*session start) failed: %v", err)
		}
		var sessions []*ExternalSession
		if err := client.Call(context.Background(), utils.SessionSv1GetActiveSessions,
			new(utils.SessionFilter), &sessions); err != nil {
			t.Fatal(err)
		} else if len(sessions) != 1 {
			t.Fatalf("expected 1 active session, received: %s", utils.ToJSON(sessions))
		}
	})

	t.Run("SessionTTLExpired", func(t *testing.T) {
		exp := map[string]any{
			"Account":   "1001",
			"Category":  "Customer",
			"Usage":     "1m0s",
			"OriginID":  "sessionTerminateTTL",
			"RatesCost": "0.01",
		}
		select {
		case rcv := <-exports:
			if !reflect.DeepEqual(rcv, exp) {
				t.Errorf("expected export %s, received %s", utils.ToJSON(exp), utils.ToJSON(rcv))
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no export received for the ttl terminate")
		}
		var sessions []*ExternalSession
		if err := client.Call(context.Background(), utils.SessionSv1GetActiveSessions,
			new(utils.SessionFilter), &sessions); err == nil || err.Error() != utils.ErrNotFound.Error() {
			t.Fatalf("expected %v error got %v", utils.ErrNotFound, err)
		}
	})
}
