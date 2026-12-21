package operation_setting

import (
	"strings"

	"github.com/QuantumNous/new-api/setting/config"
)

// 额度展示类型
const (
	QuotaDisplayTypeUSD    = "USD"
	QuotaDisplayTypeCNY    = "CNY"
	QuotaDisplayTypeTokens = "TOKENS"
	QuotaDisplayTypeCustom = "CUSTOM"
)

type GeneralSetting struct {
	DocsLink            string `json:"docs_link"`
	PingIntervalEnabled bool   `json:"ping_interval_enabled"`
	PingIntervalSeconds int    `json:"ping_interval_seconds"`
	// 当前站点额度展示类型：USD / CNY / TOKENS
	QuotaDisplayType string `json:"quota_display_type"`
	// 自定义货币符号，用于 CUSTOM 展示类型
	CustomCurrencySymbol string `json:"custom_currency_symbol"`
	// 自定义货币与美元汇率（1 USD = X Custom）
	CustomCurrencyExchangeRate float64 `json:"custom_currency_exchange_rate"`
}

// 默认配置
var generalSetting = GeneralSetting{
	DocsLink:                   "https://docs.newapi.pro",
	PingIntervalEnabled:        false,
	PingIntervalSeconds:        60,
	QuotaDisplayType:           QuotaDisplayTypeUSD,
	CustomCurrencySymbol:       "¤",
	CustomCurrencyExchangeRate: 1.0,
}

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("general_setting", &generalSetting)
}

func GetGeneralSetting() *GeneralSetting {
	return &generalSetting
}

// IsCurrencyDisplay 是否以货币形式展示（美元或人民币）
func IsCurrencyDisplay() bool {
	return generalSetting.QuotaDisplayType != QuotaDisplayTypeTokens
}

// IsCNYDisplay 是否以人民币展示
func IsCNYDisplay() bool {
	return generalSetting.QuotaDisplayType == QuotaDisplayTypeCNY
}

// GetQuotaDisplayType 返回额度展示类型
func GetQuotaDisplayType() string {
	return generalSetting.QuotaDisplayType
}

// GetCurrencySymbol 返回当前展示类型对应符号
func GetCurrencySymbol() string {
	switch generalSetting.QuotaDisplayType {
	case QuotaDisplayTypeUSD:
		return "$"
	case QuotaDisplayTypeCNY:
		return "¥"
	case QuotaDisplayTypeCustom:
		if generalSetting.CustomCurrencySymbol != "" {
			return generalSetting.CustomCurrencySymbol
		}
		return "¤"
	default:
		return ""
	}
}

// GetUsdToCurrencyRate 返回 1 USD = X <currency> 的 X（TOKENS 不适用）
func GetUsdToCurrencyRate(usdToCny float64) float64 {
	switch generalSetting.QuotaDisplayType {
	case QuotaDisplayTypeUSD:
		return 1
	case QuotaDisplayTypeCNY:
		return usdToCny
	case QuotaDisplayTypeCustom:
		if generalSetting.CustomCurrencyExchangeRate > 0 {
			return generalSetting.CustomCurrencyExchangeRate
		}
		return 1
	default:
		return 1
	}
}

// GetDisplayCurrencyUnitPriceUSD 返回 USD/CNY/CUSTOM 展示下「计价单位」折合多少 USD。
// 充值 amount 以展示类型为单位（USD/CNY 为货币金额，TOKENS 为 token 数），
// 支付网关按标价（Price、WaffoUnitPrice 等，单位为 USD）与展示单位换算。
// 例如 CNY 展示、价目以 USD 标价时，1 元相当于 1/usdToCny 美元。
func GetDisplayCurrencyUnitPriceUSD(usdToCny float64) float64 {
	rate := GetUsdToCurrencyRate(usdToCny)
	if rate <= 0 {
		return 1
	}
	return 1 / rate
}

// GetCurrencyChargeRateUSD 返回网关按<currency>（ISO 4217）结算时，
// 1 个该币种折合多少 USD，用于把 USD 标价换算成网关实际扣款金额。
// - USD：1
// - CNY：按 USDExchangeRate（1 USD = X CNY），不随展示类型变化
// - 其它币种：与当前展示币种一致时使用展示汇率，否则按 1:1 处理
func GetCurrencyChargeRateUSD(currency string, usdToCny float64) float64 {
	code := strings.ToUpper(strings.TrimSpace(currency))
	if code == "" || code == "USD" {
		return 1
	}
	var displayRate float64
	switch {
	case code == "CNY" && usdToCny > 0:
		displayRate = usdToCny
	case generalSetting.QuotaDisplayType == QuotaDisplayTypeCustom:
		displayRate = generalSetting.CustomCurrencyExchangeRate
	}
	if displayRate > 0 {
		return 1 / displayRate
	}
	return 1
}
