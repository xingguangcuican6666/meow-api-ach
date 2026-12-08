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
	"io"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relaydto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// multimodalBlockTypes names the content block types that carry non-text
// payloads. Every other block (text, tool calls, ...) leaves the context
// text-only.
var multimodalBlockTypes = map[string]struct{}{
	"image_url":   {},
	"input_image": {},
	"input_file":  {},
	"image":       {},
	"document":    {},
	"input_audio": {},
	"audio":       {},
	"file":        {},
	"video":       {},
	"video_url":   {},
}

// multimodalPayloadFields catch blocks that carry media without a type
// discriminator, including the camelCase spellings some SDKs send.
var multimodalPayloadFields = []string{
	"image_url", "inline_data", "file_data", "input_audio", "audio", "video_url",
	"inlineData", "fileData", "imageUrl", "fileUrl",
}

// RequestHasMultimodalContent reports whether the request body still carries
// non-text content (images, files, audio). The answer is computed once per
// request and cached in the context, so every retry routes the same way; a
// client that compresses the context sends a new request without those blocks,
// which simply follows the default routing.
func RequestHasMultimodalContent(c *gin.Context) bool {
	if c == nil {
		return false
	}
	if has, ok := common.GetContextKeyType[bool](c, constant.ContextKeyRequestHasMultimodal); ok {
		return has
	}
	has := detectMultimodalBody(c)
	common.SetContextKey(c, constant.ContextKeyRequestHasMultimodal, has)
	logger.LogDebug(c, "multimodal|detect id=%s has_media=%t path=%s", c.GetString(common.RequestIdKey), has, c.Request.URL.Path)
	return has
}

// ApplyMultimodalFallbackModel pins the upstream model of a multimodal
// fallback attempt whose target names a different model. The selection records
// it in the request context; the relay info is built before any selection, so
// this runs once the attempt's channel is known. When the relay info has no
// channel meta yet, InitChannelMeta applies the pin itself; when it does, the
// pin is written here. A later attempt on another channel never keeps the
// previous pinned model because InitChannelMeta starts from the requested
// model.
func ApplyMultimodalFallbackModel(c *gin.Context, info *relaycommon.RelayInfo) {
	if c == nil || info == nil {
		return
	}
	upstreamModel := common.GetContextKeyString(c, constant.ContextKeyMultimodalFallbackModel)
	if upstreamModel == "" || info.ChannelMeta == nil {
		// InitChannelMeta replaces the whole channel meta and reads the pin from
		// the request context itself, so there is nothing to write here yet.
		return
	}
	info.UpstreamModelName = upstreamModel
	info.IsModelMapped = true
}

// modelAvoidsMultimodalChannels reports whether the channel declared in its own
// settings an ordered fallback for multimodal requests of the model. The
// declaration is per channel and model, so other channels serving the same
// model keep receiving multimodal requests; a text-only context may use the
// channel again.
func modelAvoidsMultimodalChannels(channel *model.Channel, modelName string) bool {
	return len(multimodalFallbackTargets(channel, modelName)) > 0
}

// multimodalFallbackTargets returns the channel's fallback targets for the
// requested model. Channel selection and model pricing fold
// "model@thinking:on" and the legacy "-thinking"/effort spellings onto the
// base model, so a rule written for the base model must cover those requests
// too; otherwise a media request served through a suffixed spelling stays on
// the channel that cannot accept it. The requested spelling wins, then the
// routing-matching name, then the wildcard-matching name, so an explicit rule
// is never shadowed by a broader one.
func multimodalFallbackTargets(channel *model.Channel, modelName string) []relaydto.MultimodalFallbackTarget {
	if channel == nil {
		return nil
	}
	config := channel.GetOtherSettings().MultimodalFallback
	if config == nil {
		return nil
	}
	if targets := config.TargetsForModel(modelName); len(targets) > 0 {
		return targets
	}
	seen := make(map[string]struct{}, 2)
	for _, candidate := range []string{
		ratio_setting.RoutingMatchModelName(modelName),
		ratio_setting.FormatMatchingModelName(modelName),
	} {
		if candidate == "" || candidate == modelName {
			continue
		}
		if _, dup := seen[candidate]; dup {
			continue
		}
		seen[candidate] = struct{}{}
		if targets := config.TargetsForModel(candidate); len(targets) > 0 {
			return targets
		}
	}
	return nil
}

// detectMultimodalBody scans the cached JSON body for the conversation
// carriers of the supported protocols: messages (OpenAI Chat, Claude),
// contents (Gemini) and input (Responses). Multipart bodies are not scanned.
func detectMultimodalBody(c *gin.Context) bool {
	if c.Request == nil {
		return false
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		logger.LogDebug(c, "multimodal|detect-storage-error id=%s err=%v", c.GetString(common.RequestIdKey), err)
		return false
	}
	body, err := storage.Bytes()
	if err != nil || len(body) == 0 || !gjson.ValidBytes(body) {
		return false
	}
	if _, seekErr := storage.Seek(0, io.SeekStart); seekErr != nil {
		return false
	}
	for _, root := range []string{"messages", "contents", "input", "request.contents"} {
		if jsonHasMultimodalBlock(gjson.GetBytes(body, root)) {
			return true
		}
	}
	return false
}

// jsonHasMultimodalBlock walks an array or object and reports whether any
// nested content block carries media. Only the fields that can hold blocks are
// followed, so tool arguments or arbitrary metadata never trigger a match.
func jsonHasMultimodalBlock(node gjson.Result) bool {
	switch {
	case node.IsArray():
		found := false
		node.ForEach(func(_, item gjson.Result) bool {
			found = jsonHasMultimodalBlock(item)
			return !found
		})
		return found
	case node.IsObject():
		if _, ok := multimodalBlockTypes[node.Get("type").String()]; ok {
			return true
		}
		for _, field := range multimodalPayloadFields {
			if node.Get(field).Exists() {
				return true
			}
		}
		for _, field := range []string{"content", "parts", "output", "tool_result"} {
			child := node.Get(field)
			if child.IsArray() || child.IsObject() {
				if jsonHasMultimodalBlock(child) {
					return true
				}
			}
		}
	}
	return false
}
