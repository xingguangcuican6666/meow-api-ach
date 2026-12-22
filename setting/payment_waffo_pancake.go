package setting

// Waffo Pancake hosted checkout configuration. Gateway is enabled once
// MerchantID + PrivateKey + ProductID are populated (no separate Enabled
// flag, matching Stripe / Creem). StoreID + ProductID are operator-bound
// via SaveWaffoPancakeConfig.
var (
	WaffoPancakeMerchantID string
	WaffoPancakePrivateKey string
	WaffoPancakeReturnURL  string
	// WaffoPancakeUnitPrice 表示「1 个展示币种金额兑换多少额度」的倍率，
	// 默认 1 即 1 CNY（或当前展示币种）真实付款到账 1 额度。
	WaffoPancakeUnitPrice float64 = 1.0
	WaffoPancakeMinTopUp  int     = 1
	WaffoPancakeStoreID   string
	WaffoPancakeProductID string
)
