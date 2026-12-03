// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package routes

import (
	"context"
	"fmt"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

func populateResourcesForRoutes(ctx context.Context, cfg *config.CGRConfig,
	connMgr *engine.ConnManager, fltrS *engine.FilterS, routes map[string]*RouteWithWeight,
	ev *utils.CGREvent, extraOpts *optsGetRoutes) (sortedRoutes []*utils.SortedRoute, err error) {
	resSConns, err := engine.GetConnIDs(ctx, cfg.RouteSCfg().Conns, utils.MetaResources, ev.Tenant, ev.AsDataProvider(), nil, fltrS)
	if err != nil {
		return nil, err
	}
	if len(resSConns) == 0 {
		return nil, utils.NewErrMandatoryIeMissing("connIDs")
	}
	sortedRoutes = make([]*utils.SortedRoute, 0, len(routes))
	for _, route := range routes {
		if len(route.ResourceIDs) == 0 {
			utils.Logger.Warning(
				fmt.Sprintf("<%s> supplier: <%s> - empty ResourceIDs",
					utils.RouteS, route.ID))
			return nil, utils.NewErrMandatoryIeMissing("ResourceIDs")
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
		var tUsage float64
		for _, resID := range route.ResourceIDs {
			var res utils.Resource
			if err = connMgr.Call(ctx, resSConns, utils.ResourceSv1GetResource,
				&utils.TenantIDWithAPIOpts{
					TenantID: &utils.TenantID{Tenant: ev.Tenant, ID: resID},
					APIOpts:  map[string]any{utils.MetaEventSource: utils.MetaRoutes},
				}, &res); err != nil && err.Error() != utils.ErrNotFound.Error() {
				utils.Logger.Warning(
					fmt.Sprintf("<%s> error: %s getting resource for ID : %s", utils.RouteS, err.Error(), resID))
				err = nil
				continue
			}
			tUsage += res.TotalUsage()
		}
		srtRoute.SortingData[utils.ResourceUsageStr] = tUsage
		srtRoute.AddToSortingDataDecimalMap(utils.ResourceUsageStr, utils.NewDecimalFromFloat64(tUsage))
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

func NewResourceAscendetSorter(cfg *config.CGRConfig, connMgr *engine.ConnManager, fltrS *engine.FilterS) *ResourceAscendentSorter {
	return &ResourceAscendentSorter{cfg: cfg, connMgr: connMgr, fltrS: fltrS}
}

// ResourceAscendentSorter orders ascendent routes based on their Resource Usage
type ResourceAscendentSorter struct {
	cfg     *config.CGRConfig
	connMgr *engine.ConnManager
	fltrS   *engine.FilterS
}

func (ws *ResourceAscendentSorter) SortRoutes(ctx context.Context, prflID string,
	routes map[string]*RouteWithWeight, ev *utils.CGREvent, extraOpts *optsGetRoutes) (sortedRoutes *utils.SortedRoutes, err error) {
	var sRoutes []*utils.SortedRoute
	if sRoutes, err = populateResourcesForRoutes(ctx, ws.cfg, ws.connMgr, ws.fltrS, routes, ev, extraOpts); err != nil {
		return
	}
	sortedRoutes = &utils.SortedRoutes{
		ProfileID: prflID,
		Sorting:   utils.MetaReas,
		Routes:    sRoutes,
	}
	sortedRoutes.SortResourceAscendent()
	return
}

func NewResourceDescendentSorter(cfg *config.CGRConfig, connMgr *engine.ConnManager, fltrS *engine.FilterS) *ResourceDescendentSorter {
	return &ResourceDescendentSorter{cfg: cfg, connMgr: connMgr, fltrS: fltrS}
}

// ResourceDescendentSorter orders suppliers based on their Resource Usage
type ResourceDescendentSorter struct {
	cfg     *config.CGRConfig
	connMgr *engine.ConnManager
	fltrS   *engine.FilterS
}

func (ws *ResourceDescendentSorter) SortRoutes(ctx context.Context, prflID string,
	routes map[string]*RouteWithWeight, ev *utils.CGREvent, extraOpts *optsGetRoutes) (sortedRoutes *utils.SortedRoutes, err error) {
	var sRoutes []*utils.SortedRoute
	if sRoutes, err = populateResourcesForRoutes(ctx, ws.cfg, ws.connMgr, ws.fltrS, routes, ev, extraOpts); err != nil {
		return
	}
	sortedRoutes = &utils.SortedRoutes{
		ProfileID: prflID,
		Sorting:   utils.MetaReds,
		Routes:    sRoutes,
	}
	sortedRoutes.SortResourceDescendent()
	return
}
