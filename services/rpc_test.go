// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package services

import (
	"context"
	"errors"
	"testing"

	"github.com/cgrates/birpc"
	"github.com/cgrates/cgrates/commonlisteners"
	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/servmanager"
	"github.com/cgrates/cgrates/utils"
)

func TestNewRPCServiceAddsPing(t *testing.T) {
	srv, err := NewRPCService(new(rpcTestReceiver), "TestSv1")
	if err != nil {
		t.Fatal(err)
	}
	if _, has := srv.Methods[utils.Ping]; !has {
		t.Fatal("missing Ping")
	}
	var reply string
	if err := srv.Call(context.Background(), "TestSv1.Ping", &utils.CGREvent{}, &reply); err != nil {
		t.Fatal(err)
	}
	if reply != utils.Pong {
		t.Errorf("Ping reply = %q, want %q", reply, utils.Pong)
	}
}

func TestConfigServiceDuplicateRegistration(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	cl := NewCommonListenerService(cfg)
	cl.cls = commonlisteners.NewCommonListenerS(nil)
	cm := NewConnManagerService(cfg)
	cm.connMgr = engine.NewConnManager(cfg)
	cm.anz = NewAnalyzerService(cfg)
	registry := servmanager.NewRegistry()
	registry.Register(cl, cm)
	for _, name := range []string{utils.CommonListenerS, utils.ConnManager} {
		if err := registry.SetState(name, utils.StateServiceUP); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewConfigService(cfg)
	shutdown := utils.NewSyncedChan()
	if err := svc.Start(shutdown, registry); err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(shutdown, registry); err == nil {
		t.Fatal("duplicate ConfigSv1 registration succeeded")
	}
}

func TestAddInternalRoute(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	cms := NewConnManagerService(cfg)
	cms.connMgr = engine.NewConnManager(cfg)
	cms.connMgr.SetCache(engine.NewCacheS(cfg, nil, nil, nil, engine.NewLocker(cfg)))
	cms.anz = NewAnalyzerService(cfg)
	srv, err := NewRPCService(new(rpcTestReceiver), "TestSv1")
	if err != nil {
		t.Fatal(err)
	}
	connID := "*internal:*tests"
	cms.AddInternalRoute("TestS", connID, srv)
	var reply string
	if err := cms.ConnManager().Call(t.Context(), []string{connID}, "TestSv1.Status", &utils.CGREvent{}, &reply); err != nil || reply != utils.OK {
		t.Fatalf("Status = %q, %v", reply, err)
	}
}

type rpcTestReceiver struct{}

func (*rpcTestReceiver) Status(_ context.Context, _ *utils.CGREvent, reply *string) error {
	*reply = utils.OK
	return nil
}

// agent implementing only V1AlterSession
type agentV1TestNoMethod struct{}

func (*agentV1TestNoMethod) V1AlterSession(context.Context, utils.CGREvent, *string) error {
	return nil
}

type agentV1TestNotImpl struct{}

func (*agentV1TestNotImpl) V1WarnDisconnect(context.Context, map[string]any, *string) error {
	return utils.ErrNotImplemented
}

type agentV1TestErr struct{}

func (*agentV1TestErr) V1WarnDisconnect(context.Context, map[string]any, *string) error {
	return errors.New("warn failed")
}

type agentV1TestOK struct{ calls int }

func (a *agentV1TestOK) V1WarnDisconnect(_ context.Context, _ map[string]any, reply *string) error {
	a.calls++
	*reply = utils.OK
	return nil
}

// addAgents adds the agents of the service to the AgentV1 service shared by the agents, as the agent services do
func addAgents(t *testing.T, cms *ConnManagerService, svcName string, agnts ...any) {
	t.Helper()
	srvs := make([]birpc.ClientConnector, len(agnts))
	for i, agnt := range agnts {
		var err error
		if srvs[i], err = NewRPCService(agnt, utils.AgentV1); err != nil {
			t.Fatal(err)
		}
	}
	cms.AddInternalConn(svcName, srvs...)
}

// agents share the AgentV1 name, so they are not registered on the listeners themselves
func TestRegisterRPCServiceAgents(t *testing.T) {
	cl := commonlisteners.NewCommonListenerS(nil)
	for range 2 {
		srv, err := RegisterRPCService(cl, new(agentV1TestOK), utils.AgentV1)
		if err != nil {
			t.Fatal(err)
		}
		if srv.Methods["WarnDisconnect"] == nil {
			t.Errorf("expected WarnDisconnect, received %v", srv.Methods)
		}
	}
	cl.RangeServices(func(name string, _ *birpc.Service) bool {
		if name == utils.AgentV1 {
			t.Error("agent registered on the listeners")
		}
		return true
	})
}

func TestAddInternalConnAgents(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	cms := NewConnManagerService(cfg)
	cms.cl = commonlisteners.NewCommonListenerS(nil)
	cms.connMgr = engine.NewConnManager(cfg)
	cms.connMgr.SetCache(engine.NewCacheS(cfg, nil, nil, nil, engine.NewLocker(cfg)))
	cms.anz = NewAnalyzerService(cfg)
	registered := func() (has bool) {
		cms.cl.RangeServices(func(name string, _ *birpc.Service) bool {
			has = has || name == utils.AgentV1
			return true
		})
		return
	}
	warn := func() error {
		var reply string
		return cms.ConnManager().Call(t.Context(), []string{utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAgents)},
			utils.AgentV1WarnDisconnect, map[string]any{utils.OriginID: "sess1"}, &reply)
	}
	if registered() {
		t.Error("AgentV1 registered without agents")
	}
	addAgents(t, cms, utils.RadiusAgent, new(agentV1TestNotImpl), new(agentV1TestNoMethod))
	if !registered() {
		t.Error("expected AgentV1 registered on the listeners")
	}
	if err := warn(); err == nil || err.Error() != utils.ErrNotImplemented.Error() {
		t.Errorf("expected %v, received %v", utils.ErrNotImplemented, err)
	}
	// the error of an agent implementing the method is returned when no agent processed the call
	addAgents(t, cms, utils.SIPAgent, new(agentV1TestErr))
	if err := warn(); err == nil || err.Error() != "warn failed" {
		t.Errorf("expected warn failed, received %v", err)
	}
	okAgnt := new(agentV1TestOK)
	addAgents(t, cms, utils.DiameterAgent, okAgnt)
	if err := warn(); err != nil || okAgnt.calls != 1 {
		t.Errorf("expected the call processed once, received %d calls, err: %v", okAgnt.calls, err)
	}
	// adding the agents of a service again replaces them
	okAgnt2 := new(agentV1TestOK)
	addAgents(t, cms, utils.DiameterAgent, okAgnt2)
	if err := warn(); err != nil || okAgnt.calls != 1 || okAgnt2.calls != 1 {
		t.Errorf("expected only the new agent called, received %d and %d calls, err: %v", okAgnt.calls, okAgnt2.calls, err)
	}
}
