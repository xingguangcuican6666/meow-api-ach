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
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

// ChannelLastErrorView is a channel error page row with the channel name
// resolved for display.
type ChannelLastErrorView struct {
	service.ChannelLastError
	ChannelName string `json:"channel_name"`
}

// GetChannelLastErrors lists every (channel, model) pair whose most recent
// real upstream attempt failed. It backs the "Errors" tab of the usage logs
// page.
func GetChannelLastErrors(c *gin.Context) {
	channelId, _ := strconv.Atoi(c.Query("channel"))
	filter := service.ChannelLastErrorFilter{
		ChannelId: channelId,
		Model:     c.Query("model"),
	}
	items := service.ListChannelLastErrors(filter)
	views := make([]ChannelLastErrorView, 0, len(items))
	for _, item := range items {
		view := ChannelLastErrorView{ChannelLastError: item}
		if cached, err := model.CacheGetChannel(item.ChannelId); err == nil && cached != nil {
			view.ChannelName = cached.Name
		}
		views = append(views, view)
	}
	common.ApiSuccess(c, gin.H{
		"items": views,
		"total": len(views),
	})
}
