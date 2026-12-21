package middleware

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/oauthserver"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupDashboardAuthMiddlewareTest(t *testing.T) {
	t.Helper()
	previousDB := model.DB
	previousLogDB := model.LOG_DB
	previousType := common.MainDatabaseType()
	previousRedis := common.RedisEnabled
	previousSecret := common.SessionSecret
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserSession{}, &model.AuditLog{}))
	model.DB = db
	model.LOG_DB = db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	common.RedisEnabled = false
	common.SessionSecret = "middleware-auth-test-secret"
	t.Cleanup(func() {
		model.DB = previousDB
		model.LOG_DB = previousLogDB
		common.SetMainDatabaseType(previousType)
		common.RedisEnabled = previousRedis
		common.SessionSecret = previousSecret
	})
}

func issueExpiredDashboardAccessToken(t *testing.T, identity service.AuthIdentity) string {
	t.Helper()
	claims := jwt.MapClaims{
		"iss":       "new-api",
		"aud":       []string{"new-api-dashboard"},
		"sub":       fmt.Sprintf("%d", identity.UserID),
		"token_use": "access",
		"sid":       identity.SessionID,
		"uv":        identity.UserAuthVersion,
		"sv":        identity.SessionVersion,
		"exp":       time.Now().Add(-time.Minute).Unix(),
		"nbf":       time.Now().Add(-2 * time.Minute).Unix(),
		"iat":       time.Now().Add(-2 * time.Minute).Unix(),
	}
	mac := hmac.New(sha256.New, []byte(common.SessionSecret))
	_, err := mac.Write([]byte("new-api/auth/access/v1"))
	require.NoError(t, err)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(mac.Sum(nil))
	require.NoError(t, err)
	return token
}

func tamperDashboardToken(token string) string {
	tamperAt := len(token) - 2
	replacement := "x"
	if token[tamperAt] == 'x' {
		replacement = "y"
	}
	return token[:tamperAt] + replacement + token[tamperAt+1:]
}

func createMiddlewarePATUser(t *testing.T, username, token string) *model.User {
	t.Helper()
	user := &model.User{
		Username: username, Password: "password-placeholder", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AccessToken: &token, AuthVersion: 1,
		AffCode: "middleware-aff-" + username,
	}
	require.NoError(t, model.DB.Create(user).Error)
	return user
}

func TestUserAuthAllowsOpaqueDottedPAT(t *testing.T) {
	setupDashboardAuthMiddlewareTest(t)
	user := createMiddlewarePATUser(t, "dotted-pat-user", "opaque.key.with-dots")
	router := gin.New()
	router.GET("/protected", UserAuth(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"id": c.GetInt("id")})
	})
	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer opaque.key.with-dots")
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	assert.Equal(t, http.StatusOK, response.Code)
	var body struct {
		ID int `json:"id"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &body))
	assert.Equal(t, user.Id, body.ID)
}

func TestOAuthConsentRequiresAuthorizationHeader(t *testing.T) {
	setupDashboardAuthMiddlewareTest(t)
	user := createMiddlewarePATUser(t, "consent-cookie-user", "consent-header-pat")
	router := gin.New()
	for _, action := range []string{"approve", "deny"} {
		router.POST("/api/oauth-server/authorize/"+action, UserAuth(), func(c *gin.Context) {
			assert.Equal(t, user.Id, c.GetInt("id"))
			c.Status(http.StatusNoContent)
		})
	}
	for _, action := range []string{"approve", "deny"} {
		for _, withHeader := range []bool{false, true} {
			request := httptest.NewRequest(http.MethodPost, "/api/oauth-server/authorize/"+action, nil)
			request.Header.Set("Origin", "https://untrusted.example")
			request.AddCookie(&http.Cookie{Name: service.RefreshCookieName, Value: "consent-header-pat"})
			request.AddCookie(&http.Cookie{Name: "session", Value: "consent-header-pat"})
			if withHeader {
				request.Header.Set("Authorization", "Bearer consent-header-pat")
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if withHeader {
				assert.Equal(t, http.StatusNoContent, response.Code)
			} else {
				assert.Equal(t, http.StatusUnauthorized, response.Code, "Cookie 不得替代同意操作的显式凭证")
			}
		}
	}
}

func TestOAuthRequestLogsExcludeCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousWriter := gin.DefaultWriter
	var output bytes.Buffer
	gin.DefaultWriter = &output
	t.Cleanup(func() { gin.DefaultWriter = previousWriter })
	router := gin.New()
	SetUpLogger(router)
	for _, path := range []string{"/api/oauth/github", "/oauth/callback", "/oauth-consent", "/api/oauth-server/authorize/context", "/oauth2/userinfo"} {
		router.GET(path, func(c *gin.Context) {
			assert.Equal(t, "never-log-credential", c.Query("request"), "脱敏不得修改 handler 的原始请求")
			c.Status(http.StatusNoContent)
		})
		request := httptest.NewRequest(http.MethodGet, path+"?request=never-log-credential&access_token=never-log-access&state=never-log-state", nil)
		request.Header.Set("Authorization", "Bearer never-log-header")
		router.ServeHTTP(httptest.NewRecorder(), request)
	}
	for _, secret := range []string{"never-log-credential", "never-log-access", "never-log-state", "never-log-header"} {
		assert.NotContains(t, output.String(), secret)
	}
	assert.Contains(t, output.String(), "/oauth-consent")
}

func TestUserAuthNeverFallsBackForRecognizedInvalidInternalJWT(t *testing.T) {
	setupDashboardAuthMiddlewareTest(t)
	identity := service.AuthIdentity{UserID: 42, SessionID: "session-42", UserAuthVersion: 1, SessionVersion: 1}
	token, _, err := service.IssueAccessToken(identity)
	require.NoError(t, err)
	tampered := tamperDashboardToken(token)
	createMiddlewarePATUser(t, "jwt-fallback-user", tampered)
	router := gin.New()
	router.GET("/protected", UserAuth(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer "+tampered)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	assert.Equal(t, http.StatusUnauthorized, response.Code)
	assert.Contains(t, response.Body.String(), "AUTH_UNAUTHORIZED")
}

func TestTryUserAuthCredentialClassification(t *testing.T) {
	setupDashboardAuthMiddlewareTest(t)
	gin.SetMode(gin.TestMode)

	patUser := createMiddlewarePATUser(t, "optional-pat-user", "optional.pat.with-dots")
	internalUser := createMiddlewarePATUser(t, "optional-session-user", "unrelated-pat")
	now := time.Now().Unix()
	session := &model.UserSession{
		SID:             "optional-auth-session",
		UserID:          internalUser.Id,
		Version:         1,
		UserAuthVersion: internalUser.AuthVersion,
		Status:          model.UserSessionStatusActive,
		RefreshHash:     "refresh-hash",
		LoginMethod:     "password",
		LastActiveAt:    now,
		ExpiresAt:       now + 3600,
	}
	require.NoError(t, model.CreateUserSession(session))
	identity := service.AuthIdentity{
		UserID:          internalUser.Id,
		SessionID:       session.SID,
		UserAuthVersion: session.UserAuthVersion,
		SessionVersion:  session.Version,
	}
	accessToken, _, err := service.IssueAccessToken(identity)
	require.NoError(t, err)
	require.NoError(t, model.DB.AutoMigrate(&model.AuthFlow{}))
	binding, err := service.BindVerificationOperation(service.VerificationOperation{Scope: "channel.key.read", Context: []byte(`{"channel_id":123}`)})
	require.NoError(t, err)
	securityProof, _, err := service.IssueSecurityProof(identity, "2fa", binding)
	require.NoError(t, err)
	externalToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": "external-issuer",
		"aud": "external-audience",
		"exp": time.Now().Add(time.Minute).Unix(),
	}).SignedString([]byte("external-secret"))
	require.NoError(t, err)

	router := gin.New()
	router.GET("/optional", TryUserAuth(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"id":               c.GetInt("id"),
			"use_access_token": c.GetBool("use_access_token"),
		})
	})

	tests := []struct {
		name          string
		token         string
		wantStatus    int
		wantUserID    int
		wantPAT       bool
		wantErrorCode string
	}{
		{name: "no authorization header", wantStatus: http.StatusOK},
		{name: "opaque unmatched credential", token: "opaque-relay-key", wantStatus: http.StatusOK},
		{name: "dotted unmatched credential", token: "ordinary.key.with-dots", wantStatus: http.StatusOK},
		{name: "third party jwt", token: externalToken, wantStatus: http.StatusOK},
		{name: "valid pat", token: "optional.pat.with-dots", wantStatus: http.StatusOK, wantUserID: patUser.Id, wantPAT: true},
		{name: "valid internal access jwt", token: accessToken, wantStatus: http.StatusOK, wantUserID: internalUser.Id},
		{name: "expired internal access jwt", token: issueExpiredDashboardAccessToken(t, identity), wantStatus: http.StatusUnauthorized, wantErrorCode: "AUTH_TOKEN_EXPIRED"},
		{name: "tampered internal access jwt", token: tamperDashboardToken(accessToken), wantStatus: http.StatusUnauthorized, wantErrorCode: "AUTH_UNAUTHORIZED"},
		{name: "security proof used as access", token: securityProof, wantStatus: http.StatusUnauthorized, wantErrorCode: "AUTH_UNAUTHORIZED"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/optional", nil)
			if test.token != "" {
				request.Header.Set("Authorization", "Bearer "+test.token)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			assert.Equal(t, test.wantStatus, response.Code)
			if test.wantErrorCode != "" {
				assert.Contains(t, response.Body.String(), test.wantErrorCode)
				return
			}
			var body struct {
				ID             int  `json:"id"`
				UseAccessToken bool `json:"use_access_token"`
			}
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &body))
			assert.Equal(t, test.wantUserID, body.ID)
			assert.Equal(t, test.wantPAT, body.UseAccessToken)
		})
	}

	requiredRouter := gin.New()
	requiredRouter.GET("/required", UserAuth(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	requiredRequest := httptest.NewRequest(http.MethodGet, "/required", nil)
	requiredRequest.Header.Set("Authorization", "Bearer ordinary-unmatched-key")
	requiredResponse := httptest.NewRecorder()
	requiredRouter.ServeHTTP(requiredResponse, requiredRequest)
	assert.Equal(t, http.StatusUnauthorized, requiredResponse.Code, "required dashboard authentication must not adopt optional-auth fallback semantics")

	var patUserQueries int
	forcedCacheError := errors.New("forced PAT user cache lookup failure")
	const callbackName = "test:optional-auth-pat-user-cache-failure"
	require.NoError(t, model.DB.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Table != "users" {
			return
		}
		patUserQueries++
		if patUserQueries == 2 {
			tx.AddError(forcedCacheError)
		}
	}))
	cacheFailureRequest := httptest.NewRequest(http.MethodGet, "/optional", nil)
	cacheFailureRequest.Header.Set("Authorization", "Bearer optional.pat.with-dots")
	cacheFailureResponse := httptest.NewRecorder()
	router.ServeHTTP(cacheFailureResponse, cacheFailureRequest)
	model.DB.Callback().Query().Remove(callbackName)
	assert.Equal(t, http.StatusInternalServerError, cacheFailureResponse.Code)
	assert.Contains(t, cacheFailureResponse.Body.String(), "AUTH_INTERNAL_ERROR")

	sqlDB, err := model.DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	databaseFailureRequest := httptest.NewRequest(http.MethodGet, "/optional", nil)
	databaseFailureRequest.Header.Set("Authorization", "Bearer database-failure-key")
	databaseFailureResponse := httptest.NewRecorder()
	router.ServeHTTP(databaseFailureResponse, databaseFailureRequest)
	assert.Equal(t, http.StatusInternalServerError, databaseFailureResponse.Code)
	assert.Contains(t, databaseFailureResponse.Body.String(), "AUTH_INTERNAL_ERROR")
}

func TestAPIKeyFromWebSocketSubprotocol(t *testing.T) {
	tests := []struct {
		name      string
		protocols string
		wantKey   string
		wantOK    bool
	}{
		{
			name:      "responses protocol only",
			protocols: "responses",
			wantOK:    false,
		},
		{
			name:      "realtime protocol only",
			protocols: "realtime",
			wantOK:    false,
		},
		{
			name:      "responses with insecure key",
			protocols: "responses, openai-insecure-api-key.sk-test",
			wantKey:   "sk-test",
			wantOK:    true,
		},
		{
			name:      "realtime with beta and insecure key",
			protocols: "realtime, openai-insecure-api-key.sk-realtime, openai-beta.realtime-v1",
			wantKey:   "sk-realtime",
			wantOK:    true,
		},
		{
			name:      "empty insecure key",
			protocols: "responses, openai-insecure-api-key.",
			wantOK:    false,
		},
		{
			name:      "bare insecure marker is not a key",
			protocols: "openai-insecure-api-key",
			wantOK:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotKey, gotOK := apiKeyFromWebSocketSubprotocol(tt.protocols)
			assert.Equal(t, tt.wantOK, gotOK)
			assert.Equal(t, tt.wantKey, gotKey)
		})
	}
}

func TestApplyWebSocketSubprotocolAuthorizationDoesNotOverrideProtocolOnly(t *testing.T) {
	header := http.Header{}
	header.Set("Authorization", "Bearer sk-original")
	header.Set("Sec-WebSocket-Protocol", "responses")
	header.Add("Sec-WebSocket-Protocol", "openai-beta.realtime-v1")

	assert.False(t, applyWebSocketSubprotocolAuthorization(header))
	assert.Equal(t, "Bearer sk-original", header.Get("Authorization"))
}

func TestApplyWebSocketSubprotocolAuthorizationOverridesWithInsecureKey(t *testing.T) {
	header := http.Header{}
	header.Set("Authorization", "Bearer sk-original")
	header.Set("Sec-WebSocket-Protocol", "responses, openai-insecure-api-key.sk-from-protocol")

	assert.True(t, applyWebSocketSubprotocolAuthorization(header))
	assert.Equal(t, "Bearer sk-from-protocol", header.Get("Authorization"))
}

func TestApplyWebSocketSubprotocolAuthorizationReadsRepeatedHeaders(t *testing.T) {
	header := http.Header{}
	header.Set("Authorization", "Bearer sk-original")
	header.Add("Sec-WebSocket-Protocol", "responses")
	header.Add("Sec-WebSocket-Protocol", "openai-insecure-api-key.sk-later-field")

	assert.True(t, applyWebSocketSubprotocolAuthorization(header))
	assert.Equal(t, "Bearer sk-later-field", header.Get("Authorization"))
}

// setupOAuthRelayMiddlewareTest isolates model.DB on an in-memory database holding
// the tables the OAuth relay branch touches, restoring process globals on cleanup.
func setupOAuthRelayMiddlewareTest(t *testing.T) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	previousDB := model.DB
	previousRedis := common.RedisEnabled
	previousSecret := common.SessionSecret
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.OAuthClient{}, &model.OAuthUserGrant{}, &model.OAuthToken{}))
	model.DB = db
	common.RedisEnabled = false
	common.SessionSecret = "oauth-relay-test-secret"
	t.Cleanup(func() {
		model.DB = previousDB
		common.RedisEnabled = previousRedis
		common.SessionSecret = previousSecret
	})
}

func seedRelayUser(t *testing.T, id, status int) {
	t.Helper()
	suffix := fmt.Sprintf("%d", id)
	require.NoError(t, model.DB.Create(&model.User{
		Id: id, Username: "relay-owner-" + suffix, AffCode: "relay-owner-" + suffix,
		Group: "default", Status: status, Role: common.RoleCommonUser, Quota: 1000,
	}).Error)
}

func seedRelayToken(t *testing.T, plain string, userId int, scopes string) {
	t.Helper()
	seedRelayTokenWithClient(t, plain, userId, scopes, "cli_relay")
}

func seedRelayTokenWithClient(t *testing.T, plain string, userId int, scopes string, clientId string) {
	t.Helper()
	consentId := fmt.Sprintf("consent-%s-%d", clientId, userId)
	require.NoError(t, model.DB.Where("user_id = ? AND client_id = ?", userId, clientId).
		FirstOrCreate(&model.OAuthUserGrant{UserId: userId, ClientId: clientId, ConsentId: consentId, Scopes: "openid models.read models.invoke account.read"}).Error)
	rec := &model.OAuthToken{
		GrantId: "grant-" + plain, ConsentId: consentId, ClientId: clientId, UserId: userId, Scopes: scopes,
		AccessExpiresAt: time.Now().Add(time.Hour).Unix(), RefreshExpiresAt: time.Now().Add(time.Hour).Unix(),
	}
	rec.SetAccessToken(plain)
	require.NoError(t, rec.Insert())
}

func seedRelayClient(t *testing.T, clientId, name string) {
	t.Helper()
	require.NoError(t, model.DB.Create(&model.OAuthClient{
		ClientId: clientId, Name: name, Scopes: "openid models.read models.invoke account.read",
		RedirectUris: `["https://example.com/cb"]`, Status: model.OAuthClientStatusEnabled,
	}).Error)
}

func newRelayContext() (*gin.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	return c, rec
}

// TestOAuthRelayAuthDrawsUserWallet verifies the models.invoke branch makes the
// token-billing leg a no-op (token_id 0, unlimited, no model limit) so downstream
// billing draws only from the owner's wallet ("纯用户级" quota), and routes with
// the user's own group.
func TestOAuthRelayAuthDrawsUserWallet(t *testing.T) {
	setupOAuthRelayMiddlewareTest(t)
	seedRelayUser(t, 7, common.UserStatusEnabled)
	seedRelayClient(t, "cli_relay", "Relay App")
	seedRelayToken(t, "at_relay_ok", 7, "openid "+oauthserver.ScopeModelsInvoke)

	c, _ := newRelayContext()
	require.True(t, oauthRelayAuth(c, "at_relay_ok"))

	assert.Equal(t, 7, c.GetInt("id"))
	assert.Equal(t, 0, c.GetInt("token_id"), "token-billing leg must be a no-op (WHERE id=0)")
	assert.True(t, c.GetBool("token_unlimited_quota"), "pre-consume reservation must be skipped")
	assert.False(t, c.GetBool("token_model_limit_enabled"), "no per-token model limit under user-level quota")
	assert.Equal(t, "default", common.GetContextKeyString(c, constant.ContextKeyUsingGroup))
	assert.Equal(t, "default", common.GetContextKeyString(c, constant.ContextKeyUserGroup))
	assert.Equal(t, "Relay App", c.GetString("token_name"), "oauth relay must carry the app name for logs")
}

func TestOAuthRelayAuthRejectsMissingClient(t *testing.T) {
	setupOAuthRelayMiddlewareTest(t)
	seedRelayUser(t, 7, common.UserStatusEnabled)
	seedRelayTokenWithClient(t, "at_missing_client", 7, "openid "+oauthserver.ScopeModelsInvoke, "cli_missing")

	c, response := newRelayContext()
	require.False(t, oauthRelayAuth(c, "at_missing_client"))
	assert.Equal(t, http.StatusUnauthorized, response.Code)
	assert.Contains(t, response.Header().Get("WWW-Authenticate"), `error="invalid_token"`)
	assert.Zero(t, c.GetInt("id"))
}

func TestOAuthRelayAuthRejections(t *testing.T) {
	setupOAuthRelayMiddlewareTest(t)
	seedRelayUser(t, 7, common.UserStatusEnabled)
	seedRelayUser(t, 8, common.UserStatusDisabled)
	seedRelayClient(t, "cli_relay", "Relay App")
	seedRelayToken(t, "at_no_invoke", 7, "openid models.read")
	seedRelayToken(t, "at_disabled_owner", 8, "openid "+oauthserver.ScopeModelsInvoke)

	t.Run("without models.invoke is 403 insufficient_scope", func(t *testing.T) {
		c, rec := newRelayContext()
		require.False(t, oauthRelayAuth(c, "at_no_invoke"))
		assert.True(t, c.IsAborted())
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Contains(t, rec.Header().Get("WWW-Authenticate"), `error="insufficient_scope"`)
	})
	t.Run("unknown token is 401 invalid_token", func(t *testing.T) {
		c, rec := newRelayContext()
		require.False(t, oauthRelayAuth(c, "at_unknown"))
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Contains(t, rec.Header().Get("WWW-Authenticate"), `error="invalid_token"`)
	})
	t.Run("disabled owner is 403", func(t *testing.T) {
		c, rec := newRelayContext()
		require.False(t, oauthRelayAuth(c, "at_disabled_owner"))
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})
}

// A session whose account was disabled mid-flight must answer with the stable
// ban code so the dashboard can route to the account-state page, instead of an
// ordinary session-revoked response that would send the user back to the
// sign-in form.
func TestUserAuthReportsDisabledAccountWithBanCode(t *testing.T) {
	setupDashboardAuthMiddlewareTest(t)
	user := &model.User{
		Username: "banned-mid-session-user", Password: "unused", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AuthVersion: 1,
	}
	require.NoError(t, model.DB.Create(user).Error)
	bundle, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "agent")
	require.NoError(t, err)
	// Disable the account after the session was issued, keeping the session row
	// active: ValidateLoginSession consults the live user row and must report
	// the ban rather than an ordinary revocation.
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", user.Id).Update("status", common.UserStatusDisabled).Error)
	router := gin.New()
	router.GET("/protected", UserAuth(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer "+bundle.AccessToken)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	assert.Equal(t, http.StatusForbidden, response.Code)
	var body struct {
		Success bool   `json:"success"`
		Code    string `json:"code"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &body))
	assert.False(t, body.Success)
	assert.Equal(t, common.AuthErrorCodeUserDisabled, body.Code)
}

func setupTokenAuthLegalTest(t *testing.T) {
	t.Helper()
	previousDB := model.DB
	previousLogDB := model.LOG_DB
	previousType := common.MainDatabaseType()
	previousRedis := common.RedisEnabled
	// The pool must share one in-memory database across connections, otherwise
	// a second connection opens an empty schema.
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.AuditLog{}))
	model.DB = db
	model.LOG_DB = db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	model.InitColumnNames()
	common.RedisEnabled = false
	t.Cleanup(func() {
		model.DB = previousDB
		model.LOG_DB = previousLogDB
		common.SetMainDatabaseType(previousType)
		common.RedisEnabled = previousRedis
	})
}

func TestTokenAuthRequiresLegalConsentForCommonUsers(t *testing.T) {
	setupTokenAuthLegalTest(t)
	settings := system_setting.GetLegalSettings()
	original := *settings
	t.Cleanup(func() { *settings = original })
	settings.AgreementTemplateEnabled = true
	settings.EntityName = "MeowArch Inc."

	createUser := func(username, key string, role int) *model.User {
		user := &model.User{
			Username: username, Role: role, Status: common.UserStatusEnabled,
			Group: "default", AuthVersion: 1, AffCode: "legal-aff-" + username,
		}
		require.NoError(t, model.DB.Create(user).Error)
		require.NoError(t, model.DB.Create(&model.Token{
			UserId: user.Id, Key: key, Name: username, Status: common.TokenStatusEnabled,
			ExpiredTime: -1, UnlimitedQuota: true,
		}).Error)
		return user
	}
	commonUser := createUser("legal-common", "legalcommonkey", common.RoleCommonUser)
	createUser("legal-admin", "legaladminkey", common.RoleAdminUser)

	router := gin.New()
	router.POST("/v1/chat/completions", TokenAuth(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"id": c.GetInt("id")})
	})
	request := func(key string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		req.Header.Set("Authorization", "Bearer "+key)
		router.ServeHTTP(response, req)
		return response
	}

	blocked := request("legalcommonkey")
	assert.Equal(t, http.StatusForbidden, blocked.Code)
	assert.Contains(t, blocked.Body.String(), "LEGAL_AGREEMENT_REQUIRED")

	// Administrators are never asked for consent.
	allowedAdmin := request("legaladminkey")
	assert.Equal(t, http.StatusOK, allowedAdmin.Code)

	// Recording consent unblocks the user's existing key.
	setting := commonUser.GetSetting()
	updated, _ := settings.AcceptVersionRecords(setting, common.GetTimestamp())
	require.NoError(t, model.UpdateUserSetting(commonUser.Id, updated))
	allowed := request("legalcommonkey")
	assert.Equal(t, http.StatusOK, allowed.Code)

	// Publishing a new version blocks the key again until it is re-accepted.
	settings.EntityName = "MeowArch LLC"
	assert.Equal(t, http.StatusForbidden, request("legalcommonkey").Code)
}
