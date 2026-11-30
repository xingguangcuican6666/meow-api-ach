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

package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setLatencyWeightingForTest flips routing_setting.latency_weighting_enabled
// and refreshes the snapshot the selector reads.
func setLatencyWeightingForTest(t *testing.T, enabled bool) {
	t.Helper()
	routing := *operation_setting.GetRoutingSetting()
	routing.LatencyWeightingEnabled = enabled
	operation_setting.SetRoutingSetting(routing)
	snapshot, err := BuildRequestPolicy(config.GlobalConfig.ExportAllConfigs())
	require.NoError(t, err)
	StoreRequestPolicySnapshot(snapshot)
}

func setupChannelLatencyTest(t *testing.T) {
	t.Helper()
	channelLatencyStatesMu.Lock()
	channelLatencyStates = make(map[channelLatencyKey]*channelLatencyState)
	modelLatencyStates = make(map[string]*channelLatencyState)
	channelLatencyStatesMu.Unlock()
	setLatencyWeightingForTest(t, true)
	t.Cleanup(func() {
		channelLatencyStatesMu.Lock()
		channelLatencyStates = make(map[channelLatencyKey]*channelLatencyState)
		modelLatencyStates = make(map[string]*channelLatencyState)
		channelLatencyStatesMu.Unlock()
		channelLatencyClock = func() int64 { return time.Now().Unix() }
	})
}

func TestChannelLatencyMultiplier(t *testing.T) {
	setupChannelLatencyTest(t)

	// Without data every pair is neutral: absent from the multiplier map.
	assert.Empty(t, ChannelLatencyMultiplier([]int{42}, "gpt-4o"))

	// Model-wide aggregate over ten channels at ~2000ms.
	for id := 1; id <= 10; id++ {
		RecordChannelTtft(id, "gpt-4o", 2*time.Second)
	}
	// Channel 42 converges to ~6000ms, three times the average.
	for i := 0; i < 3; i++ {
		RecordChannelTtft(42, "gpt-4o", 6*time.Second)
	}
	// Channel 43 tracks the model average.
	for i := 0; i < 3; i++ {
		RecordChannelTtft(43, "gpt-4o", 2*time.Second)
	}

	multipliers := ChannelLatencyMultiplier([]int{42, 43, 44}, "gpt-4o")
	require.Contains(t, multipliers, 42)
	assert.Less(t, multipliers[42], 0.5, "a 3x slower pair must be clearly demoted")
	assert.GreaterOrEqual(t, multipliers[42], 0.1, "the demotion floor keeps a share of traffic")
	assert.NotContains(t, multipliers, 43, "an average pair keeps its full weight")
	assert.NotContains(t, multipliers, 44, "a pair without its own samples stays neutral")

	// Disabling the switch restores neutral weights.
	setLatencyWeightingForTest(t, false)
	assert.Empty(t, ChannelLatencyMultiplier([]int{42}, "gpt-4o"))
}
