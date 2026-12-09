// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package agents

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/sessions"
	"github.com/cgrates/cgrates/utils"
)

func processRequest(ctx context.Context, reqProcessor *config.RequestProcessor,
	agReq *AgentRequest, agentName string, connMgr *engine.ConnManager,
	sessionsConns, statsConns, thConns []string,
	filterS *engine.FilterS) (_ bool, err error) {
	startTime := time.Now()
	if pass, err := filterS.Pass(ctx, agReq.Tenant,
		reqProcessor.Filters, agReq); err != nil || !pass {
		return pass, err

	}

	if err = agReq.SetFields(reqProcessor.RequestFields); err != nil {
		return
	}
	cgrEv := utils.NMAsCGREvent(agReq.CGRRequest, agReq.Tenant, utils.NestingSep, agReq.Opts)
	if cgrEv == nil {
		cgrEv = &utils.CGREvent{
			Tenant:  agReq.Tenant,
			ID:      utils.UUIDSha1Prefix(),
			Event:   make(map[string]any),
			APIOpts: agReq.Opts,
		}
	}
	var reqType string
	for _, typ := range []string{utils.MetaDryRun, utils.MetaSessionS, utils.MetaNone} {
		if reqProcessor.Flags.Has(typ) {
			reqType = typ
			break
		}
	}
	if reqProcessor.Flags.Has(utils.MetaLog) || reqType == utils.MetaDryRun {
		logPrefix := "LOG"
		if reqType == utils.MetaDryRun {
			logPrefix = "DRY_RUN"
		}
		utils.Logger.Info(
			fmt.Sprintf("<%s> %s, processorID: <%s>, %s request: %s",
				agentName, logPrefix, reqProcessor.ID, agentName[:len(agentName)-5], agReq.Request.String()))
		utils.Logger.Info(
			fmt.Sprintf("<%s> %s, processorID: <%s>, CGREvent: %s",
				agentName, logPrefix, reqProcessor.ID, utils.ToIJSON(cgrEv)))
	}

	replyState := utils.OK
	switch reqType {
	default:
		return false, fmt.Errorf("unknown request type: <%s>", reqType)
	case utils.MetaNone: // do nothing on CGRateS side
	case utils.MetaDryRun: // do nothing on CGRateS side, logging handled above

	case utils.MetaSessionS:
		cgrEv.APIOpts[utils.MetaEventSource] = agentName
		rply := new(sessions.V1ProcessEventReply)
		err = connMgr.Call(ctx, sessionsConns, utils.SessionSv1ProcessEvent,
			cgrEv, rply)
		if err != nil {
			return
		}
		agReq.setCGRReply(rply, err)
	}
	if err = agReq.SetFields(reqProcessor.ReplyFields); err != nil {
		return
	}
	endTime := time.Now()
	if reqProcessor.Flags.Has(utils.MetaLog) || reqType == utils.MetaDryRun {
		logPrefix := "LOG"
		if reqType == utils.MetaDryRun {
			logPrefix = "DRY_RUN"
		}
		utils.Logger.Info(
			fmt.Sprintf("<%s> %s, processorID: <%s>, %s reply: %s",
				agentName, logPrefix, reqProcessor.ID, agentName[:len(agentName)-5], agReq.Reply))
	}
	if reqProcessor.Flags.Has(utils.MetaDryRun) {
		return true, nil
	}

	var rawStatIDs, rawThIDs string
	switch agentName {
	case utils.DiameterAgent:
		rawStatIDs = reqProcessor.Flags.ParamValue(utils.MetaDAStats)
		rawThIDs = reqProcessor.Flags.ParamValue(utils.MetaDAThresholds)
	case utils.HTTPAgent:
		rawStatIDs = reqProcessor.Flags.ParamValue(utils.MetaHAStats)
		rawThIDs = reqProcessor.Flags.ParamValue(utils.MetaHAThresholds)
	case utils.DNSAgent:
		rawStatIDs = reqProcessor.Flags.ParamValue(utils.MetaDNSStats)
		rawThIDs = reqProcessor.Flags.ParamValue(utils.MetaDNSThresholds)
	}

	// Return early if nothing to process.
	if rawStatIDs == "" && rawThIDs == "" {
		return true, nil
	}

	ev := &utils.CGREvent{
		Tenant: cgrEv.Tenant,
		ID:     utils.GenUUID(),
		Event: map[string]any{
			utils.ReplyState:         replyState,
			utils.StartTime:          startTime,
			utils.EndTime:            endTime,
			utils.ProcessingTime:     endTime.Sub(startTime),
			utils.Source:             agentName,
			utils.RequestProcessorID: reqProcessor.ID,
		},
		APIOpts: map[string]any{
			utils.MetaEventType:   utils.EventPerformanceReport,
			utils.MetaEventSource: agentName,
		},
	}

	if rawStatIDs != "" {
		statIDs := strings.Split(rawStatIDs, utils.ANDSep)
		ev.APIOpts[utils.OptsStatsProfileIDs] = statIDs
		var reply []string
		if err := connMgr.Call(ctx, statsConns, utils.StatSv1ProcessEvent,
			ev, &reply); err != nil {
			return false, fmt.Errorf("failed to process %s event in %s: %v",
				agentName, utils.StatS, err)
		}
		// NOTE: ProfileIDs APIOpts key persists for the ThresholdS request,
		// although it would be ignored. Might want to delete it.
	}
	if rawThIDs != "" {
		thIDs := strings.Split(rawThIDs, utils.ANDSep)
		ev.APIOpts[utils.OptsThresholdProfileIDs] = thIDs
		var reply []string
		if err := connMgr.Call(ctx, thConns, utils.ThresholdSv1ProcessEvent,
			ev, &reply); err != nil {
			return false, fmt.Errorf("failed to process %s event in %s: %v",
				agentName, utils.ThresholdS, err)
		}
	}
	return true, nil
}

func processAgRequest(ctx context.Context, reqProcessor *config.RequestProcessor,
	agReq *AgentRequest, agentName string, connMgr *engine.ConnManager,
	sessionsConns []string, filterS *engine.FilterS) (_ bool, err error) {
	if pass, err := filterS.Pass(ctx, agReq.Tenant,
		reqProcessor.Filters, agReq); err != nil || !pass {
		return pass, err

	}
	if err = agReq.SetFields(reqProcessor.RequestFields); err != nil {
		return
	}
	cgrEv := utils.NMAsCGREvent(agReq.CGRRequest, agReq.Tenant, utils.NestingSep, agReq.Opts)
	if cgrEv == nil {
		cgrEv = &utils.CGREvent{
			Tenant:  agReq.Tenant,
			ID:      utils.UUIDSha1Prefix(),
			Event:   make(map[string]any),
			APIOpts: agReq.Opts,
		}
	}
	var reqType string
	for _, typ := range []string{utils.MetaDryRun, utils.MetaSessionS, utils.MetaNone} {
		if reqProcessor.Flags.Has(typ) {
			reqType = typ
			break
		}
	}
	if reqProcessor.Flags.Has(utils.MetaLog) || reqType == utils.MetaDryRun {
		logPrefix := "LOG"
		if reqType == utils.MetaDryRun {
			logPrefix = "DRY_RUN"
		}
		utils.Logger.Info(
			fmt.Sprintf("<%s> %s, processorID: <%s>, %s request: %s",
				agentName, logPrefix, reqProcessor.ID, agentName[:len(agentName)-5], agReq.Request.String()))
		utils.Logger.Info(
			fmt.Sprintf("<%s> %s, processorID: <%s>, CGREvent: %s",
				agentName, logPrefix, reqProcessor.ID, utils.ToIJSON(cgrEv)))
	}

	switch reqType {
	default:
		return false, fmt.Errorf("unknown request type: <%s>", reqType)
	case utils.MetaNone: // do nothing on CGRateS side
	case utils.MetaDryRun: // do nothing on CGRateS side, logging handled above

	case utils.MetaSessionS:
		cgrEv.APIOpts[utils.MetaEventSource] = agentName
		rply := new(sessions.V1ProcessEventReply)
		err = connMgr.Call(ctx, sessionsConns, utils.SessionSv1ProcessEvent,
			cgrEv, rply)
		if err != nil {
			return
		}
		agReq.setCGRReply(rply, err)
	}
	if err = agReq.SetFields(reqProcessor.ReplyFields); err != nil {
		return
	}
	if reqProcessor.Flags.Has(utils.MetaLog) || reqType == utils.MetaDryRun {
		logPrefix := "LOG"
		if reqType == utils.MetaDryRun {
			logPrefix = "DRY_RUN"
		}
		utils.Logger.Info(
			fmt.Sprintf("<%s> %s, processorID: <%s>, %s reply: %s",
				agentName, logPrefix, reqProcessor.ID, agentName[:len(agentName)-5], agReq.Reply))
	}
	return true, nil
}
