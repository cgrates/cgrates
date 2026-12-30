// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package actions

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/ees"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

func newActHTTPPost(ctx context.Context, tnt string, cgrEv *utils.CGREvent,
	cache *engine.CacheS, fltrS *engine.FilterS, cfg *config.CGRConfig, aCfg *utils.APAction) (aL *actHTTPPost, err error) {
	data := cgrEv.AsDataProvider()
	diktats, err := filterAndSortDiktats(ctx, cfg.GeneralCfg().DefaultTenant, aCfg.Diktats, fltrS, data)
	if err != nil {
		return nil, err
	}
	aL = &actHTTPPost{
		config: cfg,
		aCfg:   aCfg,
		pstrs:  make([]*ees.HTTPjsonMapEE, len(diktats)),
	}
	for i, actD := range diktats {
		attempts, err := engine.GetIntOpts(ctx, tnt, cgrEv.AsDataProvider(), nil, fltrS, cfg.ActionSCfg().Opts.PosterAttempts,
			utils.MetaPosterAttempts)
		if err != nil {
			return nil, err
		}
		processedURL, err := utils.ParseParamForDataProvider(utils.IfaceAsString(actD.Opts[utils.MetaHTTPurl]), data, false)
		if err != nil {
			return nil, err
		}
		eeCfg := config.NewEventExporterCfg(aL.id(), utils.EmptyString, processedURL,
			cfg.EEsCfg().ExporterCfg(utils.MetaDefault).FailedPostsDir,
			attempts, nil)
		aL.pstrs[i], _ = ees.NewHTTPjsonMapEE(eeCfg, cfg, cache, nil, nil)
		// append headers from Opts, if a key exists it will append the values to it
		if headers, has := actD.Opts[utils.MetaHTTPHdrs]; has {
			if headersIf, ok := headers.(map[string]any); ok {
				for hdrKey, hdrsValIf := range headersIf {
					switch hdrVal := hdrsValIf.(type) {
					case []string:
						for _, hdrV := range hdrVal {
							hdrVProcessed, err := utils.ParseParamForDataProvider(hdrV, data, false)
							if err != nil {
								return nil, err
							}
							aL.pstrs[i].AppendHeader(hdrKey, hdrVProcessed)
						}
					case string:
						hdrVProcessed, err := utils.ParseParamForDataProvider(hdrVal, data, false)
						if err != nil {
							return nil, err
						}
						aL.pstrs[i].AppendHeader(hdrKey, hdrVProcessed)
					case []any:
						for _, hdrVIf := range hdrVal {
							if hdrV, ok := hdrVIf.(string); ok {
								hdrVProcessed, err := utils.ParseParamForDataProvider(hdrV, data, false)
								if err != nil {
									return nil, err
								}
								aL.pstrs[i].AppendHeader(hdrKey, hdrVProcessed)
							}
						}
					}
				}
			}
		}
		if blocker, err := engine.BlockerFromDynamics(ctx, actD.Blockers, aL.fltrS, aL.config.GeneralCfg().DefaultTenant, data); err != nil {
			return nil, err
		} else if blocker {
			aL.pstrs = aL.pstrs[:i+1]
			break
		}
	}
	return aL, nil
}

type actHTTPPost struct {
	config *config.CGRConfig
	aCfg   *utils.APAction
	fltrS  *engine.FilterS

	pstrs []*ees.HTTPjsonMapEE
}

func (aL *actHTTPPost) id() string {
	return aL.aCfg.ID
}

func (aL *actHTTPPost) cfg() *utils.APAction {
	return aL.aCfg
}

// execute implements actioner interface
func (aL *actHTTPPost) execute(ctx context.Context, data utils.MapStorage, _ string) (_ any, err error) {
	var body []byte
	if body, err = json.Marshal(data); err != nil {
		return
	}
	var partExec bool
	for _, pstr := range aL.pstrs {
		if async, has := aL.cfg().Opts[utils.MetaAsync]; has && utils.IfaceAsString(async) == utils.TrueStr {
			go ees.ExportWithAttempts(context.Background(), pstr, &ees.HTTPPosterRequest{Body: body, Header: pstr.Headers()}, utils.EmptyString,
				nil, aL.config.GeneralCfg().DefaultTenant, aL.fltrS)
		} else if err = ees.ExportWithAttempts(ctx, pstr, &ees.HTTPPosterRequest{Body: body, Header: pstr.Headers()}, utils.EmptyString,
			nil, aL.config.GeneralCfg().DefaultTenant, aL.fltrS); err != nil {
			if pstr.Cfg().FailedPostsDir != utils.MetaNone {
				err = nil
			} else {
				partExec = true
			}
		}
	}
	if partExec {
		err = utils.ErrPartiallyExecuted
	}
	return
}

type actExport struct {
	tnt     string
	config  *config.CGRConfig
	connMgr *engine.ConnManager
	fltrS   *engine.FilterS
	aCfg    *utils.APAction
}

func (aL *actExport) id() string {
	return aL.aCfg.ID
}

func (aL *actExport) cfg() *utils.APAction {
	return aL.aCfg
}

// execute implements actioner interface
func (aL *actExport) execute(ctx context.Context, data utils.MapStorage, _ string) (_ any, err error) {
	var exporterIDs []string
	if expIDs, has := aL.cfg().Opts[utils.MetaExporterIDs]; has {
		exporterIDs = strings.Split(utils.IfaceAsString(expIDs), utils.InfieldSep)
	}
	var eesConns []string
	if eesConns, err = engine.GetConnIDs(ctx, aL.config.ActionSCfg().Conns, utils.MetaEEs, aL.tnt, data, nil, aL.fltrS); err != nil {
		return
	}
	opts := data[utils.MetaOpts].(map[string]any)
	opts[utils.MetaEventSource] = utils.MetaActions
	var rply map[string]map[string]any
	return nil, aL.connMgr.Call(ctx, eesConns,
		utils.EeSv1ProcessEvent, &utils.CGREventWithEeIDs{
			EeIDs: exporterIDs,
			CGREvent: &utils.CGREvent{
				Tenant:  aL.tnt,
				ID:      utils.GenUUID(),
				Event:   data[utils.MetaReq].(map[string]any),
				APIOpts: opts,
			},
		}, &rply)
}
