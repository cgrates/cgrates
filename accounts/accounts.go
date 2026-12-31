// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"cmp"
	"context"
	"slices"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

// NewAccountS instantiates the AccountS
func NewAccountS(cfg *config.CGRConfig, fltrS *engine.FilterS,
	connMgr *engine.ConnManager, dm *engine.DataManager) *AccountS {
	return &AccountS{cfg, fltrS, connMgr, dm}
}

// AccountS operates Accounts
type AccountS struct {
	cfg     *config.CGRConfig
	fltrS   *engine.FilterS
	connMgr *engine.ConnManager
	dm      *engine.DataManager
}

// matchingAccountsForEvent returns the matched Accounts for the given event.
func (aS *AccountS) matchingAccountsForEvent(ctx context.Context, tnt string, cgrEv *utils.CGREvent,
	accIDs []string, ignoreFilters bool) ([]*utils.Account, error) {
	evNm := utils.MapStorage{
		utils.MetaReq:  cgrEv.Event,
		utils.MetaOpts: cgrEv.APIOpts,
	}
	if len(accIDs) == 0 {
		ignoreFilters = false
		var err error
		if accIDs, err = aS.matchingAccountIDsForEvent(ctx, tnt, evNm); err != nil {
			return nil, err
		}
	}
	accs := make([]*utils.Account, 0, len(accIDs))
	weights := make(map[string]float64)
	for _, accID := range accIDs {
		acc, weight, err := aS.matchingAccountForEvent(ctx, tnt, cgrEv, evNm, accID, ignoreFilters)
		if err != nil {
			return nil, err
		}
		if acc == nil {
			continue
		}
		weights[acc.ID] = weight
		accs = append(accs, acc)
	}
	if len(accs) == 0 {
		return nil, utils.ErrNotFound
	}

	// Sort by weight (higher values first).
	slices.SortFunc(accs, func(a, b *utils.Account) int {
		return cmp.Compare(weights[b.ID], weights[a.ID])
	})
	return accs, nil
}

// matchingLockedAccountsForEvent returns matched Accounts and an unlock function.
func (aS *AccountS) matchingLockedAccountsForEvent(ctx context.Context, tnt string, cgrEv *utils.CGREvent,
	accIDs []string, ignoreFilters bool) ([]*utils.Account, func(), error) {
	evNm := utils.MapStorage{
		utils.MetaReq:  cgrEv.Event,
		utils.MetaOpts: cgrEv.APIOpts,
	}
	if len(accIDs) == 0 {
		ignoreFilters = false
		var err error
		if accIDs, err = aS.matchingAccountIDsForEvent(ctx, tnt, evNm); err != nil {
			return nil, nil, err
		}
	}
	accIDs = slices.Clone(accIDs)
	slices.Sort(accIDs)
	accIDs = slices.Compact(accIDs)

	accs := make([]*utils.Account, 0, len(accIDs))
	unlocks := make([]func(), 0, len(accIDs))
	unlockAll := func() {
		for _, unlock := range unlocks {
			unlock()
		}
	}
	weights := make(map[string]float64)
	for _, accID := range accIDs {
		unlock := aS.dm.Lock(utils.ConcatenatedKey(utils.CacheAccounts, tnt, accID))
		acc, weight, err := aS.matchingAccountForEvent(ctx, tnt, cgrEv, evNm, accID, ignoreFilters)
		if err != nil {
			unlock()
			unlockAll()
			return nil, nil, err
		}
		if acc == nil {
			unlock()
			continue
		}
		weights[acc.ID] = weight
		accs = append(accs, acc)
		unlocks = append(unlocks, unlock)
	}
	if len(accs) == 0 {
		return nil, nil, utils.ErrNotFound
	}

	// Sort by weight (higher values first).
	slices.SortFunc(accs, func(a, b *utils.Account) int {
		return cmp.Compare(weights[b.ID], weights[a.ID])
	})
	return accs, unlockAll, nil
}

func (aS *AccountS) matchingAccountIDsForEvent(ctx context.Context, tnt string,
	evNm utils.MapStorage) ([]string, error) {
	accIDs, err := engine.MatchingItemIDsForEvent(
		ctx,
		evNm,
		aS.cfg.AccountSCfg().StringIndexedFields,
		aS.cfg.AccountSCfg().PrefixIndexedFields,
		aS.cfg.AccountSCfg().SuffixIndexedFields,
		aS.cfg.AccountSCfg().ExistsIndexedFields,
		aS.cfg.AccountSCfg().NotExistsIndexedFields,
		aS.dm,
		utils.CacheAccountsFilterIndexes,
		tnt,
		aS.cfg.AccountSCfg().IndexedSelects,
		aS.cfg.AccountSCfg().NestedFields,
	)
	if err != nil {
		return nil, err
	}
	return accIDs.AsSlice(), nil
}

func (aS *AccountS) matchingAccountForEvent(ctx context.Context, tnt string, cgrEv *utils.CGREvent,
	evNm utils.MapStorage, accID string, ignoreFilters bool) (*utils.Account, float64, error) {
	acc, err := aS.dm.GetAccount(ctx, tnt, accID)
	if err != nil {
		if err == utils.ErrNotFound {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	if !ignoreFilters {
		pass, err := aS.fltrS.Pass(ctx, tnt, acc.FilterIDs, evNm)
		if err != nil {
			return nil, 0, err
		}
		if !pass {
			return nil, 0, nil
		}
	}
	weight, err := engine.WeightFromDynamics(ctx, acc.Weights, aS.fltrS, cgrEv.Tenant, evNm)
	if err != nil {
		return nil, 0, err
	}
	return acc, weight, nil
}

// accountsDebit will debit an usage out of multiple accounts
// concretes parameter limits the debits to concrete only balances
// store is used for simulate only or complete debit
func (aS *AccountS) accountsDebit(ctx context.Context, acnts []*utils.Account,
	cgrEv *utils.CGREvent, concretes, store bool) (ec *utils.EventCharges, err error) {
	ec = utils.NewEventCharges()
	cgrEvDP := cgrEv.AsDataProvider()
	var usage *utils.Decimal // total event usage
	if usage, err = engine.GetDecimalOpts(ctx, cgrEv.Tenant, cgrEvDP, nil, aS.fltrS, aS.cfg.AccountSCfg().Opts.Usage,
		utils.OptsAccountsUsage, utils.MetaUsage); err != nil {
		return
	}
	// a bad opt should fail before any account is altered
	var forceUsage bool
	if forceUsage, err = engine.GetBoolOpts(ctx, cgrEv.Tenant, cgrEvDP, nil, aS.fltrS, nil,
		utils.OptsAccountsForceUsage); err != nil {
		return
	}
	dbted := utils.NewDecimal(0, 0) // amount debited so far
	acntBkps := make([]utils.AccountBalancesBackup, len(acnts))
	defer func() { // make sure we revert debits if errors occured
		if err != nil && store {
			restoreAccounts(ctx, aS.dm, acnts, acntBkps)
		}
	}()
	for i, acnt := range acnts {
		if usage.Compare(utils.NewDecimal(0, 0)) == 0 {
			return // no more debits
		}
		acntBkps[i] = acnt.AccountBalancesBackup()
		var ecDbt *utils.EventCharges
		if ecDbt, err = aS.accountDebit(ctx, acnt,
			usage.Clone(), cgrEv, concretes, dbted); err != nil {
			return
		}
		if ecDbt == nil { // no balance matched
			continue
		}
		if store && acnt.BalancesAltered(acntBkps[i]) {
			if err = aS.dm.SetAccount(ctx, acnt, false); err != nil {
				return
			}
		}
		var used *utils.Decimal
		if concretes {
			used = ecDbt.Concretes
		} else {
			used = ecDbt.Abstracts
		}
		usage = utils.SubstractDecimal(usage, used)
		dbted = utils.SumDecimal(dbted, used)
		ec.Merge(ecDbt)
		// check for blockers for every profile
		var blocker bool
		if blocker, err = engine.BlockerFromDynamics(ctx, acnt.Blockers, aS.fltrS,
			cgrEv.Tenant, cgrEvDP); err != nil {
			return
		}
		// if blockers active, do not debit from the other accounts
		if blocker {
			break
		}
	}
	if usage.Compare(utils.NewDecimal(0, 0)) == 1 && forceUsage {
		err = utils.ErrInsufficientCredit
		return
	}
	return
}

// accountDebit will debit the usage out of an Account
// dbted: used to populate incrementStart so we can properly identify the rate from RateS
func (aS *AccountS) accountDebit(ctx context.Context, acnt *utils.Account, usage *utils.Decimal,
	cgrEv *utils.CGREvent, concretes bool, dbted *utils.Decimal) (ec *utils.EventCharges, err error) {
	// Find balances matching event
	blcsWithWeight := make(utils.BalancesWithWeight, 0, len(acnt.Balances))
	for _, blnCfg := range acnt.Balances {
		if !utils.HasPrefixSlice([]string{utils.MetaConcrete, utils.MetaAbstract}, blnCfg.Type) {
			continue // only concrete and abstracts will participate in debits
		}
		var weight float64
		if weight, err = engine.WeightFromDynamics(ctx, blnCfg.Weights,
			aS.fltrS, cgrEv.Tenant, cgrEv.AsDataProvider()); err != nil {
			return
		}
		blcsWithWeight = append(blcsWithWeight, &utils.BalanceWithWeight{Balance: blnCfg, Weight: weight})
	}
	blcsWithWeight.Sort()
	var blncOpers []balanceOperator
	attrConns, err := engine.GetConnIDs(ctx, aS.cfg.AccountSCfg().Conns, utils.MetaAttributes, cgrEv.Tenant, cgrEv.AsDataProvider(), nil, aS.fltrS)
	if err != nil {
		return nil, err
	}
	rateConns, err := engine.GetConnIDs(ctx, aS.cfg.AccountSCfg().Conns, utils.MetaRates, cgrEv.Tenant, cgrEv.AsDataProvider(), nil, aS.fltrS)
	if err != nil {
		return nil, err
	}
	if blncOpers, err = newBalanceOperators(ctx, aS.cfg, acnt.ID, blcsWithWeight.Balances(), aS.fltrS, aS.connMgr,
		attrConns, rateConns); err != nil {
		return
	}
	for _, blncOper := range blncOpers {
		debFunc := blncOper.debitAbstracts
		if concretes {
			debFunc = blncOper.debitConcretes
		}
		if usage.Compare(utils.NewDecimal(0, 0)) <= 0 {
			return // no more debit
		}
		var ecDbt *utils.EventCharges
		if ecDbt, err = debFunc(ctx, usage.Clone(), cgrEv, dbted); err != nil {
			if err == utils.ErrFilterNotPassingNoCaps ||
				err == utils.ErrNotImplemented {
				err = nil
				continue
			}
			return
		}
		if ecDbt == nil {
			continue // no debit performed
		}
		if ec == nil { // first debit
			ec = utils.NewEventCharges()
		}
		var used *utils.Decimal
		if concretes {
			used = ecDbt.Concretes
		} else {
			used = ecDbt.Abstracts
		}
		usage = utils.SubstractDecimal(usage, used)
		dbted = utils.SumDecimal(dbted, used)
		ec.Merge(ecDbt)
		ec.Accounts[acnt.ID] = acnt
		// check the blocker for every balance in order to continue debiting from balances or not
		var blocker bool
		if blocker, err = engine.BlockerFromDynamics(ctx, blncOper.balanceCfg().Blockers, aS.fltrS, cgrEv.Tenant, cgrEv.AsDataProvider()); err != nil {
			return
		}
		// if blockers active, do not debit from the other balances
		if blocker {
			break
		}
	}
	return
}

// refundCharges implements the mechanism of refunding the charges into accounts
func (aS *AccountS) refundCharges(ctx context.Context, tnt string, ecs *utils.EventCharges) (accounts []*utils.Account,
	initials []utils.AccountBalancesBackup, err error) {
	acnts := make([]*utils.Account, 0, len(ecs.Accounts))
	unlocks := make([]func(), 0, len(ecs.Accounts))
	unlockAll := func() {
		for _, unlock := range unlocks {
			unlock()
		}
	}
	defer unlockAll() // no unlocking in upper layers

	acntsIdxed := make(map[string]*utils.Account) // so we can access Account easier
	alteredAcnts := make(utils.StringSet)         // hold here the list of modified accounts
	acntIDs := make([]string, 0, len(ecs.Accounts))
	for acntID := range ecs.Accounts {
		acntIDs = append(acntIDs, acntID)
	}
	slices.Sort(acntIDs)
	for _, acntID := range acntIDs {
		unlock := aS.dm.Lock(utils.ConcatenatedKey(utils.CacheAccounts, tnt, acntID))
		var qAcnt *utils.Account
		if qAcnt, err = aS.dm.GetAccount(ctx, tnt, acntID); err != nil {
			unlock()
			if err == utils.ErrNotFound { // Account was removed in the mean time
				err = nil
				continue
			}
			return
		}
		acnts = append(acnts, qAcnt)
		unlocks = append(unlocks, unlock)
		acntsIdxed[acntID] = qAcnt
	}
	acntBkps := make([]utils.AccountBalancesBackup, len(acnts)) // so we can restore in case of issues
	for i, acnt := range acnts {
		acntBkps[i] = acnt.AccountBalancesBackup()
	}
	for _, chrg := range ecs.Charges {
		acntChrg := ecs.Accounting[chrg.ChargingID]
		var uf *utils.UnitFactor
		if acntChrg.UnitFactorID != utils.EmptyString {
			uf = ecs.UnitFactors[acntChrg.UnitFactorID]
		}
		if acntChrg.BalanceID != utils.MetaMockAbstract { // *transabstracts is not a real balance, hence the exception
			refundUnitsOnAccount(
				acntsIdxed[acntChrg.AccountID],
				uncompressUnits(acntChrg.Units, chrg.CompressFactor, acntChrg, uf),
				ecs.Accounts[acntChrg.AccountID].Balances[acntChrg.BalanceID])
			alteredAcnts.Add(acntChrg.AccountID)
		}
		for _, chrgID := range acntChrg.JoinedChargeIDs { // refund extra charges
			extraChrg := ecs.Accounting[chrgID]
			var joinedChargeUf *utils.UnitFactor
			if extraChrg.UnitFactorID != utils.EmptyString {
				joinedChargeUf = ecs.UnitFactors[extraChrg.UnitFactorID]
			}
			refundUnitsOnAccount(
				acntsIdxed[extraChrg.AccountID],
				uncompressUnits(extraChrg.Units, chrg.CompressFactor, extraChrg, joinedChargeUf),
				ecs.Accounts[acntChrg.AccountID].Balances[extraChrg.BalanceID])
			alteredAcnts.Add(extraChrg.AccountID)
		}
	}
	for i, acnt := range acnts {
		if !alteredAcnts.Has(acnt.ID) {
			continue
		}
		if err = aS.dm.SetAccount(ctx, acnt, false); err != nil {
			restoreAccounts(ctx, aS.dm, acnts, acntBkps)
			return nil, nil, err
		}
		accounts = append(accounts, acnt)
		initials = append(initials, acntBkps[i]) // acntBkps already holds the initials before the refund happend
	}
	return
}

// processThreshold will receive the account and send it to ThresholdS to be processed
func (aS *AccountS) processThresholds(ctx context.Context, origEv *utils.CGREvent, acnt *utils.Account,
	initial utils.AccountBalancesBackup) (tIDs []string, err error) {
	origDP := origEv.AsDataProvider()
	// Check if ThresholdS should be called
	if thdS, errThdS := engine.GetBoolOpts(ctx, origEv.Tenant, origDP, nil,
		aS.fltrS, aS.cfg.AccountSCfg().Opts.Thresholds,
		utils.MetaThresholds, utils.MetaAccountThresholds); errThdS != nil {
		return nil, errThdS
	} else if !thdS {
		return
	}
	// Selective profiles
	var thdIDs []string
	if len(acnt.ThresholdIDs) != 0 {
		thdIDs = make([]string, len(acnt.ThresholdIDs))
		copy(thdIDs, acnt.ThresholdIDs)
	} else if thdIDs, err = engine.GetStringSliceOpts(ctx, origEv.Tenant, origDP, nil,
		aS.fltrS, aS.cfg.AccountSCfg().Opts.ThresholdIDs,
		config.ThresholdsProfileIDsDftOpt, utils.OptsThresholdProfileIDs); err != nil {
		return
	}
	// Build the account summary event for ThresholdS.
	cgrEv := acnt.AsAccountSummary(initial).AsCGREvent(origEv.APIOpts)
	cgrEv.APIOpts[utils.MetaEventType] = utils.MetaAccount
	cgrEv.APIOpts[utils.MetaEventSource] = utils.MetaAccounts
	if len(thdIDs) != 0 {
		cgrEv.APIOpts[utils.OptsThresholdProfileIDs] = thdIDs
	}

	var conns []string
	if conns, err = engine.GetConnIDs(ctx, aS.cfg.AccountSCfg().Conns, utils.MetaThresholds,
		acnt.Tenant, cgrEv.AsDataProvider(), nil, aS.fltrS); err != nil {
		return
	}
	if len(conns) == 0 {
		return nil, utils.NewErrNotConnected(utils.ThresholdS)
	}
	//initialize the returned variable
	if err = aS.connMgr.Call(ctx, conns, utils.ThresholdSv1ProcessEvent, cgrEv, &tIDs); err != nil &&
		len(thdIDs) == 0 && err.Error() == utils.ErrNotFound.Error() {
		// ignore not found to not return ErrPartiallyExecuted in calls not asking for specific thresholdIDs to be ran
		err = nil
	}
	return
}
