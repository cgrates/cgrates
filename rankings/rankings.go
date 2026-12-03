// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package rankings

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
	"github.com/cgrates/cron"
)

// RankingS implements the logic for processing and managing rankings based on stat metrics.
type RankingS struct {
	dm      *engine.DataManager
	cache   *engine.CacheS
	connMgr *engine.ConnManager
	fltrS   *engine.FilterS
	cgrcfg  *config.CGRConfig

	crn            *cron.Cron                         // cron reference
	crnRQsMux      *sync.RWMutex                      // protects the crnTQs
	crnRQs         map[string]map[string]cron.EntryID // save the EntryIDs for rankingQueries so we can reschedule them when needed
	sRksMux        sync.RWMutex                       // protects storedRankings
	storedRankings utils.StringSet                    // keep a record of RankingS which need saving, map[rankingTenanrkID]bool
	storingStopped chan struct{}                      // signal back that the operations were stopped
	rankingStop    chan struct{}                      // signal to stop all operations
}

// NewRankingS creates a new RankingS service.
func NewRankingS(dm *engine.DataManager,
	cache *engine.CacheS,
	connMgr *engine.ConnManager,
	filterS *engine.FilterS,
	cgrcfg *config.CGRConfig) *RankingS {
	return &RankingS{
		dm:             dm,
		cache:          cache,
		connMgr:        connMgr,
		fltrS:          filterS,
		cgrcfg:         cgrcfg,
		crn:            cron.New(),
		crnRQsMux:      new(sync.RWMutex),
		crnRQs:         make(map[string]map[string]cron.EntryID),
		storedRankings: make(utils.StringSet),
		storingStopped: make(chan struct{}),
		rankingStop:    make(chan struct{}),
	}
}

// computeRanking queries stats and builds the Ranking based on RankingProfile configuration.
// Called by Cron service at scheduled intervals.
func (rkS *RankingS) computeRanking(ctx context.Context, rkP *utils.RankingProfile) {
	rk, err := rkS.dm.GetRanking(ctx, rkP.Tenant, rkP.ID, true, true, utils.NonTransactional)
	if err != nil {
		utils.Logger.Warning(
			fmt.Sprintf(
				"<%s> querying RankingProfile with ID: <%s:%s> dm error: <%s>",
				utils.RankingS, rkP.Tenant, rkP.ID, err.Error()))
		return
	}
	rk.Lock()
	defer rk.Unlock()
	if rk.Config() == nil {
		rk.SetConfig(rkP)
	}
	rk.LastUpdate = time.Now()
	rk.Metrics = make(map[string]map[string]float64) // reset previous values
	rk.SortedStatIDs = make([]string, 0)
	statConns, err := engine.GetConnIDs(ctx, rkS.cgrcfg.RankingSCfg().Conns, utils.MetaStats, rk.Tenant, rkP, nil, rkS.fltrS)
	if err != nil {
		return
	}
	for _, statID := range rkP.StatIDs {
		var floatMetrics map[string]float64
		if err := rkS.connMgr.Call(context.Background(), statConns,
			utils.StatSv1GetQueueFloatMetrics,
			&utils.TenantIDWithAPIOpts{
				TenantID: &utils.TenantID{Tenant: rkP.Tenant, ID: statID},
				APIOpts:  map[string]any{utils.MetaEventSource: utils.MetaRankings},
			},
			&floatMetrics); err != nil {
			utils.Logger.Warning(
				fmt.Sprintf(
					"<%s> computing Ranking with ID: <%s:%s> for Stats <%s> error: <%s>",
					utils.RankingS, rkP.Tenant, rkP.ID, statID, err.Error()))
			return
		}
		if len(rk.MetricIDs()) != 0 {
			for metricID := range floatMetrics {
				if _, has := rk.MetricIDs()[statID]; !has {
					delete(floatMetrics, metricID)
				}
			}
		}

		if len(floatMetrics) != 0 {
			rk.Metrics[statID] = make(map[string]float64)
		}
		for metricID, val := range floatMetrics {
			rk.Metrics[statID][metricID] = val
		}
	}
	if rk.SortedStatIDs, err = utils.RankingSortStats(rkP.Sorting,
		rkP.SortingParameters, rk.Metrics); err != nil {
		utils.Logger.Warning(
			fmt.Sprintf(
				"<%s> sorting stats for Ranking with ID: <%s:%s> error: <%s>",
				utils.RankingS, rkP.Tenant, rkP.ID, err.Error()))
		return
	}
	if err = rkS.storeRanking(ctx, rk); err != nil {
		utils.Logger.Warning(
			fmt.Sprintf(
				"<%s> storing Ranking with ID: <%s:%s> DM error: <%s>",
				utils.RankingS, rkP.Tenant, rkP.ID, err.Error()))
		return
	}
	if err := rkS.processThresholds(rk); err != nil {
		utils.Logger.Warning(
			fmt.Sprintf(
				"<%s> Ranking with id <%s:%s> error: <%s> with ThresholdS",
				utils.RankingS, rkP.Tenant, rkP.ID, err.Error()))
	}
	if err := rkS.processEEs(rk); err != nil {
		utils.Logger.Warning(
			fmt.Sprintf(
				"<%s> Trend with id <%s:%s> error: <%s> with EEs",
				utils.RankingS, rkP.Tenant, rkP.ID, err.Error()))
	}
}

// processThresholds sends the computed ranking to ThresholdS.
func (rkS *RankingS) processThresholds(rk *utils.Ranking) (err error) {
	if len(rk.SortedStatIDs) == 0 {
		return
	}
	threshConns, err := engine.GetConnIDs(context.TODO(), rkS.cgrcfg.RankingSCfg().Conns, utils.MetaThresholds, rk.Tenant, rk.Config(), nil, rkS.fltrS)
	if len(threshConns) == 0 {
		return
	}
	opts := map[string]any{
		utils.MetaEventType:   utils.RankingUpdate,
		utils.MetaEventSource: utils.MetaRankings,
	}
	var thIDs []string
	if len(rk.Config().ThresholdIDs) != 0 {
		if len(rk.Config().ThresholdIDs) == 1 &&
			rk.Config().ThresholdIDs[0] == utils.MetaNone {
			return
		}
		thIDs = make([]string, len(rk.Config().ThresholdIDs))
		copy(thIDs, rk.Config().ThresholdIDs)
	}
	opts[utils.OptsThresholdProfileIDs] = thIDs
	sortedStatIDs := make([]string, len(rk.SortedStatIDs))
	copy(sortedStatIDs, rk.SortedStatIDs)
	ev := &utils.CGREvent{
		Tenant:  rk.Tenant,
		ID:      utils.GenUUID(),
		APIOpts: opts,
		Event: map[string]any{
			utils.RankingID:     rk.ID,
			utils.LastUpdate:    rk.LastUpdate,
			utils.SortedStatIDs: sortedStatIDs,
		},
	}
	var withErrs bool
	var rkIDs []string
	if err := rkS.connMgr.Call(context.TODO(), threshConns,
		utils.ThresholdSv1ProcessEvent, ev, &rkIDs); err != nil &&
		(len(thIDs) != 0 || err.Error() != utils.ErrNotFound.Error()) {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> error: %s processing event %+v with ThresholdS.", utils.RankingS, err.Error(), ev))
		withErrs = true
	}
	if withErrs {
		err = utils.ErrPartiallyExecuted
	}
	return
}

// processEEs sends the computed ranking to EEs.
func (rkS *RankingS) processEEs(rk *utils.Ranking) (err error) {
	if len(rk.SortedStatIDs) == 0 {
		return
	}
	eesConns, err := engine.GetConnIDs(context.TODO(), rkS.cgrcfg.RankingSCfg().Conns, utils.MetaEEs, rk.Tenant, rk.Config(), nil, rkS.fltrS)
	if len(eesConns) == 0 {
		return
	}
	opts := map[string]any{
		utils.MetaEventType:   utils.RankingUpdate,
		utils.MetaEventSource: utils.MetaRankings,
	}
	sortedStatIDs := make([]string, len(rk.SortedStatIDs))
	copy(sortedStatIDs, rk.SortedStatIDs)
	ev := &utils.CGREvent{
		Tenant:  rk.Tenant,
		ID:      utils.GenUUID(),
		APIOpts: opts,
		Event: map[string]any{
			utils.RankingID:     rk.ID,
			utils.LastUpdate:    rk.LastUpdate,
			utils.SortedStatIDs: sortedStatIDs,
		},
	}
	var withErrs bool
	var reply map[string]map[string]any
	if err := rkS.connMgr.Call(context.TODO(), eesConns,
		utils.EeSv1ProcessEvent, ev, &reply); err != nil &&
		err.Error() != utils.ErrNotFound.Error() {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> error: %q processing event %+v with EEs.", utils.RankingS, err.Error(), ev))
		withErrs = true
	}
	if withErrs {
		err = utils.ErrPartiallyExecuted
	}
	return
}

// storeRanking stores or schedules the ranking for storage based on "storeInterval".
func (rkS *RankingS) storeRanking(ctx context.Context, rk *utils.Ranking) (err error) {
	if rkS.cgrcfg.RankingSCfg().StoreInterval == 0 {
		return
	}
	if rkS.cgrcfg.RankingSCfg().StoreInterval == -1 {
		return rkS.dm.SetRanking(ctx, rk)
	}
	// schedule the asynchronous save, relies for Ranking to be in cache
	rkS.sRksMux.Lock()
	rkS.storedRankings.Add(rk.Config().TenantID())
	rkS.sRksMux.Unlock()
	return
}

// storeRankings stores modified rankings from cache in DB
// Reschedules failed ranking IDs for next storage cycle.
// This function is safe for concurrent use.
func (rkS *RankingS) storeRankings(ctx context.Context) {
	var failedRkIDs []string
	for {
		rkS.sRksMux.Lock()
		rkID := rkS.storedRankings.GetOne()
		if rkID != utils.EmptyString {
			rkS.storedRankings.Remove(rkID)
		}
		rkS.sRksMux.Unlock()
		if rkID == utils.EmptyString {
			break // no more keys, backup completed
		}
		rkIf, ok := rkS.cache.Get(utils.CacheRankings, rkID)
		if !ok || rkIf == nil {
			utils.Logger.Warning(
				fmt.Sprintf("<%s> failed retrieving from cache Ranking with ID: %q",
					utils.RankingS, rkID))
			failedRkIDs = append(failedRkIDs, rkID) // record failure so we can schedule it for next backup
			continue
		}
		rk := rkIf.(*utils.Ranking)
		rk.RLock()
		if err := rkS.dm.SetRanking(ctx, rk); err != nil {
			utils.Logger.Warning(
				fmt.Sprintf("<%s> failed storing Trend with ID: %q, err: %q",
					utils.RankingS, rkID, err))
			failedRkIDs = append(failedRkIDs, rkID) // record failure so we can schedule it for next backup
		}
		rk.RUnlock()
		// randomize the CPU load and give up thread control
		runtime.Gosched()
	}
	if len(failedRkIDs) != 0 { // there were errors on save, schedule the keys for next backup
		rkS.sRksMux.Lock()
		rkS.storedRankings.AddSlice(failedRkIDs)
		rkS.sRksMux.Unlock()
	}
}

// asyncStoreRankings runs as a background process that periodically calls storeRankings.
func (rkS *RankingS) asyncStoreRankings(ctx context.Context) {
	storeInterval := rkS.cgrcfg.RankingSCfg().StoreInterval
	if storeInterval <= 0 {
		close(rkS.storingStopped)
		return
	}
	for {
		rkS.storeRankings(ctx)
		select {
		case <-rkS.rankingStop:
			close(rkS.storingStopped)
			return
		case <-time.After(storeInterval): // continue to another storing loop
		}
	}
}

// StartRankingS activates the Cron service with scheduled ranking queries.
func (rkS *RankingS) StartRankingS(ctx context.Context) (err error) {
	if err = rkS.scheduleAutomaticQueries(ctx); err != nil {
		return
	}
	rkS.crn.Start()
	go rkS.asyncStoreRankings(ctx)
	return
}

// StopRankingS gracefully shuts down Cron tasks and ranking operations.
func (rkS *RankingS) StopRankingS() {
	timeEnd := time.Now().Add(rkS.cgrcfg.CoreSCfg().ShutdownTimeout)

	ctx := rkS.crn.Stop()
	close(rkS.rankingStop)

	// Wait for cron
	select {
	case <-ctx.Done():
	case <-time.After(time.Until(timeEnd)):
		utils.Logger.Warning(
			fmt.Sprintf(
				"<%s> timeout waiting for Cron to finish",
				utils.RankingS))
		return
	}
	// Wait for backup and other operations
	select {
	case <-rkS.storingStopped:
	case <-time.After(time.Until(timeEnd)):
		utils.Logger.Warning(
			fmt.Sprintf(
				"<%s> timeout waiting for RankingS to finish",
				utils.RankingS))
		return
	}
}

// Reload restarts ranking services with updated configuration.
func (rkS *RankingS) Reload(ctx context.Context) {
	crnCtx := rkS.crn.Stop()
	close(rkS.rankingStop)
	<-crnCtx.Done()
	<-rkS.storingStopped
	rkS.rankingStop = make(chan struct{})
	rkS.storingStopped = make(chan struct{})
	rkS.crn.Start()
	go rkS.asyncStoreRankings(ctx)
}

// scheduleAutomaticQueries schedules initial ranking queries based on configuration.
func (rkS *RankingS) scheduleAutomaticQueries(ctx context.Context) error {
	schedData := make(map[string][]string)
	for k, v := range rkS.cgrcfg.RankingSCfg().ScheduledIDs {
		schedData[k] = v
	}
	var tnts []string
	if len(schedData) == 0 {
		tnts = make([]string, 0)
	}
	for tnt, rkIDs := range schedData {
		if len(rkIDs) == 0 {
			tnts = append(tnts, tnt)
		}
	}
	if tnts != nil {
		qrydData, err := rkS.dm.GetRankingProfileIDs(ctx, tnts)
		if err != nil {
			return err
		}
		for tnt, ids := range qrydData {
			schedData[tnt] = ids
		}
	}
	for tnt, rkIDs := range schedData {
		if _, err := rkS.scheduleRankingQueries(ctx, tnt, rkIDs); err != nil {
			return err
		}
	}
	return nil
}

// scheduleRankingQueries schedules or reschedules specific ranking queries.
// Safe for concurrent use.
func (rkS *RankingS) scheduleRankingQueries(ctx context.Context,
	tnt string, rkIDs []string) (scheduled int, err error) {
	var partial bool
	rkS.crnRQsMux.Lock()
	if _, has := rkS.crnRQs[tnt]; !has {
		rkS.crnRQs[tnt] = make(map[string]cron.EntryID)
	}
	rkS.crnRQsMux.Unlock()
	for _, rkID := range rkIDs {
		rkS.crnRQsMux.RLock()
		if entryID, has := rkS.crnRQs[tnt][rkID]; has {
			rkS.crn.Remove(entryID) // deschedule the query
		}
		rkS.crnRQsMux.RUnlock()
		if rkP, err := rkS.dm.GetRankingProfile(ctx, tnt, rkID, true, true, utils.NonTransactional); err != nil {
			utils.Logger.Warning(
				fmt.Sprintf(
					"<%s> failed retrieving RankingProfile with id: <%s:%s> for scheduling, error: <%s>",
					utils.RankingS, tnt, rkID, err.Error()))
			partial = true
		} else if entryID, err := rkS.crn.AddFunc(rkP.Schedule,
			func() { rkS.computeRanking(ctx, rkP.Clone()) }); err != nil {
			utils.Logger.Warning(
				fmt.Sprintf(
					"<%s> scheduling RankingProfile <%s:%s>, error: <%s>",
					utils.RankingS, tnt, rkID, err.Error()))
			partial = true
		} else { // log the entry ID for debugging
			rkS.crnRQsMux.Lock()
			rkS.crnRQs[rkP.Tenant][rkP.ID] = entryID
			rkS.crnRQsMux.Unlock()
			scheduled++
		}
	}
	if partial {
		return 0, utils.ErrPartiallyExecuted
	}
	return
}
