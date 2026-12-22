package controller

import (
	"maps"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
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

func TestWaffoPancakePricingMatchesCreditedQuota(t *testing.T) {
	originalUnitPrice := setting.WaffoPancakeUnitPrice
	originalExchangeRate := operation_setting.USDExchangeRate
	originalGeneralSetting := *operation_setting.GetGeneralSetting()
	originalDiscounts := make(map[int]float64, len(operation_setting.GetPaymentSetting().AmountDiscount))
	maps.Copy(originalDiscounts, operation_setting.GetPaymentSetting().AmountDiscount)
	originalTopupGroupRatio := common.TopupGroupRatio2JSONString()

	t.Cleanup(func() {
		setting.WaffoPancakeUnitPrice = originalUnitPrice
		operation_setting.USDExchangeRate = originalExchangeRate
		*operation_setting.GetGeneralSetting() = originalGeneralSetting
		operation_setting.GetPaymentSetting().AmountDiscount = originalDiscounts
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(originalTopupGroupRatio))
	})

	setting.WaffoPancakeUnitPrice = 1
	operation_setting.USDExchangeRate = 7.3
	operation_setting.GetPaymentSetting().AmountDiscount = map[int]float64{100: 0.9}
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"default":1,"vip":1.2}`))

	t.Run("USD display charges and credits the same amount", func(t *testing.T) {
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
		require.InDelta(t, 10.0, getWaffoPancakePayMoney(10, "default"), 0.000001)
		require.InDelta(t, 10*common.QuotaPerUnit, getWaffoPancakeCreditedQuota(10, "default").InexactFloat64(), 0.000001)
	})

	t.Run("CNY display charges USD at the real rate but credits CNY one to one", func(t *testing.T) {
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY
		// 73 CNY -> 10 USD charged; 73 CNY (not 10) credited.
		require.InDelta(t, 10.0, getWaffoPancakePayMoney(73, "default"), 0.000001)
		require.InDelta(t, 73*common.QuotaPerUnit, getWaffoPancakeCreditedQuota(73, "default").InexactFloat64(), 0.000001)
	})

	t.Run("CUSTOM display converts with the custom rate", func(t *testing.T) {
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeCustom
		operation_setting.GetGeneralSetting().CustomCurrencyExchangeRate = 2
		// 20 custom units -> 10 USD charged; 20 custom units credited.
		require.InDelta(t, 10.0, getWaffoPancakePayMoney(20, "default"), 0.000001)
		require.InDelta(t, 20*common.QuotaPerUnit, getWaffoPancakeCreditedQuota(20, "default").InexactFloat64(), 0.000001)
	})

	t.Run("group ratio and discount scale both charge and credit", func(t *testing.T) {
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY
		// vip ratio 1.2, no discount.
		require.InDelta(t, 10*1.2, getWaffoPancakePayMoney(73, "vip"), 0.000001)
		require.InDelta(t, 73*1.2*common.QuotaPerUnit, getWaffoPancakeCreditedQuota(73, "vip").InexactFloat64(), 0.000001)
		// 100 CNY with 0.9 discount.
		require.InDelta(t, 100/7.3*0.9, getWaffoPancakePayMoney(100, "default"), 0.000001)
		require.InDelta(t, 100*0.9*common.QuotaPerUnit, getWaffoPancakeCreditedQuota(100, "default").InexactFloat64(), 0.000001)
	})

	t.Run("TOKENS display credits the converted currency amount", func(t *testing.T) {
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeTokens
		tokens := int64(common.QuotaPerUnit * 3)
		require.InDelta(t, 3/7.3, getWaffoPancakePayMoney(tokens, "default"), 0.000001)
		require.InDelta(t, 3*common.QuotaPerUnit, getWaffoPancakeCreditedQuota(tokens, "default").InexactFloat64(), 0.000001)
	})

	t.Run("settlement currency is always USD", func(t *testing.T) {
		require.Equal(t, "USD", waffoPancakeSettlementCurrency)
	})
}
