package service

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestWaffoPancakeQuotaFromPaymentUsesFrozenRate(t *testing.T) {
	originalQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 100
	t.Cleanup(func() { common.QuotaPerUnit = originalQuotaPerUnit })

	quota, err := WaffoPancakeQuotaFromPayment(decimal.NewFromInt(1), decimal.NewFromFloat(7.3))
	require.NoError(t, err)
	require.Equal(t, 730, quota)
}

func TestWaffoPancakeQuotaFromPaymentRejectsInvalidOrExcessiveValues(t *testing.T) {
	testCases := []struct {
		name   string
		amount decimal.Decimal
		rate   decimal.Decimal
	}{
		{name: "zero amount", amount: decimal.Zero, rate: decimal.NewFromInt(1)},
		{name: "negative amount", amount: decimal.NewFromInt(-1), rate: decimal.NewFromInt(1)},
		{name: "zero rate", amount: decimal.NewFromInt(1), rate: decimal.Zero},
		{name: "negative rate", amount: decimal.NewFromInt(1), rate: decimal.NewFromInt(-1)},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := WaffoPancakeQuotaFromPayment(testCase.amount, testCase.rate)
			require.Error(t, err)
		})
	}

	originalQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = float64(common.MaxWalletQuota + 1)
	t.Cleanup(func() { common.QuotaPerUnit = originalQuotaPerUnit })
	_, err := WaffoPancakeQuotaFromPayment(decimal.NewFromInt(1), decimal.NewFromInt(1))
	require.Error(t, err)
}

func TestWaffoPancakeSettlementFromWebhookValidatesCurrencyAndUsesFrozenQuote(t *testing.T) {
	tradeNo := NewWaffoPancakeTradeNo("USD", decimal.NewFromInt(1), decimal.NewFromFloat(7.3), 123, "abc123")
	event := &WaffoPancakeWebhookEvent{
		Data: WaffoPancakeWebhookData{
			OrderMerchantExternalID: tradeNo,
			Currency:                "USD",
			ChargedAmount:           "1.25",
			Total:                   "1.25",
			Amount:                  "9.99",
		},
	}

	originalQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 100
	t.Cleanup(func() { common.QuotaPerUnit = originalQuotaPerUnit })

	paid, isCurrencyOrder, err := WaffoPancakeSettlementFromWebhook(event)
	require.NoError(t, err)
	require.True(t, isCurrencyOrder)
	require.Equal(t, "1.25", paid.String())

	_, amount, rate, ok := ParseWaffoPancakeTradeNo(tradeNo)
	require.True(t, ok)
	frozenQuota, err := WaffoPancakeQuotaFromPayment(amount, rate)
	require.NoError(t, err)
	require.Equal(t, 730, frozenQuota)

	event.Data.Currency = "EUR"
	_, isCurrencyOrder, err = WaffoPancakeSettlementFromWebhook(event)
	require.Error(t, err)
	require.True(t, isCurrencyOrder)
}

func TestWaffoPancakeActualPaymentFallsBackToTotalBeforeLegacyAmount(t *testing.T) {
	tradeNo := NewWaffoPancakeTradeNo("USD", decimal.NewFromInt(1), decimal.NewFromInt(7), 123, "abc123")
	event := &WaffoPancakeWebhookEvent{
		Data: WaffoPancakeWebhookData{
			OrderMerchantExternalID: tradeNo,
			Currency:                "USD",
			Total:                   "1.10",
			Amount:                  "1.00",
		},
	}

	_, paid, err := WaffoPancakeActualPayment(event)
	require.NoError(t, err)
	require.Equal(t, "1.1", paid.String())
}

func TestWaffoPancakeSettlementRejectsMalformedCurrencyOrder(t *testing.T) {
	event := &WaffoPancakeWebhookEvent{
		Data: WaffoPancakeWebhookData{
			OrderMerchantExternalID: "WAFFO_PANCAKE_C2-USD-malformed",
		},
	}

	_, isCurrencyOrder, err := WaffoPancakeSettlementFromWebhook(event)
	require.Error(t, err)
	require.True(t, isCurrencyOrder)
}

func TestWaffoPancakeActualPaymentSupportsLegacyAmountField(t *testing.T) {
	tradeNo := NewWaffoPancakeTradeNo("JPY", decimal.NewFromInt(100), decimal.NewFromFloat(0.05), 123, "abc123")
	event := &WaffoPancakeWebhookEvent{
		Data: WaffoPancakeWebhookData{
			OrderMerchantExternalID: tradeNo,
			Currency:                "JPY",
			Amount:                  "100",
		},
	}

	currency, paid, err := WaffoPancakeActualPayment(event)
	require.NoError(t, err)
	require.Equal(t, "JPY", currency)
	require.Equal(t, "100", paid.String())
}

func TestWaffoPancakeSettlementKeepsHistoricalOrderPath(t *testing.T) {
	event := &WaffoPancakeWebhookEvent{
		Data: WaffoPancakeWebhookData{
			OrderMerchantExternalID: "historical-waffo-order",
			Currency:                "USD",
			ChargedAmount:           "1.25",
		},
	}

	paid, isCurrencyOrder, err := WaffoPancakeSettlementFromWebhook(event)
	require.NoError(t, err)
	require.False(t, isCurrencyOrder)
	require.True(t, paid.IsZero())
}

func TestWaffoPancakeSettlementRejectsCurrencyMismatch(t *testing.T) {
	tradeNo := NewWaffoPancakeTradeNo("CNY", decimal.NewFromInt(1), decimal.NewFromInt(1), 123, "abc123")
	event := &WaffoPancakeWebhookEvent{
		Data: WaffoPancakeWebhookData{
			OrderMerchantExternalID: tradeNo,
			Currency:                "USD",
			ChargedAmount:           "1.00",
		},
	}

	_, isCurrencyOrder, err := WaffoPancakeSettlementFromWebhook(event)
	require.Error(t, err)
	require.True(t, isCurrencyOrder)
}

func TestWaffoPancakeSettlementRejectsChargedAmountPrecisionMismatch(t *testing.T) {
	tradeNo := NewWaffoPancakeTradeNo("USD", decimal.NewFromInt(1), decimal.NewFromInt(7), 123, "abc123")
	event := &WaffoPancakeWebhookEvent{
		Data: WaffoPancakeWebhookData{
			OrderMerchantExternalID: tradeNo,
			Currency:                "USD",
			ChargedAmount:           "1.001",
		},
	}

	_, isCurrencyOrder, err := WaffoPancakeSettlementFromWebhook(event)
	require.Error(t, err)
	require.True(t, isCurrencyOrder)
}
