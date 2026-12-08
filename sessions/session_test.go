// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package sessions

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

func TestSessionIDMetaOriginID(t *testing.T) {
	//empty check
	sessionID := new(SessionID)
	rcv := sessionID.OptsOriginID()
	eOut := "da39a3ee5e6b4b0d3255bfef95601890afd80709"
	if !reflect.DeepEqual(eOut, rcv) {
		t.Errorf("Expecting: %s, received: %s", utils.ToJSON(eOut), utils.ToJSON(rcv))
	}
	//normal check
	sessionID.OriginHost = "testhost"
	sessionID.OriginID = "testid"
	rcv = sessionID.OptsOriginID()
	eOut = "2aaff7e3e832de08b0604a79a18ccc6bba823360"
	if !reflect.DeepEqual(eOut, rcv) {
		t.Errorf("Expecting: %s, received: %s", utils.ToJSON(eOut), utils.ToJSON(rcv))
	}
}

func TestSessionClone(t *testing.T) {
	//empty check
	sess := &session{Session: new(utils.Session)}
	rcv := sess.Clone()
	eOut := new(utils.Session)
	if !reflect.DeepEqual(eOut, rcv) {
		t.Errorf("Expecting: %s, received: %s", utils.ToJSON(eOut), utils.ToJSON(rcv))
	}
	//normal check
	tTime := time.Now()
	sess = &session{
		Session: &utils.Session{
			ID:           "session1",
			ClientConnID: "ClientConnID",
			OriginCGREvent: &utils.CGREvent{
				Event: map[string]any{"origin": "event"},
			},
			Passive:     true,
			TTLDeadline: tTime.Add(time.Minute),
			SRuns: map[string]*utils.SRun{
				"run1": {
					ID: "1001",
					CGREvent: &utils.CGREvent{
						Event: map[string]any{"tor": "voice"},
					},
					UsageAdjustment: utils.NewDecimal(1, 0),
					InterimUsage:    utils.NewDecimal(2, 0),
					TotalUsage:      utils.NewDecimal(3, 0),
					NextAutoCharge:  &tTime,
				},
			},
		},
	}

	eOut = &utils.Session{
		ID:           "session1",
		ClientConnID: "ClientConnID",
		Passive:      true,
		TTLDeadline:  sess.TTLDeadline,
		OriginCGREvent: &utils.CGREvent{
			Event:   map[string]any{"origin": "event"},
			APIOpts: map[string]any{},
		},
		SRuns: map[string]*utils.SRun{
			"run1": {
				ID: "1001",
				CGREvent: &utils.CGREvent{
					Event:   map[string]any{"tor": "voice"},
					APIOpts: map[string]any{},
				},
				UsageAdjustment: utils.NewDecimal(1, 0),
				InterimUsage:    utils.NewDecimal(2, 0),
				TotalUsage:      utils.NewDecimal(3, 0),
				NextAutoCharge:  &tTime,
			},
		},
	}
	rcv = sess.Clone()
	if !reflect.DeepEqual(utils.ToJSON(eOut), utils.ToJSON(rcv)) {
		t.Errorf("Expecting: %s, received: %s", utils.ToJSON(eOut), utils.ToJSON(rcv))
	}
	//check clone
	rcv.SRuns["run1"].TotalUsage = utils.NewDecimal(10, 0)
	if sess.SRuns["run1"].TotalUsage == utils.NewDecimal(10, 0) {
		t.Errorf("Expecting: %s, received: %s", 3*time.Nanosecond, sess.SRuns["run1"].TotalUsage)
	}
	tTimeNow := time.Now()
	*rcv.SRuns["run1"].NextAutoCharge = tTimeNow
	if (*sess.SRuns["run1"].NextAutoCharge).Equal(tTimeNow) {
		t.Errorf("Expecting: %s, received: %s", time.Date(2020, time.April, 18, 23, 0, 0, 0, time.UTC), tTimeNow)
	}
}

func TestSessionStoreInterval(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	cfg.SessionSCfg().StoreInterval = 10 * time.Millisecond
	db, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	conns := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: db}, cfg.DbCfg())
	dm := engine.NewDataManager(conns, cfg, nil, engine.NewLocker(cfg))
	sS := NewSessionS(cfg, dm, nil, nil, nil)
	var pendingID string
	synctest.Test(t, func(t *testing.T) {
		process := func(originID string, terminate bool) string {
			t.Helper()
			ev := &utils.CGREvent{
				Event: map[string]any{},
				APIOpts: map[string]any{
					utils.MetaSession:   true,
					utils.MetaOriginID:  originID,
					utils.MetaTerminate: terminate,
				},
			}
			if err := sS.BiRPCv1ProcessEvent(t.Context(), ev, new(V1ProcessEventReply)); err != nil {
				t.Fatal(err)
			}
			return ev.APIOpts[utils.MetaCGRid].(string)
		}
		checkStored := func(want int) {
			t.Helper()
			saved, err := db.GetSessionsDrv(t.Context())
			if err != nil || len(saved) != want {
				t.Fatalf("stored %d sessions, want %d: %v", len(saved), want, err)
			}
		}
		stop := make(chan struct{})
		defer close(stop)
		go sS.ListenAndServe(stop)
		synctest.Wait()
		process("ended", false)
		checkStored(0)
		time.Sleep(cfg.SessionSCfg().StoreInterval)
		synctest.Wait()
		checkStored(1)
		process("ended", true)
		checkStored(1)
		pendingID = process("pending", false)
	})
	if err := sS.Shutdown(); err != nil {
		t.Fatal(err)
	}
	saved, err := db.GetSessionsDrv(t.Context())
	if err != nil || len(saved) != 1 || saved[0].ID != pendingID || !sS.isSessionRegistered(pendingID, false) {
		t.Fatalf("shutdown should save the open session and remove the stopped one: %s, %v", utils.ToJSON(saved), err)
	}
}

func TestRestoreSessionTTL(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	cfg.SessionSCfg().StoreInterval = -1
	db, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	conns := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: db}, cfg.DbCfg())
	locker := engine.NewLocker(cfg)
	dm := engine.NewDataManager(conns, cfg, nil, locker)
	cache := engine.NewCacheS(cfg, dm, nil, nil, locker)
	sS := NewSessionS(cfg, dm, cache, nil, nil)
	synctest.Test(t, func(t *testing.T) {
		defer func() { _ = sS.Shutdown() }()
		deadline := time.Now().Add(time.Second)
		for id, expires := range map[string]time.Time{
			"expired": deadline.Add(-2 * time.Second),
			"active":  deadline,
			"passive": deadline,
		} {
			if err := db.SetSessionDrv(t.Context(), &utils.Session{
				ID:      id,
				Passive: id == "passive",
				OriginCGREvent: &utils.CGREvent{
					APIOpts: map[string]any{utils.MetaOriginID: id},
				},
				TTLDeadline: expires,
			}); err != nil {
				t.Fatal(err)
			}
		}
		if err := sS.RestoreSessions(t.Context()); err != nil {
			t.Fatal(err)
		}
		checkClosed := func(id string) {
			t.Helper()
			// Advance fake time so a timer due now can fire.
			time.Sleep(time.Nanosecond)
			synctest.Wait()
			if _, closed := cache.Get(utils.CacheClosedSessions, id); !closed || sS.isSessionRegistered(id, false) {
				t.Fatalf("session %q was not closed at TTL expiry", id)
			}
		}
		checkClosed("expired")
		time.Sleep(time.Until(deadline) - time.Nanosecond)
		if !sS.isSessionRegistered("active", false) {
			t.Fatal("active session expired before the saved deadline")
		}
		checkClosed("active")
		saved, err := db.GetSessionsDrv(t.Context())
		if err != nil || len(saved) != 1 || saved[0].ID != "passive" || !sS.isSessionRegistered("passive", true) {
			t.Fatalf("only the passive session should remain: %s, %v", utils.ToJSON(saved), err)
		}
		if err := sS.BiRPCv1ActivateSessions(t.Context(), &utils.SessionIDsWithAPIOpts{IDs: []string{"passive"}}, new(string)); err != nil {
			t.Fatal(err)
		}
		checkClosed("passive")
	})
}

func TestRestoredAutoChargeStop(t *testing.T) {
	// check Stop after restore with and without a new AutoCharge update
	cfg := config.NewDefaultCGRConfig()
	cfg.SessionSCfg().StoreInterval = time.Hour
	db, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	conns := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: db}, cfg.DbCfg())
	locker := engine.NewLocker(cfg)
	dm := engine.NewDataManager(conns, cfg, nil, locker)
	cache := engine.NewCacheS(cfg, dm, nil, nil, locker)
	cm := engine.NewConnManager(cfg)
	cm.SetCache(cache)
	sS := NewSessionS(cfg, dm, cache, nil, cm)
	wantDebitCalls := 3 // two starts and one AutoCharge update
	debitCalls := 0
	addInternalConn(sS, cfg, utils.MetaAccounts, utils.AccountSv1, &testMockClients{
		calls: map[string]func(context.Context, string, any, any) error{
			utils.AccountSv1DebitAbstracts: func(_ context.Context, _ string, args, reply any) error {
				debitCalls++
				// let the AutoCharge loop exit if it runs another debit after Stop
				if debitCalls > wantDebitCalls {
					return utils.ErrServerError
				}
				charges := utils.NewEventCharges()
				charges.Abstracts = args.(*utils.CGREvent).APIOpts[utils.MetaUsage].(*utils.Decimal)
				*reply.(*utils.EventCharges) = *charges
				return nil
			},
		},
	})

	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		for _, originID := range []string{"stop", "update"} {
			startEv := &utils.CGREvent{
				Event: map[string]any{},
				APIOpts: map[string]any{
					utils.MetaSession:               true,
					utils.MetaOriginID:              originID,
					utils.MetaAutoChargeIntervalCfg: time.Hour,
				},
			}
			if err := sS.BiRPCv1ProcessEvent(ctx, startEv, new(V1ProcessEventReply)); err != nil {
				t.Fatalf("start AutoCharge for %q: %v", originID, err)
			}
			synctest.Wait()
		}
		if err := sS.Shutdown(); err != nil {
			t.Fatalf("save sessions before restore: %v", err)
		}
		// Shutdown saves the sessions but leaves their AutoCharge loops running
		for _, s := range sS.getSessions("", false) {
			sS.DisableAutoChargeSRun(s.runStates[utils.MetaPrimary])
		}

		sS = NewSessionS(cfg, dm, cache, nil, cm)
		if err := sS.RestoreSessions(ctx); err != nil {
			t.Fatal(err)
		}
		restored := sS.getSessions("", false)
		if len(restored) != 2 {
			t.Fatalf("restored %d sessions, want 2", len(restored))
		}
		for _, s := range restored {
			if run := s.SRuns[utils.MetaPrimary]; run == nil || run.AutoChargeInterval == nil {
				t.Fatalf("restored session %q has no AutoCharge interval", s.ID)
			}
		}
		stopEv := &utils.CGREvent{
			Event: map[string]any{},
			APIOpts: map[string]any{
				utils.MetaSession:   true,
				utils.MetaOriginID:  "stop",
				utils.MetaTerminate: true,
			},
		}
		if err := sS.BiRPCv1ProcessEvent(ctx, stopEv, new(V1ProcessEventReply)); err != nil {
			t.Fatalf("stop restored session: %v", err)
		}

		updateEv := &utils.CGREvent{
			Event: map[string]any{},
			APIOpts: map[string]any{
				utils.MetaSession:               true,
				utils.MetaOriginID:              "update",
				utils.MetaAutoChargeIntervalCfg: 30 * time.Minute,
			},
		}
		if err := sS.BiRPCv1ProcessEvent(ctx, updateEv, new(V1ProcessEventReply)); err != nil {
			t.Fatalf("start AutoCharge on restored session: %v", err)
		}
		synctest.Wait()
		if debitCalls != wantDebitCalls {
			t.Fatalf("got %d debit requests after the update, want %d", debitCalls, wantDebitCalls)
		}
		stopEv = &utils.CGREvent{
			Event: map[string]any{},
			APIOpts: map[string]any{
				utils.MetaSession:   true,
				utils.MetaOriginID:  "update",
				utils.MetaTerminate: true,
			},
		}
		if err := sS.BiRPCv1ProcessEvent(ctx, stopEv, new(V1ProcessEventReply)); err != nil {
			t.Fatalf("stop restored session after AutoCharge update: %v", err)
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		if debitCalls != wantDebitCalls {
			t.Fatalf("got %d debit requests after Stop, want %d", debitCalls, wantDebitCalls)
		}
		if active := sS.getSessions("", false); len(active) != 0 {
			t.Fatalf("%d sessions still active after Stop", len(active))
		}
	})
}

func TestSessionstopSTerminator(t *testing.T) {
	//empty check
	sess := new(session)
	sess.stopSTerminator()
	if sess.sTerminator != nil {
		t.Errorf("Expecting: nil, received: %s", utils.ToJSON(sess.sTerminator))
	}
	//normal check
	sess = &session{
		sTerminator: &sTerminator{endChan: make(chan struct{})},
	}
	sess.stopSTerminator()
	if sess.sTerminator.endChan != nil {
		t.Errorf("Expecting: nil, received: %s", utils.ToJSON(sess.sTerminator.endChan))
	}
}

func TestUnindexSession(t *testing.T) {
	sessionService := &SessionS{
		aSIMux: sync.RWMutex{},
		aSessionsIdx: map[string]map[string]map[string]utils.StringSet{
			"idx1": {
				"opt1": {"origin1": {}, "origin2": {}},
			},
		},
		aSessionsRIdx: map[string][]*riFieldNameVal{
			"origin1": {
				&riFieldNameVal{"idx1", "opt1"},
			},
		},
	}

	t.Run("unindex existing session", func(t *testing.T) {
		result := sessionService.unindexSession("origin1", false)
		if result != true {
			t.Errorf("Expected unindex to succeed but it failed, got: %v", result)
		}

		if _, found := sessionService.aSessionsIdx["idx1"]["opt1"]["origin1"]; found {
			t.Errorf("Expected session to be removed from aSessionsIdx, but it wasn't")
		}

		if _, found := sessionService.aSessionsRIdx["origin1"]; found {
			t.Errorf("Expected session to be removed from aSessionsRIdx, but it wasn't")
		}
	})

	t.Run("unindex nonexistent session", func(t *testing.T) {
		result := sessionService.unindexSession("origin_nonexistent", false)
		if result != false {
			t.Errorf("Expected unindex to fail, but it succeeded, got: %v", result)
		}
	})

	sessionService.pSIMux = sync.RWMutex{}
	sessionService.pSessionsIdx = map[string]map[string]map[string]utils.StringSet{
		"idx2": {
			"opt2": {"origin3": {}},
		},
	}
	sessionService.pSessionsRIdx = map[string][]*riFieldNameVal{
		"origin3": {
			&riFieldNameVal{"idx2", "opt2"},
		},
	}

	t.Run("unindex with pSessions", func(t *testing.T) {
		result := sessionService.unindexSession("origin3", true)
		if result != true {
			t.Errorf("Expected unindex to succeed but it failed, got: %v", result)
		}

		if _, found := sessionService.pSessionsIdx["idx2"]["opt2"]["origin3"]; found {
			t.Errorf("Expected session to be removed from pSessionsIdx, but it wasn't")
		}

		if _, found := sessionService.pSessionsRIdx["origin3"]; found {
			t.Errorf("Expected session to be removed from pSessionsRIdx, but it wasn't")
		}
	})
}

func TestGetSessionIDsMatchingIndexes(t *testing.T) {
	sessionService := &SessionS{

		aSIMux: sync.RWMutex{},
		aSessionsIdx: map[string]map[string]map[string]utils.StringSet{
			"idx1": {
				"opt1": {
					"origin1": {"run1": {}, "run2": {}},
					"origin2": {"run1": {}},
				},
				"opt2": {
					"origin3": {"run3": {}},
				},
			},
		},
		pSIMux: sync.RWMutex{},
		pSessionsIdx: map[string]map[string]map[string]utils.StringSet{
			"idx2": {
				"opt3": {
					"origin4": {"run4": {}},
				},
			},
		},
	}

	t.Run("active sessions matching", func(t *testing.T) {
		fltrs := map[string][]string{
			"idx1": {"opt1"},
		}

		originIDs, matchingSessions := sessionService.getSessionIDsMatchingIndexes(fltrs, false)

		expectedOriginIDs := []string{"origin1", "origin2"}
		if len(originIDs) != len(expectedOriginIDs) {
			t.Errorf("Expected originIDs length %d but got %d", len(expectedOriginIDs), len(originIDs))
		}

		if len(matchingSessions["origin1"]) != 2 {
			t.Errorf("Expected 2 runIDs for origin1 but got %d", len(matchingSessions["origin1"]))
		}

		if len(matchingSessions["origin2"]) != 1 {
			t.Errorf("Expected 1 runID for origin2 but got %d", len(matchingSessions["origin2"]))
		}
	})

	t.Run("passive sessions matching", func(t *testing.T) {
		fltrs := map[string][]string{
			"idx2": {"opt3"},
		}

		originIDs, matchingSessions := sessionService.getSessionIDsMatchingIndexes(fltrs, true)

		expectedOriginIDs := []string{"origin4"}
		if len(originIDs) != len(expectedOriginIDs) {
			t.Errorf("Expected originIDs length %d but got %d", len(expectedOriginIDs), len(originIDs))
		}

		if len(matchingSessions["origin4"]) != 1 {
			t.Errorf("Expected 1 runID for origin4 but got %d", len(matchingSessions["origin4"]))
		}
	})

	t.Run("no matching sessions", func(t *testing.T) {
		fltrs := map[string][]string{
			"idx1": {"origin1001"},
		}

		originIDs, matchingSessions := sessionService.getSessionIDsMatchingIndexes(fltrs, false)

		if len(originIDs) != 0 {
			t.Errorf("Expected no matching originIDs but got %d", len(originIDs))
		}
		if len(matchingSessions) != 0 {
			t.Errorf("Expected no matching sessions but got %d", len(matchingSessions))
		}
	})

	t.Run("multiple filters partial match", func(t *testing.T) {
		fltrs := map[string][]string{
			"idx1": {"opt1", "opt2"},
		}

		originIDs, matchingSessions := sessionService.getSessionIDsMatchingIndexes(fltrs, false)

		expectedOriginIDs := []string{"origin1", "origin2", "origin3"}
		if len(originIDs) != len(expectedOriginIDs) {
			t.Errorf("Expected originIDs length %d but got %d", len(expectedOriginIDs), len(originIDs))
		}

		if len(matchingSessions["origin1"]) != 2 {
			t.Errorf("Expected 2 runIDs for origin1 but got %d", len(matchingSessions["origin1"]))
		}

		if len(matchingSessions["origin3"]) != 1 {
			t.Errorf("Expected 1 runID for origin3 but got %d", len(matchingSessions["origin3"]))
		}
	})
}

func TestSRunClone(t *testing.T) {
	origSRun := &utils.SRun{
		ID: "run1",
		CGREvent: &utils.CGREvent{
			Tenant:  "cgrates.org",
			ID:      "event1",
			Event:   map[string]any{"id": "1"},
			APIOpts: map[string]any{"runID": "run1"},
		},
	}

	clonedSRun := origSRun.Clone()

	if clonedSRun == nil {
		t.Fatal("Clone() returned nil")
	}

	if clonedSRun.ID != origSRun.ID {
		t.Error("ID does not match")
	}

	if clonedSRun.CGREvent == nil {
		t.Error("CGREvent is nil in cloned SRun")
	} else {
		if clonedSRun.CGREvent.Tenant != origSRun.CGREvent.Tenant {
			t.Error("CGREvent.Tenant does not match")
		}
		if clonedSRun.CGREvent.ID != origSRun.CGREvent.ID {
			t.Error("CGREvent.ID does not match")
		}
	}
}

func TestUpdateSRuns(t *testing.T) {
	sess := &session{
		Session: &utils.Session{SRuns: map[string]*utils.SRun{
			"run1": {CGREvent: &utils.CGREvent{Event: map[string]any{"ID": "3"}}},
		},
		},
	}
	updateEvent := engine.MapEvent{"ID": "2", "UID": "101010"}
	alterableFields := utils.NewStringSet([]string{"ID"})
	sess.updateSRuns(updateEvent, alterableFields)
	for _, sr := range sess.SRuns {
		if sr.CGREvent.Event["ID"] != "2" {
			t.Errorf("expected ID to be updated to '2', got %v", sr.CGREvent.Event["ID"])
		}
		if _, exists := sr.CGREvent.Event["UID"]; exists {
			t.Errorf("UID should not exist in event")
		}
	}
}

func TestCloneSession(t *testing.T) {
	sess := &session{
		Session: &utils.Session{ID: "session1",
			OriginCGREvent: &utils.CGREvent{Event: map[string]any{"origin": "event"}},
			ClientConnID:   "conn1",
			SRuns: map[string]*utils.SRun{
				"run1": {
					ID: "run1",
					CGREvent: &utils.CGREvent{
						Event: map[string]any{"tor": "voice"},
					},
					AutoChargeInterval: utils.DurationPointer(5),
				},
			},
		},
	}

	clonedSession := sess.Clone()

	if clonedSession.ClientConnID != "conn1" {
		t.Errorf("Expected ClientConnID to be 'conn1', got %s", clonedSession.ClientConnID)
	}

	if clonedSession.SRuns["run1"].AutoChargeInterval.String() != "5ns" {
		t.Errorf("Expected AutoChargeInterval to be 5ns, got %#v", clonedSession.SRuns["run1"].AutoChargeInterval)
	}

	if clonedSession.OriginCGREvent.Event["origin"] != "event" {
		t.Errorf("Expected OriginCGREvent to have origin=event, got %s", clonedSession.OriginCGREvent.Event["origin"])
	}
	if len(clonedSession.SRuns) != 1 || clonedSession.SRuns["run1"].ID != "run1" {
		t.Errorf("Expected cloned session to have 1 SRuns with ID 'run1', got %v", clonedSession.SRuns)
	}
}

func TestAsasCGREventsMap(t *testing.T) {
	sess := &session{
		Session: &utils.Session{SRuns: map[string]*utils.SRun{
			"run1": {CGREvent: &utils.CGREvent{Event: map[string]any{"SRUN": "ID1001"}}},
			"run2": {CGREvent: &utils.CGREvent{Event: map[string]any{"SRUN": "ID1002"}}},
		},
		},
	}

	cgrEvs := sess.asCGREventsMap()

	if len(cgrEvs) != 2 {
		t.Errorf("Expected 2 CGREvents, got %d", len(cgrEvs))
	}

	if cgrEvs["run1"].Event["SRUN"] != "ID1001" {
		t.Errorf("Expected first CGREvent to have SRUN=ID1001, got %s", cgrEvs["run1"].Event["SRUN"])
	}

	if cgrEvs["run2"].Event["SRUN"] != "ID1002" {
		t.Errorf("Expected second CGREvent to have SRUN=ID1002, got %s", cgrEvs["run2"].Event["SRUN"])
	}
}

func TestSessionAsExternalSession(t *testing.T) {
	sess := &session{
		Session: &utils.Session{ID: "sess1",
			SRuns: map[string]*utils.SRun{
				"run1": {
					ID:       "run1",
					CGREvent: &utils.CGREvent{Tenant: "cgrates1.org", ID: "event1"},
				},
				"run2": {
					ID:       "run2",
					CGREvent: &utils.CGREvent{Tenant: "cgrates2.org", ID: "event2"},
				},
				"run3": {
					ID:       "run3",
					CGREvent: &utils.CGREvent{Tenant: "cgrates3.org", ID: "event3"},
				},
			},
		},
	}

	tests := []struct {
		name           string
		sRunIdx        string
		nodeID         string
		expectedRunID  string
		expectedTenant string
	}{
		{
			name:           "First run with debit",
			sRunIdx:        "run1",
			nodeID:         "nodeA",
			expectedRunID:  "run1",
			expectedTenant: "cgrates1.org",
		},
		{
			name:           "Second run with debit",
			sRunIdx:        "run2",
			nodeID:         "nodeB",
			expectedRunID:  "run2",
			expectedTenant: "cgrates2.org",
		},
		{
			name:           "Third run without debit",
			sRunIdx:        "run3",
			nodeID:         "nodeC",
			expectedRunID:  "run3",
			expectedTenant: "cgrates3.org",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			aS := sess.AsExternalSession(tt.sRunIdx, tt.nodeID)

			if aS.ID != sess.ID {
				t.Errorf("Expected ID %s, got %s", sess.ID, aS.ID)
			}
			if aS.RunID != tt.expectedRunID {
				t.Errorf("Expected RunID %s, got %s", tt.expectedRunID, aS.RunID)
			}
			if aS.CGREvent.Tenant != tt.expectedTenant {
				t.Errorf("Expected Tenant %s, got %s", tt.expectedTenant, aS.CGREvent.Tenant)
			}
			if aS.NodeID != tt.nodeID {
				t.Errorf("Expected NodeID %s, got %s", tt.nodeID, aS.NodeID)
			}
		})
	}
}

func TestSessionUpdateSRuns(t *testing.T) {
	sr1 := &utils.SRun{
		ID: "run1",
		CGREvent: &utils.CGREvent{
			Event: map[string]any{
				"Destination": "1001",
				"Subject":     "1002",
			},
		},
	}
	sr2 := &utils.SRun{
		ID: "run2",
		CGREvent: &utils.CGREvent{
			Event: map[string]any{
				"Destination": "1001",
				"Subject":     "2001",
			},
		},
	}

	sess := &session{
		Session: &utils.Session{ID: "sess1",
			SRuns: map[string]*utils.SRun{
				"run1": sr1,
				"run2": sr2,
			},
		},
	}

	updEv := engine.MapEvent{
		"Destination": "3001",
		"Subject":     "4001",
	}
	alterableFields := utils.StringSet{"Destination": {}}

	sess.updateSRuns(updEv, alterableFields)

	for i, sr := range sess.SRuns {
		if sr.CGREvent.Event["Destination"] != "3001" {
			t.Errorf("SRun[%v]: Expected Destination '3001', got %v", i, sr.CGREvent.Event["Destination"])
		}
		expectedSubject := "1002"
		if i == "run2" {
			expectedSubject = "2001"
		}
		if sr.CGREvent.Event["Subject"] != expectedSubject {
			t.Errorf("SRun[%v]: Expected Subject '%s', got %v", i, expectedSubject, sr.CGREvent.Event["Subject"])
		}
	}

	session2 := &session{
		Session: &utils.Session{SRuns: map[string]*utils.SRun{
			"run1": sr1,
		},
		},
	}
	session2.updateSRuns(updEv, utils.StringSet{})
	if session2.SRuns["run1"].CGREvent.Event["Destination"] != "3001" {
		t.Errorf("Expected Destination to remain '3001' when alterableFields is empty, got %v", session2.SRuns["run1"].CGREvent.Event["Destination"])
	}
}

func TestSessionAsExternalSessions(t *testing.T) {
	t.Run("no sRuns", func(t *testing.T) {
		sess := &session{Session: &utils.Session{ID: "session1"}}
		exp := []*ExternalSession{}
		rcv := sess.AsExternalSessions("UTC", "node1")
		if !reflect.DeepEqual(rcv, exp) {
			t.Errorf("Expected %v external sessions, got: %v", exp, rcv)
		}
	})
	t.Run("multiple sRuns", func(t *testing.T) {
		sess := &session{
			Session: &utils.Session{ID: "sessionID",
				SRuns: map[string]*utils.SRun{
					"run1": {
						ID:              "run1",
						CGREvent:        &utils.CGREvent{Tenant: "cgrates.org", ID: "event1"},
						UsageAdjustment: utils.NewDecimal(5, 0),
						InterimUsage:    utils.NewDecimal(30, 0),
						TotalUsage:      utils.NewDecimal(60, 0),
					},
					"run2": {
						ID:              "run2",
						CGREvent:        &utils.CGREvent{Tenant: "cgrates.org", ID: "event2"},
						UsageAdjustment: utils.NewDecimal(5, 0),
						InterimUsage:    utils.NewDecimal(20, 0),
						TotalUsage:      utils.NewDecimal(25, 0),
					},
				},
			},
		}
		exp := []*ExternalSession{
			{
				ID:    "sessionID",
				RunID: "run1",
				CGREvent: &utils.CGREvent{
					Tenant:  "cgrates.org",
					ID:      "event1",
					Event:   map[string]any{},
					APIOpts: map[string]any{},
				},
				NodeID:          "node1",
				UsageAdjustment: utils.Int64Pointer(5),
				InterimUsage:    utils.Int64Pointer(30),
				TotalUsage:      utils.Int64Pointer(60),
			},
			{
				ID:    "sessionID",
				RunID: "run2",
				CGREvent: &utils.CGREvent{
					Tenant:  "cgrates.org",
					ID:      "event2",
					Event:   map[string]any{},
					APIOpts: map[string]any{},
				},
				NodeID:          "node1",
				UsageAdjustment: utils.Int64Pointer(5),
				InterimUsage:    utils.Int64Pointer(20),
				TotalUsage:      utils.Int64Pointer(25),
			},
		}
		rcv := sess.AsExternalSessions("UTC", "node1")
		if len(rcv) != 2 {
			t.Errorf("Expected 2 external sessions, got %d", len(rcv))
		}
		slices.SortFunc(rcv, func(a, b *ExternalSession) int {
			return strings.Compare(a.RunID, b.RunID)
		})
		if !reflect.DeepEqual(exp, rcv) {
			t.Errorf("Expected %v, recieved %v", utils.ToJSON(exp), utils.ToJSON(rcv))
		}
	})
	t.Run("sRuns only", func(t *testing.T) {
		sess := &session{
			Session: &utils.Session{ID: "sessionID",
				SRuns: map[string]*utils.SRun{
					"run1": {
						ID:              "runid",
						CGREvent:        &utils.CGREvent{Tenant: "cgrates.org", ID: "event3"},
						Charges:         utils.NewEventCharges(),
						UsageAdjustment: utils.NewDecimal(5, 0),
						InterimUsage:    utils.NewDecimal(30, 0),
						TotalUsage:      utils.NewDecimal(60, 0),

						AutoChargeInterval: utils.DurationPointer(10 * time.Second),
						NextAutoCharge:     utils.TimePointer(time.Date(2026, time.August, 2, 12, 0, 0, 0, time.UTC)),
					},
				},
			},
		}

		exp := []*ExternalSession{
			{
				ID:    "sessionID",
				RunID: "runid",
				CGREvent: &utils.CGREvent{
					Tenant:  "cgrates.org",
					ID:      "event3",
					Event:   map[string]any{},
					APIOpts: map[string]any{},
				},
				NodeID:          "node1",
				UsageAdjustment: utils.Int64Pointer(5),
				InterimUsage:    utils.Int64Pointer(30),
				TotalUsage:      utils.Int64Pointer(60),
				TotalCost:       0,
				Charges: &utils.EventCharges{
					Accounting:  map[string]*utils.AccountCharge{},
					UnitFactors: map[string]*utils.UnitFactor{},
					Rating:      map[string]*utils.RateSInterval{},
					Rates:       map[string]*utils.IntervalRate{},
					Accounts:    map[string]*utils.Account{},
				},
				AutoChargeInterval: 10 * time.Second,
			},
		}

		rcv := sess.AsExternalSessions("UTC", "node1")
		if len(rcv) != 1 {
			t.Errorf("Expected 1 external sessions, got %d", len(rcv))
		}
		if !reflect.DeepEqual(exp, rcv) {
			t.Errorf("Expected %v, recieved %v", utils.ToJSON(exp), utils.ToJSON(rcv))
		}
	})

	t.Run("sRuns only, empty parameters", func(t *testing.T) {
		sess := &session{
			Session: &utils.Session{ID: "sessionID",
				SRuns: map[string]*utils.SRun{
					"run1": {
						ID:              "runid",
						CGREvent:        &utils.CGREvent{Tenant: "cgrates.org", ID: "event3"},
						Charges:         utils.NewEventCharges(),
						UsageAdjustment: utils.NewDecimal(5, 0),
						InterimUsage:    utils.NewDecimal(30, 0),
						TotalUsage:      utils.NewDecimal(60, 0),

						AutoChargeInterval: utils.DurationPointer(10 * time.Second),
						NextAutoCharge:     utils.TimePointer(time.Date(2026, time.August, 2, 12, 0, 0, 0, time.UTC)),
					},
				},
			},
		}

		expect := []*ExternalSession{
			{
				ID:    "sessionID",
				RunID: "runid",
				CGREvent: &utils.CGREvent{
					Tenant:  "cgrates.org",
					ID:      "event3",
					Event:   map[string]any{},
					APIOpts: map[string]any{},
				},
				NodeID:          "",
				UsageAdjustment: utils.Int64Pointer(5),
				InterimUsage:    utils.Int64Pointer(30),
				TotalUsage:      utils.Int64Pointer(60),
				TotalCost:       0,
				Charges: &utils.EventCharges{
					Accounting:  map[string]*utils.AccountCharge{},
					UnitFactors: map[string]*utils.UnitFactor{},
					Rating:      map[string]*utils.RateSInterval{},
					Rates:       map[string]*utils.IntervalRate{},
					Accounts:    map[string]*utils.Account{},
				},
				AutoChargeInterval: 10 * time.Second,
			},
		}

		rcv := sess.AsExternalSessions(utils.EmptyString, utils.EmptyString)
		if len(rcv) != 1 {
			t.Errorf("Expected 1 external sessions, got %d", len(rcv))
		}
		if !reflect.DeepEqual(expect, rcv) {
			t.Errorf("Expected %v, \nrecieved %v", utils.ToJSON(expect), utils.ToJSON(rcv))
		}
		for _, s := range rcv {
			if s.NodeID != utils.EmptyString {
				t.Errorf("Expected NodeID to be empty, recieved: %v", s.NodeID)
			}
		}
	})
}

func TestAsCGREventsMap(t *testing.T) {
	sess := &session{
		Session: &utils.Session{SRuns: map[string]*utils.SRun{
			"run1": {
				CGREvent: &utils.CGREvent{
					Tenant: "cgrates.org",
					ID:     "event1",
				},
			},
			"run2": {
				CGREvent: &utils.CGREvent{
					Tenant: "cgrates.org",
					ID:     "event2",
				},
			},
		},
		},
	}

	want := map[string]*utils.CGREvent{
		"run1": {
			Tenant: "cgrates.org",
			ID:     "event1",
		},
		"run2": {
			Tenant: "cgrates.org",
			ID:     "event2",
		},
	}
	cgrEvs := sess.asCGREventsMap()

	if len(cgrEvs) != 2 {
		t.Errorf("Expected 2 CGREvents, got %d", len(cgrEvs))
	}

	if !reflect.DeepEqual(cgrEvs, want) {
		t.Errorf("Expected %v, recieved %v", utils.ToJSON(want), utils.ToJSON(cgrEvs))
	}
}

func TestSRunUpdateUsages(t *testing.T) {
	tests := []struct {
		name            string
		interimConsumed *utils.Decimal
		interimUsage    *utils.Decimal
		totalUsage      *utils.Decimal
		sr              *sRun
		expSRun         *sRun
	}{
		{
			name: "all nil arguments on a new SRun",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
				},
			},
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
				},
				nextDebit: utils.NewDecimal(0, 0),
			},
		},
		{
			name: "only interimUsage given",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage: utils.NewDecimal(10, 0),
				},
			},
			interimUsage: utils.NewDecimal(30, 0),
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage: utils.NewDecimal(30, 0),
					TotalUsage:   utils.NewDecimal(30, 0),
				},
				nextDebit: utils.NewDecimal(30, 0),
			},
		},
		{
			name: "interimUsage and TotalUsage",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage: utils.NewDecimal(30, 0),
					TotalUsage:   utils.NewDecimal(30, 0),
				},
			},
			interimUsage: utils.NewDecimal(20, 0),
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage: utils.NewDecimal(20, 0),
					TotalUsage:   utils.NewDecimal(50, 0),
				},
				nextDebit: utils.NewDecimal(20, 0),
			},
		},
		{
			name: "iterimConsumed with nil InterimUsage",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
				},
			},
			interimUsage:    utils.NewDecimal(10, 0),
			interimConsumed: utils.NewDecimal(25, 0),
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage: utils.NewDecimal(10, 0),
					TotalUsage:   utils.NewDecimal(10, 0),
				},
				nextDebit: utils.NewDecimal(10, 0),
			},
		},
		{
			name: "iterimConsumed same as IterimUsage",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage: utils.NewDecimal(30, 0),
					TotalUsage:   utils.NewDecimal(30, 0),
				},
			},
			interimUsage:    utils.NewDecimal(10, 0),
			interimConsumed: utils.NewDecimal(30, 0),
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage: utils.NewDecimal(10, 0),
					TotalUsage:   utils.NewDecimal(40, 0),
				},
				nextDebit: utils.NewDecimal(10, 0),
			},
		},
		{
			name: "interimConsumed lower than the IterimUsage",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage: utils.NewDecimal(30, 0),
					TotalUsage:   utils.NewDecimal(30, 0),
				},
			},
			interimUsage:    utils.NewDecimal(10, 0),
			interimConsumed: utils.NewDecimal(10, 0),
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage:    utils.NewDecimal(10, 0),
					UsageAdjustment: utils.NewDecimal(10, 0),
					TotalUsage:      utils.NewDecimal(20, 0),
				},
				lclDebit:  utils.NewDecimal(10, 0),
				nextDebit: utils.NewDecimal(0, 0),
			},
		},
		{
			name: "iterimConsumed higher than the IterimUsage",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage: utils.NewDecimal(10, 0),
					TotalUsage:   utils.NewDecimal(30, 0),
				},
			},
			interimUsage:    utils.NewDecimal(10, 0),
			interimConsumed: utils.NewDecimal(30, 0),
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage:    utils.NewDecimal(10, 0),
					UsageAdjustment: utils.NewDecimal(0, 0),
					TotalUsage:      utils.NewDecimal(60, 0),
				},
				lclDebit:  utils.NewDecimal(-20, 0),
				nextDebit: utils.NewDecimal(30, 0),
			},
		},
		{
			name: "Only TotalUsage",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					TotalUsage: utils.NewDecimal(10, 0),
				},
			},
			totalUsage: utils.NewDecimal(20, 0),
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage: utils.NewDecimal(10, 0),
					TotalUsage:   utils.NewDecimal(20, 0),
				},
				nextDebit: utils.NewDecimal(10, 0),
			},
		},
		{
			name: "TotalUsage and iterimUsage",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					TotalUsage: utils.NewDecimal(10, 0),
				},
			},
			totalUsage:   utils.NewDecimal(50, 0),
			interimUsage: utils.NewDecimal(5, 0),
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage: utils.NewDecimal(45, 0),
					TotalUsage:   utils.NewDecimal(55, 0),
				},
				nextDebit: utils.NewDecimal(45, 0),
			},
		},
		{
			name: "iterimConsumed correction and totalUsage modified after",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					InterimUsage: utils.NewDecimal(30, 0),
					TotalUsage:   utils.NewDecimal(30, 0),
				},
			},
			interimConsumed: utils.NewDecimal(20, 0),
			totalUsage:      utils.NewDecimal(100, 0),
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					UsageAdjustment: utils.NewDecimal(0, 0),
					InterimUsage:    utils.NewDecimal(80, 0),
					TotalUsage:      utils.NewDecimal(100, 0),
				},
				lclDebit:  utils.NewDecimal(10, 0),
				nextDebit: utils.NewDecimal(70, 0),
			},
		},
		{
			name: "UsageAdjustment extends usage",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					UsageAdjustment: utils.NewDecimal(100, 0),
				},
			},
			interimUsage: utils.NewDecimal(15, 0),
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					UsageAdjustment: utils.NewDecimal(85, 0),
					InterimUsage:    utils.NewDecimal(15, 0),
					TotalUsage:      utils.NewDecimal(15, 0),
				},
				lclDebit:  utils.NewDecimal(15, 0),
				nextDebit: utils.NewDecimal(0, 0),
			},
		},
		{
			name: "UsageAdjustment same as interimUsage",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					UsageAdjustment: utils.NewDecimal(15, 0),
				},
			},
			interimUsage: utils.NewDecimal(15, 0),
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					UsageAdjustment: utils.NewDecimal(0, 0),
					InterimUsage:    utils.NewDecimal(15, 0),
					TotalUsage:      utils.NewDecimal(15, 0),
				},
				lclDebit:  utils.NewDecimal(15, 0),
				nextDebit: utils.NewDecimal(0, 0),
			},
		},
		{
			name: "Negative interimUsage",
			sr: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
				},
			},
			interimUsage: utils.NewDecimal(-15, 0),
			expSRun: &sRun{
				SRun: &utils.SRun{CGREvent: &utils.CGREvent{
					APIOpts: map[string]any{},
				},
					UsageAdjustment: utils.NewDecimal(15, 0),
					InterimUsage:    utils.NewDecimal(-15, 0),
					TotalUsage:      utils.NewDecimal(-15, 0),
				},
				lclDebit:  utils.NewDecimal(-15, 0),
				nextDebit: utils.NewDecimal(0, 0),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.sr.computeUsages(tt.interimConsumed, tt.interimUsage, tt.totalUsage)
			if !reflect.DeepEqual(tt.sr, tt.expSRun) {
				t.Errorf("Expected %#v, \nrecieved %#v", tt.expSRun, tt.sr)
				t.Errorf("Expected %v, \nrecieved %v", utils.ToJSON(tt.expSRun), utils.ToJSON(tt.sr))
			}
			if !reflect.DeepEqual(tt.sr.CGREvent, tt.expSRun.CGREvent) {
				t.Errorf("Expected %#v, \nrecieved %#v", tt.expSRun.CGREvent, tt.sr.CGREvent)
			}
			if !reflect.DeepEqual(tt.sr.lclDebit, tt.expSRun.lclDebit) {
				t.Errorf("Expected %#v, \nrecieved %#v", utils.ToJSON(tt.expSRun.lclDebit), utils.ToJSON(tt.sr.lclDebit))
			}
			if !reflect.DeepEqual(tt.sr.nextDebit, tt.expSRun.nextDebit) {
				t.Errorf("Expected %#v, \nrecieved %#v", utils.ToJSON(tt.expSRun.nextDebit), utils.ToJSON(tt.sr.nextDebit))
			}
		})
	}
}
