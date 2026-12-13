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

package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Personal channels (BYOK): a regular user brings an upstream key and address,
// the server pins the row to the user's own group byok_<userId>. Every request
// handled here re-derives ownership, group, status and the advanced settings
// from the server side; the request body only ever carries the fields the
// operator opened up in byok_setting.

const (
	// personalChannelNameMaxLen keeps the name a label, matching the admin
	// channel form's name column semantics.
	personalChannelNameMaxLen = 100
	// personalChannelPriorityBound and personalChannelWeightBound clamp the
	// routing knobs a user may set; a personal channel competes only inside its
	// owner's group, but an absurd value still skews the group's ordering.
	personalChannelPriorityBound = 1000
	personalChannelWeightBound   = 1000
	// personalChannelDefaultPresetModels bounds how many of the operator's model
	// presets seed a new channel when no default model list is configured.
	personalChannelDefaultPresetModels = 5
)

// personalChannelRequest only declares the fields a user may influence. The
// ownership, group, status, tag, multi-key state and every other channel
// column stay server-assigned, so an extra key in the body can never reach the
// database.
type personalChannelRequest struct {
	Options           map[string]string `json:"options,omitempty"`
	Name              *string           `json:"name"`
	Type              *int              `json:"type"`
	BaseURL           *string           `json:"base_url"`
	Key               *string           `json:"key"`
	Models            *string           `json:"models"`
	TestModel         *string           `json:"test_model"`
	ModelMapping      *string           `json:"model_mapping"`
	Priority          *int64            `json:"priority"`
	Weight            *uint             `json:"weight"`
	ParamOverride     *string           `json:"param_override"`
	HeaderOverride    *string           `json:"header_override"`
	ForceFormat       *bool             `json:"force_format"`
	ThinkingToContent *bool             `json:"thinking_to_content"`
	SystemPrompt      *string           `json:"system_prompt"`
}

func personalChannelGroup(userId int) string {
	return operation_setting.BYOKGroupName(userId)
}

// personalChannelEnabled answers the CRUD guard with the shared "feature not
// enabled" message. Reading the existing list stays available so a user can
// still see (and delete) channels created before the switch was turned off.
func personalChannelEnabled(c *gin.Context) bool {
	if operation_setting.GetBYOKSetting().Enabled {
		return true
	}
	common.ApiErrorI18n(c, i18n.MsgFeatureDisabled)
	return false
}

// normalizePersonalChannelModels trims, de-duplicates and bound-checks the
// model list. It rejects an empty list because an ability-less channel would
// silently route nothing.
func normalizePersonalChannelModels(raw string, maxModels int) (string, error) {
	models := splitModels(raw)
	if len(models) == 0 {
		return "", errors.New("models cannot be empty")
	}
	if maxModels > 0 && len(models) > maxModels {
		return "", fmt.Errorf("at most %d models are allowed", maxModels)
	}
	for _, name := range models {
		if len(name) > 255 {
			return "", fmt.Errorf("model name is too long: %s", name)
		}
	}
	return strings.Join(models, ","), nil
}

func splitModels(raw string) []string {
	seen := make(map[string]struct{})
	models := make([]string, 0, strings.Count(raw, ",")+1)
	for model := range strings.SplitSeq(raw, ",") {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		if _, dup := seen[model]; dup {
			continue
		}
		seen[model] = struct{}{}
		models = append(models, model)
	}
	return models
}

// validatePersonalBaseURL checks an operator-allowed custom upstream address.
// The SSRF check runs here as well as on every request so a user cannot point
// the platform at an internal service through their own channel.
func validatePersonalBaseURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || parsed.Fragment != "" {
		return "", errors.New("invalid base URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("base URL must use http or https")
	}
	if parsed.User != nil {
		return "", errors.New("base URL must not embed credentials")
	}
	if err := service.ValidateSSRFProtectedFetchURL(trimmed); err != nil {
		return "", err
	}
	return strings.TrimRight(trimmed, "/"), nil
}

// personalChannelFieldDefault returns the operator's prefill for one editable
// field, or nil when the operator left it unset. A prefill only seeds the form
// on create; once the field is exposed, the user's own value is what is saved.
// JSON fields are validated here so a malformed operator value is dropped
// instead of being stored on a user's channel.
func personalChannelFieldDefault(setting *operation_setting.BYOKSetting, field string) *string {
	var value string
	jsonField := true
	switch field {
	case operation_setting.BYOKFieldBaseURL:
		value, jsonField = setting.DefaultBaseURL, false
	case operation_setting.BYOKFieldModelMapping:
		value = setting.DefaultModelMapping
	case operation_setting.BYOKFieldParamOverride:
		value = setting.DefaultParamOverride
	case operation_setting.BYOKFieldHeaderOverride:
		value = setting.DefaultHeaderOverride
	case operation_setting.BYOKFieldSystemPrompt:
		value, jsonField = setting.DefaultSystemPrompt, false
	default:
		return nil
	}
	value = strings.TrimSpace(value)
	if value == "" || value == "{}" {
		return nil
	}
	if jsonField {
		parsed := map[string]any{}
		if err := common.UnmarshalJsonStr(value, &parsed); err != nil || len(parsed) == 0 {
			common.SysLog(fmt.Sprintf("byok_setting: ignoring invalid JSON prefill for %s", field))
			return nil
		}
	}
	return &value
}

// personalChannelFieldPresets returns the operator's candidate values for the
// editable fields, keyed by field name. A preset never restricts the user: the
// form lists them as suggestions and still accepts a typed value. Presets for a
// locked field are dropped, because the form renders that field read-only.
func personalChannelFieldPresets(setting *operation_setting.BYOKSetting) map[string][]string {
	candidates := map[string][]string{
		operation_setting.BYOKFieldBaseURL:      setting.BaseURLPresets,
		operation_setting.BYOKFieldTestModel:    setting.TestModelPresets,
		operation_setting.BYOKFieldSystemPrompt: setting.SystemPromptPresets,
	}
	presets := make(map[string][]string, len(candidates))
	for field, values := range candidates {
		if !setting.IsFieldEditable(field) {
			continue
		}
		cleaned := make([]string, 0, len(values))
		for _, value := range values {
			if value = strings.TrimSpace(value); value != "" {
				cleaned = append(cleaned, value)
			}
		}
		if len(cleaned) > 0 {
			presets[field] = cleaned
		}
	}
	if len(presets) == 0 {
		return nil
	}
	return presets
}

// resolvePersonalBaseURL applies the operator policy to a requested address.
// When custom addresses are switched off the request value is discarded and the
// channel falls back to the provider's built-in address; a provider without a
// built-in address then cannot be created at all.
func resolvePersonalBaseURL(setting *operation_setting.BYOKSetting, raw string, channelType int) (*string, error) {
	if !setting.AllowCustomBaseURL || !setting.IsFieldEditable(operation_setting.BYOKFieldBaseURL) {
		if constant.GetChannelBaseURL(channelType) == "" {
			return nil, errors.New("custom base URL is not allowed for this channel type")
		}
		return nil, nil
	}
	normalized, err := validatePersonalBaseURL(raw)
	if err != nil {
		return nil, err
	}
	if normalized == "" {
		return nil, nil
	}
	return &normalized, nil
}

func clampPersonalPriority(value int64) int64 {
	if value > personalChannelPriorityBound {
		return personalChannelPriorityBound
	}
	if value < -personalChannelPriorityBound {
		return -personalChannelPriorityBound
	}
	return value
}

func clampPersonalWeight(value uint) uint {
	if value > personalChannelWeightBound {
		return personalChannelWeightBound
	}
	return value
}

// buildPersonalChannelSetting serialises the subset of ChannelSettings the
// operator exposes. Proxy and task plugin bindings never
// come from a user: they would change where and how the platform connects.
func buildPersonalChannelSetting(setting *operation_setting.BYOKSetting, req *personalChannelRequest, creating bool) *string {

	channelSetting := dto.ChannelSettings{}
	if setting.IsFieldEditable(operation_setting.BYOKFieldForceFormat) {
		switch {
		case req.ForceFormat != nil:
			channelSetting.ForceFormat = *req.ForceFormat
		case creating:
			channelSetting.ForceFormat = setting.DefaultForceFormat
		}
	}
	if setting.IsFieldEditable(operation_setting.BYOKFieldThinking) {
		switch {
		case req.ThinkingToContent != nil:
			channelSetting.ThinkingToContent = *req.ThinkingToContent
		case creating:
			channelSetting.ThinkingToContent = setting.DefaultThinkingToContent
		}
	}
	if setting.IsFieldEditable(operation_setting.BYOKFieldSystemPrompt) {
		switch {
		case req.SystemPrompt != nil:
			channelSetting.SystemPrompt = strings.TrimSpace(*req.SystemPrompt)
		case creating:
			channelSetting.SystemPrompt = strings.TrimSpace(setting.DefaultSystemPrompt)
		}
	}
	if channelSetting.ForceFormat == false && channelSetting.ThinkingToContent == false && channelSetting.SystemPrompt == "" {
		return nil
	}
	encoded, err := common.Marshal(channelSetting)
	if err != nil {
		return nil
	}
	return common.GetPointer(string(encoded))
}

// personalChannelOwnsSetting reports whether the operator exposes any
// ChannelSettings field. When it does, the request is the complete desired
// state of that subset, so clearing every switch must also clear the column.
func personalChannelOwnsSetting(setting *operation_setting.BYOKSetting) bool {
	return setting.IsFieldEditable(operation_setting.BYOKFieldForceFormat) ||
		setting.IsFieldEditable(operation_setting.BYOKFieldThinking) ||
		setting.IsFieldEditable(operation_setting.BYOKFieldSystemPrompt)
}

// applyPersonalChannelFields copies the user-editable request fields onto the
// channel. Fields the operator did not open up are left untouched, so on update
// they keep their stored value and on create they keep the operator defaults.
func applyPersonalChannelFields(setting *operation_setting.BYOKSetting, channel *model.Channel, req *personalChannelRequest, creating bool) error {
	if err := applyPersonalFieldRules(setting, req); err != nil {
		return err
	}
	if setting.IsFieldEditable(operation_setting.BYOKFieldName) && req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return errors.New("name cannot be empty")
		}
		if len(name) > personalChannelNameMaxLen {
			return fmt.Errorf("name must not exceed %d characters", personalChannelNameMaxLen)
		}
		channel.Name = name
	} else if creating {
		channel.Name = constant.GetChannelTypeName(channel.Type)
	}

	if setting.IsFieldEditable(operation_setting.BYOKFieldModels) {
		if req.Models != nil {
			models, err := normalizePersonalChannelModels(*req.Models, setting.MaxModelsPerChannel)
			if err != nil {
				return err
			}
			channel.Models = models
		} else if creating {
			channel.Models = defaultPersonalChannelModels(setting)
		}
	} else if creating {
		channel.Models = defaultPersonalChannelModels(setting)
	}
	if creating && strings.TrimSpace(channel.Models) == "" {
		return errors.New("models cannot be empty")
	}

	if setting.IsFieldEditable(operation_setting.BYOKFieldTestModel) && req.TestModel != nil {
		testModel := strings.TrimSpace(*req.TestModel)
		if testModel != "" {
			channel.TestModel = &testModel
		} else {
			channel.TestModel = nil
		}
	} else if creating {
		if defaultTestModel := strings.TrimSpace(setting.DefaultTestModel); defaultTestModel != "" {
			channel.TestModel = &defaultTestModel
		}
	}

	if setting.IsFieldEditable(operation_setting.BYOKFieldModelMapping) {
		if req.ModelMapping != nil {
			mapping := strings.TrimSpace(*req.ModelMapping)
			if mapping == "" || mapping == "{}" {
				channel.ModelMapping = nil
			} else {
				channel.ModelMapping = &mapping
			}
		} else if creating {
			channel.ModelMapping = normalizeOptionalJSON(personalChannelFieldDefault(setting, operation_setting.BYOKFieldModelMapping))
		}
	}

	if setting.IsFieldEditable(operation_setting.BYOKFieldPriority) && req.Priority != nil {
		channel.Priority = common.GetPointer(clampPersonalPriority(*req.Priority))
	} else if creating {
		channel.Priority = common.GetPointer(setting.DefaultPriority)
	}
	if setting.IsFieldEditable(operation_setting.BYOKFieldWeight) && req.Weight != nil {
		channel.Weight = common.GetPointer(clampPersonalWeight(*req.Weight))
	} else if creating {
		channel.Weight = common.GetPointer(setting.DefaultWeight)
	}

	if setting.IsFieldEditable(operation_setting.BYOKFieldParamOverride) {
		if req.ParamOverride != nil {
			channel.ParamOverride = normalizeOptionalJSON(req.ParamOverride)
		} else if creating {
			channel.ParamOverride = normalizeOptionalJSON(personalChannelFieldDefault(setting, operation_setting.BYOKFieldParamOverride))
		}
	}
	if setting.IsFieldEditable(operation_setting.BYOKFieldHeaderOverride) {
		if req.HeaderOverride != nil {
			channel.HeaderOverride = normalizeOptionalJSON(req.HeaderOverride)
		} else if creating {
			channel.HeaderOverride = normalizeOptionalJSON(personalChannelFieldDefault(setting, operation_setting.BYOKFieldHeaderOverride))
		}
	}
	if personalChannelOwnsSetting(setting) || len(setting.FieldRules) > 0 {
		channel.Setting = buildPersonalChannelSetting(setting, req, creating)
	}
	if len(setting.FieldRules) > 0 {
		return applyPersonalOptions(channel, req.Options, setting.FieldRules)
	}
	return nil
}

// normalizeOptionalJSON stores an override as NULL when it is empty or an
// empty object, so clearing an override from the editor actually removes it.
// A nil prefill is passed through as nil instead of being dereferenced.
func normalizeOptionalJSON(raw *string) *string {
	if raw == nil {
		return nil
	}
	value := strings.TrimSpace(*raw)
	if value == "" || value == "{}" {
		return nil
	}
	return &value
}

func defaultPersonalChannelModels(setting *operation_setting.BYOKSetting) string {
	if models := strings.TrimSpace(setting.DefaultModels); models != "" {
		return strings.Join(splitModels(models), ",")
	}
	presets := setting.ModelPresets
	if len(presets) > personalChannelDefaultPresetModels {
		presets = presets[:personalChannelDefaultPresetModels]
	}
	return strings.Join(splitModels(strings.Join(presets, ",")), ",")
}

// sanitizedPersonalChannel is the response shape for the owner. It exposes
// configuration and health but never the stored credential.
type sanitizedPersonalChannel struct {
	Options        map[string]string `json:"options,omitempty"`
	Id             int               `json:"id"`
	Name           string            `json:"name"`
	Type           int               `json:"type"`
	BaseURL        string            `json:"base_url"`
	KeySet         bool              `json:"key_set"`
	Models         string            `json:"models"`
	TestModel      string            `json:"test_model"`
	ModelMapping   string            `json:"model_mapping"`
	Priority       int64             `json:"priority"`
	Weight         int               `json:"weight"`
	Status         int               `json:"status"`
	TestTime       int64             `json:"test_time"`
	ResponseTime   int               `json:"response_time"`
	UsedQuota      int64             `json:"used_quota"`
	CreatedTime    int64             `json:"created_time"`
	Setting        string            `json:"setting"`
	ParamOverride  string            `json:"param_override"`
	HeaderOverride string            `json:"header_override"`
	Group          string            `json:"group"`
}

func sanitizePersonalChannel(channel *model.Channel) sanitizedPersonalChannel {
	testModel := ""
	if channel.TestModel != nil {
		testModel = *channel.TestModel
	}
	setting := ""
	if channel.Setting != nil {
		setting = *channel.Setting
	}
	paramOverride := ""
	if channel.ParamOverride != nil {
		paramOverride = *channel.ParamOverride
	}
	headerOverride := ""
	if channel.HeaderOverride != nil {
		headerOverride = *channel.HeaderOverride
	}
	modelMapping := ""
	if channel.ModelMapping != nil {
		modelMapping = *channel.ModelMapping
	}
	baseURL := ""
	if channel.BaseURL != nil {
		baseURL = *channel.BaseURL
	}
	return sanitizedPersonalChannel{
		Options:        personalChannelOptions(channel),
		Id:             channel.Id,
		Name:           channel.Name,
		Type:           channel.Type,
		BaseURL:        baseURL,
		KeySet:         channel.Key != "",
		Models:         channel.Models,
		TestModel:      testModel,
		ModelMapping:   modelMapping,
		Priority:       channel.GetPriority(),
		Weight:         channel.GetWeight(),
		Status:         channel.Status,
		TestTime:       channel.TestTime,
		ResponseTime:   channel.ResponseTime,
		UsedQuota:      channel.UsedQuota,
		CreatedTime:    channel.CreatedTime,
		Setting:        setting,
		ParamOverride:  paramOverride,
		HeaderOverride: headerOverride,
		Group:          channel.Group,
	}
}

// GetPersonalChannelMeta returns the operator's preconfiguration so the user
// form can render exactly the choices it is allowed to offer.
func GetPersonalChannelMeta(c *gin.Context) {
	setting := personalChannelPolicy()
	types := make([]gin.H, 0, len(setting.AllowedChannelTypes))
	for _, channelType := range setting.AllowedChannelTypes {
		types = append(types, gin.H{
			"id":       channelType,
			"name":     constant.GetChannelTypeName(channelType),
			"base_url": constant.GetChannelBaseURL(channelType),
		})
	}
	common.ApiSuccess(c, gin.H{
		"enabled":                setting.Enabled,
		"group":                  personalChannelGroup(c.GetInt("id")),
		"group_ratio":            setting.Ratio(),
		"allowed_channel_types":  types,
		"editable_fields":        setting.EditableFields,
		"field_rules":            setting.FieldRules,
		"allow_custom_base_url":  setting.AllowCustomBaseURL && (setting.IsFieldEditable(operation_setting.BYOKFieldBaseURL) || setting.FieldRules["base_url"].Mode == "fixed"),
		"max_channels_per_user":  setting.MaxChannelsPerUser,
		"max_models_per_channel": setting.MaxModelsPerChannel,
		"model_presets":          setting.ModelPresets,
		"default_models":         defaultPersonalChannelModels(setting),
		"default_test_model":     setting.DefaultTestModel,
		"default_priority":       setting.DefaultPriority,
		"default_weight":         setting.DefaultWeight,
		// Per-field prefills for the fields the operator opened up; nil means
		// the operator left that field unset.
		"default_base_url":            personalChannelFieldDefault(setting, operation_setting.BYOKFieldBaseURL),
		"default_model_mapping":       personalChannelFieldDefault(setting, operation_setting.BYOKFieldModelMapping),
		"default_param_override":      personalChannelFieldDefault(setting, operation_setting.BYOKFieldParamOverride),
		"default_header_override":     personalChannelFieldDefault(setting, operation_setting.BYOKFieldHeaderOverride),
		"default_system_prompt":       personalChannelFieldDefault(setting, operation_setting.BYOKFieldSystemPrompt),
		"default_force_format":        setting.DefaultForceFormat,
		"default_thinking_to_content": setting.DefaultThinkingToContent,
		// Candidate values for editable fields (`field_presets`), filtered to
		// the fields the operator actually exposed.
		"field_presets": personalChannelFieldPresets(setting),
	})
}

// GetPersonalChannels lists the caller's own channels. Credentials are omitted
// at the query level, so a bug in the response mapping still cannot leak one.
func GetPersonalChannels(c *gin.Context) {
	channels, err := model.GetPersonalChannelsByOwner(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	result := make([]sanitizedPersonalChannel, 0, len(channels))
	for _, channel := range channels {
		result = append(result, sanitizePersonalChannel(channel))
	}
	common.ApiSuccess(c, result)
}

func GetPersonalChannel(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidId)
		return
	}
	channel, err := model.GetPersonalChannelById(id, c.GetInt("id"), false)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorI18n(c, i18n.MsgPersonalChannelNotFound)
			return
		}
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, sanitizePersonalChannel(channel))
}

func CreatePersonalChannel(c *gin.Context) {
	if !personalChannelEnabled(c) {
		return
	}
	req := personalChannelRequest{}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	setting := personalChannelPolicy()
	if req.Type == nil {
		common.ApiErrorI18n(c, i18n.MsgPersonalChannelTypeNotAllowed)
		return
	}
	if !setting.IsChannelTypeAllowed(*req.Type) {
		common.ApiErrorI18n(c, i18n.MsgPersonalChannelTypeNotAllowed)
		return
	}
	if req.Key == nil || strings.TrimSpace(*req.Key) == "" {
		common.ApiErrorI18n(c, i18n.MsgPersonalChannelKeyRequired)
		return
	}

	userId := c.GetInt("id")
	channel := &model.Channel{
		Type:        *req.Type,
		Status:      common.ChannelStatusEnabled,
		OwnerUserId: userId,
		Group:       personalChannelGroup(userId),
	}
	channel.Key = strings.TrimSpace(*req.Key)
	if err := applyPersonalChannelFields(setting, channel, &req, true); err != nil {
		common.ApiError(c, err)
		return
	}
	requestedBaseURL := derefString(req.BaseURL)
	if req.BaseURL == nil {
		// An editable address field starts from the operator's prefill when the
		// client does not send one.
		if prefill := personalChannelFieldDefault(setting, operation_setting.BYOKFieldBaseURL); prefill != nil {
			requestedBaseURL = *prefill
		}
	}
	baseURL, err := resolvePersonalBaseURL(setting, requestedBaseURL, channel.Type)
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgPersonalChannelBaseURLInvalid, map[string]any{"Reason": err.Error()})
		return
	}
	channel.BaseURL = baseURL
	if err := validateChannel(channel, true); err != nil {
		common.ApiError(c, err)
		return
	}

	if err := model.InsertPersonalChannel(channel, setting.MaxChannelsPerUser); err != nil {
		if errors.Is(err, model.ErrPersonalChannelLimitReached) {
			common.ApiErrorI18n(c, i18n.MsgPersonalChannelLimitReached, map[string]any{"Max": setting.MaxChannelsPerUser})
			return
		}
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	recordUserSecurityAudit(c, userId, "personal_channel.create", map[string]any{
		"id":     channel.Id,
		"name":   channel.Name,
		"type":   channel.Type,
		"models": len(channel.GetModels()),
	})
	common.ApiSuccess(c, sanitizePersonalChannel(channel))
}

func UpdatePersonalChannel(c *gin.Context) {
	if !personalChannelEnabled(c) {
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidId)
		return
	}
	userId := c.GetInt("id")
	// The stored row is loaded with its key so an update that omits the key
	// keeps the existing credential; the request never carries it back out.
	channel, err := model.GetPersonalChannelById(id, userId, true)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorI18n(c, i18n.MsgPersonalChannelNotFound)
			return
		}
		common.ApiError(c, err)
		return
	}
	req := personalChannelRequest{}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiError(c, err)
		return
	}
	setting := personalChannelPolicy()
	// The channel type is fixed at creation: it decides the upstream protocol
	// and the built-in address, and it is not one of the operator-editable
	// fields, so an update keeps the stored type no matter what the body says.
	if req.Type != nil && *req.Type != channel.Type {
		common.ApiErrorI18n(c, i18n.MsgPersonalChannelTypeNotAllowed)
		return
	}
	if setting.IsFieldEditable(operation_setting.BYOKFieldKey) && req.Key != nil {
		if key := strings.TrimSpace(*req.Key); key != "" && key != channel.Key {
			channel.Key = key
		}
	}
	// Saving retries an auto-disabled channel unless its status is restricted.
	channel.Status = common.ChannelStatusEnabled
	channel.Other = ""
	if err := applyPersonalChannelFields(setting, channel, &req, false); err != nil {
		common.ApiError(c, err)
		return
	}
	if setting.IsFieldEditable(operation_setting.BYOKFieldBaseURL) {
		baseURL, err := resolvePersonalBaseURL(setting, derefString(req.BaseURL), channel.Type)
		if err != nil {
			common.ApiErrorI18n(c, i18n.MsgPersonalChannelBaseURLInvalid, map[string]any{"Reason": err.Error()})
			return
		}
		channel.BaseURL = baseURL
	}
	channel.OwnerUserId = userId
	channel.Group = personalChannelGroup(userId)
	channel.Tag = nil
	channel.ChannelInfo = model.ChannelInfo{}
	if len(setting.FieldRules) == 0 {
		channel.OtherSettings = ""
	}
	if err := validateChannel(channel, false); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := channel.UpdatePersonalChannel(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorI18n(c, i18n.MsgPersonalChannelNotFound)
			return
		}
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	recordUserSecurityAudit(c, userId, "personal_channel.update", map[string]any{
		"id":   channel.Id,
		"name": channel.Name,
	})
	common.ApiSuccess(c, sanitizePersonalChannel(channel))
}

func DeletePersonalChannel(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidId)
		return
	}
	userId := c.GetInt("id")
	// Deleting stays available while the feature is switched off so a user is
	// never stuck with a channel they can no longer manage.
	channel, err := model.GetPersonalChannelById(id, userId, false)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		common.ApiError(c, err)
		return
	}
	if err := model.DeletePersonalChannel(id, userId); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorI18n(c, i18n.MsgPersonalChannelNotFound)
			return
		}
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	closeActiveChannelWebSockets([]int{id})
	params := map[string]any{"id": id}
	if channel != nil {
		params["name"] = channel.Name
	}
	recordUserSecurityAudit(c, userId, "personal_channel.delete", params)
	common.ApiSuccess(c, nil)
}

// TestPersonalChannel runs the same upstream test the admin channel page uses,
// against the caller's own channel and never another user's.
func TestPersonalChannel(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidId)
		return
	}
	userId := c.GetInt("id")
	channel, err := model.GetPersonalChannelById(id, userId, true)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorI18n(c, i18n.MsgPersonalChannelNotFound)
			return
		}
		common.ApiError(c, err)
		return
	}
	startedAt := time.Now()
	result := testChannel(c.Request.Context(), channel, userId, derefString(channel.TestModel), c.Query("endpoint_type"), c.Query("stream") == "true")
	elapsed := float64(time.Since(startedAt).Milliseconds()) / 1000.0
	model.InitChannelCache()
	recordUserSecurityAudit(c, userId, "personal_channel.test", map[string]any{
		"id":   channel.Id,
		"name": channel.Name,
	})
	if result.localErr != nil {
		resp := gin.H{"success": false, "message": result.localErr.Error(), "time": 0.0}
		if result.newAPIError != nil {
			resp["error_code"] = result.newAPIError.GetErrorCode()
		}
		c.JSON(http.StatusOK, resp)
		return
	}
	if result.newAPIError != nil {
		c.JSON(http.StatusOK, gin.H{
			"success":    false,
			"message":    result.newAPIError.Error(),
			"time":       elapsed,
			"error_code": result.newAPIError.GetErrorCode(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"time":    elapsed,
	})
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// FetchPersonalChannelModels uses either a saved, owner-scoped connection or
// the submitted draft. Never send a stored credential to a draft address.
func FetchPersonalChannelModels(c *gin.Context) {
	if !personalChannelEnabled(c) {
		return
	}
	var draft struct {
		ID      int    `json:"id"`
		Type    int    `json:"type"`
		Key     string `json:"key"`
		BaseURL string `json:"base_url"`
	}
	settings := personalChannelPolicy()
	if common.DecodeJson(c.Request.Body, &draft) != nil || !settings.IsFieldEditable("models") {
		common.ApiErrorI18n(c, i18n.MsgModelGetListFailed)
		return
	}
	if draft.ID != 0 {
		saved, err := model.GetPersonalChannelById(draft.ID, c.GetInt("id"), true)
		if err != nil {
			common.ApiErrorI18n(c, i18n.MsgPersonalChannelNotFound)
			return
		}
		draft.Type = saved.Type
		draft.Key = saved.Key
		draft.BaseURL = derefString(saved.BaseURL)
	}
	draft.Key = strings.TrimSpace(draft.Key)
	if !settings.IsChannelTypeAllowed(draft.Type) || draft.Key == "" {
		common.ApiErrorI18n(c, i18n.MsgModelGetListFailed)
		return
	}
	address := strings.TrimRight(strings.TrimSpace(draft.BaseURL), "/")
	if !settings.AllowCustomBaseURL || !settings.IsFieldEditable("base_url") && settings.FieldRules["base_url"].Mode != "fixed" {
		if draft.ID != 0 && address != "" && address != constant.GetChannelBaseURL(draft.Type) {
			common.ApiErrorI18n(c, i18n.MsgModelGetListFailed)
			return
		}
		address = ""
	} else if rule, exists := settings.FieldRules["base_url"]; exists {
		resolved, err := resolvePersonalField("base_url", draft.BaseURL, rule)
		if err != nil || draft.ID != 0 && strings.TrimRight(resolved, "/") != address {
			common.ApiErrorI18n(c, i18n.MsgModelGetListFailed)
			return
		}
		address = strings.TrimRight(resolved, "/")
	}
	if address == "" {
		address = constant.GetChannelBaseURL(draft.Type)
	}
	client := service.GetSSRFProtectedHTTPClient()
	if client == nil || !system_setting.GetFetchSetting().EnableSSRFProtection {
		common.ApiErrorI18n(c, i18n.MsgModelGetListFailed)
		return
	}
	ids, err := discoverPersonalModels(c.Request.Context(), client, address, draft.Type, draft.Key)
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgModelGetListFailed)
		return
	}
	if rule := settings.FieldRules["models"]; rule.Mode == "choices" {
		ids = slices.DeleteFunc(ids, func(id string) bool { return !slices.Contains(rule.Values, id) })
	}
	common.ApiSuccess(c, ids)
}

func discoverPersonalModels(ctx context.Context, client *http.Client, address string, channelType int, key string) ([]string, error) {
	target, err := url.Parse(address)
	if err != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil || target.RawQuery != "" || target.Fragment != "" {
		return nil, errors.New("expected an HTTPS upstream")
	}
	path := "v1/models"
	headers := GetAuthHeader(key)
	switch channelType {
	case constant.ChannelTypeAnthropic:
		headers = GetClaudeAuthHeader(key)
	case constant.ChannelTypeGemini:
		path = "v1beta/models"
		headers = http.Header{"X-Goog-Api-Key": []string{key}}
	case constant.ChannelTypeAli:
		path = "compatible-mode/v1/models"
	case constant.ChannelTypeVolcEngine:
		path = "api/v3/models"
	}
	endpoint := target.JoinPath(path).String()
	if err := service.ValidateSSRFProtectedFetchURL(endpoint); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header = headers
	bounded := http.Client{Transport: client.Transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := bounded.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("model discovery failed")
	}
	const limit = 4 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(body) > limit {
		return nil, errors.New("invalid model list")
	}
	var ids []string
	if channelType == constant.ChannelTypeGemini {
		var data struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		if err := common.Unmarshal(body, &data); err != nil {
			return nil, err
		}
		for _, item := range data.Models {
			ids = append(ids, strings.TrimPrefix(item.Name, "models/"))
		}
		ids = normalizeModelNames(ids)
	} else {
		ids, err = parseOpenAIModelIDs(body)
		if err != nil {
			return nil, err
		}
	}
	return slices.DeleteFunc(ids, func(id string) bool { return len(id) > 255 || strings.Contains(id, ",") || strings.Contains(id, key) }), nil
}
