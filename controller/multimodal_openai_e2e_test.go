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
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	relaydto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// multimodalFallbackOpenAIUpstream is a fake OpenAI upstream that records every
// request body and answers with a minimal chat-completions SSE stream.
type multimodalFallbackOpenAIUpstream struct {
	server *httptest.Server
	mu     sync.Mutex
	bodies []string
}

func newMultimodalFallbackOpenAIUpstream(t *testing.T, modelName string) *multimodalFallbackOpenAIUpstream {
	t.Helper()
	upstream := &multimodalFallbackOpenAIUpstream{}
	upstream.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		upstream.mu.Lock()
		upstream.bodies = append(upstream.bodies, string(body))
		upstream.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range []string{
			fmt.Sprintf(`data: {"id":"chatcmpl-fake","object":"chat.completion.chunk","model":%q,"choices":[{"index":0,"delta":{"role":"assistant","content":"ok"},"finish_reason":null}]}`+"\n\n", modelName),
			`data: {"id":"chatcmpl-fake","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":8,"completion_tokens":1,"total_tokens":9}}` + "\n\n",
			"data: [DONE]\n\n",
		} {
			_, _ = io.WriteString(w, event)
		}
	}))
	t.Cleanup(upstream.server.Close)
	return upstream
}

func (u *multimodalFallbackOpenAIUpstream) recorded() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.bodies...)
}

func (u *multimodalFallbackOpenAIUpstream) reset() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.bodies = nil
}

func openAIMultimodalChannel(t *testing.T, db *gorm.DB, id int, models string, priority int64, other relaydto.ChannelOtherSettings, baseURL string) *model.Channel {
	t.Helper()
	channel := &model.Channel{
		Id:       id,
		Name:     fmt.Sprintf("mm-openai-%d", id),
		Type:     constant.ChannelTypeOpenAI,
		Key:      "test-key",
		Status:   common.ChannelStatusEnabled,
		Models:   models,
		Group:    "default",
		Priority: common.GetPointer(priority),
		BaseURL:  common.GetPointer(baseURL),
	}
	channel.SetOtherSettings(other)
	require.NoError(t, db.Create(channel).Error)
	require.NoError(t, channel.AddAbilities(db))
	return channel
}

func sendOpenAIChatRequest(engine *gin.Engine, token *model.Token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer sk-"+token.Key)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

func openAIMediaBody(modelName string) string {
	return fmt.Sprintf(`{"model":%q,"max_tokens":32,"stream":true,"messages":[{"role":"user","content":[{"type":"text","text":"describe this"},{"type":"image_url","image_url":{"url":"data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="}}]}]}`, modelName)
}

func openAITextBody(modelName string) string {
	return fmt.Sprintf(`{"model":%q,"max_tokens":32,"stream":true,"messages":[{"role":"user","content":"hello"}]}`, modelName)
}

func TestMultimodalFallbackOpenAIThroughConfiguredSettings(t *testing.T) {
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

	for _, dialect := range []struct{ kind, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.kind, func(t *testing.T) {
			dsn := ""
			if dialect.env != "" {
				dsn = os.Getenv(dialect.env)
				if dsn == "" {
					t.Skipf("%s not configured", dialect.env)
				}
			}
			db := modelManagementDB(t, dialect.kind, dsn)
			require.NoError(t, db.AutoMigrate(&model.Token{}, &model.Log{}, &model.UserSubscription{}, &model.SubscriptionOrder{}, &model.SubscriptionPreConsumeRecord{}, &model.SubscriptionResetCard{}))
			require.NoError(t, db.AutoMigrate(&model.User{}, &model.Channel{}, &model.Ability{}))
			user := &model.User{Username: "mm-openai-e2e", Status: common.UserStatusEnabled, Group: "default", Quota: 2000000, AuthVersion: 1}
			require.NoError(t, db.Create(user).Error)
			token := &model.Token{UserId: user.Id, Key: "mmopenaitoken", Status: common.TokenStatusEnabled, ExpiredTime: -1, RemainQuota: 500000, Group: "default"}
			require.NoError(t, db.Create(token).Error)

			for _, cached := range []bool{false, true} {
				t.Run(fmt.Sprintf("cache=%t", cached), func(t *testing.T) {
					common.MemoryCacheEnabled = cached

					sourceUpstream := newMultimodalFallbackOpenAIUpstream(t, "gpt-source")
					targetUpstream := newMultimodalFallbackOpenAIUpstream(t, "gpt-target")
					sourceModel := fmt.Sprintf("gpt-mm-source-%s-%t", dialect.kind, cached)
					targetModel := fmt.Sprintf("gpt-mm-target-%s-%t", dialect.kind, cached)
					require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(fmt.Sprintf(`{%q:1,%q:1}`, sourceModel, targetModel)))

					engine := gin.New()
					engine.POST("/v1/chat/completions", middleware.TokenAuth(), middleware.Distribute(), func(c *gin.Context) {
						Relay(c, types.RelayFormatOpenAI)
					})

					// The settings JSON must literally carry the key the frontend
					// writes, so a key-name mismatch cannot be hidden by structs.
					sourceSettings := fmt.Sprintf(`{"multimodal_fallback":{"rules":[{"model":%q,"targets":[{"model":%q}]}]}}`, sourceModel, targetModel)

					t.Run("text_stays_on_source", func(t *testing.T) {
						require.NoError(t, db.Where("1 = 1").Delete(&model.Ability{}).Error)
						require.NoError(t, db.Where("1 = 1").Delete(&model.Channel{}).Error)
						source := &model.Channel{Id: 8101, Name: "mm-source", Type: constant.ChannelTypeOpenAI, Key: "test-key", Status: common.ChannelStatusEnabled, Models: sourceModel, Group: "default", Priority: common.GetPointer(int64(10)), BaseURL: common.GetPointer(sourceUpstream.server.URL), OtherSettings: sourceSettings}
						require.NoError(t, db.Create(source).Error)
						require.NoError(t, source.AddAbilities(db))
						openAIMultimodalChannel(t, db, 8102, targetModel, 0, relaydto.ChannelOtherSettings{}, targetUpstream.server.URL)
						model.InitChannelCache()

						response := sendOpenAIChatRequest(engine, token, openAITextBody(sourceModel))
						require.Equal(t, http.StatusOK, response.Code, response.Body.String())
						sourceBodies, targetBodies := sourceUpstream.recorded(), targetUpstream.recorded()
						assert.Empty(t, targetBodies, "a text-only request must not take the fallback")
						require.Len(t, sourceBodies, 1)
						sourceUpstream.reset()
						targetUpstream.reset()
					})

					t.Run("media_takes_fallback", func(t *testing.T) {
						require.NoError(t, db.Where("1 = 1").Delete(&model.Ability{}).Error)
						require.NoError(t, db.Where("1 = 1").Delete(&model.Channel{}).Error)
						source := &model.Channel{Id: 8201, Name: "mm-source", Type: constant.ChannelTypeOpenAI, Key: "test-key", Status: common.ChannelStatusEnabled, Models: sourceModel, Group: "default", Priority: common.GetPointer(int64(10)), BaseURL: common.GetPointer(sourceUpstream.server.URL), OtherSettings: sourceSettings}
						require.NoError(t, db.Create(source).Error)
						require.NoError(t, source.AddAbilities(db))
						openAIMultimodalChannel(t, db, 8202, targetModel, 0, relaydto.ChannelOtherSettings{}, targetUpstream.server.URL)
						model.InitChannelCache()

						response := sendOpenAIChatRequest(engine, token, openAIMediaBody(sourceModel))
						require.Equal(t, http.StatusOK, response.Code, response.Body.String())
						sourceBodies, targetBodies := sourceUpstream.recorded(), targetUpstream.recorded()
						assert.Empty(t, sourceBodies, "source channel must not receive the media request")
						require.Len(t, targetBodies, 1, "target upstream must receive the request")
						assert.Contains(t, targetBodies[0], targetModel)
						sourceUpstream.reset()
						targetUpstream.reset()
					})
				})
			}
		})
	}
}
