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

package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// OAuthAccountSummary deliberately excludes settings, identity bindings, payment
// customer identifiers and credentials, even when the owner is an administrator.
func OAuthAccountSummary(c *gin.Context) {
	var summary struct {
		Id           int    `json:"id"`
		Username     string `json:"username"`
		DisplayName  string `json:"display_name"`
		Group        string `json:"group"`
		Status       int    `json:"status"`
		UsedQuota    int    `json:"used_quota"`
		RequestCount int    `json:"request_count"`
	}
	if err := model.DB.Model(&model.User{}).
		Select("id", "username", "display_name", "group", "status", "used_quota", "request_count").
		Where("id = ?", c.GetInt("id")).First(&summary).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, summary)
}

// OAuthSubscriptionResetCards lists only owned cards, without disclosing the
// redeemable key or the administrator's issuance batch and recipient metadata.
func OAuthSubscriptionResetCards(c *gin.Context) {
	cards, err := model.ListUserSubscriptionResetCards(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	type cardSummary struct {
		Id     int    `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
		model.SubscriptionResetCardConfig
		ExpiredTime int64 `json:"expired_time"`
		UsedTime    int64 `json:"used_time"`
		CreatedTime int64 `json:"created_time"`
	}
	items := make([]cardSummary, 0, len(cards))
	for _, card := range cards {
		items = append(items, cardSummary{
			Id: card.Id, Name: card.Name, Status: card.Status,
			SubscriptionResetCardConfig: card.Config(),
			ExpiredTime:                 card.ExpiredTime, UsedTime: card.UsedTime, CreatedTime: card.CreatedTime,
		})
	}
	common.ApiSuccess(c, items)
}

// OAuthRedeemSubscriptionResetCard intentionally accepts only an owned card id.
// The dashboard handler also accepts ownerless redeem keys, which would extend
// this delegated asset scope beyond the owner's existing reset-card inventory.
func OAuthRedeemSubscriptionResetCard(c *gin.Context) {
	var req struct {
		CardId int     `json:"card_id"`
		Key    *string `json:"key"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.CardId <= 0 || req.Key != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	result, err := model.RedeemSubscriptionResetCard(c.GetInt("id"), req.CardId, "")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

// OAuthWalletBalance answers the wallet.read half that reports the owner's
// balance, for the OAuth-scoped API group (GET /oauth2/api/wallet). It is a
// deliberately slim alternative to GetSelf: the wallet.read scope grants a look
// at the quota balance only, so this returns just the remaining and used quota
// and never the identity, affiliate, payment-customer or setting fields GetSelf
// exposes. The top-up options half of wallet.read is served by GetTopUpInfo.
//
// The owner is taken from the request context (set by DashboardScopeAuth from the
// access token), never from a request parameter, so there is no cross-user path.
func OAuthWalletBalance(c *gin.Context) {
	userId := c.GetInt("id")
	remainQuota, err := model.GetUserQuota(userId, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	usedQuota, err := model.GetUserUsedQuota(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"quota":      remainQuota,
		"used_quota": usedQuota,
	})
}
