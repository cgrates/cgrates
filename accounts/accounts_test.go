// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cgrates/birpc"
	"github.com/cgrates/cgrates/attributes"
	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/rates"
	"github.com/cgrates/cgrates/utils"
	"github.com/ericlagergren/decimal"
)

func TestMatchingAccountsForEventMockingErrors(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	fltr := engine.NewFilterS(cfg, nil, nil)

	accPrf := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "1004",
		FilterIDs: []string{"*string:~*req.Account:1004"},
		Balances: map[string]*utils.Balance{
			"ConcreteBalance1": {
				ID: "ConcreteBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 20,
					},
				},
				Type:  utils.MetaConcrete,
				Units: &utils.Decimal{Big: decimal.New(0, 0)},
				CostIncrements: []*utils.CostIncrement{
					{
						FilterIDs:    []string{"*string:~*req.ToR:*data"},
						Increment:    &utils.Decimal{Big: decimal.New(1, 0)},
						FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
						RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
					},
				},
			},
		},
	}

	cgrEvent := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
		},
	}

	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	/*
		mockDataDB := &dataDBMockErrorNotFound{}
		//if the error is NOT_FOUND, continue to match the
		newDm := engine.NewDataManager(mockDataDB, cfg.CacheCfg(), nil)
		newDm.SetCache(engine.Cache)
		accnts = NewAccountS(cfg, fltr, nil, newDm)
		if _, _, err := accnts.matchingLockedAccountsForEvent(context.Background(), "cgrates.org", cgrEvent,
			[]string{}, false); err == nil || err != utils.ErrNotFound {
			t.Errorf("Expected %+v, received %+v", utils.ErrNotFound, err)
		}

	*/

	//mocking error in order to get from data base
	dataDB := &dataDBMockError{}
	dbCm := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	newDm := engine.NewDataManager(dbCm, cfg, nil, locker)
	newDm.SetCache(cacheS)
	accnts = NewAccountS(cfg, fltr, nil, newDm)
	if _, _, err := accnts.matchingLockedAccountsForEvent(context.Background(), "cgrates.org", cgrEvent,
		[]string{}, false); err == nil || err != utils.ErrNotImplemented {
		t.Errorf("Expected %+v, received %+v", utils.ErrNotImplemented, err)
	}
}

func TestMatchingAccountsForEvent(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "1004",
		Weights: utils.DynamicWeights{
			{
				FilterIDs: []string{"invalid_filter_format"},
				Weight:    20,
			},
		},
		FilterIDs: []string{"*string:~*req.Account:1004", "*ai:~*req.AnswerTime:2020-07-21T00:00:00Z|2020-07-21T10:00:00Z"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",

				Type:  utils.MetaAbstract,
				Units: &utils.Decimal{Big: decimal.New(0, 0)},
			},
		},
	}

	cgrEvent := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1003",
		},
	}

	if _, _, err := accnts.matchingLockedAccountsForEvent(context.Background(), "cgrates.org", cgrEvent,
		[]string{}, false); err == nil || err != utils.ErrNotFound {
		t.Errorf("Expected %+v, received %+v", utils.ErrNotFound, err)
	}

	cgrEvent.Event[utils.AccountField] = "1004"
	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	cgrEvent.APIOpts = make(map[string]any)
	if _, _, err := accnts.matchingLockedAccountsForEvent(context.Background(), "cgrates.org", cgrEvent,
		[]string{}, false); err == nil || err != utils.ErrNotFound {
		t.Errorf("Expected %+v, received %+v", utils.ErrNotFound, err)
	}

	accPrf.FilterIDs = []string{"invalid_filter_format"}
	expected := "NOT_FOUND:invalid_filter_format"
	if _, _, err := accnts.matchingLockedAccountsForEvent(context.Background(), "cgrates.org", cgrEvent,
		[]string{}, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.FilterIDs = []string{"*string:~*req.Account:1003"}

	expected = "NOT_FOUND"
	if _, _, err := accnts.matchingLockedAccountsForEvent(context.Background(), "cgrates.org", cgrEvent,
		[]string{}, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.FilterIDs = []string{"*string:~*req.Account:1004"}

	expected = "NOT_FOUND:invalid_filter_format"
	if _, _, err := accnts.matchingLockedAccountsForEvent(context.Background(), "cgrates.org", cgrEvent,
		[]string{}, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Weights[0].FilterIDs = []string{}

	expectedAccPrfWeght := []*utils.Account{accPrf}
	if rcv, err := accnts.matchingAccountsForEvent(context.Background(), "cgrates.org", cgrEvent,
		[]string{}, false); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(expectedAccPrfWeght, rcv) {
		t.Errorf("Expected %+v, received %+v", expectedAccPrfWeght, utils.ToJSON(rcv))
	}
}

func TestAccountDebit(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "TestAccountDebit",
		FilterIDs: []string{"*string:~*req.Account:1004"},
		Balances: map[string]*utils.Balance{
			"ConcreteBalance1": {
				ID: "ConcreteBalance1",
				Weights: utils.DynamicWeights{
					{
						FilterIDs: []string{"invalid_filter_format"},
						Weight:    20,
					},
				},
				Type:  utils.MetaConcrete,
				Units: &utils.Decimal{Big: decimal.New(150, 0)},
			},
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 25,
					},
				},
				Type:  utils.MetaAbstract,
				Units: &utils.Decimal{Big: decimal.New(200, 0)},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    &utils.Decimal{Big: decimal.New(1, 0)},
						FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
						RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
					},
				},
			},
		},
		ThresholdIDs: []string{utils.MetaNone},
	}

	cgrEvent := &utils.CGREvent{
		ID:     "TEST_EVENT",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
		},
	}

	usage := utils.NewDecimal(190, 0)
	expected := "NOT_FOUND:invalid_filter_format"
	if _, err := accnts.accountDebit(context.Background(), accPrf, usage,
		cgrEvent, true, utils.NewDecimal(0, 0)); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Balances["ConcreteBalance1"].Weights[0].FilterIDs = []string{}
	accPrf.Balances["ConcreteBalance1"].Type = utils.MetaConcrete

	usage = &utils.Decimal{Big: decimal.New(0, 0)}
	if _, err := accnts.accountDebit(context.Background(), accPrf, usage,
		cgrEvent, true, utils.NewDecimal(0, 0)); err != nil {
		t.Error(err)
	}
	usage = &utils.Decimal{Big: decimal.New(190, 0)}

	accPrf.Balances["ConcreteBalance1"].UnitFactors = []*utils.UnitFactor{
		{
			FilterIDs: []string{"invalid_format_type"},
			Factor:    &utils.Decimal{Big: decimal.New(1, 0)},
		},
	}
	expected = "NOT_FOUND:invalid_format_type"
	if _, err := accnts.accountDebit(context.Background(), accPrf, usage,
		cgrEvent, true, utils.NewDecimal(0, 0)); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Balances["ConcreteBalance1"].UnitFactors[0].FilterIDs = []string{}

	expectedUsage := utils.NewDecimal(150, 0)
	if evCh, err := accnts.accountDebit(context.Background(), accPrf, usage,
		cgrEvent, true, utils.NewDecimal(0, 0)); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(evCh.Concretes, expectedUsage) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(expectedUsage), utils.ToJSON(evCh.Concretes))
	}
}

func TestAccountsDebitGetUsage(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accntsPrf := []*utils.Account{
		{
			Tenant:    "cgrates.org",
			ID:        "TestAccountsDebitGetUsage",
			FilterIDs: []string{"*prefix:~*req.Destination:+44"},
			Balances: map[string]*utils.Balance{
				"ConcreteBal1": {
					ID: "ConcreteBal1",
					Weights: utils.DynamicWeights{
						{
							Weight: 10,
						},
					},
					Type:  utils.MetaConcrete,
					Units: &utils.Decimal{Big: decimal.New(90, 0)},
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    &utils.Decimal{Big: decimal.New(1, 0)},
							FixedFee:     &utils.Decimal{Big: decimal.New(2, 1)}, // 0.2
							RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
						},
					},
				},
			},
		},
	}

	evChExp := &utils.EventCharges{
		Abstracts: utils.NewDecimal(89, 0),
		Concretes: utils.NewDecimal(892, 1),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "CHARGING1",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"CHARGING1": {
				AccountID:       "TestAccountsDebitGetUsage",
				BalanceID:       "*mockabstract",
				Units:           utils.NewDecimal(89, 0),
				RatingID:        "RATING1",
				JoinedChargeIDs: []string{"CHARGING1_JOINEDCHARGE"},
			},
			"CHARGING1_JOINEDCHARGE": {
				AccountID:    "TestAccountsDebitGetUsage",
				BalanceID:    "ConcreteBal1",
				Units:        utils.NewDecimal(892, 1), // 89.2
				BalanceLimit: utils.NewDecimal(0, 0),
			},
		},
		Rating: map[string]*utils.RateSInterval{
			"RATING1": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "RATE1",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rates: map[string]*utils.IntervalRate{
			"RATE1": {
				FixedFee:     utils.NewDecimal(2, 1),
				RecurrentFee: utils.NewDecimal(1, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestAccountsDebitGetUsage": accntsPrf[0],
		},
	}

	// get usage from *ratesUsage
	cgrEvent := &utils.CGREvent{
		ID:     "TEST_EVENT_get_usage",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.Destination: "+445643",
		},
		APIOpts: map[string]any{
			utils.OptsAccountsUsage: "2s",
		},
	}
	if rcv, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, false, false); err != nil { // debit abstract
		t.Error(err)
	} else if !rcv.Equals(evChExp) {
		t.Errorf("Expected %v, \n received %v", utils.ToJSON(evChExp), utils.ToJSON(rcv))
	}

	// get usage from *usage
	//firstly reset the account
	accntsPrf[0].Balances["ConcreteBal1"].Units = utils.NewDecimal(90, 0)
	accnts = NewAccountS(cfg, fltr, nil, dm)
	cgrEvent = &utils.CGREvent{
		ID:     "TEST_EVENT_get_usage",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.Destination: "+445643",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "2s",
		},
	}
	if rcv, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, false, false); err != nil {
		t.Error(err)
	} else if !rcv.Equals(evChExp) {
		t.Errorf("Expected %v, \n received %v", utils.ToJSON(evChExp), utils.ToJSON(rcv))
	}
}

func TestAccountsDebit(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accntsPrf := []*utils.Account{
		{
			Tenant:    "cgrates.org",
			ID:        "TestAccountsDebit",
			FilterIDs: []string{"*string:~*req.Account:1004"},
			Balances: map[string]*utils.Balance{
				"AbstractBalance1": {
					ID: "AbstractBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 25,
						},
					},
					Type:  utils.MetaAbstract,
					Units: &utils.Decimal{Big: decimal.New(40, 0)},
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    &utils.Decimal{Big: decimal.New(1, 0)},
							FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
							RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
						},
					},
				},
				"ConcreteBalance2": {
					ID: "ConcreteBalance2",
					Weights: utils.DynamicWeights{
						{
							Weight: 20,
						},
					},
					Type:  utils.MetaConcrete,
					Units: &utils.Decimal{Big: decimal.New(213, 0)},
				},
			},
		},
	}

	cgrEvent := &utils.CGREvent{
		ID:     "TEST_EVENT",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
		},
		APIOpts: map[string]any{
			utils.OptsAccountsUsage: "not_time_format",
		},
	}

	expected := "can't convert <not_time_format> to decimal"
	if _, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, false, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	delete(cgrEvent.APIOpts, utils.OptsAccountsUsage)

	cgrEvent.APIOpts[utils.MetaUsage] = "not_time_format"
	if _, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, false, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	delete(cgrEvent.APIOpts, utils.MetaUsage)

	if _, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, true, false); err != nil {
		t.Error(err)
	}
	cgrEvent.APIOpts[utils.MetaUsage] = "0"

	if _, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, false, false); err != nil {
		t.Error(err)
	}

	cgrEvent.APIOpts[utils.MetaUsage] = "55s"

	accntsPrf[0].Balances["AbstractBalance1"].Weights[0].FilterIDs = []string{"invalid_filter_format"}
	expected = "NOT_FOUND:invalid_filter_format"
	if _, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, false, true); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accntsPrf[0].Balances["AbstractBalance1"].Weights[0].FilterIDs = []string{}

	cgrEvent.Event[utils.Usage] = "300ns"
	if evCh, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, true, true); err != nil {
		t.Error(err)
	} else if !evCh.Equals(utils.NewEventCharges()) {
		t.Errorf("received %+v", utils.ToJSON(evCh))
	}

	tmpLogger := utils.Logger
	defer func() {
		utils.Logger = tmpLogger
	}()
	var buf bytes.Buffer
	utils.Logger = utils.NewStdLoggerWithWriter(&buf, "", 7)

	accntsPrf[0].Balances["ConcreteBalance2"].Units = &utils.Decimal{Big: decimal.New(213, 0)}
	accnts.dm = nil
	expected = utils.ErrNoDatabaseConn.Error()
	if _, err := accnts.accountsDebit(context.Background(), accntsPrf, cgrEvent, true, true); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	subString := "<AccountS> error <NO_DATABASE_CONNECTION> restoring account <cgrates.org:TestAccountsDebit>"
	if rcv := buf.String(); !strings.Contains(rcv, subString) {
		t.Errorf("Expected %+q, received %+q", subString, rcv)
	}
}

func TestAccountsDebitRoundIncrement(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accntsPrf := []*utils.Account{
		{
			Tenant:    "cgrates.org",
			ID:        "TestAccountsDebitRoundIncrement",
			FilterIDs: []string{"*string:~*req.Account:TestAccountsDebitRoundIncrement"},
			Balances: map[string]*utils.Balance{
				"AbstractBalance1": {
					ID: "AbstractBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 20,
						},
					},
					Type:  utils.MetaAbstract,
					Units: &utils.Decimal{Big: decimal.New(2049, 0)},
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    &utils.Decimal{Big: decimal.New(1024, 0)},
							FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
							RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
						},
					},
				},
				"ConcreteBalance1": {
					ID: "ConcreteBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 10,
						},
					},
					Type:  utils.MetaConcrete,
					Units: &utils.Decimal{Big: decimal.New(3, 0)},
				},
			},
		},
	}

	evChExp := &utils.EventCharges{
		Abstracts: utils.NewDecimal(2048, 0),
		Concretes: utils.NewDecimal(2, 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "1df1c3b",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"1df1c3b": {
				AccountID:       "TestAccountsDebitRoundIncrement",
				BalanceID:       "AbstractBalance1",
				Units:           utils.NewDecimal(2048, 0),
				BalanceLimit:    utils.NewDecimal(0, 0),
				RatingID:        "0faf226",
				JoinedChargeIDs: []string{"aac7ed5"},
			},
			"aac7ed5": {
				AccountID:    "TestAccountsDebitRoundIncrement",
				BalanceID:    "ConcreteBalance1",
				Units:        utils.NewDecimal(2, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating: map[string]*utils.RateSInterval{
			"0faf226": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "2097669",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},

		Rates: map[string]*utils.IntervalRate{
			"2097669": {
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(1, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestAccountsDebitRoundIncrement": {
				Tenant:    "cgrates.org",
				ID:        "TestAccountsDebitRoundIncrement",
				FilterIDs: []string{"*string:~*req.Account:TestAccountsDebitRoundIncrement"},
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID: "AbstractBalance1",
						Weights: utils.DynamicWeights{
							{
								Weight: 20,
							},
						},
						Type:  utils.MetaAbstract,
						Units: &utils.Decimal{Big: decimal.New(1, 0)},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    &utils.Decimal{Big: decimal.New(1024, 0)},
								FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
								RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
							},
						},
					},
					"ConcreteBalance1": {
						ID: "ConcreteBalance1",
						Weights: utils.DynamicWeights{
							{
								Weight: 10,
							},
						},
						Type:  utils.MetaConcrete,
						Units: &utils.Decimal{Big: decimal.New(1, 0)},
					},
				},
			},
		},
	}

	// get usage from *ratesUsage
	cgrEvent := &utils.CGREvent{
		ID:     "TEST_EVENT_AccountsDebitRoundIncrement",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "TestAccountsDebitRoundIncrement",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "2040", // Should instead debit 2028
		},
	}
	if rcv, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, false, false); err != nil { // debit abstract
		t.Error(err)
	} else if !rcv.Equals(evChExp) {
		t.Errorf("Expected %v, \n received %v", utils.ToJSON(evChExp), utils.ToJSON(rcv))
	}
}

func TestAccountsDebitRoundIncrementCombined(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accntsPrf := []*utils.Account{
		{
			Tenant:    "cgrates.org",
			ID:        "TestAccountsDebitRoundIncrementCombined",
			FilterIDs: []string{"*string:~*req.Account:TestAccountsDebitRoundIncrementCombined"},
			Balances: map[string]*utils.Balance{
				"AbstractBalance1": {
					ID: "AbstractBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 20,
						},
					},
					Type:  utils.MetaAbstract,
					Units: &utils.Decimal{Big: decimal.New(2049, 0)},
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    &utils.Decimal{Big: decimal.New(1024, 0)},
							FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
							RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
						},
					},
				},
				"ConcreteBalance1": {
					ID: "ConcreteBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 10,
						},
					},
					Type:  utils.MetaConcrete,
					Units: &utils.Decimal{Big: decimal.New(3, 0)},
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    &utils.Decimal{Big: decimal.New(1024, 0)},
							FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
							RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
						},
					},
				},
			},
		},
	}

	evChExp := &utils.EventCharges{
		Abstracts: utils.NewDecimal(3072, 0),
		Concretes: utils.NewDecimal(3, 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "6f0a118",
				CompressFactor: 1,
			},
			{
				ChargingID:     "750d807",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"09d1018": {
				AccountID:    "TestAccountsDebitRoundIncrementCombined",
				BalanceID:    "ConcreteBalance1",
				Units:        utils.NewDecimal(2, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
			"750d807": {
				AccountID:       "TestAccountsDebitRoundIncrementCombined",
				BalanceID:       "*mockabstract",
				Units:           utils.NewDecimal(1024, 0),
				RatingID:        "a1002a0",
				JoinedChargeIDs: []string{"a0d5162"},
			},
			"a0d5162": {
				AccountID:    "TestAccountsDebitRoundIncrementCombined",
				BalanceID:    "ConcreteBalance1",
				Units:        utils.NewDecimal(1, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
			"6f0a118": {
				AccountID:       "TestAccountsDebitRoundIncrementCombined",
				BalanceID:       "AbstractBalance1",
				Units:           utils.NewDecimal(2048, 0),
				BalanceLimit:    utils.NewDecimal(0, 0),
				RatingID:        "d993bb2",
				JoinedChargeIDs: []string{"09d1018"},
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating: map[string]*utils.RateSInterval{
			"a1002a0": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "9d18ebe",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
			"d993bb2": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "1529ff2",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},

		Rates: map[string]*utils.IntervalRate{
			"1529ff2": {
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(1, 0),
			},
			"9d18ebe": {
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(1, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestAccountsDebitRoundIncrementCombined": {
				Tenant:    "cgrates.org",
				ID:        "TestAccountsDebitRoundIncrementCombined",
				FilterIDs: []string{"*string:~*req.Account:TestAccountsDebitRoundIncrementCombined"},
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID: "AbstractBalance1",
						Weights: utils.DynamicWeights{
							{
								Weight: 20,
							},
						},
						Type:  utils.MetaAbstract,
						Units: &utils.Decimal{Big: decimal.New(1, 0)},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    &utils.Decimal{Big: decimal.New(1024, 0)},
								FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
								RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
							},
						},
					},
					"ConcreteBalance1": {
						ID: "ConcreteBalance1",
						Weights: utils.DynamicWeights{
							{
								Weight: 10,
							},
						},
						Type:  utils.MetaConcrete,
						Units: &utils.Decimal{Big: decimal.New(0, 0)},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    &utils.Decimal{Big: decimal.New(1024, 0)},
								FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
								RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
							},
						},
					},
				},
			},
		},
	}

	// get usage from *ratesUsage
	cgrEvent := &utils.CGREvent{
		ID:     "TEST_EVENT_AccountsDebitRoundIncrement",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "TestAccountsDebitRoundIncrementCombined",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "3070", // Should instead debit 3072
		},
	}
	if rcv, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, false, false); err != nil { // debit abstract
		t.Error(err)
	} else if !rcv.Equals(evChExp) {
		t.Errorf("Expected %v, \n received %v", utils.ToJSON(evChExp), utils.ToJSON(rcv))
	}
}

func TestAccountsDebitRoundIncrementLimitedWithFactor(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accntsPrf := []*utils.Account{
		{
			Tenant:    "cgrates.org",
			ID:        "TestAccountsDebitRoundIncrementCombined",
			FilterIDs: []string{"*string:~*req.Account:TestAccountsDebitRoundIncrementCombined"},
			Balances: map[string]*utils.Balance{
				"AbstractBalance1": {
					ID:    "AbstractBalance1",
					Type:  utils.MetaAbstract,
					Units: &utils.Decimal{Big: decimal.New(3, 0)},
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    &utils.Decimal{Big: decimal.New(1, 0)},
							FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
							RecurrentFee: &utils.Decimal{Big: decimal.New(0, 0)},
						},
					},
					UnitFactors: []*utils.UnitFactor{
						{
							Factor: utils.NewDecimal(2, 0),
						},
					},
				},
			},
		},
	}

	// get usage from *ratesUsage
	cgrEvent := &utils.CGREvent{
		ID:     "TEST_EVENT_AccountsDebitRoundIncrement",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "TestAccountsDebitRoundIncrementCombined",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "2", // Should instead debit 1
		},
	}

	evChExp := &utils.EventCharges{
		Abstracts: utils.NewDecimal(1, 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "985c2e2",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"985c2e2": {
				AccountID:    "TestAccountsDebitRoundIncrementCombined",
				BalanceID:    "AbstractBalance1",
				Units:        utils.NewDecimal(1, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
				UnitFactorID: "e4d11ce",
				RatingID:     "a1002a0",
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{
			"e4d11ce": {Factor: utils.NewDecimal(2, 0)},
		},
		Rating: map[string]*utils.RateSInterval{
			"a1002a0": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "9d18ebe",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},

		Rates: map[string]*utils.IntervalRate{
			"9d18ebe": {
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(0, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestAccountsDebitRoundIncrementCombined": {
				Tenant:    "cgrates.org",
				ID:        "TestAccountsDebitRoundIncrementCombined",
				FilterIDs: []string{"*string:~*req.Account:TestAccountsDebitRoundIncrementCombined"},
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID:    "AbstractBalance1",
						Type:  utils.MetaAbstract,
						Units: utils.NewDecimal(1, 0),
						UnitFactors: []*utils.UnitFactor{
							{
								Factor: utils.NewDecimal(2, 0), // Nanoseconds
							},
						},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    &utils.Decimal{Big: decimal.New(1, 0)},
								FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
								RecurrentFee: &utils.Decimal{Big: decimal.New(0, 0)},
							},
						},
					},
				},
			},
		},
	}

	if rcv, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, false, false); err != nil { // debit abstract
		t.Error(err)
	} else if !rcv.Equals(evChExp) {
		t.Errorf("Expected %v, \n received %v", utils.ToJSON(evChExp), utils.ToJSON(rcv))
	}
}

func TestAccountsDebitRoundIncrementUnlimited(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accntsPrf := []*utils.Account{
		{
			Tenant:    "cgrates.org",
			ID:        "TestAccountsDebitRoundIncrement",
			FilterIDs: []string{"*string:~*req.Account:TestAccountsDebitRoundIncrement"},
			Balances: map[string]*utils.Balance{
				"AbstractBalance1": {
					ID: "AbstractBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 20,
						},
					},
					Type: utils.MetaAbstract,
					Opts: map[string]any{
						utils.MetaBalanceUnlimited: true,
					},
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    &utils.Decimal{Big: decimal.New(1024, 0)},
							FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
							RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
						},
					},
				},
				"ConcreteBalance1": {
					ID: "ConcreteBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 10,
						},
					},
					Type:  utils.MetaConcrete,
					Units: &utils.Decimal{Big: decimal.New(3, 0)},
				},
			},
		},
	}

	evChExp := &utils.EventCharges{
		Abstracts: utils.NewDecimal(2048, 0),
		Concretes: utils.NewDecimal(2, 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "1df1c3b",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"1df1c3b": {
				AccountID: "TestAccountsDebitRoundIncrement",
				BalanceID: "AbstractBalance1",
				Units:     utils.NewDecimal(2048, 0),
				//BalanceLimit:    utils.NewDecimal(0, 0),
				RatingID:        "0faf226",
				JoinedChargeIDs: []string{"aac7ed5"},
			},
			"aac7ed5": {
				AccountID:    "TestAccountsDebitRoundIncrement",
				BalanceID:    "ConcreteBalance1",
				Units:        utils.NewDecimal(2, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating: map[string]*utils.RateSInterval{
			"0faf226": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "2097669",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},

		Rates: map[string]*utils.IntervalRate{
			"2097669": {
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(1, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestAccountsDebitRoundIncrement": {
				Tenant:    "cgrates.org",
				ID:        "TestAccountsDebitRoundIncrement",
				FilterIDs: []string{"*string:~*req.Account:TestAccountsDebitRoundIncrement"},
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID: "AbstractBalance1",
						Weights: utils.DynamicWeights{
							{
								Weight: 20,
							},
						},
						Type:  utils.MetaAbstract,
						Units: &utils.Decimal{Big: decimal.New(-2048, 0)},
						Opts: map[string]any{
							utils.MetaBalanceUnlimited: true,
						},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    &utils.Decimal{Big: decimal.New(1024, 0)},
								FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
								RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
							},
						},
					},
					"ConcreteBalance1": {
						ID: "ConcreteBalance1",
						Weights: utils.DynamicWeights{
							{
								Weight: 10,
							},
						},
						Type:  utils.MetaConcrete,
						Units: &utils.Decimal{Big: decimal.New(1, 0)},
					},
				},
			},
		},
	}

	// get usage from *ratesUsage
	cgrEvent := &utils.CGREvent{
		ID:     "TEST_EVENT_AccountsDebitRoundIncrement",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "TestAccountsDebitRoundIncrement",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "2040", // Should instead debit 2028
		},
	}
	if rcv, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, false, false); err != nil { // debit abstract
		t.Error(err)
	} else if !rcv.Equals(evChExp) {
		t.Errorf("Expected %v, \n received %v", utils.ToJSON(evChExp), utils.ToJSON(rcv))
	}
}

func TestAccountsDebitRoundIncrementUnlimitedWithUF(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accntsPrf := []*utils.Account{
		{
			Tenant:    "cgrates.org",
			ID:        "TestAccountsDebitRoundIncrement",
			FilterIDs: []string{"*string:~*req.Account:TestAccountsDebitRoundIncrement"},
			Balances: map[string]*utils.Balance{
				"AbstractBalance1": {
					ID: "AbstractBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 20,
						},
					},
					Type: utils.MetaAbstract,
					Opts: map[string]any{
						utils.MetaBalanceUnlimited: true,
					},
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    &utils.Decimal{Big: decimal.New(1024, 0)},
							FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
							RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
						},
					},
					UnitFactors: []*utils.UnitFactor{
						{
							Factor: utils.NewDecimal(2, 0),
						},
					},
				},
				"ConcreteBalance1": {
					ID: "ConcreteBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 10,
						},
					},
					Type:  utils.MetaConcrete,
					Units: &utils.Decimal{Big: decimal.New(4, 0)},
				},
			},
		},
	}

	// get usage from *ratesUsage
	cgrEvent := &utils.CGREvent{
		ID:     "TEST_EVENT_AccountsDebitRoundIncrement",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "TestAccountsDebitRoundIncrement",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "2040", // Should instead debit 2048
		},
	}

	evChExp := &utils.EventCharges{
		Abstracts: utils.NewDecimal(2048, 0),
		Concretes: utils.NewDecimal(2, 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "1df1c3b",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"1df1c3b": {
				AccountID:       "TestAccountsDebitRoundIncrement",
				BalanceID:       "AbstractBalance1",
				Units:           utils.NewDecimal(2048, 0),
				UnitFactorID:    "54c5bb9",
				RatingID:        "0faf226",
				JoinedChargeIDs: []string{"aac7ed5"},
			},
			"aac7ed5": {
				AccountID:    "TestAccountsDebitRoundIncrement",
				BalanceID:    "ConcreteBalance1",
				Units:        utils.NewDecimal(2, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{
			"54c5bb9": {
				Factor: utils.NewDecimal(2, 0),
			},
		},
		Rating: map[string]*utils.RateSInterval{
			"0faf226": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "2097669",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},

		Rates: map[string]*utils.IntervalRate{
			"2097669": {
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(1, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestAccountsDebitRoundIncrement": {
				Tenant:    "cgrates.org",
				ID:        "TestAccountsDebitRoundIncrement",
				FilterIDs: []string{"*string:~*req.Account:TestAccountsDebitRoundIncrement"},
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID: "AbstractBalance1",
						Weights: utils.DynamicWeights{
							{
								Weight: 20,
							},
						},
						Type: utils.MetaAbstract,
						UnitFactors: []*utils.UnitFactor{
							{
								Factor: utils.NewDecimal(2, 0), // Nanoseconds
							},
						},
						Units: &utils.Decimal{Big: decimal.New(-4096, 0)},
						Opts: map[string]any{
							utils.MetaBalanceUnlimited: true,
						},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    &utils.Decimal{Big: decimal.New(1024, 0)},
								FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
								RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
							},
						},
					},
					"ConcreteBalance1": {
						ID: "ConcreteBalance1",
						Weights: utils.DynamicWeights{
							{
								Weight: 10,
							},
						},
						Type:  utils.MetaConcrete,
						Units: &utils.Decimal{Big: decimal.New(2, 0)},
					},
				},
			},
		},
	}

	if rcv, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, false, false); err != nil { // debit abstract
		t.Error(err)
	} else if !rcv.Equals(evChExp) {
		t.Errorf("Expected %v, \n received %v", utils.ToJSON(evChExp), utils.ToJSON(rcv))
	}
}

func TestAccountsDebitRoundIncrementUnlimitedWithUFAndLessConcrete(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accntsPrf := []*utils.Account{
		{
			Tenant:    "cgrates.org",
			ID:        "TestAccountsDebitRoundIncrement",
			FilterIDs: []string{"*string:~*req.Account:TestAccountsDebitRoundIncrement"},
			Balances: map[string]*utils.Balance{
				"AbstractBalance1": {
					ID: "AbstractBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 20,
						},
					},
					Type: utils.MetaAbstract,
					Opts: map[string]any{
						utils.MetaBalanceUnlimited: true,
					},
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    &utils.Decimal{Big: decimal.New(1024, 0)},
							FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
							RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
						},
					},
					UnitFactors: []*utils.UnitFactor{
						{
							Factor: utils.NewDecimal(2, 0), // Nanoseconds
						},
					},
				},
				"ConcreteBalance1": {
					ID: "ConcreteBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 10,
						},
					},
					Type:  utils.MetaConcrete,
					Units: &utils.Decimal{Big: decimal.New(2, 0)},
				},
			},
		},
	}

	evChExp := &utils.EventCharges{
		Abstracts: utils.NewDecimal(2048, 0),
		Concretes: utils.NewDecimal(2, 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "1df1c3b",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"1df1c3b": {
				AccountID:       "TestAccountsDebitRoundIncrement",
				BalanceID:       "AbstractBalance1",
				Units:           utils.NewDecimal(2048, 0),
				UnitFactorID:    "54c5bb9",
				RatingID:        "0faf226",
				JoinedChargeIDs: []string{"aac7ed5"},
			},
			"aac7ed5": {
				AccountID:    "TestAccountsDebitRoundIncrement",
				BalanceID:    "ConcreteBalance1",
				Units:        utils.NewDecimal(2, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{
			"54c5bb9": {
				Factor: utils.NewDecimal(2, 0),
			},
		},
		Rating: map[string]*utils.RateSInterval{
			"0faf226": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "2097669",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},

		Rates: map[string]*utils.IntervalRate{
			"2097669": {
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(1, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestAccountsDebitRoundIncrement": {
				Tenant:    "cgrates.org",
				ID:        "TestAccountsDebitRoundIncrement",
				FilterIDs: []string{"*string:~*req.Account:TestAccountsDebitRoundIncrement"},
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID: "AbstractBalance1",
						Weights: utils.DynamicWeights{
							{
								Weight: 20,
							},
						},
						Type: utils.MetaAbstract,
						UnitFactors: []*utils.UnitFactor{
							{
								Factor: utils.NewDecimal(2, 0), // Nanoseconds
							},
						},
						Units: &utils.Decimal{Big: decimal.New(-4096, 0)},
						Opts: map[string]any{
							utils.MetaBalanceUnlimited: true,
						},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    &utils.Decimal{Big: decimal.New(1024, 0)},
								FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
								RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
							},
						},
					},
					"ConcreteBalance1": {
						ID: "ConcreteBalance1",
						Weights: utils.DynamicWeights{
							{
								Weight: 10,
							},
						},
						Type:  utils.MetaConcrete,
						Units: &utils.Decimal{Big: decimal.New(0, 0)},
					},
				},
			},
		},
	}

	// get usage from *ratesUsage
	cgrEvent := &utils.CGREvent{
		ID:     "TEST_EVENT_AccountsDebitRoundIncrement",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "TestAccountsDebitRoundIncrement",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "2040", // Should instead debit 2048
		},
	}
	if rcv, err := accnts.accountsDebit(context.Background(), accntsPrf,
		cgrEvent, false, false); err != nil { // debit abstract
		t.Error(err)
	} else if !rcv.Equals(evChExp) {
		t.Errorf("Expected %v, \n received %v", utils.ToJSON(evChExp), utils.ToJSON(rcv))
	}
}

func TestAccountsDebitAbstractIncrements(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)
	newDecimal := utils.NewDecimalFromFloat64
	for _, tc := range []struct {
		name      string
		units     float64
		usage     float64
		increment *utils.Decimal
		factor    *utils.Decimal
		limit     float64
		fixedFee  float64
		unlimited bool
		wantUsage float64
		wantUnits float64
	}{
		{
			name:      "roundUp",
			units:     10,
			usage:     1.25,
			increment: newDecimal(1),
			wantUsage: 2,
			wantUnits: 8,
		},
		{
			name:      "storedSeconds",
			units:     130,
			usage:     float64(120 * time.Second),
			increment: newDecimal(float64(time.Minute)),
			factor:    newDecimal(1 / float64(time.Second)),
			wantUsage: float64(120 * time.Second),
			wantUnits: 10,
		},
		{
			name:      "storedMB",
			units:     3,
			usage:     2 * 1024 * 1024,
			increment: newDecimal(1024 * 1024),
			factor:    newDecimal(1.0 / (1024 * 1024)),
			wantUsage: 2 * 1024 * 1024,
			wantUnits: 1,
		},
		{
			name:      "unitFactorBelowOne",
			units:     3,
			usage:     20,
			increment: newDecimal(10),
			factor:    utils.NewDecimal(1, 1),
			wantUsage: 20,
			wantUnits: 1,
		},
		{
			name:      "balanceLimitWithUnitFactor",
			units:     3,
			usage:     2,
			increment: newDecimal(1),
			factor:    newDecimal(2),
			wantUsage: 1,
			wantUnits: 1,
		},
		{
			name:      "unlimited",
			units:     0,
			usage:     1,
			increment: newDecimal(1),
			unlimited: true,
			wantUsage: 1,
			wantUnits: -1,
		},
		{
			name:      "unlimitedRoundUp",
			units:     0,
			usage:     1.25,
			increment: newDecimal(1),
			unlimited: true,
			wantUsage: 2,
			wantUnits: -2,
		},
		{
			name:      "unlimitedStoredSeconds",
			units:     0,
			usage:     float64(61 * time.Second),
			increment: newDecimal(float64(time.Minute)),
			factor:    newDecimal(1 / float64(time.Second)),
			unlimited: true,
			wantUsage: float64(120 * time.Second),
			wantUnits: -120,
		},
		{
			name:      "balanceLimit",
			units:     3,
			usage:     4,
			increment: newDecimal(2),
			factor:    newDecimal(1),
			wantUsage: 2,
			wantUnits: 1,
		},
		{
			name:      "balanceLimitWithoutUnitFactor",
			units:     3,
			usage:     3,
			increment: newDecimal(2),
			wantUsage: 2,
			wantUnits: 1,
		},
		{
			name:      "negativeLimitRemainder",
			units:     0,
			usage:     12,
			increment: newDecimal(3),
			limit:     -10,
			wantUsage: 9,
			wantUnits: -9,
		},
		{
			name:      "negativeLimitExact",
			units:     0,
			usage:     12,
			increment: newDecimal(2),
			limit:     -10,
			wantUsage: 10,
			wantUnits: -10,
		},
		{
			name:      "noIncrement",
			units:     2,
			usage:     1.25,
			increment: nil,
			wantUsage: 1.25,
			wantUnits: 0.75,
		},
		{
			name:      "balanceLimitNoIncrement",
			units:     1,
			usage:     1.25,
			increment: nil,
			wantUsage: 1,
			wantUnits: 0,
		},
		{
			name:      "exactBalance",
			units:     10,
			usage:     10,
			increment: newDecimal(1),
			wantUsage: 10,
			wantUnits: 0,
		},
		{
			name:      "usageBelowIncrement",
			units:     10,
			usage:     0.5,
			increment: newDecimal(1),
			wantUsage: 1,
			wantUnits: 9,
		},
		{
			name:      "balanceBelowOneIncrement",
			units:     1,
			usage:     5,
			increment: newDecimal(2),
			wantUsage: 0,
			wantUnits: 1,
		},
		{
			name:      "balanceEmpty",
			units:     0,
			usage:     5,
			increment: newDecimal(1),
			wantUsage: 0,
			wantUnits: 0,
		},
		{
			name:      "unitFactorOne",
			units:     10,
			usage:     3,
			increment: newDecimal(1),
			factor:    newDecimal(1),
			wantUsage: 3,
			wantUnits: 7,
		},
		{
			name:      "limitAlreadyReached",
			units:     2,
			usage:     5,
			increment: newDecimal(1),
			limit:     2,
			wantUsage: 0,
			wantUnits: 2,
		},
		{
			name:      "balanceLimitWithFixedFee",
			units:     1,
			usage:     1,
			increment: newDecimal(1),
			limit:     1,
			fixedFee:  1,
			wantUsage: 0,
			wantUnits: 1,
		},
		{
			name:      "balanceBelowLimit",
			units:     1,
			usage:     1,
			increment: newDecimal(1),
			limit:     2,
			wantUsage: 0,
			wantUnits: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			balance := &utils.Balance{
				ID:    "AbstractBalance1",
				Type:  utils.MetaAbstract,
				Units: newDecimal(tc.units),
				Opts:  map[string]any{utils.MetaBalanceLimit: tc.limit},
				CostIncrements: []*utils.CostIncrement{{
					Increment:    tc.increment,
					FixedFee:     newDecimal(tc.fixedFee),
					RecurrentFee: newDecimal(0),
				}},
			}
			if tc.factor != nil {
				balance.UnitFactors = []*utils.UnitFactor{{Factor: tc.factor}}
			}
			if tc.unlimited {
				balance.Opts[utils.MetaBalanceUnlimited] = true
			}
			account := &utils.Account{
				Tenant:   "cgrates.org",
				ID:       "test",
				Balances: map[string]*utils.Balance{"AbstractBalance1": balance},
			}
			event := &utils.CGREvent{
				Tenant:  "cgrates.org",
				Event:   map[string]any{},
				APIOpts: map[string]any{utils.MetaUsage: newDecimal(tc.usage)},
			}
			charges, err := accnts.accountsDebit(context.Background(), []*utils.Account{account}, event, false, false)
			if err != nil {
				t.Fatal(err)
			}
			if charges.Abstracts.Compare(newDecimal(tc.wantUsage)) != 0 {
				t.Errorf("usage: %s, want %g", charges.Abstracts, tc.wantUsage)
			}
			if charges.Concretes != nil && charges.Concretes.Compare(newDecimal(0)) != 0 {
				t.Errorf("cost: %s, want 0", charges.Concretes)
			}
			if balance.Units.Compare(newDecimal(tc.wantUnits)) != 0 {
				t.Errorf("remaining units: %s, want %g", balance.Units, tc.wantUnits)
			}
		})
	}
}

func TestAccountsDebitRoundIncrementWithFactor(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)

	account := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "test",
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID:    "AbstractBalance1",
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(3, 0),
				Opts:  map[string]any{utils.MetaBalanceLimit: float64(0)},
				UnitFactors: []*utils.UnitFactor{
					{Factor: utils.NewDecimal(1, 1)},
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(10, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
	}
	cgrEvent := &utils.CGREvent{
		Tenant: "cgrates.org",
		Event:  map[string]any{},
		APIOpts: map[string]any{
			utils.MetaUsage: utils.NewDecimal(20, 0),
		},
	}
	evChExp := &utils.EventCharges{
		Abstracts: utils.NewDecimal(20, 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "charge1",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"charge1": {
				AccountID:    "test",
				BalanceID:    "AbstractBalance1",
				Units:        utils.NewDecimal(20, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
				UnitFactorID: "factor1",
				RatingID:     "rating1",
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{
			"factor1": {Factor: utils.NewDecimal(1, 1)},
		},
		Rating: map[string]*utils.RateSInterval{
			"rating1": {
				Increments: []*utils.RateSIncrement{
					{
						RateID:         "rate1",
						CompressFactor: 1,
					},
				},
				CompressFactor: 1,
			},
		},
		Rates: map[string]*utils.IntervalRate{
			"rate1": {
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(0, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"test": {
				Tenant: "cgrates.org",
				ID:     "test",
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID:    "AbstractBalance1",
						Type:  utils.MetaAbstract,
						Units: utils.NewDecimal(1, 0),
						Opts:  map[string]any{utils.MetaBalanceLimit: float64(0)},
						UnitFactors: []*utils.UnitFactor{
							{Factor: utils.NewDecimal(1, 1)},
						},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(10, 0),
								FixedFee:     utils.NewDecimal(0, 0),
								RecurrentFee: utils.NewDecimal(0, 0),
							},
						},
					},
				},
			},
		},
	}
	charges, err := accnts.accountsDebit(context.Background(), []*utils.Account{account}, cgrEvent, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !charges.Equals(evChExp) {
		t.Errorf("Expected %v, \n received %v", utils.ToJSON(evChExp), utils.ToJSON(charges))
	}
}

func TestAccountsDebitBalanceBelowLimit(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)

	account := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "test",
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID:    "AbstractBalance1",
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(1, 0),
				Opts:  map[string]any{utils.MetaBalanceLimit: float64(2)},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
	}
	cgrEvent := &utils.CGREvent{
		Tenant: "cgrates.org",
		Event:  map[string]any{},
		APIOpts: map[string]any{
			utils.MetaUsage: utils.NewDecimal(1, 0),
		},
	}
	evChExp := &utils.EventCharges{
		Abstracts: utils.NewDecimal(0, 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "charge1",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"charge1": {
				AccountID:    "test",
				BalanceID:    "AbstractBalance1",
				Units:        utils.NewDecimal(0, 0),
				BalanceLimit: utils.NewDecimal(2, 0),
				RatingID:     "rating1",
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating: map[string]*utils.RateSInterval{
			"rating1": {
				Increments: []*utils.RateSIncrement{
					{
						RateID:         "rate1",
						CompressFactor: 1,
					},
				},
				CompressFactor: 1,
			},
		},
		Rates: map[string]*utils.IntervalRate{
			"rate1": {
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(0, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"test": {
				Tenant: "cgrates.org",
				ID:     "test",
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID:    "AbstractBalance1",
						Type:  utils.MetaAbstract,
						Units: utils.NewDecimal(1, 0),
						Opts:  map[string]any{utils.MetaBalanceLimit: float64(2)},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(1, 0),
								FixedFee:     utils.NewDecimal(0, 0),
								RecurrentFee: utils.NewDecimal(0, 0),
							},
						},
					},
				},
			},
		},
	}
	charges, err := accnts.accountsDebit(context.Background(), []*utils.Account{account}, cgrEvent, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !charges.Equals(evChExp) {
		t.Errorf("Expected %v, \n received %v", utils.ToJSON(evChExp), utils.ToJSON(charges))
	}
}

func TestAccountsDebitInsufficientConcretes(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)
	newDecimal := utils.NewDecimalFromFloat64
	for _, tc := range []struct {
		name              string
		usage             float64
		concreteUnits     float64
		wantUsage         float64
		wantCost          float64
		wantAbstractUnits float64
		wantConcreteUnits float64
	}{
		{
			name:              "partialPayment",
			usage:             3,
			concreteUnits:     1.5,
			wantUsage:         3,
			wantCost:          1.4,
			wantAbstractUnits: 3,
			wantConcreteUnits: 0.1,
		},
		{
			name:              "insufficientPayment",
			usage:             2,
			concreteUnits:     0.5,
			wantUsage:         2,
			wantCost:          0.4,
			wantAbstractUnits: 4,
			wantConcreteUnits: 0.1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			abstractBalance := &utils.Balance{
				ID:      "AbstractBalance1",
				Type:    utils.MetaAbstract,
				Units:   newDecimal(4),
				Weights: utils.DynamicWeights{{Weight: 20}},
				CostIncrements: []*utils.CostIncrement{{
					Increment:    newDecimal(1),
					FixedFee:     newDecimal(0),
					RecurrentFee: newDecimal(1),
				}},
			}
			concreteBalance := &utils.Balance{
				ID:      "ConcreteBalance1",
				Type:    utils.MetaConcrete,
				Units:   newDecimal(tc.concreteUnits),
				Weights: utils.DynamicWeights{{Weight: 10}},
				CostIncrements: []*utils.CostIncrement{{
					Increment:    newDecimal(1),
					FixedFee:     newDecimal(0),
					RecurrentFee: newDecimal(0.2),
				}},
			}
			account := &utils.Account{
				Tenant: "cgrates.org",
				ID:     "test",
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": abstractBalance,
					"ConcreteBalance1": concreteBalance,
				},
			}
			event := &utils.CGREvent{
				Tenant:  "cgrates.org",
				Event:   map[string]any{},
				APIOpts: map[string]any{utils.MetaUsage: newDecimal(tc.usage)},
			}
			charges, err := accnts.accountsDebit(context.Background(), []*utils.Account{account}, event, false, false)
			if err != nil {
				t.Fatal(err)
			}
			if charges.Abstracts.Compare(newDecimal(tc.wantUsage)) != 0 {
				t.Errorf("usage: %s, want %g", charges.Abstracts, tc.wantUsage)
			}
			if charges.Concretes.Compare(newDecimal(tc.wantCost)) != 0 {
				t.Errorf("cost: %s, want %g", charges.Concretes, tc.wantCost)
			}
			if abstractBalance.Units.Compare(newDecimal(tc.wantAbstractUnits)) != 0 {
				t.Errorf("remaining abstract units: %s, want %g", abstractBalance.Units, tc.wantAbstractUnits)
			}
			if concreteBalance.Units.Compare(newDecimal(tc.wantConcreteUnits)) != 0 {
				t.Errorf("remaining concrete units: %s, want %g", concreteBalance.Units, tc.wantConcreteUnits)
			}
		})
	}
}

func TestAccountsDebitConcreteAbstractConcrete(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)
	newDecimal := utils.NewDecimalFromFloat64
	account := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "test",
		Balances: map[string]*utils.Balance{
			"ConcreteBalance1": {
				ID:      "ConcreteBalance1",
				Type:    utils.MetaConcrete,
				Units:   newDecimal(1),
				Weights: utils.DynamicWeights{{Weight: 30}},
				CostIncrements: []*utils.CostIncrement{{
					Increment:    newDecimal(1),
					FixedFee:     newDecimal(0),
					RecurrentFee: newDecimal(1),
				}},
			},
			"AbstractBalance1": {
				ID:      "AbstractBalance1",
				Type:    utils.MetaAbstract,
				Units:   newDecimal(1),
				Weights: utils.DynamicWeights{{Weight: 20}},
				CostIncrements: []*utils.CostIncrement{{
					Increment:    newDecimal(1),
					FixedFee:     newDecimal(0),
					RecurrentFee: newDecimal(0),
				}},
			},
			"ConcreteBalance2": {
				ID:      "ConcreteBalance2",
				Type:    utils.MetaConcrete,
				Units:   newDecimal(4),
				Weights: utils.DynamicWeights{{Weight: 10}},
				CostIncrements: []*utils.CostIncrement{{
					Increment:    newDecimal(1),
					FixedFee:     newDecimal(0),
					RecurrentFee: newDecimal(2),
				}},
			},
		},
	}
	event := &utils.CGREvent{
		Tenant:  "cgrates.org",
		Event:   map[string]any{},
		APIOpts: map[string]any{utils.MetaUsage: newDecimal(3)},
	}
	charges, err := accnts.accountsDebit(context.Background(), []*utils.Account{account}, event, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if charges.Abstracts.Compare(newDecimal(3)) != 0 {
		t.Errorf("usage: %s, want 3", charges.Abstracts)
	}
	if charges.Concretes.Compare(newDecimal(3)) != 0 {
		t.Errorf("cost: %s, want 3", charges.Concretes)
	}
	wantUnitsMap := map[string]float64{
		"ConcreteBalance1": 0,
		"AbstractBalance1": 0,
		"ConcreteBalance2": 2,
	}
	for id, wantUnits := range wantUnitsMap {
		if units := account.Balances[id].Units; units.Compare(newDecimal(wantUnits)) != 0 {
			t.Errorf("%s remaining units: %s, want %g", id, units, wantUnits)
		}
	}
	var order []string
	for _, charge := range charges.Charges {
		order = append(order, charges.Accounting[charge.ChargingID].BalanceID)
	}
	wantOrder := []string{utils.MetaMockAbstract, "AbstractBalance1", utils.MetaMockAbstract}
	if !reflect.DeepEqual(order, wantOrder) {
		t.Errorf("debit order: %v, want %v", order, wantOrder)
	}
}

func TestV1AccountsForEvent(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "1004",
		Weights: utils.DynamicWeights{
			{
				FilterIDs: []string{"invalid_filter_format"},
				Weight:    20,
			},
		},
		FilterIDs: []string{"*string:~*req.Account:1004"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",

				Type:  utils.MetaAbstract,
				Units: &utils.Decimal{Big: decimal.New(0, 0)},
			},
		},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
		},
	}
	rply := make([]*utils.Account, 0)

	expected := "SERVER_ERROR: NOT_FOUND:invalid_filter_format"
	if err := accnts.V1AccountsForEvent(context.Background(), ev, &rply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	accPrf.Weights[0].FilterIDs = []string{}
	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	} else if err := accnts.V1AccountsForEvent(context.Background(), ev, &rply); err != nil {
		t.Errorf("Expected %+v, received %+v", expected, err)
	} else if !reflect.DeepEqual(rply[0], accPrf) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(rply[0]), utils.ToJSON(accPrf))
	}
}

func TestV1MaxAbstracts(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1MaxAbstracts",
		Weights: []*utils.DynamicWeight{
			{
				FilterIDs: []string{"invalid_filter"},
				Weight:    0,
			},
		},
		FilterIDs: []string{"*string:~*req.Account:1004"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 25,
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(40*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
			"ConcreteBalance2": {
				ID: "ConcreteBalance2",
				Weights: utils.DynamicWeights{
					{
						Weight:    20,
						FilterIDs: []string{"invalid_filter"},
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(213, 0),
			},
		},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "210ns",
		},
	}
	reply := utils.EventCharges{}
	expected := "SERVER_ERROR: NOT_FOUND:invalid_filter"
	if err := accnts.V1MaxAbstracts(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Weights[0].FilterIDs = []string{}

	expected = "NOT_FOUND:invalid_filter"
	if err := accnts.V1MaxAbstracts(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	delete(accPrf.Balances, "ConcreteBalance2")

	exEvCh := utils.EventCharges{
		Abstracts: utils.NewDecimal(int64(time.Second), 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "GENUUID1",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"GENUUID1": {
				AccountID:    "TestV1MaxAbstracts",
				BalanceID:    "AbstractBalance1",
				Units:        utils.NewDecimal(int64(time.Second), 0),
				BalanceLimit: utils.NewDecimal(0, 0),
				RatingID:     "GENUUID_RATING",
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating: map[string]*utils.RateSInterval{
			"GENUUID_RATING": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "RATE1",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},
		Rates: map[string]*utils.IntervalRate{
			"RATE1": {
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(0, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestV1MaxAbstracts": {
				Tenant:    "cgrates.org",
				ID:        "TestV1MaxAbstracts",
				FilterIDs: []string{"*string:~*req.Account:1004"},
				Weights: utils.DynamicWeights{
					{
						FilterIDs: []string{},
						Weight:    0,
					},
				},
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID: "AbstractBalance1",
						Weights: utils.DynamicWeights{
							{
								Weight: 25,
							},
						},
						Type:  utils.MetaAbstract,
						Units: utils.NewDecimal(39*int64(time.Second), 0),
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(int64(time.Second), 0),
								FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
								RecurrentFee: &utils.Decimal{Big: decimal.New(0, 0)},
							},
						},
					},
				},
			},
		},
	}
	if err := accnts.V1MaxAbstracts(context.Background(), ev, &reply); err != nil {
		t.Error(err)
	} else if !reply.Equals(&exEvCh) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(exEvCh), utils.ToJSON(reply))
	}
}

func TestV1MaxAbstractsNoMatchingBalance(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	// account matches the event but the only balance is filtered out
	accPrf := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "TestV1MaxAbstractsNoMatchingBalance",
		FilterIDs: []string{"*string:~*req.Account:1004"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID:        "AbstractBalance1",
				FilterIDs: []string{"*string:~*req.Foo:bar"},
				Weights: utils.DynamicWeights{
					{
						Weight: 25,
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(40*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "TestV1MaxAbstractsNoMatchingBalance",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "210ns",
		},
	}
	reply := utils.EventCharges{}
	if err := accnts.V1MaxAbstracts(context.Background(), ev, &reply); err != nil {
		t.Fatal(err)
	}
	if !reply.Equals(utils.NewEventCharges()) {
		t.Errorf("Expected empty EventCharges, received %+v", utils.ToJSON(reply))
	}
}

func TestV1DebitAbstractsForceUsage(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	const requested = 30 * time.Second
	tests := []struct {
		name        string
		available   time.Duration
		forceUsage  bool
		wantErr     error
		wantBalance time.Duration // units left after the call
	}{
		{
			name:        "fully covered is debited",
			available:   30 * time.Second,
			forceUsage:  true,
			wantErr:     nil,
			wantBalance: 0,
		},
		{
			name:        "one second short is rejected and reverted",
			available:   29 * time.Second,
			forceUsage:  true,
			wantErr:     utils.ErrInsufficientCredit,
			wantBalance: 29 * time.Second,
		},
		{
			name:        "one second short is debited without forceUsage",
			available:   29 * time.Second,
			forceUsage:  false,
			wantErr:     nil,
			wantBalance: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			acc := &utils.Account{
				Tenant:    "cgrates.org",
				ID:        "TestV1DebitAbstractsForceUsage",
				FilterIDs: []string{"*string:~*req.Account:1004"},
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID:      "AbstractBalance1",
						Weights: utils.DynamicWeights{{Weight: 25}},
						Type:    utils.MetaAbstract,
						Units:   utils.NewDecimal(int64(tt.available), 0),
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(int64(time.Second), 0),
								FixedFee:     utils.NewDecimal(0, 0),
								RecurrentFee: utils.NewDecimal(0, 0),
							},
						},
					},
				},
			}
			if err := accnts.dm.SetAccount(context.Background(), acc, true); err != nil {
				t.Fatal(err)
			}
			ev := &utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "TestV1DebitAbstractsForceUsage",
				Event: map[string]any{
					utils.AccountField: "1004",
				},
				APIOpts: map[string]any{
					utils.MetaUsage:              requested.String(),
					utils.OptsAccountsForceUsage: tt.forceUsage,
				},
			}
			reply := utils.EventCharges{}
			if err := accnts.V1DebitAbstracts(context.Background(), ev, &reply); err != tt.wantErr {
				t.Errorf("V1DebitAbstracts() err = %v, want %v", err, tt.wantErr)
			}
			dbAcc, err := accnts.dm.GetAccount(context.Background(), acc.Tenant, acc.ID)
			if err != nil {
				t.Fatal(err)
			}
			gotBalance := dbAcc.Balances["AbstractBalance1"].Units
			if wantBalance := utils.NewDecimal(int64(tt.wantBalance), 0); gotBalance.Compare(wantBalance) != 0 {
				t.Errorf("balance after = %v, want %v", gotBalance, wantBalance)
			}
		})
	}
}

func TestV1DebitAbstracts1(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1MaxAbstracts",
		Weights: []*utils.DynamicWeight{
			{
				FilterIDs: []string{"invalid_filter"},
				Weight:    0,
			},
		},
		FilterIDs: []string{"*string:~*req.Account:1004"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight:    25,
						FilterIDs: []string{"invalid_filter"},
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(40*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
			"ConcreteBalance2": {
				ID: "ConcreteBalance2",
				Weights: utils.DynamicWeights{
					{
						Weight: 20,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(213, 0), // 213 - 27
			},
		},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "TestV1DebitID",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "27s",
		},
	}
	reply := utils.EventCharges{}

	expected := "SERVER_ERROR: NOT_FOUND:invalid_filter"
	if err := accnts.V1DebitAbstracts(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Weights[0].FilterIDs = []string{}

	expected = "NOT_FOUND:invalid_filter"
	if err := accnts.V1DebitAbstracts(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Balances["AbstractBalance1"].Weights[0].FilterIDs = []string{}

	exEvCh := utils.EventCharges{
		Abstracts: utils.NewDecimal(int64(27*time.Second), 0),
		Concretes: utils.NewDecimal(27, 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "CHARGE1",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"CHARGE1": {
				AccountID:       "TestV1MaxAbstracts",
				BalanceID:       "AbstractBalance1",
				Units:           utils.NewDecimal(int64(27*time.Second), 0),
				BalanceLimit:    utils.NewDecimal(0, 0),
				RatingID:        "RATING1",
				JoinedChargeIDs: []string{"JoinedCh1"},
			},
			"JoinedCh1": {
				AccountID:    "TestV1MaxAbstracts",
				BalanceID:    "ConcreteBalance2",
				BalanceLimit: utils.NewDecimal(0, 0),
				Units:        utils.NewDecimal(27, 0),
			},
		},
		UnitFactors: make(map[string]*utils.UnitFactor),
		Rating: map[string]*utils.RateSInterval{
			"RATING1": {
				Increments: []*utils.RateSIncrement{
					{
						RateID:         "rate1",
						CompressFactor: 1,
					},
				},
				CompressFactor: 1,
			},
		},
		Rates: map[string]*utils.IntervalRate{
			"rate1": {
				RecurrentFee: utils.NewDecimal(1, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestV1MaxAbstracts": accPrf,
		},
	}
	if err := accnts.V1DebitAbstracts(context.Background(), ev, &reply); err != nil {
		t.Error(err)
	} else {
		exEvCh.Accounts["TestV1MaxAbstracts"].Balances["AbstractBalance1"].Units = utils.NewDecimal(int64(13*time.Second), 0)
		exEvCh.Accounts["TestV1MaxAbstracts"].Balances["ConcreteBalance2"].Units = utils.NewDecimal(186, 0)
		if !exEvCh.Equals(&reply) {
			t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(exEvCh), utils.ToJSON(reply))
		}
	}

	//now we'll check the debited account
	accPrf.Balances["AbstractBalance1"].Units = utils.NewDecimal(int64(13*time.Second), 0)
	accPrf.Balances["ConcreteBalance2"].Units = utils.NewDecimal(186, 0)
	if debitedAcc, err := accnts.dm.GetAccount(context.Background(), accPrf.Tenant, accPrf.ID); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(accPrf, debitedAcc) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(accPrf), utils.ToJSON(debitedAcc))
	}
}

func TestV1MaxConcretes(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1DebitAbstracts",
		Weights: []*utils.DynamicWeight{
			{
				FilterIDs: []string{"invalid_filter"},
				Weight:    0,
			},
		},
		FilterIDs: []string{"*string:~*req.Account:1004"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight:    15,
						FilterIDs: []string{"invalid_filter"},
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(40*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
			"ConcreteBalance1": {
				ID: "ConcreteBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 25,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(int64(time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
			"ConcreteBalance2": {
				ID: "ConcreteBalance2",
				Weights: utils.DynamicWeights{
					{
						Weight: 5,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(int64(30*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
		},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "TestV1DebitID",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "3m",
		},
	}
	reply := utils.EventCharges{}
	expected := "SERVER_ERROR: NOT_FOUND:invalid_filter"
	if err := accnts.V1MaxConcretes(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Weights[0].FilterIDs = []string{}

	expected = "NOT_FOUND:invalid_filter"
	if err := accnts.V1MaxConcretes(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Balances["AbstractBalance1"].Weights[0].FilterIDs = []string{}

	exEvCh := utils.EventCharges{
		Concretes: utils.NewDecimal(int64(31*time.Second), 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "GENUUID1",
				CompressFactor: 1,
			},
			{
				ChargingID:     "GENUUID2",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"GENUUID1": {
				AccountID:    "TestV1DebitAbstracts",
				BalanceID:    "ConcreteBalance1",
				Units:        utils.NewDecimal(int64(time.Second), 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
			"GENUUID2": {
				AccountID:    "TestV1DebitAbstracts",
				BalanceID:    "ConcreteBalance2",
				Units:        utils.NewDecimal(int64(30*time.Second), 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating:      map[string]*utils.RateSInterval{},
		Rates:       map[string]*utils.IntervalRate{},
		Accounts: map[string]*utils.Account{
			"TestV1DebitAbstracts": accPrf,
		},
	}
	if err := accnts.V1MaxConcretes(context.Background(), ev, &reply); err != nil {
		t.Error(err)
	} else {
		exEvCh.Accounts["TestV1DebitAbstracts"].Balances["ConcreteBalance1"].Units = utils.NewDecimal(0, 0)
		exEvCh.Accounts["TestV1DebitAbstracts"].Balances["ConcreteBalance2"].Units = utils.NewDecimal(0, 0)
		if !exEvCh.Equals(&reply) {
			//if !reflect.DeepEqual(exEvCh, reply) {
			t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(exEvCh), utils.ToJSON(reply))
		}
	}
}

func TestV1DebitConcretes(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1DebitAbstracts",
		Weights: []*utils.DynamicWeight{
			{
				FilterIDs: []string{"invalid_filter"},
				Weight:    0,
			},
		},
		FilterIDs: []string{"*string:~*req.Account:1004"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight:    15,
						FilterIDs: []string{"invalid_filter"},
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(40*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
			"ConcreteBalance1": {
				ID: "ConcreteBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 25,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(int64(time.Minute), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Minute), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
			"ConcreteBalance2": {
				ID: "ConcreteBalance2",
				Weights: utils.DynamicWeights{
					{
						Weight: 5,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(int64(30*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Minute), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
		},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	args := &utils.CGREvent{
		ID:     "TestV1DebitID",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "3m",
		},
	}
	reply := utils.EventCharges{}
	expected := "SERVER_ERROR: NOT_FOUND:invalid_filter"
	if err := accnts.V1DebitConcretes(context.Background(), args, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Weights[0].FilterIDs = []string{}

	expected = "NOT_FOUND:invalid_filter"
	if err := accnts.V1DebitConcretes(context.Background(), args, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Balances["AbstractBalance1"].Weights[0].FilterIDs = []string{}

	exEvCh := utils.EventCharges{
		Concretes: utils.NewDecimal(int64(time.Minute+30*time.Second), 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "GENUUID1",
				CompressFactor: 1,
			},
			{
				ChargingID:     "GENUUID2",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"GENUUID1": {
				AccountID:    "TestV1DebitAbstracts",
				BalanceID:    "ConcreteBalance1",
				Units:        utils.NewDecimal(60000000000, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
			"GENUUID2": {
				AccountID:    "TestV1DebitAbstracts",
				BalanceID:    "ConcreteBalance2",
				Units:        utils.NewDecimal(30000000000, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating:      map[string]*utils.RateSInterval{},
		Rates:       map[string]*utils.IntervalRate{},
		Accounts: map[string]*utils.Account{
			"TestV1DebitAbstracts": accPrf,
		},
	}
	if err := accnts.V1DebitConcretes(context.Background(), args, &reply); err != nil {
		t.Error(err)
	} else {
		exEvCh.Accounts["TestV1DebitAbstracts"].Balances["ConcreteBalance1"].Units = utils.NewDecimal(0, 0)
		exEvCh.Accounts["TestV1DebitAbstracts"].Balances["ConcreteBalance2"].Units = utils.NewDecimal(0, 0)
		if !exEvCh.Equals(&reply) {
			//if !reflect.DeepEqual(exEvCh, reply) {
			t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(exEvCh), utils.ToJSON(reply))
		}
	}

	//now we will check the debited account
	rcv, err := accnts.dm.GetAccount(context.Background(), "cgrates.org", "TestV1DebitAbstracts")
	if err != nil {
		t.Error(err)
	}
	accPrf.Balances["ConcreteBalance1"].Units = &utils.Decimal{Big: decimal.New(0, 0)}
	accPrf.Balances["ConcreteBalance2"].Units = &utils.Decimal{Big: decimal.New(0, 0)}
	if !reflect.DeepEqual(rcv, accPrf) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(accPrf), utils.ToJSON(rcv))
	}
}

func TestMultipleAccountsErr(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := []*utils.Account{
		{
			Tenant: "cgrates.org",
			ID:     "TestV1MaxAbstracts",
			Weights: []*utils.DynamicWeight{
				{
					Weight: 20,
				},
			},
			FilterIDs: []string{"*string:~*req.Account:1004"},
			Balances: map[string]*utils.Balance{
				"ConcreteBalance2": {
					ID: "ConcreteBalance2",
					Weights: utils.DynamicWeights{
						{
							Weight: 20,
						},
					},
					Type:  utils.MetaConcrete,
					Units: &utils.Decimal{Big: decimal.New(213, 0)},
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    &utils.Decimal{Big: decimal.New(1, 0)},
							FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
							RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
						},
					},
				},
			},
		},
		{
			Tenant: "cgrates.org",
			ID:     "TestV1MaxAbstracts2",
			Weights: []*utils.DynamicWeight{
				{
					Weight: 10,
				},
			},
			FilterIDs: []string{"*string:~*req.Account:1004"},
			Balances: map[string]*utils.Balance{
				"ConcreteBalance2": {
					ID: "ConcreteBalance2",
					Weights: utils.DynamicWeights{
						{
							Weight: 10,
						},
					},
					Type:  utils.MetaConcrete,
					Units: &utils.Decimal{Big: decimal.New(213, 0)},
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    &utils.Decimal{Big: decimal.New(1, 0)},
							FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
							RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
						},
					},
				},
			},
		},
		{
			Tenant: "cgrates.org",
			ID:     "TestV1MaxAbstracts3",
			Weights: []*utils.DynamicWeight{
				{
					FilterIDs: []string{"invalid_format"},
					Weight:    5,
				},
			},
			FilterIDs: []string{"*string:~*req.Account:1004"},
			Balances: map[string]*utils.Balance{
				"ConcreteBalance2": {
					ID: "ConcreteBalance2",
					Weights: utils.DynamicWeights{
						{
							Weight: 20,
						},
					},
					Type:  utils.MetaConcrete,
					Units: &utils.Decimal{Big: decimal.New(213, 0)},
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    &utils.Decimal{Big: decimal.New(1, 0)},
							FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
							RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
						},
					},
				},
			},
		},
	}

	args := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
			utils.Usage:        "210ns",
		},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf[0], true); err != nil {
		t.Error(err)
	}
	if err := accnts.dm.SetAccount(context.Background(), accPrf[1], true); err != nil {
		t.Error(err)
	}
	if err := accnts.dm.SetAccount(context.Background(), accPrf[2], true); err != nil {
		t.Error(err)
	}

	expected := "NOT_FOUND:invalid_format"
	if _, _, err := accnts.matchingLockedAccountsForEvent(context.Background(), "cgrates.org", args,
		[]string{"TestV1MaxAbstracts", "TestV1MaxAbstracts2", "TestV1MaxAbstracts3"}, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	expected = "NOT_FOUND:invalid_format"
	if _, _, err := accnts.matchingLockedAccountsForEvent(context.Background(), "cgrates.org", args,
		[]string{"TestV1MaxAbstracts", "TestV1MaxAbstracts2", "TestV1MaxAbstracts3"}, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
}

func TestV1ActionSetBalance(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	args := &utils.ArgsActSetBalance{
		Reset: false,
	}
	var reply string

	args.AccountID = ""
	expected := "MANDATORY_IE_MISSING: [AccountID]"
	if err := accnts.V1ActionSetBalance(context.Background(), args, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	args.AccountID = "TestV1ActionSetBalance"

	expected = "MANDATORY_IE_MISSING: [Diktats]"
	if err := accnts.V1ActionSetBalance(context.Background(), args, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	args.Diktats = []*utils.BalDiktat{
		{
			Path:  "*balance.AbstractBalance1",
			Value: "10",
		},
	}

	expected = "WRONG_PATH"
	if err := accnts.V1ActionSetBalance(context.Background(), args, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	args.Diktats = []*utils.BalDiktat{
		{
			Path:  "*balance.AbstractBalance1.Units",
			Value: "10",
		},
	}
	args.Tenant = "cgrates.org"
	if err := accnts.V1ActionSetBalance(context.Background(), args, &reply); err != nil {
		t.Error(err)
	} else if reply != utils.OK {
		t.Error("Unexpected status reply", reply)
	}

	expectedAcc := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1ActionSetBalance",
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID:    "AbstractBalance1",
				Type:  utils.MetaConcrete,
				Units: &utils.Decimal{Big: decimal.New(10, 0)},
				CostIncrements: []*utils.CostIncrement{
					{
						FilterIDs:    []string{"*string:~*req.ToR:*voice"},
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
					{
						FilterIDs:    []string{"*string:~*req.ToR:*data"},
						Increment:    utils.NewDecimal(1024*1024, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
					{
						FilterIDs:    []string{"*string:~*req.ToR:*sms"},
						Increment:    utils.NewDecimal(1, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
	}
	if rcv, err := accnts.dm.GetAccount(context.Background(), args.Tenant, args.AccountID); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(expectedAcc, rcv) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(expectedAcc), utils.ToJSON(rcv))
	}
}

func TestV1ActionRemoveBalance(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	//firstly we will set a balance in order to remove it
	argsSet := &utils.ArgsActSetBalance{
		AccountID: "TestV1ActionRemoveBalance",
		Tenant:    "cgrates.org",
		Diktats: []*utils.BalDiktat{
			{
				Path:  "*balance.AbstractBalance1.Units",
				Value: "10",
			},
		},
		Reset: false,
	}
	var reply string

	if err := accnts.V1ActionSetBalance(context.Background(), argsSet, &reply); err != nil {
		t.Error(err)
	} else if reply != utils.OK {
		t.Error("Unexpected status reply", reply)
	}

	//remove it
	args := &utils.ArgsActRemoveBalances{}

	expected := "MANDATORY_IE_MISSING: [AccountID]"
	if err := accnts.V1ActionRemoveBalance(context.Background(), args, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	args.AccountID = "TestV1ActionRemoveBalance"

	expected = "MANDATORY_IE_MISSING: [BalanceIDs]"
	if err := accnts.V1ActionRemoveBalance(context.Background(), args, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	args.BalanceIDs = []string{"AbstractBalance1"}

	expected = utils.ErrNoDatabaseConn.Error()
	dbMock := &engine.DataDBMock{
		GetAccountDrvF: func(context.Context, string, string) (*utils.Account, error) {
			return nil, utils.ErrNoDatabaseConn
		},
	}
	accnts.dm = engine.NewDataManager(engine.NewDBConnManager(
		map[string]engine.DataDB{utils.MetaDefault: dbMock}, cfg.DbCfg()), cfg, nil, locker)
	accnts.dm.SetCache(cacheS)
	if err := accnts.V1ActionRemoveBalance(context.Background(), args, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	dbCm := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	accnts.dm = engine.NewDataManager(dbCm, cfg, nil, locker)
	accnts.dm.SetCache(cacheS)

	if err := accnts.V1ActionRemoveBalance(context.Background(), args, &reply); err != nil {
		t.Error(err)
	} else if reply != utils.OK {
		t.Error("Unexpected status reply", reply)
	}
}

// TestV1DebitAbstractsEventCharges is designed to cover multiple EventCharges merges
func TestV1DebitAbstractsEventCharges(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltrS := engine.NewFilterS(cfg, nil, dm)

	// set the internal AttributeS within connMngr
	attrSConn := make(chan birpc.ClientConnector, 1)
	attrSrv, _ := birpc.NewServiceWithMethodsRename(attributes.NewAttributeService(dm, fltrS, nil, cfg), utils.AttributeSv1, true, func(key string) (newKey string) { return strings.TrimPrefix(key, utils.V1Prfx) }) // update the name of the functions
	attrSConn <- attrSrv
	cfg.AccountSCfg().Conns[utils.MetaAttributes] = []*config.DynamicConns{{ConnIDs: []string{utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAttributes)}}}
	// Set the internal rateS within connMngr
	rateSConn := make(chan birpc.ClientConnector, 1)
	rateSrv, _ := birpc.NewServiceWithMethodsRename(rates.NewRateS(cfg, fltrS, dm), utils.RateSv1, true, func(key string) (newKey string) {
		return strings.TrimPrefix(key, utils.V1Prfx)
	}) // update the name of the functions
	rateSConn <- rateSrv

	cfg.AccountSCfg().Conns[utils.MetaRates] = []*config.DynamicConns{{ConnIDs: []string{utils.ConcatenatedKey(utils.MetaInternal, utils.MetaRates)}}}

	connMngr := engine.NewConnManager(cfg)
	connMngr.SetCache(cacheS)
	connMngr.AddInternalConn(utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAttributes), utils.AttributeSv1, attrSConn)
	connMngr.AddInternalConn(utils.ConcatenatedKey(utils.MetaInternal, utils.MetaRates), utils.RateSv1, rateSConn)

	// provision the data
	atrPrfl := &utils.AttributeProfile{
		Tenant: utils.CGRateSorg,
		ID:     "ATTR_ATTACH_RATES_PROFILE_RP_2",
		Attributes: []*utils.Attribute{
			{
				Path:  "*opts.RateSProfile",
				Type:  utils.MetaConstant,
				Value: utils.NewRSRParsersMustCompile("RP_2", utils.InfieldSep),
			},
		},
		Blockers: utils.DynamicBlockers{
			{
				Blocker: false,
			},
		},
	}
	if err := dm.SetAttributeProfile(context.Background(), atrPrfl, true); err != nil {
		t.Error(err)
	}

	rtPflls := []*utils.RateProfile{
		{
			Tenant: utils.CGRateSorg,
			ID:     "RP_1",
			Rates: map[string]*utils.Rate{
				"RT_1": {
					ID: "RT_1", // lower preference, matching always
					IntervalRates: []*utils.IntervalRate{
						{
							IntervalStart: utils.NewDecimal(0, 0),
							RecurrentFee:  utils.NewDecimal(1, 2), // 0.01 per second
							Unit:          utils.NewDecimal(int64(time.Second), 0),
							Increment:     utils.NewDecimal(int64(time.Second), 0),
						},
					},
				},
			}},
		{
			Tenant:    utils.CGRateSorg,
			ID:        "RP_2", // higher preference, only matching with filter
			FilterIDs: []string{"*string:~*opts.RateSProfile:RP_2"},
			Weights: utils.DynamicWeights{
				{
					Weight: 10,
				},
			},
			Rates: map[string]*utils.Rate{
				"RT_2": {
					ID: "RT_2",
					IntervalRates: []*utils.IntervalRate{
						{
							IntervalStart: utils.NewDecimal(0, 0),
							RecurrentFee:  utils.NewDecimal(2, 2), // 0.02 per second
							Unit:          utils.NewDecimal(int64(time.Second), 0),
							Increment:     utils.NewDecimal(int64(time.Second), 0),
						},
						{
							IntervalStart: utils.NewDecimal(int64(time.Minute), 0),
							FixedFee:      utils.NewDecimal(1, 1), // 0.1 for the rest of call
							Unit:          utils.NewDecimal(int64(time.Second), 0),
							Increment:     utils.NewDecimal(int64(time.Second), 0),
						},
					},
				},
			}},
	}
	for _, rtPfl := range rtPflls {
		if err := dm.SetRateProfile(context.Background(), rtPfl, false, true); err != nil {
			t.Error(err)
		}
	}

	accnts := NewAccountS(cfg, fltrS, connMngr, dm)

	ab1ID := "AB1"
	ab2ID := "AB2"
	ab3ID := "AB3"
	cb1ID := "CB1"
	cb2ID := "CB2"
	// populate the Account
	acnt1 := &utils.Account{
		Tenant: utils.CGRateSorg,
		ID:     "TestV1DebitAbstractsEventCharges1",
		Weights: utils.DynamicWeights{
			{
				Weight: 10,
			},
		},
		Balances: map[string]*utils.Balance{
			ab1ID: { // cost: 0.4 connectFee plus 0.2 per minute, available 2 minutes, should remain  10s
				ID:   ab1ID,
				Type: utils.MetaAbstract,
				Weights: utils.DynamicWeights{
					{
						Weight: 40,
					},
				},
				// RecurrentFee/Increment
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Minute), 0),
						FixedFee:     utils.NewDecimal(4, 1), // 0.4
						RecurrentFee: utils.NewDecimal(2, 1), // 0.2 per minute
					},
				},
				Units: utils.NewDecimal(int64(130*time.Second), 0), // 2 Minute 10s, rest 10s
			},
			// total 0.8 needs to be debited from CB1, with UnitFactor will be 0.8 * 100
			cb1ID: { // paying the AB1 plus own debit of 0.1 per second, limit of -200 cents
				ID:   cb1ID,
				Type: utils.MetaConcrete,
				Weights: utils.DynamicWeights{
					{
						Weight: 30,
					},
				},
				Opts: map[string]any{
					utils.MetaBalanceLimit: -200.0,
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						RecurrentFee: utils.NewDecimal(1, 1), // 0.1 per second
					},
				},
				UnitFactors: []*utils.UnitFactor{
					{
						Factor: utils.NewDecimal(100, 0), // EuroCents
					},
				},
				Units: utils.NewDecimal(80, 0), // 80 EuroCents for the debit from AB1, rest for 20 seconds of limit
			},
			// 2m20s ABSTR, 2.8 CONCR
			ab2ID: { // continues debitting after CB1, 0 cost in increments of seconds, maximum of 1 minute
				ID:   ab2ID,
				Type: utils.MetaAbstract,
				Weights: utils.DynamicWeights{
					{
						Weight: 20,
					},
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						RecurrentFee: utils.NewDecimal(0, 0)},
				},
				Units: utils.NewDecimal(int64(1*time.Minute), 0), // 1 Minute, no cost
			},
			// 3m20s ABSTR, 2.8 CONCR
			ab3ID: { // not matching due to filter
				ID:        ab3ID,
				Type:      utils.MetaAbstract,
				FilterIDs: []string{"*string:*~req.Account:AnotherAccount"},
				Weights: utils.DynamicWeights{
					{
						Weight: 10,
					},
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						RecurrentFee: utils.NewDecimal(1, 0)},
				},
				Units: utils.NewDecimal(int64(60*time.Second), 0), // 1 Minute
			},
			//3m20s ABSTR 2.8 CONCR
			cb2ID: { //125s with rating from RateS (1.25/0.01 from rates)
				ID:   cb2ID,
				Type: utils.MetaConcrete,
				CostIncrements: []*utils.CostIncrement{
					{
						Increment: utils.NewDecimal(int64(time.Second), 0),
					},
				},
				AttributeIDs: []string{utils.MetaNone},
				Units:        utils.NewDecimal(125, 2), // 1.25
			},
			//5m25s ABSTR, 4.05 CONCR
		},
	}
	if err := dm.SetAccount(context.Background(), acnt1, true); err != nil {
		t.Error(err)
	}

	acnt2 := &utils.Account{
		Tenant: utils.CGRateSorg,
		ID:     "TestV1DebitAbstractsEventCharges2",
		Balances: map[string]*utils.Balance{
			ab1ID: { // cost: 0.4 connectFee plus 0.2 per minute, available 2 minutes, should remain  10 units
				ID:   ab1ID,
				Type: utils.MetaAbstract,
				Weights: utils.DynamicWeights{
					{
						Weight: 30,
					},
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Minute), 0),
						FixedFee:     utils.NewDecimal(4, 1),  // 0.4
						RecurrentFee: utils.NewDecimal(2, 1)}, // 0.2 per minute
				},
				UnitFactors: []*utils.UnitFactor{
					{
						Factor: utils.NewDecimal(1, 9), // Nanoseconds
					},
				},
				Units: utils.NewDecimal(130, 0),
			},
			//7m25s ABSTR, 4.05 CONCR
			cb1ID: { // absorb all costs, standard rating used when primary debiting
				ID:   cb1ID,
				Type: utils.MetaConcrete,
				Weights: utils.DynamicWeights{
					{
						Weight: 20,
					},
				},
				AttributeIDs: []string{utils.MetaNone},
				Units:        utils.NewDecimal(5, 1), //0.5 covering partially the AB1
			},
			// 7m25s ABSTR, 4.55 CONCR
			cb2ID: { // absorb all costs, standard rating used when primary debiting
				ID:   cb2ID,
				Type: utils.MetaConcrete,
				Opts: map[string]any{
					utils.MetaBalanceUnlimited: true,
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment: utils.NewDecimal(int64(time.Second), 0),
					},
				},
				AttributeIDs: []string{"ATTR_ATTACH_RATES_PROFILE_RP_2"},
				Units:        utils.NewDecimal(35, 2), //0.3 + 0.05 covering 5s  it's own with RateS
				// ToDo: change rating with a lower preference here, should have multiple groups also // RateProfileIDs: ["TWOCENTS"]
			},
			// 7m25s ABSTR, 4.85 CONCR to cover the AB1

			// 7m26S ABSTR, 4.95 CONCR with remaining flat covered by CB2 with RateS, RP_2, -0.05 on CB2

		},
	}
	if err := dm.SetAccount(context.Background(), acnt2, true); err != nil {
		t.Error(err)
	}

	args := &utils.CGREvent{
		ID:     "TestV1DebitAbstractsEventCharges",
		Tenant: utils.CGRateSorg,
		APIOpts: map[string]any{
			utils.MetaUsage: "7m26s",
		},
	}
	var rcvEC utils.EventCharges
	if err := accnts.V1DebitAbstracts(context.Background(), args, &rcvEC); err != nil {
		t.Error(err)
	}

	// expected EventCharges
	eEvChgs := &utils.EventCharges{
		Abstracts: utils.NewDecimal(446000000000, 0),
		Concretes: utils.NewDecimal(495, 2),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "ACCOUNT5",
				CompressFactor: 1,
			},
			{
				ChargingID:     "ACCOUNT6",
				CompressFactor: 1,
			},
			{
				ChargingID:     "ACCOUNT3",
				CompressFactor: 1,
			},
			{
				ChargingID:     "ACCOUNT4",
				CompressFactor: 1,
			},
			{
				ChargingID:     "ACCOUNT2",
				CompressFactor: 1,
			},
			{
				ChargingID:     "ACCOUNT1",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"account1_joinedcharges": {
				AccountID: "TestV1DebitAbstractsEventCharges2",
				BalanceID: "CB2",
				Units:     utils.NewDecimal(1, 1),
			},
			"ACCOUNT2": {
				AccountID:       "TestV1DebitAbstractsEventCharges2",
				BalanceID:       "AB1",
				Units:           utils.NewDecimal(int64(120*time.Second), 0),
				BalanceLimit:    utils.NewDecimal(0, 0),
				UnitFactorID:    "UF3",
				RatingID:        "account2_rating",
				JoinedChargeIDs: []string{"account2_joinedcharges", "account2_joinedcharges2"},
			},
			"ACCOUNT3": {
				AccountID:    "TestV1DebitAbstractsEventCharges1",
				BalanceID:    "AB2",
				Units:        utils.NewDecimal(int64(time.Minute), 0), //6.000000000e+10,
				BalanceLimit: utils.NewDecimal(0, 0),
				RatingID:     "account3_rating",
			},
			"account4_joinedcharges": {
				AccountID:    "TestV1DebitAbstractsEventCharges1",
				BalanceID:    "CB2",
				Units:        utils.NewDecimal(125, 2),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
			"ACCOUNT5": {
				AccountID:       "TestV1DebitAbstractsEventCharges1",
				BalanceID:       "AB1",
				Units:           utils.NewDecimal(int64(120*time.Second), 0),
				BalanceLimit:    utils.NewDecimal(0, 0),
				RatingID:        "account5_rating",
				JoinedChargeIDs: []string{"account5_joinedcharges"},
			},
			"account6_joinedcharges": {
				AccountID:    "TestV1DebitAbstractsEventCharges1",
				BalanceID:    "CB1",
				Units:        utils.NewDecimal(2, 0),
				BalanceLimit: utils.SubstractDecimal(utils.NewDecimal(200, 0), utils.NewDecimal(400, 0)), // this should be -200
				UnitFactorID: "UF1",
			},
			"ACCOUNT4": {
				AccountID:       "TestV1DebitAbstractsEventCharges1",
				BalanceID:       utils.MetaMockAbstract,
				Units:           utils.NewDecimal(int64(125*time.Second), 0), // 125s
				RatingID:        "account4_rating",
				JoinedChargeIDs: []string{"account4_joinedcharges"},
			},
			"account2_joinedcharges2": {
				AccountID: "TestV1DebitAbstractsEventCharges2",
				BalanceID: "CB2",
				Units:     utils.NewDecimal(3, 1),
			},
			"account2_joinedcharges": {
				AccountID:    "TestV1DebitAbstractsEventCharges2",
				BalanceID:    "CB1",
				Units:        utils.NewDecimal(5, 1),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
			"account5_joinedcharges": {
				AccountID:    "TestV1DebitAbstractsEventCharges1",
				BalanceID:    "CB1",
				Units:        utils.NewDecimal(8, 1),
				BalanceLimit: utils.SubstractDecimal(utils.NewDecimal(200, 0), utils.NewDecimal(400, 0)), // this should be -200
				UnitFactorID: "UF2",
			},
			"ACCOUNT6": {
				AccountID:       "TestV1DebitAbstractsEventCharges1",
				BalanceID:       utils.MetaMockAbstract,
				Units:           utils.NewDecimal(int64(20*time.Second), 0), // 2.000000000e+10,
				RatingID:        "account6_rating",
				JoinedChargeIDs: []string{"account6_joinedcharges"},
			},
			"ACCOUNT1": {
				AccountID:       "TestV1DebitAbstractsEventCharges2",
				BalanceID:       utils.MetaMockAbstract,
				Units:           utils.NewDecimal(int64(time.Second), 0),
				RatingID:        "account1_rating",
				JoinedChargeIDs: []string{"account1_joinedcharges"},
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{
			"UF1": {
				Factor: utils.NewDecimal(100, 0),
			},
			"UF2": {
				Factor: utils.NewDecimal(100, 0),
			},
			"UF3": {
				Factor: utils.NewDecimal(1, 9), // Nanoseconds
			},
		},
		Rating: map[string]*utils.RateSInterval{
			"account3_rating": {
				Increments: []*utils.RateSIncrement{{
					RateIntervalIndex: 0,
					RateID:            "rate1",
					CompressFactor:    1,
				}},
				CompressFactor: 1,
			},
			"account2_rating": {
				Increments: []*utils.RateSIncrement{{
					RateIntervalIndex: 0,
					RateID:            "rate4",
					CompressFactor:    1,
				}},
				CompressFactor: 1,
			},
			"account1_rating": {
				Increments: []*utils.RateSIncrement{{
					RateIntervalIndex: 0,
					RateID:            "rate5",
					CompressFactor:    1,
				}},
				CompressFactor: 1,
			},
			"account5_rating": {
				Increments: []*utils.RateSIncrement{{
					RateIntervalIndex: 0,
					RateID:            "rate6",
					CompressFactor:    1,
				}},
				CompressFactor: 1,
			},
			"account6_rating": {
				Increments: []*utils.RateSIncrement{{
					RateIntervalIndex: 0,
					RateID:            "rate3",
					CompressFactor:    1,
				}},
				CompressFactor: 1,
			},
			"account4_rating": {
				Increments: []*utils.RateSIncrement{{
					RateIntervalIndex: 0,
					RateID:            "rate2",
					CompressFactor:    1,
				}},
				CompressFactor: 1,
			},
		},
		Rates: map[string]*utils.IntervalRate{
			"rate1": {
				RecurrentFee: utils.NewDecimal(0, 0),
			},
			"rate3": {
				RecurrentFee: utils.NewDecimal(1, 1),
			},
			"rate4": {
				FixedFee:     utils.NewDecimal(4, 1),
				RecurrentFee: utils.NewDecimal(2, 1),
			},
			"rate2": {},
			"rate5": {},
			"rate6": {
				FixedFee:     utils.NewDecimal(4, 1),
				RecurrentFee: utils.NewDecimal(2, 1),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestV1DebitAbstractsEventCharges1": acnt1,
			"TestV1DebitAbstractsEventCharges2": acnt2,
		},
	}

	acnt1.Balances[ab1ID].Units = utils.NewDecimal(int64(10*time.Second), 0)
	acnt1.Balances[cb1ID].Units = utils.NewDecimal(-200, 0)
	acnt1.Balances[ab2ID].Units = utils.SumDecimal(&utils.Decimal{Big: utils.NewDecimal(0, 0).Neg(utils.NewDecimal(1, 0).Big)}, utils.NewDecimal(1, 0)) // negative 0
	acnt1.Balances[cb2ID].Units = utils.NewDecimal(0, 0)
	if rcv, err := dm.GetAccount(context.Background(), acnt1.Tenant, acnt1.ID); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(rcv, acnt1) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(acnt1), utils.ToJSON(rcv))
	}

	acnt2.Balances[ab1ID].Units = utils.NewDecimal(10000000000, 9)
	acnt2.Balances[cb1ID].Units = utils.NewDecimal(0, 0)
	acnt2.Balances[cb2ID].Units = utils.SubstractDecimal(utils.NewDecimal(1, 0), utils.NewDecimal(105, 2)) // -0.05
	if rcv, err := dm.GetAccount(context.Background(), acnt2.Tenant, acnt2.ID); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(rcv, acnt2) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(acnt2), utils.ToJSON(rcv))
	}

	// now we will change the units because both accounts were debited
	// compare these 2 eventCHarges
	eEvChgs.Accounts["TestV1DebitAbstractsEventCharges1"].Balances[ab1ID].Units = utils.NewDecimal(int64(10*time.Second), 0)
	eEvChgs.Accounts["TestV1DebitAbstractsEventCharges1"].Balances[cb1ID].Units = utils.NewDecimal(-200, 0)
	eEvChgs.Accounts["TestV1DebitAbstractsEventCharges1"].Balances[ab2ID].Units = utils.SumDecimal(&utils.Decimal{Big: utils.NewDecimal(0, 0).Neg(utils.NewDecimal(1, 0).Big)}, utils.NewDecimal(1, 0)) // negative 0
	eEvChgs.Accounts["TestV1DebitAbstractsEventCharges1"].Balances[cb2ID].Units = utils.NewDecimal(0, 0)
	eEvChgs.Accounts["TestV1DebitAbstractsEventCharges2"].Balances[ab1ID].Units = utils.NewDecimal(10000000000, 9)
	eEvChgs.Accounts["TestV1DebitAbstractsEventCharges2"].Balances[cb1ID].Units = utils.NewDecimal(0, 0)
	eEvChgs.Accounts["TestV1DebitAbstractsEventCharges2"].Balances[cb2ID].Units = utils.SubstractDecimal(utils.NewDecimal(1, 0), utils.NewDecimal(105, 2)) // -0.05
	if !eEvChgs.Equals(&rcvEC) {
		t.Errorf("expecting: %s, \nreceived: %s\n", utils.ToJSON(eEvChgs), utils.ToJSON(rcvEC))
	}
}

func TestV1DebitAbstractsEventChargesWithRefundCharges(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltrS := engine.NewFilterS(cfg, nil, dm)

	// set the internal AttributeS within connMngr
	attrSConn := make(chan birpc.ClientConnector, 1)
	attrSrv, _ := birpc.NewServiceWithMethodsRename(attributes.NewAttributeService(dm, fltrS, nil, cfg), utils.AttributeSv1, true, func(key string) (newKey string) { return strings.TrimPrefix(key, utils.V1Prfx) }) // update the name of the functions
	attrSConn <- attrSrv
	cfg.AccountSCfg().Conns[utils.MetaAttributes] = []*config.DynamicConns{{ConnIDs: []string{utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAttributes)}}}
	// Set the internal rateS within connMngr
	rateSConn := make(chan birpc.ClientConnector, 1)
	rateSrv, _ := birpc.NewServiceWithMethodsRename(rates.NewRateS(cfg, fltrS, dm), utils.RateSv1, true, func(key string) (newKey string) {
		return strings.TrimPrefix(key, utils.V1Prfx)
	}) // update the name of the functions
	rateSConn <- rateSrv

	cfg.AccountSCfg().Conns[utils.MetaRates] = []*config.DynamicConns{{ConnIDs: []string{utils.ConcatenatedKey(utils.MetaInternal, utils.MetaRates)}}}

	connMngr := engine.NewConnManager(cfg)
	connMngr.SetCache(cacheS)
	connMngr.AddInternalConn(utils.ConcatenatedKey(utils.MetaInternal, utils.MetaAttributes), utils.AttributeSv1, attrSConn)
	connMngr.AddInternalConn(utils.ConcatenatedKey(utils.MetaInternal, utils.MetaRates), utils.RateSv1, rateSConn)

	// provision the data
	atrPrfl := &utils.AttributeProfile{
		Tenant: utils.CGRateSorg,
		ID:     "ATTR_ATTACH_RATES_PROFILE_RP_2",
		Attributes: []*utils.Attribute{
			{
				Path:  "*opts.RateSProfile",
				Type:  utils.MetaConstant,
				Value: utils.NewRSRParsersMustCompile("RP_2", utils.InfieldSep),
			},
		},
		Blockers: utils.DynamicBlockers{
			{
				Blocker: false,
			},
		},
	}
	if err := dm.SetAttributeProfile(context.Background(), atrPrfl, true); err != nil {
		t.Error(err)
	}

	rtPflls := []*utils.RateProfile{
		{
			Tenant: utils.CGRateSorg,
			ID:     "RP_1",
			Rates: map[string]*utils.Rate{
				"RT_1": {
					ID: "RT_1", // lower preference, matching always
					IntervalRates: []*utils.IntervalRate{
						{
							IntervalStart: utils.NewDecimal(0, 0),
							RecurrentFee:  utils.NewDecimal(1, 2), // 0.01 per second
							Unit:          utils.NewDecimal(int64(time.Second), 0),
							Increment:     utils.NewDecimal(int64(time.Second), 0),
						},
					},
				},
			}},
		{
			Tenant:    utils.CGRateSorg,
			ID:        "RP_2", // higher preference, only matching with filter
			FilterIDs: []string{"*string:~*opts.RateSProfile:RP_2"},
			Weights: utils.DynamicWeights{
				{
					Weight: 10,
				},
			},
			Rates: map[string]*utils.Rate{
				"RT_2": {
					ID: "RT_2",
					IntervalRates: []*utils.IntervalRate{
						{
							IntervalStart: utils.NewDecimal(0, 0),
							RecurrentFee:  utils.NewDecimal(2, 2), // 0.02 per second
							Unit:          utils.NewDecimal(int64(time.Second), 0),
							Increment:     utils.NewDecimal(int64(time.Second), 0),
						},
						{
							IntervalStart: utils.NewDecimal(int64(time.Minute), 0),
							FixedFee:      utils.NewDecimal(1, 1), // 0.1 for the rest of call
							Unit:          utils.NewDecimal(int64(time.Second), 0),
							Increment:     utils.NewDecimal(int64(time.Second), 0),
						},
					},
				},
			}},
	}
	for _, rtPfl := range rtPflls {
		if err := dm.SetRateProfile(context.Background(), rtPfl, false, true); err != nil {
			t.Error(err)
		}
	}

	accnts := NewAccountS(cfg, fltrS, connMngr, dm)

	ab1ID := "AB1"
	ab2ID := "AB2"
	ab3ID := "AB3"
	cb1ID := "CB1"
	cb2ID := "CB2"
	// populate the Account
	acnt1 := &utils.Account{
		Tenant: utils.CGRateSorg,
		ID:     "TestV1DebitAbstractsEventCharges1",
		Weights: utils.DynamicWeights{
			{
				Weight: 10,
			},
		},
		Balances: map[string]*utils.Balance{
			ab1ID: { // cost: 0.4 connectFee plus 0.2 per minute, available 2 minutes, should remain  10s
				ID:   ab1ID,
				Type: utils.MetaAbstract,
				Weights: utils.DynamicWeights{
					{
						Weight: 40,
					},
				},
				// RecurrentFee/Increment
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Minute), 0),
						FixedFee:     utils.NewDecimal(4, 1), // 0.4
						RecurrentFee: utils.NewDecimal(2, 1), // 0.2 per minute
					},
				},
				Units: utils.NewDecimal(int64(130*time.Second), 0), // 2 Minute 10s, rest 10s
			},
			// total 0.8 needs to be debited from CB1, with UnitFactor will be 0.8 * 100
			cb1ID: { // paying the AB1 plus own debit of 0.1 per second, limit of -200 cents
				ID:   cb1ID,
				Type: utils.MetaConcrete,
				Weights: utils.DynamicWeights{
					{
						Weight: 30,
					},
				},
				Opts: map[string]any{
					utils.MetaBalanceLimit: -200.0,
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						RecurrentFee: utils.NewDecimal(1, 1), // 0.1 per second
					},
				},
				UnitFactors: []*utils.UnitFactor{
					{
						Factor: utils.NewDecimal(100, 0), // EuroCents
					},
				},
				Units: utils.NewDecimal(800, 1), // 80 EuroCents for the debit from AB1, rest for 20 seconds of limit
			},
			// 2m20s ABSTR, 2.8 CONCR
			ab2ID: { // continues debitting after CB1, 0 cost in increments of seconds, maximum of 1 minute
				ID:   ab2ID,
				Type: utils.MetaAbstract,
				Weights: utils.DynamicWeights{
					{
						Weight: 20,
					},
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						RecurrentFee: utils.NewDecimal(0, 0)},
				},
				Units: utils.NewDecimal(int64(1*time.Minute), 0), // 1 Minute, no cost
			},
			// 3m20s ABSTR, 2.8 CONCR
			ab3ID: { // not matching due to filter
				ID:        ab3ID,
				Type:      utils.MetaAbstract,
				FilterIDs: []string{"*string:*~req.Account:AnotherAccount"},
				Weights: utils.DynamicWeights{
					{
						Weight: 10,
					},
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						RecurrentFee: utils.NewDecimal(1, 0)},
				},
				Units: utils.NewDecimal(int64(60*time.Second), 0), // 1 Minute
			},
			//3m20s ABSTR 2.8 CONCR
			cb2ID: { //125s with rating from RateS (1.25/0.01 from rates)
				ID:   cb2ID,
				Type: utils.MetaConcrete,
				CostIncrements: []*utils.CostIncrement{
					{
						Increment: utils.NewDecimal(int64(time.Second), 0),
					},
				},
				AttributeIDs: []string{utils.MetaNone},
				Units:        utils.NewDecimal(125, 2), // 1.25
			},
			//5m25s ABSTR, 4.05 CONCR
		},
	}
	if err := dm.SetAccount(context.Background(), acnt1, true); err != nil {
		t.Error(err)
	}

	acnt2 := &utils.Account{
		Tenant: utils.CGRateSorg,
		ID:     "TestV1DebitAbstractsEventCharges2",
		Balances: map[string]*utils.Balance{
			ab1ID: { // cost: 0.4 connectFee plus 0.2 per minute, available 2 minutes, should remain  10 units
				ID:   ab1ID,
				Type: utils.MetaAbstract,
				Weights: utils.DynamicWeights{
					{
						Weight: 30,
					},
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Minute), 0),
						FixedFee:     utils.NewDecimal(4, 1),  // 0.4
						RecurrentFee: utils.NewDecimal(2, 1)}, // 0.2 per minute
				},
				UnitFactors: []*utils.UnitFactor{
					{
						Factor: utils.NewDecimal(1, 9), // Nanoseconds
					},
				},
				Units: utils.NewDecimal(130000000000, 9), // this is 130 units (130.000000000) for comparing this test
			},
			//7m25s ABSTR, 4.05 CONCR
			cb1ID: { // absorb all costs, standard rating used when primary debiting
				ID:   cb1ID,
				Type: utils.MetaConcrete,
				Weights: utils.DynamicWeights{
					{
						Weight: 20,
					},
				},
				AttributeIDs: []string{utils.MetaNone},
				Units:        utils.NewDecimal(5, 1), //0.5 covering partially the AB1
			},
			// 7m25s ABSTR, 4.55 CONCR
			cb2ID: { // absorb all costs, standard rating used when primary debiting
				ID:   cb2ID,
				Type: utils.MetaConcrete,
				Opts: map[string]any{
					utils.MetaBalanceUnlimited: true,
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment: utils.NewDecimal(int64(time.Second), 0),
					},
				},
				AttributeIDs: []string{"ATTR_ATTACH_RATES_PROFILE_RP_2"},
				Units:        utils.NewDecimal(35, 2), //0.3 + 0.05 covering 5s  it's own with RateS
				// ToDo: change rating with a lower preference here, should have multiple groups also // RateProfileIDs: ["TWOCENTS"]
			},
			// 7m25s ABSTR, 4.85 CONCR to cover the AB1

			// 7m26S ABSTR, 4.95 CONCR with remaining flat covered by CB2 with RateS, RP_2, -0.05 on CB2

		},
	}
	if err := dm.SetAccount(context.Background(), acnt2, true); err != nil {
		t.Error(err)
	}

	args := &utils.CGREvent{
		ID:     "TestV1DebitAbstractsEventCharges",
		Tenant: utils.CGRateSorg,
		APIOpts: map[string]any{
			utils.MetaUsage: "7m26s",
		},
	}
	var rcvEC utils.EventCharges
	if err := accnts.V1DebitAbstracts(context.Background(), args, &rcvEC); err != nil {
		t.Error(err)
	}

	// as we debited our accounts, we should compare our costs (abstracts and concretes)

	abstracts := utils.NewDecimal(int64(7*time.Minute+26*time.Second), 0)
	concretes := utils.NewDecimal(495, 2)
	if !reflect.DeepEqual(rcvEC.Abstracts, abstracts) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(abstracts), utils.ToJSON(rcvEC.Abstracts))
	}
	if !reflect.DeepEqual(rcvEC.Concretes, concretes) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(concretes), utils.ToJSON(rcvEC.Concretes))
	}

	// our debit was correct, now we will refund all those costs by those charges
	var replyRefund string
	argsRefund := &utils.APIEventCharges{
		Tenant:       "cgrates.org",
		EventCharges: &rcvEC,
	}
	if err := accnts.V1RefundCharges(context.Background(), argsRefund, &replyRefund); err != nil {
		t.Error(err)
	} else if replyRefund != utils.OK {
		t.Errorf("Unexpected reply returned: %v", replyRefund)
	}

	// get both accounts and compare if those units are added back properly]
	if rcv, err := dm.GetAccount(context.Background(), acnt1.Tenant, acnt1.ID); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(rcv, acnt1) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(acnt1), utils.ToJSON(rcv))
	}

	if rcv, err := dm.GetAccount(context.Background(), acnt2.Tenant, acnt2.ID); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(rcv, acnt2) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(acnt2), utils.ToJSON(rcv))
	}
}

func TestV1DebitAbstractsWithRecurrentFeeNegative(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltrS := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltrS, nil, dm)

	acnt := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1DebitAbstractsWithRecurrentFeeNegative",
		Balances: map[string]*utils.Balance{
			"ab1": {
				ID:   "ab1",
				Type: utils.MetaAbstract,
				Weights: utils.DynamicWeights{
					{
						Weight: 30,
					},
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						RecurrentFee: utils.NewDecimal(1, 0)}, // 1.0 per minute
				},
				Units: utils.NewDecimal(int64(40*time.Second), 0),
			},
			"cb1": {
				ID:   "cb1",
				Type: utils.MetaConcrete,
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						RecurrentFee: utils.NewDecimal(-1, 0),
					},
				},
				Units: utils.NewDecimal(1, 0),
			},
		},
	}
	if err := dm.SetAccount(context.Background(), acnt, true); err != nil {
		t.Error(err)
	}
	args := &utils.CGREvent{
		ID:     "TestV1DebitAbstractsWithRecurrentFeeNegative",
		Tenant: "cgrates.org",
		APIOpts: map[string]any{
			utils.MetaUsage: "30s",
		},
	}
	expEvCh := &utils.EventCharges{
		Abstracts: utils.NewDecimal(int64(30*time.Second), 0),
		Concretes: utils.NewDecimal(-28, 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "CHARGE1",
				CompressFactor: 1,
			},
			{
				ChargingID:     "CHARGE2",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"CHARGE1": {
				AccountID:       "TestV1DebitAbstractsWithRecurrentFeeNegative",
				BalanceID:       "ab1",
				Units:           utils.NewDecimal(int64(time.Second), 0),
				BalanceLimit:    utils.NewDecimal(0, 0),
				RatingID:        "RATING1",
				JoinedChargeIDs: []string{"JOINED1"},
			},
			"JOINED1": {
				AccountID:    "TestV1DebitAbstractsWithRecurrentFeeNegative",
				BalanceID:    "cb1",
				Units:        utils.NewDecimal(1, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
			"CHARGE2": {
				AccountID:       "TestV1DebitAbstractsWithRecurrentFeeNegative",
				BalanceID:       utils.MetaMockAbstract,
				Units:           utils.NewDecimal(int64(29*time.Second), 0),
				RatingID:        "RATING2",
				JoinedChargeIDs: []string{"JOINED2"},
			},
			"JOINED2": {
				AccountID:    "TestV1DebitAbstractsWithRecurrentFeeNegative",
				BalanceID:    "cb1",
				Units:        utils.NewDecimal(-29, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating: map[string]*utils.RateSInterval{
			"RATING1": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "rate1",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
			"RATING2": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "rate2",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},
		Rates: map[string]*utils.IntervalRate{
			"rate1": {
				RecurrentFee: utils.NewDecimal(1, 0),
			},
			"rate2": {
				RecurrentFee: utils.NewDecimal(-1, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestV1DebitAbstractsWithRecurrentFeeNegative": acnt,
		},
	}
	ev := &utils.EventCharges{}
	if err := accnts.V1DebitAbstracts(context.Background(), args, ev); err != nil {
		t.Error(err)
	} else {
		expEvCh.Accounts["TestV1DebitAbstractsWithRecurrentFeeNegative"].Balances["ab1"].Units = utils.NewDecimal(int64(39*time.Second), 0)
		expEvCh.Accounts["TestV1DebitAbstractsWithRecurrentFeeNegative"].Balances["cb1"].Units = utils.NewDecimal(29, 0)
		if !ev.Equals(expEvCh) {
			t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(expEvCh), utils.ToJSON(ev))
		}
	}

	acnt.Balances["ab1"].Units = utils.NewDecimal(int64(39*time.Second), 0)
	acnt.Balances["cb1"].Units = utils.NewDecimal(29, 0)
	if rcv, err := dm.GetAccount(context.Background(), acnt.Tenant, acnt.ID); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(rcv, acnt) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(acnt), utils.ToJSON(rcv))
	}
}

func TestDebitAbstractsMaxDebitAbstractFromConcreteNoConcrBal(t *testing.T) {
	// this test will call maxDebitAbstractsFromConcretes but without any concreteBal and not calling rates
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	filterS := engine.NewFilterS(cfg, nil, dm)

	acnts := NewAccountS(cfg, filterS, nil, dm)
	acnt := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1DebitAbstractsWithRecurrentFeeNegative",
		Balances: map[string]*utils.Balance{
			"ab1": {
				ID:    "ab1",
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(60*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						FixedFee:  utils.NewDecimal(1, 1),
						Increment: utils.NewDecimal(1, 0),
					},
				},
			},
		},
	}
	if err := dm.SetAccount(context.Background(), acnt, true); err != nil {
		t.Error(err)
	}

	cgrEv := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "EV",
		Event: map[string]any{
			utils.ToR:          utils.MetaVoice,
			utils.AccountField: "1001",
			utils.Destination:  "1002",
		},
		APIOpts: map[string]any{
			utils.MetaUsage:    2 * time.Minute,
			utils.MetaAccounts: true,
		},
	}

	expEcCh := utils.EventCharges{
		Abstracts:   utils.NewDecimal(0, 0),
		Accounting:  make(map[string]*utils.AccountCharge),
		UnitFactors: make(map[string]*utils.UnitFactor),
		Rating:      make(map[string]*utils.RateSInterval),
		Rates:       make(map[string]*utils.IntervalRate),
		Accounts: map[string]*utils.Account{
			"TestV1DebitAbstractsWithRecurrentFeeNegative": acnt,
		},
	}

	// not having concrBal and connection to rates, this will not perform a debit, so the EventChargers abstract will be empty
	var eEc utils.EventCharges
	if err := acnts.V1DebitAbstracts(context.Background(), cgrEv, &eEc); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(eEc, expEcCh) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(expEcCh), utils.ToJSON(eEc))
	}
}

func TestDebitAbstractUsingRatesWithRoundByIncrement(t *testing.T) {
	// get the config
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.AccountSCfg().Enabled = true
	cfg.AccountSCfg().Conns[utils.MetaRates] = []*config.DynamicConns{{ConnIDs: []string{utils.ConcatenatedKey(utils.MetaInternal, utils.MetaRates)}}}
	//cfg.AccountSCfg().IndexedSelects = false
	cfg.RateSCfg().Enabled = true

	// get the connMngr
	connMngr := engine.NewConnManager(cfg)

	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	// data manager
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, connMngr, locker)
	cacheS := engine.NewCacheS(cfg, dm, connMngr, nil, locker)
	connMngr.SetCache(cacheS)
	dm.SetCache(cacheS)

	// configure filters
	fltrs := engine.NewFilterS(cfg, connMngr, dm)

	// add the internal connection between accounts and rates
	ratesConns := make(chan birpc.ClientConnector, 1)
	rateSrv, err := birpc.NewServiceWithMethodsRename(rates.NewRateS(cfg, fltrs, dm), utils.RateSv1, true, func(key string) (newKey string) {
		return strings.TrimPrefix(key, utils.V1Prfx)
	})
	if err != nil {
		t.Error(err)
	}
	ratesConns <- rateSrv
	connMngr.AddInternalConn(utils.ConcatenatedKey(utils.MetaInternal, utils.MetaRates), utils.RateSv1, ratesConns)

	//create the accounts obj
	acnts := NewAccountS(cfg, fltrs, connMngr, dm)

	// set an AccountProfile with balances that contains connection with RateProfiles
	accPrf := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "ACNT1",
		FilterIDs: []string{"*string:~*req.Account:1001"},
		Balances: map[string]*utils.Balance{
			"ABS1": {
				ID: "ABS1",
				Weights: utils.DynamicWeights{
					{
						Weight: 15,
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(30*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment: utils.NewDecimal(int64(time.Second), 0),
						FixedFee:  utils.NewDecimal(0, 0),
					},
				},
			},
			"ABS2": {
				ID: "ABS2",
				Weights: utils.DynamicWeights{
					{
						Weight: 10,
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(15*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment: utils.NewDecimal(int64(time.Second), 0),
					},
				},
				RateProfileIDs: []string{"RP1"},
			},
			"CNCRT1": {
				ID: "CNCRT1",
				Weights: utils.DynamicWeights{
					{
						Weight: 5,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(100, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment: utils.NewDecimal(int64(time.Second), 0),
					},
				},
				RateProfileIDs: []string{"RP1"},
			},
		},
	}
	if err := acnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	// set the rate profile which is used in accounts
	rtPrf := &utils.RateProfile{
		ID:        "RP1",
		Tenant:    "cgrates.org",
		FilterIDs: []string{"*string:~*req.Destination:1234"},
		Rates: map[string]*utils.Rate{
			"RT1": {
				ID: "RT1",
				IntervalRates: []*utils.IntervalRate{
					{
						IntervalStart: utils.NewDecimal(0, 0),
						RecurrentFee:  utils.NewDecimal(1, 2),
						Unit:          utils.NewDecimal(int64(time.Second), 0),
						Increment:     utils.NewDecimal(int64(time.Second), 0),
					},
				},
			},
		},
	}
	if err := dm.SetRateProfile(context.Background(), rtPrf, false, true); err != nil {
		t.Error(err)
	}

	// now we will try to debit account using rates instead for the second balance
	cgrEv := &utils.CGREvent{
		ID:     "TestDebitAbstractUsingRatesWithRoundByIncrement",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1001",
			utils.Destination:  "1234",
		},
		APIOpts: map[string]any{
			utils.StartTime: time.Date(2020, time.January, 7, 16, 60, 0, 0, time.UTC),
			utils.MetaUsage: "44825100us",
		},
	}
	var reply utils.EventCharges
	if err := acnts.V1DebitAbstracts(context.Background(), cgrEv, &reply); err != nil {
		t.Error(err)
	}

	// verify the EvChargers
	expEvCHargers := &utils.EventCharges{
		Abstracts: utils.NewDecimal(int64(45*time.Second), 0),
		Concretes: utils.NewDecimal(15, 2),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "CHARGER1",
				CompressFactor: 1,
			},
			{
				ChargingID:     "CHARGER2",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"CHARGER1": {
				AccountID:    "ACNT1",
				BalanceID:    "ABS1",
				Units:        &utils.Decimal{Big: utils.NewDecimal(int64(30*time.Second), 0).Reduce()}, // 30 seconds from *abstract ABS1
				BalanceLimit: utils.NewDecimal(0, 0),
				RatingID:     "Rating1",
			},
			"CHARGER2": {
				AccountID:       "ACNT1",
				BalanceID:       "ABS2",
				Units:           utils.NewDecimal(int64(15*time.Second), 0),
				BalanceLimit:    utils.NewDecimal(0, 0),
				JoinedChargeIDs: []string{"Joined1"},
			},
			"Joined1": {
				AccountID:    "ACNT1",
				BalanceID:    "CNCRT1",
				Units:        utils.NewDecimal(15, 2), // 15s seconds from *concrete
				BalanceLimit: utils.NewDecimal(0, 0),
			},
		},
		UnitFactors: make(map[string]*utils.UnitFactor),
		Rating: map[string]*utils.RateSInterval{
			"Rating1": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "RateID1",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},
		Rates: map[string]*utils.IntervalRate{
			"RateID1": {
				FixedFee: utils.NewDecimal(0, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"ACNT1": {
				Tenant:    "cgrates.org",
				ID:        "ACNT1",
				FilterIDs: []string{"*string:~*req.Account:1001"},
				Balances: map[string]*utils.Balance{
					"ABS1": {
						ID: "ABS1",
						Weights: utils.DynamicWeights{
							{
								Weight: 15,
							},
						},
						Type:  utils.MetaAbstract,
						Units: utils.SumDecimal(&utils.Decimal{Big: utils.NewDecimal(0, 0).Neg(utils.NewDecimal(1, 0).Big)}, utils.NewDecimal(1, 0)), // negative 0
						CostIncrements: []*utils.CostIncrement{
							{
								Increment: utils.NewDecimal(int64(time.Second), 0),
								FixedFee:  utils.NewDecimal(0, 0),
							},
						},
					},
					"ABS2": {
						ID: "ABS2",
						Weights: utils.DynamicWeights{
							{
								Weight: 10,
							},
						},
						Type:  utils.MetaAbstract,
						Units: utils.NewDecimal(0, 0),
						CostIncrements: []*utils.CostIncrement{
							{
								Increment: utils.NewDecimal(int64(time.Second), 0),
							},
						},
						RateProfileIDs: []string{"RP1"},
					},
					"CNCRT1": {
						ID: "CNCRT1",
						Weights: utils.DynamicWeights{
							{
								Weight: 5,
							},
						},
						Type:  utils.MetaConcrete,
						Units: utils.NewDecimal(9985, 2), // 99.85 available
						CostIncrements: []*utils.CostIncrement{
							{
								Increment: utils.NewDecimal(int64(time.Second), 0),
							},
						},
						RateProfileIDs: []string{"RP1"},
					},
				},
			},
		},
	}
	if !expEvCHargers.Equals(&reply) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(expEvCHargers), utils.ToJSON(reply))
	}

	// as we checked the EventCharges, we should check if the debit in our account was correct
	expAcc := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "ACNT1",
		FilterIDs: []string{"*string:~*req.Account:1001"},
		Balances: map[string]*utils.Balance{
			"ABS1": {
				ID: "ABS1",
				Weights: utils.DynamicWeights{
					{
						Weight: 15,
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.SumDecimal(&utils.Decimal{Big: utils.NewDecimal(0, 0).Neg(utils.NewDecimal(1, 0).Big)}, utils.NewDecimal(1, 0)), // this should be -0
				CostIncrements: []*utils.CostIncrement{
					{
						Increment: utils.NewDecimal(int64(time.Second), 0),
						FixedFee:  utils.NewDecimal(0, 0),
					},
				},
			},
			"ABS2": {
				ID: "ABS2",
				Weights: utils.DynamicWeights{
					{
						Weight: 10,
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(0, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment: utils.NewDecimal(int64(time.Second), 0),
					},
				},
				RateProfileIDs: []string{"RP1"},
			},
			"CNCRT1": {
				ID: "CNCRT1",
				Weights: utils.DynamicWeights{
					{
						Weight: 5,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(9985, 2), // 99.85 available
				CostIncrements: []*utils.CostIncrement{
					{
						Increment: utils.NewDecimal(int64(time.Second), 0),
					},
				},
				RateProfileIDs: []string{"RP1"},
			},
		},
	}
	if accRPly, err := acnts.dm.GetAccount(context.Background(), "cgrates.org", "ACNT1"); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(accRPly, expAcc) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(expAcc), utils.ToJSON(accRPly))
	}

}

func TestV1AccountsForEventProfileIgnoreFilters(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	cfg.AccountSCfg().Opts.ProfileIgnoreFilters = []*config.DynamicBoolOpt{
		config.NewDynamicBoolOpt(nil, "", true, nil),
	}
	//inactive MetaProfileIgnoreFilters opt but correct filter
	accPrf := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "AC1",
		FilterIDs: []string{"*string:~*req.Account:1004"},
	}
	ev := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
		},
		APIOpts: map[string]any{
			utils.OptsAccountsProfileIDs:   []string{"AC1"},
			utils.MetaProfileIgnoreFilters: false,
		},
	}
	rply := make([]*utils.Account, 0)
	if err := dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	} else if err := accnts.V1AccountsForEvent(context.Background(), ev, &rply); err != nil {
		t.Errorf("Expected %+v, received %+v", nil, err)
	} else if !reflect.DeepEqual(rply[0], accPrf) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(rply[0]), utils.ToJSON(accPrf))
	}
	//active MetaProfileIgnoreFilters opt
	ev2 := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1003",
		},
		APIOpts: map[string]any{
			utils.OptsAccountsProfileIDs:   []string{"AC1"},
			utils.MetaProfileIgnoreFilters: true,
		},
	}
	rply2 := make([]*utils.Account, 0)
	if err := dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	} else if err := accnts.V1AccountsForEvent(context.Background(), ev2, &rply2); err != nil {
		t.Errorf("Expected %+v, received %+v", nil, err)
	} else if !reflect.DeepEqual(rply2[0], accPrf) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(rply2[0]), utils.ToJSON(accPrf))
	}
	//for error case
	ev3 := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1003",
		},
		APIOpts: map[string]any{
			utils.OptsAccountsProfileIDs:   []string{"AC1"},
			utils.MetaProfileIgnoreFilters: time.Second,
		},
	}
	rply3 := make([]*utils.Account, 0)
	if err := dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	} else if err := accnts.V1AccountsForEvent(context.Background(), ev3, &rply3); err == nil || err.Error() != "cannot convert field: 1s to bool" {
		t.Errorf("Expected %+v, received %+v", "cannot convert field: 1s to bool", err)
	}
}

func TestV1MaxAbstractsMetaProfileIgnoreFilters(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.AccountSCfg().Opts.ProfileIgnoreFilters = []*config.DynamicBoolOpt{
		config.NewDynamicBoolOpt(nil, "", true, nil),
	}
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1MaxAbstracts",
		Weights: []*utils.DynamicWeight{
			{
				FilterIDs: []string{"invalid_filter"},
				Weight:    0,
			},
		},
		FilterIDs: []string{"*string:~*req.Account:1004"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 25,
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(40*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
			"ConcreteBalance2": {
				ID: "ConcreteBalance2",
				Weights: utils.DynamicWeights{
					{
						Weight:    20,
						FilterIDs: []string{"invalid_filter"},
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(213, 0),
			},
		},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1003",
		},
		APIOpts: map[string]any{
			utils.MetaUsage:                "210ns",
			utils.OptsAccountsProfileIDs:   []string{"TestV1MaxAbstracts"},
			utils.MetaProfileIgnoreFilters: true,
		},
	}
	reply := utils.EventCharges{}
	expected := "SERVER_ERROR: NOT_FOUND:invalid_filter"
	if err := accnts.V1MaxAbstracts(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Weights[0].FilterIDs = []string{}

	expected = "NOT_FOUND:invalid_filter"
	if err := accnts.V1MaxAbstracts(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	delete(accPrf.Balances, "ConcreteBalance2")
	exEvCh := utils.EventCharges{
		Abstracts: utils.NewDecimal(int64(time.Second), 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "GENUUID1",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"GENUUID1": {
				AccountID:    "TestV1MaxAbstracts",
				BalanceID:    "AbstractBalance1",
				Units:        utils.NewDecimal(int64(time.Second), 0),
				BalanceLimit: utils.NewDecimal(0, 0),
				RatingID:     "GENUUID_RATING",
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating: map[string]*utils.RateSInterval{
			"GENUUID_RATING": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "RATE1",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},
		Rates: map[string]*utils.IntervalRate{
			"RATE1": {
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(0, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestV1MaxAbstracts": {
				Tenant:    "cgrates.org",
				ID:        "TestV1MaxAbstracts",
				FilterIDs: []string{"*string:~*req.Account:1004"},
				Weights: utils.DynamicWeights{
					{
						FilterIDs: []string{},
						Weight:    0,
					},
				},
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID: "AbstractBalance1",
						Weights: utils.DynamicWeights{
							{
								Weight: 25,
							},
						},
						Type:  utils.MetaAbstract,
						Units: utils.NewDecimal(39*int64(time.Second), 0),
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(int64(time.Second), 0),
								FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
								RecurrentFee: &utils.Decimal{Big: decimal.New(0, 0)},
							},
						},
					},
				},
			},
		},
	}
	if err := accnts.V1MaxAbstracts(context.Background(), ev, &reply); err != nil {
		t.Error(err)
	} else if !reply.Equals(&exEvCh) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(exEvCh), utils.ToJSON(reply))
	}
}

func TestV1MaxAbstractsMetaProfileIgnoreFiltersError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.AccountSCfg().Opts.ProfileIgnoreFilters = []*config.DynamicBoolOpt{
		config.NewDynamicBoolOpt(nil, "", true, nil),
	}
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1MaxAbstracts",
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1003",
		},
		APIOpts: map[string]any{
			utils.MetaUsage:                "210ns",
			utils.OptsAccountsProfileIDs:   []string{"TestV1MaxAbstracts"},
			utils.MetaProfileIgnoreFilters: time.Second,
		},
	}
	reply := utils.EventCharges{}
	expected := "cannot convert field: 1s to bool"
	if err := accnts.V1MaxAbstracts(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
}

func TestV1DebitAbstractsMetaProfileIgnoreFilters(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.AccountSCfg().Opts.ProfileIgnoreFilters = []*config.DynamicBoolOpt{
		config.NewDynamicBoolOpt(nil, "", true, nil),
	}
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1MaxAbstracts",
		Weights: []*utils.DynamicWeight{
			{
				FilterIDs: []string{"invalid_filter"},
				Weight:    0,
			},
		},
		FilterIDs: []string{"*string:~*req.Account:1004"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight:    25,
						FilterIDs: []string{"invalid_filter"},
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(40*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
			"ConcreteBalance2": {
				ID: "ConcreteBalance2",
				Weights: utils.DynamicWeights{
					{
						Weight: 20,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(213, 0), // 213 - 27
			},
		},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "TestV1DebitID",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1003",
		},
		APIOpts: map[string]any{
			utils.MetaUsage:                "27s",
			utils.OptsAccountsProfileIDs:   []string{"TestV1MaxAbstracts"},
			utils.MetaProfileIgnoreFilters: true,
		},
	}
	reply := utils.EventCharges{}

	expected := "SERVER_ERROR: NOT_FOUND:invalid_filter"
	if err := accnts.V1DebitAbstracts(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Weights[0].FilterIDs = []string{}

	expected = "NOT_FOUND:invalid_filter"
	if err := accnts.V1DebitAbstracts(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Balances["AbstractBalance1"].Weights[0].FilterIDs = []string{}

	exEvCh := utils.EventCharges{
		Abstracts: utils.NewDecimal(int64(27*time.Second), 0),
		Concretes: utils.NewDecimal(27, 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "CHARGE1",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"CHARGE1": {
				AccountID:       "TestV1MaxAbstracts",
				BalanceID:       "AbstractBalance1",
				Units:           utils.NewDecimal(int64(27*time.Second), 0),
				BalanceLimit:    utils.NewDecimal(0, 0),
				RatingID:        "RATING1",
				JoinedChargeIDs: []string{"JoinedCh1"},
			},
			"JoinedCh1": {
				AccountID:    "TestV1MaxAbstracts",
				BalanceID:    "ConcreteBalance2",
				BalanceLimit: utils.NewDecimal(0, 0),
				Units:        utils.NewDecimal(27, 0),
			},
		},
		UnitFactors: make(map[string]*utils.UnitFactor),
		Rating: map[string]*utils.RateSInterval{
			"RATING1": {
				Increments: []*utils.RateSIncrement{
					{
						RateID:         "rate1",
						CompressFactor: 1,
					},
				},
				CompressFactor: 1,
			},
		},
		Rates: map[string]*utils.IntervalRate{
			"rate1": {
				RecurrentFee: utils.NewDecimal(1, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"TestV1MaxAbstracts": accPrf,
		},
	}
	if err := accnts.V1DebitAbstracts(context.Background(), ev, &reply); err != nil {
		t.Error(err)
	} else {
		exEvCh.Accounts["TestV1MaxAbstracts"].Balances["AbstractBalance1"].Units = utils.NewDecimal(int64(13*time.Second), 0)
		exEvCh.Accounts["TestV1MaxAbstracts"].Balances["ConcreteBalance2"].Units = utils.NewDecimal(186, 0)
		if !exEvCh.Equals(&reply) {
			t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(exEvCh), utils.ToJSON(reply))
		}
	}

	//now we'll check the debited account
	accPrf.Balances["AbstractBalance1"].Units = utils.NewDecimal(int64(13*time.Second), 0)
	accPrf.Balances["ConcreteBalance2"].Units = utils.NewDecimal(186, 0)
	if debitedAcc, err := accnts.dm.GetAccount(context.Background(), accPrf.Tenant, accPrf.ID); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(accPrf, debitedAcc) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(accPrf), utils.ToJSON(debitedAcc))
	}
}

func TestV1DebitAbstractsMetaProfileIgnoreFiltersError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.AccountSCfg().Opts.ProfileIgnoreFilters = []*config.DynamicBoolOpt{
		config.NewDynamicBoolOpt(nil, "", true, nil),
	}
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1MaxAbstracts",
		Weights: []*utils.DynamicWeight{
			{
				FilterIDs: []string{"invalid_filter"},
				Weight:    0,
			},
		},
		FilterIDs: []string{"*string:~*req.Account:1004"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight:    25,
						FilterIDs: []string{"invalid_filter"},
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(40*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
			"ConcreteBalance2": {
				ID: "ConcreteBalance2",
				Weights: utils.DynamicWeights{
					{
						Weight: 20,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(213, 0), // 213 - 27
			},
		},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "TestV1DebitID",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1003",
		},
		APIOpts: map[string]any{
			utils.MetaUsage:                "27s",
			utils.OptsAccountsProfileIDs:   []string{"TestV1MaxAbstracts"},
			utils.MetaProfileIgnoreFilters: time.Second,
		},
	}
	reply := utils.EventCharges{}

	expected := "cannot convert field: 1s to bool"
	if err := accnts.V1DebitAbstracts(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
}

func TestV1MaxConcretesProfileIgnoreFilters(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.AccountSCfg().Opts.ProfileIgnoreFilters = []*config.DynamicBoolOpt{
		config.NewDynamicBoolOpt(nil, "", true, nil),
	}
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1DebitAbstracts",
		Weights: []*utils.DynamicWeight{
			{
				FilterIDs: []string{"invalid_filter"},
				Weight:    0,
			},
		},
		FilterIDs: []string{"*string:~*req.TestFieldAcccount:testValue"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight:    15,
						FilterIDs: []string{"invalid_filter"},
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(40*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
			"ConcreteBalance1": {
				ID: "ConcreteBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 25,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(int64(time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
			"ConcreteBalance2": {
				ID: "ConcreteBalance2",
				Weights: utils.DynamicWeights{
					{
						Weight: 5,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(int64(30*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
		},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "TestV1DebitID",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField:  "1004",
			"TestFieldAcccount": "testValue1",
		},
		APIOpts: map[string]any{
			utils.MetaUsage:                "3m",
			utils.OptsAccountsProfileIDs:   []string{"TestV1DebitAbstracts"},
			utils.MetaProfileIgnoreFilters: true,
		},
	}
	reply := utils.EventCharges{}
	expected := "SERVER_ERROR: NOT_FOUND:invalid_filter"
	if err := accnts.V1MaxConcretes(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Weights[0].FilterIDs = []string{}

	expected = "NOT_FOUND:invalid_filter"
	if err := accnts.V1MaxConcretes(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Balances["AbstractBalance1"].Weights[0].FilterIDs = []string{}

	exEvCh := utils.EventCharges{
		Concretes: utils.NewDecimal(int64(31*time.Second), 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "GENUUID1",
				CompressFactor: 1,
			},
			{
				ChargingID:     "GENUUID2",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"GENUUID1": {
				AccountID:    "TestV1DebitAbstracts",
				BalanceID:    "ConcreteBalance1",
				Units:        utils.NewDecimal(int64(time.Second), 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
			"GENUUID2": {
				AccountID:    "TestV1DebitAbstracts",
				BalanceID:    "ConcreteBalance2",
				Units:        utils.NewDecimal(int64(30*time.Second), 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating:      map[string]*utils.RateSInterval{},
		Rates:       map[string]*utils.IntervalRate{},
		Accounts: map[string]*utils.Account{
			"TestV1DebitAbstracts": accPrf,
		},
	}
	if err := accnts.V1MaxConcretes(context.Background(), ev, &reply); err != nil {
		t.Error(err)
	} else {
		exEvCh.Accounts["TestV1DebitAbstracts"].Balances["ConcreteBalance1"].Units = utils.NewDecimal(0, 0)
		exEvCh.Accounts["TestV1DebitAbstracts"].Balances["ConcreteBalance2"].Units = utils.NewDecimal(0, 0)
		if !exEvCh.Equals(&reply) {
			t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(exEvCh), utils.ToJSON(reply))
		}
	}
}

func TestV1MaxConcretesProfileIgnoreFiltersError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.AccountSCfg().Opts.ProfileIgnoreFilters = []*config.DynamicBoolOpt{
		config.NewDynamicBoolOpt(nil, "", true, nil),
	}
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1DebitAbstracts",
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "TestV1DebitID",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField:  "1004",
			"TestFieldAcccount": "testValue1",
		},
		APIOpts: map[string]any{
			utils.MetaUsage:                "3m",
			utils.OptsAccountsProfileIDs:   []string{"TestV1DebitAbstracts"},
			utils.MetaProfileIgnoreFilters: time.Second,
		},
	}
	reply := utils.EventCharges{}
	expected := "cannot convert field: 1s to bool"
	if err := accnts.V1MaxConcretes(context.Background(), ev, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
}

func TestV1DebitConcretesProfileIgnoreFilters(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.AccountSCfg().Opts.ProfileIgnoreFilters = []*config.DynamicBoolOpt{
		config.NewDynamicBoolOpt(nil, "", true, nil),
	}
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "TestV1DebitAbstracts",
		Weights: []*utils.DynamicWeight{
			{
				FilterIDs: []string{"invalid_filter"},
				Weight:    0,
			},
		},
		FilterIDs: []string{"*string:~*req.TestFieldAcccount: testValue"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight:    15,
						FilterIDs: []string{"invalid_filter"},
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(int64(40*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Second), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
			"ConcreteBalance1": {
				ID: "ConcreteBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 25,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(int64(time.Minute), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Minute), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
			"ConcreteBalance2": {
				ID: "ConcreteBalance2",
				Weights: utils.DynamicWeights{
					{
						Weight: 5,
					},
				},
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(int64(30*time.Second), 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(int64(time.Minute), 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
		},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	args := &utils.CGREvent{
		ID:     "TestV1DebitID",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField:  "1004",
			"TestFieldAcccount": "testValue1",
		},
		APIOpts: map[string]any{
			utils.MetaUsage:                "3m",
			utils.OptsAccountsProfileIDs:   []string{"TestV1DebitAbstracts"},
			utils.MetaProfileIgnoreFilters: true,
		},
	}
	reply := utils.EventCharges{}
	expected := "SERVER_ERROR: NOT_FOUND:invalid_filter"
	if err := accnts.V1DebitConcretes(context.Background(), args, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Weights[0].FilterIDs = []string{}

	expected = "NOT_FOUND:invalid_filter"
	if err := accnts.V1DebitConcretes(context.Background(), args, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	accPrf.Balances["AbstractBalance1"].Weights[0].FilterIDs = []string{}

	exEvCh := utils.EventCharges{
		Concretes: utils.NewDecimal(int64(time.Minute+30*time.Second), 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "GENUUID1",
				CompressFactor: 1,
			},
			{
				ChargingID:     "GENUUID2",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"GENUUID1": {
				AccountID:    "TestV1DebitAbstracts",
				BalanceID:    "ConcreteBalance1",
				Units:        utils.NewDecimal(60000000000, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
			"GENUUID2": {
				AccountID:    "TestV1DebitAbstracts",
				BalanceID:    "ConcreteBalance2",
				Units:        utils.NewDecimal(30000000000, 0),
				BalanceLimit: utils.NewDecimal(0, 0),
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating:      map[string]*utils.RateSInterval{},
		Rates:       map[string]*utils.IntervalRate{},
		Accounts: map[string]*utils.Account{
			"TestV1DebitAbstracts": accPrf,
		},
	}
	if err := accnts.V1DebitConcretes(context.Background(), args, &reply); err != nil {
		t.Error(err)
	} else {
		exEvCh.Accounts["TestV1DebitAbstracts"].Balances["ConcreteBalance1"].Units = utils.NewDecimal(0, 0)
		exEvCh.Accounts["TestV1DebitAbstracts"].Balances["ConcreteBalance2"].Units = utils.NewDecimal(0, 0)
		if !exEvCh.Equals(&reply) {
			//if !reflect.DeepEqual(exEvCh, reply) {
			t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(exEvCh), utils.ToJSON(reply))
		}
	}

	//now we will check the debited account
	rcv, err := accnts.dm.GetAccount(context.Background(), "cgrates.org", "TestV1DebitAbstracts")
	if err != nil {
		t.Error(err)
	}
	accPrf.Balances["ConcreteBalance1"].Units = &utils.Decimal{Big: decimal.New(0, 0)}
	accPrf.Balances["ConcreteBalance2"].Units = &utils.Decimal{Big: decimal.New(0, 0)}
	if !reflect.DeepEqual(rcv, accPrf) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(accPrf), utils.ToJSON(rcv))
	}
}

func TestV1DebitConcretesProfileIgnoreFiltersError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.AccountSCfg().Opts.ProfileIgnoreFilters = []*config.DynamicBoolOpt{
		config.NewDynamicBoolOpt(nil, "", true, nil),
	}
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accPrf := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "TestV1DebitAbstracts",
		FilterIDs: []string{"*string:~*req.TestFieldAcccount: testValue"},
	}

	if err := accnts.dm.SetAccount(context.Background(), accPrf, true); err != nil {
		t.Error(err)
	}

	args := &utils.CGREvent{
		ID:     "TestV1DebitID",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField:  "1004",
			"TestFieldAcccount": "testValue1",
		},
		APIOpts: map[string]any{
			utils.MetaUsage:                "3m",
			utils.OptsAccountsProfileIDs:   []string{"TestV1DebitAbstracts"},
			utils.MetaProfileIgnoreFilters: time.Second,
		},
	}
	reply := utils.EventCharges{}
	expected := "cannot convert field: 1s to bool"
	if err := accnts.V1DebitConcretes(context.Background(), args, &reply); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

}

func TestAccountsDebitPackage(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)
	newDecimal := utils.NewDecimalFromFloat64
	for _, tc := range []struct {
		name              string
		category          string
		balance           string
		usage             float64
		abstracts         float64
		concretes         float64
		wantUsage         float64
		wantCost          float64
		wantAbstractsLeft float64
		wantConcretesLeft float64
	}{
		{
			name:              "voice call covered by abstracts",
			category:          "voice",
			balance:           "nationalMin",
			usage:             float64(60 * time.Minute),
			abstracts:         float64(4000 * time.Minute),
			concretes:         300,
			wantUsage:         float64(60 * time.Minute),
			wantCost:          0,
			wantAbstractsLeft: float64(3940 * time.Minute),
			wantConcretesLeft: 300,
		},
		{
			name:              "150s call takes the last 60s from the abstracts and the other 90s from concretes",
			category:          "voice",
			balance:           "nationalMin",
			usage:             float64(150 * time.Second),
			abstracts:         float64(60 * time.Second),
			concretes:         300,
			wantUsage:         float64(180 * time.Second),
			wantCost:          10,
			wantAbstractsLeft: 0,
			wantConcretesLeft: 290,
		},
		{
			name:              "120s call when there are no more abstracts left",
			category:          "voice",
			balance:           "nationalMin",
			usage:             float64(120 * time.Second),
			abstracts:         0,
			concretes:         300,
			wantUsage:         float64(120 * time.Second),
			wantCost:          10,
			wantAbstractsLeft: 0,
			wantConcretesLeft: 290,
		},
		{
			name:              "100s call costs exactly the 5 left on the concretes",
			category:          "voice",
			balance:           "nationalMin",
			usage:             float64(60 * time.Second),
			abstracts:         0,
			concretes:         5,
			wantUsage:         float64(60 * time.Second),
			wantCost:          5,
			wantAbstractsLeft: 0,
			wantConcretesLeft: 0,
		},
		{
			name:              "120s call will be only 60s because 5 in concretes can only cover 60s",
			category:          "voice",
			balance:           "nationalMin",
			usage:             float64(120 * time.Second),
			abstracts:         0,
			concretes:         5,
			wantUsage:         float64(60 * time.Second),
			wantCost:          5,
			wantAbstractsLeft: 0,
			wantConcretesLeft: 0,
		},
		{
			name:              "rejected call when there are no minutes and no concretes",
			category:          "voice",
			balance:           "nationalMin",
			usage:             float64(60 * time.Second),
			abstracts:         0,
			concretes:         0,
			wantUsage:         0,
			wantCost:          0,
			wantAbstractsLeft: 0,
			wantConcretesLeft: 0,
		},
		{
			name:              "2.5 MB session is rounded up to 3 MB",
			category:          "data",
			balance:           "internetData",
			usage:             2.5 * 1024 * 1024,
			abstracts:         15 * 1024 * 1024,
			concretes:         300,
			wantUsage:         3 * 1024 * 1024,
			wantCost:          0,
			wantAbstractsLeft: 12 * 1024 * 1024,
			wantConcretesLeft: 300,
		},
		{
			name:              "5 MB session takes the last 3 MB from the abstracts and covers the other 2 MB with concrete",
			category:          "data",
			balance:           "internetData",
			usage:             5 * 1024 * 1024,
			abstracts:         3 * 1024 * 1024,
			concretes:         300,
			wantUsage:         5 * 1024 * 1024,
			wantCost:          20,
			wantAbstractsLeft: 0,
			wantConcretesLeft: 280,
		},
		{
			name:              "5 MB session with no more abstracts left is covered with concrete",
			category:          "data",
			balance:           "internetData",
			usage:             5 * 1024 * 1024,
			abstracts:         0,
			concretes:         300,
			wantUsage:         5 * 1024 * 1024,
			wantCost:          50,
			wantAbstractsLeft: 0,
			wantConcretesLeft: 250,
		},
		{
			name:              "5 MB session is cut at 2 MB because the concrete can cover only 2 MB",
			category:          "data",
			balance:           "internetData",
			usage:             5 * 1024 * 1024,
			abstracts:         0,
			concretes:         20.2,
			wantUsage:         2 * 1024 * 1024,
			wantCost:          20,
			wantAbstractsLeft: 0,
			wantConcretesLeft: 0.2,
		},
		{
			name:              "1 message covered by abstract balance",
			category:          "sms",
			balance:           "nationalSMS",
			usage:             1,
			abstracts:         1000,
			concretes:         300,
			wantUsage:         1,
			wantCost:          0,
			wantAbstractsLeft: 999,
			wantConcretesLeft: 300,
		},
		{
			name:              "3 messages take the last sms from the abstract and covers the other two with concrete",
			category:          "sms",
			balance:           "nationalSMS",
			usage:             3,
			abstracts:         1,
			concretes:         300,
			wantUsage:         3,
			wantCost:          16,
			wantAbstractsLeft: 0,
			wantConcretesLeft: 284,
		},
		{
			name:              "sms usage with no abstracts left, covered with concretes",
			category:          "sms",
			balance:           "nationalSMS",
			usage:             1,
			abstracts:         0,
			concretes:         300,
			wantUsage:         1,
			wantCost:          8,
			wantAbstractsLeft: 0,
			wantConcretesLeft: 292,
		},
		{
			name:              "sms is rejected because it cannot be covered by concrete",
			category:          "sms",
			balance:           "nationalSMS",
			usage:             1,
			abstracts:         0,
			concretes:         5,
			wantUsage:         0,
			wantCost:          0,
			wantAbstractsLeft: 0,
			wantConcretesLeft: 5,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &utils.Account{
				Tenant: "cgrates.org",
				ID:     "355691234567",
				Balances: map[string]*utils.Balance{
					"nationalMin": {
						ID:        "nationalMin",
						Type:      utils.MetaAbstract,
						FilterIDs: []string{"*string:~*req.Category:voice"},
						Units:     newDecimal(tc.abstracts),
						Weights:   utils.DynamicWeights{{Weight: 20}},
						CostIncrements: []*utils.CostIncrement{{
							Increment:    newDecimal(float64(time.Second)),
							FixedFee:     newDecimal(0),
							RecurrentFee: newDecimal(0),
						}},
					},
					"internetData": {
						ID:        "internetData",
						Type:      utils.MetaAbstract,
						FilterIDs: []string{"*string:~*req.Category:data"},
						Units:     newDecimal(tc.abstracts),
						Weights:   utils.DynamicWeights{{Weight: 20}},
						CostIncrements: []*utils.CostIncrement{{
							Increment:    newDecimal(1024 * 1024),
							FixedFee:     newDecimal(0),
							RecurrentFee: newDecimal(0),
						}},
					},
					"nationalSMS": {
						ID:        "nationalSMS",
						Type:      utils.MetaAbstract,
						FilterIDs: []string{"*string:~*req.Category:sms"},
						Units:     newDecimal(tc.abstracts),
						Weights:   utils.DynamicWeights{{Weight: 20}},
						CostIncrements: []*utils.CostIncrement{{
							Increment:    newDecimal(1),
							FixedFee:     newDecimal(0),
							RecurrentFee: newDecimal(0),
						}},
					},
					"concreteBalance": {
						ID:      "concreteBalance",
						Type:    utils.MetaConcrete,
						Units:   newDecimal(tc.concretes),
						Weights: utils.DynamicWeights{{Weight: 10}},
						CostIncrements: []*utils.CostIncrement{
							{
								FilterIDs:    []string{"*string:~*req.Category:voice"},
								Increment:    newDecimal(float64(time.Minute)),
								FixedFee:     newDecimal(0),
								RecurrentFee: utils.NewDecimal(5, 0),
							},
							{
								FilterIDs:    []string{"*string:~*req.Category:data"},
								Increment:    newDecimal(1024 * 1024),
								FixedFee:     newDecimal(0),
								RecurrentFee: utils.NewDecimal(10, 0),
							},
							{
								FilterIDs:    []string{"*string:~*req.Category:sms"},
								Increment:    newDecimal(1),
								FixedFee:     newDecimal(0),
								RecurrentFee: utils.NewDecimal(8, 0),
							},
						},
					},
				},
			}
			event := &utils.CGREvent{
				Tenant: "cgrates.org",
				Event: map[string]any{
					utils.AccountField: "355691234567",
					utils.Category:     tc.category,
				},
				APIOpts: map[string]any{
					utils.MetaUsage: newDecimal(tc.usage),
				},
			}

			charges, err := accnts.accountsDebit(context.Background(), []*utils.Account{account}, event, false, false)
			if err != nil {
				t.Error(err)
			}
			if charges.Abstracts != nil && charges.Abstracts.Compare(newDecimal(tc.wantUsage)) != 0 {
				t.Errorf("Expected usage: %v, recieved: %v", tc.wantUsage, charges.Abstracts)
			}
			if charges.Concretes != nil && charges.Concretes.Compare(newDecimal(tc.wantCost)) != 0 {
				t.Errorf("Expected cost: %v, recieved: %v", tc.wantCost, charges.Concretes)
			}

			abstracts := account.Balances[tc.balance]
			concretes := account.Balances["concreteBalance"]
			if abstracts.Units.Compare(newDecimal(tc.wantAbstractsLeft)) != 0 {
				t.Errorf("Expected %v, recieved %v", tc.wantAbstractsLeft, abstracts.Units)
			}
			if concretes.Units.Compare(newDecimal(tc.wantConcretesLeft)) != 0 {
				t.Errorf("Expected %v, recieved %v", tc.wantConcretesLeft, concretes.Units)
			}
		})
	}
}

func TestAccountsDebitAbstractConcretesAbstract(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)
	newDecimal := utils.NewDecimalFromFloat64
	account := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "355691234567",
		Balances: map[string]*utils.Balance{
			"nationalMin": {
				ID:        "nationalMin",
				Type:      utils.MetaAbstract,
				FilterIDs: []string{"*string:~*req.Category:voice"},
				Units:     newDecimal(float64(2 * time.Minute)),
				Weights:   utils.DynamicWeights{{Weight: 20}},
				CostIncrements: []*utils.CostIncrement{{
					Increment:    newDecimal(float64(time.Second)),
					FixedFee:     newDecimal(0),
					RecurrentFee: newDecimal(0),
				}},
			},
			"internetData": {
				ID:        "internetData",
				Type:      utils.MetaAbstract,
				FilterIDs: []string{"*string:~*req.Category:data"},
				Units:     newDecimal(15 * 1024 * 1024),
				Weights:   utils.DynamicWeights{{Weight: 20}},
				CostIncrements: []*utils.CostIncrement{{
					Increment:    newDecimal(1024 * 1024),
					FixedFee:     newDecimal(0),
					RecurrentFee: newDecimal(0),
				}},
			},
			"concreteBalance": {
				ID:      "concreteBalance",
				Type:    utils.MetaConcrete,
				Units:   newDecimal(300),
				Weights: utils.DynamicWeights{{Weight: 10}},
				CostIncrements: []*utils.CostIncrement{
					{
						FilterIDs:    []string{"*string:~*req.Category:voice"},
						Increment:    newDecimal(float64(time.Minute)),
						FixedFee:     newDecimal(0),
						RecurrentFee: utils.NewDecimal(5, 0),
					},
					{
						FilterIDs:    []string{"*string:~*req.Category:data"},
						Increment:    newDecimal(1024 * 1024),
						FixedFee:     newDecimal(0),
						RecurrentFee: utils.NewDecimal(10, 0),
					},
				},
			},
		},
	}
	event := &utils.CGREvent{
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "355691234567",
		},
	}

	event.Event = map[string]any{
		utils.AccountField: "355691234567",
		utils.Category:     "voice",
	}
	event.APIOpts = map[string]any{
		utils.MetaUsage: newDecimal(float64(120 * time.Second)),
	}
	charges, err := accnts.accountsDebit(context.Background(), []*utils.Account{account}, event, false, false)
	if err != nil {
		t.Error(err)
	}
	if charges.Abstracts != nil && charges.Abstracts.Compare(newDecimal(float64(120*time.Second))) != 0 {
		t.Errorf("Expected usage: %v, recieved %v", newDecimal(float64(120*time.Second)), charges.Abstracts)
	}
	if charges.Concretes != nil && charges.Concretes.Compare(newDecimal(0)) != 0 {
		t.Errorf("Expected cost: 0, recieved %v", charges.Concretes)
	}

	event.APIOpts = map[string]any{
		utils.MetaUsage: newDecimal(float64(20 * time.Second)),
	}
	charges, err = accnts.accountsDebit(context.Background(), []*utils.Account{account}, event, false, false)
	if err != nil {
		t.Error(err)
	}
	if charges.Abstracts != nil && charges.Abstracts.Compare(newDecimal(float64(60*time.Second))) != 0 {
		t.Errorf("Expected usage: %v, recieved %v", newDecimal(float64(60*time.Second)), charges.Abstracts)
	}
	if charges.Concretes != nil && charges.Concretes.Compare(newDecimal(5)) != 0 {
		t.Errorf("Expected cost: 5, recieved %v", charges.Concretes)
	}

	event.Event = map[string]any{
		utils.AccountField: "355691234567",
		utils.Category:     "data",
	}
	event.APIOpts = map[string]any{
		utils.MetaUsage: newDecimal(1 * 1024 * 1024),
	}
	charges, err = accnts.accountsDebit(context.Background(), []*utils.Account{account}, event, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if charges.Abstracts != nil && charges.Abstracts.Compare(newDecimal(1*1024*1024)) != 0 {
		t.Errorf("Expected usage: %v, recieved %v", newDecimal(1*1024*1024), charges.Abstracts)
	}
	if charges.Concretes != nil && charges.Concretes.Compare(newDecimal(0)) != 0 {
		t.Errorf("Expected cost: 0, recieved %v", charges.Concretes)
	}

	abstracts := account.Balances["nationalMin"]
	if abstracts.Units.Compare(newDecimal(0)) != 0 {
		t.Errorf("Expected 0, recieved %v", abstracts.Units)
	}
	abstracts = account.Balances["internetData"]
	if abstracts.Units.Compare(newDecimal(14*1024*1024)) != 0 {
		t.Errorf("Expected %v, recieved %v", newDecimal(14*1024*1024), abstracts.Units)
	}
	concretes := account.Balances["concreteBalance"]
	if concretes.Units.Compare(newDecimal(295)) != 0 {
		t.Errorf("Expected 295, recieved %v", concretes.Units)
	}
}

func TestV1DebitAbstractsAccountBlocker(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	account1 := &utils.Account{
		Tenant:   "cgrates.org",
		ID:       "ACCOUNT1",
		Weights:  utils.DynamicWeights{{Weight: 20}},
		Blockers: utils.DynamicBlockers{{Blocker: true}},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID:      "AbstractBalance1",
				Weights: utils.DynamicWeights{{Weight: 10}},
				Type:    utils.MetaAbstract,
				Units:   utils.NewDecimal(10, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
	}

	account2 := &utils.Account{
		Tenant:  "cgrates.org",
		ID:      "ACCOUNT2",
		Weights: utils.DynamicWeights{{Weight: 10}},
		Balances: map[string]*utils.Balance{
			"AbstractBalance2": {
				ID:      "AbstractBalance2",
				Weights: utils.DynamicWeights{{Weight: 10}},
				Type:    utils.MetaAbstract,
				Units:   utils.NewDecimal(100, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
	}

	if err := dm.SetAccount(context.Background(), account1, true); err != nil {
		t.Error(err)
	}
	if err := dm.SetAccount(context.Background(), account2, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "evID",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: 30,
		},
	}

	reply := utils.EventCharges{}
	if err := accnts.V1DebitAbstracts(context.Background(), ev, &reply); err != nil {
		t.Error(err)
	}
	if reply.Abstracts.Compare(utils.NewDecimal(10, 0)) != 0 {
		t.Errorf("Expected 10, received %v", reply.Abstracts)
	}
	if _, has := reply.Accounts["ACCOUNT2"]; has {
		t.Errorf("ACCOUNT2 should not be debited, \nreceived %v", utils.ToJSON(reply.Accounts))
	}

	acc1, err := dm.GetAccount(context.Background(), "cgrates.org", "ACCOUNT1")
	if err != nil {
		t.Error(err)
	}
	if acc1.Balances["AbstractBalance1"].Units.Compare(utils.NewDecimal(0, 0)) != 0 {
		t.Errorf("Expected 0, received %+v", acc1.Balances["AbstractBalance1"].Units)
	}

	acc2, err := dm.GetAccount(context.Background(), "cgrates.org", "ACCOUNT2")
	if err != nil {
		t.Error(err)
	}
	if acc2.Balances["AbstractBalance2"].Units.Compare(utils.NewDecimal(100, 0)) != 0 {
		t.Errorf("Expected 100, received %+v", acc2.Balances["AbstractBalance2"].Units)
	}
}

func TestAccountsDebitBalanceBlocker(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)

	acc := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "ACC1",
		Balances: map[string]*utils.Balance{
			"abstractBalance1": {
				ID:       "abstractBalance1",
				Type:     utils.MetaAbstract,
				Weights:  utils.DynamicWeights{{Weight: 20}},
				Blockers: utils.DynamicBlockers{{Blocker: true}},
				Units:    utils.NewDecimal(10, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
			"abstractBalance2": {
				ID:      "abstractBalance2",
				Type:    utils.MetaAbstract,
				Weights: utils.DynamicWeights{{Weight: 10}},
				Units:   utils.NewDecimal(100, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
	}

	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "evID",
		Event:  map[string]any{},
		APIOpts: map[string]any{
			utils.MetaUsage: utils.NewDecimal(30, 0),
		},
	}

	ec, err := accnts.accountsDebit(context.Background(), []*utils.Account{acc}, ev, false, false)
	if err != nil {
		t.Error(err)
	}
	if ec.Abstracts.Compare(utils.NewDecimal(10, 0)) != 0 {
		t.Errorf("Expected 10, received %v", ec.Abstracts)
	}
	if acc.Balances["abstractBalance1"].Units.Compare(utils.NewDecimal(0, 0)) != 0 {
		t.Errorf("Expected 0, received %v", acc.Balances["abstractBalance1"].Units)
	}
	if acc.Balances["abstractBalance2"].Units.Compare(utils.NewDecimal(100, 0)) != 0 {
		t.Errorf("Expected 100, received %v", acc.Balances["abstractBalance2"].Units)
	}
}

func TestAccountsDebitBalanceBlockerNotMatchingFilter(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)
	acc := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "accountID",
		Balances: map[string]*utils.Balance{
			"abstractBalance": {
				ID:      "abstractBalance",
				Type:    utils.MetaAbstract,
				Weights: utils.DynamicWeights{{Weight: 20}},
				Blockers: utils.DynamicBlockers{{
					Blocker:   true,
					FilterIDs: []string{"*string:~*req.Account:1001"}}},
				Units: utils.NewDecimal(10, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
			"abstractBalance2": {
				ID:      "abstractBalance2",
				Type:    utils.MetaAbstract,
				Weights: utils.DynamicWeights{{Weight: 10}},
				Units:   utils.NewDecimal(100, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
	}
	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "evID",
		Event: map[string]any{
			utils.AccountField: "1004",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: utils.NewDecimal(30, 0),
		},
	}

	ec, err := accnts.accountsDebit(context.Background(), []*utils.Account{acc}, ev, false, false)
	if err != nil {
		t.Error(err)
	}
	if ec.Abstracts.Compare(utils.NewDecimal(30, 0)) != 0 {
		t.Errorf("Expected 30, received %v", ec.Abstracts)
	}
	if acc.Balances["abstractBalance"].Units.Compare(utils.NewDecimal(0, 0)) != 0 {
		t.Errorf("Expected 0, received %v", acc.Balances["abstractBalance"].Units)
	}
	if acc.Balances["abstractBalance2"].Units.Compare(utils.NewDecimal(80, 0)) != 0 {
		t.Errorf("Expected 80, received %v", acc.Balances["abstractBalance2"].Units)
	}

	acc.Balances["abstractBalance"].Units = utils.NewDecimal(10, 0)
	ev.Event[utils.AccountField] = "1001"
	ec, err = accnts.accountsDebit(context.Background(), []*utils.Account{acc}, ev, false, false)
	if err != nil {
		t.Error(err)
	}
	if ec.Abstracts.Compare(utils.NewDecimal(10, 0)) != 0 {
		t.Errorf("Expected 10, received %v", ec.Abstracts)
	}
	if acc.Balances["abstractBalance"].Units.Compare(utils.NewDecimal(0, 0)) != 0 {
		t.Errorf("Expected 0, received %v", acc.Balances["abstractBalance"].Units)
	}
	if acc.Balances["abstractBalance2"].Units.Compare(utils.NewDecimal(80, 0)) != 0 {
		t.Errorf("Expected 80, received %v", acc.Balances["abstractBalance2"].Units)
	}
}

func TestAccountsDebitAbstractNilUnits(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(
		map[string]engine.DataDB{utils.MetaDefault: data},
		cfg.DbCfg(),
	)
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	accntsPrf := []*utils.Account{
		{
			Tenant: "cgrates.org",
			ID:     "TestAccountsDebitAbstractNilUnits",
			Balances: map[string]*utils.Balance{
				"AbstractBalance1": {
					ID:   "AbstractBalance1",
					Type: utils.MetaAbstract,
					CostIncrements: []*utils.CostIncrement{
						{
							Increment:    utils.NewDecimal(1, 0),
							FixedFee:     utils.NewDecimal(0, 0),
							RecurrentFee: utils.NewDecimal(0, 0),
						},
					},
				},
			},
		},
	}

	cgrEvent := &utils.CGREvent{
		ID:     "IDAccountsDebitAbstractNilUnits",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "TestAccountsDebitAbstractNilUnits",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: "2",
		},
	}

	if _, err := accnts.accountsDebit(
		context.Background(), accntsPrf, cgrEvent, false, false,
	); err != nil {
		t.Fatalf("unexpected error for abstract balance with nil Units: %v", err)
	}
}

func TestAccountsDebitUnitFactorsWithFilters(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)
	acc := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "ACCOUNT1",
		Balances: map[string]*utils.Balance{
			"abstractBalance": {
				ID:   "abstractBalance",
				Type: utils.MetaAbstract,
				Weights: utils.DynamicWeights{
					{
						Weight: 10,
					},
				},
				Units: utils.NewDecimal(100, 0),
				UnitFactors: []*utils.UnitFactor{
					{
						FilterIDs: []string{"*string:~*req.Category:sms"},
						Factor:    utils.NewDecimal(1, 0),
					},
					{
						FilterIDs: []string{"*string:~*req.Category:data"},
						Factor:    utils.NewDecimal(10, 0),
					},
				},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
	}
	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "evID1",
		Event: map[string]any{
			utils.Category: "sms",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: utils.NewDecimal(5, 0),
		},
	}

	ec, err := accnts.accountsDebit(context.Background(), []*utils.Account{acc}, ev, false, false)
	if err != nil {
		t.Error(err)
	}
	if ec.Abstracts.Compare(utils.NewDecimal(5, 0)) != 0 {
		t.Errorf("Expected 5, received %+v", ec.Abstracts)
	}
	if acc.Balances["abstractBalance"].Units.Compare(utils.NewDecimal(95, 0)) != 0 {
		t.Errorf("Expected 95, received %v", acc.Balances["abstractBalance"].Units)
	}

	ev.Event[utils.Category] = "data"
	ec, err = accnts.accountsDebit(context.Background(), []*utils.Account{acc}, ev, false, false)
	if err != nil {
		t.Error(err)
	}
	if ec.Abstracts.Compare(utils.NewDecimal(5, 0)) != 0 {
		t.Errorf("Expected 5, received %v", ec.Abstracts)
	}
	if len(ec.UnitFactors) != 1 {
		t.Errorf("Expected 1, received %v", len(ec.UnitFactors))
	}
	if acc.Balances["abstractBalance"].Units.Compare(utils.NewDecimal(45, 0)) != 0 {
		t.Errorf("Expected 45, received %v", acc.Balances["abstractBalance"].Units)
	}
}

func TestRefundChargesJoinedChargeSameAccountBalances(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	account1 := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "ACCOUNT1",
		Balances: map[string]*utils.Balance{
			"abstractBalance": {
				ID:      "abstractBalance",
				Type:    utils.MetaAbstract,
				Units:   utils.NewDecimal(0, 0),
				Weights: utils.DynamicWeights{{Weight: 20}},
				CostIncrements: []*utils.CostIncrement{{
					Increment:    utils.NewDecimal(1, 0),
					FixedFee:     utils.NewDecimal(0, 0),
					RecurrentFee: utils.NewDecimal(0, 0),
				}},
			},
			"concreteBalance": {
				ID:      "concreteBalance",
				Type:    utils.MetaConcrete,
				Units:   utils.NewDecimal(0, 0),
				Weights: utils.DynamicWeights{{Weight: 10}},
				CostIncrements: []*utils.CostIncrement{{
					Increment:    utils.NewDecimal(1, 0),
					FixedFee:     utils.NewDecimal(0, 0),
					RecurrentFee: utils.NewDecimal(0, 0),
				}},
			},
		},
	}
	if err := dm.SetAccount(context.Background(), account1, true); err != nil {
		t.Fatal(err)
	}

	ec := &utils.EventCharges{
		Abstracts: utils.NewDecimal(10, 0),
		Concretes: utils.NewDecimal(5, 0),
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "1df1c3b",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"1df1c3b": {
				AccountID:       "ACCOUNT1",
				BalanceID:       "abstractBalance",
				Units:           utils.NewDecimal(10, 0),
				UnitFactorID:    "54c5bb9",
				RatingID:        "0faf226",
				JoinedChargeIDs: []string{"aac7ed5"},
			},
			"aac7ed5": {
				AccountID:    "ACCOUNT1",
				BalanceID:    "concreteBalance",
				Units:        utils.NewDecimal(5, 0),
				UnitFactorID: "44c5bb8",
				BalanceLimit: utils.NewDecimal(0, 0),
			},
		},
		UnitFactors: map[string]*utils.UnitFactor{
			"54c5bb9": {
				Factor: utils.NewDecimal(1024, 0),
			},
			"44c5bb8": {
				Factor: utils.NewDecimal(100, 0),
			},
		},
		Rating: map[string]*utils.RateSInterval{
			"0faf226": {
				Increments: []*utils.RateSIncrement{
					{
						RateIntervalIndex: 0,
						RateID:            "2097669",
						CompressFactor:    1,
					},
				},
				CompressFactor: 1,
			},
		},
		Rates: map[string]*utils.IntervalRate{
			"2097669": {
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(1, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"ACCOUNT1": account1,
		},
	}

	if _, _, err := accnts.refundCharges(context.Background(), "cgrates.org", ec); err != nil {
		t.Error(err)
	}

	acc, err := dm.GetAccount(context.Background(), "cgrates.org", "ACCOUNT1")
	if err != nil {
		t.Error(err)
	}
	if acc.Balances["abstractBalance"].Units.Compare(utils.NewDecimal(10240, 0)) != 0 {
		t.Errorf("Expected 10240, received %v", acc.Balances["abstractBalance"].Units)
	}
	if acc.Balances["concreteBalance"].Units.Compare(utils.NewDecimal(500, 0)) != 0 {
		t.Errorf("Expected 500, received %v", acc.Balances["concreteBalance"].Units)
	}
}

func TestRefundChargesSetAccountError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dbMock := &engine.DataDBMock{
		GetAccountDrvF: func(context.Context, string, string) (*utils.Account, error) {
			accPrf := &utils.Account{
				Tenant: "cgrates.org",
				ID:     "ACCOUNT1",
				Balances: map[string]*utils.Balance{
					"abstractBalance": {
						ID:      "abstractBalance",
						Type:    utils.MetaAbstract,
						Units:   utils.NewDecimal(0, 0),
						Weights: utils.DynamicWeights{{Weight: 20}},
						CostIncrements: []*utils.CostIncrement{{
							Increment:    utils.NewDecimal(1, 0),
							FixedFee:     utils.NewDecimal(0, 0),
							RecurrentFee: utils.NewDecimal(0, 0),
						}},
					},
				},
			}
			return accPrf, nil
		},
		SetAccountDrvF: func(context.Context, *utils.Account) error {
			return utils.ErrNotImplemented
		},
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dbMock}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	ec := &utils.EventCharges{
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "54c5bb9",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"54c5bb9": {
				AccountID: "ACCOUNT1",
				BalanceID: "abstractBalance",
				Units:     utils.NewDecimal(10, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"ACCOUNT1": {
				Tenant: "cgrates.org",
				ID:     "ACCOUNT1",
				Balances: map[string]*utils.Balance{
					"abstractBalance": {
						ID:   "abstractBalance",
						Type: utils.MetaAbstract,
					},
				},
			},
		},
	}

	_, _, err := accnts.refundCharges(context.Background(), "cgrates.org", ec)
	if err == nil || err != utils.ErrNotImplemented {
		t.Errorf("Expected %v, received %v", utils.ErrNotImplemented, err)
	}
}

func TestAccountsDebitBalanceLimitWithoutIncrement(t *testing.T) {
	for _, tc := range []struct {
		name      string
		increment *utils.Decimal
	}{
		{
			name: "nilIncrement",
		},
		{
			name:      "zeroIncrement",
			increment: utils.NewDecimal(0, 0),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.NewDefaultCGRConfig()
			accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)
			account := &utils.Account{
				Tenant: "cgrates.org",
				ID:     "test",
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID:    "AbstractBalance1",
						Type:  utils.MetaAbstract,
						Units: utils.NewDecimal(1, 0),
						Opts:  map[string]any{utils.MetaBalanceLimit: float64(0)},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    tc.increment,
								FixedFee:     utils.NewDecimal(0, 0),
								RecurrentFee: utils.NewDecimal(0, 0),
							},
						},
					},
				},
			}
			cgrEvent := &utils.CGREvent{
				Tenant: "cgrates.org",
				Event:  map[string]any{},
				APIOpts: map[string]any{
					utils.MetaUsage: utils.NewDecimal(2, 0),
				},
			}
			evChExp := &utils.EventCharges{
				Abstracts: utils.NewDecimal(1, 0),
				Charges: []*utils.ChargeEntry{
					{
						ChargingID:     "charge1",
						CompressFactor: 1,
					},
				},
				Accounting: map[string]*utils.AccountCharge{
					"charge1": {
						AccountID:    "test",
						BalanceID:    "AbstractBalance1",
						Units:        utils.NewDecimal(1, 0),
						BalanceLimit: utils.NewDecimal(0, 0),
						RatingID:     "rating1",
					},
				},
				UnitFactors: map[string]*utils.UnitFactor{},
				Rating: map[string]*utils.RateSInterval{
					"rating1": {
						Increments: []*utils.RateSIncrement{
							{
								RateID:         "rate1",
								CompressFactor: 1,
							},
						},
						CompressFactor: 1,
					},
				},
				Rates: map[string]*utils.IntervalRate{
					"rate1": {
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
				Accounts: map[string]*utils.Account{
					"test": {
						Tenant: "cgrates.org",
						ID:     "test",
						Balances: map[string]*utils.Balance{
							"AbstractBalance1": {
								ID:    "AbstractBalance1",
								Type:  utils.MetaAbstract,
								Units: utils.NewDecimal(0, 0),
								Opts:  map[string]any{utils.MetaBalanceLimit: float64(0)},
								CostIncrements: []*utils.CostIncrement{
									{
										Increment:    tc.increment,
										FixedFee:     utils.NewDecimal(0, 0),
										RecurrentFee: utils.NewDecimal(0, 0),
									},
								},
							},
						},
					},
				},
			}
			charges, err := accnts.accountsDebit(context.Background(), []*utils.Account{account}, cgrEvent, false, false)
			if err != nil {
				t.Fatal(err)
			}
			if !charges.Equals(evChExp) {
				t.Errorf("Expected %v, \n received %v", utils.ToJSON(evChExp), utils.ToJSON(charges))
			}
		})
	}
}

func TestAccountsDebitBalanceLimitWithFixedFee(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)

	account := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "test",
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID:    "AbstractBalance1",
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(1, 0),
				Opts:  map[string]any{utils.MetaBalanceLimit: float64(1)},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(1, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
	}
	cgrEvent := &utils.CGREvent{
		Tenant: "cgrates.org",
		Event:  map[string]any{},
		APIOpts: map[string]any{
			utils.MetaUsage: utils.NewDecimal(1, 0),
		},
	}
	evChExp := &utils.EventCharges{
		Abstracts:   utils.NewDecimal(0, 0),
		Accounting:  map[string]*utils.AccountCharge{},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating:      map[string]*utils.RateSInterval{},
		Rates:       map[string]*utils.IntervalRate{},
		Accounts: map[string]*utils.Account{
			"test": {
				Tenant: "cgrates.org",
				ID:     "test",
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID:    "AbstractBalance1",
						Type:  utils.MetaAbstract,
						Units: utils.NewDecimal(1, 0),
						Opts:  map[string]any{utils.MetaBalanceLimit: float64(1)},
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(1, 0),
								FixedFee:     utils.NewDecimal(1, 0),
								RecurrentFee: utils.NewDecimal(0, 0),
							},
						},
					},
				},
			},
		},
	}
	charges, err := accnts.accountsDebit(context.Background(), []*utils.Account{account}, cgrEvent, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !charges.Equals(evChExp) {
		t.Errorf("Expected %v, \n received %v", utils.ToJSON(evChExp), utils.ToJSON(charges))
	}
}

func TestAccountSMatchingAccountForEvent(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	cgrEv := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "evID",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: utils.NewDecimal(2, 0),
		},
	}

	evNm := utils.MapStorage{
		utils.MetaReq:  cgrEv.Event,
		utils.MetaOpts: cgrEv.APIOpts,
	}

	acc, weight, err := accnts.matchingAccountForEvent(context.Background(), "cgrates.org", cgrEv, evNm, "acc1", false)
	if err != nil {
		t.Error(err)
	}
	if acc != nil {
		t.Errorf("Expected nil, received %v", acc)
	}
	if weight != 0 {
		t.Errorf("Expected 0, received %v", weight)
	}
}

func TestMatchingAccountForEventDBError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	cm := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: &dataDBMockError{}}, cfg.DbCfg())
	dm := engine.NewDataManager(cm, cfg, nil, locker)
	dm.SetCache(cacheS)
	acnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, dm)
	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
	}

	evNm := utils.MapStorage{
		utils.MetaReq:  ev.Event,
		utils.MetaOpts: ev.APIOpts,
	}
	acc, weight, err := acnts.matchingAccountForEvent(context.Background(), "cgrates.org", ev, evNm, "accID", false)
	if err != utils.ErrNotImplemented {
		t.Errorf("Expected %v, received %v", utils.ErrNotImplemented, err)
	}
	if acc != nil {
		t.Errorf("Expected nil, received %v", acc)
	}
	if weight != 0 {
		t.Errorf("Expected 0, received %v", weight)
	}
}

func TestMatchingAccountsForEventAccountSelection(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, dm), nil, dm)

	acc1 := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "ACC_1",
		FilterIDs: []string{"*string:~*req.Account:1001"},
		Weights: utils.DynamicWeights{
			{
				Weight: 10,
			},
		},
	}

	acc2 := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "ACC_2",
		FilterIDs: []string{"*string:~*req.Account:1001"},
		Weights: utils.DynamicWeights{
			{
				Weight: 20,
			},
		},
	}

	acc3 := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "ACC_3",
		FilterIDs: []string{"*string:~*req.Account:1002"},
		Weights: utils.DynamicWeights{
			{
				Weight: 15,
			},
		},
	}

	if err := dm.SetAccount(context.Background(), acc1, true); err != nil {
		t.Fatal(err)
	}
	if err := dm.SetAccount(context.Background(), acc2, true); err != nil {
		t.Fatal(err)
	}
	if err := dm.SetAccount(context.Background(), acc3, true); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name          string
		account       string
		accIDs        []string
		ignoreFilters bool
		expIDs        []string
		expErr        error
	}{
		{
			name:    "missing account is skipped",
			account: "1001",
			accIDs:  []string{"ACC_1", "MISSING", "ACC_2"},
			expIDs:  []string{"ACC_2", "ACC_1"},
		},
		{
			name:    "filter not passing",
			account: "1001",
			accIDs:  []string{"ACC_3"},
			expErr:  utils.ErrNotFound,
		},
		{
			name:    "indexed match sorted by weight",
			account: "1001",
			expIDs:  []string{"ACC_2", "ACC_1"},
		},
		{
			name:    "indexed no match",
			account: "1003",
			expErr:  utils.ErrNotFound,
		},
		{
			name:    "only missing account",
			account: "1001",
			accIDs:  []string{"MISSING"},
			expErr:  utils.ErrNotFound,
		},
		{
			name:          "ignore filters true",
			account:       "1001",
			accIDs:        []string{"ACC_3"},
			ignoreFilters: true,
			expIDs:        []string{"ACC_3"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ev := &utils.CGREvent{
				Tenant: "cgrates.org",
				ID:     "evID",
				Event: map[string]any{
					utils.AccountField: tc.account,
				},
				APIOpts: map[string]any{},
			}

			accs, err := accnts.matchingAccountsForEvent(context.Background(), "cgrates.org", ev, tc.accIDs, tc.ignoreFilters)
			if err != tc.expErr {
				t.Errorf("Expected %v, received %v", tc.expErr, err)
			}

			var ids []string
			for _, acc := range accs {
				ids = append(ids, acc.ID)
			}
			if !reflect.DeepEqual(ids, tc.expIDs) {
				t.Errorf("Expected %v, received %v", tc.expIDs, ids)
			}
		})
	}
}

func TestProcessThresholds(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	connMgr := engine.NewConnManager(cfg)
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, connMgr, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	connMgr.SetCache(cacheS)
	dm.SetCache(cacheS)

	var cgrEv *utils.CGREvent
	cc := &testMockCall{
		calls: map[string]func(_ context.Context, _, _ any) error{
			utils.ThresholdSv1ProcessEvent: func(_ context.Context, args, _ any) error {
				cgrEv = args.(*utils.CGREvent)
				return nil
			},
		},
	}
	chanInternal := make(chan birpc.ClientConnector, 1)
	chanInternal <- cc
	connID := utils.ConcatenatedKey(utils.MetaInternal, utils.MetaThresholds)
	cfg.AccountSCfg().Conns[utils.MetaThresholds] = []*config.DynamicConns{{ConnIDs: []string{connID}}}
	connMgr.AddInternalConn(connID, utils.ThresholdSv1, chanInternal)

	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), connMgr, nil)

	acnt := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "ACCOUNT1",
		Weights: utils.DynamicWeights{
			{
				Weight: 20,
			},
		},
		Blockers: utils.DynamicBlockers{
			{
				Blocker: true,
			},
		},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 10,
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(10, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
	}

	tests := []struct {
		name   string
		opts   map[string]any
		expIDs any
	}{
		{
			name: "ThresholdIDs from opts",
			opts: map[string]any{
				utils.MetaThresholds:          true,
				utils.OptsThresholdProfileIDs: []string{"THR1", "THR2"},
			},
			expIDs: []string{"THR1", "THR2"},
		},
		{
			name: "no ThresholdIDs while thresholds is true",
			opts: map[string]any{
				utils.MetaThresholds: true,
			},
			expIDs: nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ev := &utils.CGREvent{
				Tenant:  "cgrates.org",
				ID:      "evID",
				Event:   map[string]any{},
				APIOpts: tc.opts,
			}
			_, err := accnts.processThresholds(context.Background(), ev, acnt, nil)
			if err != nil {
				t.Fatal(err)
			}
			if cgrEv == nil {
				t.Fatal("ThresholdS was not called")
			}
			rcv := cgrEv.APIOpts[utils.OptsThresholdProfileIDs]
			if !reflect.DeepEqual(rcv, tc.expIDs) {
				t.Errorf("Expected %v \n received %v", tc.expIDs, rcv)
			}
		})
	}
}

func TestProcessThresholdsAccountIDsPriority(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	connMgr := engine.NewConnManager(cfg)
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, connMgr, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	connMgr.SetCache(cacheS)
	dm.SetCache(cacheS)

	var cgrEv *utils.CGREvent
	cc := &testMockCall{
		calls: map[string]func(_ context.Context, _, _ any) error{
			utils.ThresholdSv1ProcessEvent: func(_ context.Context, args, reply any) error {
				cgrEv = args.(*utils.CGREvent)
				*reply.(*[]string) = []string{"TH_CALL"}
				return nil
			},
		},
	}
	chanInternal := make(chan birpc.ClientConnector, 1)
	chanInternal <- cc
	connID := utils.ConcatenatedKey(utils.MetaInternal, utils.MetaThresholds)
	cfg.AccountSCfg().Conns[utils.MetaThresholds] = []*config.DynamicConns{{ConnIDs: []string{connID}}}
	connMgr.AddInternalConn(connID, utils.ThresholdSv1, chanInternal)

	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), connMgr, nil)

	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "evID",
		APIOpts: map[string]any{
			utils.MetaThresholds:          true,
			utils.MetaEventType:           utils.MetaSession,
			utils.MetaEventSource:         utils.MetaSessionS,
			utils.OptsThresholdProfileIDs: []string{"TH_EVENT"},
			"ICCID":                       "8901000000000000502",
		},
	}

	acnt := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "ACC1",
		Weights: utils.DynamicWeights{
			{
				Weight: 20,
			},
		},
		Blockers: utils.DynamicBlockers{
			{
				Blocker: true,
			},
		},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 10,
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(10, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
		ThresholdIDs: []string{"TH_ACC1"},
	}

	tIDs, err := accnts.processThresholds(context.Background(), ev, acnt, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tIDs, []string{"TH_CALL"}) {
		t.Errorf("Expected %v \n received %v", []string{"TH_CALL"}, tIDs)
	}
	if cgrEv == nil {
		t.Fatal("ThresholdS was not called")
	}
	want := map[string]any{
		utils.MetaThresholds:          true,
		utils.MetaEventType:           utils.MetaAccount,
		utils.MetaEventSource:         utils.MetaAccounts,
		utils.OptsThresholdProfileIDs: []string{"TH_ACC1"},
		"ICCID":                       "8901000000000000502",
	}
	if !reflect.DeepEqual(cgrEv.APIOpts, want) {
		t.Errorf("threshold event APIOpts: %v, want %v", cgrEv.APIOpts, want)
	}
}

func TestProcessThresholdsNotConnected(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)

	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "evID",
		APIOpts: map[string]any{
			utils.MetaThresholds: true,
		},
	}
	acnt := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "ACC1",
		Weights: utils.DynamicWeights{
			{
				Weight: 20,
			},
		},
		Blockers: utils.DynamicBlockers{
			{
				Blocker: true,
			},
		},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 10,
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(10, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
		ThresholdIDs: []string{"TH1"},
	}

	expected := "NOT_CONNECTED: ThresholdS"
	tIDs, err := accnts.processThresholds(context.Background(), ev, acnt, nil)
	if err == nil || err.Error() != expected {
		t.Errorf("Expected %v, received %v", expected, err)
	}
	if tIDs != nil {
		t.Errorf("Expected %v \n received %v", nil, tIDs)
	}
}

func TestProcessThresholdsCallError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	connMgr := engine.NewConnManager(cfg)
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, connMgr, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	connMgr.SetCache(cacheS)
	dm.SetCache(cacheS)

	cc := &testMockCall{
		calls: map[string]func(_ context.Context, _, _ any) error{
			utils.ThresholdSv1ProcessEvent: func(_ context.Context, _, _ any) error {
				return utils.ErrNotImplemented
			},
		},
	}
	chanInternal := make(chan birpc.ClientConnector, 1)
	chanInternal <- cc
	connID := utils.ConcatenatedKey(utils.MetaInternal, utils.MetaThresholds)
	cfg.AccountSCfg().Conns[utils.MetaThresholds] = []*config.DynamicConns{{ConnIDs: []string{connID}}}
	connMgr.AddInternalConn(connID, utils.ThresholdSv1, chanInternal)

	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), connMgr, nil)
	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "evID",
		APIOpts: map[string]any{
			utils.MetaThresholds: true,
		},
	}
	acnt := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "ACC1",
		Weights: utils.DynamicWeights{
			{
				Weight: 20,
			},
		},
		Blockers: utils.DynamicBlockers{
			{
				Blocker: true,
			},
		},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 10,
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(10, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
		ThresholdIDs: []string{"TH1"},
	}

	tIDs, err := accnts.processThresholds(context.Background(), ev, acnt, nil)
	if err != utils.ErrNotImplemented {
		t.Errorf("Expected %v, received %v", utils.ErrNotImplemented, err)
	}
	if tIDs != nil {
		t.Errorf("Expected %v \n received %v", nil, tIDs)
	}
}

func TestProcessThresholdsInvalidOpts(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	connMgr := engine.NewConnManager(cfg)
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, connMgr, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	connMgr.SetCache(cacheS)
	dm.SetCache(cacheS)

	var called int
	cc := &testMockCall{
		calls: map[string]func(_ context.Context, _, _ any) error{
			utils.ThresholdSv1ProcessEvent: func(_ context.Context, _, reply any) error {
				called++
				return nil
			},
		},
	}
	chanInternal := make(chan birpc.ClientConnector, 1)
	chanInternal <- cc
	connID := utils.ConcatenatedKey(utils.MetaInternal, utils.MetaThresholds)
	cfg.AccountSCfg().Conns[utils.MetaThresholds] = []*config.DynamicConns{{ConnIDs: []string{connID}}}
	connMgr.AddInternalConn(connID, utils.ThresholdSv1, chanInternal)

	acnt := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "ACC1",
		Weights: utils.DynamicWeights{
			{
				Weight: 20,
			},
		},
		Blockers: utils.DynamicBlockers{
			{
				Blocker: true,
			},
		},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID: "AbstractBalance1",
				Weights: utils.DynamicWeights{
					{
						Weight: 10,
					},
				},
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(10, 0),
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
		ThresholdIDs: []string{"TH1"},
	}

	for _, tc := range []struct {
		name   string
		opts   map[string]any
		expErr string
	}{
		{
			name: "empty APIOpts",
			opts: map[string]any{},
		},
		{
			name: "thresholds false",
			opts: map[string]any{
				utils.MetaThresholds: false,
			},
		},
		{
			name: "invalid format",
			opts: map[string]any{
				utils.MetaThresholds: "trueee",
			},
			expErr: `strconv.ParseBool: parsing "trueee": invalid syntax`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), connMgr, nil)

			ev := &utils.CGREvent{
				Tenant:  "cgrates.org",
				ID:      "evID",
				APIOpts: tc.opts,
			}

			tIDs, err := accnts.processThresholds(context.Background(), ev, acnt, nil)
			if err != nil && err.Error() != tc.expErr {
				t.Errorf("Expected %v \n received %v", tc.expErr, err)
			}
			if called != 0 {
				t.Errorf("Expected %v calls \n received %v calls", 0, called)
			}
			if tIDs != nil {
				t.Errorf("Expected %v \n received %v", nil, tIDs)
			}
		})
	}
}

func TestAccountsDebitRatesNotConnected(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	connMngr := engine.NewConnManager(cfg)
	idb, err := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if err != nil {
		t.Error(err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: idb}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, connMngr, locker)
	cacheS := engine.NewCacheS(cfg, dm, connMngr, nil, locker)
	connMngr.SetCache(cacheS)
	dm.SetCache(cacheS)
	fltrs := engine.NewFilterS(cfg, connMngr, dm)

	rtPrf := &utils.RateProfile{
		ID:        "RP1",
		Tenant:    "cgrates.org",
		FilterIDs: []string{"*string:~*req.Account:1001"},
		Rates: map[string]*utils.Rate{
			"RATE1": {
				ID: "RATE1",
				IntervalRates: []*utils.IntervalRate{
					{
						FixedFee:     utils.NewDecimal(2, 1),
						RecurrentFee: utils.NewDecimal(1, 0),
					},
				},
			},
		},
	}
	if err := dm.SetRateProfile(context.Background(), rtPrf, false, true); err != nil {
		t.Error(err)
	}
	accnts := NewAccountS(cfg, fltrs, connMngr, dm)

	accntsPrf := []*utils.Account{
		{
			Tenant:    "cgrates.org",
			ID:        "acc1",
			FilterIDs: []string{"*string:~*req.Account:1001"},
			Balances: map[string]*utils.Balance{
				"ConcreteBal1": {
					ID: "ConcreteBal1",
					Weights: utils.DynamicWeights{
						{
							Weight: 10,
						},
					},
					Type:  utils.MetaConcrete,
					Units: &utils.Decimal{Big: decimal.New(90, 0)},
				},
			},
		},
	}

	cgrEvent := &utils.CGREvent{
		ID:     "evID",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
		APIOpts: map[string]any{
			utils.OptsAccountsUsage: "2s",
		},
	}
	expErr := "RATES_ERROR:NOT_CONNECTED: RateS"
	if _, err := accnts.accountsDebit(context.Background(), accntsPrf, cgrEvent, false, false); err == nil || err.Error() != expErr {
		t.Errorf("Expected %v, recieved %v", expErr, err)
	}
}

func TestAccountDebitBalanceTypes(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, nil)
	account := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "ACC1",
		FilterIDs: []string{"*string:~*req.Account:1001"},
		Balances: map[string]*utils.Balance{
			"abstractBalance1": {
				ID:      "abstractBalance1",
				Type:    utils.MetaAbstract,
				Units:   utils.NewDecimal(5, 0),
				Weights: utils.DynamicWeights{{Weight: 20}},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
			"abstractBalance2": {
				ID:      "abstractBalance2",
				Type:    utils.MetaAbstract,
				Units:   utils.NewDecimal(100, 0),
				Weights: utils.DynamicWeights{{Weight: 10}},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
			"balance": {
				ID:      "balance",
				Type:    "unknown",
				Units:   utils.NewDecimal(50, 0),
				Weights: utils.DynamicWeights{{Weight: 30}},
				CostIncrements: []*utils.CostIncrement{
					{
						Increment:    utils.NewDecimal(1, 0),
						FixedFee:     utils.NewDecimal(0, 0),
						RecurrentFee: utils.NewDecimal(0, 0),
					},
				},
			},
		},
	}
	ev := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "EV",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
		APIOpts: map[string]any{
			utils.MetaUsage: utils.NewDecimal(8, 0),
		},
	}

	ec, err := accnts.accountsDebit(context.Background(), []*utils.Account{account}, ev, false, false)
	if err != nil {
		t.Fatal(err)
	}

	if ec.Abstracts.Compare(utils.NewDecimal(8, 0)) != 0 {
		t.Errorf("Expected %v \nreceived %v", utils.NewDecimal(8, 0), ec.Abstracts)
	}
	if account.Balances["abstractBalance1"].Units.Compare(utils.NewDecimal(0, 0)) != 0 {
		t.Errorf("Expected %v \nreceived %v", utils.NewDecimal(0, 0), account.Balances["abstractBalance1"].Units)
	}
	if account.Balances["abstractBalance2"].Units.Compare(utils.NewDecimal(97, 0)) != 0 {
		t.Errorf("Expected %v \nreceived %v", utils.NewDecimal(97, 0), account.Balances["abstractBalance2"].Units)
	}
	if account.Balances["balance"].Units.Compare(utils.NewDecimal(50, 0)) != 0 {
		t.Errorf("Expected %v \nreceived %v", utils.NewDecimal(50, 0), account.Balances["balance"].Units)
	}
}

func TestRefundChargesDBError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: &dataDBMockError{}}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	dm.SetCache(cacheS)
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, nil), nil, dm)
	acc := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "ACC1",
		Balances: map[string]*utils.Balance{
			"ConcreteBalance": {
				ID:    "ConcreteBalance",
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(5, 0),
			},
		},
	}

	ec := &utils.EventCharges{
		Charges: []*utils.ChargeEntry{
			{
				ChargingID:     "chrg1",
				CompressFactor: 1,
			},
		},
		Accounting: map[string]*utils.AccountCharge{
			"chrg1": {
				AccountID: "ACC1",
				BalanceID: "ConcreteBalance",
				Units:     utils.NewDecimal(10, 0),
			},
		},
		Accounts: map[string]*utils.Account{
			"ACC1": acc,
		},
	}
	accounts, _, err := accnts.refundCharges(context.Background(), "cgrates.org", ec)
	if err != utils.ErrNotImplemented {
		t.Errorf("Expected %v \nreceived %v", utils.ErrNotImplemented, err)
	}
	if accounts != nil {
		t.Errorf("Expected %v \nreceived %v", nil, accounts)
	}
}
