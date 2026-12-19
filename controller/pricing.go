package controller

import (
	"slices"

	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

func filterPricingByUsableGroups(pricing []model.Pricing, usableGroup map[string]string) []model.Pricing {
	if len(pricing) == 0 {
		return pricing
	}
	if len(usableGroup) == 0 {
		return []model.Pricing{}
	}

	hiddenPersonalGroup := func(group string) bool {
		_, usable := usableGroup[group]
		return !usable && operation_setting.IsBYOKGroup(group)
	}
	filtered := make([]model.Pricing, 0, len(pricing))
	for _, item := range pricing {
		// Shared models can also belong to other users. Keep the cached slice intact.
		if slices.ContainsFunc(item.EnableGroup, hiddenPersonalGroup) {
			item.EnableGroup = slices.DeleteFunc(slices.Clone(item.EnableGroup), hiddenPersonalGroup)
		}
		if slices.Contains(item.EnableGroup, "all") {
			filtered = append(filtered, item)
			continue
		}
		for _, group := range item.EnableGroup {
			if _, ok := usableGroup[group]; ok {
				filtered = append(filtered, item)
				break
			}
		}
	}
	return filtered
}

func GetPricing(c *gin.Context) {
	pricing := model.GetPricing()
	groupRatio := ratio_setting.GetGroupRatioCopy()
	var group, personalGroup string
	if userID := c.GetInt("id"); userID > 0 {
		user, err := model.GetUserCache(userID)
		if err == nil {
			group = user.Group
			if operation_setting.GetBYOKSetting().Enabled {
				personalGroup = operation_setting.BYOKGroupName(userID)
			}
			for g := range groupRatio {
				ratio, ok := ratio_setting.GetGroupGroupRatio(group, g)
				if ok {
					groupRatio[g] = ratio
				}
			}
		}
	}

	usableGroup := service.GetUserUsableGroups(group)
	// A configured public group must never grant access to a personal group.
	for name := range usableGroup {
		if operation_setting.IsBYOKGroup(name) {
			delete(usableGroup, name)
		}
	}
	if personalGroup != "" {
		usableGroup[personalGroup] = i18n.T(c, i18n.MsgPersonalChannelGroupDesc)
		groupRatio[personalGroup] = operation_setting.GetBYOKSetting().Ratio()
	}
	pricing = filterPricingByUsableGroups(pricing, usableGroup)
	for group := range groupRatio {
		if _, ok := usableGroup[group]; !ok {
			delete(groupRatio, group)
		}
	}
	groupQuotaTypes := map[string]string{}
	for group, quotaType := range ratio_setting.GetGroupQuotaTypesCopy(nil) {
		if _, ok := usableGroup[group]; ok {
			groupQuotaTypes[group] = quotaType
		}
	}

	c.Header("Cache-Control", "private, no-store")
	c.JSON(200, gin.H{
		"success":            true,
		"data":               pricing,
		"vendors":            model.GetVendors(),
		"group_ratio":        groupRatio,
		"group_quota_types":  groupQuotaTypes,
		"usable_group":       usableGroup,
		"supported_endpoint": model.GetSupportedEndpointMap(),
		"auto_groups":        slices.DeleteFunc(service.GetUserAutoGroup(group), operation_setting.IsBYOKGroup),
		"pricing_version":    "a42d372ccf0b5dd13ecf71203521f9d2",
	})
}

func ResetModelRatio(c *gin.Context) {
	defaultStr := ratio_setting.DefaultModelRatio2JSONString()
	err := model.UpdateOption("ModelRatio", defaultStr)
	if err != nil {
		c.JSON(200, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	err = ratio_setting.UpdateModelRatioByJSONString(defaultStr)
	if err != nil {
		c.JSON(200, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "重置模型倍率成功",
	})
}
