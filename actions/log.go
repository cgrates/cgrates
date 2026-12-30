// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package actions

import (
	"context"
	"fmt"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/ees"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

// actLogger will log data to CGRateS logger
type actLog struct {
	aCfg *utils.APAction
}

func (aL *actLog) id() string {
	return aL.aCfg.ID
}

func (aL *actLog) cfg() *utils.APAction {
	return aL.aCfg
}

// execute implements actioner interface
func (actLog) execute(_ context.Context, data utils.MapStorage, _ string) (any, error) {
	utils.Logger.Info(fmt.Sprintf("LOG Event: %s", data.String()))
	return nil, nil
}

// actURLog will log data to CGRateS logger
type actURLog struct {
	config  *config.CGRConfig
	cache   *engine.CacheS
	fltrS   *engine.FilterS
	connMgr *engine.ConnManager
	aCfg    *utils.APAction
}

func (aL *actURLog) id() string {
	return aL.aCfg.ID
}

func (aL *actURLog) cfg() *utils.APAction {
	return aL.aCfg
}

// execute implements actioner interface
func (aL *actURLog) execute(ctx context.Context, data utils.MapStorage, tnt string) (_ any, err error) {
	eesConns, err := engine.GetConnIDs(ctx, aL.config.ActionSCfg().Conns, utils.MetaEEs, tnt, data, nil, aL.fltrS)
	if err != nil {
		return
	}
	if len(eesConns) == 0 {
		return nil, fmt.Errorf("no connection with EEs Server")
	}
	template := aL.config.TemplatesCfg()[utils.MetaURLog]
	if id, has := aL.cfg().Opts[utils.MetaTemplateID]; has { // if templateID is not present we use default template
		template = aL.config.TemplatesCfg()[utils.IfaceAsString(id)]
	}
	// split the data into Request and Opts to send as parameters to AgentRequest
	reqNm := utils.MapStorage(data[utils.MetaReq].(map[string]any)).Clone()
	optsMS := utils.MapStorage(data[utils.MetaOpts].(map[string]any)).Clone()
	if optsMS == nil {
		optsMS = utils.MapStorage{}
	}
	optsMS[utils.MetaChargers] = false // do not try to get the chargers for urLog
	optsMS[utils.MetaEventSource] = utils.MetaActions
	oNm := map[string]*utils.OrderedNavigableMap{
		utils.MetaUR: utils.NewOrderedNavigableMap(),
	}
	// construct an AgentRequest so we can build the reply and send it to URServer
	urLogReq := ees.NewExportRequest(map[string]utils.DataStorage{
		utils.MetaReq:  reqNm,
		utils.MetaOpts: optsMS,
		utils.MetaCfg:  aL.config.GetDataProvider(),
	}, aL.config.GeneralCfg().DefaultTenant,
		aL.cache, aL.fltrS, oNm,
		aL.config.GeneralCfg().RoundingDecimals, aL.config.GeneralCfg().DefaultTimezone)

	if err = urLogReq.SetFields(ctx, template); err != nil {
		return
	}
	var rply map[string]map[string]any
	if err = aL.connMgr.Call(ctx, eesConns,
		utils.EeSv1ProcessEvent,
		&utils.CGREventWithEeIDs{CGREvent: utils.NMAsCGREvent(urLogReq.ExpData[utils.MetaUR], aL.config.GeneralCfg().DefaultTenant,
			utils.NestingSep, optsMS)},
		&rply); err != nil {
		err = utils.NewErrEEs(err)
	}
	return
}
