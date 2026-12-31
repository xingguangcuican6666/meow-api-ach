package controller

import (
	"maps"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatWaffoPancakeAmount_UsesDisplayPriceString(t *testing.T) {
	testCases := []struct {
		name     string
		amount   float64
		expected string
	}{
		{name: "whole amount", amount: 29, expected: "29.00"},
		{name: "decimal amount", amount: 29.9, expected: "29.90"},
		{name: "round half up to cents", amount: 29.999, expected: "30.00"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, formatWaffoPancakeAmount(tc.amount))
		})
	}
}

func TestGetWaffoPancakePayMoney(t *testing.T) {
	originalUnitPrice := setting.WaffoPancakeUnitPrice
	originalQuotaDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	originalDiscounts := make(map[int]float64, len(operation_setting.GetPaymentSetting().AmountDiscount))
	maps.Copy(originalDiscounts, operation_setting.GetPaymentSetting().AmountDiscount)
	originalTopupGroupRatio := common.TopupGroupRatio2JSONString()

	t.Cleanup(func() {
		setting.WaffoPancakeUnitPrice = originalUnitPrice
		operation_setting.GetGeneralSetting().QuotaDisplayType = originalQuotaDisplayType
		operation_setting.GetPaymentSetting().AmountDiscount = originalDiscounts
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(originalTopupGroupRatio))
	})

	setting.WaffoPancakeUnitPrice = 2.5
	operation_setting.GetPaymentSetting().AmountDiscount = map[int]float64{
		10:                           0.8,
		int(common.QuotaPerUnit * 3): 0.5,
		20:                           0,
	}
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"default":1,"vip":1.2}`))

	testCases := []struct {
		name             string
		amount           int64
		group            string
		quotaDisplayType string
		expected         float64
	}{
		{
			name:             "currency display applies unit price group ratio and discount",
			amount:           10,
			group:            "vip",
			quotaDisplayType: operation_setting.QuotaDisplayTypeUSD,
			expected:         24,
		},
		{
			name:             "tokens display converts quota to display units before pricing",
			amount:           int64(common.QuotaPerUnit * 3),
			group:            "vip",
			quotaDisplayType: operation_setting.QuotaDisplayTypeTokens,
			expected:         4.5,
		},
		{
			name:             "non-positive discount falls back to no discount",
			amount:           20,
			group:            "default",
			quotaDisplayType: operation_setting.QuotaDisplayTypeUSD,
			expected:         50,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			operation_setting.GetGeneralSetting().QuotaDisplayType = tc.quotaDisplayType
			actual := getWaffoPancakePayMoney(tc.amount, tc.group)
			require.InDelta(t, tc.expected, actual, 0.000001)
		})
	}
}

func TestPancakeGroupBonusTiers(t *testing.T) {
	oldOptions, oldUnit, oldRatios := common.OptionMap, common.QuotaPerUnit, common.TopupGroupRatio2JSONString()
	t.Cleanup(func() {
		common.OptionMap, common.QuotaPerUnit = oldOptions, oldUnit
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(oldRatios))
	})
	common.QuotaPerUnit = 100
	common.OptionMap = map[string]string{"WaffoPancakeBonusTiers": `{"CNY":{"5":50,"10":100},"USD":{"2":100}}`}
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"vip":1.5,"default":1,"lower":0.8}`))
	for _, tc := range []struct {
		group, currency, amount, rate string
		total, bonus                  int
	}{
		{"vip", "CNY", "4.99", "1", 499, 0},
		{"vip", "CNY", "5", "1", 625, 125},
		{"vip", "CNY", "10", "1", 1500, 500},
		{"vip", "USD", "1", "6.66", 666, 0},
		{"vip", "USD", "2", "6.66", 1998, 666},
		{"vip", "EUR", "1", "7", 1050, 350},
		{"default", "CNY", "10", "1", 1000, 0},
		{"lower", "CNY", "10", "1", 800, 0},
	} {
		amount, total, bonus, err := getWaffoPancakePayment(WaffoPancakePayRequest{Amount: tc.amount, Currency: tc.currency}, decimal.RequireFromString(tc.rate), tc.group)
		require.NoError(t, err)
		assert.Equal(t, tc.amount, amount.String())
		assert.Equal(t, tc.total, total)
		assert.Equal(t, tc.bonus, bonus)
	}
	_, _, _, err := getWaffoPancakePayment(WaffoPancakePayRequest{Amount: "80000000000000", Currency: "CNY"}, decimal.NewFromInt(1), "vip")
	require.Error(t, err)
	for _, raw := range []string{`{"USD":{"1":101}}`, `{"JPY":{"1.2":50}}`, `{"XYZ":{"1":100}}`, `{"USD":{"1":null}}`} {
		_, err := pancakeBonusShare(raw, "", decimal.Zero)
		require.Error(t, err)
	}
}
