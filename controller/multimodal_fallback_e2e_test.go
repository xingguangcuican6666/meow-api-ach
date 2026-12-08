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

// multimodalFallbackUpstream is a fake Anthropic upstream that records every
// request and answers with a minimal Claude SSE stream, the way a real client
// reads a /v1/messages response.
type multimodalFallbackUpstream struct {
	server *httptest.Server
	mu     sync.Mutex
	bodies []string
	// missingStatus, when set, answers every request with that status and a
	// body shaped like an upstream that does not serve the requested model.
	missingStatus int
}

func newMultimodalFallbackUpstream(t *testing.T) *multimodalFallbackUpstream {
	t.Helper()
	return newMultimodalFallbackUpstreamStatus(t, 0)
}

// newMultimodalFallbackUpstreamStatus builds the fake upstream; a non-zero
// status makes it answer every request with that status instead of a stream.
func newMultimodalFallbackUpstreamStatus(t *testing.T, status int) *multimodalFallbackUpstream {
	t.Helper()
	upstream := &multimodalFallbackUpstream{missingStatus: status}
	upstream.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		upstream.mu.Lock()
		upstream.bodies = append(upstream.bodies, string(body))
		missing := upstream.missingStatus
		upstream.mu.Unlock()
		if missing != 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(missing)
			_, _ = io.WriteString(w, `{"error":{"message":"bad response status code 404","type":"bad_response_status_code"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range []string{
			`event: message_start
data: {"type":"message_start","message":{"id":"msg_fake","type":"message","role":"assistant","model":"claude-mf-source","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":12,"output_tokens":1}}}

`,
			`event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

`,
			`event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}

`,
			`event: content_block_stop
data: {"type":"content_block_stop","index":0}

`,
			`event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":4}}

`,
			`event: message_stop
data: {"type":"message_stop"}

`,
		} {
			_, _ = io.WriteString(w, event)
		}
	}))
	t.Cleanup(upstream.server.Close)
	return upstream
}

func (u *multimodalFallbackUpstream) recorded() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.bodies...)
}

func (u *multimodalFallbackUpstream) reset() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.bodies = nil
}

func (u *multimodalFallbackUpstream) setMissingStatus(status int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.missingStatus = status
}

func multimodalFallbackChannel(t *testing.T, db *gorm.DB, id int, models string, priority int64, other relaydto.ChannelOtherSettings, baseURL string) *model.Channel {
	t.Helper()
	channel := &model.Channel{
		Id:       id,
		Name:     fmt.Sprintf("mf-e2e-%d", id),
		Type:     constant.ChannelTypeAnthropic,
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

// sendClaudeMediaRequest posts a Claude Code style streaming request and returns
// the gateway response.
func sendClaudeMediaRequest(t *testing.T, engine *gin.Engine, token *model.Token, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer sk-"+token.Key)
	request.Header.Set("anthropic-version", "2023-06-01")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

func claudeMediaBody(t *testing.T, modelName string) string {
	t.Helper()
	return fmt.Sprintf(`{"model":%q,"max_tokens":32,"stream":true,"metadata":{"user_id":"multimodal-fallback-e2e"},"messages":[{"role":"user","content":[{"type":"text","text":"describe this"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="}}]}]}`, modelName)
}

func claudeTextBody(modelName string) string {
	return fmt.Sprintf(`{"model":%q,"max_tokens":32,"stream":true,"metadata":{"user_id":"multimodal-fallback-e2e"},"messages":[{"role":"user","content":[{"type":"text","text":"hello"}]}]}`, modelName)
}

func TestMultimodalFallbackRoutesClaudeMedia(t *testing.T) {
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
			user := &model.User{Username: "multimodal-fallback-e2e", Status: common.UserStatusEnabled, Group: "default", Quota: 2000000, AuthVersion: 1}
			require.NoError(t, db.Create(user).Error)
			token := &model.Token{UserId: user.Id, Key: "multimodalfallbacktoken", Status: common.TokenStatusEnabled, ExpiredTime: -1, RemainQuota: 500000, Group: "default"}
			require.NoError(t, db.Create(token).Error)

			for _, cached := range []bool{false, true} {
				t.Run(fmt.Sprintf("cache=%t", cached), func(t *testing.T) {
					common.MemoryCacheEnabled = cached

					sourceUpstream := newMultimodalFallbackUpstream(t)
					targetUpstream := newMultimodalFallbackUpstream(t)
					sourceModel := fmt.Sprintf("claude-mf-source-%s-%t", dialect.kind, cached)
					targetModel := fmt.Sprintf("claude-mf-target-%s-%t", dialect.kind, cached)
					require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(fmt.Sprintf(`{%q:1,%q:1}`, sourceModel, targetModel)))

					// The default Claude CLI affinity rule binds by
					// metadata.user_id with SkipRetryOnFailure, which makes the
					// session mode strict. Exercise the non-blocking "prefer" mode.
					previousAffinity := *operation_setting.GetChannelAffinitySetting()
					t.Cleanup(func() { *operation_setting.GetChannelAffinitySetting() = previousAffinity })
					affinity := operation_setting.GetChannelAffinitySetting()
					affinity.Rules = []operation_setting.ChannelAffinityRule{{
						Name:              "claude cli trace",
						ModelRegex:        []string{"^claude-.*$"},
						PathRegex:         []string{"/v1/messages"},
						KeySources:        []operation_setting.ChannelAffinityKeySource{{Type: "gjson", Path: "metadata.user_id"}},
						SessionMode:       "prefer",
						IncludeUsingGroup: true,
						IncludeRuleName:   true,
						IncludeModelName:  true,
					}}

					engine := gin.New()
					engine.POST("/v1/messages", middleware.TokenAuth(), middleware.Distribute(), func(c *gin.Context) {
						Relay(c, types.RelayFormatClaude)
					})

					rule := func(targets ...relaydto.MultimodalFallbackTarget) relaydto.ChannelOtherSettings {
						return relaydto.ChannelOtherSettings{MultimodalFallback: &relaydto.MultimodalFallbackConfig{
							Rules: []relaydto.MultimodalFallbackRule{{Model: sourceModel, Targets: targets}},
						}}
					}

					// A channel target receives the media request on the requested model.
					t.Run("channel_target", func(t *testing.T) {
						require.NoError(t, db.Where("1 = 1").Delete(&model.Ability{}).Error)
						require.NoError(t, db.Where("1 = 1").Delete(&model.Channel{}).Error)
						multimodalFallbackChannel(t, db, 7101, sourceModel, 10, rule(relaydto.MultimodalFallbackTarget{ChannelID: 7102}), sourceUpstream.server.URL)
						multimodalFallbackChannel(t, db, 7102, sourceModel, 0, relaydto.ChannelOtherSettings{}, targetUpstream.server.URL)
						model.InitChannelCache()

						response := sendClaudeMediaRequest(t, engine, token, claudeMediaBody(t, sourceModel))
						require.Equal(t, http.StatusOK, response.Code, response.Body.String())
						sourceBodies, targetBodies := sourceUpstream.recorded(), targetUpstream.recorded()
						assert.Empty(t, sourceBodies, "source channel must not receive the media request")
						require.Len(t, targetBodies, 1, "target upstream must receive the request")
						assert.Contains(t, targetBodies[0], sourceModel)
						sourceUpstream.reset()
						targetUpstream.reset()
					})

					// A model-only target re-routes the request under that model.
					t.Run("model_target", func(t *testing.T) {
						require.NoError(t, db.Where("1 = 1").Delete(&model.Ability{}).Error)
						require.NoError(t, db.Where("1 = 1").Delete(&model.Channel{}).Error)
						multimodalFallbackChannel(t, db, 7201, sourceModel, 10, rule(relaydto.MultimodalFallbackTarget{Model: targetModel}), sourceUpstream.server.URL)
						multimodalFallbackChannel(t, db, 7202, targetModel, 0, relaydto.ChannelOtherSettings{}, targetUpstream.server.URL)
						model.InitChannelCache()

						response := sendClaudeMediaRequest(t, engine, token, claudeMediaBody(t, sourceModel))
						require.Equal(t, http.StatusOK, response.Code, response.Body.String())
						sourceBodies, targetBodies := sourceUpstream.recorded(), targetUpstream.recorded()
						assert.Empty(t, sourceBodies, "source channel must not receive the media request")
						require.Len(t, targetBodies, 1)
						assert.Contains(t, targetBodies[0], targetModel)
						sourceUpstream.reset()
						targetUpstream.reset()
					})

					// The gateway routes suffixed spellings of a model to the same
					// channel, so a rule written for the base model must also cover
					// them.
					t.Run("suffixed_model_takes_fallback", func(t *testing.T) {
						require.NoError(t, db.Where("1 = 1").Delete(&model.Ability{}).Error)
						require.NoError(t, db.Where("1 = 1").Delete(&model.Channel{}).Error)
						multimodalFallbackChannel(t, db, 7401, sourceModel, 10, rule(relaydto.MultimodalFallbackTarget{Model: targetModel}), sourceUpstream.server.URL)
						multimodalFallbackChannel(t, db, 7402, targetModel, 0, relaydto.ChannelOtherSettings{}, targetUpstream.server.URL)
						model.InitChannelCache()

						for _, requested := range []string{sourceModel + "-thinking", sourceModel + "@thinking:on"} {
							response := sendClaudeMediaRequest(t, engine, token, claudeMediaBody(t, requested))
							require.Equal(t, http.StatusOK, response.Code, response.Body.String())
							sourceBodies, targetBodies := sourceUpstream.recorded(), targetUpstream.recorded()
							assert.Empty(t, sourceBodies, "requested model %q: source channel must not receive the media request", requested)
							require.Len(t, targetBodies, 1, "requested model %q: target upstream must receive the request", requested)
							assert.Contains(t, targetBodies[0], targetModel)
							sourceUpstream.reset()
							targetUpstream.reset()
						}
					})

					// A text-only context keeps using the channel that declared the rule.
					t.Run("text_stays", func(t *testing.T) {
						require.NoError(t, db.Where("1 = 1").Delete(&model.Ability{}).Error)
						require.NoError(t, db.Where("1 = 1").Delete(&model.Channel{}).Error)
						source := multimodalFallbackChannel(t, db, 7301, sourceModel, 10, rule(relaydto.MultimodalFallbackTarget{Model: targetModel}), sourceUpstream.server.URL)
						multimodalFallbackChannel(t, db, 7302, targetModel, 0, relaydto.ChannelOtherSettings{}, targetUpstream.server.URL)
						model.InitChannelCache()

						response := sendClaudeMediaRequest(t, engine, token, claudeTextBody(sourceModel))
						require.Equal(t, http.StatusOK, response.Code, response.Body.String())
						sourceBodies, targetBodies := sourceUpstream.recorded(), targetUpstream.recorded()
						assert.Empty(t, targetBodies, "a text-only request must not take the fallback")
						require.Len(t, sourceBodies, 1)
						assert.Contains(t, sourceBodies[0], sourceModel)
						assert.NotEmpty(t, source.Id)
						sourceUpstream.reset()
						targetUpstream.reset()
					})

					// A failed attempt must not leave the request without a
					// model: the retry of a media request keeps following the
					// rule, so no channel that refuses media for the requested
					// model is asked to serve it.
					t.Run("retry_after_failure_stays_on_fallback_model", func(t *testing.T) {
						require.NoError(t, db.Where("1 = 1").Delete(&model.Ability{}).Error)
						require.NoError(t, db.Where("1 = 1").Delete(&model.Channel{}).Error)
						upstreamModel := fmt.Sprintf("claude-mf-upstream-%s-%t", dialect.kind, cached)
						require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(fmt.Sprintf(`{%q:1,%q:1}`, sourceModel, upstreamModel)))
						broken := newMultimodalFallbackUpstreamStatus(t, http.StatusNotFound)
						multimodalFallbackChannel(t, db, 7501, sourceModel, 10, rule(relaydto.MultimodalFallbackTarget{Model: upstreamModel}), sourceUpstream.server.URL)
						multimodalFallbackChannel(t, db, 7502, upstreamModel, 0, relaydto.ChannelOtherSettings{}, broken.server.URL)
						multimodalFallbackChannel(t, db, 7503, upstreamModel, 0, relaydto.ChannelOtherSettings{}, targetUpstream.server.URL)
						plainUpstream := newMultimodalFallbackUpstream(t)
						multimodalFallbackChannel(t, db, 7504, sourceModel, 5, relaydto.ChannelOtherSettings{}, plainUpstream.server.URL)
						model.InitChannelCache()

						response := sendClaudeMediaRequest(t, engine, token, claudeMediaBody(t, sourceModel))
						require.Equal(t, http.StatusOK, response.Code, response.Body.String())
						assert.Empty(t, sourceUpstream.recorded(), "the channel that refuses media must not receive the request")
						assert.Empty(t, plainUpstream.recorded(), "a retry must not ask a channel for the model the fallback left behind")
						for _, body := range broken.recorded() {
							assert.Contains(t, body, upstreamModel)
						}
						require.Len(t, targetUpstream.recorded(), 1)
						assert.Contains(t, targetUpstream.recorded()[0], upstreamModel)
						sourceUpstream.reset()
						targetUpstream.reset()
						plainUpstream.reset()
					})
				})
			}
		})
	}
}
