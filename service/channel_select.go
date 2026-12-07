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
	relaydto "github.com/QuantumNous/new-api/relaykit/dto"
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
	Ctx             *gin.Context
	TokenGroup      string
	ModelName       string
	RequestPath     string
	Retry           *int
	TriedChannelIDs map[int]struct{}
	// TriedKeyIndexes records which multi-key positions a request already used.
	// A multi-key channel stays selectable while an enabled key remains
	// untried, because its keys are the retry unit for that channel.
	TriedKeyIndexes map[int]map[int]struct{}
	// ExcludedChannelIDs lists channels this request must not select, filled by
	// the multimodal upstream discriminator for one attempt.
	ExcludedChannelIDs []int
	// attempted reports whether any upstream attempt has started for this
	// request. It separates "no candidate was ever tried" from "every
	// candidate was tried", which the health ladder treats differently.
	attempted bool
}

func (p *RetryParam) MarkAttemptStarted() {
	if p != nil {
		p.attempted = true
	}
}

// Attempted reports whether this request has sent at least one upstream
// attempt.
func (p *RetryParam) Attempted() bool {
	return p != nil && p.attempted
}

func (p *RetryParam) MarkChannelTried(channelID int) {
	if p.TriedChannelIDs == nil {
		p.TriedChannelIDs = make(map[int]struct{})
	}
	p.TriedChannelIDs[channelID] = struct{}{}
}

func (p *RetryParam) ChannelTried(channelID int) bool {
	if p == nil {
		return false
	}
	_, tried := p.TriedChannelIDs[channelID]
	return tried
}

// MarkAttempt records the channel and, for a multi-key channel, the key the
// attempt is about to use.
func (p *RetryParam) MarkAttempt(channel *model.Channel) {
	if p == nil || channel == nil {
		return
	}
	p.MarkChannelTried(channel.Id)
	if !channel.ChannelInfo.IsMultiKey || p.Ctx == nil {
		return
	}
	index := common.GetContextKeyInt(p.Ctx, constant.ContextKeyChannelMultiKeyIndex)
	if p.TriedKeyIndexes == nil {
		p.TriedKeyIndexes = make(map[int]map[int]struct{})
	}
	if p.TriedKeyIndexes[channel.Id] == nil {
		p.TriedKeyIndexes[channel.Id] = make(map[int]struct{})
	}
	p.TriedKeyIndexes[channel.Id][index] = struct{}{}
}

func (p *RetryParam) TriedKeyIndexesForChannel(channel *model.Channel) map[int]struct{} {
	if p == nil || channel == nil {
		return nil
	}
	return p.TriedKeyIndexes[channel.Id]
}

// ChannelExhausted reports whether a channel has no untried eligible key left
// for this request. A multi-key channel is only exhausted once every enabled
// key position has been attempted.
func (p *RetryParam) ChannelExhausted(channel *model.Channel) bool {
	if p == nil || channel == nil || !p.ChannelTried(channel.Id) {
		return false
	}
	if !channel.ChannelInfo.IsMultiKey {
		return true
	}
	used := p.TriedKeyIndexes[channel.Id]
	for i, key := range channel.GetKeys() {
		if key == "" {
			continue
		}
		if _, tried := used[i]; tried {
			continue
		}
		if status, ok := channel.ChannelInfo.MultiKeyStatusList[i]; !ok || status == common.ChannelStatusEnabled {
			return false
		}
	}
	return true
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
	if p.Retry == nil {
		p.Retry = new(int)
	}
	*p.Retry++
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
// request. Operator pinning (first attempt only), multimodal fallback and the
// health ladder come first, then the group walk:
//
// For "auto" tokenGroup, groups are visited in configured order, exhausting
// each priority tier's untried channels before moving to the next tier/group.
// The request retry budget is independent from this candidate cursor.
//
// The health ladder serves cooldown or breaker exclusions only as a last resort
// after at least one channel has actually been attempted in this request.
func CacheGetRandomSatisfiedChannel(param *RetryParam) (*model.Channel, string, error) {
	common.SetContextKey(param.Ctx, constant.ContextKeyChannelFallback, model.FallbackNone)
	common.SetContextKey(param.Ctx, constant.ContextKeyMultimodalFallbackModel, "")
	if operator := tryModelOperatorChannel(param, structuralFilters(param)); operator != nil {
		logger.LogDebug(param.Ctx, "model %s routed to sole operator channel #%d", param.ModelName, operator.Id)
		return operator, alignSelectedGroup(param, selectionGroups(param), operator, param.TokenGroup), nil
	}
	fallback, fallbackGroup, err := resolveMultimodalFallbackChannel(param, structuralFilters(param))
	if err != nil {
		return nil, fallbackGroup, err
	}
	if fallback != nil {
		return fallback, alignSelectedGroup(param, selectionGroups(param), fallback, param.TokenGroup), nil
	}
	return selectChannelWithFilters(param, structuralFilters(param))
}

// resolveMultimodalFallbackChannel returns the first usable target of the
// request channel's multimodal fallback rule, or nil when no fallback applies.
// A channel whose rule covers the model is never selected for a request that
// still carries media, so this runs before the normal candidate walk; a
// text-only context, or the retry of an attempt that already used a fallback
// target, returns nil and keeps the default routing.
//
// The rule belongs to the channel the distributor selected at attempt 0, or
// to the first channel the request attempted. A target either pins a channel
// (keeping the requested model or naming a different one on that channel) or
// names only a model, in which case the request is re-routed as a fresh request
// for that model through the gateway's candidate walk.
func resolveMultimodalFallbackChannel(param *RetryParam, filters []dto.ChannelFilter) (*model.Channel, string, error) {
	if param == nil || param.Ctx == nil || !RequestHasMultimodalContent(param.Ctx) {
		return nil, "", nil
	}
	source, ok := requestSourceChannel(param)
	if !ok || source == nil {
		return nil, "", nil
	}
	targets := source.GetOtherSettings().MultimodalFallback.TargetsForModel(param.ModelName)
	if len(targets) == 0 {
		return nil, "", nil
	}
	// The request leaves the source channel for good while it still carries
	// media, whichever target answers; the regular walk must not serve it again.
	applyMultimodalDiscriminator(param, selectionGroups(param), filters, param.ModelName)
	for _, target := range targets {
		if !target.SelectsChannel() {
			// A model-only target is routed like a fresh request for that model.
			// The source channel is already excluded, so the walk cannot loop.
			upstreamModel := target.UpstreamModel(param.ModelName)
			if upstreamModel == param.ModelName {
				continue
			}
			channel, matchedModel, err := selectFallbackModelChannel(param, upstreamModel, filters)
			if err != nil || channel == nil {
				continue
			}
			common.SetContextKey(param.Ctx, constant.ContextKeyMultimodalFallbackModel, upstreamModel)
			logger.LogDebug(param.Ctx, "model %s multimodal request continues as %s on channel #%d (matched %s)", param.ModelName, upstreamModel, channel.Id, matchedModel)
			return channel, param.TokenGroup, nil
		}
		candidate, upstreamModel := usableMultimodalFallbackTarget(param, source, target, filters)
		if candidate == nil {
			continue
		}
		if upstreamModel != param.ModelName {
			common.SetContextKey(param.Ctx, constant.ContextKeyMultimodalFallbackModel, upstreamModel)
		}
		logger.LogDebug(param.Ctx, "model %s multimodal request falls back from channel #%d to channel #%d upstream model %s", param.ModelName, source.Id, candidate.Channel.Id, upstreamModel)
		return candidate.Channel, candidate.Group, nil
	}
	logger.LogDebug(param.Ctx, "model %s multimodal fallback from channel #%d has no usable target", param.ModelName, source.Id)
	return nil, "", nil
}

// selectFallbackModelChannel selects the channel a model-only fallback target
// re-routes the request to. It walks the request's regular group pool for the
// target model and applies the same health ladder as a fresh request, keyed by
// the target model rather than the requested one.
func selectFallbackModelChannel(param *RetryParam, targetModel string, filters []dto.ChannelFilter) (*model.Channel, string, error) {
	groups := selectionGroups(param)
	if len(groups) == 0 {
		return nil, "", nil
	}
	selection, err := selectCandidatesForModel(param, groups, 0, targetModel, filters)
	if err != nil || selection == nil {
		return nil, "", err
	}
	return selection.Channel, selection.Group, nil
}

// usableMultimodalFallbackTarget reports the resolvable candidate of one
// channel target, or nil when the target cannot serve this attempt: the channel
// is gone or disabled, already exhausted for this request, rejected by the
// request's channel filters, outside the request's group pool, or cooling down
// for the upstream model it would use.
func usableMultimodalFallbackTarget(param *RetryParam, source *model.Channel, target relaydto.MultimodalFallbackTarget, filters []dto.ChannelFilter) (*model.Candidate, string) {
	if target.ChannelID == source.Id {
		return nil, ""
	}
	channel, err := model.CacheGetChannel(target.ChannelID)
	if err != nil || channel == nil || channel.Status != common.ChannelStatusEnabled {
		return nil, ""
	}
	if param.ChannelExhausted(channel) {
		return nil, ""
	}
	if ok, _ := model.ChannelSatisfiesFilters(channel, param.ModelName, filters); !ok {
		return nil, ""
	}
	upstreamModel := target.UpstreamModel(param.ModelName)
	if ChannelInErrorCooldown(channel.Id, upstreamModel) {
		return nil, ""
	}
	for _, group := range selectionGroups(param) {
		if group != "" && slices.Contains(channel.GetGroups(), group) {
			return &model.Candidate{Channel: channel, Group: group}, upstreamModel
		}
	}
	return nil, ""
}

// requestSourceChannel resolves the channel whose fallback rule applies to the
// current attempt: the channel the distributor selected and the request
// actually reached at attempt 0. A request that never hit that channel has no
// rule to follow.
func requestSourceChannel(param *RetryParam) (*model.Channel, bool) {
	selected, ok := common.GetContextKeyType[*model.Channel](param.Ctx, constant.ContextKeySelectedChannel)
	if !ok || selected == nil || !param.ChannelTried(selected.Id) {
		return nil, false
	}
	return selected, true
}

// appliesToMultimodalFallback reports whether the channel's fallback rule
// covers this request: the channel is the source this request actually hit and
// the context still carries media.
func appliesToMultimodalFallback(param *RetryParam, channel *model.Channel) bool {
	if param == nil || !param.ChannelTried(channel.Id) || !RequestHasMultimodalContent(param.Ctx) {
		return false
	}
	source, ok := requestSourceChannel(param)
	return ok && source.Id == channel.Id && modelAvoidsMultimodalChannels(channel, param.ModelName)
}

// applyMultimodalDiscriminator keeps the source channel out of the candidate
// walk while this request still carries media, so a fallback that declared no
// usable target never loops back to the channel the administrator moved the
// request away from. Other channels serving the model stay eligible.
func applyMultimodalDiscriminator(param *RetryParam, groups []string, filters []dto.ChannelFilter, _ string) {
	if param == nil || param.Ctx == nil || !RequestHasMultimodalContent(param.Ctx) {
		return
	}
	source, ok := requestSourceChannel(param)
	if !ok || source == nil || !modelAvoidsMultimodalChannels(source, param.ModelName) {
		return
	}
	if len(param.ExcludedChannelIDs) == 1 && param.ExcludedChannelIDs[0] == source.Id {
		return
	}
	param.ExcludedChannelIDs = []int{source.Id}
	logger.LogDebug(param.Ctx, "model %s multimodal request leaves source channel #%d for the normal candidate walk", param.ModelName, source.Id)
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
	applyMultimodalDiscriminator(param, groups, filters, param.ModelName)
	selection, err := selectCandidates(param, groups, 0, filters)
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
	applyMultimodalDiscriminator(param, autoGroups, filters, param.ModelName)
	startGroupIndex := 0
	if lastGroupIndex, exists := common.GetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex); exists {
		if idx, ok := lastGroupIndex.(int); ok {
			startGroupIndex = idx
		}
	}
	var softFallback *model.Candidate
	var softGroup string
	softGroupIndex := 0
	breakerExhausted := false
	for i := startGroupIndex; i < len(autoGroups); i++ {
		autoGroup := autoGroups[i]
		// Every group selection uses the current group candidate tier, independent of
		// the request-wide retry counter.
		priorityRetry := 0
		// Each group answers for itself; a cooling pair an earlier group
		// offered must not mark a healthy later pick as a fallback.
		common.SetContextKey(param.Ctx, constant.ContextKeyChannelFallback, model.FallbackNone)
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
			breakerExhausted = true
			continue
		}
		if selection == nil {
			logger.LogDebug(param.Ctx, "No untried candidate remains in group %s for model %s, trying next group", autoGroup, param.ModelName)
			common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i+1)
			continue
		}
		if RequestServedBySoftFallback(param.Ctx) && i < len(autoGroups)-1 {
			// The group only had cooled pairs left. A cooling pair is the last
			// resort of the whole walk, never of one group: remember it and
			// keep climbing, so a healthy later group wins.
			softFallback, softGroup, softGroupIndex = selection, autoGroup, i
			common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i+1)
			continue
		}
		common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroup, autoGroup)
		logger.LogDebug(param.Ctx, "Auto selected group: %s", autoGroup)
		if common.GetContextKeyBool(param.Ctx, constant.ContextKeyTokenCrossGroupRetry) {
			common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i+1)
		} else {
			common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i)
		}
		return selection.Channel, autoGroup, nil
	}
	if softFallback != nil {
		// The next retry resumes at the group that served, as it would for a
		// healthy pick, instead of past the end of the walk.
		common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, softGroupIndex)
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
// filters. It prefers candidates outside both health exclusions; when only
// cooldown-skipped pairs remain it serves the pair that recovers soonest, and
// when only breaker-excluded candidates remain it serves one only after this
// request has already attempted a channel.
func selectCandidates(param *RetryParam, groups []string, retry int, filters []dto.ChannelFilter) (*model.Candidate, error) {
	return selectCandidatesForModel(param, groups, retry, param.ModelName, filters)
}

// selectCandidatesForModel runs selectCandidates for modelName, which is the
// requested model except for a model-only multimodal fallback target.
func selectCandidatesForModel(param *RetryParam, groups []string, retry int, modelName string, filters []dto.ChannelFilter) (*model.Candidate, error) {
	candidates, matchedModel, err := model.CandidatesForModel(groups, modelName, filters)
	if err != nil {
		return nil, err
	}
	candidates = withoutTriedChannels(candidates, param)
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
		// A pool already exhausted by this user's breaker stays unavailable. The
		// last-resort path is for a request that reaches a channel and then needs
		// another candidate, not to override a breaker before its first attempt.
		if !param.Attempted() {
			return nil, model.ErrUserChannelsExhausted
		}
		return serveBreakerFallback(param, candidates, soft, retry, matchedModel), nil
	}
	return nil, nil
}

func withoutTriedChannels(candidates []model.Candidate, param *RetryParam) []model.Candidate {
	kept := make([]model.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if param.ChannelExhausted(candidate.Channel) {
			continue
		}
		if slices.Contains(param.ExcludedChannelIDs, candidate.Channel.Id) {
			continue
		}
		kept = append(kept, candidate)
	}
	return kept
}

// serveBreakerFallback serves a breaker-excluded candidate when a request has
// already been attempted and nothing else remains, so a user-specific breaker
// cannot strand the retry. The highest tier is preferred, matching pickCandidate.
func serveBreakerFallback(param *RetryParam, candidates []model.Candidate, exclusions healthExclusions, retry int, matchedModel string) *model.Candidate {
	var selected *model.Candidate
	for i := range candidates {
		if !slices.Contains(exclusions.breaker, candidates[i].Channel.Id) {
			continue
		}
		if selected == nil || candidates[i].Priority > selected.Priority {
			selected = &candidates[i]
		}
	}
	if selected == nil {
		return pickCandidate(candidates, retry, matchedModel)
	}
	common.SetContextKey(param.Ctx, constant.ContextKeyChannelFallback, model.FallbackSoft)
	return selected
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
// back to the default logic. Retries may continue on an operator channel only
// while it has an untried enabled key and passes the regular health exclusions.
func tryModelOperatorChannel(param *RetryParam, filters []dto.ChannelFilter) *model.Channel {
	operatorChannelID := operation_setting.GetModelOperatorSetting().OperatorChannelID(param.ModelName)
	if operatorChannelID == 0 {
		return nil
	}
	channel, err := model.CacheGetChannel(operatorChannelID)
	if err != nil || channel == nil || channel.Status != common.ChannelStatusEnabled || param.ChannelExhausted(channel) {
		return nil
	}
	// A retry normally leaves operator routing to the regular candidate walk,
	// but a multi-key operator channel remains selectable until its keys run out
	// and it is still eligible under the request health filters.
	if param.GetRetry() != 0 && (!channel.ChannelInfo.IsMultiKey || param.ChannelExhausted(channel)) {
		return nil
	}
	// The channel must serve the model in one of the groups this request could
	// be routed within, otherwise the mapping would bypass the group pool and
	// price the request with a group the channel does not belong to.
	if !model.IsChannelEnabledForAnyGroupModel(selectionGroups(param), param.ModelName, operatorChannelID) {
		return nil
	}
	if param.ChannelTried(channel.Id) && appliesToMultimodalFallback(param, channel) {
		return nil
	}
	if ok, _ := model.ChannelSatisfiesFilters(channel, param.ModelName, filters); !ok {
		return nil
	}
	if param.GetRetry() != 0 {
		health := channelSoftExclusions(param, param.ModelName)
		if slices.Contains(health.breaker, channel.Id) || health.entries[channel.Id] != 0 {
			return nil
		}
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
		// A pin tolerates a channel with more than one key: the retry loop
		// reuses that channel with the next key. When no key remains, the
		// request keeps the real upstream error instead of a second selection.
		if retry.ChannelExhausted(channel) {
			return nil, "", &ChannelSelectError{StatusCode: http.StatusServiceUnavailable, Code: types.ErrorCodeGetChannelFailed, Message: "pinned channel was already attempted"}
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
			if err == nil && preferred != nil && preferred.Status == common.ChannelStatusEnabled && !retry.ChannelTried(preferred.Id) {
				affinitySatisfied, _ = model.ChannelSatisfiesFilters(preferred, modelName, constraints.Filters)
				// A sticky session must not pin this multimodal request back to
				// the channel it is falling back from.
				affinitySatisfied = affinitySatisfied && !appliesToMultimodalFallback(retry, preferred)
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
