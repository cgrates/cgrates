// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package services

import (
	"fmt"
	"slices"
	"sync"

	"github.com/cgrates/cgrates/agents"
	"github.com/cgrates/cgrates/commonlisteners"
	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/servmanager"
	"github.com/cgrates/cgrates/utils"
)

// NewDiameterAgent returns the Diameter Agent
func NewDiameterAgent(cfg *config.CGRConfig) *DiameterAgent {
	return &DiameterAgent{
		cfg: cfg,
	}
}

// DiameterAgent implements Agent interface
type DiameterAgent struct {
	mu       sync.RWMutex
	cfg      *config.CGRConfig
	stopChan chan struct{}

	da *agents.DiameterAgent

	lstnrs []config.DiameterListener // snapshot of listeners
}

// Start should handle the sercive start
func (s *DiameterAgent) Start(shutdown *utils.SyncedChan, registry *servmanager.Registry) error {
	srvDeps, err := registry.WaitForServices(shutdown, utils.StateServiceUP,
		[]string{
			utils.CommonListenerS,
			utils.CapS,
			utils.ConnManager,
			utils.CacheS,
			utils.FilterS,
		},
		s.cfg.GeneralCfg().ConnectTimeout)
	if err != nil {
		return err
	}
	caps := srvDeps[utils.CapS].(*CapService).Caps()
	cms := srvDeps[utils.ConnManager].(*ConnManagerService)
	cl := srvDeps[utils.CommonListenerS].(*CommonListenerService).CLS()
	fs := srvDeps[utils.FilterS].(*FilterService).FilterS()
	cacheS := srvDeps[utils.CacheS].(*CacheService)

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.start(cl, cacheS.CacheS(), fs, cms, caps, shutdown)
}

func (s *DiameterAgent) start(cl *commonlisteners.CommonListenerS, cache *engine.CacheS,
	filterS *engine.FilterS, cms *ConnManagerService, caps *engine.Caps, shutdown *utils.SyncedChan) error {
	var err error
	s.da, err = agents.NewDiameterAgent(s.cfg, cache, filterS, cms.ConnManager(), caps)
	if err != nil {
		return err
	}
	srv, err := RegisterRPCService(cl, s.da, utils.AgentV1)
	if err != nil {
		return err
	}
	cms.AddInternalConn(utils.DiameterAgent, srv)
	s.lstnrs = slices.Clone(s.cfg.DiameterAgentCfg().Listeners)
	s.stopChan = make(chan struct{})
	go func(d *agents.DiameterAgent) {
		if err := d.ListenAndServe(s.stopChan); err != nil {
			utils.Logger.Err(fmt.Sprintf("<%s> error: %s!",
				utils.DiameterAgent, err))
			shutdown.CloseOnce()
		}
	}(s.da)
	return nil
}

// Reload handles the change of config
func (s *DiameterAgent) Reload(shutdown *utils.SyncedChan, registry *servmanager.Registry) (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.Equal(s.lstnrs, s.cfg.DiameterAgentCfg().Listeners) {
		return
	}
	close(s.stopChan)

	srvDeps, err := registry.WaitForServices(shutdown, utils.StateServiceUP,
		[]string{
			utils.CommonListenerS,
			utils.CapS,
			utils.ConnManager,
			utils.CacheS,
			utils.FilterS,
		},
		s.cfg.GeneralCfg().ConnectTimeout)
	if err != nil {
		return err
	}
	caps := srvDeps[utils.CapS].(*CapService).Caps()
	cms := srvDeps[utils.ConnManager].(*ConnManagerService)
	cl := srvDeps[utils.CommonListenerS].(*CommonListenerService).CLS()
	fs := srvDeps[utils.FilterS].(*FilterService).FilterS()
	cacheS := srvDeps[utils.CacheS].(*CacheService)
	return s.start(cl, cacheS.CacheS(), fs, cms, caps, shutdown)
}

// Shutdown stops the service
func (s *DiameterAgent) Shutdown(_ *servmanager.Registry) (err error) {
	s.mu.Lock()
	close(s.stopChan)
	s.da = nil
	s.mu.Unlock()
	return // no shutdown for the momment
}

// ServiceName returns the service name
func (s *DiameterAgent) ServiceName() string {
	return utils.DiameterAgent
}

// ShouldRun returns if the service should be running
func (s *DiameterAgent) ShouldRun() bool {
	return s.cfg.DiameterAgentCfg().Enabled
}
