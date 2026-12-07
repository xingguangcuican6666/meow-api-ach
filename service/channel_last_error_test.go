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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
)

func resetChannelLastErrors(t *testing.T) {
	t.Helper()
	channelLastErrorsMu.Lock()
	channelLastErrors = make(map[channelLastErrorKey]*channelLastErrorState)
	channelLastErrorsMu.Unlock()
	t.Cleanup(func() {
		channelLastErrorsMu.Lock()
		channelLastErrors = make(map[channelLastErrorKey]*channelLastErrorState)
		channelLastErrorsMu.Unlock()
		channelLastErrorClock = func() int64 { return time.Now().Unix() }
	})
}

func TestChannelLastErrorRecordsThenClearsOnSuccess(t *testing.T) {
	resetChannelLastErrors(t)
	RecordChannelAttemptFailure(nil, 7, "gpt-4o", "gpt-4o", ChannelAttemptError{
		ErrorCode: "bad_response_status_code", ErrorType: "openai_error", StatusCode: 500, Message: "upstream boom",
	})
	items := ListChannelLastErrors(ChannelLastErrorFilter{})
	require.Len(t, items, 1)
	assert.Equal(t, 7, items[0].ChannelId)
	assert.Equal(t, "gpt-4o", items[0].Model)
	assert.Equal(t, "upstream boom", items[0].Message)

	ClearChannelAttemptFailure(7, "gpt-4o")
	assert.Empty(t, ListChannelLastErrors(ChannelLastErrorFilter{}))
}

func TestChannelLastErrorKeepsEntryWhenAttemptUnobserved(t *testing.T) {
	resetChannelLastErrors(t)
	RecordChannelAttemptFailure(nil, 3, "claude-sonnet", "claude-sonnet", ChannelAttemptError{Message: "real failure"})

	info := &relaycommon.RelayInfo{StreamStatus: relaycommon.NewStreamStatus()}
	info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, context.Canceled)
	outcome := ClassifyChannelAttempt(info, nil)
	assert.Equal(t, AttemptUnobserved, outcome)

	items := ListChannelLastErrors(ChannelLastErrorFilter{})
	require.Len(t, items, 1)
	assert.Equal(t, "real failure", items[0].Message)
}

func TestChannelLastErrorRecordsUpstreamFailureAlongsideClientGone(t *testing.T) {
	resetChannelLastErrors(t)
	info := &relaycommon.RelayInfo{StreamStatus: relaycommon.NewStreamStatus()}
	info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, context.Canceled)
	info.StreamStatus.MarkFailed("server_error", "server_error", 503)

	outcome := ClassifyChannelAttempt(info, types.NewError(context.Canceled, types.ErrorCodeBadResponseStatusCode))
	assert.Equal(t, AttemptFailed, outcome)
}

func TestChannelLastErrorIgnoresLocalValidationErrors(t *testing.T) {
	resetChannelLastErrors(t)
	info := &relaycommon.RelayInfo{}
	for _, code := range []types.ErrorCode{
		types.ErrorCodeInvalidRequest,
		types.ErrorCodeConvertRequestFailed,
		types.ErrorCodeReadRequestBodyFailed,
		types.ErrorCodeJsonMarshalFailed,
	} {
		localErr := types.NewErrorWithStatusCode(errors.New("local"), code, 400)
		assert.Equal(t, AttemptUnobserved, ClassifyChannelAttempt(info, localErr), string(code))
	}
}

func TestChannelLastErrorRecordsUpstreamPayloadRejection(t *testing.T) {
	resetChannelLastErrors(t)
	info := &relaycommon.RelayInfo{}
	// 4xx from the provider is still recorded: it can expose a format
	// conversion problem on this channel.
	upstreamErr := types.WithOpenAIError(types.OpenAIError{
		Message: "This model's maximum context length is 8192 tokens",
		Type:    "invalid_request_error",
		Code:    "context_length_exceeded",
	}, 400)
	assert.Equal(t, AttemptFailed, ClassifyChannelAttempt(info, upstreamErr))
}

func TestChannelLastErrorIgnoresUnidentifiedClientErrors(t *testing.T) {
	resetChannelLastErrors(t)
	info := &relaycommon.RelayInfo{}
	// A 4xx the gateway itself produced carries no upstream identity.
	localFailure := types.NewErrorWithStatusCode(errors.New("gateway rejected"), types.ErrorCodeDoRequestFailed, 429)
	assert.Equal(t, AttemptUnobserved, ClassifyChannelAttempt(info, localFailure))

	// The same status with a provider identity is recorded.
	upstreamTooMany := types.WithOpenAIError(types.OpenAIError{
		Message: "rate limit reached",
		Type:    "rate_limit_error",
	}, 429)
	assert.Equal(t, AttemptFailed, ClassifyChannelAttempt(info, upstreamTooMany))
}

func TestChannelLastErrorTreatsBusinessRejectionAsHealthy(t *testing.T) {
	resetChannelLastErrors(t)
	info := &relaycommon.RelayInfo{PerformanceBusinessRejection: true}
	assert.Equal(t, AttemptHealthy, ClassifyChannelAttempt(info, nil))
}

func TestChannelLastErrorTruncatesLongMessage(t *testing.T) {
	resetChannelLastErrors(t)
	RecordChannelAttemptFailure(nil, 9, "m", "", ChannelAttemptError{
		Message: strings.Repeat("x", channelLastErrorMessageLimit+100),
	})
	items := ListChannelLastErrors(ChannelLastErrorFilter{})
	require.Len(t, items, 1)
	assert.Len(t, items[0].Message, channelLastErrorMessageLimit)
}

func TestListChannelLastErrorsFiltersAndOrders(t *testing.T) {
	resetChannelLastErrors(t)
	now := int64(1_000)
	channelLastErrorClock = func() int64 { return now }
	RecordChannelAttemptFailure(nil, 1, "a", "a", ChannelAttemptError{Message: "a"})
	now++
	RecordChannelAttemptFailure(nil, 2, "b", "b", ChannelAttemptError{Message: "b"})

	all := ListChannelLastErrors(ChannelLastErrorFilter{})
	require.Len(t, all, 2)
	assert.Equal(t, 2, all[0].ChannelId, "newest failure comes first")

	byChannel := ListChannelLastErrors(ChannelLastErrorFilter{ChannelId: 1})
	require.Len(t, byChannel, 1)
	assert.Equal(t, "a", byChannel[0].Model)

	byModel := ListChannelLastErrors(ChannelLastErrorFilter{Model: "b"})
	require.Len(t, byModel, 1)
	assert.Equal(t, 2, byModel[0].ChannelId)
}

func TestClearChannelAttemptFailuresDropsOnlyThatChannel(t *testing.T) {
	resetChannelLastErrors(t)
	RecordChannelAttemptFailure(nil, 7, "gpt-4o", "gpt-4o", ChannelAttemptError{Message: "a"})
	RecordChannelAttemptFailure(nil, 7, "gpt-4o-mini", "gpt-4o-mini", ChannelAttemptError{Message: "b"})
	RecordChannelAttemptFailure(nil, 8, "gpt-4o", "gpt-4o", ChannelAttemptError{Message: "c"})

	ClearChannelAttemptFailures(7)

	remaining := ListChannelLastErrors(ChannelLastErrorFilter{})
	require.Len(t, remaining, 1, "the disabled channel keeps no rows while other channels are untouched")
	assert.Equal(t, 8, remaining[0].ChannelId)

	ClearChannelAttemptFailures(0)
	ClearChannelAttemptFailures(-1)
	assert.Len(t, ListChannelLastErrors(ChannelLastErrorFilter{}), 1, "an invalid channel id clears nothing")
}

func TestChannelLastErrorConcurrentAccess(t *testing.T) {
	resetChannelLastErrors(t)
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			RecordChannelAttemptFailure(nil, i%5+1, "shared", "shared", ChannelAttemptError{Message: "e"})
			ListChannelLastErrors(ChannelLastErrorFilter{})
			if i%3 == 0 {
				ClearChannelAttemptFailure(i%5+1, "shared")
			}
		}()
	}
	wg.Wait()
}
