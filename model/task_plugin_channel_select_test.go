package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTaskPluginChannelSelectionFiltersBothCachePaths(t *testing.T) {
	truncateTables(t)
	priority := int64(0)
	weight := uint(1)
	baseURL := "https://example.com"
	alphaSetting := `{"task_plugin_key":"alpha"}`
	betaSetting := `{"task_plugin_key":"beta"}`
	channels := []Channel{
		{Id: 900001, Type: constant.ChannelTypeTaskPlugin, Status: common.ChannelStatusEnabled, Name: "alpha", Models: "shared", Group: "default", Priority: &priority, Weight: &weight, BaseURL: &baseURL, Setting: &alphaSetting},
		{Id: 900002, Type: constant.ChannelTypeTaskPlugin, Status: common.ChannelStatusEnabled, Name: "beta", Models: "shared", Group: "default", Priority: &priority, Weight: &weight, BaseURL: &baseURL, Setting: &betaSetting},
		{Id: 900003, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "ordinary", Models: "ordinary", Group: "default", Priority: &priority, Weight: &weight},
		{Id: 900004, Type: constant.ChannelTypeKling, Status: common.ChannelStatusEnabled, Name: "legacy-alpha", Models: "legacy", Group: "default", Priority: &priority, Weight: &weight},
		{Id: 900005, Type: constant.ChannelTypeJimeng, Status: common.ChannelStatusEnabled, Name: "legacy-beta", Models: "legacy", Group: "default", Priority: &priority, Weight: &weight},
	}
	for i := range channels {
		require.NoError(t, channels[i].Insert())
	}

	selected, err := GetChannel([]string{"default"}, "shared", 0, identityFilters("alpha", nil))
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "alpha", selected.Name)
	selected, err = GetChannel([]string{"default"}, "shared", 0, identityFilters("", nil))
	require.NoError(t, err)
	assert.Nil(t, selected)
	selected, err = GetChannel([]string{"default"}, "ordinary", 0, identityFilters("", nil))
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "ordinary", selected.Name)
	selected, err = GetChannel([]string{"default"}, "legacy", 0, identityFilters("legacy-alpha", []int{constant.ChannelTypeKling}))
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "legacy-alpha", selected.Name)
	selected, err = GetChannel([]string{"default"}, "legacy", 0, identityFilters("legacy-alpha", []int{constant.ChannelTypeKling, constant.ChannelTypeJimeng}))
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Contains(t, []string{"legacy-alpha", "legacy-beta"}, selected.Name)
}

func TestUserChannelExclusionFiltersBothCachePaths(t *testing.T) {
	truncateTables(t)
	priority := int64(0)
	weight := uint(1)
	channels := []Channel{
		{Id: 920001, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "alpha", Models: "shared-user-model", Group: "default", Priority: &priority, Weight: &weight},
		{Id: 920002, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "beta", Models: "shared-user-model", Group: "default", Priority: &priority, Weight: &weight},
	}
	for i := range channels {
		require.NoError(t, channels[i].Insert())
	}
	excludeAlpha := []dto.ChannelFilter{{Kind: dto.FilterExcludeChannelIds, ExcludeChannelIds: []int{920001}}}
	excludeAll := []dto.ChannelFilter{{Kind: dto.FilterExcludeChannelIds, ExcludeChannelIds: []int{920001, 920002}}}

	previousMemoryCache := common.MemoryCacheEnabled
	t.Cleanup(func() { common.MemoryCacheEnabled = previousMemoryCache })

	// Database selection path (memory cache disabled).
	common.MemoryCacheEnabled = false
	selected, err := GetChannel([]string{"default"}, "shared-user-model", 0, excludeAlpha)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "beta", selected.Name)

	selected, err = GetChannel([]string{"default"}, "shared-user-model", 0, excludeAll)
	require.ErrorIs(t, err, ErrUserChannelsExhausted)
	assert.Nil(t, selected)

	selected, err = GetChannel([]string{"default"}, "shared-user-model", 0, nil)
	require.NoError(t, err)
	require.NotNil(t, selected)

	// In-memory cache selection path.
	common.MemoryCacheEnabled = true
	InitChannelCache()
	selected, err = GetRandomSatisfiedChannel([]string{"default"}, "shared-user-model", 0, excludeAlpha)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "beta", selected.Name)

	selected, err = GetRandomSatisfiedChannel([]string{"default"}, "shared-user-model", 0, excludeAll)
	require.ErrorIs(t, err, ErrUserChannelsExhausted)
	assert.Nil(t, selected)

	selected, err = GetRandomSatisfiedChannel([]string{"default"}, "shared-user-model", 0, nil)
	require.NoError(t, err)
	require.NotNil(t, selected)
}

func identityFilters(key string, channelTypes []int) []dto.ChannelFilter {
	return []dto.ChannelFilter{{
		Kind:                   dto.FilterTaskPluginIdentity,
		TaskPluginKey:          key,
		TaskPluginChannelTypes: channelTypes,
	}}
}

func TestUserGroupPoolSelectionAcrossGroups(t *testing.T) {
	truncateTables(t)
	high, low := int64(10), int64(0)
	weight := uint(1)
	channels := []Channel{
		{Id: 930001, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "default-high", Models: "pool-model,only-default", Group: "default", Priority: &high, Weight: &weight},
		{Id: 930002, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "vip-low", Models: "pool-model,only-vip", Group: "vip", Priority: &low, Weight: &weight},
	}
	for i := range channels {
		require.NoError(t, channels[i].Insert())
	}
	pool := []string{"default", "vip"}

	previousMemoryCache := common.MemoryCacheEnabled
	t.Cleanup(func() { common.MemoryCacheEnabled = previousMemoryCache })

	// Database selection path.
	common.MemoryCacheEnabled = false
	selected, err := GetChannel(pool, "only-vip", 0, nil)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "vip-low", selected.Name, "a model served only by an extra group must be reachable")

	selected, err = GetChannel(pool, "pool-model", 0, nil)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "default-high", selected.Name, "channel priority orders the merged pool")

	selected, err = GetChannel(pool, "pool-model", 1, nil)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "vip-low", selected.Name, "retry walks the merged priority tiers")

	// In-memory cache selection path.
	common.MemoryCacheEnabled = true
	InitChannelCache()
	selected, err = GetRandomSatisfiedChannel(pool, "only-vip", 0, nil)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "vip-low", selected.Name)

	selected, err = GetRandomSatisfiedChannel(pool, "pool-model", 0, nil)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "default-high", selected.Name)
}

func TestSharedPluginKeysFilterBothChannelSources(t *testing.T) {
	truncateTables(t)
	originalMemoryCache := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = true
	t.Cleanup(func() { common.MemoryCacheEnabled = originalMemoryCache; InitChannelCache() })
	filters := []dto.ChannelFilter{{Kind: dto.FilterTaskPluginIdentity, TaskPluginKey: "alpha", TaskPluginKeys: []string{"alpha", "beta"}}}
	var abilities []Ability
	for index, key := range []string{"alpha", "beta", "unrelated"} {
		setting := `{"task_plugin_key":"` + key + `"}`
		channel := Channel{Id: 910001 + index, Type: constant.ChannelTypeTaskPlugin, Status: common.ChannelStatusEnabled, Name: key, Models: "shared", Group: "default", Setting: &setting}
		require.NoError(t, channel.Insert())
		abilities = append(abilities, Ability{ChannelId: channel.Id, Model: "shared", Group: "default", Enabled: true})
		matches, _ := ChannelSatisfiesFilters(&channel, "shared", filters)
		assert.Equal(t, index < 2, matches)
	}
	filtered, _ := filterAbilitiesByConstraints(abilities, "shared", filters)
	assert.Equal(t, abilities[:2], filtered)
	InitChannelCache()
	channelSyncLock.RLock()
	kept, emptied := filterCandidateIDs([]int{910001, 910002, 910003}, "shared", filters)
	channelSyncLock.RUnlock()
	assert.Equal(t, []int{910001, 910002}, kept)
	assert.Empty(t, emptied)
}

func TestNewAPIChannelServesExtendedTaskPlugins(t *testing.T) {
	truncateTables(t)
	priority := int64(0)
	weight := uint(1)
	baseURL := "https://gateway.example"
	extended := `{"task_extend_plugin_keys":["alpha","gamma"]}`
	single := `{"task_plugin_key":"delta"}`
	channels := []Channel{
		{Id: 920001, Type: constant.ChannelTypeNewAPI, Status: common.ChannelStatusEnabled, Name: "gateway", Models: "shared,chat", Group: "default", Priority: &priority, Weight: &weight, BaseURL: &baseURL, Setting: &extended},
		{Id: 920002, Type: constant.ChannelTypeNewAPI, Status: common.ChannelStatusEnabled, Name: "gateway-single", Models: "shared", Group: "default", Priority: &priority, Weight: &weight, BaseURL: &baseURL, Setting: &single},
	}
	for i := range channels {
		require.NoError(t, channels[i].Insert())
	}

	selected, err := GetChannel([]string{"default"}, "shared", 0, identityFilters("alpha", nil))
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "gateway", selected.Name)
	selected, err = GetChannel([]string{"default"}, "shared", 0, identityFilters("delta", nil))
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "gateway-single", selected.Name, "a single task_plugin_key still binds a New API channel")
	selected, err = GetChannel([]string{"default"}, "shared", 0, identityFilters("beta", nil))
	require.NoError(t, err)
	assert.Nil(t, selected, "unbound plugins never reach the gateway channel")
	shared := []dto.ChannelFilter{{Kind: dto.FilterTaskPluginIdentity, TaskPluginKey: "beta", TaskPluginKeys: []string{"beta", "gamma"}}}
	selected, err = GetChannel([]string{"default"}, "shared", 0, shared)
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "gateway", selected.Name, "a bound shared-model candidate admits the channel")
	selected, err = GetChannel([]string{"default"}, "chat", 0, identityFilters("", nil))
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, "gateway", selected.Name, "requests without a pinned plugin keep using the gateway")
}

func TestCandidateSourcesAgreeAcrossGroupsTiersAndFilters(t *testing.T) {
	truncateTables(t)
	high, low := int64(10), int64(-5)
	smallWeight, largeWeight := uint(1), uint(50)
	channels := []Channel{
		{Id: 940001, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "default-high", Models: "pool-model,only-default", Group: "default", Priority: &high, Weight: &smallWeight},
		{Id: 940002, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "vip-low", Models: "pool-model,only-vip", Group: "vip", Priority: &low, Weight: &largeWeight},
		{Id: 940003, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusManuallyDisabled, Name: "vip-disabled", Models: "pool-model", Group: "vip", Priority: &high, Weight: &largeWeight},
	}
	for i := range channels {
		require.NoError(t, channels[i].Insert())
	}
	pool := []string{"default", "vip"}
	excludeDefault := []dto.ChannelFilter{{Kind: dto.FilterExcludeChannelIds, ExcludeChannelIds: []int{940001}}}

	previousMemoryCache := common.MemoryCacheEnabled
	t.Cleanup(func() {
		common.MemoryCacheEnabled = previousMemoryCache
		InitChannelCache()
	})

	type source struct {
		name string
		call func(groups []string, model string, retry int, filters []dto.ChannelFilter) (*Channel, error)
	}
	sources := []source{
		{name: "abilities", call: GetChannel},
		{name: "memory", call: GetRandomSatisfiedChannel},
	}
	cases := []struct {
		name    string
		groups  []string
		model   string
		retry   int
		filters []dto.ChannelFilter
		want    string
		wantErr error
	}{
		{name: "highest tier wins across the pool", groups: pool, model: "pool-model", want: "default-high"},
		{name: "retry walks down to the lower tier", groups: pool, model: "pool-model", retry: 1, want: "vip-low"},
		{name: "retry past the last tier keeps the lowest", groups: pool, model: "pool-model", retry: 5, want: "vip-low"},
		{name: "model only in an extra group", groups: pool, model: "only-vip", want: "vip-low"},
		{name: "single group with a disabled top tier", groups: []string{"vip"}, model: "pool-model", retry: 1, want: "vip-low"},
		{name: "single group ignores the other group", groups: []string{"default"}, model: "pool-model", want: "default-high"},
		{name: "breaker exclusion removes the only candidate", groups: []string{"default"}, model: "pool-model", retry: 1, filters: excludeDefault, wantErr: ErrUserChannelsExhausted},
	}

	for _, tc := range cases {
		for _, src := range sources {
			t.Run(tc.name+"/"+src.name, func(t *testing.T) {
				common.MemoryCacheEnabled = src.name == "memory"
				InitChannelCache()
				selected, err := src.call(tc.groups, tc.model, tc.retry, tc.filters)
				if tc.wantErr != nil {
					require.ErrorIs(t, err, tc.wantErr)
					return
				}
				require.NoError(t, err)
				if tc.want == "" {
					assert.Nil(t, selected)
					return
				}
				require.NotNil(t, selected)
				assert.Equal(t, tc.want, selected.Name)
			})
		}
	}

	// Zero-weight tiers still select every candidate: a weight of 0 means "not
	// configured", not "never route here".
	common.MemoryCacheEnabled = true
	InitChannelCache()
	seen := make(map[string]bool)
	for range 200 {
		selected, err := GetRandomSatisfiedChannel([]string{"vip"}, "only-vip", 0, nil)
		require.NoError(t, err)
		require.NotNil(t, selected)
		seen[selected.Name] = true
	}
	assert.Equal(t, map[string]bool{"vip-low": true}, seen)
}
