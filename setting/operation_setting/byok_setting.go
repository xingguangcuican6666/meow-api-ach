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
	"math"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/setting/config"
)

// BYOK 个人渠道：普通用户携带自己的上游 Key / 地址创建渠道，渠道全部映射到
// 形如 byok_<userId> 的个人分组。个人分组只在 TokenAuth 校验中对该用户本人
// 放行，因此候选池天然按用户隔离，不需要改动渠道选择器。

const byokGroupPrefix = "byok_"

// 个人分组倍率的上界：分组倍率会直接乘进计费，缺少上界时一个误填的超大值
// 会让所有请求预扣费溢出。0 是合法值，表示该个人分组免费。
const maxBYOKGroupRatio = 1000

// BYOK 设置项字段名，供管理员配置「用户可自行编辑哪些字段」。
const (
	BYOKFieldName           = "name"
	BYOKFieldBaseURL        = "base_url"
	BYOKFieldKey            = "key"
	BYOKFieldModels         = "models"
	BYOKFieldTestModel      = "test_model"
	BYOKFieldModelMapping   = "model_mapping"
	BYOKFieldPriority       = "priority"
	BYOKFieldWeight         = "weight"
	BYOKFieldParamOverride  = "param_override"
	BYOKFieldHeaderOverride = "header_override"
	BYOKFieldForceFormat    = "force_format"
	BYOKFieldThinking       = "thinking_to_content"
	BYOKFieldSystemPrompt   = "system_prompt"
)

var defaultBYOKEditableFields = []string{
	BYOKFieldName,
	BYOKFieldKey,
	BYOKFieldModels,
	BYOKFieldTestModel,
	BYOKFieldModelMapping,
}

// BYOKFieldRule overrides the legacy editable list for one non-secret field.
type BYOKFieldRule struct {
	Mode   string   `json:"mode"`
	Values []string `json:"values"`
}

// BYOKSetting 控制用户自带渠道功能的开关、可选项和可编辑范围。
type BYOKSetting struct {
	FieldRules map[string]BYOKFieldRule `json:"field_rules"`
	// Enabled 总开关；关闭后禁止新建和编辑，已有渠道仍可通过原 token 使用。
	Enabled bool `json:"enabled"`
	// AllowedChannelTypes 用户可选择的渠道类型，管理员从这里预配置选项。
	AllowedChannelTypes []int `json:"allowed_channel_types"`
	// EditableFields 用户可自行编辑的字段；未列出的字段保持管理员默认值。
	EditableFields []string `json:"editable_fields"`
	// AllowCustomBaseURL 是否允许用户填写上游地址；关闭时只能使用渠道类型的内置地址。
	AllowCustomBaseURL bool `json:"allow_custom_base_url"`
	// MaxChannelsPerUser 单个用户最多可创建的个人渠道数。
	MaxChannelsPerUser int `json:"max_channels_per_user"`
	// MaxModelsPerChannel 单个渠道最多声明的模型数。
	MaxModelsPerChannel int `json:"max_models_per_channel"`
	// GroupRatio 个人分组的计费倍率。
	GroupRatio float64 `json:"group_ratio"`
	// ModelPresets 管理员预置的模型清单，用户在表单中从中勾选。
	ModelPresets []string `json:"model_presets"`
	// DefaultModels 新建渠道时的默认模型（逗号分隔），为空时取 ModelPresets 的前几项。
	DefaultModels string `json:"default_models"`
	// DefaultTestModel 新建渠道时的默认测试模型。
	DefaultTestModel string `json:"default_test_model"`
	// DefaultPriority 新建渠道时的默认优先级。
	DefaultPriority int64 `json:"default_priority"`
	// DefaultWeight 新建渠道时的默认权重。
	DefaultWeight uint `json:"default_weight"`
	// 以下默认值用于「已放开编辑」的字段：新建渠道时先填进表单，用户仍可修改；
	// 未放开的字段不写这些值，仍由服务器保留空/默认。JSON 类字段存 JSON 文本。
	DefaultBaseURL           string `json:"default_base_url"`
	DefaultModelMapping      string `json:"default_model_mapping"`
	DefaultParamOverride     string `json:"default_param_override"`
	DefaultHeaderOverride    string `json:"default_header_override"`
	DefaultForceFormat       bool   `json:"default_force_format"`
	DefaultThinkingToContent bool   `json:"default_thinking_to_content"`
	DefaultSystemPrompt      string `json:"default_system_prompt"`
	// 以下候选值用于「已放开编辑」的字段：用户表单把它们列为可选，用户仍可自行
	// 输入；未放开编辑的字段即使配置了候选值也不会展示。
	BaseURLPresets      []string `json:"base_url_presets"`
	TestModelPresets    []string `json:"test_model_presets"`
	SystemPromptPresets []string `json:"system_prompt_presets"`
}

var byokSetting = BYOKSetting{
	FieldRules:          map[string]BYOKFieldRule{},
	Enabled:             false,
	AllowedChannelTypes: []int{1, 14, 24},
	EditableFields:      append([]string(nil), defaultBYOKEditableFields...),
	AllowCustomBaseURL:  true,
	MaxChannelsPerUser:  5,
	MaxModelsPerChannel: 50,
	GroupRatio:          1,
	ModelPresets:        []string{},
	DefaultModels:       "",
	DefaultTestModel:    "",
	DefaultPriority:     0,
	DefaultWeight:       0,
}

func init() {
	config.GlobalConfig.Register("byok_setting", &byokSetting)
}

func GetBYOKSetting() *BYOKSetting {
	return &byokSetting
}

// IsChannelTypeAllowed 判断渠道类型是否在管理员白名单内。
func (s *BYOKSetting) IsChannelTypeAllowed(channelType int) bool {
	for _, allowed := range s.AllowedChannelTypes {
		if allowed == channelType {
			return true
		}
	}
	return false
}

// IsFieldEditable 判断字段是否允许用户自行编辑。
func (s *BYOKSetting) IsFieldEditable(field string) bool {
	for _, editable := range s.EditableFields {
		if editable == field {
			return true
		}
	}
	return false
}

// Ratio 返回个人分组倍率，非法值回退到 1 并钳制上界。
func (s *BYOKSetting) Ratio() float64 {
	ratio := s.GroupRatio
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 0 {
		return 1
	}
	if ratio > maxBYOKGroupRatio {
		return maxBYOKGroupRatio
	}
	return ratio
}

// BYOKGroupName 返回用户个人分组的稳定名称。
func BYOKGroupName(userId int) string {
	return byokGroupPrefix + strconv.Itoa(userId)
}

// ParseBYOKGroupName 解析个人分组名，只接受规范形式 byok_<正整数>。
func ParseBYOKGroupName(name string) (int, bool) {
	suffix, ok := strings.CutPrefix(name, byokGroupPrefix)
	if !ok || suffix == "" {
		return 0, false
	}
	userId, err := strconv.Atoi(suffix)
	if err != nil || userId <= 0 || strconv.Itoa(userId) != suffix {
		return 0, false
	}
	return userId, true
}

// IsBYOKGroup 判断分组名是否为个人分组。
func IsBYOKGroup(name string) bool {
	_, ok := ParseBYOKGroupName(name)
	return ok
}

// GetBYOKGroupRatio 返回个人分组的倍率；非个人分组返回 false。
func GetBYOKGroupRatio(name string) (float64, bool) {
	if !IsBYOKGroup(name) {
		return 0, false
	}
	return byokSetting.Ratio(), true
}
