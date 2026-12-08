package service

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupChannelSelectAutoGroupsTest(t *testing.T) *gorm.DB {
	t.Helper()

	originalDB := model.DB
	originalMemoryCacheEnabled := common.MemoryCacheEnabled
	originalRouting := *operation_setting.GetRoutingSetting()
	originalAutoGroups := setting.AutoGroups2JsonString()
	originalUsableGroups := setting.UserUsableGroups2JSONString()
	originalGroupRatios := ratio_setting.GroupRatio2JSONString()
	originalMaxTokenAutoGroups := setting.GetMaxTokenAutoGroups()

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}))
	model.DB = db
	common.MemoryCacheEnabled = true
	routing := originalRouting
	routing.RetryTimes = 0
	operation_setting.SetRoutingSetting(routing)
	// channel_select.go reads the retry budget from the request-policy snapshot,
	// so the snapshot has to be rebuilt before the first selection.
	refreshRequestPolicyForTest(t)

	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`[]`))
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","vip":"VIP"}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":2}`))
	require.NoError(t, setting.UpdateMaxTokenAutoGroups("2"))

	t.Cleanup(func() {
		model.DB = originalDB
		common.MemoryCacheEnabled = originalMemoryCacheEnabled
		operation_setting.SetRoutingSetting(originalRouting)
		require.NoError(t, setting.UpdateAutoGroupsByJsonString(originalAutoGroups))
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(originalUsableGroups))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(originalGroupRatios))
		require.NoError(t, setting.UpdateMaxTokenAutoGroups(fmt.Sprintf("%d", originalMaxTokenAutoGroups)))

		// The routing setting drives the request-policy snapshot the selectors
		// read; rebuild it from the restored registered configs.
		refreshRequestPolicyForTest(t)

		if originalMemoryCacheEnabled && originalDB != nil &&
			originalDB.Migrator().HasTable(&model.Channel{}) && originalDB.Migrator().HasTable(&model.Ability{}) {
			model.InitChannelCache()
		}
		sqlDB, err := db.DB()
		if err == nil {
			require.NoError(t, sqlDB.Close())
		}
	})

	return db
}

func createChannelSelectAutoGroupsChannel(t *testing.T, db *gorm.DB, id int, group, modelName string) {
	t.Helper()
	createChannelSelectAutoGroupsChannelAt(t, db, id, group, modelName, 0, 100)
}

func createChannelSelectAutoGroupsChannelAt(t *testing.T, db *gorm.DB, id int, group, modelName string, priority int64, weight uint) {
	t.Helper()
	require.NoError(t, db.Create(&model.Channel{
		Id:       id,
		Type:     constant.ChannelTypeOpenAI,
		Key:      fmt.Sprintf("key-%d", id),
		Status:   common.ChannelStatusEnabled,
		Name:     fmt.Sprintf("channel-%d", id),
		Weight:   &weight,
		Models:   modelName,
		Group:    group,
		Priority: &priority,
	}).Error)
	require.NoError(t, db.Create(&model.Ability{
		Group:     group,
		Model:     modelName,
		ChannelId: id,
		Enabled:   true,
		Priority:  &priority,
		Weight:    weight,
	}).Error)
}

func TestCacheGetRandomSatisfiedChannelUsesTokenAutoGroupsWhenGlobalAutoIsEmpty(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	const modelName = "auto-groups-runtime-model"
	createChannelSelectAutoGroupsChannel(t, db, 2101, "vip", modelName)
	createChannelSelectAutoGroupsChannel(t, db, 2102, "default", modelName)
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip", "default"})
	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)

	retry := 0
	param := &RetryParam{
		Ctx:         ctx,
		TokenGroup:  "auto",
		ModelName:   modelName,
		RequestPath: "/v1/chat/completions",
		Retry:       &retry,
	}

	first, selectedGroup, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, 2101, first.Id)
	assert.Equal(t, "vip", selectedGroup)
	assert.Equal(t, "vip", common.GetContextKeyString(ctx, constant.ContextKeyAutoGroup))
	assert.Empty(t, setting.GetAutoGroups(), "the selection must not depend on the global Auto list")

	param.MarkAttempt(first)
	param.IncreaseRetry()
	second, selectedGroup, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.Equal(t, 2102, second.Id)
	assert.Equal(t, "default", selectedGroup)
	assert.Equal(t, "default", common.GetContextKeyString(ctx, constant.ContextKeyAutoGroup))
}

func TestCacheGetRandomSatisfiedChannelServesErrorRateCooldownChannelAsLastResort(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	const modelName = "cooldown-last-resort-model"
	createChannelSelectAutoGroupsChannel(t, db, 2201, "default", modelName)
	model.InitChannelCache()

	channelCooldownStatesMu.Lock()
	channelCooldownStates = make(map[channelModelKey]*channelModelState)
	channelCooldownStatesMu.Unlock()
	t.Cleanup(func() {
		channelCooldownStatesMu.Lock()
		channelCooldownStates = make(map[channelModelKey]*channelModelState)
		channelCooldownStatesMu.Unlock()
	})

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")

	newParam := func() *RetryParam {
		retry := 0
		return &RetryParam{
			Ctx:         ctx,
			TokenGroup:  "default",
			ModelName:   modelName,
			RequestPath: "/v1/chat/completions",
			Retry:       &retry,
		}
	}

	// Five consecutive failures arm the per-(channel, model) cooldown.
	for i := 0; i < 5; i++ {
		RecordChannelAttemptOutcome(2201, modelName, true)
	}
	require.True(t, ChannelInErrorCooldown(2201, modelName))

	// The cooled channel is the only candidate: skipping it would strand the
	// request, so it still serves.
	channel, _, err := CacheGetRandomSatisfiedChannel(newParam())
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2201, channel.Id)

	// Once another healthy channel exists, the cooled one is skipped again.
	createChannelSelectAutoGroupsChannel(t, db, 2202, "default", modelName)
	model.InitChannelCache()
	channel, _, err = CacheGetRandomSatisfiedChannel(newParam())
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2202, channel.Id)
}

func TestCacheGetRandomSatisfiedChannelServesSoonestCoolingPairAsLastResort(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	const modelName = "cooldown-soonest-model"
	createChannelSelectAutoGroupsChannel(t, db, 2211, "default", modelName)
	createChannelSelectAutoGroupsChannel(t, db, 2212, "default", modelName)
	model.InitChannelCache()

	channelCooldownStatesMu.Lock()
	channelCooldownStates = make(map[channelModelKey]*channelModelState)
	channelCooldownStatesMu.Unlock()
	t.Cleanup(func() {
		channelCooldownStatesMu.Lock()
		channelCooldownStates = make(map[channelModelKey]*channelModelState)
		channelCooldownStatesMu.Unlock()
	})

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	newParam := func() *RetryParam {
		retry := 0
		return &RetryParam{
			Ctx:         ctx,
			TokenGroup:  "default",
			ModelName:   modelName,
			RequestPath: "/v1/chat/completions",
			Retry:       &retry,
		}
	}

	// 2211 escalates to a long skip, 2212 only arms the base cooldown: both are
	// skipped, and the request is served by the pair that recovers first.
	for i := 0; i < 7; i++ {
		RecordChannelAttemptOutcome(2211, modelName, true)
	}
	for i := 0; i < 5; i++ {
		RecordChannelAttemptOutcome(2212, modelName, true)
	}
	require.True(t, ChannelInErrorCooldown(2211, modelName))
	require.True(t, ChannelInErrorCooldown(2212, modelName))

	channel, _, err := CacheGetRandomSatisfiedChannel(newParam())
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2212, channel.Id)

	// fail_fast retains the configured 503 behavior when every candidate cools.
	setRoutingFieldForTest(t, func(s *operation_setting.RoutingSetting) { s.LastResortMode = "fail_fast" })
	channel, _, err = CacheGetRandomSatisfiedChannel(newParam())
	require.NoError(t, err)
	assert.Nil(t, channel)
}

func TestCacheGetRandomSatisfiedChannelRefusesWhenBreakerEmptiesThePool(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	const modelName = "breaker-only-model"
	createChannelSelectAutoGroupsChannel(t, db, 2213, "default", modelName)
	model.InitChannelCache()

	userChannelFailuresMu.Lock()
	userChannelFailures = make(map[int]map[int]*userChannelFailureState)
	userChannelFailuresMu.Unlock()
	t.Cleanup(func() {
		userChannelFailuresMu.Lock()
		userChannelFailures = make(map[int]map[int]*userChannelFailureState)
		userChannelFailuresMu.Unlock()
	})

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyUserId, 8)
	ctx.Set("id", 8)
	for i := 0; i < 5; i++ {
		RecordUserChannelFailure(8, 2213, "upstream_error", "failure")
	}
	require.Equal(t, []int{2213}, UserExcludedChannelIDs(8))

	// The only candidate is breaker-excluded before this request has attempted
	// anything, so the breaker still prevents a new request from being pinned
	// to a channel with a recent user-specific failure.
	retry := 0
	channel, _, err := CacheGetRandomSatisfiedChannel(&RetryParam{
		Ctx:         ctx,
		TokenGroup:  "default",
		ModelName:   modelName,
		RequestPath: "/v1/chat/completions",
		Retry:       &retry,
	})
	require.ErrorIs(t, err, model.ErrUserChannelsExhausted)
	assert.Nil(t, channel)
}

func resetChannelHealthForTest(t *testing.T) {
	t.Helper()
	channelCooldownStatesMu.Lock()
	channelCooldownStates = make(map[channelModelKey]*channelModelState)
	channelCooldownStatesMu.Unlock()
	userChannelFailuresMu.Lock()
	userChannelFailures = make(map[int]map[int]*userChannelFailureState)
	userChannelFailuresMu.Unlock()
	t.Cleanup(func() {
		channelCooldownStatesMu.Lock()
		channelCooldownStates = make(map[channelModelKey]*channelModelState)
		channelCooldownStatesMu.Unlock()
		userChannelFailuresMu.Lock()
		userChannelFailures = make(map[int]map[int]*userChannelFailureState)
		userChannelFailuresMu.Unlock()
	})
}

func newAutoGroupsRetryParam(ctx *gin.Context, modelName string) *RetryParam {
	retry := 0
	return &RetryParam{
		Ctx:         ctx,
		TokenGroup:  "auto",
		ModelName:   modelName,
		RequestPath: "/v1/chat/completions",
		Retry:       &retry,
	}
}

func TestCacheGetRandomSatisfiedChannelAutoGroupClimbsPastBreakerEmptiedGroup(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	resetChannelHealthForTest(t)
	const modelName = "auto-group-breaker-climb-model"
	createChannelSelectAutoGroupsChannel(t, db, 2401, "vip", modelName)
	createChannelSelectAutoGroupsChannel(t, db, 2402, "default", modelName)
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip", "default"})
	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)
	common.SetContextKey(ctx, constant.ContextKeyUserId, 9)
	ctx.Set("id", 9)
	for i := 0; i < 5; i++ {
		RecordUserChannelFailure(9, 2401, "upstream_error", "failure")
	}
	require.Equal(t, []int{2401}, UserExcludedChannelIDs(9))

	// The first group is hard-broken for this user; the walk must keep
	// climbing to the healthy group instead of failing the whole request.
	channel, selectedGroup, err := CacheGetRandomSatisfiedChannel(newAutoGroupsRetryParam(ctx, modelName))
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2402, channel.Id)
	assert.Equal(t, "default", selectedGroup)
	assert.Equal(t, "default", common.GetContextKeyString(ctx, constant.ContextKeyAutoGroup))
}

func TestCacheGetRandomSatisfiedChannelAutoGroupPrefersHealthyGroupOverCoolingOne(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	resetChannelHealthForTest(t)
	const modelName = "auto-group-cooldown-climb-model"
	createChannelSelectAutoGroupsChannel(t, db, 2411, "vip", modelName)
	createChannelSelectAutoGroupsChannel(t, db, 2412, "default", modelName)
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip", "default"})
	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)
	for i := 0; i < 5; i++ {
		RecordChannelAttemptOutcome(2411, modelName, true)
	}
	require.True(t, ChannelInErrorCooldown(2411, modelName))

	// A cooling pair is the last resort of the whole walk: a healthy later
	// group wins even with last_resort_mode=serve.
	channel, selectedGroup, err := CacheGetRandomSatisfiedChannel(newAutoGroupsRetryParam(ctx, modelName))
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2412, channel.Id)
	assert.Equal(t, "default", selectedGroup)
	kind, _ := common.GetContextKeyType[model.FallbackKind](ctx, constant.ContextKeyChannelFallback)
	assert.NotEqual(t, model.FallbackSoft, kind)

	// When every later group is empty too, the cooling pair still serves.
	require.NoError(t, db.Delete(&model.Ability{}, "channel_id = ?", 2412).Error)
	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", 2412).Update("status", common.ChannelStatusManuallyDisabled).Error)
	model.InitChannelCache()
	ctx2, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx2, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx2, constant.ContextKeyTokenAutoGroups, []string{"vip", "default"})
	common.SetContextKey(ctx2, constant.ContextKeyTokenCrossGroupRetry, true)
	param := newAutoGroupsRetryParam(ctx2, modelName)
	fallback, fallbackGroup, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, fallback)
	assert.Equal(t, 2411, fallback.Id)
	assert.Equal(t, "vip", fallbackGroup)
	fallbackKind, _ := common.GetContextKeyType[model.FallbackKind](ctx2, constant.ContextKeyChannelFallback)
	assert.Equal(t, model.FallbackSoft, fallbackKind)

	// The retry resumes at the group that served instead of past the end of
	// the walk, so the request is not stranded with no channel at all.
	param.IncreaseRetry()
	retried, retriedGroup, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, retried)
	assert.Equal(t, 2411, retried.Id)
	assert.Equal(t, "vip", retriedGroup)
}

func TestCacheGetRandomSatisfiedChannelAutoGroupMarksLastGroupCoolingPairAsFallback(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	resetChannelHealthForTest(t)
	const modelName = "auto-group-last-cooling-model"
	createChannelSelectAutoGroupsChannel(t, db, 2421, "vip", modelName)
	model.InitChannelCache()
	for i := 0; i < 5; i++ {
		RecordChannelAttemptOutcome(2421, modelName, true)
	}
	require.True(t, ChannelInErrorCooldown(2421, modelName))

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip"})

	// The only group's cooling pair still serves, and is reported as the
	// last resort it is.
	channel, _, err := CacheGetRandomSatisfiedChannel(newAutoGroupsRetryParam(ctx, modelName))
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2421, channel.Id)
	assert.True(t, RequestServedBySoftFallback(ctx))
}

// setupModelOperatorSetting snapshots the model operator setting globals so a
// test can mutate them and restore on cleanup.
func setupModelOperatorSetting(t *testing.T) {
	t.Helper()
	operatorSetting := operation_setting.GetModelOperatorSetting()
	originalEnabled := operatorSetting.Enabled
	originalMap := operatorSetting.ModelChannelMap
	t.Cleanup(func() {
		operatorSetting.Enabled = originalEnabled
		operatorSetting.ModelChannelMap = originalMap
	})
}

func setModelOperator(t *testing.T, channelMap map[string]int) {
	t.Helper()
	operatorSetting := operation_setting.GetModelOperatorSetting()
	operatorSetting.Enabled = true
	operatorSetting.ModelChannelMap = channelMap
}

func TestCacheGetRandomSatisfiedChannelRoutesModelToSoleOperatorChannel(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	const modelName = "sole-operator-model"
	// The operator channel sits in the lowest priority tier while two
	// competitors outrank it, so default routing could never pick it first and
	// any selection of it proves the mapping pinned the request.
	createChannelSelectAutoGroupsChannelAt(t, db, 2302, "default", modelName, 10, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2303, "default", modelName, 20, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2301, "default", modelName, 0, 10)
	setModelOperator(t, map[string]int{modelName: 2301})
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	retry := 0
	param := &RetryParam{
		Ctx:         ctx,
		TokenGroup:  "default",
		ModelName:   modelName,
		RequestPath: "/v1/chat/completions",
		Retry:       &retry,
	}

	// First attempt: the mapping overrides the priority order entirely.
	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2301, channel.Id)

	// Retries keep using the mapped multi-key operator while it has an untried key.
	param.MarkAttempt(channel)
	param.IncreaseRetry()
	channel, _, err = CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2303, channel.Id)

	param.MarkAttempt(channel)
	param.IncreaseRetry()
	channel, _, err = CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2302, channel.Id)
}

func TestCacheGetRandomSatisfiedChannelRetriesOperatorMultiKeyBeforeOtherChannels(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	const modelName = "sole-operator-multikey-model"
	createChannelSelectAutoGroupsChannelAt(t, db, 2391, "default", modelName, 10, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2392, "default", modelName, 0, 100)
	operator, err := model.GetChannelById(2391, true)
	require.NoError(t, err)
	operator.Key = "operator-key-1\noperator-key-2"
	operator.ChannelInfo.IsMultiKey = true
	operator.ChannelInfo.MultiKeySize = 2
	operator.ChannelInfo.MultiKeyStatusList = map[int]int{
		0: common.ChannelStatusEnabled,
		1: common.ChannelStatusEnabled,
	}
	require.NoError(t, operator.Update())
	setModelOperator(t, map[string]int{modelName: 2391})
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	param := &RetryParam{Ctx: ctx, TokenGroup: "default", ModelName: modelName, RequestPath: "/v1/chat/completions", Retry: common.GetPointer(0)}

	first, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, 2391, first.Id, "the operator mapping overrides priority on the first attempt")
	param.MarkAttempt(first)
	common.SetContextKey(ctx, constant.ContextKeyChannelMultiKeyIndex, 1)
	param.IncreaseRetry()

	// The untried operator key remains the retry unit, before the
	// lower-priority alternative channel.
	second, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.Equal(t, 2391, second.Id, "the untried operator key remains the retry unit")
	param.MarkAttempt(second)
	param.IncreaseRetry()

	third, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, third)
	assert.Equal(t, 2392, third.Id, "after operator keys are exhausted, normal priority routing resumes")
}

func TestCacheGetRandomSatisfiedChannelFallsBackWhenSoleOperatorUnusable(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	const modelName = "sole-operator-fallback-model"
	createChannelSelectAutoGroupsChannel(t, db, 2401, "default", modelName)
	createChannelSelectAutoGroupsChannel(t, db, 2402, "default", modelName)
	setModelOperator(t, map[string]int{modelName: 2401})
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	newParam := func() *RetryParam {
		retry := 0
		return &RetryParam{
			Ctx:         ctx,
			TokenGroup:  "default",
			ModelName:   modelName,
			RequestPath: "/v1/chat/completions",
			Retry:       &retry,
		}
	}

	// Operator channel disabled: fall back to the default routing logic.
	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", 2401).Update("status", common.ChannelStatusManuallyDisabled).Error)
	model.CacheUpdateChannelStatus(2401, common.ChannelStatusManuallyDisabled)
	channel, _, err := CacheGetRandomSatisfiedChannel(newParam())
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2402, channel.Id)

	// Operator channel id pointing at a deleted/unknown channel: same fallback.
	setModelOperator(t, map[string]int{modelName: 999999})
	channel, _, err = CacheGetRandomSatisfiedChannel(newParam())
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Contains(t, []int{2401, 2402}, channel.Id)

	// A cooled operator candidate is unavailable as a preference; normal
	// selection still excludes it while another healthy candidate exists.
	setModelOperator(t, map[string]int{modelName: 2401})
	for i := 0; i < 5; i++ {
		RecordChannelAttemptOutcome(2401, modelName, true)
	}
	require.True(t, ChannelInErrorCooldown(2401, modelName))
	channel, _, err = CacheGetRandomSatisfiedChannel(newParam())
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2402, channel.Id)
}

func TestCacheGetRandomSatisfiedChannelSkipsSoleOperatorOutsideGroupPool(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	const modelName = "sole-operator-group-model"
	// The operator channel serves another group only, so pinning it would route
	// a request past its group pool and price it with the wrong group.
	createChannelSelectAutoGroupsChannel(t, db, 2601, "vip", modelName)
	createChannelSelectAutoGroupsChannel(t, db, 2602, "default", modelName)
	setModelOperator(t, map[string]int{modelName: 2601})
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	retry := 0
	param := &RetryParam{
		Ctx:         ctx,
		TokenGroup:  "default",
		ModelName:   modelName,
		RequestPath: "/v1/chat/completions",
		Retry:       &retry,
	}

	channel, selectGroup, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2602, channel.Id)
	assert.Equal(t, "default", selectGroup)
}

// Channels store models and groups as comma-separated text typed by hand, so a
// stray space after a comma used to end up inside the abilities rows and the
// memory-cache index, where the exact name the client sent can never match it.
// The whole selection pipeline must therefore key on the trimmed names.
func TestCacheGetRandomSatisfiedChannelMatchesTrimmedModelAndGroupNames(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	const modelName = "trimmed-name-model"

	createUntrimmedChannel := func(id int, priority int64, weight uint, groups string) {
		t.Helper()
		require.NoError(t, db.Create(&model.Channel{
			Id:       id,
			Type:     constant.ChannelTypeOpenAI,
			Key:      fmt.Sprintf("key-%d", id),
			Status:   common.ChannelStatusEnabled,
			Name:     fmt.Sprintf("untrimmed-channel-%d", id),
			Weight:   &weight,
			Models:   "trimmed-name-model , pad-model ",
			Group:    groups,
			Priority: &priority,
		}).Error)
		channel, err := model.GetChannelById(id, true)
		require.NoError(t, err)
		require.NoError(t, channel.UpdateAbilities(nil))
	}

	// Two groups written with a leading space each, plus a model list with a
	// trailing space on the name the client asks for.
	createUntrimmedChannel(2701, 10, 100, "default")
	createUntrimmedChannel(2702, 0, 100, " vip")
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	newParam := func(group string) *RetryParam {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
		retry := 0
		return &RetryParam{
			Ctx:         ctx,
			TokenGroup:  group,
			ModelName:   modelName,
			RequestPath: "/v1/chat/completions",
			Retry:       &retry,
		}
	}

	// The trimmed group name resolves to its own channel on the cache path.
	for _, group := range []string{"default", "vip"} {
		channel, selectGroup, err := CacheGetRandomSatisfiedChannel(newParam(group))
		require.NoError(t, err, "group=%s", group)
		require.NotNil(t, channel, "group=%s must resolve through the trimmed names", group)
		assert.Equal(t, group, selectGroup)
	}

	// The sole-operator gate looks the pinned channel up by exact group and model
	// before default routing runs, so an untrimmed row made the mapping silently
	// miss. The vip channel outranks nothing here, so pinning it must still win.
	setModelOperator(t, map[string]int{modelName: 2702})
	channel, selectGroup, err := CacheGetRandomSatisfiedChannel(newParam("vip"))
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2702, channel.Id)
	assert.Equal(t, "vip", selectGroup)
}

func TestCacheGetRandomSatisfiedChannelIgnoresOperatorForUnmappedModel(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	const mappedModel = "sole-operator-mapped-model"
	const otherModel = "sole-operator-unmapped-model"
	createChannelSelectAutoGroupsChannel(t, db, 2501, "default", mappedModel)
	createChannelSelectAutoGroupsChannel(t, db, 2502, "default", otherModel)
	setModelOperator(t, map[string]int{mappedModel: 2501})
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	retry := 0
	param := &RetryParam{
		Ctx:         ctx,
		TokenGroup:  "default",
		ModelName:   otherModel,
		RequestPath: "/v1/chat/completions",
		Retry:       &retry,
	}

	// A model without a mapping keeps the default routing logic untouched.
	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2502, channel.Id)
}

// TestChannelSelectionAgreesOnTrimmedChannelGroup follows a channel whose Group
// carries stray spaces from storage to billing: the ability rows, the cache
// index, the selected group and the request context must all name "vip".
func TestChannelSelectionAgreesOnTrimmedChannelGroup(t *testing.T) {
	const (
		modelName    = "padded-group-model"
		vipChannelID = 2701
	)
	tests := []struct {
		name string
		// legacy stores the channel the way pre-normalization code did: padded
		// raw columns and a padded ability row, healed by FixAbility.
		legacy bool
		// auto routes through the token auto-group list instead of the user's
		// multi-group pool.
		auto            bool
		wantUsingGroup  string
		wantStoredGroup string
	}{
		{name: "inserted channel in user group pool", wantUsingGroup: "vip", wantStoredGroup: "vip"},
		{name: "inserted channel in auto groups", auto: true, wantUsingGroup: "auto", wantStoredGroup: "vip"},
		{name: "legacy channel in user group pool", legacy: true, wantUsingGroup: "vip", wantStoredGroup: " vip "},
		{name: "legacy channel in auto groups", legacy: true, auto: true, wantUsingGroup: "auto", wantStoredGroup: " vip "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupChannelSelectAutoGroupsTest(t)
			vipPriority, defaultPriority := int64(10), int64(0)
			weight := uint(100)
			vipChannel := &model.Channel{
				Id: vipChannelID, Type: constant.ChannelTypeOpenAI, Key: "key-vip", Status: common.ChannelStatusEnabled,
				Name: "vip-channel", Weight: &weight, Models: modelName, Group: " vip ", Priority: &vipPriority,
			}
			defaultChannel := &model.Channel{
				Id: vipChannelID + 1, Type: constant.ChannelTypeOpenAI, Key: "key-default", Status: common.ChannelStatusEnabled,
				Name: "default-channel", Weight: &weight, Models: modelName, Group: "default", Priority: &defaultPriority,
			}
			require.NoError(t, defaultChannel.Insert())
			if tt.legacy {
				require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(vipChannel).Error)
				require.NoError(t, db.Create(&model.Ability{
					Group: " vip ", Model: modelName, ChannelId: vipChannelID, Enabled: true, Priority: &vipPriority, Weight: weight,
				}).Error)
				_, failed, err := model.FixAbility()
				require.NoError(t, err)
				require.Zero(t, failed)
			} else {
				require.NoError(t, vipChannel.Insert())
				model.InitChannelCache()
			}

			var stored model.Channel
			require.NoError(t, db.First(&stored, vipChannelID).Error)
			assert.Equal(t, tt.wantStoredGroup, stored.Group)
			var abilities []model.Ability
			require.NoError(t, db.Where("channel_id = ?", vipChannelID).Find(&abilities).Error)
			require.Len(t, abilities, 1)
			assert.Equal(t, "vip", abilities[0].Group)
			assert.Equal(t, modelName, abilities[0].Model)
			assert.True(t, model.IsChannelEnabledForGroupModel("vip", modelName, vipChannelID))
			assert.False(t, model.IsChannelEnabledForGroupModel(" vip ", modelName, vipChannelID))

			gin.SetMode(gin.TestMode)
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
			retry := 0
			param := &RetryParam{Ctx: ctx, TokenGroup: "default", ModelName: modelName, RequestPath: "/v1/chat/completions", Retry: &retry}
			if tt.auto {
				param.TokenGroup = "auto"
				common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip", "default"})
				common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)
			} else {
				common.SetContextKey(ctx, constant.ContextKeyUserGroups, []string{"default", "vip"})
			}
			common.SetContextKey(ctx, constant.ContextKeyUsingGroup, param.TokenGroup)

			channel, selectedGroup, err := CacheGetRandomSatisfiedChannel(param)
			require.NoError(t, err)
			require.NotNil(t, channel)
			assert.Equal(t, vipChannelID, channel.Id, "the higher priority vip channel must be reachable by its trimmed group")
			assert.Equal(t, "vip", selectedGroup)
			assert.Equal(t, tt.wantUsingGroup, common.GetContextKeyString(ctx, constant.ContextKeyUsingGroup))
			// The price helper bills the auto-group context value over the using
			// group, so that value decides the group ratio the request pays.
			billingGroup := common.GetContextKeyString(ctx, constant.ContextKeyAutoGroup)
			assert.Equal(t, "vip", billingGroup)
			assert.InDelta(t, 2.0, ratio_setting.GetGroupRatio(billingGroup), 1e-9)
		})
	}
}

func TestCacheGetRandomSatisfiedChannelDrainsPriorityTierBeforeDescending(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	resetChannelHealthForTest(t)
	const modelName = "tier-drain-model"
	createChannelSelectAutoGroupsChannelAt(t, db, 2501, "default", modelName, 10, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2502, "default", modelName, 10, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2503, "default", modelName, 0, 100)
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	param := &RetryParam{
		Ctx:         ctx,
		TokenGroup:  "default",
		ModelName:   modelName,
		RequestPath: "/v1/chat/completions",
		Retry:       common.GetPointer(0),
	}

	// One request walks both top-tier channels before it may use the lower
	// tier, and never repeats a channel it already attempted.
	tried := map[int]bool{}
	for i := 0; i < 2; i++ {
		channel, _, err := CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		require.NotNil(t, channel)
		assert.False(t, tried[channel.Id], "channel %d selected twice in one request", channel.Id)
		tried[channel.Id] = true
		param.MarkAttempt(channel)
		param.IncreaseRetry()
	}
	assert.Equal(t, map[int]bool{2501: true, 2502: true}, tried)

	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2503, channel.Id)

	// With no untried candidate left the selector reports exhaustion instead of
	// re-drawing a channel this request already failed.
	param.MarkAttempt(channel)
	channel, _, err = CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	assert.Nil(t, channel)
}

func TestCacheGetRandomSatisfiedChannelAutoGroupsShareOneCandidateWalk(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	resetChannelHealthForTest(t)
	const modelName = "auto-group-shared-budget-model"
	require.NoError(t, setting.UpdateMaxTokenAutoGroups("10"))
	createChannelSelectAutoGroupsChannelAt(t, db, 2511, "vip", modelName, 10, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2512, "vip", modelName, 0, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2513, "default", modelName, 20, 100)
	model.InitChannelCache()
	require.Equal(t, []string{"vip", "default"}, GetRequestAutoGroups(newAutoGroupsContext(t), "default"))

	gin.SetMode(gin.TestMode)

	// Without cross-group retry a request drains every tier of the first group
	// before the walk moves to the next one, and the request retry counter
	// never moves: group switches do not reset or add budget.
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip", "default"})
	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, false)
	param := newAutoGroupsRetryParam(ctx, modelName)
	var order []int
	var groups []string
	for range 3 {
		require.Equal(t, 0, param.GetRetry())
		channel, group, err := CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		require.NotNil(t, channel)
		order = append(order, channel.Id)
		groups = append(groups, group)
		param.MarkAttempt(channel)
	}
	assert.Equal(t, []int{2511, 2512, 2513}, order)
	assert.Equal(t, []string{"vip", "vip", "default"}, groups)

	// With cross-group retry enabled, the next selection begins at default.
	ctx, _ = gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip", "default"})
	common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, true)
	param = newAutoGroupsRetryParam(ctx, modelName)
	param.MarkAttemptStarted()
	first, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, 2511, first.Id)
	param.MarkAttempt(first)
	second, group, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.Equal(t, 2513, second.Id)
	assert.Equal(t, "default", group)
	param.MarkAttempt(second)

	// The walk ends once every group candidate was attempted; it never
	// re-draws a channel this request already failed.
	param.MarkAttempt(&model.Channel{Id: 2513})
	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	assert.Nil(t, channel)
}

func newAutoGroupsContext(t *testing.T) *gin.Context {
	t.Helper()
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, []string{"vip", "default"})
	return ctx
}

func TestCacheGetRandomSatisfiedChannelServesBreakerCandidateOnlyAfterAttempt(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	resetChannelHealthForTest(t)
	const modelName = "breaker-after-attempt-model"
	createChannelSelectAutoGroupsChannel(t, db, 2521, "default", modelName)
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyUserId, 12)
	ctx.Set("id", 12)
	for range 5 {
		RecordUserChannelFailure(12, 2521, "upstream_error", "failure")
	}
	require.Equal(t, []int{2521}, UserExcludedChannelIDs(12))
	param := &RetryParam{
		Ctx:         ctx,
		TokenGroup:  "default",
		ModelName:   modelName,
		RequestPath: "/v1/chat/completions",
		Retry:       common.GetPointer(0),
	}

	// Before the request reached any channel the breaker refuses it.
	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.ErrorIs(t, err, model.ErrUserChannelsExhausted)
	assert.Nil(t, channel)

	// Once the request is already attempting, the breaker-excluded channel is
	// the last resort rather than a reason to sit on a synthetic error.
	param.MarkAttemptStarted()
	channel, _, err = CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2521, channel.Id)
	assert.True(t, RequestServedBySoftFallback(ctx))
}

func TestRetryParamChannelExhaustedFollowsMultiKeyPositions(t *testing.T) {
	channel := &model.Channel{
		Id:  2531,
		Key: "first\nsecond\nthird",
		ChannelInfo: model.ChannelInfo{
			IsMultiKey:         true,
			MultiKeySize:       3,
			MultiKeyStatusList: map[int]int{2: common.ChannelStatusManuallyDisabled},
		},
	}
	ctx := func(index int) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		common.SetContextKey(c, constant.ContextKeyChannelMultiKeyIndex, index)
		return c
	}
	param := &RetryParam{Ctx: ctx(0)}
	assert.False(t, param.ChannelExhausted(channel), "an untouched multi-key channel is selectable")

	param.MarkAttempt(channel)
	assert.False(t, param.ChannelExhausted(channel), "a second enabled key remains")

	// A disabled key does not count as a retry unit, so it cannot keep the
	// channel selectable after the enable keys are used.
	param.Ctx = ctx(2)
	param.MarkAttempt(channel)
	param.Ctx = ctx(1)
	param.MarkAttempt(channel)
	assert.True(t, param.ChannelExhausted(channel))

	single := &model.Channel{Id: 2532, Key: "only"}
	param.MarkAttempt(single)
	assert.True(t, param.ChannelExhausted(single))
}

func setChannelMultimodalFallback(t *testing.T, db *gorm.DB, id int, rules ...dto.MultimodalFallbackRule) {
	t.Helper()
	var channel model.Channel
	require.NoError(t, db.First(&channel, id).Error)
	settings := channel.GetOtherSettings()
	settings.MultimodalFallback = &dto.MultimodalFallbackConfig{Rules: rules}
	channel.SetOtherSettings(settings)
	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", id).Update("settings", channel.OtherSettings).Error)
}

func newMultimodalFallbackParam(group, modelName string, multimodal bool) *RetryParam {
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyRequestHasMultimodal, multimodal)
	return &RetryParam{
		Ctx:         ctx,
		TokenGroup:  group,
		ModelName:   modelName,
		RequestPath: "/v1/chat/completions",
		Retry:       common.GetPointer(0),
	}
}

func TestCacheGetRandomSatisfiedChannelHonorsOrderedMultimodalFallbackTargets(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	resetChannelHealthForTest(t)
	const modelName = "multimodal-fallback-order-model"
	// The source channel is the only highest-priority tier, so only the
	// fallback rule can move a media-bearing request off it.
	createChannelSelectAutoGroupsChannelAt(t, db, 2701, "default", modelName, 40, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2702, "default", modelName, 30, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2703, "default", modelName, 20, 100)
	// The first target is disabled, so the second declared target answers even
	// though default routing would have preferred neither.
	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", 2702).Update("status", common.ChannelStatusManuallyDisabled).Error)
	setChannelMultimodalFallback(t, db, 2701, dto.MultimodalFallbackRule{
		Model: modelName,
		Targets: []dto.MultimodalFallbackTarget{
			{ChannelID: 2702},
			{ChannelID: 2703},
		},
	})
	model.InitChannelCache()

	param := newMultimodalFallbackParam("default", modelName, true)
	// The distributor selected the source channel and attempt 0 reached it.
	common.SetContextKey(param.Ctx, constant.ContextKeySelectedChannel, mustCacheChannel(t, 2701))
	param.MarkAttempt(mustCacheChannel(t, 2701))

	for range 6 {
		channel, selectGroup, err := CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		require.NotNil(t, channel)
		assert.Equal(t, 2703, channel.Id)
		assert.Equal(t, "default", selectGroup)
	}

	// A text-only context keeps the default routing; it is a first selection,
	// so nothing has been attempted and the source channel is still eligible.
	textOnly := newMultimodalFallbackParam("default", modelName, false)
	channel, _, err := CacheGetRandomSatisfiedChannel(textOnly)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2701, channel.Id)
}

func TestCacheGetRandomSatisfiedChannelPinsFallbackTargetModel(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	resetChannelHealthForTest(t)
	const modelName = "multimodal-source-model"
	const targetModel = "multimodal-text-vl"
	createChannelSelectAutoGroupsChannelAt(t, db, 2711, "default", modelName, 0, 100)
	// The target channel serves a different model than the request names.
	const targetChannelModel = "shared-target-model"
	createChannelSelectAutoGroupsChannelAt(t, db, 2712, "default", targetChannelModel, 10, 100)
	setChannelMultimodalFallback(t, db, 2711, dto.MultimodalFallbackRule{
		Model:   modelName,
		Targets: []dto.MultimodalFallbackTarget{{ChannelID: 2712, Model: targetModel}},
	})
	model.InitChannelCache()

	param := newMultimodalFallbackParam("default", modelName, true)
	common.SetContextKey(param.Ctx, constant.ContextKeySelectedChannel, mustCacheChannel(t, 2711))
	param.MarkAttempt(mustCacheChannel(t, 2711))

	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2712, channel.Id)
	assert.Equal(t, targetModel, common.GetContextKeyString(param.Ctx, constant.ContextKeyMultimodalFallbackModel))

	// With every declared target unusable the request must not loop back to the
	// source channel it already attempted, and the normal walk never pins an
	// upstream model.
	fallback := newMultimodalFallbackParam("default", modelName, true)
	common.SetContextKey(fallback.Ctx, constant.ContextKeySelectedChannel, mustCacheChannel(t, 2711))
	fallback.MarkAttempt(mustCacheChannel(t, 2711))
	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", 2712).Update("status", common.ChannelStatusManuallyDisabled).Error)
	model.InitChannelCache()
	channel, _, err = CacheGetRandomSatisfiedChannel(fallback)
	require.NoError(t, err)
	assert.Nil(t, channel, "the source channel is not retried while the context still carries media")
	assert.Empty(t, common.GetContextKeyString(fallback.Ctx, constant.ContextKeyMultimodalFallbackModel))
}

func TestCacheGetRandomSatisfiedChannelReroutesModelOnlyFallbackTarget(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	resetChannelHealthForTest(t)
	const modelName = "multimodal-source-model"
	const targetModel = "multimodal-routed-model"
	createChannelSelectAutoGroupsChannelAt(t, db, 2751, "default", modelName, 40, 100)
	// Only the target model's channel serves the replacement model, so the
	// regular walk must select it after the model changes.
	createChannelSelectAutoGroupsChannelAt(t, db, 2752, "default", targetModel, 20, 100)
	setChannelMultimodalFallback(t, db, 2751, dto.MultimodalFallbackRule{
		Model:   modelName,
		Targets: []dto.MultimodalFallbackTarget{{Model: targetModel}},
	})
	model.InitChannelCache()

	param := newMultimodalFallbackParam("default", modelName, true)
	common.SetContextKey(param.Ctx, constant.ContextKeySelectedChannel, mustCacheChannel(t, 2751))
	param.MarkAttempt(mustCacheChannel(t, 2751))

	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2752, channel.Id, "a model-only target is routed like a fresh request for that model")
	assert.Equal(t, targetModel, common.GetContextKeyString(param.Ctx, constant.ContextKeyMultimodalFallbackModel))

	// Without any channel serving the replacement model the target is skipped
	// and the regular walk keeps the requested model.
	missing := newMultimodalFallbackParam("default", modelName, true)
	common.SetContextKey(missing.Ctx, constant.ContextKeySelectedChannel, mustCacheChannel(t, 2751))
	missing.MarkAttempt(mustCacheChannel(t, 2751))
	common.SetContextKey(missing.Ctx, constant.ContextKeyMultimodalFallbackModel, "")
	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", 2752).Update("status", common.ChannelStatusManuallyDisabled).Error)
	model.InitChannelCache()
	channel, _, err = CacheGetRandomSatisfiedChannel(missing)
	require.NoError(t, err)
	assert.Nil(t, channel, "the source channel is not retried, and no other channel serves the requested model")
	assert.Empty(t, common.GetContextKeyString(missing.Ctx, constant.ContextKeyMultimodalFallbackModel))
}

func TestCacheGetRandomSatisfiedChannelMatchesFallbackRuleByBaseModelName(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	resetChannelHealthForTest(t)
	const modelName = "claude-multimodal-named-model"
	const targetModel = "claude-multimodal-named-target"
	// The requested model carries a reasoning spelling; the channel cache folds
	// it onto the base model, so the request lands on the channel that declares
	// the rule for the base model.
	createChannelSelectAutoGroupsChannelAt(t, db, 2791, "default", modelName, 40, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2792, "default", targetModel, 10, 100)
	setChannelMultimodalFallback(t, db, 2791, dto.MultimodalFallbackRule{
		Model:   modelName,
		Targets: []dto.MultimodalFallbackTarget{{Model: targetModel}},
	})
	model.InitChannelCache()

	for _, requested := range []string{modelName + "@thinking:on", modelName + "-thinking"} {
		param := newMultimodalFallbackParam("default", requested, true)
		channel, _, err := CacheGetRandomSatisfiedChannel(param)
		require.NoError(t, err)
		require.NotNil(t, channel, "requested model %q must take the rule of its base model", requested)
		assert.Equal(t, 2792, channel.Id)
		assert.Equal(t, targetModel, common.GetContextKeyString(param.Ctx, constant.ContextKeyMultimodalFallbackModel))

		// A text-only request in the same spelling keeps the declaring channel.
		textOnly := newMultimodalFallbackParam("default", requested, false)
		channel, _, err = CacheGetRandomSatisfiedChannel(textOnly)
		require.NoError(t, err)
		require.NotNil(t, channel)
		assert.Equal(t, 2791, channel.Id)
	}
}

// A model operator mapping pins a model to one channel for every request. A
// media request whose channel cannot accept media must still follow that
// channel's fallback rule: the operator shortcut must not bypass it.
func TestCacheGetRandomSatisfiedChannelAppliesFallbackToOperatorChannel(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	resetChannelHealthForTest(t)
	const modelName = "multimodal-operator-model"
	const targetModel = "multimodal-operator-target"
	// The operator channel is conditioned and serves the model the rule names.
	createChannelSelectAutoGroupsChannelAt(t, db, 2795, "default", modelName, 0, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2796, "default", targetModel, 10, 100)
	setModelOperator(t, map[string]int{modelName: 2795})
	setChannelMultimodalFallback(t, db, 2795, dto.MultimodalFallbackRule{
		Model:   modelName,
		Targets: []dto.MultimodalFallbackTarget{{Model: targetModel}},
	})
	model.InitChannelCache()

	param := newMultimodalFallbackParam("default", modelName, true)
	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2796, channel.Id)
	assert.Equal(t, targetModel, common.GetContextKeyString(param.Ctx, constant.ContextKeyMultimodalFallbackModel))

	// A text-only request keeps the operator channel.
	textOnly := newMultimodalFallbackParam("default", modelName, false)
	channel, _, err = CacheGetRandomSatisfiedChannel(textOnly)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2795, channel.Id)
}

// The distributor selects a channel before any attempt exists, so the first
// attempt of a media request starts from a fresh RetryParam: it has no attempt
// history and no selected source channel. The rule must still apply.
func TestCacheGetRandomSatisfiedChannelAppliesFallbackBeforeAnyAttempt(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	resetChannelHealthForTest(t)
	const modelName = "multimodal-fresh-source-model"
	const targetModel = "multimodal-fresh-target-model"
	// The source channel is the only candidate for the requested model, so any
	// attempt would land on it.
	createChannelSelectAutoGroupsChannelAt(t, db, 2761, "default", modelName, 40, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2762, "default", targetModel, 20, 100)
	setChannelMultimodalFallback(t, db, 2761, dto.MultimodalFallbackRule{
		Model:   modelName,
		Targets: []dto.MultimodalFallbackTarget{{Model: targetModel}},
	})
	model.InitChannelCache()

	// The distributor's first selection: nothing attempted, no cached source.
	param := newMultimodalFallbackParam("default", modelName, true)
	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2762, channel.Id)
	assert.Equal(t, targetModel, common.GetContextKeyString(param.Ctx, constant.ContextKeyMultimodalFallbackModel))
}

// A media request whose pool holds only channels that refuse media for the
// model cannot be served by the requested model; the most preferred such
// channel's rule decides where it goes.
func TestCacheGetRandomSatisfiedChannelUsesFallbackWhenPoolIsConditioned(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	resetChannelHealthForTest(t)
	const modelName = "multimodal-conditioned-model"
	const targetModel = "multimodal-conditioned-target"
	createChannelSelectAutoGroupsChannelAt(t, db, 2771, "default", modelName, 40, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2772, "default", modelName, 30, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2773, "default", targetModel, 10, 100)
	for _, id := range []int{2771, 2772} {
		setChannelMultimodalFallback(t, db, id, dto.MultimodalFallbackRule{
			Model:   modelName,
			Targets: []dto.MultimodalFallbackTarget{{Model: targetModel}},
		})
	}
	model.InitChannelCache()

	param := newMultimodalFallbackParam("default", modelName, true)
	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2773, channel.Id)

	// A text-only request keeps the conditioned channels.
	textOnly := newMultimodalFallbackParam("default", modelName, false)
	channel, _, err = CacheGetRandomSatisfiedChannel(textOnly)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Contains(t, []int{2771, 2772}, channel.Id)
}

// While a media request is following a fallback, the regular walk must not
// serve it on another channel that also refuses media for the model.
func TestCacheGetRandomSatisfiedChannelHoldsConditionedChannelsAfterFallback(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	resetChannelHealthForTest(t)
	const modelName = "multimodal-held-model"
	const targetModel = "multimodal-held-target"
	createChannelSelectAutoGroupsChannelAt(t, db, 2781, "default", modelName, 40, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2782, "default", modelName, 30, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2783, "default", targetModel, 10, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2784, "default", targetModel, 5, 100)
	for _, id := range []int{2781, 2782} {
		setChannelMultimodalFallback(t, db, id, dto.MultimodalFallbackRule{
			Model:   modelName,
			Targets: []dto.MultimodalFallbackTarget{{Model: targetModel}},
		})
	}
	model.InitChannelCache()

	// Attempt 0 already moved to 2783; the target's channel failed and the
	// retry must pick the other target-model channel, not a conditioned one.
	param := newMultimodalFallbackParam("default", modelName, true)
	param.PreferMultimodalFallback = true
	param.MarkAttempt(mustCacheChannel(t, 2783))

	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2784, channel.Id)
}

func TestCacheGetRandomSatisfiedChannelSkipsCooledFallbackTargetModel(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	resetChannelHealthForTest(t)
	const modelName = "multimodal-cooled-target-model"
	const targetModel = "multimodal-cooled-upstream"
	createChannelSelectAutoGroupsChannelAt(t, db, 2721, "default", modelName, 0, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2722, "default", modelName, 10, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2723, "default", modelName, 20, 100)
	setChannelMultimodalFallback(t, db, 2721, dto.MultimodalFallbackRule{
		Model: modelName,
		Targets: []dto.MultimodalFallbackTarget{
			{ChannelID: 2722, Model: targetModel},
			{ChannelID: 2723},
		},
	})
	model.InitChannelCache()

	// A previous attempt failed on the first target's pinned upstream model, so
	// that pair is cooling down while the target channel itself stays enabled.
	RecordChannelModelMissing(2722, targetModel)
	RecordChannelModelMissing(2722, targetModel)
	require.True(t, ChannelInErrorCooldown(2722, targetModel))

	param := newMultimodalFallbackParam("default", modelName, true)
	common.SetContextKey(param.Ctx, constant.ContextKeySelectedChannel, mustCacheChannel(t, 2721))
	param.MarkAttempt(mustCacheChannel(t, 2721))

	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2723, channel.Id, "the cooled target is passed over for the next declared target")
	assert.Empty(t, common.GetContextKeyString(param.Ctx, constant.ContextKeyMultimodalFallbackModel))
}

func TestCacheGetRandomSatisfiedChannelSoleOperatorKeepsFallbackRule(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	resetChannelHealthForTest(t)
	const modelName = "multimodal-operator-fallback-model"
	createChannelSelectAutoGroupsChannelAt(t, db, 2731, "default", modelName, 0, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2732, "default", modelName, 10, 100)
	setChannelMultimodalFallback(t, db, 2731, dto.MultimodalFallbackRule{
		Model:   modelName,
		Targets: []dto.MultimodalFallbackTarget{{ChannelID: 2732}},
	})
	setModelOperator(t, map[string]int{modelName: 2731})
	model.InitChannelCache()

	// A media-bearing request reaches the operator channel, so its rule applies
	// to the attempt after it.
	param := newMultimodalFallbackParam("default", modelName, true)
	common.SetContextKey(param.Ctx, constant.ContextKeySelectedChannel, mustCacheChannel(t, 2731))
	param.MarkAttempt(mustCacheChannel(t, 2731))
	channel, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2732, channel.Id)

	// A text-only first selection keeps the sole operator channel.
	textOnly := newMultimodalFallbackParam("default", modelName, false)
	channel, _, err = CacheGetRandomSatisfiedChannel(textOnly)
	require.NoError(t, err)
	require.NotNil(t, channel)
	assert.Equal(t, 2731, channel.Id)
}

func TestSelectChannelForRequestSkipsSourceAffinityForMultimodalFallback(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	resetChannelHealthForTest(t)
	const modelName = "multimodal-affinity-fallback-model"
	createChannelSelectAutoGroupsChannelAt(t, db, 2741, "default", modelName, 0, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2742, "default", modelName, 10, 100)
	setChannelMultimodalFallback(t, db, 2741, dto.MultimodalFallbackRule{
		Model:   modelName,
		Targets: []dto.MultimodalFallbackTarget{{ChannelID: 2742}},
	})

	affinitySetting := operation_setting.GetChannelAffinitySetting()
	originalAffinity := *affinitySetting
	t.Cleanup(func() { *affinitySetting = originalAffinity })
	affinitySetting.Enabled = true
	affinitySetting.SessionMode = "prefer"
	affinitySetting.DefaultTTLSeconds = 60
	affinitySetting.Rules = []operation_setting.ChannelAffinityRule{{
		Name:       "multimodal-affinity-fallback-rule",
		ModelRegex: []string{"^" + modelName + "$"},
		KeySources: []operation_setting.ChannelAffinityKeySource{{Type: "request_header", Key: "X-Session"}},
	}}
	model.InitChannelCache()

	// The session is bound to the source channel by an earlier text-only
	// request; one lookup seeds the cache key the affinity helpers read.
	textOnly := newSessionCtxForTest()
	common.SetContextKey(textOnly, constant.ContextKeyRequestHasMultimodal, false)
	_, _ = GetPreferredChannelByAffinity(textOnly, modelName, "default")
	RecordChannelAffinity(textOnly, 2741)
	preferred, found := GetPreferredChannelByAffinity(textOnly, modelName, "default")
	require.True(t, found)
	require.Equal(t, 2741, preferred)

	// The source channel fails once for this request, so it is the rule's
	// source, and the sticky session may not send the media back to it.
	multimodal := newSessionCtxForTest()
	common.SetContextKey(multimodal, constant.ContextKeyRequestHasMultimodal, true)
	source := mustCacheChannel(t, 2741)
	common.SetContextKey(multimodal, constant.ContextKeySelectedChannel, source)
	retry := &RetryParam{
		Ctx:         multimodal,
		TokenGroup:  "default",
		ModelName:   modelName,
		RequestPath: "/v1/chat/completions",
		Retry:       common.GetPointer(0),
	}
	retry.MarkAttempt(source)

	channel, _, selectErr := SelectChannelForRequest(multimodal, modelName, retry)
	require.Nil(t, selectErr)
	require.NotNil(t, channel)
	assert.Equal(t, 2742, channel.Id)
}

func newSessionCtxForTest() *gin.Context {
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	request := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	request.Header.Set("X-Session", "session-1")
	ctx.Request = request
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	return ctx
}

func mustCacheChannel(t *testing.T, id int) *model.Channel {
	t.Helper()
	channel, err := model.CacheGetChannel(id)
	require.NoError(t, err)
	require.NotNil(t, channel)
	return channel
}

// The retry loop selects a new channel for every attempt of a media request.
// An attempt whose rule target was already used by this request leaves the
// remaining attempts to the normal walk, which may offer channels that do not
// serve the fallback model at all. Those attempts must stay under the rule's
// model: a channel that refuses media is the only reason the request left the
// requested model, and sending the requested model to a target of the rule
// fails at the upstream with "model not found" instead of serving the fallback.
func TestCacheGetRandomSatisfiedChannelPinsFallbackModelForLaterAttempts(t *testing.T) {
	db := setupChannelSelectAutoGroupsTest(t)
	setupModelOperatorSetting(t)
	resetChannelHealthForTest(t)
	const modelName = "multimodal-late-attempt-model"
	const targetModel = "multimodal-late-attempt-target"
	// The source refuses media and is the only channel of the requested model.
	createChannelSelectAutoGroupsChannelAt(t, db, 2811, "default", modelName, 10, 100)
	// Two channels serve the fallback model, so a later attempt can use the
	// second one after the first failed.
	createChannelSelectAutoGroupsChannelAt(t, db, 2812, "default", targetModel, 0, 100)
	createChannelSelectAutoGroupsChannelAt(t, db, 2813, "default", targetModel, 0, 100)
	setChannelMultimodalFallback(t, db, 2811, dto.MultimodalFallbackRule{
		Model:   modelName,
		Targets: []dto.MultimodalFallbackTarget{{Model: targetModel}},
	})
	model.InitChannelCache()

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyRequestHasMultimodal, true)
	source := mustCacheChannel(t, 2811)
	param := &RetryParam{
		Ctx:         ctx,
		TokenGroup:  "default",
		ModelName:   modelName,
		RequestPath: "/v1/chat/completions",
		Retry:       common.GetPointer(1),
	}
	param.MarkAttempt(source)

	first, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, first)
	require.Contains(t, []int{2812, 2813}, first.Id)
	assert.Equal(t, targetModel, common.GetContextKeyString(param.Ctx, constant.ContextKeyMultimodalFallbackModel))

	// The first target failed at the upstream; the next attempt replaces the
	// attempt history the retry loop rebuilds, so the earlier target no longer
	// counts as tried.
	param.MarkAttempt(first)
	param.TriedChannelIDs = map[int]struct{}{2811: {}, first.Id: {}}

	second, _, err := CacheGetRandomSatisfiedChannel(param)
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.NotEqual(t, first.Id, second.Id)
	assert.Equal(t, targetModel, common.GetContextKeyString(param.Ctx, constant.ContextKeyMultimodalFallbackModel))
}
