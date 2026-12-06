package model

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
)

// RequestPolicySnapshot is the validated read model behind the request policy
// settings API. It is rebuilt from the option map on every option write, so
// the runtime globals updated by the same write never disagree with it.
type RequestPolicySnapshot struct {
	Affinity        operation_setting.ChannelAffinitySetting
	ModelOperator   operation_setting.ModelOperatorSetting
	Multimodal      operation_setting.MultimodalRoutingSetting
	Routing         operation_setting.RoutingSetting
	RetryTimes      int
	RetryCodes      []operation_setting.StatusCodeRange
	DisableCodes    []operation_setting.StatusCodeRange
	DisableKeywords []string
	CheckText       bool
	TextKeywords    []string
	AutoDisable     bool
	Options         map[string]string
}

var requestPolicySnapshot atomic.Pointer[RequestPolicySnapshot]
var requestPolicyOptionMutex sync.Mutex
var requestPolicyDefaults = requestPolicyDefaultOptions()

func requestPolicyDefaultOptions() map[string]string {
	defaults := make(map[string]string)
	for prefix, value := range map[string]any{
		"channel_affinity_setting.":   operation_setting.GetChannelAffinitySetting(),
		"model_operator_setting.":     operation_setting.GetModelOperatorSetting(),
		"multimodal_routing_setting.": operation_setting.GetMultimodalRoutingSetting(),
		"routing_setting.":            operation_setting.GetRoutingSetting(),
		"monitor_setting.":            operation_setting.GetMonitorSetting(),
	} {
		fields, err := config.ConfigToMap(value)
		if err != nil {
			panic(err)
		}
		for field, value := range fields {
			defaults[prefix+field] = value
		}
	}
	defaults["RetryTimes"] = strconv.Itoa(operation_setting.DefaultRoutingSetting.RetryTimes)
	defaults["AutomaticRetryStatusCodes"] = operation_setting.AutomaticRetryStatusCodesToString()
	defaults["AutomaticDisableStatusCodes"] = operation_setting.AutomaticDisableStatusCodesToString()
	defaults["AutomaticDisableKeywords"] = operation_setting.AutomaticDisableKeywordsToString()
	defaults["AutomaticDisableChannelEnabled"] = strconv.FormatBool(common.AutomaticDisableChannelEnabled)
	defaults["CheckSensitiveEnabled"] = strconv.FormatBool(setting.CheckSensitiveEnabled)
	defaults["CheckSensitiveOnPromptEnabled"] = strconv.FormatBool(setting.CheckSensitiveOnPromptEnabled)
	defaults["SensitiveWords"] = setting.SensitiveWordsToString()
	defaults["AutomaticEnableChannelEnabled"] = strconv.FormatBool(common.AutomaticEnableChannelEnabled)
	defaults["ChannelDisableThreshold"] = strconv.FormatFloat(common.ChannelDisableThreshold, 'f', -1, 64)
	return defaults
}

func IsRequestPolicyOption(key string) bool {
	if strings.HasPrefix(key, "channel_affinity_setting.") {
		return true
	}
	if strings.HasPrefix(key, "model_operator_setting.") {
		return true
	}
	if strings.HasPrefix(key, "multimodal_routing_setting.") {
		return true
	}
	if strings.HasPrefix(key, "routing_setting.") {
		return true
	}
	switch key {
	case "CheckSensitiveEnabled", "CheckSensitiveOnPromptEnabled", "SensitiveWords", "AutomaticEnableChannelEnabled", "ChannelDisableThreshold", "monitor_setting.auto_test_channel_enabled", "monitor_setting.auto_test_channel_minutes", "monitor_setting.channel_test_concurrency", "monitor_setting.channel_test_mode", "RetryTimes", "AutomaticRetryStatusCodes", "AutomaticDisableChannelEnabled", "AutomaticDisableStatusCodes", "AutomaticDisableKeywords":
		return true
	}
	return false
}

func CurrentRequestPolicy() *RequestPolicySnapshot {
	if snapshot := requestPolicySnapshot.Load(); snapshot != nil {
		return snapshot
	}
	// Startup and test fixtures may not have loaded options yet.
	snapshot, err := BuildRequestPolicy(nil)
	if err != nil {
		return &RequestPolicySnapshot{Options: map[string]string{}}
	}
	return snapshot
}

func BuildRequestPolicy(options map[string]string) (*RequestPolicySnapshot, error) {
	defaults := requestPolicyDefaults

	raw := make(map[string]string)
	for key, value := range defaults {
		if IsRequestPolicyOption(key) {
			raw[key] = value
		}
	}
	maps.Copy(raw, options)
	snapshot := &RequestPolicySnapshot{Options: raw}
	affinityFields := map[string]string{}
	operatorFields := map[string]string{}
	multimodalFields := map[string]string{}
	routingFields := map[string]string{}
	for key, value := range raw {
		if field, ok := strings.CutPrefix(key, "channel_affinity_setting."); ok {
			switch field {
			case "enabled", "session_mode", "switch_on_success", "keep_on_channel_disabled", "max_entries", "default_ttl_seconds", "rules":
			default:
				return nil, fmt.Errorf("unknown affinity option: %s", key)
			}
			affinityFields[field] = value
		}
		if field, ok := strings.CutPrefix(key, "model_operator_setting."); ok {
			switch field {
			case "enabled", "model_channel_map":
			default:
				return nil, fmt.Errorf("unknown model operator option: %s", key)
			}
			operatorFields[field] = value
		}
		if field, ok := strings.CutPrefix(key, "multimodal_routing_setting."); ok {
			switch field {
			case "enabled", "model_channel_map":
			default:
				return nil, fmt.Errorf("unknown multimodal routing option: %s", key)
			}
			multimodalFields[field] = value
		}
		if field, ok := strings.CutPrefix(key, "routing_setting."); ok {
			if !operation_setting.IsRoutingSettingField(field) {
				return nil, fmt.Errorf("unknown routing option: %s", key)
			}
			routingFields[field] = value
		}
	}
	// Decode through JSON so malformed scalar/array values cannot be silently ignored.
	affinityJSON := map[string]json.RawMessage{}
	for key, value := range affinityFields {
		if key == "session_mode" {
			encoded, _ := common.Marshal(value)
			affinityJSON[key] = encoded
		} else {
			affinityJSON[key] = json.RawMessage(value)
		}
	}
	encoded, err := common.Marshal(affinityJSON)
	if err != nil {
		return nil, err
	}
	if err := common.Unmarshal(encoded, &snapshot.Affinity); err != nil {
		return nil, err
	}
	if len(operatorFields) > 0 {
		operatorJSON := map[string]json.RawMessage{}
		for key, value := range operatorFields {
			if key == "enabled" {
				encoded, _ := common.Marshal(value == "true")
				operatorJSON[key] = encoded
			} else {
				operatorJSON[key] = json.RawMessage(value)
			}
		}
		encoded, err := common.Marshal(operatorJSON)
		if err != nil {
			return nil, err
		}
		if err := common.Unmarshal(encoded, &snapshot.ModelOperator); err != nil {
			return nil, fmt.Errorf("invalid model operator setting: %w", err)
		}
		if err := operation_setting.ValidateModelOperatorMap(operatorFields["model_channel_map"]); err != nil {
			return nil, err
		}
	}
	if len(multimodalFields) > 0 {
		multimodalJSON := map[string]json.RawMessage{}
		for key, value := range multimodalFields {
			if key == "enabled" {
				encoded, _ := common.Marshal(value == "true")
				multimodalJSON[key] = encoded
			} else {
				multimodalJSON[key] = json.RawMessage(value)
			}
		}
		encoded, err := common.Marshal(multimodalJSON)
		if err != nil {
			return nil, err
		}
		if err := common.Unmarshal(encoded, &snapshot.Multimodal); err != nil {
			return nil, fmt.Errorf("invalid multimodal routing setting: %w", err)
		}
		if err := operation_setting.ValidateMultimodalRoutingMap(multimodalFields["model_channel_map"]); err != nil {
			return nil, err
		}
	}
	snapshot.Routing = operation_setting.DefaultRoutingSetting
	if err := operation_setting.ApplyRoutingSettingFields(&snapshot.Routing, routingFields); err != nil {
		return nil, err
	}
	// RetryTimes is the legacy flat key for routing_setting.retry_times. It is
	// still accepted so existing clients and stored options keep working; when
	// both are written explicitly the flat key wins, matching the admin UI it
	// came from. Only an explicit value counts: the flat default (and the legacy
	// default published into the live option map) must not outvote a configured
	// routing_setting.retry_times.
	if rawRetry, ok := options["RetryTimes"]; ok && rawRetry != defaults["RetryTimes"] {
		retryTimes, err := strconv.Atoi(rawRetry)
		if err != nil || retryTimes < 0 || retryTimes == math.MaxInt {
			return nil, fmt.Errorf("retry times must be a non-negative integer with room for the initial attempt")
		}
		snapshot.Routing.RetryTimes = retryTimes
	}
	snapshot.RetryTimes = snapshot.Routing.RetryTimes
	// RetryTimes is a legacy alias in the read model as well. Report the
	// effective routing value under both names so no reader sees a stale default
	// next to the key its value mirrors.
	snapshot.Options["RetryTimes"] = strconv.Itoa(snapshot.RetryTimes)
	snapshot.Options["routing_setting.retry_times"] = strconv.Itoa(snapshot.RetryTimes)
	snapshot.AutoDisable, err = strconv.ParseBool(raw["AutomaticDisableChannelEnabled"])
	if err != nil {
		return nil, err
	}
	snapshot.RetryCodes, err = operation_setting.ParseHTTPStatusCodeRanges(raw["AutomaticRetryStatusCodes"])
	if err != nil {
		return nil, err
	}
	snapshot.DisableCodes, err = operation_setting.ParseHTTPStatusCodeRanges(raw["AutomaticDisableStatusCodes"])
	if err != nil {
		return nil, err
	}
	snapshot.DisableKeywords = strings.Split(raw["AutomaticDisableKeywords"], "\n")
	for _, key := range []string{"CheckSensitiveEnabled", "CheckSensitiveOnPromptEnabled", "AutomaticEnableChannelEnabled", "monitor_setting.auto_test_channel_enabled"} {
		if _, err := strconv.ParseBool(raw[key]); err != nil {
			return nil, fmt.Errorf("invalid boolean: %s", key)
		}
	}
	snapshot.CheckText = raw["CheckSensitiveEnabled"] == "true" && raw["CheckSensitiveOnPromptEnabled"] == "true"
	for word := range strings.SplitSeq(raw["SensitiveWords"], "\n") {
		if word = strings.TrimSpace(word); word != "" {
			snapshot.TextKeywords = append(snapshot.TextKeywords, word)
		}
	}
	if err := operation_setting.ValidateChannelTestConcurrency(raw["monitor_setting.channel_test_concurrency"]); err != nil {
		return nil, err
	}
	for _, key := range []string{"ChannelDisableThreshold", "monitor_setting.auto_test_channel_minutes"} {
		if raw[key] == "" && key == "ChannelDisableThreshold" {
			continue
		}
		value, err := strconv.ParseFloat(raw[key], 64)
		if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, fmt.Errorf("invalid numeric value: %s", key)
		}
	}
	switch raw["monitor_setting.channel_test_mode"] {
	case "scheduled_all", "auto_ban_only", "passive_recovery":
	default:
		return nil, fmt.Errorf("invalid channel test mode")
	}

	if snapshot.Affinity.MaxEntries < 0 || snapshot.Affinity.DefaultTTLSeconds < 0 {
		return nil, fmt.Errorf("invalid affinity cache limits")
	}
	switch snapshot.Affinity.SessionMode {
	case "", "off", "prefer", "strict":
	default:
		return nil, fmt.Errorf("invalid global session mode")
	}
	for _, rule := range snapshot.Affinity.Rules {
		switch rule.SessionMode {
		case "", "inherit", "off", "prefer", "strict":
		default:
			return nil, fmt.Errorf("invalid session mode for rule %q", rule.Name)
		}
		patterns := append(append([]string{}, rule.ModelRegex...), rule.PathRegex...)
		if rule.ValueRegex != "" {
			patterns = append(patterns, rule.ValueRegex)
		}
		for _, pattern := range patterns {
			if _, err := regexp.Compile(pattern); err != nil {
				return nil, fmt.Errorf("rule %q: %w", rule.Name, err)
			}
		}
		if rule.TTLSeconds < 0 {
			return nil, fmt.Errorf("negative affinity TTL")
		}
	}
	return snapshot, nil
}

// storeRequestPolicySnapshot publishes a validated snapshot and mirrors its
// routing setting into the registered config object, so ExportAllConfigs and
// the flat legacy keys always agree with what the relay reads.
func StoreRequestPolicySnapshot(snapshot *RequestPolicySnapshot) {
	storeRequestPolicySnapshot(snapshot)
}

func storeRequestPolicySnapshot(snapshot *RequestPolicySnapshot) {
	requestPolicySnapshot.Store(snapshot)
	operation_setting.SetRoutingSetting(snapshot.Routing)
}

func refreshRequestPolicySnapshot() error {
	common.OptionMapRWMutex.RLock()
	options := make(map[string]string)
	for key, value := range common.OptionMap {
		if IsRequestPolicyOption(key) {
			options[key] = value
		}
	}
	common.OptionMapRWMutex.RUnlock()
	snapshot, err := BuildRequestPolicy(options)
	if err == nil {
		storeRequestPolicySnapshot(snapshot)
	}
	return err
}

// UpdateRequestPolicyOptions validates the entire resulting policy before any
// write. Unknown JSON rule fields stay in the original option string.
//
// The flat legacy routing keys mirror the routing setting and older admin pages
// still write them, so they are persisted alongside it. That keeps the stored
// flat values from disagreeing with the routing value the relay reads after the
// alias rows are deleted and defaults are rebuilt on reload.
func UpdateRequestPolicyOptions(values map[string]string) error {
	requestPolicyOptionMutex.Lock()
	defer requestPolicyOptionMutex.Unlock()
	options := maps.Clone(CurrentRequestPolicy().Options)
	// A write to either retry key must not be silently overridden by a stale
	// default of the other; the alias row is replaced by the mirrored write below.
	_, writesRetry := values["RetryTimes"]
	_, writesRoutingRetry := values["routing_setting.retry_times"]
	for key, value := range values {
		if !IsRequestPolicyOption(key) {
			return fmt.Errorf("not a request policy option: %s", key)
		}
		options[key] = value
		if key == "routing_setting.retry_times" && !writesRetry {
			delete(options, "RetryTimes")
		}
		if key == "RetryTimes" && !writesRoutingRetry {
			delete(options, "routing_setting.retry_times")
		}
	}
	snapshot, err := BuildRequestPolicy(options)
	if err != nil {
		return err
	}
	// Persist the routing setting under both its own keys and the flat legacy
	// aliases, so a write through either name survives a reload and the two can
	// never disagree on disk or in the live option map.
	// Persist the updated policy keys first, then the routing setting under both
	// its own keys and the flat legacy aliases. A write through a legacy alias
	// must not leave its own row stale, or a reload would revive the old value.
	writtenValues := maps.Clone(values)
	for legacyKey, field := range operation_setting.LegacyRoutingOptionKeys {
		value := routingFieldString(snapshot.Routing, field)
		writtenValues[legacyKey] = value
		writtenValues["routing_setting."+field] = value
	}
	if err := DB.Transaction(func(tx *gorm.DB) error {
		for key, value := range writtenValues {
			option := Option{Key: key}
			if err := tx.FirstOrCreate(&option, Option{Key: key}).Error; err != nil {
				return err
			}
			if err := tx.Model(&option).Update("value", value).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for key, value := range writtenValues {
		if err := updateOptionMap(key, value); err != nil {
			return err
		}
	}
	storeRequestPolicySnapshot(snapshot)
	return nil
}
