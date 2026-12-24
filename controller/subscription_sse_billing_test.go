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
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// newSubscriptionSSEUpstream answers chat completions with a minimal SSE stream
// whose final chunk carries usage, so the relay settles real billing.
func newSubscriptionSSEUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		for _, event := range []string{
			`data: {"id":"chatcmpl-sub","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"ok"},"finish_reason":null}]}` + "\n\n",
			`data: {"id":"chatcmpl-sub","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":1000,"completion_tokens":100,"total_tokens":1100}}` + "\n\n",
			"data: [DONE]\n\n",
		} {
			_, _ = io.WriteString(w, event)
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// TestSubscriptionSSEBillingPreferences drives a real SSE relay for every
// subscription type / billing preference pair and records which account the
// request charges. It pins the free-subscription routing the billing session
// promises: a free (administrator-granted) subscription never pays a paid
// model, subscription_first falls back to the wallet, subscription_only is
// rejected, and a paid subscription funds both preferences.
func TestSubscriptionSSEBillingPreferences(t *testing.T) {
	require.NoError(t, i18n.Init())
	previousQuota := common.QuotaPerUnit
	previousLogs := common.LogConsumeEnabled
	previousBatch := common.BatchUpdateEnabled
	common.QuotaPerUnit, common.LogConsumeEnabled, common.BatchUpdateEnabled = 500000, false, false
	t.Cleanup(func() {
		common.QuotaPerUnit, common.LogConsumeEnabled, common.BatchUpdateEnabled = previousQuota, previousLogs, previousBatch
	})
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })
	previousGroupRatio := ratio_setting.GroupRatio2JSONString()
	t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousGroupRatio)) })
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1}`))
	previousMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(previousMode) })
	previousAffinity := *operation_setting.GetChannelAffinitySetting()
	t.Cleanup(func() { *operation_setting.GetChannelAffinitySetting() = previousAffinity })
	operation_setting.GetChannelAffinitySetting().Rules = nil

	db := modelManagementDB(t, "sqlite", "")
	// modelManagementDB clears every ratio map; price the models afterwards.
	require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{"sub-sse-model":1,"sub-sse-free":0}`))
	require.NoError(t, db.AutoMigrate(
		&model.Token{}, &model.SubscriptionPlan{}, &model.UserSubscription{},
		&model.SubscriptionPreConsumeRecord{},
	))

	upstream := newSubscriptionSSEUpstream(t)
	engine := gin.New()
	engine.POST("/v1/chat/completions", middleware.TokenAuth(), middleware.Distribute(), func(c *gin.Context) {
		Relay(c, types.RelayFormatOpenAI)
	})

	for index, tc := range []struct {
		name          string
		model         string
		subType       string
		preference    string
		wantStatus    int
		wantWallet    bool
		wantNoCharge  bool
	}{
		{name: "free_subscription_first_paid_model", model: "sub-sse-model", subType: model.SubscriptionTypeFree, preference: "subscription_first", wantStatus: http.StatusOK, wantWallet: true},
		{name: "free_subscription_only_paid_model", model: "sub-sse-model", subType: model.SubscriptionTypeFree, preference: "subscription_only", wantStatus: http.StatusForbidden},
		{name: "paid_subscription_first_paid_model", model: "sub-sse-model", subType: model.SubscriptionTypePaid, preference: "subscription_first", wantStatus: http.StatusOK},
		{name: "paid_subscription_only_paid_model", model: "sub-sse-model", subType: model.SubscriptionTypePaid, preference: "subscription_only", wantStatus: http.StatusOK},
		{name: "free_subscription_first_free_model", model: "sub-sse-free", subType: model.SubscriptionTypeFree, preference: "subscription_first", wantStatus: http.StatusOK, wantNoCharge: true},
		{name: "free_subscription_only_free_model", model: "sub-sse-free", subType: model.SubscriptionTypeFree, preference: "subscription_only", wantStatus: http.StatusOK, wantNoCharge: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, db.Where("1 = 1").Delete(&model.Ability{}).Error)
			require.NoError(t, db.Where("1 = 1").Delete(&model.Channel{}).Error)
			channel := &model.Channel{
				Id: 9200 + index, Name: fmt.Sprintf("sub-sse-%d", index), Type: constant.ChannelTypeOpenAI,
				Key: "test-key", Status: common.ChannelStatusEnabled, Models: tc.model, Group: "default",
				Priority: common.GetPointer(int64(0)), BaseURL: common.GetPointer(upstream.URL),
			}
			require.NoError(t, db.Create(channel).Error)
			require.NoError(t, channel.AddAbilities(db))
			model.InitChannelCache()

			setting := fmt.Sprintf(`{"billing_preference":%q}`, tc.preference)
			user := &model.User{
				Username: fmt.Sprintf("sub-sse-user-%d", index), AffCode: fmt.Sprintf("sub-sse-aff-%d", index),
				Status: common.UserStatusEnabled, Group: "default", Quota: 2_000_000, AuthVersion: 1, Setting: setting,
			}
			require.NoError(t, db.Create(user).Error)
			token := &model.Token{
				UserId: user.Id, Key: fmt.Sprintf("subssetoken%d", index),
				Status: common.TokenStatusEnabled, ExpiredTime: -1, RemainQuota: 500_000, Group: "default",
			}
			require.NoError(t, db.Create(token).Error)

			plan := &model.SubscriptionPlan{
				Title: fmt.Sprintf("sub-sse-plan-%d", index), DurationUnit: model.SubscriptionDurationMonth, DurationValue: 1,
				TotalAmount: 100_000, QuotaResetPeriod: model.SubscriptionResetNever,
			}
			require.NoError(t, db.Create(plan).Error)
			now := time.Now().Unix()
			sub := &model.UserSubscription{
				UserId: user.Id, PlanId: plan.Id, AmountTotal: plan.TotalAmount,
				StartTime: now - 60, EndTime: now + 86400, Status: "active",
				AllowWalletOverflow: false, Type: tc.subType,
			}
			require.NoError(t, db.Create(sub).Error)

			body := fmt.Sprintf(`{"model":%q,"max_tokens":32,"stream":true,"messages":[{"role":"user","content":"hello"}]}`, tc.model)
			request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Authorization", "Bearer sk-"+token.Key)
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, request)

			require.Equal(t, tc.wantStatus, recorder.Code, recorder.Body.String())

			var storedUser model.User
			require.NoError(t, db.First(&storedUser, user.Id).Error)
			var storedSub model.UserSubscription
			require.NoError(t, db.First(&storedSub, sub.Id).Error)
			var storedToken model.Token
			require.NoError(t, db.First(&storedToken, token.Id).Error)
			t.Logf("status=%d wallet=%d->%d subscription_used=%d token=%d->%d",
				recorder.Code, user.Quota, storedUser.Quota, storedSub.AmountUsed, token.RemainQuota, storedToken.RemainQuota)

			if tc.wantStatus != http.StatusOK {
				require.EqualValues(t, user.Quota, storedUser.Quota, "a rejected request must not debit the wallet")
				require.EqualValues(t, 0, storedSub.AmountUsed, "a rejected request must not debit the subscription")
				return
			}
			if tc.wantNoCharge {
				require.EqualValues(t, user.Quota, storedUser.Quota, "a free model must not debit the wallet")
				require.EqualValues(t, 0, storedSub.AmountUsed, "a free model must not leave a subscription charge")
				return
			}
			if tc.wantWallet {
				require.Less(t, storedUser.Quota, user.Quota, "the wallet funds the paid model")
				require.EqualValues(t, 0, storedSub.AmountUsed, "the free subscription must not fund a paid model")
				return
			}
			require.EqualValues(t, user.Quota, storedUser.Quota, "the paid subscription funds the request, not the wallet")
			require.Greater(t, storedSub.AmountUsed, int64(0), "the paid subscription is charged")
		})
	}
}
