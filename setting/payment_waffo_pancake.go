package setting

// Waffo Pancake hosted checkout configuration. Gateway is enabled once
// MerchantID + PrivateKey + ProductID are populated (no separate Enabled
// flag, matching Stripe / Creem). StoreID + ProductID are operator-bound
// via SaveWaffoPancakeConfig.
var (
	WaffoPancakeMerchantID string
	WaffoPancakePrivateKey string
	WaffoPancakeReturnURL  string
	WaffoPancakeUnitPrice  float64 = 1.0
	// WaffoPancakeCurrency 为网关结算币种（ISO 4217），留空按 USD 处理。
	WaffoPancakeCurrency  string
	WaffoPancakeMinTopUp  int = 1
	WaffoPancakeStoreID   string
	WaffoPancakeProductID string
)
