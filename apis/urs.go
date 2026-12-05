// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package apis

import (
	"context"
	"fmt"

	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/ers"
	"github.com/cgrates/cgrates/sessions"
	"github.com/cgrates/cgrates/utils"
)

// URFiltersFromReader used on GetURs
type URFiltersFromReader struct {
	Tenant    string
	FilterIDs []string       // Filter for URs
	ReaderID  string         // ReaderID where the URs will be read from (ERs ReaderID)
	APIOpts   map[string]any // options for pagination
}

// GetURs retrieves a list of URs matching the specified filters.
func (admS *AdminSv1) GetURs(ctx context.Context, args URFiltersFromReader, reply *[]map[string]*utils.CGREvent) error {
	if args.Tenant == utils.EmptyString {
		args.Tenant = admS.cfg.GeneralCfg().DefaultTenant
	}
	ersConns, err := engine.GetConnIDs(context.TODO(),
		admS.cfg.AdminSCfg().Conns, utils.MetaERs, args.Tenant, nil, nil,
		admS.fltrS)
	if err != nil {
		return err
	}

	ersReplies := new([]*sessions.V1ProcessEventReply)
	err = admS.connMgr.Call(context.TODO(), ersConns,
		utils.ErSv1ProcessReaderEvents, &ers.V1RunReaderParams{
			Tenant:   args.Tenant,
			ReaderID: args.ReaderID,
			Filters:  args.FilterIDs,
			APIOpts:  args.APIOpts,
		}, ersReplies)
	if err != nil {
		return err
	}

	for _, ersReply := range *ersReplies {
		if ersReply.UsageRecords != nil {
			*reply = append(*reply, ersReply.UsageRecords)
		}
	}
	return nil
}

// SetURs sets or overwrites URs
func (admS *AdminSv1) SetURs(ctx context.Context, args utils.CGREventsWithEeIDs, reply *[]map[string]map[string]any) (err error) {
	*reply = make([]map[string]map[string]any, 0)
	for _, arg := range args {
		if arg.Tenant == utils.EmptyString {
			arg.Tenant = admS.cfg.GeneralCfg().DefaultTenant
		}
		if arg.APIOpts == nil {
			arg.APIOpts = make(map[string]any)
		}
		arg.APIOpts[utils.MetaEventSource] = utils.MetaAdminS
		var eesConns []string
		eesConns, err = engine.GetConnIDs(context.TODO(),
			admS.cfg.AdminSCfg().Conns, utils.MetaEEs, arg.Tenant, nil, nil,
			admS.fltrS)
		if err != nil {
			utils.Logger.Warning(fmt.Sprintf("<AdminS> error <%v> while getting EEs conns before seting UR <%v>", err, arg))
			continue
		}
		var rply map[string]map[string]any
		if err = admS.connMgr.Call(ctx, eesConns, utils.EeSv1ProcessEvent, arg, &rply); err != nil {
			utils.Logger.Warning(fmt.Sprintf("<AdminS> error <%v> while seting UR <%v>", err, arg))
			continue
		}

		*reply = append(*reply, rply)
	}

	if err != nil {
		return utils.ErrPartiallyExecuted
	}
	return
}

// // RemoveURs removes URs matching the specified filters.
// func (admS *AdminSv1) RemoveURs(ctx context.Context, args *URFiltersFromExporter, reply *string) (err error) {
// 	if args.URFilters.Tenant == utils.EmptyString {
// 		args.URFilters.Tenant = admS.cfg.GeneralCfg().DefaultTenant
// 	}
// 	fltrs, err := engine.GetFilters(ctx, args.URFilters.FilterIDs, args.URFilters.Tenant, admS.dm)
// 	if err != nil {
// 		return fmt.Errorf("preparing filters failed: %w", err)
// 	}
// 	if err := admS.dm.RemoveURs(ctx, fltrs); err != nil {
// 		return fmt.Errorf("removing URs failed: %w", err)
// 	}
// 	*reply = utils.OK
// 	return
// }
