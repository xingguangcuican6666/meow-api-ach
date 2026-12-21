package controller

import (
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// normalizeQuotaAdjustType validates the optional quota bucket selector of a
// manual quota adjustment. An empty value keeps the default (free bucket on
// grant, free-first on deduction).
func normalizeQuotaAdjustType(value string) (string, bool) {
	switch strings.TrimSpace(value) {
	case "":
		return "", true
	case model.UserQuotaPaid:
		return model.UserQuotaPaid, true
	case model.UserQuotaFree:
		return model.UserQuotaFree, true
	default:
		return "", false
	}
}

func manageUserQuota(c *gin.Context, req ManageRequest) {
	action := "generic"
	quotaType, quotaTypeOK := normalizeQuotaAdjustType(req.QuotaType)
	params := model.AuditFields{
		"target_user_id":  req.Id,
		"mode":            req.Mode,
		"requested_quota": req.Value,
	}
	if quotaType != "" {
		params["quota_type"] = quotaType
	}
	switch req.Mode {
	case "add":
		action = "user.quota_add"
	case "subtract":
		action = "user.quota_subtract"
	case "override":
		action = "user.quota_override"
	default:
		params["action"] = "add_quota"
		params["method"] = c.Request.Method
		params["route"] = c.FullPath()
	}
	success := false
	defer func() {
		content := auditContentEN(action, params)
		if !success {
			// Failed requests have no committed balance changes to render.
			content = "Failed user quota adjustment"
		}
		model.RecordOperationAuditLog(c.GetInt("id"), c.GetInt("role"), content, c.ClientIP(), action, params,
			auditOperatorInfo(c), &model.AuditRequestInfo{
				Method: c.Request.Method, Route: c.FullPath(), Status: c.Writer.Status(), Success: success,
			}, c)
		markAuditLogged(c)
	}()

	var adjustment *model.UserQuotaAdjustment
	var err error
	if !quotaTypeOK {
		err = model.ErrInvalidUserQuotaAdjustment
	} else {
		adjustment, err = model.AdjustUserQuotaByKind(req.Id, c.GetInt("role"), req.Mode, req.Value, quotaType)
	}
	if err != nil {
		switch {
		case errors.Is(err, model.ErrInvalidUserQuotaAdjustment):
			params["failure_reason"] = "invalid_parameters"
			if (req.Mode == "add" || req.Mode == "subtract") && req.Value <= 0 {
				common.ApiErrorI18n(c, i18n.MsgUserQuotaChangeZero)
			} else {
				common.ApiErrorI18n(c, i18n.MsgInvalidParams)
			}
		case errors.Is(err, model.ErrUserQuotaPermission):
			params["failure_reason"] = "permission_denied"
			common.ApiErrorI18n(c, i18n.MsgUserNoPermissionHigherLevel)
		case errors.Is(err, gorm.ErrRecordNotFound):
			params["failure_reason"] = "target_not_found"
			common.ApiErrorI18n(c, i18n.MsgUserNotExists)
		case errors.Is(err, model.ErrWalletQuotaLimitExceeded):
			params["failure_reason"] = "quota_limit_exceeded"
			common.ApiError(c, err)
		default:
			params["failure_reason"] = "database_error"
			common.ApiError(c, err)
		}
		return
	}

	params["target_username"] = adjustment.Username
	params["from"] = adjustment.Before
	params["to"] = adjustment.After
	if req.Mode != "override" {
		params["quota"] = req.Value
	}
	success = true
	operation := model.AuditOperation{Action: action, Params: params}
	model.RecordLogWithAdminInfo(adjustment.UserID, model.LogTypeTopup,
		auditContentEN(action, params), auditOperatorInfo(c), &operation, c)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}

type BatchManageUserQuotaRequest struct {
	UserIds   []int  `json:"user_ids"`
	Mode      string `json:"mode"`
	Value     int    `json:"value"`
	QuotaType string `json:"quota_type"`
}

// BatchManageUserQuota adjusts the same mode, bucket and amount for every
// selected user. Each user is applied independently, matching the batch
// subscription grant: successes stick even when some targets fail.
func BatchManageUserQuota(c *gin.Context) {
	var req BatchManageUserQuotaRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	action := "user.batch_quota_adjust"
	quotaType, quotaTypeOK := normalizeQuotaAdjustType(req.QuotaType)
	params := model.AuditFields{
		"mode":            req.Mode,
		"requested_quota": req.Value,
		"requested":       len(req.UserIds),
	}
	if quotaType != "" {
		params["quota_type"] = quotaType
	}
	paramUserIDs := req.UserIds
	if len(paramUserIDs) > 100 {
		paramUserIDs = paramUserIDs[:100]
		params["requested_user_ids_truncated"] = true
	}
	params["requested_user_ids"] = append([]int{}, paramUserIDs...)

	switch req.Mode {
	case "add", "subtract", "override":
	default:
		params["failure_reason"] = "invalid_parameters"
		recordManageAudit(c, action, params)
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if !quotaTypeOK || (req.Mode != "override" && req.Value <= 0) || req.Value > common.MaxWalletQuota || req.Value < -common.MaxWalletQuota {
		params["failure_reason"] = "invalid_parameters"
		recordManageAudit(c, action, params)
		if (req.Mode == "add" || req.Mode == "subtract") && req.Value <= 0 {
			common.ApiErrorI18n(c, i18n.MsgUserQuotaChangeZero)
		} else {
			common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		}
		return
	}

	result, err := model.BatchAdjustUserQuota(req.UserIds, c.GetInt("role"), req.Mode, req.Value, quotaType)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrUserQuotaBatchEmpty), errors.Is(err, model.ErrUserQuotaBatchTooLarge):
			params["failure_reason"] = "invalid_parameters"
			recordManageAudit(c, action, params)
			common.ApiError(c, err)
		default:
			params["failure_reason"] = "database_error"
			recordManageAudit(c, action, params)
			common.ApiError(c, err)
		}
		return
	}

	// One balance log per user keeps each account's ledger consistent with
	// the single-user adjustment path.
	for _, item := range result.Items {
		if !item.Ok {
			continue
		}
		itemParams := model.AuditFields{
			"target_user_id":  item.UserId,
			"target_username": item.Username,
			"mode":            req.Mode,
			"requested_quota": req.Value,
			"from":            item.Before,
			"to":              item.After,
			"batch":           true,
		}
		if req.Mode != "override" {
			itemParams["quota"] = req.Value
		}
		if quotaType != "" {
			itemParams["quota_type"] = quotaType
		}
		logContent := auditContentEN("user.quota_"+req.Mode, itemParams)
		operation := model.AuditOperation{Action: "user.quota_" + req.Mode, Params: itemParams}
		model.RecordLogWithAdminInfo(item.UserId, model.LogTypeTopup, logContent, auditOperatorInfo(c), &operation, c)
	}

	params["succeeded"] = result.Succeeded
	params["failed"] = result.Failed
	recordManageAudit(c, action, params)
	common.ApiSuccess(c, result)
}
