package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListModelsSupportsOpenAIAndGeminiAuthentication(t *testing.T) {
	setupRelayRouterTestDB(t)

	user := model.User{
		Username: "models-user",
		Status:   common.UserStatusEnabled,
		Group:    "default",
		Quota:    100,
	}
	require.NoError(t, model.DB.Create(&user).Error)
	require.NoError(t, model.DB.Create(&model.Token{
		UserId:         user.Id,
		Key:            "modelstestkey",
		Status:         common.TokenStatusEnabled,
		ExpiredTime:    -1,
		UnlimitedQuota: true,
	}).Error)

	engine := gin.New()
	SetRelayRouter(engine)

	tests := []struct {
		name           string
		path           string
		headerName     string
		expectedObject string
		expectedField  string
	}{
		{
			name:           "OpenAI bearer token",
			path:           "/v1/models",
			headerName:     "Authorization",
			expectedObject: "list",
			expectedField:  "data",
		},
		{
			name:          "Gemini API key header",
			path:          "/v1/models",
			headerName:    "x-goog-api-key",
			expectedField: "models",
		},
		{
			name:          "Gemini API key query",
			path:          "/v1/models?key=modelstestkey",
			expectedField: "models",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			if test.headerName != "" {
				value := "modelstestkey"
				if test.headerName == "Authorization" {
					value = "Bearer " + value
				}
				request.Header.Set(test.headerName, value)
			}

			engine.ServeHTTP(recorder, request)

			require.Equal(t, http.StatusOK, recorder.Code)
			var payload map[string]any
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
			assert.Contains(t, payload, test.expectedField)
			assert.NotContains(t, payload, "error")
			if test.expectedObject != "" {
				assert.Equal(t, test.expectedObject, payload["object"])
			}
		})
	}
}

// These requests cross the real route, access-token, consent and owner boundary;
// the fixtures deliberately give the owner a root role to catch privilege leaks.
func TestOAuthBusinessRoutesEnforceScopesAndOwnership(t *testing.T) {
	setupRelayRouterTestDB(t)
	require.NoError(t, model.DB.AutoMigrate(&model.OAuthClient{}, &model.OAuthUserGrant{}, &model.OAuthToken{},
		&model.TopUp{}, &model.Log{}, &model.SubscriptionPlan{}, &model.UserSubscription{}, &model.SubscriptionResetCard{}))
	previousRateLimit := common.DisableRateLimit
	previousPayment := *operation_setting.GetPaymentSetting()
	previousHarness := *operation_setting.GetHarnessUsageSetting()
	common.DisableRateLimit = true
	operation_setting.GetPaymentSetting().ComplianceConfirmed = true
	operation_setting.GetPaymentSetting().ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion
	operation_setting.GetHarnessUsageSetting().Enabled = false
	t.Cleanup(func() {
		common.DisableRateLimit = previousRateLimit
		*operation_setting.GetPaymentSetting() = previousPayment
		*operation_setting.GetHarnessUsageSetting() = previousHarness
	})
	pat := "private-management-token"
	owner := model.User{Username: "oauth-owner", DisplayName: "Owner", AffCode: "oauth-owner", Status: common.UserStatusEnabled,
		Role: common.RoleRootUser, Group: "default", Quota: 1000, UsedQuota: 29, RequestCount: 3,
		Email: "private@example.com", AccessToken: &pat, StripeCustomer: "cus_private", Setting: `{"webhook_secret":"private-secret"}`}
	other := model.User{Username: "other-owner", AffCode: "other-owner", Status: common.UserStatusEnabled, Group: "default", Quota: 9000}
	require.NoError(t, model.DB.Create(&owner).Error)
	require.NoError(t, model.DB.Create(&other).Error)
	for _, user := range []model.User{owner, other} {
		require.NoError(t, model.DB.Create(&model.TopUp{UserId: user.Id, TradeNo: user.Username, Amount: int64(user.Id), Status: "success"}).Error)
		require.NoError(t, model.DB.Create(&model.Log{UserId: user.Id, Username: user.Username, Type: model.LogTypeConsume,
			Content: user.Username, Other: `{"admin_info":{"secret":"admin-only"},"root_info":{"secret":"root-only"}}`}).Error)
		require.NoError(t, model.DB.Create(&model.UserSubscription{UserId: user.Id, PlanId: 1, Status: "active", EndTime: time.Now().Add(time.Hour).Unix()}).Error)
		require.NoError(t, model.DB.Create(&model.SubscriptionResetCard{UserId: user.Id, Name: user.Username, Key: "private-card-key-" + user.Username,
			Status: model.SubscriptionResetCardStatusUnused, TargetScope: "all", ResetAmountUsed: true}).Error)
	}
	accountToken := seedOAuthBusinessAccessToken(t, "account", owner.Id, "account.read", false)
	walletToken := seedOAuthBusinessAccessToken(t, "wallet", owner.Id, "wallet.read", false)
	assetToken := seedOAuthBusinessAccessToken(t, "assets", owner.Id, "assets.manage", true)
	invokeToken := seedOAuthBusinessAccessToken(t, "invoke", owner.Id, "models.invoke", false)
	narrowToken := seedOAuthBusinessAccessToken(t, "identity", owner.Id, "openid", false)
	require.NoError(t, model.DB.Create(&model.Token{UserId: owner.Id, Key: "ordinaryrelaykey", Status: common.TokenStatusEnabled,
		ExpiredTime: -1, UnlimitedQuota: true}).Error)
	engine := gin.New()
	SetOAuthServerRouter(engine)
	SetApiRouter(engine)
	SetRelayRouter(engine)
	request := func(method, path, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, req)
		return recorder
	}

	t.Run("scope separation for every business domain", func(t *testing.T) {
		cases := []struct{ method, path, scope string }{
			{"GET", "/account", "account.read"}, {"GET", "/usage", "account.read"},
			{"GET", "/logs", "account.read"}, {"GET", "/subscriptions", "account.read"}, {"GET", "/checkin", "account.read"},
			{"GET", "/wallet", "wallet.read"}, {"GET", "/wallet/topup-options", "wallet.read"},
			{"GET", "/wallet/topups", "wallet.read"}, {"GET", "/subscriptions/plans", "wallet.read"},
			{"POST", "/wallet/topup", "wallet.write"}, {"POST", "/wallet/redeem", "wallet.write"},
			{"POST", "/wallet/amount", "wallet.write"}, {"POST", "/wallet/stripe/amount", "wallet.write"},
			{"POST", "/wallet/stripe/pay", "wallet.write"}, {"POST", "/wallet/creem/pay", "wallet.write"},
			{"POST", "/wallet/waffo/amount", "wallet.write"}, {"POST", "/wallet/waffo/pay", "wallet.write"},
			{"POST", "/wallet/waffo-pancake/amount", "wallet.write"}, {"POST", "/wallet/waffo-pancake/pay", "wallet.write"},
			{"POST", "/checkin", "wallet.write"}, {"POST", "/subscriptions/epay/pay", "wallet.write"},
			{"POST", "/subscriptions/stripe/pay", "wallet.write"}, {"POST", "/subscriptions/creem/pay", "wallet.write"},
			{"POST", "/subscriptions/waffo-pancake/pay", "wallet.write"},
			{"POST", "/wallet/aff-transfer", "assets.manage"}, {"POST", "/subscriptions/balance/pay", "assets.manage"},
			{"PUT", "/subscriptions/preference", "assets.manage"}, {"GET", "/subscriptions/reset-cards", "assets.manage"},
			{"POST", "/subscriptions/reset-cards/redeem", "assets.manage"},
			{"GET", "/tokens", "apikeys.manage"}, {"GET", "/models", "models.read"},
			{"GET", "/groups", "models.read"}, {"GET", "/pricing", "models.read"},
		}
		for _, tc := range cases {
			t.Run(tc.method+tc.path, func(t *testing.T) {
				response := request(tc.method, "/oauth2/api"+tc.path, narrowToken, `{}`)
				assert.Equal(t, http.StatusForbidden, response.Code)
				assert.Contains(t, response.Header().Get("WWW-Authenticate"), `scope="`+tc.scope+`"`)
			})
		}
	})
	t.Run("safe account summary ignores arbitrary owner", func(t *testing.T) {
		response := request("GET", fmt.Sprintf("/oauth2/api/account?user_id=%d&id=%d", other.Id, other.Id), accountToken, "")
		require.Equal(t, http.StatusOK, response.Code)
		var payload struct {
			Success bool           `json:"success"`
			Data    map[string]any `json:"data"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
		require.True(t, payload.Success, response.Body.String())
		assert.Equal(t, map[string]any{"id": float64(owner.Id), "username": owner.Username, "display_name": "Owner", "group": "default",
			"status": float64(common.UserStatusEnabled), "used_quota": float64(29), "request_count": float64(3)}, payload.Data)
		assert.Contains(t, response.Header().Get("Cache-Control"), "no-store")
	})
	t.Run("root owner still gets only own user-level reads", func(t *testing.T) {
		for _, tc := range []struct{ path, token string }{{"/logs", accountToken}, {"/subscriptions", accountToken}, {"/wallet/topups", walletToken}, {"/subscriptions/reset-cards", assetToken}} {
			response := request("GET", fmt.Sprintf("/oauth2/api%s?user_id=%d&username=%s", tc.path, other.Id, other.Username), tc.token, "")
			require.Equal(t, http.StatusOK, response.Code)
			assert.Contains(t, response.Body.String(), `"success":true`, response.Body.String())
			assert.NotContains(t, response.Body.String(), other.Username)
			assert.NotContains(t, response.Body.String(), "private-card-key-")
			assert.NotContains(t, response.Body.String(), "admin-only")
			assert.NotContains(t, response.Body.String(), "root-only")
		}
	})
	t.Run("asset mutation changes only token owner", func(t *testing.T) {
		response := request("PUT", "/oauth2/api/subscriptions/preference", assetToken,
			fmt.Sprintf(`{"billing_preference":"wallet_only","user_id":%d}`, other.Id))
		require.Equal(t, http.StatusOK, response.Code)
		assert.Contains(t, response.Body.String(), `"success":true`)
		ownerSetting, err := model.GetUserSetting(owner.Id, false)
		require.NoError(t, err)
		assert.Equal(t, "wallet_only", ownerSetting.BillingPreference)
		otherSetting, err := model.GetUserSetting(other.Id, false)
		require.NoError(t, err)
		assert.NotEqual(t, "wallet_only", otherSetting.BillingPreference)
		for _, tc := range []struct {
			userId int
			body   string
		}{{other.Id, ""}, {0, `{"key":"private-card-key-oauth-owner"}`}} {
			body := tc.body
			if body == "" {
				var card model.SubscriptionResetCard
				require.NoError(t, model.DB.Where("user_id = ?", tc.userId).First(&card).Error)
				body = fmt.Sprintf(`{"card_id":%d}`, card.Id)
			}
			response := request("POST", "/oauth2/api/subscriptions/reset-cards/redeem", assetToken, body)
			assert.Contains(t, response.Body.String(), `"success":false`)
		}
		var usedCards int64
		require.NoError(t, model.DB.Model(&model.SubscriptionResetCard{}).Where("status = ?", model.SubscriptionResetCardStatusUsed).Count(&usedCards).Error)
		assert.Zero(t, usedCards)
	})
	t.Run("usage branches by credential without widening relay scope", func(t *testing.T) {
		for _, path := range []string{"/api/oauth/usage", "/oauth2/api/usage"} {
			assert.Equal(t, http.StatusOK, request("GET", path, accountToken, "").Code)
			assert.Equal(t, http.StatusForbidden, request("GET", path, invokeToken, "").Code)
		}
		assert.Equal(t, http.StatusOK, request("GET", "/api/oauth/usage", "ordinaryrelaykey", "").Code)
		assert.Equal(t, http.StatusForbidden, request("GET", "/v1/models", accountToken, "").Code)
		assert.Equal(t, http.StatusOK, request("GET", "/v1/models", invokeToken, "").Code)
	})
	t.Run("trust never grants admin routes and demotion invalidates sensitive authorization", func(t *testing.T) {
		assert.Equal(t, http.StatusNotFound, request("POST", "/oauth2/api/subscriptions/admin/bind", assetToken, `{}`).Code)
		require.NoError(t, model.DB.Model(&model.OAuthClient{}).Where("client_id = ?", "cli_assets").Update("trusted", false).Error)
		response := request("PUT", "/oauth2/api/subscriptions/preference", assetToken, `{"billing_preference":"subscription_only"}`)
		assert.Equal(t, http.StatusUnauthorized, response.Code)
		assert.Contains(t, response.Header().Get("WWW-Authenticate"), `error="invalid_token"`)
	})
}

func seedOAuthBusinessAccessToken(t *testing.T, name string, ownerId int, scopes string, trusted bool) string {
	t.Helper()
	clientId, consentId, token := "cli_"+name, "consent-"+name, "at_"+name
	require.NoError(t, model.DB.Create(&model.OAuthClient{ClientId: clientId, Name: name, Scopes: scopes, Trusted: trusted,
		Status: model.OAuthClientStatusEnabled, RedirectUris: `["https://example.com/cb"]`}).Error)
	require.NoError(t, model.DB.Create(&model.OAuthUserGrant{UserId: ownerId, ClientId: clientId, ConsentId: consentId, Scopes: scopes}).Error)
	record := model.OAuthToken{UserId: ownerId, ClientId: clientId, ConsentId: consentId, GrantId: "grant-" + name,
		Scopes: scopes, AccessExpiresAt: time.Now().Add(time.Hour).Unix(), RefreshExpiresAt: time.Now().Add(time.Hour).Unix()}
	record.SetAccessToken(token)
	require.NoError(t, record.Insert())
	return token
}

func setupRelayRouterTestDB(t *testing.T) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	originalIsMasterNode := common.IsMasterNode
	originalRedisEnabled := common.RedisEnabled
	originalSQLitePath := common.SQLitePath
	originalMainDatabaseType := common.MainDatabaseType()
	originalLogDatabaseType := common.LogDatabaseType()
	originalSQLDSN, hadSQLDSN := os.LookupEnv("SQL_DSN")

	common.IsMasterNode = false
	common.RedisEnabled = false
	common.SQLitePath = fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	require.NoError(t, os.Setenv("SQL_DSN", "local"))
	require.NoError(t, model.InitDB())
	model.LOG_DB = model.DB
	require.NoError(t, model.DB.AutoMigrate(&model.User{}, &model.Token{}, &model.Ability{}))

	t.Cleanup(func() {
		if sqlDB, err := model.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
		common.IsMasterNode = originalIsMasterNode
		common.RedisEnabled = originalRedisEnabled
		common.SQLitePath = originalSQLitePath
		common.SetDatabaseTypes(originalMainDatabaseType, originalLogDatabaseType)
		if hadSQLDSN {
			require.NoError(t, os.Setenv("SQL_DSN", originalSQLDSN))
		} else {
			require.NoError(t, os.Unsetenv("SQL_DSN"))
		}
	})
}
