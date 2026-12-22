package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
)

const waffoPancakeRatesURL = "https://api.frankfurter.dev/v2/rates?base=CNY&quotes=USD,JPY,HKD,EUR,GBP"

var (
	waffoPancakeRatesMu          sync.Mutex
	waffoPancakeRates            map[string]decimal.Decimal
	waffoPancakeRatesUntil       time.Time
	WaffoPancakeCurrencyMinimums = map[string]decimal.Decimal{
		"USD": decimal.NewFromInt(1),
		"CNY": decimal.NewFromInt(1),
		"JPY": decimal.NewFromInt(100),
		"HKD": decimal.NewFromInt(8),
		"EUR": decimal.NewFromInt(1),
		"GBP": decimal.NewFromInt(1),
	}
)

func WaffoPancakeCurrencySupported(currency string) bool {
	_, ok := WaffoPancakeCurrencyMinimums[strings.ToUpper(strings.TrimSpace(currency))]
	return ok
}

func WaffoPancakeCurrencyDecimals(currency string) int32 {
	if strings.EqualFold(strings.TrimSpace(currency), "JPY") {
		return 0
	}
	return 2
}

type frankfurterRate struct {
	Quote string          `json:"quote"`
	Rate  decimal.Decimal `json:"rate"`
}

func fetchWaffoPancakeRates(ctx context.Context) (map[string]decimal.Decimal, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, waffoPancakeRatesURL, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch exchange rates: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("exchange rate service returned status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read exchange rates: %w", err)
	}
	var rows []frankfurterRate
	if err := common.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("decode exchange rates: %w", err)
	}
	rates := map[string]decimal.Decimal{"CNY": decimal.NewFromInt(1)}
	for _, row := range rows {
		quote := strings.ToUpper(strings.TrimSpace(row.Quote))
		if !WaffoPancakeCurrencySupported(quote) || quote == "CNY" {
			continue
		}
		if row.Rate.LessThanOrEqual(decimal.Zero) {
			continue
		}
		rates[quote] = decimal.NewFromInt(1).Div(row.Rate)
	}
	for currency := range WaffoPancakeCurrencyMinimums {
		if _, ok := rates[currency]; !ok {
			return nil, fmt.Errorf("exchange rate missing for %s", currency)
		}
	}
	return rates, nil
}

func WaffoPancakeCurrencyRate(ctx context.Context, currency string) (decimal.Decimal, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if !WaffoPancakeCurrencySupported(currency) {
		return decimal.Zero, fmt.Errorf("unsupported currency %q", currency)
	}
	waffoPancakeRatesMu.Lock()
	defer waffoPancakeRatesMu.Unlock()
	if time.Now().Before(waffoPancakeRatesUntil) && waffoPancakeRates != nil {
		if rate, ok := waffoPancakeRates[currency]; ok {
			return rate, nil
		}
	}
	rates, err := fetchWaffoPancakeRates(ctx)
	if err != nil {
		return decimal.Zero, err
	}
	waffoPancakeRates = rates
	waffoPancakeRatesUntil = time.Now().Add(6 * time.Hour)
	return rates[currency], nil
}

// WaffoPancakeQuotaFromPayment converts payment value to integer storage units
// at 1:1 CNY-to-credit. Payment currencies have two decimals (JPY has none),
// so the result remains exact to one-hundredth of a displayed credit.
func WaffoPancakeQuotaFromPayment(amount, cnyPerCurrency decimal.Decimal) (int, error) {
	if amount.LessThanOrEqual(decimal.Zero) || cnyPerCurrency.LessThanOrEqual(decimal.Zero) {
		return 0, fmt.Errorf("payment amount and exchange rate must be positive")
	}
	quota := amount.Mul(cnyPerCurrency).Mul(decimal.NewFromFloat(common.QuotaPerUnit))
	converted, err := common.WalletQuotaFromDecimalStrict(quota)
	if err != nil || converted <= 0 {
		return 0, fmt.Errorf("converted quota exceeds wallet limits")
	}
	return converted, nil
}
