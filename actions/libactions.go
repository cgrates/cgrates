// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package actions

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

func filterAndSortDiktats(ctx context.Context, tenant string, diktats []*utils.APDiktat,
	filters *engine.FilterS, data utils.DataProvider) ([]*utils.APDiktat, error) {
	weights := make(map[string]float64)
	selected := make([]*utils.APDiktat, 0)
	for _, diktat := range diktats {
		if pass, err := filters.Pass(ctx, tenant, diktat.FilterIDs, data); err != nil {
			return nil, err
		} else if !pass {
			continue
		}
		weight, err := engine.WeightFromDynamics(ctx, diktat.Weights, filters, tenant, data)
		if err != nil {
			return nil, err
		}
		weights[diktat.ID] = weight
		selected = append(selected, diktat)
	}
	slices.SortFunc(selected, func(a, b *utils.APDiktat) int {
		return cmp.Compare(weights[b.ID], weights[a.ID])
	})
	return selected, nil
}

// actionTarget returns the target attached to an action
func actionTarget(act string) string {
	switch act {
	case utils.MetaResetStatQueue, utils.MetaDynamicStats:
		return utils.MetaStats
	case utils.MetaResetThreshold, utils.MetaDynamicThreshold:
		return utils.MetaThresholds
	case utils.MetaAddBalance, utils.MetaSetBalance, utils.MetaRemBalance:
		return utils.MetaAccounts
	case utils.MetaDynamicAttribute:
		return utils.MetaAttributes
	case utils.MetaDynamicResource:
		return utils.MetaResources
	case utils.MetaDynamicTrend:
		return utils.MetaTrends
	case utils.MetaDynamicRanking:
		return utils.MetaRankings
	case utils.MetaDynamicFilter:
		return utils.MetaFilters
	case utils.MetaDynamicRoute:
		return utils.MetaRoutes
	case utils.MetaDynamicRate:
		return utils.MetaRates
	case utils.MetaDynamicIP:
		return utils.MetaIPs
	case utils.MetaDynamicAction:
		return utils.MetaActions
	default:
		return utils.MetaNone
	}
}

// targetIDsFromFilters returns target IDs matched by *filters that are not
// already configured on the profile.
func (aS *ActionS) targetIDsFromFilters(ctx context.Context, profile *utils.ActionProfile,
	evNm utils.MapStorage, targetType string) (utils.StringSet, error) {
	var ids utils.StringSet
	var err error
	switch targetType {
	case utils.MetaThresholds:
		ids, err = aS.matchThresholdTargets(ctx, profile, evNm)
	default:
		return nil, nil
	}
	if err != nil || len(ids) == 0 {
		return ids, err
	}

	// Configured targets have already been scheduled, so remove them to avoid running twice.
	for id := range profile.Targets[targetType] {
		target := utils.NewTenantID(id)
		// Targets without a tenant prefix belong to profile.Tenant.
		if target.Tenant != "" && target.Tenant != profile.Tenant {
			continue
		}
		delete(ids, target.ID)
	}
	if len(ids) == 0 {
		return nil, nil
	}

	// Reset actions split tenant:ID at the first ':', so prefix the tenant
	// to keep IDs containing ':' intact.
	tntIDs := make(utils.StringSet, len(ids))
	for id := range ids {
		tntIDs.Add(utils.ConcatenatedKey(profile.Tenant, id))
	}
	return tntIDs, nil
}

// matchThresholdTargets returns the IDs of stored threshold profiles matching the target filters.
func (aS *ActionS) matchThresholdTargets(ctx context.Context, profile *utils.ActionProfile,
	evNm utils.MapStorage) (utils.StringSet, error) {
	filterIDs := profile.Targets[utils.MetaFilters].AsOrderedSlice()
	if len(filterIDs) == 0 {
		return nil, nil
	}
	db, _, err := aS.dm.DBConns().GetConn(utils.MetaThresholdProfiles)
	if err != nil {
		return nil, err
	}
	prefix := utils.ThresholdProfilePrefix + profile.Tenant + utils.ConcatenatedKeySep
	keys, err := db.GetKeysForPrefix(ctx, prefix, "")
	if err != nil {
		return nil, err
	}

	dp := &targetDP{
		DynamicDP: engine.NewDynamicDP(ctx, aS.cfg, profile.Tenant, evNm, aS.fltrS),
		prefix:    utils.MetaThresholds,
	}
	ids := make(utils.StringSet)
	for _, key := range keys {
		thresholdProfile, err := aS.dm.GetThresholdProfile(ctx, profile.Tenant, strings.TrimPrefix(key, prefix),
			true, true, utils.NonTransactional)
		if err == utils.ErrNotFound {
			// Profile may have been deleted after listing keys.
			continue
		}
		if err != nil {
			return nil, err
		}
		dp.target = thresholdProfile
		pass, err := aS.fltrS.PassWithDP(ctx, profile.Tenant, filterIDs, dp)
		if err != nil {
			return nil, err
		}
		if pass {
			ids.Add(thresholdProfile.ID)
		}
	}
	return ids, nil
}

// targetDP reads fields under prefix from target and everything else from DynamicDP
type targetDP struct {
	*engine.DynamicDP
	prefix string
	target utils.DataProvider
}

func (dp *targetDP) FieldAsInterface(fldPath []string) (any, error) {
	if len(fldPath) > 0 && fldPath[0] == dp.prefix {
		if len(fldPath) == 1 {
			return dp.target, nil
		}
		return dp.target.FieldAsInterface(fldPath[1:])
	}
	return dp.DynamicDP.FieldAsInterface(fldPath)
}

func (dp *targetDP) FieldAsString(fldPath []string) (string, error) {
	if len(fldPath) > 0 && fldPath[0] == dp.prefix {
		if len(fldPath) == 1 {
			return dp.target.String(), nil
		}
		return dp.target.FieldAsString(fldPath[1:])
	}
	return dp.DynamicDP.FieldAsString(fldPath)
}

func newScheduledActs(ctx context.Context, tenant, apID, trgTyp, trgID string,
	ignFilters bool, data utils.MapStorage, acts []actioner) (sActs *scheduledActs) {
	return &scheduledActs{
		tenant:     tenant,
		apID:       apID,
		trgTyp:     trgTyp,
		trgID:      trgID,
		ignFilters: ignFilters,
		data:       data,
		acts:       acts,
	}
}

// scheduledActs holds actions that run together, either directly or by cron.
type scheduledActs struct {
	tenant           string
	apID             string
	trgTyp           string
	trgID            string
	targetFromFilter bool
	ignFilters       bool
	data             utils.MapStorage
	acts             []actioner
}

// executeActions returns ErrPartiallyExecuted if any of the actions fail.
func (aS *ActionS) executeActions(ctx context.Context, sActs *scheduledActs) error {
	var partExec bool
	for _, act := range sActs.acts {
		//ctx, cancel := context.WithTimeout(s.ctx, act.cfg().TTL)
		startTime := time.Now()
		result, err := act.execute(ctx, sActs.data, sActs.trgID)
		endTime := time.Now()
		if err != nil {
			utils.Logger.Warning(fmt.Sprintf(
				"<%s> failed to execute action %q (tenant=%q, profile=%q, target=%q): %v",
				utils.ActionS, act.id(), sActs.tenant, sActs.apID, sActs.trgID, err))
			partExec = true
			continue
		}
		if err := aS.exportAction(ctx, sActs, act.cfg(), result, startTime, endTime); err != nil &&
			err.Error() != utils.ErrNotFound.Error() {
			// If we return the export error, *asap won't remove the target.
			utils.Logger.Warning(fmt.Sprintf(
				"<%s> failed to export action %q (tenant=%q, profile=%q, target=%q): %v",
				utils.ActionS, act.id(), sActs.tenant, sActs.apID, sActs.trgID, err))
		}
	}
	if partExec {
		return utils.ErrPartiallyExecuted
	}
	return nil
}

// exportAction sends an ActionExecuted event to EEs with the result, if any.
func (aS *ActionS) exportAction(ctx context.Context, sActs *scheduledActs, action *utils.APAction,
	result any, startTime, endTime time.Time) error {
	if slices.Contains(action.EeIDs, utils.MetaNone) {
		return nil
	}
	conns, err := engine.GetConnIDs(ctx, aS.cfg.ActionSCfg().Conns, utils.MetaEEs,
		sActs.tenant, sActs.data, nil, aS.fltrS)
	if err != nil || len(conns) == 0 {
		return err
	}
	event := map[string]any{
		utils.ActionProfileID: sActs.apID,
		utils.ActionID:        action.ID,
		utils.ActionType:      action.Type,
		utils.StartTime:       startTime,
		utils.EndTime:         endTime,
		utils.ProcessingTime:  endTime.Sub(startTime),
	}
	if result != nil {
		event[utils.ActionResult] = result
	}
	if sActs.trgTyp != utils.MetaNone {
		// For dynamic actions, use the scheduled target ID, not the profile ID in *template.
		event[utils.TargetType] = sActs.trgTyp
		event[utils.TargetID] = sActs.trgID
	}
	var reply map[string]map[string]any
	return aS.connMgr.Call(ctx, conns, utils.EeSv1ProcessEvent, &utils.CGREventWithEeIDs{
		EeIDs: action.EeIDs,
		CGREvent: &utils.CGREvent{
			Tenant: sActs.tenant,
			ID:     utils.GenUUID(),
			Event:  event,
			APIOpts: map[string]any{
				utils.MetaEventSource: utils.MetaActions,
				utils.MetaEventType:   utils.ActionExecuted,
			},
		},
	}, &reply)
}

// newActionersFromActions constructs multiple actioners out of APAction configurations
func newActionersFromActions(ctx context.Context, cgrEv *utils.CGREvent, cfg *config.CGRConfig, cache *engine.CacheS, fltrS *engine.FilterS, dm *engine.DataManager,
	connMgr *engine.ConnManager, aCfgs []*utils.APAction, tnt string) (acts []actioner, err error) {
	acts = make([]actioner, len(aCfgs))
	for i, aCfg := range aCfgs {
		if acts[i], err = newActioner(ctx, cgrEv, cfg, cache, fltrS, dm, connMgr, aCfg, tnt); err != nil {
			return nil, err
		}
	}
	return acts, nil
}

// newAction is the constructor to create actioner
func newActioner(ctx context.Context, cgrEv *utils.CGREvent, cfg *config.CGRConfig, cache *engine.CacheS, fltrS *engine.FilterS, dm *engine.DataManager,
	connMgr *engine.ConnManager, aCfg *utils.APAction, tnt string) (act actioner, err error) {
	switch aCfg.Type {
	case utils.MetaLog:
		return &actLog{aCfg}, nil
	case utils.MetaURLog:
		return &actURLog{cfg, cache, fltrS, connMgr, aCfg}, nil
	case utils.MetaHTTPPost:
		return newActHTTPPost(ctx, tnt, cgrEv, cache, fltrS, cfg, aCfg)
	case utils.MetaHTTP:
		return newActHTTP(ctx, tnt, cgrEv, cache, fltrS, cfg, aCfg)
	case utils.MetaExport:
		return &actExport{tnt, cfg, connMgr, fltrS, aCfg}, nil
	case utils.MetaResetStatQueue:
		return &actResetStat{tnt, cfg, connMgr, fltrS, aCfg}, nil
	case utils.MetaResetThreshold:
		return &actResetThreshold{tnt, cfg, fltrS, connMgr, aCfg}, nil
	case utils.MetaAddBalance:
		return &actSetBalance{cfg, connMgr, fltrS, aCfg, tnt, false}, nil
	case utils.MetaSetBalance:
		return &actSetBalance{cfg, connMgr, fltrS, aCfg, tnt, true}, nil
	case utils.MetaRemBalance:
		return &actRemBalance{cfg, connMgr, fltrS, aCfg, tnt}, nil
	case utils.MetaDynamicThreshold:
		return &actDynamicThreshold{cfg, connMgr, fltrS, aCfg, tnt, cgrEv}, nil
	case utils.MetaDynamicStats:
		return &actDynamicStats{cfg, connMgr, fltrS, aCfg, tnt, cgrEv}, nil
	case utils.MetaDynamicAttribute:
		return &actDynamicAttribute{cfg, connMgr, fltrS, aCfg, tnt, cgrEv}, nil
	case utils.MetaDynamicResource:
		return &actDynamicResource{cfg, connMgr, fltrS, aCfg, tnt, cgrEv}, nil
	case utils.MetaDynamicTrend:
		return &actDynamicTrend{cfg, connMgr, fltrS, aCfg, tnt, cgrEv}, nil
	case utils.MetaDynamicRanking:
		return &actDynamicRanking{cfg, connMgr, fltrS, aCfg, tnt, cgrEv}, nil
	case utils.MetaDynamicFilter:
		return &actDynamicFilter{cfg, connMgr, fltrS, aCfg, tnt, cgrEv}, nil
	case utils.MetaDynamicRoute:
		return &actDynamicRoute{cfg, connMgr, dm, fltrS, aCfg, tnt, cgrEv}, nil
	case utils.MetaDynamicRate:
		return &actDynamicRate{cfg, connMgr, fltrS, aCfg, tnt, cgrEv}, nil
	case utils.MetaDynamicIP:
		return &actDynamicIP{cfg, connMgr, fltrS, aCfg, tnt, cgrEv}, nil
	case utils.MetaDynamicAction:
		return &actDynamicAction{cfg, connMgr, fltrS, aCfg, tnt, cgrEv}, nil
	default:
		return nil, fmt.Errorf("unsupported action type: <%s>", aCfg.Type)

	}
}

// actioner is implemented by each action type
type actioner interface {
	id() string
	cfg() *utils.APAction
	execute(ctx context.Context, data utils.MapStorage, trgID string) (result any, err error)
}
