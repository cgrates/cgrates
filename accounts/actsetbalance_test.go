// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
	"github.com/ericlagergren/decimal"
)

func TestActSetAccountBalance(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)

	acntID := "TestActSetAccount"
	diktats := []*utils.BalDiktat{
		{
			Path:  "*balance.Concrete1",
			Value: ";10",
		},
	}

	expected := utils.ErrNoDatabaseConn.Error()
	if _, _, err := actSetAccount(context.Background(), nil, "cgrates.org",
		acntID, diktats, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	dm.SetCache(cacheS)

	expected = "WRONG_PATH"
	if _, _, err := actSetAccount(context.Background(), dm, "cgrates.org",
		acntID, diktats, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	diktats[0].Path = "*balance.Concrete1.NOT_A_FIELD"

	if _, _, err := actSetAccount(context.Background(), dm, "cgrates.org",
		acntID, diktats, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	diktats[0].Path = "*balance.Concrete1.Weights"

	expectedAcc := &utils.Account{
		Tenant: "cgrates.org",
		ID:     acntID,
		Balances: map[string]*utils.Balance{
			"Concrete1": {
				ID:    "Concrete1",
				Type:  utils.MetaConcrete,
				Units: &utils.Decimal{Big: decimal.New(0, 0)},
				Weights: []*utils.DynamicWeight{
					{
						Weight: 10,
					},
				},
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
	if _, _, err := actSetAccount(context.Background(), dm, "cgrates.org",
		acntID, diktats, false); err != nil {
		t.Error(err)
	} else if rcv, err := dm.GetAccount(context.Background(), "cgrates.org", acntID); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(rcv, expectedAcc) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(expectedAcc), utils.ToJSON(rcv))
	}
}

func TestActSetAccount(t *testing.T) {
	cfg := config.NewDefaultCGRConfig()
	locker := engine.NewLocker(cfg)
	cacheS := engine.NewCacheS(cfg, nil, nil, nil, locker)
	data, _ := engine.NewInternalDB(nil, cfg.DbCfg().Items)
	dbCM := engine.NewDBConnManager(map[string]engine.DataDB{utils.MetaDefault: data}, cfg.DbCfg())
	dm := engine.NewDataManager(dbCM, cfg, nil, locker)
	dm.SetCache(cacheS)

	acntID := "TestActSetAccount"
	diktats := []*utils.BalDiktat{
		{
			Path:  "*accountFilterIDs",
			Value: "10",
		},
	}

	expected := "WRONG_PATH"
	if _, _, err := actSetAccount(context.Background(), dm, "cgrates.org",
		acntID, diktats, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	diktats[0].Path = "*account"

	if _, _, err := actSetAccount(context.Background(), dm, "cgrates.org",
		acntID, diktats, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	diktats[0].Path = "*account.Weights"

	expected = "invalid DynamicWeight format for string <10>"
	if _, _, err := actSetAccount(context.Background(), dm, "cgrates.org",
		acntID, diktats, false); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	diktats[0].Value = ";10"

	expectedAcc := &utils.Account{
		Tenant: "cgrates.org",
		ID:     acntID,
		Weights: []*utils.DynamicWeight{
			{
				Weight: 10,
			},
		},
	}
	if _, _, err := actSetAccount(context.Background(), dm, "cgrates.org", acntID, diktats, false); err != nil {
		t.Error(err)
	} else if rcv, err := dm.GetAccount(context.Background(), "cgrates.org", acntID); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(rcv, expectedAcc) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(expectedAcc), utils.ToJSON(rcv))
	}
}

func TestActSetAccountFields(t *testing.T) {
	accPrf := &utils.Account{}

	expectedAccprf := &utils.Account{
		FilterIDs: []string{"*string:~*req.ToR:*sms"},
		Weights: []*utils.DynamicWeight{
			{
				Weight: 10,
			},
		},
		Opts: map[string]any{
			utils.AccountField: "1004",
		},
		ThresholdIDs: []string{"TH_ID1"},
	}
	if err := actSetAccountFields(accPrf, []string{utils.FilterIDs}, "*string:~*req.ToR:*sms"); err != nil {
		t.Error(err)
	} else if err := actSetAccountFields(accPrf, []string{utils.Weights}, ";10"); err != nil {
		t.Error(err)
	} else if err := actSetAccountFields(accPrf, []string{utils.Opts, utils.AccountField}, "1004"); err != nil {
		t.Error(err)
	} else if err := actSetAccountFields(accPrf, []string{utils.ThresholdIDs}, "TH_ID1"); err != nil {
		t.Error(err)
	} else {
		sort.Strings(expectedAccprf.FilterIDs)
		sort.Strings(accPrf.FilterIDs)
		if !reflect.DeepEqual(expectedAccprf, accPrf) {
			t.Errorf("Expected %+v, received %+v", utils.ToJSON(expectedAccprf), utils.ToJSON(accPrf))
		}
	}

	expected := "WRONG_PATH"
	if err := actSetAccountFields(accPrf, []string{"not_an_account_field"}, utils.EmptyString); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
}

func TestActSetBalanceFields(t *testing.T) {
	bal := &utils.Balance{}

	expectedBal := &utils.Balance{
		ID:        "TestActSetBalanceFields",
		FilterIDs: []string{"*string:~*req.ToR:*sms"},
		Weights: []*utils.DynamicWeight{
			{
				Weight: 10,
			},
		},
		Type:  utils.MetaAbstract,
		Units: &utils.Decimal{Big: decimal.New(20, 0)},
		UnitFactors: []*utils.UnitFactor{
			{
				FilterIDs: []string{"fltr1"},
				Factor:    &utils.Decimal{Big: decimal.New(100, 0)},
			},
		},
		Opts: map[string]any{
			utils.AccountField: "1004",
		},
		CostIncrements: []*utils.CostIncrement{
			{
				FilterIDs:    []string{"fltr1"},
				Increment:    &utils.Decimal{Big: decimal.New(1, 0)},
				FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
				RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
			},
		},
		AttributeIDs:   []string{"ATTR_ID"},
		RateProfileIDs: []string{"RATE_ID"},
	}
	if err := actSetBalance(bal, []string{utils.ID}, "TestActSetBalanceFields", true); err != nil {
		t.Error(err)
	} else if err := actSetBalance(bal, []string{utils.FilterIDs}, "*string:~*req.ToR:*sms", true); err != nil {
		t.Error(err)
	} else if err := actSetBalance(bal, []string{utils.Weights}, ";10", true); err != nil {
		t.Error(err)
	} else if err := actSetBalance(bal, []string{utils.Type}, utils.MetaAbstract, true); err != nil {
		t.Error(err)
	} else if err := actSetBalance(bal, []string{utils.Units}, "20", true); err != nil {
		t.Error(err)
	} else if err := actSetBalance(bal, []string{utils.UnitFactors}, "fltr1;100", true); err != nil {
		t.Error(err)
	} else if err := actSetBalance(bal, []string{utils.Opts, utils.AccountField}, "1004", true); err != nil {
		t.Error(err)
	} else if err := actSetBalance(bal, []string{utils.CostIncrements}, "fltr1;0;1;;1", true); err != nil {
		t.Error(err)
	} else if err := actSetBalance(bal, []string{utils.AttributeIDs}, "ATTR_ID", true); err != nil {
		t.Error(err)
	} else if err := actSetBalance(bal, []string{utils.RateProfileIDs}, "RATE_ID", true); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(bal, expectedBal) {
		t.Errorf("Expected %+v \n, received %+v", utils.ToJSON(expectedBal), utils.ToJSON(bal))
	}

	expected := "WRONG_PATH"
	if err := actSetBalance(bal, []string{}, utils.EmptyString, true); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	} else if err := actSetBalance(bal, []string{"not_a_balance_field"}, utils.EmptyString, true); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	} else if err := actSetBalance(bal, []string{"UnitFactors[0].Factor"}, "200", true); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	} else if err := actSetBalance(bal, []string{"CostIncrements[0].Increment"}, "2", true); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	expected = "can't convert <not_converting_decimal> to decimal"
	if err := actSetBalance(bal, []string{utils.Units}, "not_converting_decimal", true); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
}

func TestActNewUnitFactorsFromString(t *testing.T) {
	value := "OneValue"
	expected := "invalid key: <OneValue> for BalanceUnitFactors"
	if _, err := actNewUnitFactorsFromString(value); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	expected = "can't convert <not_decimal> to decimal"
	value = ";not_decimal"
	if _, err := actNewUnitFactorsFromString(value); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
}

func TestActNewCostIncrementsFromString(t *testing.T) {
	value := "OneValue"
	expected := "invalid key: <OneValue> for BalanceCostIncrements"
	if _, err := actNewCostIncrementsFromString(value); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	value = ";;;;invalid_decimal"
	expected = "can't convert <invalid_decimal> to decimal"
	if _, err := actNewCostIncrementsFromString(value); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	value = ";invalid_decimal;;;"
	if _, err := actNewCostIncrementsFromString(value); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	value = ";;invalid_decimal;;"
	if _, err := actNewCostIncrementsFromString(value); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	value = ";;;invalid_decimal;"
	if _, err := actNewCostIncrementsFromString(value); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
	if _, err := actNewCostIncrementsFromString(";1048576;;15"); err == nil {
		t.Error("accepted four-field CostIncrements")
	}

	value = ";;15;1073741824;1048576;fltr1;0;1;;1"
	expectedCosts := []*utils.CostIncrement{
		{RecurrentFee: utils.NewDecimal(15, 0), Unit: utils.NewDecimal(1073741824, 0), Increment: utils.NewDecimal(1048576, 0)},
		{FilterIDs: []string{"fltr1"}, FixedFee: utils.NewDecimal(0, 0), RecurrentFee: utils.NewDecimal(1, 0), Increment: utils.NewDecimal(1, 0)},
	}
	if costs, err := actNewCostIncrementsFromString(value); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(expectedCosts, costs) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(expectedCosts), utils.ToJSON(costs))
	}
}

func TestActSetUnitFactor(t *testing.T) {
	unitFctr := []*utils.UnitFactor{
		{
			Factor: &utils.Decimal{Big: decimal.New(100, 0)},
		},
	}
	path := []string{"UnitFactors[0]", utils.Factor}
	value := "200"

	expected := []*utils.UnitFactor{
		{
			Factor: &utils.Decimal{Big: decimal.New(200, 0)},
		},
	}
	if rcv, err := actSetUnitFactor(unitFctr, path, value); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(expected, rcv) {
		t.Errorf("Expected %+v, received %+v", expected, rcv)
	}

	//change the filters
	unitFctr = []*utils.UnitFactor{
		{
			FilterIDs: []string{"fltr1"},
		},
	}
	path = []string{"UnitFactors[1]", utils.FilterIDs}
	value = "fltr2"
	expected = []*utils.UnitFactor{
		{
			FilterIDs: []string{"fltr1"},
		},
		{
			FilterIDs: []string{"fltr2"},
		},
	}
	if rcv, err := actSetUnitFactor(unitFctr, path, value); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(expected, rcv) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(expected), utils.ToJSON(rcv))
	}
}

func TestActSetUnitFactorErrors(t *testing.T) {
	unitFctr := []*utils.UnitFactor{
		{
			FilterIDs: []string{"fltr1"},
		},
	}
	path := []string{"UnitFactors[a]", utils.FilterIDs}
	value := "fltr2"
	expected := "strconv.Atoi: parsing \"a\": invalid syntax"
	if _, err := actSetUnitFactor(unitFctr, path, value); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	path = []string{"UnitFactors[7]", utils.FilterIDs}
	expected = "WRONG_PATH"
	if _, err := actSetUnitFactor(unitFctr, path, value); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	path = []string{"UnitFactors[0]", "not_a_field"}
	expected = "WRONG_PATH"
	if _, err := actSetUnitFactor(unitFctr, path, value); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
}

func TestActSetCostIncrement(t *testing.T) {
	costIncr := []*utils.CostIncrement{
		{
			FilterIDs:    []string{"fltr1"},
			Increment:    &utils.Decimal{Big: decimal.New(1, 0)},
			FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
			RecurrentFee: &utils.Decimal{Big: decimal.New(1, 0)},
		},
	}

	expected := []*utils.CostIncrement{
		{
			FilterIDs:    []string{"fltr1"},
			Increment:    &utils.Decimal{Big: decimal.New(1, 0)},
			FixedFee:     &utils.Decimal{Big: decimal.New(0, 0)},
			RecurrentFee: &utils.Decimal{Big: decimal.New(2, 0)},
		},
	}
	if rcv, err := actSetCostIncrement(costIncr, []string{"CostIncrements[0]", utils.RecurrentFee}, "2"); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(expected, rcv) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(expected), utils.ToJSON(rcv))
	}

	expected[0].FilterIDs = []string{"fltr2"}
	if rcv, err := actSetCostIncrement(costIncr, []string{"CostIncrements[0]", utils.FilterIDs}, "fltr2"); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(expected, rcv) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(expected), utils.ToJSON(rcv))
	}

	expected[0].FixedFee = &utils.Decimal{Big: decimal.New(1, 0)}
	if rcv, err := actSetCostIncrement(costIncr, []string{"CostIncrements[0]", utils.FixedFee}, "1"); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(expected, rcv) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(expected), utils.ToJSON(rcv))
	}

	expected[0].Increment = &utils.Decimal{Big: decimal.New(2, 0)}
	if rcv, err := actSetCostIncrement(costIncr, []string{"CostIncrements[0]", utils.Increment}, "2"); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(expected, rcv) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(expected), utils.ToJSON(rcv))
	}

	expected[0].Unit = utils.NewDecimal(60, 0)
	if rcv, err := actSetCostIncrement(costIncr, []string{"CostIncrements[0]", utils.Unit}, "60"); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(expected, rcv) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(expected), utils.ToJSON(rcv))
	}

	expected = []*utils.CostIncrement{
		{
			FilterIDs:    []string{"fltr2"},
			Increment:    &utils.Decimal{Big: decimal.New(2, 0)},
			FixedFee:     &utils.Decimal{Big: decimal.New(1, 0)},
			RecurrentFee: &utils.Decimal{Big: decimal.New(2, 0)},
			Unit:         utils.NewDecimal(60, 0),
		},
		{
			Increment: &utils.Decimal{Big: decimal.New(2, 0)},
		},
	}
	if rcv, err := actSetCostIncrement(costIncr, []string{"CostIncrements[1]", utils.Increment}, "2"); err != nil {
		t.Error(err)
	} else if !reflect.DeepEqual(expected, rcv) {
		t.Errorf("Expected %+v, received %+v", utils.ToJSON(expected), utils.ToJSON(rcv))
	}
}

func TestActSetCostIncrementErrors(t *testing.T) {
	costIncr := make([]*utils.CostIncrement, 0)
	expected := "strconv.Atoi: parsing \"a\": invalid syntax"
	if _, err := actSetCostIncrement(costIncr, []string{"CostIncrements[a]", utils.Increment}, "2"); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	expected = "WRONG_PATH"
	if _, err := actSetCostIncrement(costIncr, []string{"CostIncrements[8]", utils.Increment}, "2"); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}

	if _, err := actSetCostIncrement(costIncr, []string{"CostIncrements[0]", "not_a_field"}, "2"); err == nil || err.Error() != expected {
		t.Errorf("Expected %+v, received %+v", expected, err)
	}
}

func TestActSetBalanceUnits(t *testing.T) {
	for _, tc := range []struct {
		name     string
		units    *utils.Decimal
		value    string
		reset    bool
		expected *utils.Decimal
	}{
		{
			name:     "add to existing units",
			units:    utils.NewDecimal(10, 0),
			value:    "5",
			reset:    false,
			expected: utils.NewDecimal(15, 0),
		},
		{
			name:     "decimal value",
			units:    utils.NewDecimal(10, 0),
			value:    "0.5",
			reset:    false,
			expected: utils.NewDecimal(105, 1),
		},
		{
			name:     "negative value",
			units:    utils.NewDecimal(10, 0),
			value:    "-3",
			reset:    false,
			expected: utils.NewDecimal(7, 0),
		},
		{
			name:     "add without existing units",
			units:    nil,
			value:    "7",
			reset:    false,
			expected: utils.NewDecimal(7, 0),
		},
		{
			name:     "set overwrites existing units",
			units:    utils.NewDecimal(10, 0),
			value:    "5",
			reset:    true,
			expected: utils.NewDecimal(5, 0),
		},
		{
			name:     "set without existing units",
			units:    nil,
			value:    "7",
			reset:    true,
			expected: utils.NewDecimal(7, 0),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bal := &utils.Balance{
				Units: tc.units,
			}

			if err := actSetBalance(bal, []string{utils.Units}, tc.value, tc.reset); err != nil {
				t.Error(err)
			}
			if bal.Units.Compare(tc.expected) != 0 {
				t.Errorf("Expected %v \n received %v", tc.expected, bal.Units)
			}
		})
	}
}

func TestActSetBalanceEmptyValues(t *testing.T) {
	bal := &utils.Balance{
		ID:        "blID",
		FilterIDs: []string{"*string:~*req.ToR:*sms"},
		Weights: []*utils.DynamicWeight{
			{
				Weight: 10,
			},
		},
		Type:  utils.MetaAbstract,
		Units: utils.NewDecimal(0, 0),
		UnitFactors: []*utils.UnitFactor{
			{
				FilterIDs: []string{"fltr1"},
				Factor:    utils.NewDecimal(100, 0),
			},
		},
		Opts: map[string]any{
			utils.AccountField: "1004",
		},
		CostIncrements: []*utils.CostIncrement{
			{
				FilterIDs:    []string{"fltr1"},
				Increment:    utils.NewDecimal(1, 0),
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(1, 0),
			},
		},
		AttributeIDs:   []string{"ATTR_ID"},
		RateProfileIDs: []string{"RATE_ID"},
	}

	expBal := &utils.Balance{
		ID:        "",
		FilterIDs: []string{"*string:~*req.ToR:*sms"},
		Weights: []*utils.DynamicWeight{
			{
				Weight: 10,
			},
		},
		Type:  "",
		Units: utils.NewDecimal(0, 0),
		UnitFactors: []*utils.UnitFactor{
			{
				FilterIDs: []string{"fltr1"},
				Factor:    utils.NewDecimal(100, 0),
			},
		},
		Opts: map[string]any{
			utils.AccountField: "",
		},
		CostIncrements: []*utils.CostIncrement{
			{
				FilterIDs:    []string{"fltr1"},
				Increment:    utils.NewDecimal(1, 0),
				FixedFee:     utils.NewDecimal(0, 0),
				RecurrentFee: utils.NewDecimal(1, 0),
			},
		},
		AttributeIDs:   []string{"ATTR_ID"},
		RateProfileIDs: []string{"RATE_ID"},
	}

	if err := actSetBalance(bal, []string{utils.ID}, utils.EmptyString, false); err != nil {
		t.Error(err)
	}
	if err := actSetBalance(bal, []string{utils.FilterIDs}, utils.EmptyString, false); err != nil {
		t.Error(err)
	}
	if err := actSetBalance(bal, []string{utils.Weights}, utils.EmptyString, false); err != nil {
		t.Error(err)
	}
	if err := actSetBalance(bal, []string{utils.Type}, utils.EmptyString, false); err != nil {
		t.Error(err)
	}
	if err := actSetBalance(bal, []string{utils.Units}, utils.EmptyString, false); err != nil {
		t.Error(err)
	}
	if err := actSetBalance(bal, []string{utils.UnitFactors}, utils.EmptyString, false); err != nil {
		t.Error(err)
	}
	if err := actSetBalance(bal, []string{utils.Opts, utils.AccountField}, utils.EmptyString, false); err != nil {
		t.Error(err)
	}
	if err := actSetBalance(bal, []string{utils.CostIncrements}, utils.EmptyString, false); err != nil {
		t.Error(err)
	}
	if err := actSetBalance(bal, []string{utils.AttributeIDs}, utils.EmptyString, false); err != nil {
		t.Error(err)
	}
	if err := actSetBalance(bal, []string{utils.RateProfileIDs}, utils.EmptyString, false); err != nil {
		t.Error(err)
	}
	if !reflect.DeepEqual(bal, expBal) {
		t.Errorf("Expected %v \n received %v", expBal, bal)
	}
}
