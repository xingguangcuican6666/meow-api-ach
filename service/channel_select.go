package service

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

func GetChannelConstraints(c *gin.Context) *dto.ChannelConstraints {
	if c == nil {
		return &dto.ChannelConstraints{}
	}
	if existing, ok := common.GetContextKeyType[*dto.ChannelConstraints](c, constant.ContextKeyChannelConstraints); ok && existing != nil {
		return existing
	}
	constraints := &dto.ChannelConstraints{}
	common.SetContextKey(c, constant.ContextKeyChannelConstraints, constraints)
	return constraints
}

func AppendTaskPluginIdentityFilter(c *gin.Context, pluginKey string) {
	if c == nil {
		return
	}
	channelTypes, pluginKeys := pinnedTaskPluginIdentities(c, pluginKey)
	GetChannelConstraints(c).AddFilter(dto.ChannelFilter{
		Kind:                   dto.FilterTaskPluginIdentity,
		TaskPluginKey:          pluginKey,
		TaskPluginChannelTypes: channelTypes,
		TaskPluginKeys:         pluginKeys,
	})
}

type RetryParam struct {
	Ctx          *gin.Context
	TokenGroup   string
	ModelName    string
	RequestPath  string
	Retry        *int
	resetNextTry bool
}

func (p *RetryParam) GetRetry() int {
	if p.Retry == nil {
		return 0
	}
	return *p.Retry
}

func (p *RetryParam) SetRetry(retry int) {
	p.Retry = &retry
}

func (p *RetryParam) IncreaseRetry() {
	if p.resetNextTry {
		p.resetNextTry = false
		return
	}
	if p.Retry == nil {
		p.Retry = new(int)
	}
	*p.Retry++
}

func (p *RetryParam) ResetRetryNextTry() {
	p.resetNextTry = true
}

// RequestServedBySoftFallback reports whether the channel the request is
// currently using was served despite a health exclusion.
func RequestServedBySoftFallback(c *gin.Context) bool {
	kind, _ := common.GetContextKeyType[model.FallbackKind](c, constant.ContextKeyChannelFallback)
	return kind == model.FallbackSoft
}

// BeginChannelAttempt records that a channel was just selected and its context
// is ready for the upstream call. The selection's health outcome is logged
// here, so every transport reports a last-resort serve the same way, and a
// stale outcome is never carried into a later attempt.
func BeginChannelAttempt(c *gin.Context, channel *model.Channel, group string) {
	if RequestServedBySoftFallback(c) {
		logger.LogWarn(c, "cooldown channel served as last resort: model=%s channel=#%d", common.GetContextKeyString(c, constant.ContextKeyOriginalModel), channel.Id)
	}
	RequestPolicy(c).BeginAttempt(channel, group)
}

// structuralFilters returns the request's structural filters, which every
// candidate must satisfy before it can be selected.
func structuralFilters(param *RetryParam) []dto.ChannelFilter {
	return slices.Clone(GetChannelConstraints(param.Ctx).Filters)
}

// CacheGetRandomSatisfiedChannel selects the channel for one attempt of a
// request. Operator pinning (first attempt only) and the health ladder come
// first, then the group walk:
//
// For "auto" tokenGroup with cross-group Retry enabled, each group exhausts its
// priorities before the retry loop moves on to the next group; the current
// group index lives in ContextKeyAutoGroupIndex. For any other group, the
// request selects from its group pool (the user's own group plus the groups the
// admin assigned) and the priority tier comes straight from the retry counter.
//
// The health ladder serves a skipped pair only when it is the last thing that
// can answer: a single healthy candidate is always served, a pool where only
// cooldown-skipped pairs remain is served from the pair that recovers soonest
// (recorded as model.FallbackSoft) unless routing_setting.last_resort_mode is
// "fail_fast", and a pool where every candidate is hard-broken for this user is
// reported as model.ErrUserChannelsExhausted.
func CacheGetRandomSatisfiedChannel(param *RetryParam) (*model.Channel, string, error) {
	common.SetContextKey(param.Ctx, constant.ContextKeyChannelFallback, model.FallbackNone)
	if operator := tryModelOperatorChannel(param, structuralFilters(param)); operator != nil {
		logger.LogDebug(param.Ctx, "model %s routed to sole operator channel #%d", param.ModelName, operator.Id)
		return operator, alignSelectedGroup(param, selectionGroups(param), operator, param.TokenGroup), nil
	}
	return selectChannelWithFilters(param, structuralFilters(param))
}

// selectChannelWithFilters walks the candidate pool and applies the health
// ladder. Structural filters always apply; health exclusions only narrow the
// pool while something healthy or softly skipped remains.
func selectChannelWithFilters(param *RetryParam, filters []dto.ChannelFilter) (*model.Channel, string, error) {
	if param.TokenGroup == "auto" {
		return selectAutoGroupChannel(param, filters)
	}
	// When the request does not pin a token group, the user's own group pool
	// (primary + admin-assigned extras) is the selection pool.
	groups := []string{param.TokenGroup}
	userGroup := common.GetContextKeyString(param.Ctx, constant.ContextKeyUserGroup)
	if param.TokenGroup == userGroup {
		if userGroups, ok := common.GetContextKeyType[[]string](param.Ctx, constant.ContextKeyUserGroups); ok && len(userGroups) > 1 {
			groups = userGroups
		}
	}
	selection, err := selectCandidates(param, groups, param.GetRetry(), filters)
	if err != nil {
		return nil, param.TokenGroup, err
	}
	if selection == nil {
		return nil, param.TokenGroup, nil
	}
	return selection.Channel, alignSelectedGroup(param, groups, selection.Channel, param.TokenGroup), nil
}

// selectAutoGroupChannel crawls the token's auto-group list, giving each group
// its own priority tier before moving on.
func selectAutoGroupChannel(param *RetryParam, filters []dto.ChannelFilter) (*model.Channel, string, error) {
	userGroup := common.GetContextKeyString(param.Ctx, constant.ContextKeyUserGroup)
	autoGroups := GetRequestAutoGroups(param.Ctx, userGroup)
	if len(autoGroups) == 0 {
		return nil, param.TokenGroup, errors.New("auto groups is not enabled")
	}
	startGroupIndex := 0
	if lastGroupIndex, exists := common.GetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex); exists {
		if idx, ok := lastGroupIndex.(int); ok {
			startGroupIndex = idx
		}
	}
	crossGroupRetry := common.GetContextKeyBool(param.Ctx, constant.ContextKeyTokenCrossGroupRetry)
	var softFallback *model.Candidate
	var softGroup string
	breakerExhausted := false
	for i := startGroupIndex; i < len(autoGroups); i++ {
		autoGroup := autoGroups[i]
		// A group reached later in the walk starts from its own highest tier.
		priorityRetry := param.GetRetry()
		if i > startGroupIndex {
			priorityRetry = 0
		}
		logger.LogDebug(param.Ctx, "Auto selecting group: %s, priorityRetry: %d", autoGroup, priorityRetry)
		selection, selectErr := selectCandidates(param, []string{autoGroup}, priorityRetry, filters)
		if selectErr != nil {
			// A later group may still answer when this one is emptied by the
			// user breaker; the walk keeps climbing and reports the error only
			// once no group produced a channel.
			if !errors.Is(selectErr, model.ErrUserChannelsExhausted) {
				return nil, autoGroup, selectErr
			}
			logger.LogDebug(param.Ctx, "Every candidate in group %s is hard-broken for this user, trying next group", autoGroup)
			common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i+1)
			param.SetRetry(0)
			breakerExhausted = true
			continue
		}
		if selection == nil {
			logger.LogDebug(param.Ctx, "No available channel in group %s for model %s at priorityRetry %d, trying next group", autoGroup, param.ModelName, priorityRetry)
			common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i+1)
			param.SetRetry(0)
			continue
		}
		if RequestServedBySoftFallback(param.Ctx) && i < len(autoGroups)-1 {
			// The group only had cooled pairs left. A cooling pair is the last
			// resort of the whole walk, never of one group: remember it and
			// keep climbing, so a healthy later group wins.
			softFallback, softGroup = selection, autoGroup
			common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i+1)
			param.SetRetry(0)
			continue
		}
		// A healthy later group supersedes the cooling pair an earlier group
		// offered as its last resort.
		common.SetContextKey(param.Ctx, constant.ContextKeyChannelFallback, model.FallbackNone)
		common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroup, autoGroup)
		logger.LogDebug(param.Ctx, "Auto selected group: %s", autoGroup)
		if retryTimes := model.CurrentRequestPolicy().Routing.RetryTimes; crossGroupRetry && priorityRetry >= retryTimes {
			// The current group used its whole retry window; the next attempt
			// starts in the next group.
			logger.LogDebug(param.Ctx, "Current group %s retries exhausted (priorityRetry=%d >= RetryTimes=%d), preparing switch to next group for next retry", autoGroup, priorityRetry, retryTimes)
			common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i+1)
			param.SetRetry(0)
			param.ResetRetryNextTry()
		} else {
			common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i)
		}
		return selection.Channel, autoGroup, nil
	}
	if softFallback != nil {
		common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroup, softGroup)
		common.SetContextKey(param.Ctx, constant.ContextKeyChannelFallback, model.FallbackSoft)
		return softFallback.Channel, softGroup, nil
	}
	if breakerExhausted {
		return nil, param.TokenGroup, model.ErrUserChannelsExhausted
	}
	return nil, param.TokenGroup, nil
}

// selectCandidates runs the health ladder over the candidates of groups and
// returns nil without an error when the pool is empty after the structural
// filters. The ladder serves, in order: the candidates outside every health
// exclusion; when only cooled pairs remain, the pair that recovers soonest
// (unless last_resort_mode is fail_fast); and when every candidate is
// hard-broken for this user, nothing and ErrUserChannelsExhausted.
func selectCandidates(param *RetryParam, groups []string, retry int, filters []dto.ChannelFilter) (*model.Candidate, error) {
	candidates, matchedModel, err := model.CandidatesForModel(groups, param.ModelName, filters)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	soft := channelSoftExclusions(param, matchedModel)
	healthy := soft.healthy(candidates)
	if len(healthy) > 0 {
		return pickCandidate(healthy, retry, matchedModel), nil
	}
	if len(soft.entries) > 0 {
		unblocked := soft.withoutBreaker(candidates)
		if len(unblocked) > 0 {
			if model.CurrentRequestPolicy().Routing.LastResortMode == "fail_fast" {
				return nil, nil
			}
			return serveSoftFallback(param, unblocked, soft, retry, matchedModel), nil
		}
	}
	if len(soft.breaker) > 0 {
		// Every candidate is failing for this user. The breaker pauses until a
		// channel recovers instead of stranding the request on one channel.
		return nil, model.ErrUserChannelsExhausted
	}
	return nil, nil
}

// serveSoftFallback serves the cooled pair that recovers soonest when nothing
// else can answer, so the longest-lived failure does not absorb every request.
func serveSoftFallback(param *RetryParam, candidates []model.Candidate, soft healthExclusions, retry int, matchedModel string) *model.Candidate {
	var soonest *model.Candidate
	for i, candidate := range candidates {
		until, skipped := soft.entries[candidate.Channel.Id]
		if !skipped {
			continue
		}
		if soonest == nil || until < soft.entries[soonest.Channel.Id] {
			soonest = &candidates[i]
		}
	}
	if soonest == nil {
		return pickCandidate(candidates, retry, matchedModel)
	}
	common.SetContextKey(param.Ctx, constant.ContextKeyChannelFallback, model.FallbackSoft)
	return soonest
}

// pickCandidate returns the weighted pick among eligibility-filtered
// candidates, or nil when none survive the structural filters.
func pickCandidate(eligible []model.Candidate, retry int, matchedModel string) *model.Candidate {
	candidate, ok := model.SelectCandidate(eligible, retry, matchedModel)
	if !ok {
		return nil
	}
	return &candidate
}

// healthExclusions is the health view of one selection: the channels the user
// breaker hard-excludes and the (channel, model) pairs in cooldown, mapped to
// the unix second they recover.
type healthExclusions struct {
	breaker []int
	entries map[int]int64
}

// channelSoftExclusions resolves the cooldown state of the requested model and
// the requesting user's breaker into the health view. The breaker is a hard
// exclusion: a channel that keeps failing for this user is skipped for that
// user only. The cooldown is soft because it is per (channel, model) and a
// last-resort attempt is better than a 503.
func channelSoftExclusions(param *RetryParam, requestModel string) healthExclusions {
	return healthExclusions{
		breaker: UserExcludedChannelIDs(param.Ctx.GetInt("id")),
		entries: CooldownExcludedChannelStates(requestModel),
	}
}

// healthy drops both breaker-excluded channels and cooled pairs.
func (exclusions healthExclusions) healthy(candidates []model.Candidate) []model.Candidate {
	return withoutChannelIds(candidates, exclusions.breaker, slices.Collect(maps.Keys(exclusions.entries)))
}

// withoutBreaker drops only the breaker-excluded channels, keeping cooled pairs.
func (exclusions healthExclusions) withoutBreaker(candidates []model.Candidate) []model.Candidate {
	return withoutChannelIds(candidates, exclusions.breaker)
}

func withoutChannelIds(candidates []model.Candidate, idSets ...[]int) []model.Candidate {
	var excluded []int
	for _, ids := range idSets {
		excluded = append(excluded, ids...)
	}
	if len(excluded) == 0 {
		return candidates
	}
	kept := make([]model.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if !slices.Contains(excluded, candidate.Channel.Id) {
			kept = append(kept, candidate)
		}
	}
	return kept
}

// alignSelectedGroup points billing and logging at the group the selected
// channel actually belongs to, so a channel reached through a wider group pool
// is still priced by its own group.
func alignSelectedGroup(param *RetryParam, groups []string, channel *model.Channel, selectGroup string) string {
	if channel == nil || len(groups) <= 1 {
		return selectGroup
	}
	channelGroups := channel.GetGroups()
	for _, group := range groups {
		if !slices.Contains(channelGroups, group) {
			continue
		}
		if group != param.TokenGroup {
			common.SetContextKey(param.Ctx, constant.ContextKeyUsingGroup, group)
			common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroup, group)
			selectGroup = group
		}
		break
	}
	return selectGroup
}

// tryModelOperatorChannel resolves the model's designated "sole operator"
// channel for the first attempt of a request. A model mapped here is routed
// to its operator channel ahead of the default priority/weight logic; any
// unusable state (unknown channel id, disabled channel, rejected by the
// request's channel filters) makes the function return nil so selection falls
// back to the default logic. Retries (retry > 0) never re-pin the operator:
// once the operator attempt fails, the normal retry progression takes over.
func tryModelOperatorChannel(param *RetryParam, filters []dto.ChannelFilter) *model.Channel {
	operatorChannelID := operation_setting.GetModelOperatorSetting().OperatorChannelID(param.ModelName)
	if operatorChannelID == 0 || param.GetRetry() != 0 {
		return nil
	}
	channel, err := model.CacheGetChannel(operatorChannelID)
	if err != nil || channel == nil || channel.Status != common.ChannelStatusEnabled {
		return nil
	}
	// The channel must serve the model in one of the groups this request could
	// be routed within, otherwise the mapping would bypass the group pool and
	// price the request with a group the channel does not belong to.
	if !model.IsChannelEnabledForAnyGroupModel(selectionGroups(param), param.ModelName, operatorChannelID) {
		return nil
	}
	// ChannelSatisfiesFilters only evaluates the request_path, task_plugin and
	// responses_websocket filters; the channel-id exclusion list is consumed by
	// the candidate pools instead (model/channel_cache.go, model/ability.go), so
	// this single-channel path has to honour it itself. Otherwise the mapping
	// silently bypasses the per-model error cooldown and the per-user failure
	// breaker.
	for _, filter := range filters {
		if filter.Kind != dto.FilterExcludeChannelIds {
			continue
		}
		if slices.Contains(filter.ExcludeChannelIds, operatorChannelID) {
			return nil
		}
	}
	if ok, _ := model.ChannelSatisfiesFilters(channel, param.ModelName, filters); !ok {
		return nil
	}
	return channel
}

// selectionGroups returns the group pool the request may be routed within,
// mirroring the pools selectChannelWithFilters searches.
func selectionGroups(param *RetryParam) []string {
	userGroup := common.GetContextKeyString(param.Ctx, constant.ContextKeyUserGroup)
	if param.TokenGroup == "auto" {
		return GetRequestAutoGroups(param.Ctx, userGroup)
	}
	if param.TokenGroup == userGroup {
		if userGroups, ok := common.GetContextKeyType[[]string](param.Ctx, constant.ContextKeyUserGroups); ok && len(userGroups) > 1 {
			return userGroups
		}
	}
	return []string{param.TokenGroup}
}

func pinnedTaskPluginIdentities(c *gin.Context, expected string) ([]int, []string) {
	if c == nil || expected == "" {
		return nil, nil
	}
	if value, exists := c.Get(jsplugin.ContextKeyPinnedEndpoint); exists {
		pinned, ok := value.(jsplugin.PinnedEndpoint)
		if ok && pinned.Generation != nil && len(pinned.Candidates) > 1 {
			expectedFound := false
			channelTypes := make([]int, 0, len(pinned.Candidates))
			pluginKeys := make([]string, 0, len(pinned.Candidates))
			seen := make(map[int]struct{}, len(pinned.Candidates))
			for _, candidate := range pinned.Candidates {
				if candidate.Plugin == nil {
					continue
				}
				if candidate.Plugin.Meta.Key == expected {
					expectedFound = true
				}
				pluginKeys = append(pluginKeys, candidate.Plugin.Meta.Key)
				for _, channelType := range candidate.Plugin.Meta.ChannelTypes {
					if channelType == 0 || channelType == constant.ChannelTypeTaskPlugin {
						continue
					}
					if _, duplicate := seen[channelType]; duplicate {
						continue
					}
					if plugin, indexed := pinned.Generation.GetByChannelType(channelType); indexed && plugin == candidate.Plugin {
						seen[channelType] = struct{}{}
						channelTypes = append(channelTypes, channelType)
					}
				}
			}
			if expectedFound {
				return channelTypes, pluginKeys
			}
		}
	}
	value, exists := c.Get(jsplugin.ContextKeyPinnedPlugin)
	pinned, ok := value.(jsplugin.PinnedPlugin)
	if !exists || !ok || pinned.Generation == nil || pinned.Plugin == nil || pinned.Plugin.Meta.Key != expected {
		return nil, nil
	}
	channelTypes := make([]int, 0, len(pinned.Plugin.Meta.ChannelTypes))
	for _, channelType := range pinned.Plugin.Meta.ChannelTypes {
		if channelType == 0 || channelType == constant.ChannelTypeTaskPlugin {
			continue
		}
		channelTypes = append(channelTypes, channelType)
	}
	return channelTypes, []string{expected}
}

// ChannelSelectError explains why SelectChannelForRequest found no channel.
// Callers render it for their transport: the HTTP distributor localizes
// MessageID with its own helpers and the Responses WebSocket relay wraps it in
// a NewAPIError. Message is set instead of MessageID when the text is a fixed
// error code that clients match on.
type ChannelSelectError struct {
	StatusCode int
	Code       types.ErrorCode
	MessageID  string
	Params     map[string]any
	Message    string
	// FilterKind and Channel identify a candidate rejected by request filters.
	FilterKind dto.ChannelFilterKind
	Channel    *model.Channel
	// NoAvailableChannel marks the "no channel for this group and model"
	// outcome so the distributor can name the claiming task plugin.
	NoAvailableChannel bool
}

// SelectChannelForRequest resolves the channel for one attempt with the rules
// shared by the HTTP distributor and the Responses WebSocket relay: a pinned
// channel wins, then session affinity (first attempt only), then the health
// ladder over the eligible candidates; every candidate must satisfy the
// request's channel filters. The group the channel was chosen from is returned
// for auto-group callers. The caller still applies SetupContextForSelectedChannel.
func SelectChannelForRequest(c *gin.Context, modelName string, retry *RetryParam) (*model.Channel, string, *ChannelSelectError) {
	constraints := GetChannelConstraints(c)
	if pin, found, overridden := constraints.ResolvedPin(); found {
		for _, lost := range overridden {
			logger.LogWarn(c, fmt.Sprintf(
				"channel pin overridden: winning_source=%s winning_channel_id=%d overridden_source=%s overridden_channel_id=%d",
				pin.Source, pin.ChannelId, lost.Source, lost.ChannelId,
			))
		}
		channel, err := model.CacheGetChannel(pin.ChannelId)
		if err != nil {
			return nil, "", pinnedChannelUnavailable(pin, http.StatusBadRequest, i18n.MsgDistributorInvalidChannelId)
		}
		if channel.Status != common.ChannelStatusEnabled {
			return nil, "", pinnedChannelUnavailable(pin, http.StatusForbidden, i18n.MsgDistributorChannelDisabled)
		}
		if ok, kind := model.ChannelSatisfiesFilters(channel, modelName, constraints.Filters); !ok {
			return nil, "", &ChannelSelectError{
				StatusCode: http.StatusBadRequest, Code: types.ErrorCode(kind), MessageID: i18n.MsgDistributorNoAvailableChannel,
				Params:     map[string]any{"Group": common.GetContextKeyString(c, constant.ContextKeyUsingGroup), "Model": modelName},
				FilterKind: kind, Channel: channel,
			}
		}
		return channel, "", nil
	}

	usingGroup := retry.TokenGroup
	var channel *model.Channel
	var selectGroup string
	if retry.GetRetry() == 0 {
		if preferredChannelID, found := GetPreferredChannelByAffinity(c, modelName, usingGroup); found {
			affinityUsable := false
			preferred, err := model.CacheGetChannel(preferredChannelID)
			affinitySatisfied := false
			if err == nil && preferred != nil && preferred.Status == common.ChannelStatusEnabled {
				affinitySatisfied, _ = model.ChannelSatisfiesFilters(preferred, modelName, constraints.Filters)
			}
			if affinitySatisfied {
				if usingGroup == "auto" {
					userGroup := common.GetContextKeyString(c, constant.ContextKeyUserGroup)
					for _, g := range GetRequestAutoGroups(c, userGroup) {
						if model.IsChannelEnabledForGroupModel(g, modelName, preferred.Id) {
							selectGroup = g
							common.SetContextKey(c, constant.ContextKeyAutoGroup, g)
							channel = preferred
							affinityUsable = true
							MarkChannelAffinityUsed(c, g, preferred.Id)
							break
						}
					}
				} else if model.IsChannelEnabledForGroupModel(usingGroup, modelName, preferred.Id) {
					channel = preferred
					selectGroup = usingGroup
					affinityUsable = true
					MarkChannelAffinityUsed(c, usingGroup, preferred.Id)
				}
			}
			if !affinityUsable && !ShouldKeepChannelAffinityOnChannelDisabled() {
				ClearCurrentChannelAffinityCache(c)
			}
			if !affinityUsable && RequestPolicy(c).SessionMode == "strict" {
				return nil, "", &ChannelSelectError{StatusCode: http.StatusServiceUnavailable, Message: "strict_session_binding_unavailable"}
			}
		}
	}

	if channel == nil {
		var err error
		channel, selectGroup, err = CacheGetRandomSatisfiedChannel(retry)
		if err != nil {
			showGroup := usingGroup
			if usingGroup == "auto" {
				showGroup = fmt.Sprintf("auto(%s)", selectGroup)
			}
			return nil, selectGroup, &ChannelSelectError{
				StatusCode: http.StatusServiceUnavailable, Code: types.ErrorCodeModelNotFound, MessageID: i18n.MsgDistributorGetChannelFailed,
				Params: map[string]any{"Group": showGroup, "Model": modelName, "Error": err.Error()},
			}
		}
		if channel == nil {
			// The pool has candidates but every one of them is in cooldown and
			// the operator asked for fail_fast: serve nothing rather than a
			// known-bad pair. Mark it so the retry loop can tell this apart from
			// "this group never served the model".
			if len(channelSoftExclusions(retry, modelName).entries) > 0 {
				common.SetContextKey(c, constant.ContextKeyChannelFallback, model.FallbackSoft)
			}
			return nil, selectGroup, &ChannelSelectError{
				StatusCode: http.StatusServiceUnavailable, Code: types.ErrorCodeModelNotFound, MessageID: i18n.MsgDistributorNoAvailableChannel,
				Params: map[string]any{"Group": usingGroup, "Model": modelName}, NoAvailableChannel: true,
			}
		}
	}
	if ok, kind := model.ChannelSatisfiesFilters(channel, modelName, constraints.Filters); !ok {
		return nil, selectGroup, &ChannelSelectError{
			StatusCode: http.StatusServiceUnavailable, Code: types.ErrorCodeModelNotFound, MessageID: i18n.MsgDistributorNoAvailableChannel,
			Params:     map[string]any{"Group": common.GetContextKeyString(c, constant.ContextKeyUsingGroup), "Model": modelName},
			FilterKind: kind, Channel: channel, NoAvailableChannel: true,
		}
	}
	return channel, selectGroup, nil
}

// Origin-task pins report a fixed code so task polling can tell a retired
// channel from a malformed request.
func pinnedChannelUnavailable(pin dto.ChannelPin, statusCode int, messageID string) *ChannelSelectError {
	if pin.Source == dto.PinSourceOriginTask {
		return &ChannelSelectError{StatusCode: http.StatusBadRequest, Code: "origin_task_channel_disabled", Message: "origin_task_channel_disabled"}
	}
	return &ChannelSelectError{StatusCode: statusCode, MessageID: messageID}
}

// AppendUsedChannel records an attempted channel in the request's channel
// trail, which the retry log and the consume log's admin_info both read.
func AppendUsedChannel(c *gin.Context, channelID int) {
	c.Set("use_channel", append(c.GetStringSlice("use_channel"), fmt.Sprintf("%d", channelID)))
}
