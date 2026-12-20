//go:build integration
// +build integration

// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package general_tests

import (
	"context"
	"testing"
	"time"

	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/sessions"
	"github.com/cgrates/cgrates/utils"
)

func TestSessionSv1ProcessEventResourcesUsageTTL(t *testing.T) {
	t.Skip("#2983: profile UsageTTL not applied correctly")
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

	var reply string

	if err := client.Call(context.Background(), utils.AdminSv1SetResourceProfile,
		&utils.ResourceProfileWithAPIOpts{
			ResourceProfile: &utils.ResourceProfile{
				Tenant:            "cgrates.org",
				ID:                "RES1",
				FilterIDs:         []string{"*string:~*req.Account:1001"},
				Weights:           utils.DynamicWeights{{Weight: 10}},
				UsageTTL:          2 * time.Minute,
				Limit:             3,
				AllocationMessage: "ResourceAllocationSuccess",
				Blocker:           false,
				Stored:            true,
			},
		}, &reply); err != nil {
		t.Fatalf("AdminSv1SetResourceProfile failed: %v", err)
	}

	t.Run("usageTTLFromProfile", func(t *testing.T) {
		const usageID = "usage1"
		var rply sessions.V1ProcessEventReply
		if err := client.Call(context.Background(), utils.SessionSv1ProcessEvent,
			&utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "allocateResources",
				APIOpts: map[string]any{
					utils.MetaResourcesAllocateCfg: true,
					utils.OptsResourcesUsageID:     usageID,
					utils.OptsResourcesUnits:       1,
					utils.MetaOriginID:             "OriginID",
				},
				Event: map[string]any{
					utils.AccountField: "1001",
				},
			}, &rply); err != nil {
			t.Fatal(err)
		}
		if msg := rply.ResourceAllocation[utils.MetaPrimary]; msg != "ResourceAllocationSuccess" {
			t.Fatalf("unexpected allocation msg: %q", msg)
		}

		var resource utils.Resource
		if err := client.Call(context.Background(), utils.ResourceSv1GetResource,
			&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: "RES1"}},
			&resource); err != nil {
			t.Fatal(err)
		}
		usage, has := resource.Usages[usageID]
		if !has {
			t.Fatalf("usage %q not found in resource: %+v", usageID, resource.Usages)
		}
		expected := time.Now().Add(2 * time.Minute)
		if diff := usage.ExpiryTime.Sub(expected); diff < -30*time.Second || diff > 30*time.Second {
			t.Errorf("expected ExpiryTime  %v, received: %v", expected, usage.ExpiryTime)
		}
	})
}
