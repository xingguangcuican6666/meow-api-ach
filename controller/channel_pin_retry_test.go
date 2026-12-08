package controller

import (
	"errors"
	"fmt"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShouldRetryHonorsPinRetryMode(t *testing.T) {
	openaiErr := types.NewOpenAIError(errors.New("upstream"), types.ErrorCodeBadResponseStatusCode, http.StatusInternalServerError)

	c := newPinRetryContext()
	assert.True(t, service.ShouldRetryRelayError(c, openaiErr, 1, nil))

	origin := newPinRetryContext()
	service.GetChannelConstraints(origin).AddPin(dto.ChannelPin{
		ChannelId: 2,
		Source:    dto.PinSourceOriginTask,
		Rank:      dto.PinRankOriginTask,
		RetryMode: dto.PinRetrySameChannel,
	})
	assert.True(t, service.ShouldRetryRelayError(origin, openaiErr, 1, nil), "origin pin retries on the same channel")

	token := newPinRetryContext()
	service.GetChannelConstraints(token).AddPin(dto.ChannelPin{
		ChannelId: 1,
		Source:    dto.PinSourceToken,
		Rank:      dto.PinRankToken,
		RetryMode: dto.PinRetrySingleAttempt,
	})
	assert.False(t, service.ShouldRetryRelayError(token, openaiErr, 1, nil), "token pin suppresses retry")
	assert.Equal(t, service.PolicyDecision{Action: "stop", Reason: "pinned_channel", Source: "channel_constraint"}, service.DecideRelayRetry(token, openaiErr, 1, nil), "token pin suppresses retry")
}

func TestShouldRetryTaskRelayHonorsPinRetryMode(t *testing.T) {
	taskErr := &dto.TaskError{StatusCode: http.StatusInternalServerError}

	c := newPinRetryContext()
	assert.Equal(t, "retry", decideTaskRetry(c, taskErr, 1).Action)

	origin := newPinRetryContext()
	service.GetChannelConstraints(origin).AddPin(dto.ChannelPin{
		ChannelId: 2,
		Source:    dto.PinSourceOriginTask,
		Rank:      dto.PinRankOriginTask,
		RetryMode: dto.PinRetrySameChannel,
	})
	assert.Equal(t, "retry", decideTaskRetry(origin, taskErr, 1).Action)

	token := newPinRetryContext()
	service.GetChannelConstraints(token).AddPin(dto.ChannelPin{
		ChannelId: 1,
		Source:    dto.PinSourceToken,
		Rank:      dto.PinRankToken,
		RetryMode: dto.PinRetrySingleAttempt,
	})
	assert.Equal(t, service.PolicyDecision{Action: "stop", Reason: "pinned_channel", Source: "channel_constraint"}, decideTaskRetry(token, taskErr, 1))
}

func TestSameChannelPinsMergeToStricterRetryMode(t *testing.T) {
	c := newPinRetryContext()
	constraints := service.GetChannelConstraints(c)
	constraints.AddPin(dto.ChannelPin{
		ChannelId: 7,
		Source:    dto.PinSourceOriginTask,
		Rank:      dto.PinRankOriginTask,
		RetryMode: dto.PinRetrySameChannel,
	})
	constraints.AddPin(dto.ChannelPin{
		ChannelId: 7,
		Source:    dto.PinSourceToken,
		Rank:      dto.PinRankToken,
		RetryMode: dto.PinRetrySingleAttempt,
	})
	pin, found, overridden := constraints.ResolvedPin()
	require.True(t, found)
	assert.Equal(t, 7, pin.ChannelId)
	assert.Equal(t, dto.PinRetrySingleAttempt, pin.RetryMode)
	assert.Empty(t, overridden)
	assert.False(t, service.ShouldRetryRelayError(c, types.NewOpenAIError(errors.New("upstream"), types.ErrorCodeBadResponseStatusCode, http.StatusInternalServerError), 1, nil))
}

func newPinRetryContext() *gin.Context {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	return c
}

func TestRequestPolicyConfigReturnsSettingsWithoutMigration(t *testing.T) {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	GetRequestPolicy(ctx)
	assert.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool           `json:"success"`
		Data    map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	assert.True(t, response.Success)
	assert.Contains(t, response.Data, "options")
	assert.NotContains(t, response.Data, "migration")
	assert.NotContains(t, response.Data, "differences")
}

func TestRequestPolicyRoutingDatabaseMatrix(t *testing.T) {
	require.NoError(t, i18n.Init())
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
			previousGroups := setting.UserUsableGroups2JSONString()
			previousRatios, err := common.Marshal(ratio_setting.GetGroupRatioCopy())
			require.NoError(t, err)
			require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default"}`))
			require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1}`))
			t.Cleanup(func() {
				require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousGroups))
				require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(string(previousRatios)))
			})
			// Channel 1 holds the session binding but is no longer usable.
			channels := []model.Channel{
				{Id: 1, Name: "A", Type: 1, Key: "test-only", Status: common.ChannelStatusAutoDisabled, Models: "policy-test", Group: "default", Priority: common.GetPointer(int64(10))},
				{Id: 2, Name: "B", Type: 1, Key: "test-only", Status: common.ChannelStatusEnabled, Models: "policy-test", Group: "default", Priority: common.GetPointer(int64(5))},
			}
			for i := range channels {
				require.NoError(t, db.Create(&channels[i]).Error)
				require.NoError(t, channels[i].AddAbilities(db))
			}
			affinity := operation_setting.GetChannelAffinitySetting()
			previousAffinity := *affinity
			t.Cleanup(func() { *affinity = previousAffinity })
			for _, cached := range []bool{false, true} {
				for _, keep := range []bool{false, true} {
					for _, tc := range []struct {
						globalMode, ruleMode string
						blocked              bool
					}{
						{"strict", "inherit", true},
						{"prefer", "strict", true},
						{"prefer", "inherit", false},
						{"strict", "prefer", false},
					} {
						t.Run(fmt.Sprintf("cache=%t/keep=%t/global=%s/rule=%s", cached, keep, tc.globalMode, tc.ruleMode), func(t *testing.T) {
							common.MemoryCacheEnabled = cached
							model.InitChannelCache()
							snapshot, err := model.BuildRequestPolicy(map[string]string{
								"channel_affinity_setting.enabled":                  "true",
								"channel_affinity_setting.session_mode":             tc.globalMode,
								"channel_affinity_setting.keep_on_channel_disabled": fmt.Sprint(keep),
								"channel_affinity_setting.rules":                    fmt.Sprintf(`[{"name":"session","model_regex":[".*"],"key_sources":[{"type":"request_header","key":"X-Session"}],"session_mode":%q}]`, tc.ruleMode),
							})
							require.NoError(t, err)
							*affinity = snapshot.Affinity
							seed := newPinRetryContext()
							seed.Request.Header.Set("X-Session", t.Name())
							_, found := service.GetPreferredChannelByAffinity(seed, "policy-test", "default")
							require.False(t, found)
							seed.Set("channel_id", 1)
							service.RecordChannelAffinity(seed, 1)
							t.Cleanup(func() { service.ClearCurrentChannelAffinityCache(seed) })
							bound, found := service.GetPreferredChannelByAffinity(seed, "policy-test", "default")
							require.True(t, found)
							require.Equal(t, 1, bound)

							request := newPinRetryContext()
							request.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"policy-test"}`))
							request.Request.Header.Set("Content-Type", "application/json")
							request.Request.Header.Set("X-Session", t.Name())
							common.SetContextKey(request, constant.ContextKeyUsingGroup, "default")
							middleware.Distribute()(request)
							events := service.RequestPolicy(request).Events()
							assert.True(t, slices.ContainsFunc(events, func(event service.PolicyEvent) bool { return event.Decision.Reason == "session_rule_matched" }), "decision events are recorded for every request")
							bound, found = service.GetPreferredChannelByAffinity(seed, "policy-test", "default")
							if tc.blocked {
								assert.Equal(t, http.StatusServiceUnavailable, request.Writer.Status())
								assert.True(t, request.IsAborted())
								assert.Equal(t, keep, found, "binding retention is independent of strict request handling")
								if found {
									assert.Equal(t, 1, bound)
								}
								return
							}
							assert.False(t, request.IsAborted())
							assert.Equal(t, 2, common.GetContextKeyInt(request, constant.ContextKeyChannelId), "prefer falls back to the next eligible channel")
							require.True(t, found)
							assert.Equal(t, 2, bound, "a successful fallback rebinds the session")
						})
					}
				}
			}

			t.Run("strict_model_alias_binding", func(t *testing.T) {
				previousMemoryCache := common.MemoryCacheEnabled
				common.MemoryCacheEnabled = false
				t.Cleanup(func() {
					common.MemoryCacheEnabled = previousMemoryCache
					model.InitChannelCache()
				})

				const aliasA = "claude-test-alias-a"
				const aliasB = "claude-test-alias-b"
				channels := []model.Channel{
					{Id: 101, Name: "Alias A primary", Type: constant.ChannelTypeAnthropic, Key: "test-only", Status: common.ChannelStatusEnabled, Models: aliasA, Group: "default", Priority: common.GetPointer(int64(10))},
					{Id: 102, Name: "Alias A alternate", Type: constant.ChannelTypeAnthropic, Key: "test-only", Status: common.ChannelStatusEnabled, Models: aliasA, Group: "default", Priority: common.GetPointer(int64(5))},
					{Id: 103, Name: "Alias B primary", Type: constant.ChannelTypeAnthropic, Key: "test-only", Status: common.ChannelStatusEnabled, Models: aliasB, Group: "default", Priority: common.GetPointer(int64(10))},
					{Id: 104, Name: "Alias B alternate", Type: constant.ChannelTypeAnthropic, Key: "test-only", Status: common.ChannelStatusEnabled, Models: aliasB, Group: "default", Priority: common.GetPointer(int64(5))},
				}
				for i := range channels {
					require.NoError(t, db.Create(&channels[i]).Error)
					require.NoError(t, channels[i].AddAbilities(db))
				}

				affinity := operation_setting.GetChannelAffinitySetting()
				for _, tc := range []struct {
					name             string
					includeModelName bool
				}{
					{name: "include_model_name_false", includeModelName: false},
					{name: "include_model_name_true", includeModelName: true},
				} {
					t.Run(tc.name, func(t *testing.T) {
						previousAffinity := *affinity
						t.Cleanup(func() { *affinity = previousAffinity })
						rules := fmt.Sprintf(`[{"name":"synthetic Claude session","model_regex":["^claude-test-alias-[ab]$"],"path_regex":["^/v1/messages$"],"key_sources":[{"type":"gjson","path":"metadata.user_id"}],"session_mode":"strict","include_using_group":true,"include_model_name":%t,"include_rule_name":true}]`, tc.includeModelName)
						snapshot, err := model.BuildRequestPolicy(map[string]string{
							"channel_affinity_setting.enabled":                  "true",
							"channel_affinity_setting.session_mode":             "strict",
							"channel_affinity_setting.keep_on_channel_disabled": "true",
							"channel_affinity_setting.rules":                    rules,
						})
						require.NoError(t, err)
						*affinity = snapshot.Affinity

						previousMode := gin.Mode()
						gin.SetMode(gin.TestMode)
						t.Cleanup(func() { gin.SetMode(previousMode) })

						var downstreamCalls int
						var selectedChannelIDs []int
						var requestContexts []*gin.Context
						router := gin.New()
						router.POST("/v1/messages",
							func(c *gin.Context) {
								common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
								c.Next()
								requestContexts = append(requestContexts, c.Copy())
							},
							middleware.Distribute(),
							func(c *gin.Context) {
								downstreamCalls++
								selectedChannelIDs = append(selectedChannelIDs, common.GetContextKeyInt(c, constant.ContextKeyChannelId))
								c.Status(http.StatusOK)
							},
						)
						t.Cleanup(func() {
							for _, c := range requestContexts {
								service.ClearCurrentChannelAffinityCache(c)
								common.CleanupBodyStorage(c)
							}
						})
						send := func(userID, modelName string) *httptest.ResponseRecorder {
							body := fmt.Sprintf(`{"model":%q,"metadata":{"user_id":%q}}`, modelName, userID)
							recorder := httptest.NewRecorder()
							request := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
							request.Header.Set("Content-Type", "application/json")
							router.ServeHTTP(recorder, request)
							return recorder
						}
						binding := func(userID, modelName string) (int, bool) {
							ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
							body := fmt.Sprintf(`{"model":%q,"metadata":{"user_id":%q}}`, modelName, userID)
							ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
							ctx.Request.Header.Set("Content-Type", "application/json")
							common.SetContextKey(ctx, constant.ContextKeyUsingGroup, "default")
							requestContexts = append(requestContexts, ctx)
							return service.GetPreferredChannelByAffinity(ctx, modelName, "default")
						}

						userID := t.Name() + "/shared-synthetic-user"
						recorder := send(userID, aliasA)
						require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
						require.Equal(t, 1, downstreamCalls)
						assert.Equal(t, channels[0].Id, selectedChannelIDs[0])
						if !tc.includeModelName {
							recorder = send(userID, aliasB)
							assert.Equal(t, http.StatusServiceUnavailable, recorder.Code)
							assert.Contains(t, recorder.Body.String(), "strict_session_binding_unavailable")
							assert.Equal(t, 1, downstreamCalls, "strict cross-alias rejection must not enter the downstream handler")
							return
						}

						recorder = send(userID, aliasB)
						require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
						require.Equal(t, 2, downstreamCalls)
						assert.Equal(t, channels[2].Id, selectedChannelIDs[1])
						alternates := []int{channels[1].Id, channels[3].Id}
						require.NoError(t, db.Model(&model.Channel{}).Where("id IN ?", alternates).Update("priority", int64(20)).Error)
						require.NoError(t, db.Model(&model.Ability{}).Where("channel_id IN ?", alternates).Update("priority", int64(20)).Error)
						recorder = send(userID, aliasA)
						require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
						require.Len(t, selectedChannelIDs, 3)
						assert.Equal(t, channels[0].Id, selectedChannelIDs[2], "a bound model must not drift to its higher-priority alternate channel")
						recorder = send(userID, aliasB)
						require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
						require.Len(t, selectedChannelIDs, 4)
						assert.Equal(t, channels[2].Id, selectedChannelIDs[3], "the second alias must retain its own binding")

						require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", channels[0].Id).Update("status", common.ChannelStatusAutoDisabled).Error)
						require.NoError(t, db.Model(&model.Ability{}).Where("channel_id = ?", channels[0].Id).Update("enabled", false).Error)
						recorder = send(userID, aliasA)
						assert.Equal(t, http.StatusServiceUnavailable, recorder.Code)
						assert.Contains(t, recorder.Body.String(), "strict_session_binding_unavailable")
						assert.Equal(t, 4, downstreamCalls, "a failed same-model binding must not fall back into the downstream handler")
						bound, found := binding(userID, aliasA)
						require.True(t, found, "keep_on_channel_disabled preserves the original strict binding")
						assert.Equal(t, channels[0].Id, bound)

						independentUserID := t.Name() + "/independent-synthetic-user"
						recorder = send(independentUserID, aliasA)
						require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
						require.Len(t, selectedChannelIDs, 5)
						assert.Equal(t, channels[1].Id, selectedChannelIDs[4])
						originalBound, originalFound := binding(userID, aliasA)
						independentBound, independentFound := binding(independentUserID, aliasA)
						assert.True(t, originalFound)
						assert.Equal(t, channels[0].Id, originalBound, "another metadata.user_id must not overwrite the original binding")
						assert.True(t, independentFound)
						assert.Equal(t, channels[1].Id, independentBound, "the independent synthetic session records its own channel")
					})
				}
			})
		})
	}
}

// TestDistributeCachesSelectionForRelayAttemptZero pins the entry contract:
// the distributor selects once, and the relay loop's first attempt reuses that
// selection instead of selecting a second time (which would drop affinity and
// pins on the retry loop's own random draw).
func TestDistributeCachesSelectionForRelayAttemptZero(t *testing.T) {
	require.NoError(t, i18n.Init())
	db := modelManagementDB(t, "sqlite", "")
	previousGroups := setting.UserUsableGroups2JSONString()
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default"}`))
	t.Cleanup(func() { require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousGroups)) })
	channel := model.Channel{Name: "distribute-cache", Type: 1, Key: "test-only", Status: common.ChannelStatusEnabled, Models: "distribute-cache-model", Group: "default"}
	require.NoError(t, db.Create(&channel).Error)
	require.NoError(t, channel.AddAbilities(db))
	common.MemoryCacheEnabled = false
	model.InitChannelCache()

	request := newPinRetryContext()
	request.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"distribute-cache-model"}`))
	request.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(request, constant.ContextKeyUsingGroup, "default")
	middleware.Distribute()(request)
	require.False(t, request.IsAborted())
	selected, ok := common.GetContextKeyType[*model.Channel](request, constant.ContextKeySelectedChannel)
	require.True(t, ok, "the distributor caches its selection")
	require.NotNil(t, selected)
	assert.Equal(t, channel.Id, selected.Id)

	info := &relaycommon.RelayInfo{OriginModelName: "distribute-cache-model", UsingGroup: "default"}
	reused, apiErr := getChannel(request, info, &service.RetryParam{Ctx: request, TokenGroup: "default", ModelName: info.OriginModelName, RequestPath: request.Request.URL.Path, Retry: common.GetPointer(0)})
	require.Nil(t, apiErr)
	assert.Equal(t, selected, reused, "attempt 0 reuses the distributor's selection")
}

// TestGetChannelReusedSelectionReportsConcreteAutoGroup pins the attempt-0
// group label: an auto-group token carries "auto" in ContextKeyUsingGroup, so
// the attempt must name the group the distributor actually selected from.
func TestGetChannelReusedSelectionReportsConcreteAutoGroup(t *testing.T) {
	request := newPinRetryContext()
	common.SetContextKey(request, constant.ContextKeyUsingGroup, "auto")
	common.SetContextKey(request, constant.ContextKeyAutoGroup, "vip")
	common.SetContextKey(request, constant.ContextKeySelectedChannel, &model.Channel{Id: 4242})
	info := &relaycommon.RelayInfo{OriginModelName: "auto-group-model", UsingGroup: "auto"}

	reused, apiErr := getChannel(request, info, &service.RetryParam{Ctx: request, TokenGroup: "auto", ModelName: info.OriginModelName, RequestPath: request.Request.URL.Path, Retry: common.GetPointer(0)})
	require.Nil(t, apiErr)
	require.NotNil(t, reused)

	assert.Equal(t, "vip", service.RequestPolicy(request).SelectedGroup, "the attempt names the concrete auto group, not auto")
}

// TestDecideTaskRetryKeepsTaskStatusVocabulary pins the task submission
// decision table: the shared policy owns the constraint stops, while task
// upstream statuses the relay ranges do not cover still retry.
func TestDecideTaskRetryKeepsTaskStatusVocabulary(t *testing.T) {
	tests := []struct {
		name    string
		taskErr *dto.TaskError
		budget  int
		want    service.PolicyDecision
	}{
		{name: "accepted", taskErr: &dto.TaskError{NoRetry: true}, budget: 3, want: service.PolicyDecision{Action: "stop", Reason: "task_accepted", Source: "system"}},
		{name: "payment required retries", taskErr: &dto.TaskError{StatusCode: 402}, budget: 3, want: service.PolicyDecision{Action: "retry", Reason: "retry_status_matched", Source: "system"}},
		{name: "unrecognised status retries", taskErr: &dto.TaskError{StatusCode: 599}, budget: 3, want: service.PolicyDecision{Action: "retry", Reason: "retry_status_matched", Source: "system"}},
		{name: "server error retries", taskErr: &dto.TaskError{StatusCode: 503}, budget: 3, want: service.PolicyDecision{Action: "retry", Reason: "retry_status_matched", Source: "system"}},
		{name: "rate limited retries", taskErr: &dto.TaskError{StatusCode: http.StatusTooManyRequests}, budget: 3, want: service.PolicyDecision{Action: "retry", Reason: "retry_status_matched", Source: "system"}},
		{name: "bad request stops", taskErr: &dto.TaskError{StatusCode: http.StatusBadRequest}, budget: 3, want: service.PolicyDecision{Action: "stop", Reason: "status_not_retryable", Source: "system"}},
		{name: "local empty response retries", taskErr: &dto.TaskError{StatusCode: http.StatusBadGateway, LocalError: true}, budget: 3, want: service.PolicyDecision{Action: "retry", Reason: "retry_status_matched", Source: "system"}},
		{name: "local rejection stops", taskErr: &dto.TaskError{StatusCode: http.StatusNotFound, LocalError: true}, budget: 3, want: service.PolicyDecision{Action: "stop", Reason: "local_rejection", Source: "system"}},
		{name: "exhausted budget stops first", taskErr: &dto.TaskError{StatusCode: http.StatusTooManyRequests}, budget: 0, want: service.PolicyDecision{Action: "stop", Reason: "attempt_budget_exhausted", Source: "global"}},
		{name: "excluded timeout stops", taskErr: &dto.TaskError{StatusCode: 504}, budget: 3, want: service.PolicyDecision{Action: "stop", Reason: "system_retry_exclusion", Source: "system"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, decideTaskRetry(newPinRetryContext(), test.taskErr, test.budget))
		})
	}
}
