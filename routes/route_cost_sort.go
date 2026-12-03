// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package routes

import (
	"context"
	"fmt"
	"slices"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

func populateCostForRoutes(ctx context.Context, cfg *config.CGRConfig, connMgr *engine.ConnManager,
	fltrS *engine.FilterS, routes map[string]*RouteWithWeight, ev *utils.CGREvent,
	extraOpts *optsGetRoutes) (sortedRoutes []*utils.SortedRoute, err error) {
	rateSConns, err := engine.GetConnIDs(ctx, cfg.RouteSCfg().Conns, utils.MetaRates, ev.Tenant, ev.AsDataProvider(), nil, fltrS)
	if err != nil {
		return nil, err
	}
	if len(rateSConns) == 0 {
		return nil, utils.NewErrMandatoryIeMissing("connIDs")
	}
	var usage *utils.Decimal
	if usage, err = engine.GetDecimalOpts(ctx, ev.Tenant, ev.AsDataProvider(), nil, fltrS, cfg.RouteSCfg().Opts.Usage,
		utils.OptsRoutesUsage, utils.MetaUsage); err != nil {
		return
	}
	ev.APIOpts[utils.MetaUsage] = usage
	ev.APIOpts[utils.MetaEventSource] = utils.MetaRoutes
	sortedRoutes = make([]*utils.SortedRoute, 0, len(routes))
	for _, route := range routes {
		if len(route.RateProfileIDs) == 0 && len(route.AccountIDs) == 0 {
			utils.Logger.Warning(
				fmt.Sprintf("<%s> supplier: <%s> - empty RateProfileIDs or AccountIDs",
					utils.RouteS, route.ID))
			return nil, utils.NewErrMandatoryIeMissing("RateProfileIDs or AccountIDs")
		}
		srtRoute := &utils.SortedRoute{
			RouteID: route.ID,
			SortingData: map[string]any{
				utils.Weight: route.Weight,
			},
			RouteParameters: route.RouteParameters,
		}
		srtRoute.SetSortingDataDecimal(map[string]*utils.Decimal{utils.Weight: utils.NewDecimalFromFloat64(route.Weight)})
		if route.blocker {
			srtRoute.SortingData[utils.Blocker] = true
		}
		var cost *utils.Decimal
		var acctSConns []string
		acctSConns, err = engine.GetConnIDs(ctx, cfg.RouteSCfg().Conns, utils.MetaAccounts, ev.Tenant, ev.AsDataProvider(), nil, fltrS)
		if err != nil {
			return nil, err
		}
		if len(route.AccountIDs) != 0 { // query AccountS for cost

			var acntCost utils.EventCharges
			ev.APIOpts[utils.OptsAccountsProfileIDs] = slices.Clone(route.AccountIDs)
			if err = connMgr.Call(ctx, acctSConns,
				utils.AccountSv1MaxAbstracts, ev, &acntCost); err != nil {
				if extraOpts.ignoreErrors {
					utils.Logger.Warning(
						fmt.Sprintf("<%s> ignoring route with ID: %s, err: %s",
							utils.RouteS, route.ID, err.Error()))
					err = nil
					continue
				}
				err = utils.NewErrAccountS(err)
				return
			}
			if acntCost.Concretes != nil {
				cost = acntCost.Concretes
				if costFloat64, _ := cost.Float64(); extraOpts.maxCost != 0 && costFloat64 > extraOpts.maxCost {
					continue
				}
			}
			acntIDs := make([]string, 0, len(acntCost.Accounts))
			for acntID := range acntCost.Accounts {
				acntIDs = append(acntIDs, acntID)
			}
			srtRoute.SortingData[utils.AccountIDs] = acntIDs
		} else { // query RateS for cost
			ev.APIOpts[utils.OptsRatesProfileIDs] = slices.Clone(route.RateProfileIDs)
			var rpCost utils.RateProfileCost
			if err = connMgr.Call(ctx, rateSConns,
				utils.RateSv1CostForEvent, ev, &rpCost); err != nil {
				if extraOpts.ignoreErrors {
					utils.Logger.Warning(
						fmt.Sprintf("<%s> ignoring route with ID: %s, err: %s",
							utils.RouteS, route.ID, err.Error()))
					err = nil
					continue
				}
				err = utils.NewErrRateS(err)
				return
			}
			cost = rpCost.Cost
			if costFloat64, _ := cost.Float64(); extraOpts.maxCost != 0 && costFloat64 > extraOpts.maxCost {
				continue
			}
			srtRoute.SortingData[utils.RateProfileID] = rpCost.ID
		}
		if cost != nil {
			srtRoute.AddToSortingDataDecimalMap(utils.Cost, cost)
		}
		srtRoute.SortingData[utils.Cost] = cost
		var pass bool
		if pass, err = routeLazyPass(ctx, route.lazyCheckRules, ev, srtRoute.SortingData,
			cfg, fltrS); err != nil {
			return
		} else if pass {
			sortedRoutes = append(sortedRoutes, srtRoute)
		}
	}
	return
}

func NewHighestCostSorter(cfg *config.CGRConfig, connMgr *engine.ConnManager, fltrS *engine.FilterS) *HightCostSorter {
	return &HightCostSorter{cfg: cfg, connMgr: connMgr, fltrS: fltrS}
}

// HightCostSorter sorts routes based on their cost
type HightCostSorter struct {
	cfg     *config.CGRConfig
	connMgr *engine.ConnManager
	fltrS   *engine.FilterS
}

func (hcs *HightCostSorter) SortRoutes(ctx context.Context, prflID string, routes map[string]*RouteWithWeight,
	ev *utils.CGREvent, extraOpts *optsGetRoutes) (sortedRoutes *utils.SortedRoutes, err error) {
	var sRoutes []*utils.SortedRoute
	if sRoutes, err = populateCostForRoutes(ctx, hcs.cfg, hcs.connMgr, hcs.fltrS, routes, ev, extraOpts); err != nil {
		return
	}

	sortedRoutes = &utils.SortedRoutes{
		ProfileID: prflID,
		Sorting:   utils.MetaHC,
		Routes:    sRoutes,
	}
	sortedRoutes.SortHighestCost()
	return
}

func NewLeastCostSorter(cfg *config.CGRConfig, connMgr *engine.ConnManager, fltrS *engine.FilterS) *LeastCostSorter {
	return &LeastCostSorter{cfg: cfg, connMgr: connMgr, fltrS: fltrS}
}

// LeastCostSorter sorts routes based on their cost
type LeastCostSorter struct {
	cfg     *config.CGRConfig
	connMgr *engine.ConnManager
	fltrS   *engine.FilterS
}

func (lcs *LeastCostSorter) SortRoutes(ctx context.Context, prflID string, routes map[string]*RouteWithWeight,
	ev *utils.CGREvent, extraOpts *optsGetRoutes) (sortedRoutes *utils.SortedRoutes, err error) {
	var sRoutes []*utils.SortedRoute
	if sRoutes, err = populateCostForRoutes(ctx, lcs.cfg, lcs.connMgr, lcs.fltrS, routes, ev, extraOpts); err != nil {
		return
	}
	sortedRoutes = &utils.SortedRoutes{
		ProfileID: prflID,
		Sorting:   utils.MetaLC,
		Routes:    sRoutes,
	}
	sortedRoutes.SortLeastCost()
	return
}
