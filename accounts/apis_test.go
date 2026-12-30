// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

func TestAccountsRefundCharges(t *testing.T) {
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
	acc := NewAccountS(cfg, &engine.FilterS{}, connMgr, dm)
	var reply string

	args := &utils.APIEventCharges{
		Tenant: "cgrates.org",
		EventCharges: &utils.EventCharges{
			Abstracts: nil,
		},
	}

	if err := acc.V1RefundCharges(context.Background(), args, &reply); err != nil {
		t.Error(err)
	}
	if reply != utils.OK {
		t.Errorf("Expected %v\n but received %v", utils.OK, reply)
	}
}

func TestAccountsActionRemoveBalance(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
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
	var setReply utils.AccountSummary

	if err := accnts.V1ActionSetBalance(context.Background(), argsSet, &setReply); err != nil {
		t.Error(err)
	}

	//remove it
	args := &utils.ArgsActRemoveBalances{}
	var reply string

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

	if err := accnts.V1ActionRemoveBalance(context.Background(), args, &reply); err != nil {
		t.Errorf("Expected %+v, received %+v", nil, err)
	}
}

func TestAccountsDebitConcretes(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	if err := dm.SetAccount(context.Background(),
		&utils.Account{

			Tenant:    "cgrates.org",
			ID:        "TestV1DebitAbstracts",
			FilterIDs: []string{"*string:~*req.Account:1004"},
			Balances: map[string]*utils.Balance{
				"AbstractBalance1": {
					ID: "AbstractBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 15,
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
			Opts: map[string]any{
				utils.MetaEventSource: utils.MetaAccounts,
			},
		}, true); err != nil {
		t.Error(err)
	}

	ev := &utils.CGREvent{
		ID:     "TestV1DebitID",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1004",
			utils.Usage:        "3m",
		},
		APIOpts: map[string]any{
			utils.MetaEventSource: utils.MetaAccounts,
		},
	}
	reply := utils.EventCharges{}
	if err := accnts.V1DebitConcretes(context.Background(), ev, &reply); err != nil {
		t.Errorf("Expected %+v, received %+v", nil, err)
	}

}

func TestAccountsMaxConcretes(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	if err := dm.SetAccount(context.Background(),
		&utils.Account{
			Tenant:    "cgrates.org",
			ID:        "TestV1DebitAbstracts",
			FilterIDs: []string{"*string:~*req.Account:1004"},
			Balances: map[string]*utils.Balance{
				"AbstractBalance1": {
					ID: "AbstractBalance1",
					Weights: utils.DynamicWeights{
						{
							Weight: 15,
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
		}, true); err != nil {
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
				Units:        utils.NewDecimal(int64(time.Minute), 0),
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
			"TestV1DebitAbstracts": {
				Tenant:    "cgrates.org",
				ID:        "TestV1DebitAbstracts",
				FilterIDs: []string{"*string:~*req.Account:1004"},
				Balances: map[string]*utils.Balance{
					"AbstractBalance1": {
						ID:   "AbstractBalance1",
						Type: utils.MetaAbstract,
						Weights: []*utils.DynamicWeight{
							{
								Weight: 15,
							},
						},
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
						Weights: []*utils.DynamicWeight{
							{
								Weight: 25,
							},
						},
						Type:  utils.MetaConcrete,
						Units: utils.NewDecimal(0, 0),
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
						Weights: []*utils.DynamicWeight{
							{
								Weight: 5,
							},
						},
						Type:  utils.MetaConcrete,
						Units: utils.NewDecimal(0, 0),
						CostIncrements: []*utils.CostIncrement{
							{
								Increment:    utils.NewDecimal(int64(time.Second), 0),
								FixedFee:     utils.NewDecimal(0, 0),
								RecurrentFee: utils.NewDecimal(1, 0),
							},
						},
					},
				},
			},
		},
	}
	if err := accnts.V1MaxConcretes(context.Background(), ev, &reply); err != nil {
		t.Error(err)
	} else {
		if !exEvCh.Equals(&reply) {
			t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(exEvCh), utils.ToJSON(reply))
		}
	}

	// check the account was not debited
	extAccPrf := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "TestV1DebitAbstracts",
		FilterIDs: []string{"*string:~*req.Account:1004"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID:   "AbstractBalance1",
				Type: utils.MetaAbstract,
				Weights: utils.DynamicWeights{
					{
						Weight: 15,
					},
				},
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
	if rplyAcc, err := dm.GetAccount(context.Background(), "cgrates.org", "TestV1DebitAbstracts"); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(rplyAcc, extAccPrf) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(extAccPrf), utils.ToJSON(rplyAcc))
	}
}

func TestAccountsActionSetBalance(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	cfg.AccountSCfg().Conns[utils.MetaRates] = []*config.DynamicConns{{ConnIDs: []string{"*internal"}}}
	connMgr := engine.NewConnManager(cfg)
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, connMgr, locker)
	cacheS := engine.NewCacheS(cfg, dm, connMgr, nil, locker)
	connMgr.SetCache(cacheS)
	dm.SetCache(cacheS)
	if err := dm.SetAccount(context.Background(),
		&utils.Account{
			Tenant: "cgrates.org",
			ID:     "test_ID1",
			Opts:   map[string]any{},
			Balances: map[string]*utils.Balance{
				"VoiceBalance": {
					ID: "VoiceBalance",
					Weights: utils.DynamicWeights{
						{
							Weight: 12,
						},
					},
					Type: "*abstract",
					Opts: map[string]any{
						"Destination": 10,
					},
					CostIncrements: []*utils.CostIncrement{
						{
							RecurrentFee: utils.NewDecimal(1, 1),
							Increment:    utils.NewDecimal(1, 1),
						},
					},
					Units: utils.NewDecimal(0, 0),
				},
			},
			Weights: utils.DynamicWeights{
				{
					Weight: 10,
				},
			},
		}, true); err != nil {
		t.Errorf("expected <%+v>,\nreceived <%+v>", nil, err)
	}
	accS := NewAccountS(cfg, &engine.FilterS{}, connMgr, dm)

	var rpEv utils.EventCharges
	ev := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
		APIOpts: map[string]any{},
	}
	if err := accS.V1DebitAbstracts(context.Background(), ev, &rpEv); err != nil {
		t.Errorf("\nExpected <%+v>, \nReceived <%+v>", nil, err)
	}

	expRating := &utils.RateSInterval{
		IntervalStart: nil,
		Increments: []*utils.RateSIncrement{
			{
				RateIntervalIndex: 0,
				RateID:            "id_for_test",
				CompressFactor:    1,
			},
		},
		CompressFactor: 1,
	}
	for _, val := range rpEv.Rating {
		val.Increments[0].RateID = "id_for_test"
		if !reflect.DeepEqual(val, expRating) {
			t.Errorf("\nExpected <%+v>, \nReceived <%+v>", expRating, val)
		}
	}
	rpEv.Rating = map[string]*utils.RateSInterval{}
	expEvAcc := &utils.EventCharges{
		Abstracts:   utils.NewDecimal(0, 0),
		Accounting:  map[string]*utils.AccountCharge{},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating:      map[string]*utils.RateSInterval{},
		Rates:       map[string]*utils.IntervalRate{},
		Accounts: map[string]*utils.Account{
			"test_ID1": {
				Tenant: "cgrates.org",
				ID:     "test_ID1",
				Weights: utils.DynamicWeights{
					{
						FilterIDs: nil,
						Weight:    10,
					},
				},
				Balances: map[string]*utils.Balance{
					"VoiceBalance": {
						ID: "VoiceBalance",
						Weights: utils.DynamicWeights{
							{
								FilterIDs: nil,
								Weight:    12,
							},
						},
						Type: "*abstract",
						Opts: map[string]any{
							"Destination": 10,
						},
						CostIncrements: []*utils.CostIncrement{
							{
								RecurrentFee: utils.NewDecimal(1, 1),
								Increment:    utils.NewDecimal(1, 1),
							},
						},
						Units: utils.NewDecimal(0, 0),
					},
				},
				Opts: map[string]any{},
			},
		},
	}
	eql := rpEv.Equals(expEvAcc)
	if eql != true {
		t.Errorf("\nExpected <%+v>, \nReceived <%+v>", true, eql)
	}
}

func TestAccountsDebitAbstracts(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	cfg.AccountSCfg().Conns[utils.MetaRates] = []*config.DynamicConns{{ConnIDs: []string{"*internal"}}}
	connMgr := engine.NewConnManager(cfg)
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, connMgr, locker)
	cacheS := engine.NewCacheS(cfg, dm, connMgr, nil, locker)
	connMgr.SetCache(cacheS)
	dm.SetCache(cacheS)
	accS := NewAccountS(cfg, &engine.FilterS{}, connMgr, dm)
	err := dm.SetAccount(context.Background(),
		&utils.Account{
			Tenant: "cgrates.org",
			ID:     "test_ID1",
			Opts:   map[string]any{},
			Balances: map[string]*utils.Balance{
				"VoiceBalance": {
					ID: "VoiceBalance",
					Weights: utils.DynamicWeights{
						{
							Weight: 12,
						},
					},
					Type: "*abstract",
					Opts: map[string]any{
						"Destination": 10,
					},
					CostIncrements: []*utils.CostIncrement{
						{
							RecurrentFee: utils.NewDecimal(1, 0),
							Increment:    utils.NewDecimal(1, 1),
						},
					},
					Units: utils.NewDecimal(0, 0),
				},
			},
			Weights: utils.DynamicWeights{
				{
					Weight: 10,
				},
			},
		}, true)
	if err != nil {
		t.Fatal(err)
	}

	var rpEv utils.EventCharges
	ev := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
		APIOpts: map[string]any{},
	}
	err = accS.V1DebitAbstracts(context.Background(), ev, &rpEv)
	if err != nil {
		t.Error(err)

	}

	expRating := &utils.RateSInterval{
		Increments: []*utils.RateSIncrement{
			{
				RateIntervalIndex: 0,
				RateID:            "id_for_test",
				CompressFactor:    1,
			},
		},
		CompressFactor: 1,
	}
	for _, val := range rpEv.Rating {
		val.Increments[0].RateID = "id_for_test"
		if !reflect.DeepEqual(val, expRating) {
			t.Errorf("\nExpected <%+v>, \nReceived <%+v>", utils.ToJSON(expRating), utils.ToJSON(val))
		}
	}
	rpEv.Rating = map[string]*utils.RateSInterval{}
	expEvAcc := &utils.EventCharges{
		Abstracts:   utils.NewDecimal(0, 0),
		Accounting:  map[string]*utils.AccountCharge{},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating:      map[string]*utils.RateSInterval{},
		Rates:       map[string]*utils.IntervalRate{},
		Accounts: map[string]*utils.Account{
			"test_ID1": {
				Tenant: "cgrates.org",
				ID:     "test_ID1",
				Weights: utils.DynamicWeights{
					{
						FilterIDs: nil,
						Weight:    10,
					},
				},
				Balances: map[string]*utils.Balance{
					"VoiceBalance": {
						ID: "VoiceBalance",
						Weights: utils.DynamicWeights{
							{
								FilterIDs: nil,
								Weight:    12,
							},
						},
						Type: "*abstract",
						Opts: map[string]any{
							"Destination": 10,
						},
						CostIncrements: []*utils.CostIncrement{
							{
								RecurrentFee: utils.NewDecimal(1, 0),
								Increment:    utils.NewDecimal(1, 1),
							},
						},
						Units: utils.NewDecimal(0, 0),
					},
				},
				Opts: map[string]any{},
			},
		},
	}
	eql := rpEv.Equals(expEvAcc)
	if eql != true {
		t.Errorf("\nExpected <%+v>, \nReceived <%+v>", true, eql)
	}
}

func TestAccountsMaxAbstracts(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	cfg.AccountSCfg().Conns[utils.MetaRates] = []*config.DynamicConns{{ConnIDs: []string{"*internal"}}}
	connMgr := engine.NewConnManager(cfg)
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, connMgr, locker)
	cacheS := engine.NewCacheS(cfg, dm, connMgr, nil, locker)
	connMgr.SetCache(cacheS)
	dm.SetCache(cacheS)
	err := dm.SetAccount(context.Background(),
		&utils.Account{
			Tenant: "cgrates.org",
			ID:     "test_ID1",
			Opts:   map[string]any{},
			Balances: map[string]*utils.Balance{
				"VoiceBalance": {
					ID: "VoiceBalance",
					Weights: utils.DynamicWeights{
						{
							Weight: 12,
						},
					},
					Type: "*abstract",
					Opts: map[string]any{
						"Destination": 10,
					},
					CostIncrements: []*utils.CostIncrement{
						{
							RecurrentFee: utils.NewDecimal(1, 1),
							Increment:    utils.NewDecimal(1, 1),
						},
					},
					Units: utils.NewDecimal(0, 0),
				},
			},
			Weights: utils.DynamicWeights{
				{
					Weight: 10,
				},
			},
		}, true)
	if err != nil {
		t.Fatal(err)
	}
	cfg.AccountSCfg().Conns[utils.MetaRates] = []*config.DynamicConns{{ConnIDs: []string{"*internal"}}}
	accS := NewAccountS(cfg, &engine.FilterS{}, connMgr, dm)

	var rpEv utils.EventCharges
	ev := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
		APIOpts: map[string]any{},
	}
	err = accS.V1MaxAbstracts(context.Background(), ev, &rpEv)
	if err != nil {
		t.Errorf("\nExpected <%+v>, \nReceived <%+v>", nil, err)
	}

	expRating := &utils.RateSInterval{
		IntervalStart: nil,
		Increments: []*utils.RateSIncrement{
			{
				IncrementStart:    nil,
				RateIntervalIndex: 0,
				RateID:            "id_for_Test",
				CompressFactor:    1,
				Usage:             nil,
			},
		},
		CompressFactor: 1,
	}
	for _, val := range rpEv.Rating {
		val.Increments[0].RateID = "id_for_Test"
		if !reflect.DeepEqual(expRating, val) {
			t.Errorf("\nExpected <%+v>, \nReceived <%+v>", utils.ToJSON(expRating), utils.ToJSON(val))
		}
	}
	rpEv.Rating = map[string]*utils.RateSInterval{}
	expEvAcc := &utils.EventCharges{
		Abstracts:   utils.NewDecimal(0, 0),
		Accounting:  map[string]*utils.AccountCharge{},
		UnitFactors: map[string]*utils.UnitFactor{},
		Rating:      map[string]*utils.RateSInterval{},
		Rates:       map[string]*utils.IntervalRate{},
		Accounts: map[string]*utils.Account{
			"test_ID1": {
				Tenant: "cgrates.org",
				ID:     "test_ID1",
				Weights: utils.DynamicWeights{
					{
						FilterIDs: nil,
						Weight:    10,
					},
				},
				Balances: map[string]*utils.Balance{
					"VoiceBalance": {
						ID: "VoiceBalance",
						Weights: utils.DynamicWeights{
							{
								FilterIDs: nil,
								Weight:    12,
							},
						},
						Type: "*abstract",
						Opts: map[string]any{
							"Destination": 10,
						},
						CostIncrements: []*utils.CostIncrement{
							{
								RecurrentFee: utils.NewDecimal(1, 1),
								Increment:    utils.NewDecimal(1, 1),
							},
						},
						Units: utils.NewDecimal(0, 0),
					},
				},
				Opts: map[string]any{},
			},
		},
	}
	eql := rpEv.Equals(expEvAcc)
	if eql != true {
		t.Errorf("\nExpected <%+v>, \nReceived <%+v>", utils.ToJSON(expEvAcc), utils.ToJSON(rpEv))
	}
}

func TestAccountsAccountsForEvent(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cfg.GeneralCfg().DefaultCaching = utils.MetaNone
	connMgr := engine.NewConnManager(cfg)
	dataDB, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: dataDB}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, connMgr, locker)
	cacheS := engine.NewCacheS(cfg, dm, connMgr, nil, locker)
	connMgr.SetCache(cacheS)
	dm.SetCache(cacheS)
	err := dm.SetAccount(context.Background(),
		&utils.Account{
			Tenant: "cgrates.org",
			ID:     "test_ID1",
			Opts:   map[string]any{},
			Balances: map[string]*utils.Balance{
				"VoiceBalance": {
					ID: "VoiceBalance",
					Weights: utils.DynamicWeights{
						{
							Weight: 12,
						},
					},
					Type: "*abstract",
					Opts: map[string]any{
						"Destination": 10,
					},
					Units: utils.NewDecimal(0, 0),
				},
			},
			Weights: utils.DynamicWeights{
				{
					Weight: 10,
				},
			},
		}, true)
	if err != nil {
		t.Fatal(err)
	}
	accS := NewAccountS(cfg, &engine.FilterS{}, connMgr, dm)

	rpEv := make([]*utils.Account, 0)
	ev := &utils.CGREvent{
		ID:     "TestMatchingAccountsForEvent",
		Tenant: "cgrates.org",
		Event: map[string]any{
			utils.AccountField: "1001",
		},
	}
	err = accS.V1AccountsForEvent(context.Background(), ev, &rpEv)
	if err != nil {
		t.Errorf("\nExpected <%+v>, \nReceived <%+v>", nil, err)
	}
	expEvAcc := []*utils.Account{
		{

			Tenant: "cgrates.org",
			ID:     "test_ID1",
			Opts:   map[string]any{},
			Balances: map[string]*utils.Balance{
				"VoiceBalance": {
					ID: "VoiceBalance",
					Weights: utils.DynamicWeights{
						{
							FilterIDs: nil,
							Weight:    12,
						},
					},
					Type: "*abstract",
					Opts: map[string]any{
						"Destination": 10,
					},
					Units: utils.NewDecimal(0, 0),
				},
			},
			Weights: utils.DynamicWeights{
				{
					FilterIDs: nil,
					Weight:    10,
				},
			},
		},
	}
	if !reflect.DeepEqual(rpEv, expEvAcc) {
		t.Errorf("\nExpected <%+v>, \nReceived <%+v>", utils.ToJSON(expEvAcc), utils.ToJSON(rpEv))
	}
}

func TestV1GetAccount(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)

	arg := &utils.TenantIDWithAPIOpts{
		TenantID: &utils.TenantID{Tenant: "cgrates.org"},
	}
	var reply utils.Account

	expected := "MANDATORY_IE_MISSING: [ID]"
	err := accnts.V1GetAccount(context.Background(), arg, &reply)
	if err == nil || err.Error() != expected {
		t.Errorf("Expected %v, got %v", expected, err)
	}

	arg.TenantID.ID = "unknown_acc"
	err = accnts.V1GetAccount(context.Background(), arg, &reply)
	if err == nil || err.Error() != utils.ErrNotFound.Error() {
		t.Errorf("Expected ErrNotFound, got %v", err)
	}

	acc := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "acc1",
	}
	if err := dm.SetAccount(context.Background(), acc, false); err != nil {
		t.Fatalf("failed to create test account: %v", err)
	}

	arg.TenantID.ID = "acc1"
	err = accnts.V1GetAccount(context.Background(), arg, &reply)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if reply.ID != acc.ID || reply.Tenant != acc.Tenant {
		t.Errorf("expected %+v, got %+v", acc, reply)
	}
}

func TestV1RefundCharges(t *testing.T) {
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
	accnts := NewAccountS(cfg, &engine.FilterS{}, connMgr, dm)

	ctx := context.Background()
	var reply string

	acc1 := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "acc1",
		Balances: map[string]*utils.Balance{
			"balance1": {ID: "balance1", Units: utils.NewDecimal(100, 0)},
		},
	}
	acc2 := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "acc2",
		Balances: map[string]*utils.Balance{
			"balance2": {ID: "balance2", Units: utils.NewDecimal(50, 0)},
		},
	}

	if err := dm.SetAccount(ctx, acc1, false); err != nil {
		t.Fatalf("failed to create account1: %v", err)
	}
	if err := dm.SetAccount(ctx, acc2, false); err != nil {
		t.Fatalf("failed to create account2: %v", err)
	}

	eventCharges := &utils.EventCharges{
		Accounts: map[string]*utils.Account{
			acc1.ID: acc1,
			acc2.ID: acc2,
		},
		Charges: []*utils.ChargeEntry{
			{ChargingID: "charge1"},
		},
		Accounting: map[string]*utils.AccountCharge{
			"charge1": {
				AccountID: "acc1",
				BalanceID: "balance1",
				Units:     utils.NewDecimal(10, 0),
			},
		},
	}

	args := &utils.APIEventCharges{
		Tenant:       "cgrates.org",
		EventCharges: eventCharges,
	}

	if err := accnts.V1RefundCharges(ctx, args, &reply); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reply != utils.OK {
		t.Fatalf("expected reply OK, got %v", reply)
	}

	acc1After, _ := dm.GetAccount(ctx, acc1.Tenant, acc1.ID)
	expected := utils.NewDecimal(110, 0)
	if acc1After.Balances["balance1"].Units.Big.Cmp(expected.Big) != 0 {
		t.Errorf("expected balance1 %v, got %v", expected, acc1After.Balances["balance1"].Units)
	}

	acc2After, _ := dm.GetAccount(ctx, acc2.Tenant, acc2.ID)
	expected2 := utils.NewDecimal(50, 0)
	if acc2After.Balances["balance2"].Units.Big.Cmp(expected2.Big) != 0 {
		t.Errorf("expected balance2 %v, got %v", expected2, acc2After.Balances["balance2"].Units)
	}
}

func TestV1AccountsForEventThresholdError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	ctx := context.Background()

	acc := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "acc1",
		FilterIDs: []string{"*string:~*req.Account:1001"},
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
	if err := dm.SetAccount(ctx, acc, true); err != nil {
		t.Fatal(err)
	}

	args := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "event1",
		APIOpts: map[string]any{
			utils.MetaThresholds: true,
		},
		Event: map[string]any{
			utils.AccountField: "1001",
		},
	}

	var reply []*utils.Account
	err := accnts.V1AccountsForEvent(ctx, args, &reply)
	if err != utils.ErrPartiallyExecuted {
		t.Errorf("expected %v, recieved %v", utils.ErrPartiallyExecuted, err)
	}
}

func TestV1MaxAbstractsThresholdError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	ctx := context.Background()

	acc := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "acc1",
		FilterIDs: []string{"*string:~*req.Account:1001"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID:    "AbstractBalance1",
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(100, 0),
				CostIncrements: []*utils.CostIncrement{{
					Increment:    utils.NewDecimal(1, 0),
					FixedFee:     utils.NewDecimal(0, 0),
					RecurrentFee: utils.NewDecimal(1, 0),
				}},
			},
		},
	}
	if err := dm.SetAccount(ctx, acc, true); err != nil {
		t.Fatal(err)
	}

	args := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "event1",
		APIOpts: map[string]any{
			utils.MetaThresholds: true,
			utils.MetaUsage:      "0",
		},
		Event: map[string]any{
			utils.AccountField: "1001",
		},
	}

	var reply utils.EventCharges
	err := accnts.V1MaxAbstracts(ctx, args, &reply)
	if err != utils.ErrPartiallyExecuted {
		t.Errorf("expected %v, recieved %v", utils.ErrPartiallyExecuted, err)
	}
}

func TestV1DebitAbstractsThresholdError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	ctx := context.Background()

	acc := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "acc1",
		FilterIDs: []string{"*string:~*req.Account:1001"},
		Balances: map[string]*utils.Balance{
			"AbstractBalance1": {
				ID:    "AbstractBalance1",
				Type:  utils.MetaAbstract,
				Units: utils.NewDecimal(100, 0),
				CostIncrements: []*utils.CostIncrement{{
					Increment:    utils.NewDecimal(1, 0),
					FixedFee:     utils.NewDecimal(0, 0),
					RecurrentFee: utils.NewDecimal(1, 0),
				}},
			},
		},
	}
	if err := dm.SetAccount(ctx, acc, true); err != nil {
		t.Fatal(err)
	}

	args := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "event1",
		APIOpts: map[string]any{
			utils.MetaThresholds: true,
			utils.MetaUsage:      "0",
		},
		Event: map[string]any{
			utils.AccountField: "1001",
		},
	}

	var reply utils.EventCharges
	err := accnts.V1DebitAbstracts(ctx, args, &reply)
	if err != utils.ErrPartiallyExecuted {
		t.Errorf("expected %v, recieved %v", utils.ErrPartiallyExecuted, err)
	}
}

func TestV1MaxConcretesThresholdError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	ctx := context.Background()

	acc := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "acc1",
		FilterIDs: []string{"*string:~*req.Account:1001"},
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
	if err := dm.SetAccount(ctx, acc, true); err != nil {
		t.Fatal(err)
	}

	args := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "event1",
		APIOpts: map[string]any{
			utils.MetaThresholds: true,
			utils.MetaUsage:      "0",
		},
		Event: map[string]any{
			utils.AccountField: "1001",
		},
	}

	var reply utils.EventCharges
	err := accnts.V1MaxConcretes(ctx, args, &reply)
	if err != utils.ErrPartiallyExecuted {
		t.Errorf("expected %v, recieved %v", utils.ErrPartiallyExecuted, err)
	}
}

func TestV1DebitConcretesThresholdError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	ctx := context.Background()

	acc := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "acc1",
		FilterIDs: []string{"*string:~*req.Account:1001"},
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
	if err := dm.SetAccount(ctx, acc, true); err != nil {
		t.Fatal(err)
	}

	args := &utils.CGREvent{
		Tenant: "cgrates.org",
		ID:     "event1",
		APIOpts: map[string]any{
			utils.MetaThresholds: true,
			utils.MetaUsage:      "0",
		},
		Event: map[string]any{
			utils.AccountField: "1001",
		},
	}

	var reply utils.EventCharges
	err := accnts.V1DebitConcretes(ctx, args, &reply)
	if err != utils.ErrPartiallyExecuted {
		t.Errorf("expected %v, recieved %v", utils.ErrPartiallyExecuted, err)
	}
}

func TestAccountSV1RefundChargesThresholdError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	ctx := context.Background()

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
	if err := dm.SetAccount(ctx, account1, true); err != nil {
		t.Fatal(err)
	}

	var reply string
	args := &utils.APIEventCharges{
		Tenant: "cgrates.org",
		APIOpts: map[string]any{
			utils.MetaThresholds: true,
			utils.AccountField:   "1001",
		},
		EventCharges: &utils.EventCharges{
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
		},
	}

	err := accnts.V1RefundCharges(ctx, args, &reply)
	if err != utils.ErrPartiallyExecuted {
		t.Errorf("expected %v, recieved %v", utils.ErrPartiallyExecuted, err)
	}
}

func TestAccountSV1ActionSetBalanceThresholdError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	ctx := context.Background()

	acc := &utils.Account{
		Tenant:    "cgrates.org",
		ID:        "acc1",
		FilterIDs: []string{"*string:~*req.Account:1001"},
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
	if err := dm.SetAccount(ctx, acc, false); err != nil {
		t.Fatal(err)
	}

	args := &utils.ArgsActSetBalance{
		Tenant:    "cgrates.org",
		AccountID: "acc1",
		APIOpts: map[string]any{
			utils.AccountField:   "1001",
			utils.MetaThresholds: true,
		},
		Diktats: []*utils.BalDiktat{
			{
				Path:  "*balance.AbstractBalance1.Units",
				Value: "10",
			},
		},
	}

	var reply utils.AccountSummary
	err := accnts.V1ActionSetBalance(ctx, args, &reply)
	if err != utils.ErrPartiallyExecuted {
		t.Errorf("expected %v, recieved %v", utils.ErrPartiallyExecuted, err)
	}
}

func TestAccountSV1ActionRemoveBalanceThresholdError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	ctx := context.Background()

	acc := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "acc1",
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
	if err := dm.SetAccount(ctx, acc, false); err != nil {
		t.Fatal(err)
	}

	args := &utils.ArgsActRemoveBalances{
		Tenant:     "cgrates.org",
		AccountID:  "acc1",
		BalanceIDs: []string{"AbstractBalance1"},
		APIOpts: map[string]any{
			utils.MetaThresholds: true,
		},
	}

	var reply string
	err := accnts.V1ActionRemoveBalance(ctx, args, &reply)
	if err != utils.ErrPartiallyExecuted {
		t.Errorf("expected %v, recieved %v", utils.ErrPartiallyExecuted, err)
	}
}

func TestV1GetAccountThresholdError(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	fltr := engine.NewFilterS(cfg, nil, dm)
	accnts := NewAccountS(cfg, fltr, nil, dm)
	ctx := context.Background()

	acc := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "tnID",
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
	if err := dm.SetAccount(ctx, acc, false); err != nil {
		t.Fatal(err)
	}

	arg := &utils.TenantIDWithAPIOpts{
		TenantID: &utils.TenantID{
			Tenant: "cgrates.org",
			ID:     "tnID",
		},
		APIOpts: map[string]any{
			utils.MetaThresholds: true,
		},
	}

	var reply utils.Account
	err := accnts.V1GetAccount(ctx, arg, &reply)
	if err != utils.ErrPartiallyExecuted {
		t.Errorf("expected %v, recieved %v", utils.ErrPartiallyExecuted, err)
	}
}

func TestV1GetAccountDefaultTenant(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, dm), nil, dm)

	acc := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "acc1",
		Balances: map[string]*utils.Balance{
			"concreteBalance": {
				ID:   "concreteBalance",
				Type: utils.MetaConcrete,
				Weights: utils.DynamicWeights{
					{
						Weight: 10,
					},
				},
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
	if err := dm.SetAccount(context.Background(), acc, false); err != nil {
		t.Fatal(err)
	}

	arg := &utils.TenantIDWithAPIOpts{
		TenantID: &utils.TenantID{
			ID: "acc1",
		},
		APIOpts: map[string]any{},
	}
	var reply utils.Account
	if err := accnts.V1GetAccount(context.Background(), arg, &reply); err != nil {
		t.Fatal(err)
	}

	if reply.Tenant != "cgrates.org" {
		t.Errorf("Expected %v \nreceived %v", "cgrates.org", reply.Tenant)
	}
	if reply.ID != "acc1" {
		t.Errorf("Expected %v \nreceived %v", "acc1", reply.ID)
	}
	if reply.Balances["concreteBalance"].Units.Compare(utils.NewDecimal(10, 0)) != 0 {
		t.Errorf("Expected %v \nreceived %v", utils.NewDecimal(10, 0), reply.Balances["concreteBalance"].Units)
	}
}

func TestV1ActionSetBalanceAddAndReset(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, dm), nil, dm)

	args := &utils.ArgsActSetBalance{
		Tenant:    "cgrates.org",
		AccountID: "acc1",
		Diktats: []*utils.BalDiktat{
			{
				Path:  "*balance.ConcreteBalance.Units",
				Value: "10",
			},
		},
	}

	for _, tc := range []struct {
		name     string
		value    string
		reset    bool
		before   int64
		expected *utils.Decimal
	}{
		{
			name:     "first add creates the balance",
			value:    "10",
			reset:    false,
			expected: utils.NewDecimal(10, 0),
		},
		{
			name:     "second add sums the units",
			value:    "5",
			reset:    false,
			before:   10,
			expected: utils.NewDecimal(15, 0),
		},
		{
			name:     "reset true",
			value:    "3",
			reset:    true,
			before:   15,
			expected: utils.NewDecimal(3, 0),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args.Diktats[0].Value = tc.value
			args.Reset = tc.reset

			var reply utils.AccountSummary
			if err := accnts.V1ActionSetBalance(context.Background(), args, &reply); err != nil {
				t.Fatal(err)
			}
			want := &utils.BalanceSummary{
				ID:      "ConcreteBalance",
				Type:    utils.MetaConcrete,
				Initial: utils.NewDecimal(tc.before, 0),
				Units:   tc.expected,
			}
			if got := reply.BalanceSummaries["ConcreteBalance"]; !reflect.DeepEqual(got, want) {
				t.Errorf("balance summary: got %+v, want %+v", got, want)
			}

			rcv, err := dm.GetAccount(context.Background(), "cgrates.org", "acc1")
			if err != nil {
				t.Fatal(err)
			}
			if rcv.Balances["ConcreteBalance"].Units.Compare(tc.expected) != 0 {
				t.Errorf("Expected %v \nreceived %v", tc.expected, rcv.Balances["ConcreteBalance"].Units)
			}
		})
	}
}

func TestV1ActionRemoveBalanceNotFoundAccount(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, dbErr := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if dbErr != nil {
		t.Fatal(dbErr)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, dm), nil, dm)

	args := &utils.ArgsActRemoveBalances{
		Tenant:     "cgrates.org",
		AccountID:  "rmvAccID",
		BalanceIDs: []string{"ConcreteBalance"},
	}
	var reply string
	if err := accnts.V1ActionRemoveBalance(context.Background(), args, &reply); err == nil || err != utils.ErrNotFound {
		t.Errorf("Expected %v \nreceived %v", utils.ErrNotFound, err)
	}
}

func TestV1ActionRemoveBalanceNonExistingBalance(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, dbErr := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	if dbErr != nil {
		t.Fatal(dbErr)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, dm), nil, dm)

	acc := &utils.Account{
		Tenant: "cgrates.org",
		ID:     "accID",
		Balances: map[string]*utils.Balance{
			"ConcreteBalance": {
				ID:    "ConcreteBalance",
				Type:  utils.MetaConcrete,
				Units: utils.NewDecimal(10, 0),
			},
		},
	}
	if err := dm.SetAccount(context.Background(), acc, false); err != nil {
		t.Fatal(err)
	}

	args := &utils.ArgsActRemoveBalances{
		Tenant:     "cgrates.org",
		AccountID:  "accID",
		BalanceIDs: []string{"AbstractBalance"},
	}
	var reply string
	if err := accnts.V1ActionRemoveBalance(context.Background(), args, &reply); err != nil {
		t.Fatal(err)
	}
	if reply != utils.OK {
		t.Errorf("Expected %v \nreceived %v", utils.OK, reply)
	}

	rcv, err := dm.GetAccount(context.Background(), "cgrates.org", "accID")
	if err != nil {
		t.Fatal(err)
	}
	if len(rcv.Balances) != 1 {
		t.Errorf("Expected %v \nreceived %v", 1, len(rcv.Balances))
	}
	if _, has := rcv.Balances["ConcreteBalance"]; !has {
		t.Errorf("Expected ConcreteBalance, \nreceived %v", utils.ToJSON(rcv.Balances))
	}
}

func TestV1ActionSetBalanceMultipleDiktats(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	dm.SetCache(cacheS)
	accnts := NewAccountS(cfg, engine.NewFilterS(cfg, nil, dm), nil, dm)

	args := &utils.ArgsActSetBalance{
		Tenant:    "cgrates.org",
		AccountID: "ACC1",
		Diktats: []*utils.BalDiktat{
			{
				Path:  "*account.Weights",
				Value: ";10",
			},
			{
				Path:  "*account.ThresholdIDs",
				Value: "TH1",
			},
			{
				Path:  "*balance.ConcreteBalance.Type",
				Value: utils.MetaConcrete,
			},
			{
				Path:  "*balance.ConcreteBalance.Units",
				Value: "30",
			},
			{
				Path:  "*balance.ConcreteBalance.Units",
				Value: "-5",
			},
			{
				Path:  "*balance.ConcreteBalance.Weights",
				Value: ";20",
			},
		},
	}

	var reply utils.AccountSummary
	if err := accnts.V1ActionSetBalance(context.Background(), args, &reply); err != nil {
		t.Fatal(err)
	}
	balance := reply.BalanceSummaries["ConcreteBalance"]
	if balance == nil || balance.Initial.Compare(utils.NewDecimal(0, 0)) != 0 ||
		balance.Units.Compare(utils.NewDecimal(25, 0)) != 0 {
		t.Errorf("expected 0 to 25 units, got %+v", balance)
	}

	rcv, err := dm.GetAccount(context.Background(), "cgrates.org", "ACC1")
	if err != nil {
		t.Error(err)
	}
	expWeights := utils.DynamicWeights{
		{
			Weight: 10,
		},
	}
	if !reflect.DeepEqual(rcv.Weights, expWeights) {
		t.Errorf("Expected %v \nreceived %v", utils.ToJSON(expWeights), utils.ToJSON(rcv.Weights))
	}
	if !reflect.DeepEqual(rcv.ThresholdIDs, []string{"TH1"}) {
		t.Errorf("Expected %v \nreceived %v", []string{"TH1"}, rcv.ThresholdIDs)
	}

	bal, has := rcv.Balances["ConcreteBalance"]
	if !has {
		t.Errorf("Expected ConcreteBalance, \nreceived %v", utils.ToJSON(rcv.Balances))
	}
	if bal.Type != utils.MetaConcrete {
		t.Errorf("Expected %v \nreceived %v", utils.MetaConcrete, bal.Type)
	}
	if bal.Units.Compare(utils.NewDecimal(25, 0)) != 0 {
		t.Errorf("Expected %v \nreceived %v", utils.NewDecimal(25, 0), bal.Units)
	}
	expBalWeights := utils.DynamicWeights{
		{
			Weight: 20,
		},
	}
	if !reflect.DeepEqual(bal.Weights, expBalWeights) {
		t.Errorf("Expected %v \nreceived %v", utils.ToJSON(expBalWeights), utils.ToJSON(bal.Weights))
	}
}
