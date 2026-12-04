package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetNextEnabledKeyExcludesTriedIndexes(t *testing.T) {
	channel := &Channel{Id: -987654, Key: "key-a\nkey-b", ChannelInfo: ChannelInfo{
		IsMultiKey: true, MultiKeySize: 2, MultiKeyMode: constant.MultiKeyModeRandom,
		MultiKeyStatusList: map[int]int{0: common.ChannelStatusEnabled, 1: common.ChannelStatusEnabled},
	}}
	key, index, apiErr := channel.GetNextEnabledKey(map[int]struct{}{0: {}})
	require.Nil(t, apiErr)
	assert.Equal(t, "key-b", key)
	assert.Equal(t, 1, index)
}

func TestGetNextEnabledKeyPollingSkipsTriedIndexes(t *testing.T) {
	setupChannelStatusTest(t)
	channel := Channel{Key: "key-a\nkey-b", Status: common.ChannelStatusEnabled, ChannelInfo: ChannelInfo{
		IsMultiKey: true, MultiKeySize: 2, MultiKeyMode: constant.MultiKeyModePolling,
		MultiKeyPollingIndex: 0,
		MultiKeyStatusList:   map[int]int{0: common.ChannelStatusEnabled, 1: common.ChannelStatusEnabled},
	}}
	require.NoError(t, DB.Create(&channel).Error)
	key, index, apiErr := channel.GetNextEnabledKey(map[int]struct{}{0: {}})
	require.Nil(t, apiErr)
	assert.Equal(t, "key-b", key)
	assert.Equal(t, 1, index)
}

func TestGetNextEnabledKeyErrorsWhenAllEnabledIndexesAreExcluded(t *testing.T) {
	channel := &Channel{Id: -987653, Key: "key-a\nkey-b", ChannelInfo: ChannelInfo{
		IsMultiKey: true, MultiKeySize: 2, MultiKeyMode: constant.MultiKeyModeRandom,
		MultiKeyStatusList: map[int]int{0: common.ChannelStatusEnabled, 1: common.ChannelStatusEnabled},
	}}
	_, _, apiErr := channel.GetNextEnabledKey(map[int]struct{}{0: {}, 1: {}})
	require.NotNil(t, apiErr)
	assert.Equal(t, types.ErrorCodeChannelNoAvailableKey, apiErr.GetErrorCode())
}
