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

package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/pkg/oauthscope"
	"github.com/QuantumNous/new-api/service/oauthserver"

	"github.com/gin-gonic/gin"
)

// SetOAuthServerRouter registers new-api's public OAuth 2.0 / OpenID Connect
// authorization-server endpoints. They speak the OAuth wire format (not the
// dashboard JSON envelope) and are reached without a dashboard session, so the
// group carries its own CORS and rate limiting rather than inheriting the /api
// chain. Credential-sensitive endpoints (authorize, token, revoke) are rate
// limited; discovery, JWKS, and userinfo are not (the first two are
// cacheable and userinfo already requires a valid bearer token).
func SetOAuthServerRouter(router *gin.Engine) {
	oauthRouter := router.Group("")
	oauthRouter.Use(middleware.CORS())
	oauthRouter.Use(middleware.RouteTag("oauth-server"))
	{
		oauthRouter.GET("/.well-known/openid-configuration", controller.OAuthDiscovery)
		oauthRouter.GET("/oauth2/jwks", controller.OAuthJWKS)
		oauthRouter.GET("/oauth2/authorize", middleware.CriticalRateLimit(), controller.OAuthAuthorize)
		oauthRouter.POST("/oauth2/token", middleware.CriticalRateLimit(), controller.OAuthToken)
		oauthRouter.GET("/oauth2/userinfo", controller.OAuthUserInfo)
		oauthRouter.POST("/oauth2/userinfo", controller.OAuthUserInfo)
		oauthRouter.POST("/oauth2/revoke", middleware.CriticalRateLimit(), controller.OAuthRevoke)
	}

	setOAuthScopedAPIRouter(router)
}

// setOAuthScopedAPIRouter mounts the OAuth-scoped business API under /oauth2/api.
// Unlike the /api dashboard group (session/PAT auth via middleware.UserAuth), each
// sub-group here is guarded by oauthscope.DashboardScopeAuth(<scope>): it resolves
// the bearer access token to its resource owner, enforces the required scope (and,
// for sensitive scopes, that the issuing client is admin-marked Trusted), and
// writes the same request-context keys a dashboard session would. The existing
// handlers use only the token owner's context id, with small projections where
// dashboard responses would expose credentials or unrelated account data.
// Trusted permits sensitive scopes; it never adds administrator or cross-user
// authority. Identity claims remain on /oauth2/userinfo.
func setOAuthScopedAPIRouter(router *gin.Engine) {
	api := router.Group("/oauth2/api")
	api.Use(middleware.CORS())
	api.Use(middleware.RouteTag("oauth-server-api"))
	api.Use(middleware.DisableCache())

	accountRead := api.Group("")
	accountRead.Use(oauthscope.DashboardScopeAuth(oauthserver.ScopeAccountRead))
	{
		accountRead.GET("/account", controller.OAuthAccountSummary)
		accountRead.GET("/usage", controller.GetHarnessUsage)
		accountRead.GET("/logs", controller.GetUserLogs)
		accountRead.GET("/subscriptions", controller.GetSubscriptionSelf)
		accountRead.GET("/checkin", controller.GetCheckinStatus)
	}

	walletRead := api.Group("")
	walletRead.Use(oauthscope.DashboardScopeAuth(oauthserver.ScopeWalletRead))
	{
		walletRead.GET("/wallet", controller.OAuthWalletBalance)
		walletRead.GET("/wallet/topup-options", controller.GetTopUpInfo)
		walletRead.GET("/wallet/topups", controller.GetUserTopUps)
		walletRead.GET("/subscriptions/plans", controller.GetSubscriptionPlans)
	}

	// Sensitive writes retain dashboard payment/anti-bot checks and are also
	// limited per owner, so issuing more access tokens cannot evade throttling.
	walletWrite := api.Group("")
	walletWrite.Use(oauthscope.DashboardScopeAuth(oauthserver.ScopeWalletWrite))
	walletWrite.Use(middleware.CriticalRateLimit(), middleware.UserCriticalRateLimit("wallet-write"))
	{
		walletWrite.POST("/wallet/topup", controller.RequestEpay)
		walletWrite.POST("/wallet/redeem", controller.TopUp)
		walletWrite.POST("/wallet/amount", controller.RequestAmount)
		walletWrite.POST("/wallet/stripe/amount", controller.RequestStripeAmount)
		walletWrite.POST("/wallet/stripe/pay", controller.RequestStripePay)
		walletWrite.POST("/wallet/creem/pay", controller.RequestCreemPay)
		walletWrite.POST("/wallet/waffo/amount", controller.RequestWaffoAmount)
		walletWrite.POST("/wallet/waffo/pay", controller.RequestWaffoPay)
		walletWrite.POST("/wallet/waffo-pancake/amount", controller.RequestWaffoPancakeAmount)
		walletWrite.POST("/wallet/waffo-pancake/pay", controller.RequestWaffoPancakePay)
		walletWrite.POST("/checkin", middleware.TurnstileCheck(), controller.DoCheckin)
		walletWrite.POST("/subscriptions/epay/pay", controller.SubscriptionRequestEpay)
		walletWrite.POST("/subscriptions/stripe/pay", controller.SubscriptionRequestStripePay)
		walletWrite.POST("/subscriptions/creem/pay", controller.SubscriptionRequestCreemPay)
		walletWrite.POST("/subscriptions/waffo-pancake/pay", controller.SubscriptionRequestWaffoPancakePay)
	}

	assets := api.Group("")
	assets.Use(oauthscope.DashboardScopeAuth(oauthserver.ScopeAssetsManage))
	{
		assets.GET("/subscriptions/reset-cards", controller.OAuthSubscriptionResetCards)
		assets.POST("/wallet/aff-transfer", middleware.CriticalRateLimit(), middleware.UserCriticalRateLimit("aff-transfer"), controller.TransferAffQuota)
		assetWrites := assets.Group("")
		assetWrites.Use(middleware.CriticalRateLimit(), middleware.UserCriticalRateLimit("assets-manage"))
		assetWrites.POST("/subscriptions/balance/pay", controller.SubscriptionRequestBalancePay)
		assetWrites.PUT("/subscriptions/preference", controller.UpdateSubscriptionPreference)
		assetWrites.POST("/subscriptions/reset-cards/redeem", controller.OAuthRedeemSubscriptionResetCard)
	}

	// apikeys.manage (sensitive) — full CRUD over the owner's relay API keys.
	// TokenOperationAudit records the same security-audit entries as the dashboard
	// token group (its switch recognizes these /oauth2/api/tokens paths).
	tokens := api.Group("/tokens")
	tokens.Use(oauthscope.DashboardScopeAuth(oauthserver.ScopeAPIKeysManage))
	tokens.Use(middleware.TokenOperationAudit())
	{
		tokens.GET("", controller.GetAllTokens)
		tokens.GET("/search", middleware.SearchRateLimit(), controller.SearchTokens)
		tokens.GET("/auto-groups", controller.GetTokenAutoGroups)
		tokens.GET("/:id", controller.GetToken)
		tokens.POST("/:id/key", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.GetTokenKey)
		tokens.POST("", controller.AddToken)
		tokens.PUT("", controller.UpdateToken)
		tokens.DELETE("/:id", controller.DeleteToken)
		tokens.POST("/batch", controller.DeleteTokenBatch)
		tokens.POST("/batch/keys", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.GetTokenKeysBatch)
	}

	// models.read — the groups, models and pricing available to the owner. This
	// group has no :id path parameter, so GetUserModels (which prefers c.Param("id")
	// when present) resolves to the token owner from context. DashboardListModels is
	// intentionally excluded: it returns the deployment-wide channel/model topology,
	// which exceeds a per-owner read scope.
	modelsRead := api.Group("")
	modelsRead.Use(oauthscope.DashboardScopeAuth(oauthserver.ScopeModelsRead))
	{
		modelsRead.GET("/models", controller.GetUserModels)
		modelsRead.GET("/groups", controller.GetUserGroups)
		modelsRead.GET("/pricing", controller.GetPricing)
	}
}
