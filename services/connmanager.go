// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package services

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/cgrates/birpc"
	"github.com/cgrates/cgrates/commonlisteners"
	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/servmanager"
	"github.com/cgrates/cgrates/utils"
	"github.com/cgrates/rpcclient"
)

// NewConnManagerService instantiates a new ConnManagerService.
func NewConnManagerService(cfg *config.CGRConfig) *ConnManagerService {
	return &ConnManagerService{
		cfg: cfg,
	}
}

// ConnManagerService implements Service interface.
type ConnManagerService struct {
	cfg     *config.CGRConfig
	connMgr *engine.ConnManager
	anz     *AnalyzerService
	cl      *commonlisteners.CommonListenerS

	agentsMu sync.Mutex // protects agentV1
	agentV1  *agentV1   // AgentV1 service shared by the agents, created when the first agent is added
}

// Start handles the service start.
func (s *ConnManagerService) Start(shutdown *utils.SyncedChan, registry *servmanager.Registry) error {
	s.anz = registry.Lookup(utils.AnalyzerS).(*AnalyzerService)
	if s.anz.ShouldRun() { // wait for AnalyzerS only if it should run
		if _, err := registry.WaitForService(shutdown, utils.AnalyzerS, utils.StateServiceUP,
			s.cfg.GeneralCfg().ConnectTimeout); err != nil {
			return err
		}
	}
	cls, err := registry.WaitForService(shutdown, utils.CommonListenerS, utils.StateServiceUP,
		s.cfg.GeneralCfg().ConnectTimeout)
	if err != nil {
		return err
	}
	s.cl = cls.(*CommonListenerService).CLS()
	s.connMgr = engine.NewConnManager(s.cfg)
	return nil
}

// Reload handles the config changes.
func (s *ConnManagerService) Reload(_ *utils.SyncedChan, _ *servmanager.Registry) error {
	s.connMgr.Reload()
	return nil
}

// Shutdown stops the service.
func (s *ConnManagerService) Shutdown(_ *servmanager.Registry) error {
	return nil
}

// ServiceName returns the service name
func (s *ConnManagerService) ServiceName() string {
	return utils.ConnManager
}

// ShouldRun returns if the service should be running.
func (s *ConnManagerService) ShouldRun() bool {
	return true
}

// ConnManager returns the ConnManager object.
func (s *ConnManagerService) ConnManager() *engine.ConnManager {
	return s.connMgr
}

// AddInternalConn registers direct internal RPC access for a service. The receivers of an agent
// service are added to the AgentV1 service shared by the agents, replacing the ones added before
// by the service; any other service has a single receiver.
// TODO: Add function to remove internal conns (useful for shutdown).
func (s *ConnManagerService) AddInternalConn(svcName string, receivers ...birpc.ClientConnector) {
	route, exists := serviceMethods[svcName]
	if !exists || len(receivers) == 0 {
		return
	}
	if route.agent {
		s.addAgents(svcName, route, receivers)
		return
	}
	s.addInternalRoute(svcName, route, receivers[0])
}

// addAgents adds the agents of the service to the AgentV1 service shared by the agents, registering
// it on the listeners and on the *internal:*agents connections
func (s *ConnManagerService) addAgents(svcName string, route internalRoute, agnts []birpc.ClientConnector) {
	s.agentsMu.Lock()
	defer s.agentsMu.Unlock()
	if s.agentV1 == nil {
		agntV1 := &agentV1{agents: make(map[string][]birpc.ClientConnector)}
		srv, err := birpc.NewService(agntV1, utils.AgentV1, true)
		if err != nil {
			utils.Logger.Err(fmt.Sprintf("<%s> failed creating the %s service: %s", utils.ConnManager, utils.AgentV1, err))
			return
		}
		if err = s.cl.RpcRegister(srv); err != nil {
			utils.Logger.Err(fmt.Sprintf("<%s> failed registering the %s service: %s", utils.ConnManager, utils.AgentV1, err))
			return
		}
		s.addInternalRoute(utils.AgentV1, route, srv)
		s.agentV1 = agntV1
	}
	s.agentV1.mu.Lock()
	s.agentV1.agents[svcName] = agnts
	s.agentV1.mu.Unlock()
}

// AddInternalRoute registers srv under connID for internal RPC calls.
// AnalyzerS uses svcName as the destination name.
func (s *ConnManagerService) AddInternalRoute(svcName, connID string, srv *birpc.Service) {
	s.addInternalRoute(svcName, internalRoute{receiver: srv.Name, internalPath: connID}, srv)
}

func (s *ConnManagerService) addInternalRoute(svcName string, route internalRoute, conn birpc.ClientConnector) {
	ch := make(chan birpc.ClientConnector, 1)
	ch <- s.anz.GetInternalCodec(conn, svcName)
	s.connMgr.AddInternalConn(route.internalPath, route.receiver, ch)
	if route.biRPCPath != "" {
		s.connMgr.AddInternalConn(route.biRPCPath, route.receiver, ch)
	}
}

// internalRoute defines how a service's methods can be accessed internally within the system.
type internalRoute struct {
	receiver     string // method receiver name (e.g. "ChargerSv1")
	internalPath string // internal API path (e.g. *internal:*admins)
	biRPCPath    string // bidirectional API path, if supported (e.g. "*birpc_internal:sessions")
	agent        bool   // true when methods are from an agent
}

// agentRoute is the route of the agent services
var agentRoute = internalRoute{
	receiver:     utils.AgentV1,
	internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAgents),
	agent:        true,
}

var serviceMethods = map[string]internalRoute{
	utils.AnalyzerS: {
		receiver:     utils.AnalyzerSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAnalyzerS),
	},
	utils.AdminS: {
		receiver:     utils.AdminSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAdminS),
	},
	utils.AttributeS: {
		receiver:     utils.AttributeSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAttributes),
	},
	utils.CacheS: {
		receiver:     utils.CacheSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaCaches),
	},
	utils.ChargerS: {
		receiver:     utils.ChargerSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaChargers),
	},
	utils.LoaderS: {
		receiver:     utils.LoaderSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaLoaders),
	},
	utils.ResourceS: {
		receiver:     utils.ResourceSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaResources),
	},
	utils.IPs: {
		receiver:     utils.IPsV1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaIPs),
	},
	utils.SessionS: {
		receiver:     utils.SessionSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaSessionS),
		biRPCPath:    utils.ConcatenatedKey(rpcclient.BiRPCInternal, utils.MetaSessionS),
	},
	utils.StatS: {
		receiver:     utils.StatSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaStats),
	},
	utils.RankingS: {
		receiver:     utils.RankingSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaRankings),
	},
	utils.TrendS: {
		receiver:     utils.TrendSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaTrends),
	},
	utils.RouteS: {
		receiver:     utils.RouteSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaRoutes),
	},
	utils.ThresholdS: {
		receiver:     utils.ThresholdSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaThresholds),
	},
	utils.ServiceManagerS: {
		receiver:     utils.ServiceManagerV1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaServiceManager),
	},
	utils.ConfigS: {
		receiver:     utils.ConfigSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaConfig),
	},
	utils.CoreS: {
		receiver:     utils.CoreSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaCores),
	},
	utils.EEs: {
		receiver:     utils.EeSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaEEs),
	},
	utils.RateS: {
		receiver:     utils.RateSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaRates),
	},
	utils.AccountS: {
		receiver:     utils.AccountSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAccounts),
	},
	utils.ActionS: {
		receiver:     utils.ActionSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaActions),
	},
	utils.TPeS: {
		receiver:     utils.TPeSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaTpes),
	},
	utils.EFs: {
		receiver:     utils.EfSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaEFs),
	},
	utils.ERs: {
		receiver:     utils.ErSv1,
		internalPath: utils.ConcatenatedKey(utils.MetaInternal, utils.MetaERs),
	},
	utils.AsteriskAgent:   agentRoute,
	utils.DiameterAgent:   agentRoute,
	utils.DNSAgent:        agentRoute,
	utils.FreeSWITCHAgent: agentRoute,
	utils.HTTPAgent:       agentRoute,
	utils.JanusAgent:      agentRoute,
	utils.KamailioAgent:   agentRoute,
	utils.RadiusAgent:     agentRoute,
	utils.SIPAgent:        agentRoute,
}

// agentV1 holds all the agent services. Every call is sent to all the running agents,
// the agents not implementing the method answer NOT_IMPLEMENTED.
type agentV1 struct {
	mu     sync.RWMutex
	agents map[string][]birpc.ClientConnector // [agent service name]agents of the service
}

// call sends the call to all the running agents. The call succeeds if at least one agent processed it,
// otherwise the error of the first agent implementing the method is returned, NOT_IMPLEMENTED if none does.
func (a *agentV1) call(ctx context.Context, method string, args any, reply *string) (err error) {
	a.mu.RLock()
	var agnts []birpc.ClientConnector // agents to call
	for svcName := range a.agents {
		agnts = append(agnts, a.agents[svcName]...)
	}
	a.mu.RUnlock()
	methodName := strings.TrimPrefix(method, utils.AgentV1+utils.NestingSep) // name of the method within the agent services
	var processed bool                                                       // at least one agent processed the call
	for _, agnt := range agnts {
		if srv, isSrv := agnt.(*birpc.Service); isSrv && srv.Methods[methodName] == nil { // agent not implementing the method
			continue
		}
		var rply string
		switch errAgnt := agnt.Call(ctx, method, args, &rply); {
		case errAgnt == nil:
			processed = true
		case errAgnt.Error() == utils.ErrNotImplemented.Error():
		case err == nil:
			err = errAgnt
		}
	}
	if processed {
		*reply = utils.OK
		return nil
	}
	if err == nil {
		err = utils.ErrNotImplemented
	}
	return
}

func (a *agentV1) DisconnectSession(ctx context.Context, args utils.CGREvent, reply *string) error {
	return a.call(ctx, utils.AgentV1DisconnectSession, args, reply)
}

func (a *agentV1) AlterSession(ctx context.Context, args utils.CGREvent, reply *string) error {
	return a.call(ctx, utils.AgentV1AlterSession, args, reply)
}

func (a *agentV1) DisconnectPeer(ctx context.Context, args *utils.DPRArgs, reply *string) error {
	return a.call(ctx, utils.AgentV1DisconnectPeer, args, reply)
}

func (a *agentV1) WarnDisconnect(ctx context.Context, args map[string]any, reply *string) error {
	return a.call(ctx, utils.AgentV1WarnDisconnect, args, reply)
}
