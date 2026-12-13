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
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// Explicit allowlist. Owner, group, secrets and references to other channels
// never travel through the generic field editor.
var personalFieldKinds = map[string]string{
	"status":                              "bool",
	"other":                               "text",
	"is_enterprise_account":               "bool",
	"upstream_model_update_check_enabled": "bool",
	"upstream_model_update_auto_sync_enabled":    "bool",
	"upstream_model_update_ignored_models":       "text",
	"name":                                       "text",
	"base_url":                                   "text",
	"models":                                     "text",
	"test_model":                                 "text",
	"model_mapping":                              "json",
	"priority":                                   "priority",
	"weight":                                     "weight",
	"param_override":                             "json",
	"header_override":                            "json",
	"system_prompt":                              "text",
	"force_format":                               "bool",
	"thinking_to_content":                        "bool",
	"auto_ban":                                   "bool",
	"responses_websocket_enabled":                "bool",
	"pass_through_body_enabled":                  "bool",
	"openai_organization":                        "text",
	"remark":                                     "text",
	"status_code_mapping":                        "json",
	"system_prompt_override":                     "bool",
	"http_protocol":                              "protocol",
	"http2_connection_shards":                    "shards",
	"azure_responses_version":                    "text",
	"vertex_key_type":                            "vertex",
	"aws_key_type":                               "aws",
	"allow_service_tier":                         "bool",
	"disable_store":                              "bool",
	"allow_safety_identifier":                    "bool",
	"allow_include_obfuscation":                  "bool",
	"allow_inference_geo":                        "bool",
	"allow_speed":                                "bool",
	"claude_beta_query":                          "bool",
	"ollama_openai_chat":                         "bool",
	"disable_task_polling_sleep":                 "bool",
	"empty_response_retry_override_enabled":      "bool",
	"empty_response_retry_enabled":               "bool",
	"empty_response_retry_in_place":              "bool",
	"runtime_automatic_disable_override_enabled": "bool",
	"automatic_retry_override_enabled":           "bool",
	"runtime_automatic_disable_status_codes":     "text",
	"runtime_automatic_disable_keywords":         "text",
	"automatic_retry_status_codes":               "text",
	"automatic_retry_keywords":                   "text",
}

func validatePersonalChannelRules(rules map[string]operation_setting.BYOKFieldRule) error {
	for name, rule := range rules {
		if personalFieldKinds[name] == "" {
			return fmt.Errorf("unsupported personal channel field %q", name)
		}
		switch rule.Mode {
		case "free":
			if len(rule.Values) != 0 {
				return fmt.Errorf("%s: free input does not accept restrictions", name)
			}
		case "choices":
			if len(rule.Values) == 0 {
				return fmt.Errorf("%s: missing choices", name)
			}
		case "fixed":
			if len(rule.Values) != 1 {
				return fmt.Errorf("%s: expected one fixed value", name)
			}
		default:
			return fmt.Errorf("%s: invalid field mode", name)
		}
		for _, value := range rule.Values {
			if strings.TrimSpace(value) != value || value == "" && (rule.Mode == "choices" || name == "models" || name == "name") {
				return fmt.Errorf("%s: invalid value", name)
			}
			if name == "models" && rule.Mode == "choices" && strings.Contains(value, ",") {
				return fmt.Errorf("provide one model per choice")
			}
			if err := validatePersonalFieldValue(name, value); err != nil {
				return err
			}
		}
	}
	return nil
}

func validatePersonalFieldValue(name, value string) error {
	valid := false
	switch personalFieldKinds[name] {
	case "bool":
		valid = value == "true" || value == "false"
	case "priority", "weight", "shards":
		n, err := strconv.Atoi(value)
		low, high := 0, personalChannelWeightBound
		if name == "priority" {
			low, high = -personalChannelPriorityBound, personalChannelPriorityBound
		}
		if name == "http2_connection_shards" {
			low, high = 1, dto.MaxHTTP2ConnectionShards
		}
		valid = err == nil && n >= low && n <= high && strconv.Itoa(n) == value
	case "protocol":
		valid = value == "auto" || value == "http1"
	case "vertex":
		valid = value == "json" || value == "api_key"
	case "aws":
		valid = value == "ak_sk" || value == "api_key"
	case "json":
		var object map[string]any
		valid = value == "" || (common.UnmarshalJsonStr(value, &object) == nil && object != nil)
		if name == "status_code_mapping" && len(value) > 1024 {
			valid = false
		}
	case "text":
		valid = true
		switch name {
		case "name":
			valid = len(value) <= personalChannelNameMaxLen
		case "remark", "openai_organization":
			valid = len(value) <= 255
		case "base_url":
			_, err := validatePersonalBaseURL(value)
			return err
		case "automatic_retry_status_codes", "runtime_automatic_disable_status_codes":
			if value != "" {
				_, err := operation_setting.ParseHTTPStatusCodeRanges(value)
				return err
			}
		}
	}
	if !valid {
		return fmt.Errorf("invalid value for %s", name)
	}
	return nil
}

// resolvePersonalField applies policy before normal channel validation. A
// missing choice cannot fall back to a stale stored or client-side default.
func resolvePersonalField(name, value string, rule operation_setting.BYOKFieldRule) (string, error) {
	value = strings.TrimSpace(value)
	switch rule.Mode {
	case "fixed":
		if len(rule.Values) != 1 {
			return "", fmt.Errorf("missing fixed value for %s", name)
		}
		value = rule.Values[0]
	case "choices":
		selected := []string{value}
		if name == "models" {
			selected = splitModels(value)
		}
		if len(selected) == 0 {
			return "", fmt.Errorf("missing selection for %s", name)
		}
		for _, item := range selected {
			if !slices.Contains(rule.Values, item) {
				return "", fmt.Errorf("%s: select an allowed value", name)
			}
		}
	case "free":
	default:
		return "", fmt.Errorf("invalid mode for %s", name)
	}
	return value, validatePersonalFieldValue(name, value)
}

// Rules are applied on a request-local copy. Legacy configurations keep their
// original editable fields until the operator explicitly changes a mode.
func personalChannelPolicy() *operation_setting.BYOKSetting {
	settings := *operation_setting.GetBYOKSetting()
	fields := slices.Clone(settings.EditableFields)
	for name, rule := range settings.FieldRules {
		fields = slices.DeleteFunc(fields, func(f string) bool { return f == name })
		if rule.Mode != "fixed" {
			fields = append(fields, name)
		}
	}
	if !settings.AllowCustomBaseURL {
		settings.FieldRules = maps.Clone(settings.FieldRules)
		delete(settings.FieldRules, "base_url")
		fields = slices.DeleteFunc(fields, func(name string) bool { return name == "base_url" })
	}
	slices.Sort(fields)
	settings.EditableFields = fields
	return &settings
}

func applyPersonalFieldRules(settings *operation_setting.BYOKSetting, req *personalChannelRequest) error {
	textFields := map[string]**string{
		"name": &req.Name, "base_url": &req.BaseURL, "models": &req.Models,
		"test_model": &req.TestModel, "model_mapping": &req.ModelMapping,
		"param_override": &req.ParamOverride, "header_override": &req.HeaderOverride,
		"system_prompt": &req.SystemPrompt,
	}
	for name, rule := range settings.FieldRules {
		if rule.Mode == "free" {
			continue
		}
		var raw string
		switch name {
		case "priority":
			if req.Priority != nil {
				raw = strconv.FormatInt(*req.Priority, 10)
			}
		case "weight":
			if req.Weight != nil {
				raw = strconv.FormatUint(uint64(*req.Weight), 10)
			}
		case "force_format":
			if req.ForceFormat != nil {
				raw = strconv.FormatBool(*req.ForceFormat)
			}
		case "thinking_to_content":
			if req.ThinkingToContent != nil {
				raw = strconv.FormatBool(*req.ThinkingToContent)
			}
		default:
			field, ok := textFields[name]
			if !ok {
				continue
			}
			raw = derefString(*field)
		}
		value, err := resolvePersonalField(name, raw, rule)
		if err != nil {
			return err
		}
		// Fixed values are now server-supplied. Route them through the same
		// normalization and validation as editable request fields.
		if rule.Mode == "fixed" {
			settings.EditableFields = append(settings.EditableFields, name)
		}
		switch name {
		case "priority":
			n, _ := strconv.ParseInt(value, 10, 64)
			req.Priority = &n
		case "weight":
			n, _ := strconv.ParseUint(value, 10, 32)
			req.Weight = common.GetPointer(uint(n))
		case "force_format":
			req.ForceFormat = common.GetPointer(value == "true")
		case "thinking_to_content":
			req.ThinkingToContent = common.GetPointer(value == "true")
		default:
			*textFields[name] = &value
		}
	}
	return nil
}

func personalChannelOptions(channel *model.Channel) map[string]string {
	rules := operation_setting.GetBYOKSetting().FieldRules
	if len(rules) == 0 {
		return nil
	}
	var transport dto.ChannelSettings
	var options dto.ChannelOtherSettings
	if channel.Setting != nil {
		_ = common.UnmarshalJsonStr(*channel.Setting, &transport)
	}
	if channel.OtherSettings != "" {
		_ = common.UnmarshalJsonStr(channel.OtherSettings, &options)
	}
	info := channel.GetOtherInfo()
	ignored, _ := info["upstream_model_update_ignored_models"].(string)
	values := map[string]string{
		"status":                              strconv.FormatBool(channel.Status == common.ChannelStatusEnabled),
		"other":                               channel.Other,
		"is_enterprise_account":               strconv.FormatBool(options.OpenRouterEnterprise != nil && *options.OpenRouterEnterprise),
		"upstream_model_update_check_enabled": strconv.FormatBool(info["upstream_model_update_check_enabled"] == "true"),
		"upstream_model_update_auto_sync_enabled":    strconv.FormatBool(info["upstream_model_update_auto_sync_enabled"] == "true"),
		"upstream_model_update_ignored_models":       ignored,
		"openai_organization":                        derefString(channel.OpenAIOrganization),
		"remark":                                     derefString(channel.Remark),
		"auto_ban":                                   strconv.FormatBool(channel.GetAutoBan()),
		"status_code_mapping":                        channel.GetStatusCodeMapping(),
		"responses_websocket_enabled":                fmt.Sprint(transport.ResponsesWebSocketEnabled),
		"pass_through_body_enabled":                  fmt.Sprint(transport.PassThroughBodyEnabled),
		"system_prompt_override":                     fmt.Sprint(transport.SystemPromptOverride),
		"http_protocol":                              fmt.Sprint(transport.HTTPProtocol),
		"http2_connection_shards":                    fmt.Sprint(transport.HTTP2ConnectionShards),
		"azure_responses_version":                    fmt.Sprint(options.AzureResponsesVersion),
		"vertex_key_type":                            fmt.Sprint(options.VertexKeyType),
		"aws_key_type":                               fmt.Sprint(options.AwsKeyType),
		"allow_service_tier":                         fmt.Sprint(options.AllowServiceTier),
		"disable_store":                              fmt.Sprint(options.DisableStore),
		"allow_safety_identifier":                    fmt.Sprint(options.AllowSafetyIdentifier),
		"allow_include_obfuscation":                  fmt.Sprint(options.AllowIncludeObfuscation),
		"allow_inference_geo":                        fmt.Sprint(options.AllowInferenceGeo),
		"allow_speed":                                fmt.Sprint(options.AllowSpeed),
		"claude_beta_query":                          fmt.Sprint(options.ClaudeBetaQuery),
		"ollama_openai_chat":                         fmt.Sprint(options.OllamaOpenAIChat),
		"disable_task_polling_sleep":                 fmt.Sprint(options.DisableTaskPollingSleep),
		"empty_response_retry_override_enabled":      fmt.Sprint(options.EmptyResponseRetryOverrideEnabled),
		"empty_response_retry_enabled":               fmt.Sprint(options.EmptyResponseRetryEnabled),
		"empty_response_retry_in_place":              fmt.Sprint(options.EmptyResponseRetryInPlace),
		"runtime_automatic_disable_override_enabled": fmt.Sprint(options.RuntimeAutomaticDisableOverrideEnabled),
		"automatic_retry_override_enabled":           fmt.Sprint(options.AutomaticRetryOverrideEnabled),
		"runtime_automatic_disable_status_codes":     fmt.Sprint(options.RuntimeAutomaticDisableStatusCodes),
		"runtime_automatic_disable_keywords":         fmt.Sprint(options.RuntimeAutomaticDisableKeywords),
		"automatic_retry_status_codes":               fmt.Sprint(options.AutomaticRetryStatusCodes),
		"automatic_retry_keywords":                   fmt.Sprint(options.AutomaticRetryKeywords),
	}
	for name := range values {
		if _, ok := rules[name]; !ok {
			delete(values, name)
		}
	}
	return values
}

func applyPersonalOptions(channel *model.Channel, input map[string]string, rules map[string]operation_setting.BYOKFieldRule) error {
	var transport dto.ChannelSettings
	if channel.Setting != nil {
		if err := common.UnmarshalJsonStr(*channel.Setting, &transport); err != nil {
			return err
		}
	}
	var options dto.ChannelOtherSettings
	info := channel.GetOtherInfo()
	if info == nil {
		info = map[string]any{}
	}
	for name, rule := range rules {
		switch name {
		case "name", "base_url", "models", "test_model", "model_mapping", "priority", "weight", "param_override", "header_override", "force_format", "thinking_to_content", "system_prompt":
			continue
		}
		value, err := resolvePersonalField(name, input[name], rule)
		if err != nil {
			return err
		}
		switch name {
		case "status":
			if value == "false" {
				channel.Status = common.ChannelStatusManuallyDisabled
			}
		case "other":
			channel.Other = value
		case "is_enterprise_account":
			options.OpenRouterEnterprise = common.GetPointer(value == "true")
		case "upstream_model_update_check_enabled", "upstream_model_update_auto_sync_enabled", "upstream_model_update_ignored_models":
			// Personal discovery runs only in the owner's editor. Never opt a
			// BYOK channel into the administrator's background model scanner.
			info[name] = value
		case "auto_ban":
			autoBan := 0
			if value == "true" {
				autoBan = 1
			}
			channel.AutoBan = &autoBan
		case "status_code_mapping":
			channel.StatusCodeMapping = normalizeOptionalJSON(&value)
		case "remark":
			channel.Remark = &value
		case "openai_organization":
			channel.OpenAIOrganization = &value
		case "responses_websocket_enabled":
			transport.ResponsesWebSocketEnabled = value == "true"
		case "pass_through_body_enabled":
			transport.PassThroughBodyEnabled = value == "true"
		case "system_prompt_override":
			transport.SystemPromptOverride = value == "true"
		case "http_protocol":
			transport.HTTPProtocol = value
		case "http2_connection_shards":
			n, _ := strconv.Atoi(value)
			transport.HTTP2ConnectionShards = n
		case "azure_responses_version":
			options.AzureResponsesVersion = value
		case "vertex_key_type":
			options.VertexKeyType = dto.VertexKeyType(value)
		case "aws_key_type":
			options.AwsKeyType = dto.AwsKeyType(value)
		case "allow_service_tier":
			options.AllowServiceTier = value == "true"
		case "disable_store":
			options.DisableStore = value == "true"
		case "allow_safety_identifier":
			options.AllowSafetyIdentifier = value == "true"
		case "allow_include_obfuscation":
			options.AllowIncludeObfuscation = value == "true"
		case "allow_inference_geo":
			options.AllowInferenceGeo = value == "true"
		case "allow_speed":
			options.AllowSpeed = value == "true"
		case "claude_beta_query":
			options.ClaudeBetaQuery = value == "true"
		case "ollama_openai_chat":
			options.OllamaOpenAIChat = value == "true"
		case "disable_task_polling_sleep":
			options.DisableTaskPollingSleep = value == "true"
		case "empty_response_retry_override_enabled":
			options.EmptyResponseRetryOverrideEnabled = value == "true"
		case "empty_response_retry_enabled":
			options.EmptyResponseRetryEnabled = value == "true"
		case "empty_response_retry_in_place":
			options.EmptyResponseRetryInPlace = value == "true"
		case "runtime_automatic_disable_override_enabled":
			options.RuntimeAutomaticDisableOverrideEnabled = value == "true"
		case "automatic_retry_override_enabled":
			options.AutomaticRetryOverrideEnabled = value == "true"
		case "runtime_automatic_disable_status_codes":
			options.RuntimeAutomaticDisableStatusCodes = value
		case "runtime_automatic_disable_keywords":
			options.RuntimeAutomaticDisableKeywords = value
		case "automatic_retry_status_codes":
			options.AutomaticRetryStatusCodes = value
		case "automatic_retry_keywords":
			options.AutomaticRetryKeywords = value
		default:
			return fmt.Errorf("unsupported personal option %q", name)
		}
	}
	if err := transport.ValidateHTTPTransport(); err != nil {
		return err
	}
	if len(info) > 0 {
		channel.SetOtherInfo(info)
	}
	channel.SetSetting(transport)
	channel.SetOtherSettings(options)
	return nil
}
