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
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/setting/config"
)

// RoutingSetting is the single configuration source for channel selection:
// the retry budget, the per-(channel, model) cooldown, the per-user channel
// breaker and the latency demotion all read it. It replaces the loose
// common.* globals that used to carry the same knobs, so every deployment sees
// one consistent set of values.
type RoutingSetting struct {
	// LastResortMode decides what happens when the health filters would leave
	// no candidate at all: "serve" degrades to the most recovered excluded
	// channel instead of returning a 503, "fail_fast" keeps the 503.
	LastResortMode string `json:"last_resort_mode"`

	CooldownEnabled          bool `json:"cooldown_enabled"`
	CooldownFailureThreshold int  `json:"cooldown_failure_threshold"`
	CooldownBaseSeconds      int  `json:"cooldown_base_seconds"`
	CooldownMaxSeconds       int  `json:"cooldown_max_seconds"`
	SlowFirstByteSeconds     int  `json:"slow_first_byte_seconds"`
	ModelMissingCooldown     int  `json:"model_missing_cooldown_seconds"`

	LatencyWeightingEnabled bool `json:"latency_weighting_enabled"`

	BreakerEnabled          bool `json:"breaker_enabled"`
	BreakerFailureThreshold int  `json:"breaker_failure_threshold"`
	BreakerWindowSeconds    int  `json:"breaker_window_seconds"`

	RetryTimes int `json:"retry_times"`
}

// DefaultRoutingSetting mirrors the historical defaults of the replaced
// common.* globals, so an upgraded instance keeps its behavior until an
// operator changes a value.
var DefaultRoutingSetting = RoutingSetting{
	LastResortMode:           "serve",
	CooldownEnabled:          true,
	CooldownFailureThreshold: 5,
	CooldownBaseSeconds:      30,
	CooldownMaxSeconds:       1800,
	SlowFirstByteSeconds:     90,
	ModelMissingCooldown:     3600,
	LatencyWeightingEnabled:  true,
	BreakerEnabled:           true,
	BreakerFailureThreshold:  5,
	BreakerWindowSeconds:     300,
	RetryTimes:               3,
}

var routingSetting = DefaultRoutingSetting

func init() {
	config.GlobalConfig.Register("routing_setting", &routingSetting)
}

func GetRoutingSetting() *RoutingSetting {
	return &routingSetting
}

// SetRoutingSetting replaces the live routing setting; the request-policy
// snapshot builder calls it so the option map, the registered config object
// and the relay all read one value.
func SetRoutingSetting(setting RoutingSetting) {
	routingSetting = setting
}

// LastResortModes lists the accepted last-resort behaviors.
var LastResortModes = []string{"serve", "fail_fast"}

// ValidateRoutingSettings rejects values that would make the selector behave
// unpredictably (negative budgets, a zero-length window, an unknown mode).
func ValidateRoutingSettings(s *RoutingSetting) error {
	if s == nil {
		return fmt.Errorf("routing setting is missing")
	}
	known := false
	for _, mode := range LastResortModes {
		if s.LastResortMode == mode {
			known = true
			break
		}
	}
	if !known {
		return fmt.Errorf("last resort mode must be one of %s", strings.Join(LastResortModes, ", "))
	}
	for name, value := range map[string]int{
		"cooldown_failure_threshold":     s.CooldownFailureThreshold,
		"cooldown_base_seconds":          s.CooldownBaseSeconds,
		"cooldown_max_seconds":           s.CooldownMaxSeconds,
		"slow_first_byte_seconds":        s.SlowFirstByteSeconds,
		"model_missing_cooldown_seconds": s.ModelMissingCooldown,
		"breaker_failure_threshold":      s.BreakerFailureThreshold,
		"breaker_window_seconds":         s.BreakerWindowSeconds,
	} {
		if value < 0 {
			return fmt.Errorf("%s must not be negative", name)
		}
	}
	if s.CooldownFailureThreshold < 1 {
		return fmt.Errorf("cooldown_failure_threshold must be at least 1")
	}
	if s.CooldownMaxSeconds > 0 && s.CooldownBaseSeconds > s.CooldownMaxSeconds {
		return fmt.Errorf("cooldown_base_seconds must not exceed cooldown_max_seconds")
	}
	if s.BreakerFailureThreshold < 1 {
		return fmt.Errorf("breaker_failure_threshold must be at least 1")
	}
	if s.BreakerWindowSeconds < 1 {
		return fmt.Errorf("breaker_window_seconds must be at least 1")
	}
	if s.RetryTimes < 0 {
		return fmt.Errorf("retry_times must not be negative")
	}
	return nil
}

// RoutingSettingFields lists every routable field name accepted from the
// option map, in the order the admin UI presents them.
var RoutingSettingFields = []string{
	"last_resort_mode",
	"cooldown_enabled",
	"cooldown_failure_threshold",
	"cooldown_base_seconds",
	"cooldown_max_seconds",
	"slow_first_byte_seconds",
	"model_missing_cooldown_seconds",
	"latency_weighting_enabled",
	"breaker_enabled",
	"breaker_failure_threshold",
	"breaker_window_seconds",
	"retry_times",
}

// IsRoutingSettingField reports whether field is a known routing sub-key.
func IsRoutingSettingField(field string) bool {
	for _, known := range RoutingSettingFields {
		if known == field {
			return true
		}
	}
	return false
}

// ApplyRoutingSettingFields rewrites s from the option-map form of the given
// raw fields. Every value is parsed before anything is assigned, so an invalid
// entry leaves s untouched and names itself in the error.
func ApplyRoutingSettingFields(s *RoutingSetting, fields map[string]string) error {
	next := *s
	for field, raw := range fields {
		switch field {
		case "last_resort_mode":
			next.LastResortMode = raw
		case "cooldown_enabled", "latency_weighting_enabled", "breaker_enabled":
			value, err := strconv.ParseBool(raw)
			if err != nil {
				return fmt.Errorf("%s must be a boolean", field)
			}
			switch field {
			case "cooldown_enabled":
				next.CooldownEnabled = value
			case "latency_weighting_enabled":
				next.LatencyWeightingEnabled = value
			default:
				next.BreakerEnabled = value
			}
		default:
			value, err := strconv.Atoi(raw)
			if err != nil {
				return fmt.Errorf("%s must be an integer", field)
			}
			switch field {
			case "cooldown_failure_threshold":
				next.CooldownFailureThreshold = value
			case "cooldown_base_seconds":
				next.CooldownBaseSeconds = value
			case "cooldown_max_seconds":
				next.CooldownMaxSeconds = value
			case "slow_first_byte_seconds":
				next.SlowFirstByteSeconds = value
			case "model_missing_cooldown_seconds":
				next.ModelMissingCooldown = value
			case "breaker_failure_threshold":
				next.BreakerFailureThreshold = value
			case "breaker_window_seconds":
				next.BreakerWindowSeconds = value
			case "retry_times":
				next.RetryTimes = value
			default:
				return fmt.Errorf("unknown routing option: %s", field)
			}
		}
	}
	if err := ValidateRoutingSettings(&next); err != nil {
		return err
	}
	*s = next
	return nil
}

// LegacyRoutingOptionKeys maps the pre-routing_setting option keys onto the
// routing fields. They are still written to the option map for older admin
// pages, and still read from the database on upgrade, but the routing setting
// is now the only place the values are consumed.
var LegacyRoutingOptionKeys = map[string]string{
	"RetryTimes":                         "retry_times",
	"ChannelCooldownFailureThreshold":    "cooldown_failure_threshold",
	"ChannelCooldownBaseSeconds":         "cooldown_base_seconds",
	"ChannelCooldownMaxSeconds":          "cooldown_max_seconds",
	"ChannelSlowFirstByteSeconds":        "slow_first_byte_seconds",
	"ChannelModelMissingCooldownSeconds": "model_missing_cooldown_seconds",
	"ChannelLatencyWeightingEnabled":     "latency_weighting_enabled",
}
