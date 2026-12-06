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

package operation_setting

import (
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

// MultimodalRoutingSetting prefers explicit channels for requests whose
// context still carries non-text content (images, files, audio). Models that
// a provider only partly supports fail such requests on the default routing,
// so a request with multimodal content is tried on the configured channels in
// the listed order first. Once the client compresses the context and no
// multimodal content remains, the request follows the default routing again.
type MultimodalRoutingSetting struct {
	Enabled         bool             `json:"enabled"`
	ModelChannelMap map[string][]int `json:"model_channel_map"`
}

var multimodalRoutingSetting = MultimodalRoutingSetting{
	Enabled:         false,
	ModelChannelMap: map[string][]int{},
}

func init() {
	config.GlobalConfig.Register("multimodal_routing_setting", &multimodalRoutingSetting)
}

func GetMultimodalRoutingSetting() *MultimodalRoutingSetting {
	return &multimodalRoutingSetting
}

// ChannelsForModel returns the preferred channels for the model in configured
// order, or nil when the setting is disabled or the model has no mapping.
func (s *MultimodalRoutingSetting) ChannelsForModel(model string) []int {
	if s == nil || !s.Enabled {
		return nil
	}
	channels := s.ModelChannelMap[model]
	if len(channels) == 0 {
		return nil
	}
	return channels
}

// MultimodalRoutingMapOptionKey is the options-table key holding the map JSON.
const MultimodalRoutingMapOptionKey = "multimodal_routing_setting.model_channel_map"

// ValidateMultimodalRoutingMap checks that the stored value decodes into a
// model -> ordered channel id list map with non-empty model names, positive
// channel ids, and no duplicate channel per model.
func ValidateMultimodalRoutingMap(value string) error {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	channelMap := map[string][]int{}
	if err := common.Unmarshal([]byte(value), &channelMap); err != nil {
		return fmt.Errorf("multimodal routing map must be a JSON object of model name to channel ids: %w", err)
	}
	for model, channelIDs := range channelMap {
		if strings.TrimSpace(model) == "" {
			return fmt.Errorf("multimodal routing map has an empty model name")
		}
		if len(channelIDs) == 0 {
			return fmt.Errorf("multimodal routing map entry %q has no channel", model)
		}
		seen := make(map[int]struct{}, len(channelIDs))
		for _, channelID := range channelIDs {
			if channelID <= 0 {
				return fmt.Errorf("multimodal routing map entry %q has an invalid channel id: %d", model, channelID)
			}
			if _, duplicate := seen[channelID]; duplicate {
				return fmt.Errorf("multimodal routing map entry %q repeats channel id %d", model, channelID)
			}
			seen[channelID] = struct{}{}
		}
	}
	return nil
}
