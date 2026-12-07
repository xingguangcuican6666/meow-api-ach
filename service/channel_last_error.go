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
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/gin-gonic/gin"
)

// Per-(channel, upstream model) last failed attempt. Every real upstream
// attempt feeds its outcome here: a failure stores the masked error, a healthy
// attempt deletes the entry, and an unobserved attempt (client gone, request
// never reached the upstream, upstream rejected the payload itself) leaves the
// previous entry untouched. The table only ever holds pairs whose most recent
// real attempt failed, which is exactly what the channel error page lists.
//
// The table is deliberately not time-bounded: its size is capped by the number
// of (channel, model) pairs that exist, and an entry survives until that pair
// succeeds again. A crash or restart resets it, which matches its
// "current state, not history" contract.

type channelLastErrorKey struct {
	channelId int
	model     string
}

type channelLastErrorState struct {
	originModel       string
	errorCode         string
	errorType         string
	statusCode        int
	message           string
	failedAt          int64
	requestId         string
	upstreamRequestId string
}

var (
	channelLastErrorsMu sync.Mutex
	channelLastErrors   = make(map[channelLastErrorKey]*channelLastErrorState)
)

const (
	// channelLastErrorMessageLimit bounds the stored upstream message so a
	// talkative provider cannot turn the in-memory table into a log store.
	channelLastErrorMessageLimit = 500
	// channelLastErrorEntryLimit is a defensive ceiling. Normal deployments
	// stay far below it; reaching it only stops brand-new pairs from being
	// added, existing pairs keep updating.
	channelLastErrorEntryLimit = 10000
)

// Test seam for the recorded timestamp; production always uses wall-clock time.
var channelLastErrorClock = func() int64 { return time.Now().Unix() }

// ChannelAttemptError is the masked detail of one failed upstream attempt.
type ChannelAttemptError struct {
	ErrorCode  string
	ErrorType  string
	StatusCode int
	Message    string
}

// ChannelAttemptOutcome says how one upstream attempt is reflected in the
// channel error list.
type ChannelAttemptOutcome int

const (
	// AttemptUnobserved neither records nor clears. The client went away, the
	// request never reached the upstream, or the upstream rejected the payload
	// itself; none of those say anything new about the pair's health, so the
	// previous entry survives.
	AttemptUnobserved ChannelAttemptOutcome = iota
	// AttemptHealthy clears the pair's entry because the pair just worked.
	AttemptHealthy
	// AttemptFailed records the upstream failure for the pair.
	AttemptFailed
)

// localRequestErrorCodes are failures this gateway authored while validating
// or preparing the request. They never reached the upstream model, so they are
// not evidence about the pair and must not overwrite a real entry.
var localRequestErrorCodes = map[types.ErrorCode]struct{}{
	types.ErrorCodeInvalidRequest:               {},
	types.ErrorCodeSensitiveWordsDetected:       {},
	types.ErrorCodeReadRequestBodyFailed:        {},
	types.ErrorCodeConvertRequestFailed:         {},
	types.ErrorCodeJsonMarshalFailed:            {},
	types.ErrorCodeChannelParamOverrideInvalid:  {},
	types.ErrorCodeChannelHeaderOverrideInvalid: {},
	types.ErrorCodeAccessDenied:                 {},
	types.ErrorCodeBadRequestBody:               {},
	types.ErrorCodeInsufficientUserQuota:        {},
	types.ErrorCodePreConsumeTokenQuotaFailed:   {},
	types.ErrorCodePromptBlocked:                {},
	types.ErrorCodeSubscriptionModelNotAllowed:  {},
}

// contextRejectedErrorCodes are upstream refusals of the request payload
// itself (too long, unsupported content, blocked prompt). The upstream model
// answered, so they are recorded: they often reveal a conversion problem
// between API formats.
var contextRejectedErrorCodes = map[string]struct{}{
	"context_length_exceeded":  {},
	"invalid_request_error":    {},
	"invalid_argument":         {},
	"content_filter":           {},
	"content_policy_violation": {},
	"safety":                   {},
	"prompt_blocked":           {},
	"violation_fee.grok.csam":  {},
}

// isUpstreamContextRejection reports whether the error chain carries a
// provider-side payload rejection, regardless of how the gateway wrapped it.
func isUpstreamContextRejection(apiErr *types.NewAPIError) bool {
	for err := error(apiErr); err != nil; err = errors.Unwrap(err) {
		wrapped, ok := err.(*types.NewAPIError)
		if !ok {
			continue
		}
		if _, rejected := contextRejectedErrorCodes[strings.ToLower(string(wrapped.GetErrorCode()))]; rejected {
			return true
		}
		if _, rejected := contextRejectedErrorCodes[strings.ToLower(string(wrapped.GetErrorType()))]; rejected {
			return true
		}
	}
	return false
}

// isUnclassifiedClientError reports a 4xx that carries no upstream identity at
// all: such an error was authored locally (rate limiter, auth, routing) and
// says nothing about the pair, so it is not recorded.
func isUnclassifiedClientError(apiErr *types.NewAPIError) bool {
	status := apiErr.StatusCode
	if status < 400 || status >= 500 {
		return false
	}
	switch apiErr.GetErrorType() {
	case types.ErrorTypeOpenAIError, types.ErrorTypeClaudeError, types.ErrorTypeGeminiError,
		types.ErrorTypeMidjourneyError, types.ErrorTypeRerankError, types.ErrorTypeUpstreamError:
		return false
	}
	return true
}

// ClassifyChannelAttempt decides how one finished upstream attempt should be
// reflected in the channel error list. It is stricter than
// perfmetrics.ClassifyRelayOutcome: a client disconnect only hides the attempt
// when there is no other error evidence, so an upstream failure that happened
// to coincide with the client going away is still recorded.
func ClassifyChannelAttempt(info *relaycommon.RelayInfo, apiErr *types.NewAPIError) ChannelAttemptOutcome {
	if info == nil && apiErr == nil {
		return AttemptUnobserved
	}
	var stream relaycommon.StreamOutcome
	if info != nil && info.StreamStatus != nil {
		stream = info.StreamStatus.OutcomeSnapshot()
	}
	// The upstream answered and the protocol marked it failed; that is a real
	// failure even if the client disconnected at the same moment.
	upstreamFailed := stream.Response == relaycommon.ResponseOutcomeFailed

	// A business rejection (for example a content-filtered completion) means
	// the upstream served the request normally; the pair is healthy.
	if info != nil && info.PerformanceBusinessRejection {
		return AttemptHealthy
	}
	if apiErr != nil {
		if upstreamFailed {
			return AttemptFailed
		}
		if errors.Is(apiErr, context.Canceled) {
			return AttemptUnobserved
		}
		if _, local := localRequestErrorCodes[apiErr.GetErrorCode()]; local {
			return AttemptUnobserved
		}
		// A local wrapper can hide an upstream rejection (for example a
		// payload conversion result); a provider-side context rejection
		// overrides the wrapper and is recorded.
		if isUpstreamContextRejection(apiErr) {
			return AttemptFailed
		}
		if isUnclassifiedClientError(apiErr) {
			return AttemptUnobserved
		}
		return AttemptFailed
	}
	if upstreamFailed {
		return AttemptFailed
	}
	if stream.Response == relaycommon.ResponseOutcomeCancelled {
		return AttemptUnobserved
	}
	if stream.EndReason == relaycommon.StreamEndReasonClientGone {
		return AttemptUnobserved
	}
	return AttemptHealthy
}

// MaskedChannelAttemptError reduces an upstream error to the fields the error
// list shows. The message is already masked by the error type and is masked
// again before it leaves the process.
func MaskedChannelAttemptError(apiErr *types.NewAPIError) ChannelAttemptError {
	if apiErr == nil {
		return ChannelAttemptError{}
	}
	return ChannelAttemptError{
		ErrorCode:  string(apiErr.GetErrorCode()),
		ErrorType:  string(apiErr.GetErrorType()),
		StatusCode: apiErr.StatusCode,
		Message:    common.MaskSensitiveInfo(apiErr.MaskSensitiveErrorWithStatusCode()),
	}
}

// RecordChannelAttemptFailure stores or replaces the last failed attempt of the
// (channel, upstream model) pair. c may be nil; request ids are optional.
func RecordChannelAttemptFailure(c *gin.Context, channelId int, model, originModel string, detail ChannelAttemptError) {
	if channelId <= 0 || model == "" {
		return
	}
	key := channelLastErrorKey{channelId: channelId, model: model}
	message := common.MaskSensitiveInfo(detail.Message)
	if len(message) > channelLastErrorMessageLimit {
		message = message[:channelLastErrorMessageLimit]
	}
	requestId, upstreamRequestId := "", ""
	if c != nil {
		requestId = c.GetString(common.RequestIdKey)
		upstreamRequestId = c.GetString(common.UpstreamRequestIdKey)
	}
	channelLastErrorsMu.Lock()
	defer channelLastErrorsMu.Unlock()
	state, exists := channelLastErrors[key]
	if !exists {
		if len(channelLastErrors) >= channelLastErrorEntryLimit {
			return
		}
		state = &channelLastErrorState{}
		channelLastErrors[key] = state
	}
	state.originModel = originModel
	state.errorCode = detail.ErrorCode
	state.errorType = detail.ErrorType
	state.statusCode = detail.StatusCode
	state.message = message
	state.failedAt = channelLastErrorClock()
	state.requestId = requestId
	state.upstreamRequestId = upstreamRequestId
}

// ClearChannelAttemptFailure drops the pair's entry after a healthy attempt.
func ClearChannelAttemptFailure(channelId int, model string) {
	if channelId <= 0 || model == "" {
		return
	}
	channelLastErrorsMu.Lock()
	delete(channelLastErrors, channelLastErrorKey{channelId: channelId, model: model})
	channelLastErrorsMu.Unlock()
}

// ClearChannelAttemptFailures drops every last-error entry of a channel. A
// channel that was just disabled (or deleted) has no live pair state left to
// report: the operator made a decision about the whole channel, so the page
// must not keep listing its models as current failures.
func ClearChannelAttemptFailures(channelId int) {
	if channelId <= 0 {
		return
	}
	channelLastErrorsMu.Lock()
	defer channelLastErrorsMu.Unlock()
	for key := range channelLastErrors {
		if key.channelId == channelId {
			delete(channelLastErrors, key)
		}
	}
}

// ChannelLastError is one row of the channel error page.
type ChannelLastError struct {
	ChannelId         int    `json:"channel_id"`
	Model             string `json:"model"`
	OriginModel       string `json:"origin_model"`
	ErrorCode         string `json:"error_code"`
	ErrorType         string `json:"error_type"`
	StatusCode        int    `json:"status_code"`
	Message           string `json:"message"`
	FailedAt          int64  `json:"failed_at"`
	RequestId         string `json:"request_id"`
	UpstreamRequestId string `json:"upstream_request_id"`
}

// ChannelLastErrorFilter narrows the listing; zero values match everything.
type ChannelLastErrorFilter struct {
	ChannelId int
	Model     string
}

// ListChannelLastErrors returns every pair whose most recent real attempt
// failed, newest first.
func ListChannelLastErrors(filter ChannelLastErrorFilter) []ChannelLastError {
	channelLastErrorsMu.Lock()
	items := make([]ChannelLastError, 0, len(channelLastErrors))
	for key, state := range channelLastErrors {
		if filter.ChannelId > 0 && key.channelId != filter.ChannelId {
			continue
		}
		if filter.Model != "" && key.model != filter.Model {
			continue
		}
		items = append(items, ChannelLastError{
			ChannelId:         key.channelId,
			Model:             key.model,
			OriginModel:       state.originModel,
			ErrorCode:         state.errorCode,
			ErrorType:         state.errorType,
			StatusCode:        state.statusCode,
			Message:           state.message,
			FailedAt:          state.failedAt,
			RequestId:         state.requestId,
			UpstreamRequestId: state.upstreamRequestId,
		})
	}
	channelLastErrorsMu.Unlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].FailedAt != items[j].FailedAt {
			return items[i].FailedAt > items[j].FailedAt
		}
		if items[i].ChannelId != items[j].ChannelId {
			return items[i].ChannelId < items[j].ChannelId
		}
		return items[i].Model < items[j].Model
	})
	return items
}
