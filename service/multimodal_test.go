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
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func multimodalTestContext(t *testing.T, body string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	return ctx
}

func TestRequestHasMultimodalContentAcrossProtocols(t *testing.T) {
	cases := map[string]string{
		"openai chat image_url":          `{"model":"gpt-4o","messages":[{"role":"user","content":[{"type":"text","text":"what is this"},{"type":"image_url","image_url":{"url":"https://example.test/a.png"}}]}]}`,
		"openai chat bare image block":   `{"messages":[{"role":"user","content":[{"image_url":{"url":"data:image/png;base64,AAAA"}}]}]}`,
		"responses input_image":          `{"input":[{"role":"user","content":[{"type":"input_text","text":"hi"},{"type":"input_image","image_url":"https://example.test/a.png"}]}]}`,
		"responses input_file":           `{"input":[{"role":"user","content":[{"type":"input_file","file_url":"https://example.test/a.pdf"}]}]}`,
		"claude image":                   `{"model":"claude","messages":[{"role":"user","content":[{"type":"text","text":"hi"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"AAAA"}}]}]}`,
		"claude document in tool result": `{"messages":[{"role":"user","content":[{"type":"tool_result","content":[{"type":"document","source":{"type":"base64","data":"AAAA"}}]}]}]}`,
		"gemini inline_data":             `{"contents":[{"role":"user","parts":[{"text":"hi"},{"inline_data":{"mime_type":"image/png","data":"AAAA"}}]}]}`,
		"gemini file_data":               `{"contents":[{"role":"user","parts":[{"text":"hi"},{"file_data":{"file_uri":"https://example.test/a.pdf"}}]}]}`,
		"chat audio":                     `{"messages":[{"role":"user","content":[{"type":"input_audio","input_audio":{"data":"AAAA","format":"wav"}}]}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := multimodalTestContext(t, body)
			assert.True(t, RequestHasMultimodalContent(ctx))
		})
	}

	textOnly := map[string]string{
		"chat string content":    `{"messages":[{"role":"user","content":"just text"},{"role":"assistant","content":"reply"}]}`,
		"chat text blocks":       `{"messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}]}`,
		"claude tool use":        `{"messages":[{"role":"assistant","content":[{"type":"tool_use","id":"toolu_1","name":"lookup","input":{"query":"x"}}]}]}`,
		"responses plain string": `{"input":"summarize this"}`,
		"gemini text parts":      `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`,
		"no conversation":        `{"model":"gpt-4o"}`,
		"invalid json":           `{"messages":[`,
	}
	for name, body := range textOnly {
		t.Run(name, func(t *testing.T) {
			ctx := multimodalTestContext(t, body)
			assert.False(t, RequestHasMultimodalContent(ctx))
		})
	}
}

func TestRequestHasMultimodalContentCachesVerdictAndKeepsBodyReadable(t *testing.T) {
	ctx := multimodalTestContext(t, `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://example.test/a.png"}}]}]}`)

	require.True(t, RequestHasMultimodalContent(ctx))
	// The relay reads the body after the verdict; the storage must stay readable
	// from the start.
	storage, err := common.GetBodyStorage(ctx)
	require.NoError(t, err)
	body, err := storage.Bytes()
	require.NoError(t, err)
	assert.Contains(t, string(body), "image_url")

	// A cached verdict wins even after the body was replaced.
	ctx.Request.Body = nil
	assert.True(t, RequestHasMultimodalContent(ctx))
	assert.Equal(t, true, ctx.Value(string(constant.ContextKeyRequestHasMultimodal)), "the verdict is cached on the request context")
}
