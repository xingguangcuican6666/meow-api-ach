package model

import (
	"cmp"
	"fmt"
	"math/rand"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

var group2model2channels map[string]map[string][]int // enabled channel
var channelsIDM map[int]*Channel                     // all channels include disabled
// channel2advancedCustomConfig caches parsed Advanced Custom (type 58) configs so
// path-aware selection avoids re-parsing JSON per request. Refreshed on full sync.
var channel2advancedCustomConfig map[int]*kitdto.AdvancedCustomConfig
var channelSyncLock sync.RWMutex

func InitChannelCache() {
	if !common.MemoryCacheEnabled {
		InvalidatePricingCache()
		rebuildTaskAliasView()
		return
	}
	// BYOK personal channels are indexed like any other channel. Their groups
	// are byok_<ownerId>, names no other user can select, and every owner
	// necessarily has this group in their own group pool, so no per-request
	// ownership check is needed in the selector.
	newChannelId2channel := make(map[int]*Channel)
	newChannel2advancedCustomConfig := make(map[int]*kitdto.AdvancedCustomConfig)
	var channels []*Channel
	DB.Find(&channels)
	for _, channel := range channels {
		newChannelId2channel[channel.Id] = channel
		if channel.Type == constant.ChannelTypeAdvancedCustom {
			if config := channel.GetOtherSettings().AdvancedCustom; config != nil {
				newChannel2advancedCustomConfig[channel.Id] = config
			}
		}
	}
	var abilities []*Ability
	DB.Find(&abilities)
	groups := make(map[string]bool)
	for _, ability := range abilities {
		groups[ability.Group] = true
	}
	newGroup2model2channels := make(map[string]map[string][]int)
	for group := range groups {
		newGroup2model2channels[group] = make(map[string][]int)
	}
	for _, channel := range channels {
		if channel.Status != common.ChannelStatusEnabled {
			continue // skip disabled channels
		}
		// Use the same accessors as the ability rows so the index keys are the
		// trimmed group and model names the request path looks up. The group map
		// is created on demand: a channel whose groups have no ability rows yet
		// (stale or legacy data) must not panic the whole cache rebuild.
		models := channel.GetModels()
		for _, group := range channel.GetGroups() {
			model2channels, ok := newGroup2model2channels[group]
			if !ok {
				model2channels = make(map[string][]int)
				newGroup2model2channels[group] = model2channels
			}
			for _, model := range models {
				if _, ok := model2channels[model]; !ok {
					model2channels[model] = make([]int, 0)
				}
				model2channels[model] = append(model2channels[model], channel.Id)
			}
		}
	}

	// sort by priority
	for group, model2channels := range newGroup2model2channels {
		for model, channels := range model2channels {
			sort.Slice(channels, func(i, j int) bool {
				return newChannelId2channel[channels[i]].GetPriority() > newChannelId2channel[channels[j]].GetPriority()
			})
			newGroup2model2channels[group][model] = channels
		}
	}

	channelSyncLock.Lock()
	group2model2channels = newGroup2model2channels
	//channelsIDM = newChannelId2channel
	for i, channel := range newChannelId2channel {
		if channel.ChannelInfo.IsMultiKey {
			channel.Keys = channel.GetKeys()
			if channel.ChannelInfo.MultiKeyMode == constant.MultiKeyModePolling {
				if oldChannel, ok := channelsIDM[i]; ok {
					// 存在旧的渠道，如果是多key且轮询，保留轮询索引信息
					if oldChannel.ChannelInfo.IsMultiKey && oldChannel.ChannelInfo.MultiKeyMode == constant.MultiKeyModePolling {
						channel.ChannelInfo.MultiKeyPollingIndex = oldChannel.ChannelInfo.MultiKeyPollingIndex
					}
				}
			}
		}
	}
	channelsIDM = newChannelId2channel
	channel2advancedCustomConfig = newChannel2advancedCustomConfig
	channelSyncLock.Unlock()
	// Lock ordering: InvalidatePricingCache acquires updatePricingLock, and
	// GetPricing (holding updatePricingLock) nests channelSyncLock.RLock via
	// loadPricingAdvancedCustomConfigs. channelSyncLock MUST be released before
	// invalidating the pricing cache, otherwise the reversed order deadlocks.
	InvalidatePricingCache()
	rebuildTaskAliasView()
	common.SysLog("channels synced from database")
}

func SyncChannelCache(frequency int) {
	for {
		time.Sleep(time.Duration(frequency) * time.Second)
		common.SysLog("syncing channels from database")
		InitChannelCache()
	}
}

// Candidate is one channel that can serve a requested model in one of the
// requested groups. Both candidate sources (memory index and abilities table)
// produce the same type so one selector decides tiers and weights.
// FallbackKind reports how the health ladder of a selection ended.
type FallbackKind string

const (
	// FallbackNone means the selected channel is outside every health
	// exclusion.
	FallbackNone FallbackKind = ""
	// FallbackSoft means the selected channel is in a cooldown and was served
	// only because nothing healthy was left.
	FallbackSoft FallbackKind = "soft"
)

// Candidate is one schedulable channel of a selection pool. Group names the
// group the candidate was found under and decides the billing group of the
// request that selects it.
type Candidate struct {
	Channel  *Channel
	Group    string
	Priority int64
	Weight   int
}

// CandidatesForModel resolves every enabled channel that serves model for any
// of groups. It reads the memory index when common.MemoryCacheEnabled and the
// abilities table otherwise, and both sources apply the same structural
// filters and exact-then-normalized model lookup. The returned candidates are
// ordered by the group pool, so the first candidate of a deduplicated channel
// also names the group it will be billed in. matchedModel reports the model
// name the candidates were resolved by.
func CandidatesForModel(groups []string, modelName string, filters []dto.ChannelFilter) (candidates []Candidate, matchedModel string, err error) {
	if !common.MemoryCacheEnabled {
		return candidatesFromAbilities(groups, modelName, filters)
	}
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	// Merge candidates across the requested groups, preserving pool order and
	// dropping channels already contributed by an earlier group.
	matchedModel = modelName
	seen := make(map[int]struct{})
	for _, group := range groups {
		ids, _ := filterCandidateIDs(group2model2channels[group][modelName], modelName, filters)
		for _, id := range ids {
			if _, dup := seen[id]; dup {
				continue
			}
			channel, ok := channelsIDM[id]
			if !ok {
				continue
			}
			seen[id] = struct{}{}
			candidates = append(candidates, Candidate{
				Channel:  channel,
				Group:    group,
				Priority: channel.GetPriority(),
				Weight:   channel.GetWeight(),
			})
		}
	}
	if len(candidates) > 0 {
		kept, exhausted := excludeCandidates(candidates, filters)
		if exhausted {
			return nil, matchedModel, ErrUserChannelsExhausted
		}
		return kept, matchedModel, nil
	}

	normalizedModel := ratio_setting.RoutingMatchModelName(modelName)
	if normalizedModel == modelName {
		return nil, matchedModel, nil
	}
	matchedModel = normalizedModel
	for _, group := range groups {
		ids, _ := filterCandidateIDs(group2model2channels[group][normalizedModel], modelName, filters)
		for _, id := range ids {
			if _, dup := seen[id]; dup {
				continue
			}
			channel, ok := channelsIDM[id]
			if !ok {
				continue
			}
			seen[id] = struct{}{}
			candidates = append(candidates, Candidate{
				Channel:  channel,
				Group:    group,
				Priority: channel.GetPriority(),
				Weight:   channel.GetWeight(),
			})
		}
	}
	kept, exhausted := excludeCandidates(candidates, filters)
	if exhausted {
		return nil, matchedModel, ErrUserChannelsExhausted
	}
	return kept, matchedModel, nil
}

// SelectCandidate returns the weighted random pick among candidates that share
// the highest priority tier at priorityIndex, clamping the index to the last
// tier so an exhausted retry budget keeps serving the lowest tier. Every
// candidate must carry a channel. ok is false when candidates is empty.
func SelectCandidate(candidates []Candidate, priorityIndex int, modelName string) (Candidate, bool) {
	if len(candidates) == 0 {
		return Candidate{}, false
	}
	tiers := SortedPriorities(candidates)
	tier := tiers[min(max(priorityIndex, 0), len(tiers)-1)]
	inTier := make([]Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Priority == tier {
			inTier = append(inTier, candidate)
		}
	}
	// The admin weight is used as-is (zero means "not configured", not
	// "never"). A pair whose recent first-byte latency is slower than the model
	// average is demoted to a floor of 1, so faster channels are preferred
	// without excluding anyone.
	channelIds := make([]int, len(inTier))
	for i, candidate := range inTier {
		channelIds[i] = candidate.Channel.Id
	}
	multipliers := ChannelLatencyMultiplier(channelIds, modelName)
	weights := make([]int, len(inTier))
	for i, candidate := range inTier {
		weight := candidate.Weight
		if multiplier := multipliers[candidate.Channel.Id]; multiplier < 1 {
			weight = max(int(float64(weight)*multiplier), 1)
		}
		weights[i] = weight
	}
	return inTier[WeightedIndex(weights)], true
}

// SortedPriorities lists the distinct priorities of candidates from highest to
// lowest.
func SortedPriorities(candidates []Candidate) []int64 {
	tiers := make([]int64, 0, len(candidates))
	for _, candidate := range candidates {
		if !slices.Contains(tiers, candidate.Priority) {
			tiers = append(tiers, candidate.Priority)
		}
	}
	slices.SortFunc(tiers, func(a, b int64) int { return cmp.Compare(b, a) })
	return tiers
}

// WeightedIndex picks an index from weights by a single random draw. A
// non-positive total weight picks uniformly, so a caller that forgot to give
// any candidate a weight still selects one.
func WeightedIndex(weights []int) int {
	total := 0
	for _, weight := range weights {
		total += weight
	}
	if total <= 0 {
		return rand.Intn(len(weights))
	}
	draw := rand.Intn(total)
	for i, weight := range weights {
		draw -= weight
		if draw < 0 {
			return i
		}
	}
	return len(weights) - 1
}

// GetRandomSatisfiedChannel picks a channel for the first attempt of a
// request. Selection no longer consults the health layer here: the caller
// passes the channels it is willing to use through filters, and the routing
// engine is responsible for the health ladder.
func GetRandomSatisfiedChannel(
	groups []string,
	model string,
	retry int,
	filters []dto.ChannelFilter,
) (*Channel, error) {
	candidates, matchedModel, err := CandidatesForModel(groups, model, filters)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	candidate, ok := SelectCandidate(candidates, retry, matchedModel)
	if !ok {
		return nil, fmt.Errorf("no channel found, groups: %v, model: %s, priority index: %d", groups, model, retry)
	}
	return candidate.Channel, nil
}

func CacheGetChannel(id int) (*Channel, error) {
	if !common.MemoryCacheEnabled {
		return GetChannelById(id, true)
	}
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	c, ok := channelsIDM[id]
	if !ok {
		return nil, fmt.Errorf("渠道# %d，已不存在", id)
	}
	return c, nil
}

func CacheGetChannelInfo(id int) (*ChannelInfo, error) {
	if !common.MemoryCacheEnabled {
		channel, err := GetChannelById(id, true)
		if err != nil {
			return nil, err
		}
		return &channel.ChannelInfo, nil
	}
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	c, ok := channelsIDM[id]
	if !ok {
		return nil, fmt.Errorf("渠道# %d，已不存在", id)
	}
	return &c.ChannelInfo, nil
}

func CacheUpdateChannelStatus(id int, status int) {
	if !common.MemoryCacheEnabled {
		return
	}
	channelSyncLock.Lock()
	defer channelSyncLock.Unlock()
	if channel, ok := channelsIDM[id]; ok {
		channel.Status = status
	}
	if status != common.ChannelStatusEnabled {
		// delete the channel from group2model2channels
		for group, model2channels := range group2model2channels {
			for model, channels := range model2channels {
				for i, channelId := range channels {
					if channelId == id {
						// remove the channel from the slice
						group2model2channels[group][model] = append(channels[:i], channels[i+1:]...)
						break
					}
				}
			}
		}
	}
}

func CacheUpdateChannel(channel *Channel) {
	if !common.MemoryCacheEnabled {
		return
	}
	channelSyncLock.Lock()
	if channel == nil {
		channelSyncLock.Unlock()
		return
	}

	if channelsIDM == nil {
		channelsIDM = make(map[int]*Channel)
	}
	if oldChannel, ok := channelsIDM[channel.Id]; ok {
		logger.LogDebug(nil, "CacheUpdateChannel before: id=%d, name=%s, status=%d, polling_index=%d", channel.Id, channel.Name, channel.Status, oldChannel.ChannelInfo.MultiKeyPollingIndex)
	}
	channelsIDM[channel.Id] = channel
	if channel2advancedCustomConfig == nil {
		channel2advancedCustomConfig = make(map[int]*kitdto.AdvancedCustomConfig)
	}
	delete(channel2advancedCustomConfig, channel.Id)
	if channel.Type == constant.ChannelTypeAdvancedCustom {
		if config := channel.GetOtherSettings().AdvancedCustom; config != nil {
			channel2advancedCustomConfig[channel.Id] = config
		}
	}
	logger.LogDebug(nil, "CacheUpdateChannel after: id=%d, name=%s, status=%d, polling_index=%d", channel.Id, channel.Name, channel.Status, channel.ChannelInfo.MultiKeyPollingIndex)
	// Lock ordering: do NOT hold channelSyncLock while calling
	// InvalidatePricingCache. GetPricing acquires updatePricingLock first and then
	// channelSyncLock.RLock (via loadPricingAdvancedCustomConfigs); acquiring
	// updatePricingLock while holding channelSyncLock would be an AB-BA deadlock.
	channelSyncLock.Unlock()
	InvalidatePricingCache()
}
