// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package apis

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/cgrates/cgrates/accounts"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

// GetAccount returns an Account
func (admS *AdminSv1) GetAccount(ctx context.Context, arg *utils.TenantIDWithAPIOpts, reply *utils.Account) error {
	if missing := utils.MissingStructFields(arg, []string{utils.ID}); len(missing) != 0 { //Params missing
		return utils.NewErrMandatoryIeMissing(missing...)
	}
	tnt := arg.Tenant
	if tnt == utils.EmptyString {
		tnt = admS.cfg.GeneralCfg().DefaultTenant
	}
	ap, err := admS.dm.GetAccount(ctx, tnt, arg.ID)
	if err != nil {
		if err.Error() != utils.ErrNotFound.Error() {
			err = utils.NewErrServerError(err)
		}
		return err
	}
	*reply = *ap
	admS.processAccountThresholds(ap.Clone(), arg.APIOpts)
	return nil
}

// processAccountThresholds sends the summary of the account to ThresholdS.
func (admS *AdminSv1) processAccountThresholds(ap *utils.Account, apiOpts map[string]any) {
	cgrEv := ap.AsAccountSummary(nil).AsCGREvent(apiOpts)
	cgrEv.APIOpts[utils.MetaEventType] = utils.MetaAccount
	cgrEv.APIOpts[utils.MetaEventSource] = utils.AdminS
	if len(ap.ThresholdIDs) != 0 {
		cgrEv.APIOpts[utils.OptsThresholdProfileIDs] = slices.Clone(ap.ThresholdIDs)
	}
	conns, err := engine.GetConnIDs(context.Background(), admS.cfg.AdminSCfg().Conns, utils.MetaThresholds,
		ap.Tenant, cgrEv.AsDataProvider(), nil, admS.fltrS)
	if err != nil {
		utils.Logger.Warning(fmt.Sprintf("<%s> error: %s getting %s connections for account <%s>",
			utils.AdminS, err.Error(), utils.ThresholdS, ap.TenantID()))
		return
	}
	if len(conns) == 0 {
		return
	}
	go func() {
		var tIDs []string
		if err := admS.connMgr.Call(context.Background(), conns, utils.ThresholdSv1ProcessEvent, cgrEv, &tIDs); err != nil &&
			err.Error() != utils.ErrNotFound.Error() {
			utils.Logger.Warning(fmt.Sprintf("<%s> error: %s processing account <%s> with <%s>",
				utils.AdminS, err.Error(), ap.TenantID(), utils.ThresholdS))
		}
	}()
}

// GetAccountIDs returns list of account profile IDs registered for a tenant
func (admS *AdminSv1) GetAccountIDs(ctx context.Context, args *utils.ArgsItemIDs, actPrfIDs *[]string) (err error) {
	tnt := args.Tenant
	if tnt == utils.EmptyString {
		tnt = admS.cfg.GeneralCfg().DefaultTenant
	}
	prfx := utils.AccountPrefix + tnt + utils.ConcatenatedKeySep
	lenPrfx := len(prfx)
	db, _, err := admS.dm.DBConns().GetConn(utils.MetaAccounts)
	if err != nil {
		return err
	}
	var keys []string
	if keys, err = db.GetKeysForPrefix(ctx, prfx, args.ItemsSearch); err != nil {
		return
	}
	if len(keys) == 0 {
		return utils.ErrNotFound
	}
	retIDs := make([]string, len(keys))
	for i, key := range keys {
		retIDs[i] = key[lenPrfx:]
	}
	var limit, offset, maxItems int
	if limit, offset, maxItems, err = utils.GetPaginateOpts(args.APIOpts); err != nil {
		return
	}
	*actPrfIDs, err = utils.Paginate(retIDs, limit, offset, maxItems)
	return
}

// GetAccounts returns a list of accounts registered for a tenant
func (admS *AdminSv1) GetAccounts(ctx context.Context, args *utils.ArgsItemIDs, accs *[]*utils.Account) (err error) {
	tnt := args.Tenant
	if tnt == utils.EmptyString {
		tnt = admS.cfg.GeneralCfg().DefaultTenant
	}
	var accIDs []string
	if err = admS.GetAccountIDs(ctx, args, &accIDs); err != nil {
		return
	}
	*accs = make([]*utils.Account, 0, len(accIDs))
	for _, accID := range accIDs {
		var acc *utils.Account
		acc, err = admS.dm.GetAccount(ctx, tnt, accID)
		if err != nil {
			return utils.APIErrorHandler(err)
		}
		*accs = append(*accs, acc)
	}
	return
}

// GetAccountsCount sets in reply var the total number of AccountIDs registered for a tenant
// returns ErrNotFound in case of 0 AccountIDs
func (admS *AdminSv1) GetAccountsCount(ctx context.Context, args *utils.ArgsItemIDs, reply *int) (err error) {
	tnt := args.Tenant
	if tnt == utils.EmptyString {
		tnt = admS.cfg.GeneralCfg().DefaultTenant
	}
	prfx := utils.AccountPrefix + tnt + utils.ConcatenatedKeySep
	db, _, err := admS.dm.DBConns().GetConn(utils.MetaAccounts)
	if err != nil {
		return err
	}
	var keys []string
	if keys, err = db.GetKeysForPrefix(ctx, prfx, args.ItemsSearch); err != nil {
		return err
	}
	if len(keys) == 0 {
		return utils.ErrNotFound
	}
	*reply = len(keys)
	return
}

// SetAccount add/update a new Account
func (admS *AdminSv1) SetAccount(ctx context.Context, args *utils.AccountWithAPIOpts, reply *string) error {
	if missing := utils.MissingStructFields(args.Account, []string{utils.ID}); len(missing) != 0 {
		return utils.NewErrMandatoryIeMissing(missing...)
	}
	if args.Tenant == utils.EmptyString {
		args.Tenant = admS.cfg.GeneralCfg().DefaultTenant
	}
	if err := admS.dm.SetAccount(ctx, args.Account, true); err != nil {
		return utils.APIErrorHandler(err)
	}
	//generate a loadID for CacheAccountProfiles and store it in database
	if err := admS.dm.SetLoadIDs(ctx, map[string]int64{utils.CacheAccounts: time.Now().UnixNano()}); err != nil {
		return utils.APIErrorHandler(err)
	}
	// delay if needed before cache call
	if admS.cfg.GeneralCfg().CachingDelay != 0 {
		utils.Logger.Info(fmt.Sprintf("<AdminSv1.SetAccount> Delaying cache call for %v", admS.cfg.GeneralCfg().CachingDelay))
		time.Sleep(admS.cfg.GeneralCfg().CachingDelay)
	}
	if err := admS.CallCache(ctx, utils.IfaceAsString(args.APIOpts[utils.MetaCache]), args.Tenant, utils.CacheAccounts,
		args.TenantID(), utils.EmptyString, &args.FilterIDs, args.APIOpts); err != nil {
		return utils.APIErrorHandler(err)
	}
	*reply = utils.OK
	return nil
}

// RemoveAccount remove a specific Account
func (admS *AdminSv1) RemoveAccount(ctx context.Context, arg *utils.TenantIDWithAPIOpts, reply *string) error {
	if missing := utils.MissingStructFields(arg, []string{utils.ID}); len(missing) != 0 { //Params missing
		return utils.NewErrMandatoryIeMissing(missing...)
	}
	tnt := arg.Tenant
	if tnt == utils.EmptyString {
		tnt = admS.cfg.GeneralCfg().DefaultTenant
	}
	if err := admS.dm.RemoveAccount(ctx, tnt, arg.ID,
		true); err != nil {
		return utils.APIErrorHandler(err)
	}
	//generate a loadID for CacheAccountProfiles and store it in database
	if err := admS.dm.SetLoadIDs(ctx, map[string]int64{utils.CacheAccounts: time.Now().UnixNano()}); err != nil {
		return utils.APIErrorHandler(err)
	}
	// delay if needed before cache call
	if admS.cfg.GeneralCfg().CachingDelay != 0 {
		utils.Logger.Info(fmt.Sprintf("<AdminSv1.RemoveAccount> Delaying cache call for %v", admS.cfg.GeneralCfg().CachingDelay))
		time.Sleep(admS.cfg.GeneralCfg().CachingDelay)
	}
	if err := admS.CallCache(ctx, utils.IfaceAsString(arg.APIOpts[utils.MetaCache]), tnt, utils.CacheAccounts,
		utils.ConcatenatedKey(tnt, arg.ID), utils.EmptyString, nil, arg.APIOpts); err != nil {
		return utils.APIErrorHandler(err)
	}
	*reply = utils.OK
	return nil
}

// NewAccountSv1 initializes the AccountSv1 object.
func NewAccountSv1(accs *accounts.AccountS) *AccountSv1 {
	return &AccountSv1{accs: accs}
}

// AccountSv1 represents the RPC object to register for accounts v1 APIs.
type AccountSv1 struct {
	accs *accounts.AccountS
}

// GetAccount returns the account matching tenant and ID.
func (aS *AccountSv1) GetAccount(ctx context.Context, arg *utils.TenantIDWithAPIOpts, reply *utils.Account) error {
	return aS.accs.V1GetAccount(ctx, arg, reply)
}

// AccountsForEvent returns the matching Accounts for Event
func (aS *AccountSv1) AccountsForEvent(ctx context.Context, args *utils.CGREvent, aps *[]*utils.Account) error {
	return aS.accs.V1AccountsForEvent(ctx, args, aps)
}

// MaxAbstracts returns the maximum abstract units for the event, based on matching Accounts
func (aS *AccountSv1) MaxAbstracts(ctx context.Context, args *utils.CGREvent, eEc *utils.EventCharges) error {
	return aS.accs.V1MaxAbstracts(ctx, args, eEc)
}

// DebitAbstracts performs debit for the provided event
func (aS *AccountSv1) DebitAbstracts(ctx context.Context, args *utils.CGREvent, eEc *utils.EventCharges) (err error) {
	return aS.accs.V1DebitAbstracts(ctx, args, eEc)
}

// MaxConcretes returns the maximum concrete units for the event, based on matching Accounts
func (aS *AccountSv1) MaxConcretes(ctx context.Context, args *utils.CGREvent, eEc *utils.EventCharges) (err error) {
	return aS.accs.V1MaxConcretes(ctx, args, eEc)
}

// DebitConcretes performs debit of concrete units for the provided event
func (aS *AccountSv1) DebitConcretes(ctx context.Context, args *utils.CGREvent, eEc *utils.EventCharges) (err error) {
	return aS.accs.V1DebitConcretes(ctx, args, eEc)
}

// RefundCharges will refund charges recorded inside EventCharges
func (aS *AccountSv1) RefundCharges(ctx context.Context, args *utils.APIEventCharges, rply *string) (err error) {
	return aS.accs.V1RefundCharges(ctx, args, rply)
}

// ActionSetBalance performs an update for a specific balance in account
func (aS *AccountSv1) ActionSetBalance(ctx context.Context, args *utils.ArgsActSetBalance, rply *string) (err error) {
	return aS.accs.V1ActionSetBalance(ctx, args, rply)
}

// RemoveBalance removes a balance for a specific account
func (aS *AccountSv1) ActionRemoveBalance(ctx context.Context, args *utils.ArgsActRemoveBalances, rply *string) (err error) {
	return aS.accs.V1ActionRemoveBalance(ctx, args, rply)
}
