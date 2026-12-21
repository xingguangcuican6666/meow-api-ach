package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
)

// legalConsentRequired reports whether a user still owes consent for the
// published legal documents. Administrators and the root user are never
// asked, so they never see the dialog and never get blocked.
func legalConsentRequired(role int, setting dto.UserSetting) bool {
	if role >= common.RoleAdminUser {
		return false
	}
	return system_setting.GetLegalSettings().ConsentRequired(setting)
}

// AcceptLegalAgreement records that the current user accepted the legal
// documents published right now. The versions are always taken from the
// server-side settings: a client cannot claim consent for an older text.
func AcceptLegalAgreement(c *gin.Context) {
	userId := c.GetInt("id")
	user, err := model.GetUserById(userId, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	setting := user.GetSetting()
	updated, changed := system_setting.GetLegalSettings().AcceptVersionRecords(setting, common.GetTimestamp())
	success := false
	defer func() {
		recordUserSecurityAudit(c, userId, "user.legal_accept", map[string]any{
			"agreement_version": updated.LegalAgreementVersion,
			"privacy_version":   updated.LegalPrivacyVersion,
			"accepted_at":       updated.LegalAcceptedAt,
			"success":           success,
		})
	}()
	if changed {
		if err := model.UpdateUserSetting(userId, updated); err != nil {
			common.ApiErrorI18n(c, i18n.MsgUpdateFailed)
			return
		}
	}
	success = true
	common.ApiSuccess(c, gin.H{
		"agreement_version": updated.LegalAgreementVersion,
		"privacy_version":   updated.LegalPrivacyVersion,
		"accepted_at":       updated.LegalAcceptedAt,
		"consent_required":  system_setting.GetLegalSettings().ConsentRequired(updated),
	})
}
