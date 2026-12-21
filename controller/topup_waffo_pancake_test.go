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

func TestWaffoPancakeCurrencyConversion(t *testing.T) {
	originalCurrency := setting.WaffoPancakeCurrency
	originalUnitPrice := setting.WaffoPancakeUnitPrice
	originalExchangeRate := operation_setting.USDExchangeRate
	originalGeneralSetting := *operation_setting.GetGeneralSetting()
	originalDiscounts := make(map[int]float64, len(operation_setting.GetPaymentSetting().AmountDiscount))
	maps.Copy(originalDiscounts, operation_setting.GetPaymentSetting().AmountDiscount)
	originalTopupGroupRatio := common.TopupGroupRatio2JSONString()

	t.Cleanup(func() {
		setting.WaffoPancakeCurrency = originalCurrency
		setting.WaffoPancakeUnitPrice = originalUnitPrice
		operation_setting.USDExchangeRate = originalExchangeRate
		*operation_setting.GetGeneralSetting() = originalGeneralSetting
		operation_setting.GetPaymentSetting().AmountDiscount = originalDiscounts
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(originalTopupGroupRatio))
	})

	setting.WaffoPancakeUnitPrice = 1
	operation_setting.USDExchangeRate = 7.3
	operation_setting.GetPaymentSetting().AmountDiscount = map[int]float64{}
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"default":1}`))

	t.Run("defaults to USD when unset", func(t *testing.T) {
		setting.WaffoPancakeCurrency = ""
		require.Equal(t, "USD", getWaffoPancakeCurrency())
	})

	t.Run("USD display charges USD amount unchanged", func(t *testing.T) {
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
		operation_setting.GetGeneralSetting().CustomCurrencyExchangeRate = 1
		setting.WaffoPancakeCurrency = "USD"
		require.InDelta(t, 10.0, getWaffoPancakeChargeMoney(10, "default"), 0.000001)
	})

	t.Run("CNY display with USD settlement converts CNY back to USD", func(t *testing.T) {
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY
		setting.WaffoPancakeCurrency = "USD"
		// 73 CNY at 7.3 CNY/USD -> 10 USD.
		require.InDelta(t, 10.0, getWaffoPancakeChargeMoney(73, "default"), 0.000001)
	})

	t.Run("CNY display with CNY settlement charges CNY amount", func(t *testing.T) {
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY
		setting.WaffoPancakeCurrency = "CNY"
		// 73 CNY -> 10 USD -> 73 CNY.
		require.InDelta(t, 73.0, getWaffoPancakeChargeMoney(73, "default"), 0.000001)
	})

	t.Run("CUSTOM display converts with custom rate then to settlement currency", func(t *testing.T) {
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeCustom
		operation_setting.GetGeneralSetting().CustomCurrencyExchangeRate = 2
		setting.WaffoPancakeCurrency = "USD"
		// 20 custom units -> 10 USD.
		require.InDelta(t, 10.0, getWaffoPancakeChargeMoney(20, "default"), 0.000001)
		setting.WaffoPancakeCurrency = "CNY"
		// 10 USD -> 73 CNY.
		require.InDelta(t, 73.0, getWaffoPancakeChargeMoney(20, "default"), 0.000001)
	})

	t.Run("charge amount formatting respects zero-decimal currencies", func(t *testing.T) {
		require.Equal(t, "73.00", formatWaffoPancakeChargeAmount(73, "CNY"))
		require.Equal(t, "1500", formatWaffoPancakeChargeAmount(1500, "JPY"))
		require.Equal(t, "29.90", formatWaffoPancakeChargeAmount(29.9, "usd"))
	})
}
