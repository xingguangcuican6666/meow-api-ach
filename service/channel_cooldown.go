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

package service

import (
	"sync"
	"time"

	"github.com/QuantumNous/new-api/model"
)

// Per-(channel, model) cooldown breaker. Every real upstream attempt (retries
// included) feeds its outcome into the (channel, requested model) pair it used,
// so channel selection can look the pair up directly. When a channel's model
// mapping resolves the requested name to an ordered queue of upstream models,
// the extension continues to report cooldown state under the upstream model
// actually attempted, and the routing outcome translates that key back to the
// requested model before it reaches this breaker. After
// routing_setting.cooldown_failure_threshold consecutive bad outcomes the pair
// is skipped for an escalating cooldown that starts at
// routing_setting.cooldown_base_seconds and doubles per extra bad outcome up to
// routing_setting.cooldown_max_seconds. A measured streaming first-byte latency
// above routing_setting.slow_first_byte_seconds is a bad outcome too and arms the
// base cooldown immediately, even below the failure threshold. Any successful
// attempt resets the streak and clears the cooldown. The channel status itself
// is never changed — the skip is advisory and expires on its own.
//
// Model-missing errors (upstream 404 model_not_found and equivalents) are
// deterministic for the pair, so after channelModelMissingThreshold of them in
// a row the pair is skipped for the much longer
// routing_setting.model_missing_cooldown_seconds instead of the escalating failure
// cooldown, keeping requests away from a model the channel no longer serves
// without disabling the channel. A success clears it, so a misjudged pair
// recovers on its next attempt.
//
// Stale entries are dropped by a background janitor so the map cannot grow
// with retired channel/model combinations.

type channelModelKey struct {
	channelId    int
	requestModel string
}

type channelModelState struct {
	badStreak     int
	lastBadAt     int64 // unix seconds
	cooldownUntil int64 // unix seconds
	missingStreak int
	missingUntil  int64 // unix seconds
	// until is the furthest skip either way; it stays meaningful after the
	// skip expires so last-resort selection can order pairs by recovery.
	until int64
}

var (
	channelCooldownStatesMu sync.Mutex
	channelCooldownStates   = make(map[channelModelKey]*channelModelState)
)

// Test seam for cooldown expiry; production always uses wall-clock time.
var channelCooldownClock = func() int64 { return time.Now().Unix() }

// channelCooldownJanitorTTL is how long a quiet, uncooled entry survives.
const channelCooldownJanitorTTL int64 = 1800

func init() {
	go cleanupChannelCooldownStates()
}

func cleanupChannelCooldownStates() {
	for range time.Tick(10 * time.Minute) {
		now := channelCooldownClock()
		channelCooldownStatesMu.Lock()
		for key, state := range channelCooldownStates {
			if now >= state.cooldownUntil && now >= state.missingUntil && now-state.lastBadAt > channelCooldownJanitorTTL {
				delete(channelCooldownStates, key)
			}
		}
		channelCooldownStatesMu.Unlock()
	}
}

// RecordChannelAttemptOutcome feeds one real upstream attempt outcome into the
// (channel, requested model) cooldown breaker.
func RecordChannelAttemptOutcome(channelId int, requestModel string, failed bool) {
	if channelId <= 0 {
		return
	}
	if failed {
		recordChannelBadOutcome(channelId, requestModel, false)
		return
	}
	resetChannelCooldown(channelId, requestModel)
}

// RecordChannelSlowFirstByte arms the cooldown when a measured streaming
// first-byte latency exceeds routing_setting.slow_first_byte_seconds; slow bytes
// count toward the same escalation streak as failures and arm the base
// cooldown immediately, without waiting for the failure threshold.
func RecordChannelSlowFirstByte(channelId int, requestModel string, ttft time.Duration) {
	limit := model.CurrentRequestPolicy().Routing.SlowFirstByteSeconds
	if channelId <= 0 || limit <= 0 || ttft <= time.Duration(limit)*time.Second {
		return
	}
	recordChannelBadOutcome(channelId, requestModel, true)
}

func recordChannelBadOutcome(channelId int, requestModel string, immediate bool) {
	if !model.CurrentRequestPolicy().Routing.CooldownEnabled {
		return
	}
	channelCooldownStatesMu.Lock()
	defer channelCooldownStatesMu.Unlock()
	key := channelModelKey{channelId: channelId, requestModel: requestModel}
	state := channelCooldownStates[key]
	if state == nil {
		state = &channelModelState{}
		channelCooldownStates[key] = state
	}
	state.badStreak++
	now := channelCooldownClock()
	if cooldown := channelCooldownDuration(state.badStreak, immediate); cooldown > 0 {
		state.cooldownUntil = now + int64(cooldown.Seconds())
		state.promoteUntil()
	}
	state.lastBadAt = now
}

// promoteUntil records the furthest skip the pair currently owes.
func (state *channelModelState) promoteUntil() {
	state.until = max(state.until, state.cooldownUntil, state.missingUntil)
}

// channelCooldownDuration returns the cooldown owed by a streak of bad
// outcomes. Failures only arm it once the streak reaches the threshold;
// immediate (slow first byte) never arms less than the base. The shift is
// clamped so long streaks cannot overflow the duration.
func channelCooldownDuration(streak int, immediate bool) time.Duration {
	routing := model.CurrentRequestPolicy().Routing
	base := time.Duration(routing.CooldownBaseSeconds) * time.Second
	if base <= 0 {
		return 0
	}
	if !immediate && streak < routing.CooldownFailureThreshold {
		return 0
	}
	shift := max(streak-routing.CooldownFailureThreshold, 0)
	if shift > 16 {
		shift = 16
	}
	duration := base << uint(shift)
	if cap := time.Duration(routing.CooldownMaxSeconds) * time.Second; cap > 0 && duration > cap {
		duration = cap
	}
	return duration
}

func resetChannelCooldown(channelId int, requestModel string) {
	channelCooldownStatesMu.Lock()
	defer channelCooldownStatesMu.Unlock()
	state := channelCooldownStates[channelModelKey{channelId: channelId, requestModel: requestModel}]
	if state == nil {
		return
	}
	state.badStreak = 0
	state.cooldownUntil = 0
	state.missingStreak = 0
	state.missingUntil = 0
	state.until = 0
}

// RecordChannelFirstByteStall arms the base cooldown immediately after an
// attempt hit the first-byte deadline without producing any data. The failure
// streak is already counted by RecordChannelAttemptOutcome, so this only moves
// the cooldown forward — a hung upstream must not absorb more requests while
// the streak is still below the failure threshold.
func RecordChannelFirstByteStall(channelId int, requestModel string) {
	if channelId <= 0 || !model.CurrentRequestPolicy().Routing.CooldownEnabled {
		return
	}
	channelCooldownStatesMu.Lock()
	defer channelCooldownStatesMu.Unlock()
	key := channelModelKey{channelId: channelId, requestModel: requestModel}
	state := channelCooldownStates[key]
	if state == nil {
		state = &channelModelState{}
		channelCooldownStates[key] = state
	}
	now := channelCooldownClock()
	if base := time.Duration(model.CurrentRequestPolicy().Routing.CooldownBaseSeconds) * time.Second; base > 0 {
		if until := now + int64(base.Seconds()); until > state.cooldownUntil {
			state.cooldownUntil = until
		}
	}
	state.promoteUntil()
	state.lastBadAt = now
}

// channelModelMissingThreshold is how many consecutive model-missing errors
// arm the long per-model skip; two keep a single false positive from locking a
// serving pair out for an hour.
const channelModelMissingThreshold = 2

// RecordChannelModelMissing feeds a model-missing upstream error (404
// model_not_found and equivalents) into the (channel, model) pairs. Once a
// pair accumulates channelModelMissingThreshold consecutive misses it is
// skipped for routing_setting.model_missing_cooldown_seconds. Attempts are keyed by
// the upstream model actually used; callers pass additional keys (e.g. the
// origin model of a single-entry mapping) when selection-time exclusion should
// cover them too.
func RecordChannelModelMissing(channelId int, requestModels ...string) {
	if channelId <= 0 || !model.CurrentRequestPolicy().Routing.CooldownEnabled {
		return
	}
	seen := make(map[string]struct{}, len(requestModels))
	channelCooldownStatesMu.Lock()
	defer channelCooldownStatesMu.Unlock()
	now := channelCooldownClock()
	for _, requestModel := range requestModels {
		if requestModel == "" {
			continue
		}
		if _, dup := seen[requestModel]; dup {
			continue
		}
		seen[requestModel] = struct{}{}
		key := channelModelKey{channelId: channelId, requestModel: requestModel}
		state := channelCooldownStates[key]
		if state == nil {
			state = &channelModelState{}
			channelCooldownStates[key] = state
		}
		state.missingStreak++
		state.lastBadAt = now
		if state.missingStreak < channelModelMissingThreshold {
			continue
		}
		if cooldown := time.Duration(model.CurrentRequestPolicy().Routing.ModelMissingCooldown) * time.Second; cooldown > 0 {
			if until := now + int64(cooldown.Seconds()); until > state.missingUntil {
				state.missingUntil = until
				state.promoteUntil()
			}
		}
	}
}

// ChannelInErrorCooldown reports whether the channel is temporarily skipped
// for the given model, either by the failure cooldown or the long
// model-missing skip.
func ChannelInErrorCooldown(channelId int, requestModel string) bool {
	if channelId <= 0 {
		return false
	}
	channelCooldownStatesMu.Lock()
	defer channelCooldownStatesMu.Unlock()
	state := channelCooldownStates[channelModelKey{channelId: channelId, requestModel: requestModel}]
	if state == nil {
		return false
	}
	now := channelCooldownClock()
	return now < state.cooldownUntil || now < state.missingUntil
}

// CooldownExcludedChannelStates lists the channels currently skipped for the
// requested model, mapped to the unix second their skip ends.
func CooldownExcludedChannelStates(requestModel string) map[int]int64 {
	channelCooldownStatesMu.Lock()
	defer channelCooldownStatesMu.Unlock()
	now := channelCooldownClock()
	var excluded map[int]int64
	for key, state := range channelCooldownStates {
		if key.requestModel != requestModel || (now >= state.cooldownUntil && now >= state.missingUntil) {
			continue
		}
		if excluded == nil {
			excluded = make(map[int]int64)
		}
		excluded[key.channelId] = max(state.cooldownUntil, state.missingUntil)
	}
	return excluded
}
