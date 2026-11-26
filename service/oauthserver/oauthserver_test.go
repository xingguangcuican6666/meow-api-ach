/*
Copyright (C) 2023-2026 xingguangcuican6666

This file is part of new-api, which is licensed under the GNU Affero General
Public License v3.0. Original project: https://github.com/QuantumNous/new-api

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.
*/

package oauthserver

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/QuantumNous/new-api/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidChallengeMethod(t *testing.T) {
	// Only S256 is accepted; plain and empty are rejected (RFC 7636 §7.2).
	assert.True(t, ValidChallengeMethod(PKCEMethodS256))
	assert.False(t, ValidChallengeMethod("plain"))
	assert.False(t, ValidChallengeMethod(""))
}

func TestVerifyCodeChallenge(t *testing.T) {
	// RFC 7636 Appendix B worked example: challenge = BASE64URL(SHA256(verifier)).
	const (
		verifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
		challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	)
	assert.True(t, VerifyCodeChallenge(verifier, challenge))
	assert.False(t, VerifyCodeChallenge(verifier+"tampered", challenge))
	assert.False(t, VerifyCodeChallenge("", challenge))
	assert.False(t, VerifyCodeChallenge(verifier, ""))
}

func TestParseScopes(t *testing.T) {
	// De-duplicates on first-seen order, dropping empty/whitespace tokens.
	assert.Equal(t, []string{"openid", "profile", "email"}, ParseScopes("openid profile email"))
	assert.Equal(t, []string{"openid", "profile"}, ParseScopes("  openid   profile  openid "))
	assert.Empty(t, ParseScopes("   "))
	assert.Empty(t, ParseScopes(""))
}

func TestScopesSubsetAndSupport(t *testing.T) {
	allow := []string{"openid", "profile", "email"}
	assert.True(t, ScopesSubset([]string{"openid", "email"}, allow))
	assert.True(t, ScopesSubset(nil, allow))
	assert.False(t, ScopesSubset([]string{"openid", "groups"}, allow))

	assert.True(t, IsSupportedScope("openid"))
	assert.True(t, IsSupportedScope("groups"))
	assert.False(t, IsSupportedScope("payments"))

	assert.Equal(t, []string{"openid", "email"}, FilterSupported([]string{"openid", "payments", "email"}))
	assert.Empty(t, FilterSupported([]string{"payments"}))
}

func TestNormalizeScopeString(t *testing.T) {
	assert.Equal(t, "openid profile", NormalizeScopeString("  openid   openid profile "))
	assert.Equal(t, "", NormalizeScopeString("   "))
}

func TestClaimsForScopes(t *testing.T) {
	user := &model.User{
		Username:    "alice",
		DisplayName: "Alice Example",
		Email:       "alice@example.com",
		Role:        10,
		Group:       "default",
		Groups:      "vip,staff",
	}

	claims := ClaimsForScopes(user, []string{"profile", "email", "groups"})
	assert.Equal(t, "alice", claims["preferred_username"])
	assert.Equal(t, "Alice Example", claims["name"])
	assert.Equal(t, "alice@example.com", claims["email"])
	assert.Equal(t, true, claims["email_verified"])
	assert.Equal(t, 10, claims["role"])
	// Primary group plus extra groups, de-duplicated and sorted.
	assert.Equal(t, []string{"default", "staff", "vip"}, claims["groups"])

	// The openid scope alone produces no identity claims here (sub is added by
	// the ID-token/userinfo assembler, not by ClaimsForScopes).
	assert.Empty(t, ClaimsForScopes(user, []string{"openid"}))
	assert.Empty(t, ClaimsForScopes(user, nil))

	// DisplayName falls back to username; an empty email yields no email claim.
	minimal := &model.User{Username: "bob"}
	c2 := ClaimsForScopes(minimal, []string{"profile", "email"})
	assert.Equal(t, "bob", c2["name"])
	_, hasEmail := c2["email"]
	assert.False(t, hasEmail)
	_, hasVerified := c2["email_verified"]
	assert.False(t, hasVerified)
}

func TestMetadataDerivesEndpoints(t *testing.T) {
	const issuer = "https://id.example.com"
	meta := Metadata(issuer)
	assert.Equal(t, issuer, meta["issuer"])
	assert.Equal(t, issuer+"/oauth2/authorize", meta["authorization_endpoint"])
	assert.Equal(t, issuer+"/oauth2/token", meta["token_endpoint"])
	assert.Equal(t, issuer+"/oauth2/userinfo", meta["userinfo_endpoint"])
	assert.Equal(t, issuer+"/oauth2/jwks", meta["jwks_uri"])
	assert.Equal(t, issuer+"/oauth2/revoke", meta["revocation_endpoint"])
	assert.Equal(t, []string{"code"}, meta["response_types_supported"])
	assert.Equal(t, []string{"authorization_code", "refresh_token"}, meta["grant_types_supported"])
	assert.Equal(t, []string{PKCEMethodS256}, meta["code_challenge_methods_supported"])
	require.Contains(t, meta, "scopes_supported")
	assert.Contains(t, meta["scopes_supported"], ScopeOpenID)
}

func TestBusinessScopeCatalog(t *testing.T) {
	for _, name := range []string{ScopeWalletWrite, ScopeAssetsManage, ScopeAPIKeysManage} {
		scope, ok := LookupScope(name)
		require.Truef(t, ok, "%s must be in the scope catalog", name)
		assert.Truef(t, scope.Sensitive, "%s must be marked sensitive", name)
		assert.Falsef(t, scope.OIDC, "%s is not an OIDC scope", name)
	}

	for _, name := range []string{ScopeAccountRead, ScopeWalletRead, ScopeModelsRead, ScopeModelsInvoke} {
		scope, ok := LookupScope(name)
		require.Truef(t, ok, "%s must be in the scope catalog", name)
		assert.Falsef(t, scope.Sensitive, "%s must not be sensitive", name)
		assert.Falsef(t, scope.OIDC, "%s is not an OIDC scope", name)
	}

	assert.ElementsMatch(t, []string{ScopeWalletWrite, ScopeAssetsManage, ScopeAPIKeysManage}, SensitiveScopeNames())
	assert.True(t, ContainsSensitiveScope([]string{ScopeOpenID, ScopeAssetsManage}))
	assert.False(t, ContainsSensitiveScope([]string{ScopeOpenID, ScopeAccountRead, ScopeWalletRead, ScopeModelsInvoke}))

	_, ok := LookupScope("wallet.topup")
	assert.False(t, ok, "the previous wallet.topup scope must be gone from the catalog")
	_, ok = LookupScope("api_keys")
	assert.False(t, ok, "the api_keys scope must be gone from the catalog")
	user := &model.User{Username: "carol", Email: "carol@example.com"}
	assert.Empty(t, ClaimsForScopes(user, []string{ScopeAccountRead, ScopeWalletRead, ScopeWalletWrite, ScopeAssetsManage, ScopeAPIKeysManage, ScopeModelsRead, ScopeModelsInvoke}))
}

func withOAuthLifecycleDB(t *testing.T, run func(*testing.T, *gorm.DB, *model.OAuthClient)) {
	t.Helper()
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(filepath.Join(t.TempDir(), "oauth.db") + "?" + common.SQLitePragmaQuery)
			case "mysql":
				if os.Getenv("TEST_MYSQL_DSN") == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(os.Getenv("TEST_MYSQL_DSN"))
			case "postgres":
				if os.Getenv("TEST_POSTGRES_DSN") == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(os.Getenv("TEST_POSTGRES_DSN"))
			}
			db, err := gorm.Open(driver, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			previousDB, previousType := model.DB, common.MainDatabaseType()
			previousSettings := *system_setting.GetOAuthServerSettings()
			previousOptions := common.OptionMap
			common.OptionMap = make(map[string]string)
			t.Cleanup(func() {
				*system_setting.GetOAuthServerSettings() = previousSettings
				common.OptionMap = previousOptions
			})
			model.DB = db
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			t.Cleanup(func() { model.DB = previousDB; common.SetMainDatabaseType(previousType); _ = sqlDB.Close() })
			tables := []any{&model.OAuthToken{}, &model.OAuthUserGrant{}, &model.AuthFlow{}, &model.OAuthClient{}, &model.User{}, &model.Option{}, &model.Token{}}
			require.NoError(t, db.Migrator().DropTable(tables...))
			require.NoError(t, db.AutoMigrate(tables...))
			t.Cleanup(func() { _ = db.Migrator().DropTable(tables...) })
			require.NoError(t, db.Create(&model.User{Id: 1, Username: "owner", AffCode: "owner", Status: common.UserStatusEnabled}).Error)
			require.NoError(t, db.Create(&model.User{Id: 2, Username: "other", AffCode: "other", Status: common.UserStatusEnabled}).Error)
			client := &model.OAuthClient{ClientId: "cli_lifecycle", Name: "Lifecycle", Scopes: "account.read wallet.read wallet.write assets.manage models.invoke", RedirectUris: `["https://client.example/callback"]`, IsPublic: true, Trusted: true, Status: model.OAuthClientStatusEnabled}
			require.NoError(t, client.Insert())
			run(t, db, client)
		})
	}
}

const lifecycleVerifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"

func lifecyclePending(t *testing.T, client *model.OAuthClient, scopes []string) string {
	t.Helper()
	request, err := StorePendingAuthorize(PendingAuthorize{ResponseType: "code", ClientId: client.ClientId, RedirectUri: "https://client.example/callback", Scopes: scopes, CodeChallenge: "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", CodeChallengeMethod: PKCEMethodS256}, 120)
	require.NoError(t, err)
	return request
}

func lifecycleTokens(t *testing.T, client *model.OAuthClient) *IssuedTokens {
	t.Helper()
	request := lifecyclePending(t, client, []string{ScopeAccountRead, ScopeWalletRead})
	_, err := LoadConsentContext(request, 1)
	require.NoError(t, err)
	_, code, err := ApproveConsent(request, 1)
	require.NoError(t, err)
	issued, err := ExchangeAuthorizationCode(client, code, "https://client.example/callback", lifecycleVerifier)
	require.NoError(t, err)
	return issued
}

func TestOAuthRefreshLifecycle(t *testing.T) {
	withOAuthLifecycleDB(t, func(t *testing.T, db *gorm.DB, client *model.OAuthClient) {
		issued := lifecycleTokens(t, client)
		var original model.OAuthToken
		require.NoError(t, db.First(&original).Error)
		wrong := *client
		wrong.Id = 0
		wrong.ClientId = "cli_other"
		require.NoError(t, wrong.Insert())
		_, err := RefreshGrant(&wrong, issued.RefreshToken, nil)
		assert.ErrorIs(t, err, model.ErrOAuthTokenNotFound)
		_, err = ResolveAccessToken(issued.AccessToken)
		require.NoError(t, err, "错误客户端不得消费或撤销令牌")
		for _, empty := range []string{"", "   "} {
			_, err = RefreshGrant(client, issued.RefreshToken, &empty)
			assert.ErrorIs(t, err, ErrRefreshScopeInvalid)
		}
		inherited, err := RefreshGrant(client, issued.RefreshToken, nil)
		require.NoError(t, err)
		assert.Equal(t, issued.Scope, inherited.Scope)
		rotatedRefresh := inherited.RefreshToken
		expanded := "account.read models.invoke"
		_, err = RefreshGrant(client, rotatedRefresh, &expanded)
		assert.ErrorIs(t, err, ErrRefreshScopeInvalid)
		narrowed := ScopeAccountRead
		next, err := RefreshGrant(client, rotatedRefresh, &narrowed)
		require.NoError(t, err)
		assert.Equal(t, ScopeAccountRead, next.Scope)
		var successor model.OAuthToken
		require.NoError(t, db.Order("id desc").First(&successor).Error)
		assert.Equal(t, original.RefreshExpiresAt, successor.RefreshExpiresAt)
		assert.Equal(t, original.AuthTime, successor.AuthTime)
		assert.Equal(t, original.ConsentId, successor.ConsentId)
		_, err = RefreshGrant(client, next.RefreshToken, &expanded)
		assert.ErrorIs(t, err, ErrRefreshScopeInvalid)
		_, err = RefreshGrant(client, issued.RefreshToken, nil)
		assert.ErrorIs(t, err, model.ErrOAuthRefreshReused)
		_, err = ResolveAccessToken(next.AccessToken)
		assert.ErrorIs(t, err, model.ErrOAuthTokenNotFound, "重放撤销必须实际提交")
	})
}

func TestOAuthConsentBindingAndCodeAtomicity(t *testing.T) {
	withOAuthLifecycleDB(t, func(t *testing.T, db *gorm.DB, client *model.OAuthClient) {
		request := lifecyclePending(t, client, []string{ScopeAccountRead, ScopeWalletRead})
		_, err := LoadConsentContext(request, 1)
		require.NoError(t, err)
		_, _, err = ApproveConsent(request, 2)
		assert.ErrorIs(t, err, ErrAuthorizeRequestInvalid)
		_, code, err := ApproveConsent(request, 1)
		require.NoError(t, err)
		grant, err := model.GetOAuthUserGrant(1, client.ClientId)
		require.NoError(t, err)
		subset := lifecyclePending(t, client, []string{ScopeAccountRead})
		context, err := LoadConsentContext(subset, 1)
		require.NoError(t, err)
		assert.True(t, context.AlreadyAuthorized)
		_, _, err = ApproveConsent(subset, 1)
		require.NoError(t, err)
		after, err := model.GetOAuthUserGrant(1, client.ClientId)
		require.NoError(t, err)
		assert.Equal(t, grant.ConsentId, after.ConsentId)
		assert.Equal(t, grant.Scopes, after.Scopes)
		_, err = ExchangeAuthorizationCode(client, code, "https://client.example/wrong", lifecycleVerifier)
		assert.ErrorIs(t, err, ErrAuthorizeRequestInvalid)
		_, err = ExchangeAuthorizationCode(client, code, "https://client.example/callback", "wrong")
		assert.ErrorIs(t, err, ErrAuthorizeRequestInvalid)
		issued, err := ExchangeAuthorizationCode(client, code, "https://client.example/callback", lifecycleVerifier)
		require.NoError(t, err)
		stale := lifecyclePending(t, client, []string{ScopeAccountRead})
		_, err = LoadConsentContext(stale, 1)
		require.NoError(t, err)
		_, staleCode, err := ApproveConsent(stale, 1)
		require.NoError(t, err)
		require.NoError(t, model.DeleteOAuthUserGrant(1, client.ClientId))
		_ = lifecycleTokens(t, client)
		_, err = ExchangeAuthorizationCode(client, staleCode, "https://client.example/callback", lifecycleVerifier)
		assert.ErrorIs(t, err, ErrAuthorizeRequestInvalid)
		_, err = ResolveAccessToken(issued.AccessToken)
		assert.Error(t, err, "重新授权不得复活旧令牌")
	})
}

func TestOAuthAuthorizationCodeReplayAndRollback(t *testing.T) {
	withOAuthLifecycleDB(t, func(t *testing.T, db *gorm.DB, client *model.OAuthClient) {
		request := lifecyclePending(t, client, []string{ScopeAccountRead, ScopeWalletRead})
		_, err := LoadConsentContext(request, 1)
		require.NoError(t, err)
		_, code, err := ApproveConsent(request, 1)
		require.NoError(t, err)
		const callback = "test:oauth_code_insert_failure"
		require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
			if tx.Statement.Table == "oauth_tokens" {
				tx.AddError(fmt.Errorf("injected code token insert failure"))
			}
		}))
		_, err = ExchangeAuthorizationCode(client, code, "https://client.example/callback", lifecycleVerifier)
		require.ErrorContains(t, err, "injected code token insert failure")
		require.NoError(t, db.Callback().Create().Remove(callback))
		issued, err := ExchangeAuthorizationCode(client, code, "https://client.example/callback", lifecycleVerifier)
		require.NoError(t, err, "签发失败必须回滚授权码消费")
		next, err := RefreshGrant(client, issued.RefreshToken, nil)
		require.NoError(t, err)
		independent := lifecycleTokens(t, client)

		wrong := *client
		wrong.Id = 0
		wrong.ClientId = "cli_replay_other"
		require.NoError(t, wrong.Insert())
		for _, attempt := range []struct {
			client   *model.OAuthClient
			redirect string
			verifier string
		}{
			{&wrong, "https://client.example/callback", lifecycleVerifier},
			{client, "https://client.example/wrong", lifecycleVerifier},
			{client, "https://client.example/callback", "wrong"},
		} {
			_, err = ExchangeAuthorizationCode(attempt.client, code, attempt.redirect, attempt.verifier)
			assert.ErrorIs(t, err, ErrAuthorizeRequestInvalid)
			_, err = ResolveAccessToken(next.AccessToken)
			require.NoError(t, err, "无效重放不得撤销合法令牌")
		}

		_, err = ExchangeAuthorizationCode(client, code, "https://client.example/callback", lifecycleVerifier)
		assert.ErrorIs(t, err, ErrAuthorizeRequestInvalid)
		_, err = ResolveAccessToken(next.AccessToken)
		assert.ErrorIs(t, err, model.ErrOAuthTokenNotFound, "有效授权码重放必须提交关联刷新族撤销")
		_, err = RefreshGrant(client, next.RefreshToken, nil)
		assert.ErrorIs(t, err, model.ErrOAuthRefreshReused)
		_, err = ResolveAccessToken(independent.AccessToken)
		require.NoError(t, err, "重放只撤销该授权码签发的刷新族")
	})
}

func TestOAuthConcurrentRefreshAndRollback(t *testing.T) {
	withOAuthLifecycleDB(t, func(t *testing.T, db *gorm.DB, client *model.OAuthClient) {
		issued := lifecycleTokens(t, client)
		const callback = "test:oauth_insert_failure"
		require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
			if tx.Statement.Table == "oauth_tokens" {
				tx.AddError(fmt.Errorf("injected token insert failure"))
			}
		}))
		_, err := RefreshGrant(client, issued.RefreshToken, nil)
		require.ErrorContains(t, err, "injected token insert failure")
		require.NoError(t, db.Callback().Create().Remove(callback))
		_, err = ResolveAccessToken(issued.AccessToken)
		require.NoError(t, err, "写入失败不得消费原令牌")
		var wg sync.WaitGroup
		results := make(chan error, 2)
		for range 2 {
			wg.Go(func() { _, err := RefreshGrant(client, issued.RefreshToken, nil); results <- err })
		}
		wg.Wait()
		close(results)
		successes, replays := 0, 0
		for err := range results {
			if err == nil {
				successes++
			} else {
				assert.ErrorIs(t, err, model.ErrOAuthRefreshReused)
				replays++
			}
		}
		assert.Equal(t, 1, successes)
		assert.Equal(t, 1, replays)
		var active int64
		require.NoError(t, db.Model(&model.OAuthToken{}).Where("revoked = ?", false).Count(&active).Error)
		assert.Zero(t, active)
	})
}
