package controller

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ---- Shared types ----

type SubscriptionPlanDTO struct {
	Plan model.SubscriptionPlan `json:"plan"`
}

type BillingPreferenceRequest struct {
	BillingPreference string `json:"billing_preference"`
}

type SubscriptionBalancePayRequest struct {
	PlanId int `json:"plan_id"`
}

// quotaLimitsErrorMessage turns a limit validation error into the operator-facing
// reason for rejecting a plan create/update.
func quotaLimitsErrorMessage(err error) string {
	switch {
	case errors.Is(err, model.ErrSubscriptionQuotaLimitsTooMany):
		return "额度上限条目过多"
	case errors.Is(err, model.ErrSubscriptionQuotaLimitKeyTooBig):
		return "额度上限标识过长"
	case errors.Is(err, model.ErrSubscriptionQuotaLimitDuplicateKey):
		return "额度上限标识重复"
	case errors.Is(err, model.ErrSubscriptionQuotaLimitAmount):
		return "额度上限额度需大于0"
	case errors.Is(err, model.ErrSubscriptionQuotaLimitWindow):
		return "额度上限时间窗口不能为负数"
	case errors.Is(err, model.ErrSubscriptionQuotaLimitModels):
		return "额度上限模型配置无效"
	case errors.Is(err, model.ErrSubscriptionAllowedModelsInvalid):
		return "可用模型配置无效"
	default:
		return err.Error()
	}
}

// ---- User APIs ----

func GetSubscriptionPlans(c *gin.Context) {
	if !operation_setting.IsPaymentComplianceConfirmed() {
		common.ApiSuccess(c, []SubscriptionPlanDTO{})
		return
	}

	var plans []model.SubscriptionPlan
	if err := model.DB.Where("enabled = ?", true).Order("sort_order desc, id desc").Find(&plans).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	result := make([]SubscriptionPlanDTO, 0, len(plans))
	for _, p := range plans {
		p.NormalizeDefaults()
		result = append(result, SubscriptionPlanDTO{
			Plan: p,
		})
	}
	common.ApiSuccess(c, result)
}

func GetSubscriptionSelf(c *gin.Context) {
	userId := c.GetInt("id")
	settingMap, _ := model.GetUserSetting(userId, false)
	pref := common.NormalizeBillingPreference(settingMap.BillingPreference)

	// Get all subscriptions (including expired)
	allSubscriptions, err := model.GetAllUserSubscriptions(userId)
	if err != nil {
		allSubscriptions = []model.SubscriptionSummary{}
	}

	// Get active subscriptions for backward compatibility
	activeSubscriptions, err := model.GetAllActiveUserSubscriptions(userId)
	if err != nil {
		activeSubscriptions = []model.SubscriptionSummary{}
	}

	common.ApiSuccess(c, gin.H{
		"billing_preference": pref,
		"subscriptions":      activeSubscriptions, // all active subscriptions
		"all_subscriptions":  allSubscriptions,    // all subscriptions including expired
	})
}

func UpdateSubscriptionPreference(c *gin.Context) {
	userId := c.GetInt("id")
	var req BillingPreferenceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	pref := common.NormalizeBillingPreference(req.BillingPreference)

	user, err := model.GetUserById(userId, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	current := user.GetSetting()
	current.BillingPreference = pref
	if err := model.UpdateUserSetting(user.Id, current); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"billing_preference": pref})
}

func SubscriptionRequestBalancePay(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}

	userId := c.GetInt("id")
	var req SubscriptionBalancePayRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.PlanId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}

	if err := model.PurchaseSubscriptionWithBalance(userId, req.PlanId); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// ---- Admin APIs ----

func AdminListSubscriptionPlans(c *gin.Context) {
	var plans []model.SubscriptionPlan
	if err := model.DB.Order("sort_order desc, id desc").Find(&plans).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	result := make([]SubscriptionPlanDTO, 0, len(plans))
	for _, p := range plans {
		p.NormalizeDefaults()
		result = append(result, SubscriptionPlanDTO{
			Plan: p,
		})
	}
	common.ApiSuccess(c, result)
}

type AdminUpsertSubscriptionPlanRequest struct {
	Plan model.SubscriptionPlan `json:"plan"`
}

func AdminCreateSubscriptionPlan(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}

	var req AdminUpsertSubscriptionPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	req.Plan.Id = 0
	if strings.TrimSpace(req.Plan.Title) == "" {
		common.ApiErrorMsg(c, "套餐标题不能为空")
		return
	}
	if req.Plan.PriceAmount < 0 {
		common.ApiErrorMsg(c, "价格不能为负数")
		return
	}
	if req.Plan.PriceAmount > 9999 {
		common.ApiErrorMsg(c, "价格不能超过9999")
		return
	}
	if req.Plan.Currency == "" {
		req.Plan.Currency = "USD"
	}
	req.Plan.Currency = "USD"
	if req.Plan.AllowBalancePay == nil {
		req.Plan.AllowBalancePay = common.GetPointer(true)
	}
	if req.Plan.AllowWalletOverflow == nil {
		req.Plan.AllowWalletOverflow = common.GetPointer(true)
	}
	if req.Plan.ReportUsageToHarness == nil {
		req.Plan.ReportUsageToHarness = common.GetPointer(false)
	}
	if req.Plan.DurationUnit == "" {
		req.Plan.DurationUnit = model.SubscriptionDurationMonth
	}
	if req.Plan.DurationValue <= 0 && req.Plan.DurationUnit != model.SubscriptionDurationCustom {
		req.Plan.DurationValue = 1
	}
	if req.Plan.MaxPurchasePerUser < 0 {
		common.ApiErrorMsg(c, "购买上限不能为负数")
		return
	}
	if req.Plan.TotalAmount < 0 {
		common.ApiErrorMsg(c, "总额度不能为负数")
		return
	}
	req.Plan.UpgradeGroup = strings.TrimSpace(req.Plan.UpgradeGroup)
	if req.Plan.UpgradeGroup != "" {
		if _, ok := ratio_setting.GetGroupRatioCopy()[req.Plan.UpgradeGroup]; !ok {
			common.ApiErrorMsg(c, "升级分组不存在")
			return
		}
	}
	req.Plan.DowngradeGroup = strings.TrimSpace(req.Plan.DowngradeGroup)
	if req.Plan.DowngradeGroup != "" {
		if _, ok := ratio_setting.GetGroupRatioCopy()[req.Plan.DowngradeGroup]; !ok {
			common.ApiErrorMsg(c, "降级分组不存在")
			return
		}
	}
	req.Plan.QuotaResetPeriod = model.NormalizeResetPeriod(req.Plan.QuotaResetPeriod)
	if req.Plan.QuotaResetPeriod == model.SubscriptionResetCustom && req.Plan.QuotaResetCustomSeconds <= 0 {
		common.ApiErrorMsg(c, "自定义重置周期需大于0秒")
		return
	}
	quotaLimits, err := model.ValidateSubscriptionQuotaLimits(req.Plan.QuotaLimits)
	if err != nil {
		common.ApiErrorMsg(c, quotaLimitsErrorMessage(err))
		return
	}
	req.Plan.QuotaLimits = quotaLimits
	allowedModels, err := model.ValidateSubscriptionAllowedModels(req.Plan.AllowedModels)
	if err != nil {
		common.ApiErrorMsg(c, quotaLimitsErrorMessage(err))
		return
	}
	req.Plan.AllowedModels = allowedModels
	err = model.DB.Create(&req.Plan).Error
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.InvalidateSubscriptionPlanCache(req.Plan.Id)
	common.ApiSuccess(c, req.Plan)
}

func AdminUpdateSubscriptionPlan(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}

	id, _ := strconv.Atoi(c.Param("id"))
	if id <= 0 {
		common.ApiErrorMsg(c, "无效的ID")
		return
	}
	var req AdminUpsertSubscriptionPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if strings.TrimSpace(req.Plan.Title) == "" {
		common.ApiErrorMsg(c, "套餐标题不能为空")
		return
	}
	if req.Plan.PriceAmount < 0 {
		common.ApiErrorMsg(c, "价格不能为负数")
		return
	}
	if req.Plan.PriceAmount > 9999 {
		common.ApiErrorMsg(c, "价格不能超过9999")
		return
	}
	req.Plan.Id = id
	if req.Plan.Currency == "" {
		req.Plan.Currency = "USD"
	}
	req.Plan.Currency = "USD"
	if req.Plan.DurationUnit == "" {
		req.Plan.DurationUnit = model.SubscriptionDurationMonth
	}
	if req.Plan.DurationValue <= 0 && req.Plan.DurationUnit != model.SubscriptionDurationCustom {
		req.Plan.DurationValue = 1
	}
	if req.Plan.MaxPurchasePerUser < 0 {
		common.ApiErrorMsg(c, "购买上限不能为负数")
		return
	}
	if req.Plan.TotalAmount < 0 {
		common.ApiErrorMsg(c, "总额度不能为负数")
		return
	}
	req.Plan.UpgradeGroup = strings.TrimSpace(req.Plan.UpgradeGroup)
	if req.Plan.UpgradeGroup != "" {
		if _, ok := ratio_setting.GetGroupRatioCopy()[req.Plan.UpgradeGroup]; !ok {
			common.ApiErrorMsg(c, "升级分组不存在")
			return
		}
	}
	req.Plan.DowngradeGroup = strings.TrimSpace(req.Plan.DowngradeGroup)
	if req.Plan.DowngradeGroup != "" {
		if _, ok := ratio_setting.GetGroupRatioCopy()[req.Plan.DowngradeGroup]; !ok {
			common.ApiErrorMsg(c, "降级分组不存在")
			return
		}
	}
	req.Plan.QuotaResetPeriod = model.NormalizeResetPeriod(req.Plan.QuotaResetPeriod)
	if req.Plan.QuotaResetPeriod == model.SubscriptionResetCustom && req.Plan.QuotaResetCustomSeconds <= 0 {
		common.ApiErrorMsg(c, "自定义重置周期需大于0秒")
		return
	}
	quotaLimits, err := model.ValidateSubscriptionQuotaLimits(req.Plan.QuotaLimits)
	if err != nil {
		common.ApiErrorMsg(c, quotaLimitsErrorMessage(err))
		return
	}
	req.Plan.QuotaLimits = quotaLimits
	allowedModels, err := model.ValidateSubscriptionAllowedModels(req.Plan.AllowedModels)
	if err != nil {
		common.ApiErrorMsg(c, quotaLimitsErrorMessage(err))
		return
	}
	req.Plan.AllowedModels = allowedModels

	err = model.DB.Transaction(func(tx *gorm.DB) error {
		// update plan (allow zero values updates with map)
		updateMap := map[string]any{
			"title":                      req.Plan.Title,
			"subtitle":                   req.Plan.Subtitle,
			"price_amount":               req.Plan.PriceAmount,
			"currency":                   req.Plan.Currency,
			"duration_unit":              req.Plan.DurationUnit,
			"duration_value":             req.Plan.DurationValue,
			"custom_seconds":             req.Plan.CustomSeconds,
			"enabled":                    req.Plan.Enabled,
			"sort_order":                 req.Plan.SortOrder,
			"stripe_price_id":            req.Plan.StripePriceId,
			"creem_product_id":           req.Plan.CreemProductId,
			"waffo_pancake_product_id":   req.Plan.WaffoPancakeProductId,
			"max_purchase_per_user":      req.Plan.MaxPurchasePerUser,
			"total_amount":               req.Plan.TotalAmount,
			"upgrade_group":              req.Plan.UpgradeGroup,
			"downgrade_group":            req.Plan.DowngradeGroup,
			"quota_reset_period":         req.Plan.QuotaResetPeriod,
			"quota_reset_custom_seconds": req.Plan.QuotaResetCustomSeconds,
			"quota_limits":               req.Plan.QuotaLimits,
			"allowed_models":             req.Plan.AllowedModels,
			"updated_at":                 common.GetTimestamp(),
		}
		if req.Plan.AllowBalancePay != nil {
			updateMap["allow_balance_pay"] = *req.Plan.AllowBalancePay
		}
		if req.Plan.AllowWalletOverflow != nil {
			updateMap["allow_wallet_overflow"] = *req.Plan.AllowWalletOverflow
		}
		if req.Plan.ReportUsageToHarness != nil {
			updateMap["report_usage_to_harness"] = *req.Plan.ReportUsageToHarness
		}
		if err := tx.Model(&model.SubscriptionPlan{}).Where("id = ?", id).Updates(updateMap).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.InvalidateSubscriptionPlanCache(id)
	common.ApiSuccess(c, nil)
}

type AdminUpdateSubscriptionPlanStatusRequest struct {
	Enabled *bool `json:"enabled"`
}

func AdminUpdateSubscriptionPlanStatus(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}

	id, _ := strconv.Atoi(c.Param("id"))
	if id <= 0 {
		common.ApiErrorMsg(c, "无效的ID")
		return
	}
	var req AdminUpdateSubscriptionPlanStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if err := model.DB.Model(&model.SubscriptionPlan{}).Where("id = ?", id).Update("enabled", *req.Enabled).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	model.InvalidateSubscriptionPlanCache(id)
	common.ApiSuccess(c, nil)
}

type AdminBindSubscriptionRequest struct {
	UserId int    `json:"user_id"`
	PlanId int    `json:"plan_id"`
	Type   string `json:"type"`
}

func AdminBindSubscription(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}

	var req AdminBindSubscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.UserId <= 0 || req.PlanId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	subType, ok := model.NormalizeSubscriptionType(req.Type)
	if !ok {
		common.ApiErrorMsg(c, "订阅类型无效")
		return
	}
	msg, err := model.AdminBindSubscriptionWithType(req.UserId, req.PlanId, "", subType)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if msg != "" {
		common.ApiSuccess(c, gin.H{"message": msg})
		return
	}
	common.ApiSuccess(c, nil)
}

// ---- Admin: user subscription management ----

func AdminListUserSubscriptions(c *gin.Context) {
	userId, _ := strconv.Atoi(c.Param("id"))
	if userId <= 0 {
		common.ApiErrorMsg(c, "无效的用户ID")
		return
	}
	subs, err := model.GetAllUserSubscriptions(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, subs)
}

type AdminCreateUserSubscriptionRequest struct {
	PlanId int    `json:"plan_id"`
	Type   string `json:"type"`
}

type AdminResetSubscriptionRequest struct {
	PlanId            int      `json:"plan_id"`
	AdvanceResetTime  *bool    `json:"advance_reset_time"`
	ResetAmountUsed   *bool    `json:"reset_amount_used"`
	ResetCycleLimits  *bool    `json:"reset_cycle_limits"`
	ResetWindowLimits *bool    `json:"reset_window_limits"`
	LimitKeys         []string `json:"limit_keys"`
}

func resolveAdvanceResetTime(value *bool) bool {
	if value == nil {
		return true
	}
	return *value
}

// resolveSubscriptionResetScope builds the reset scope from an admin request.
// Every switch defaults to the historical behavior, so an old client that sends
// only advance_reset_time keeps resetting exactly what it used to.
func resolveSubscriptionResetScope(req *AdminResetSubscriptionRequest) model.SubscriptionResetScope {
	scope := model.DefaultSubscriptionResetScope(resolveAdvanceResetTime(req.AdvanceResetTime))
	if req.ResetAmountUsed != nil {
		scope.ResetAmountUsed = *req.ResetAmountUsed
	}
	if req.ResetCycleLimits != nil {
		scope.ResetCycleLimits = *req.ResetCycleLimits
	}
	if req.ResetWindowLimits != nil {
		scope.ResetWindowLimits = *req.ResetWindowLimits
	}
	scope.LimitKeys = req.LimitKeys
	return scope.Normalize()
}

// subscriptionResetScopeAudit renders the scope for audit and log entries.
func subscriptionResetScopeAudit(scope model.SubscriptionResetScope) map[string]any {
	params := map[string]any{
		"advance_reset_time":  scope.AdvanceResetTime,
		"reset_amount_used":   scope.ResetAmountUsed,
		"reset_cycle_limits":  scope.ResetCycleLimits,
		"reset_window_limits": scope.ResetWindowLimits,
	}
	if len(scope.LimitKeys) > 0 {
		params["limit_keys"] = scope.LimitKeys
	}
	return params
}

func recordSubscriptionResetUserLogs(c *gin.Context, result *model.SubscriptionResetResult, adminInfo *model.AuditAdminInfo) {
	if result == nil || result.ResetCount == 0 {
		return
	}
	content := fmt.Sprintf("管理员重置订阅套餐 %s（ID: %d）额度", result.PlanTitle, result.PlanId)
	for _, userId := range result.AffectedUserIds {
		model.RecordLogWithAdminInfo(userId, model.LogTypeManage, content, adminInfo, nil, c)
	}
}

// AdminCreateUserSubscription creates a new user subscription from a plan (no payment).
func AdminCreateUserSubscription(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}

	userId, _ := strconv.Atoi(c.Param("id"))
	if userId <= 0 {
		common.ApiErrorMsg(c, "无效的用户ID")
		return
	}
	var req AdminCreateUserSubscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.PlanId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	subType, ok := model.NormalizeSubscriptionType(req.Type)
	if !ok {
		common.ApiErrorMsg(c, "订阅类型无效")
		return
	}
	msg, err := model.AdminBindSubscriptionWithType(userId, req.PlanId, "", subType)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if msg != "" {
		common.ApiSuccess(c, gin.H{"message": msg})
		return
	}
	common.ApiSuccess(c, nil)
}

func AdminResetUserSubscriptionsByPlan(c *gin.Context) {
	userId, _ := strconv.Atoi(c.Param("id"))
	if userId <= 0 {
		common.ApiErrorMsg(c, "无效的用户ID")
		return
	}
	var req AdminResetSubscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if req.PlanId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	scope := resolveSubscriptionResetScope(&req)
	result, err := model.AdminResetUserSubscriptionsByPlan(userId, req.PlanId, scope)
	if err != nil {
		if errors.Is(err, model.ErrSubscriptionResetScopeEmpty) {
			common.ApiErrorMsg(c, "至少需要选择一项重置内容")
			return
		}
		common.ApiError(c, err)
		return
	}
	recordSubscriptionResetUserLogs(c, result, auditOperatorInfo(c))
	auditParams := map[string]any{
		"target_user_id": userId,
		"plan_id":        result.PlanId,
		"plan_title":     result.PlanTitle,
		"reset_count":    result.ResetCount,
		"user_count":     result.UserCount,
	}
	for key, value := range subscriptionResetScopeAudit(scope) {
		auditParams[key] = value
	}
	recordManageAuditFor(c, userId, "subscription.user_plan_reset", auditParams)
	common.ApiSuccess(c, result)
}

func AdminResetPlanSubscriptions(c *gin.Context) {
	planId, _ := strconv.Atoi(c.Param("id"))
	if planId <= 0 {
		common.ApiErrorMsg(c, "无效的ID")
		return
	}
	var req AdminResetSubscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	scope := resolveSubscriptionResetScope(&req)
	result, err := model.AdminResetPlanSubscriptions(planId, scope)
	if err != nil {
		if errors.Is(err, model.ErrSubscriptionResetScopeEmpty) {
			common.ApiErrorMsg(c, "至少需要选择一项重置内容")
			return
		}
		common.ApiError(c, err)
		return
	}
	recordSubscriptionResetUserLogs(c, result, auditOperatorInfo(c))
	common.SysLog(fmt.Sprintf("admin reset subscription plan %d quota: reset_count=%d user_count=%d advance_reset_time=%t reset_amount_used=%t reset_cycle_limits=%t reset_window_limits=%t",
		result.PlanId, result.ResetCount, result.UserCount, result.AdvanceResetTime,
		result.ResetAmountUsed, result.ResetCycleLimits, result.ResetWindowLimits))
	auditParams := map[string]any{
		"plan_id":     result.PlanId,
		"plan_title":  result.PlanTitle,
		"reset_count": result.ResetCount,
		"user_count":  result.UserCount,
	}
	for key, value := range subscriptionResetScopeAudit(scope) {
		auditParams[key] = value
	}
	recordManageAudit(c, "subscription.plan_reset", auditParams)
	common.ApiSuccess(c, result)
}

// AdminInvalidateUserSubscription cancels a user subscription immediately.
func AdminInvalidateUserSubscription(c *gin.Context) {
	subId, _ := strconv.Atoi(c.Param("id"))
	if subId <= 0 {
		common.ApiErrorMsg(c, "无效的订阅ID")
		return
	}
	msg, err := model.AdminInvalidateUserSubscription(subId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if msg != "" {
		common.ApiSuccess(c, gin.H{"message": msg})
		return
	}
	common.ApiSuccess(c, nil)
}

// AdminUpdateUserSubscriptionType changes whether a user subscription is paid
// or free.
func AdminUpdateUserSubscriptionType(c *gin.Context) {
	subId, _ := strconv.Atoi(c.Param("id"))
	if subId <= 0 {
		common.ApiErrorMsg(c, "无效的订阅ID")
		return
	}
	var req struct {
		Type string `json:"type"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	subType, ok := model.NormalizeSubscriptionType(req.Type)
	if !ok || subType == "" {
		common.ApiErrorMsg(c, "订阅类型无效")
		return
	}
	previous, err := model.AdminUpdateUserSubscriptionType(subId, subType)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "subscription.type_update", map[string]any{
		"subscription_id": subId,
		"from":            previous,
		"to":              subType,
	})
	common.ApiSuccess(c, nil)
}

// AdminDeleteUserSubscription hard-deletes a user subscription.
func AdminDeleteUserSubscription(c *gin.Context) {
	subId, _ := strconv.Atoi(c.Param("id"))
	if subId <= 0 {
		common.ApiErrorMsg(c, "无效的订阅ID")
		return
	}
	msg, err := model.AdminDeleteUserSubscription(subId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if msg != "" {
		common.ApiSuccess(c, gin.H{"message": msg})
		return
	}
	common.ApiSuccess(c, nil)
}

// ---------------------------------------------------------------------------
// Cross-user subscription management (admin)
// ---------------------------------------------------------------------------

// AdminListSubscriptions lists subscriptions across every user so an
// administrator can manage them in bulk instead of opening one user at a time.
// Filters are optional query parameters; rows carry the owner's username and the
// plan title plus that subscription's quota-limit counters.
func AdminListSubscriptions(c *gin.Context) {
	filter := model.UserSubscriptionListFilter{
		Status:     strings.TrimSpace(c.Query("status")),
		Keyword:    strings.TrimSpace(c.Query("keyword")),
		ActiveOnly: strings.EqualFold(strings.TrimSpace(c.Query("active_only")), "true"),
		SortBy:     strings.TrimSpace(c.Query("sort_by")),
		SortOrder:  strings.TrimSpace(c.Query("sort_order")),
	}
	if userId, err := strconv.Atoi(c.Query("user_id")); err == nil {
		filter.UserId = userId
	}
	if planId, err := strconv.Atoi(c.Query("plan_id")); err == nil {
		filter.PlanId = planId
	}
	if subType, ok := model.NormalizeSubscriptionType(c.Query("type")); ok {
		filter.Type = subType
	}

	pageInfo := common.GetPageQuery(c)
	items, total, err := model.ListUserSubscriptions(filter, pageInfo)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}

type AdminBatchSubscriptionIdsRequest struct {
	Ids []int `json:"ids"`
}

type AdminBatchGrantSubscriptionRequest struct {
	UserIds []int  `json:"user_ids"`
	PlanId  int    `json:"plan_id"`
	Type    string `json:"type"`
}

type AdminBatchResetSubscriptionRequest struct {
	Ids               []int    `json:"ids"`
	AdvanceResetTime  *bool    `json:"advance_reset_time"`
	ResetAmountUsed   *bool    `json:"reset_amount_used"`
	ResetCycleLimits  *bool    `json:"reset_cycle_limits"`
	ResetWindowLimits *bool    `json:"reset_window_limits"`
	LimitKeys         []string `json:"limit_keys"`
}

// subscriptionBatchAuditMaxIds bounds how many target ids an audit entry lists.
// Counts alone are not enough to reconstruct a destructive batch afterwards, and
// the id list is what lets an operator tell exactly which subscriptions were
// touched; the bound keeps a 500-entry batch from writing an unbounded payload.
// Same shape as tokenBatchAuditParams.
const subscriptionBatchAuditMaxIds = 100

// respondSubscriptionBatch renders a batch result and records its audit entry.
func respondSubscriptionBatch(c *gin.Context, action string, result *model.SubscriptionBatchResult, ids []int, extraAudit map[string]any) {
	params := map[string]any{
		"requested": result.Requested,
		"succeeded": result.Succeeded,
		"failed":    result.Failed,
	}
	if len(ids) > 0 {
		params["requested_subscription_ids"] = append([]int{}, ids[:min(len(ids), subscriptionBatchAuditMaxIds)]...)
		if len(ids) > subscriptionBatchAuditMaxIds {
			params["requested_subscription_ids_truncated"] = true
		}
	}
	for key, value := range extraAudit {
		params[key] = value
	}
	recordManageAudit(c, action, params)
	common.ApiSuccess(c, result)
}

func AdminBatchInvalidateSubscriptions(c *gin.Context) {
	var req AdminBatchSubscriptionIdsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	result, err := model.BatchInvalidateUserSubscriptions(req.Ids)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	respondSubscriptionBatch(c, "subscription.batch_invalidate", result, req.Ids, nil)
}

func AdminBatchDeleteSubscriptions(c *gin.Context) {
	var req AdminBatchSubscriptionIdsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	result, err := model.BatchDeleteUserSubscriptions(req.Ids)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	respondSubscriptionBatch(c, "subscription.batch_delete", result, req.Ids, nil)
}

func AdminBatchResetSubscriptions(c *gin.Context) {
	var req AdminBatchResetSubscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	resetReq := AdminResetSubscriptionRequest{
		AdvanceResetTime:  req.AdvanceResetTime,
		ResetAmountUsed:   req.ResetAmountUsed,
		ResetCycleLimits:  req.ResetCycleLimits,
		ResetWindowLimits: req.ResetWindowLimits,
		LimitKeys:         req.LimitKeys,
	}
	scope := resolveSubscriptionResetScope(&resetReq)
	result, err := model.BatchResetUserSubscriptions(req.Ids, scope)
	if err != nil {
		if errors.Is(err, model.ErrSubscriptionResetScopeEmpty) {
			common.ApiErrorMsg(c, "至少需要选择一项重置内容")
			return
		}
		common.ApiError(c, err)
		return
	}
	respondSubscriptionBatch(c, "subscription.batch_reset", result, req.Ids, subscriptionResetScopeAudit(scope))
}

// AdminBatchGrantSubscription grants one plan to many users. It carries the same
// payment-compliance gate as AdminCreateUserSubscription: granting an existing
// plan hands out paid entitlements, and an operator who has not confirmed
// compliance must not be able to do that in bulk either.
func AdminBatchGrantSubscription(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}

	var req AdminBatchGrantSubscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.PlanId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	subType, ok := model.NormalizeSubscriptionType(req.Type)
	if !ok {
		common.ApiErrorMsg(c, "订阅类型无效")
		return
	}
	result, err := model.BatchGrantSubscriptionToUsersWithType(req.UserIds, req.PlanId, subType)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	respondSubscriptionBatch(c, "subscription.batch_grant", result, req.UserIds, map[string]any{
		"plan_id":  req.PlanId,
		"sub_type": subType,
	})
}
