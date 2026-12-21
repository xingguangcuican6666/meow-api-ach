package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetStatusReturnsEffectiveOIDCDisplayName(t *testing.T) {
	settings := system_setting.GetOIDCSettings()
	originalDisplayName := settings.DisplayName
	originalOptionMap := common.OptionMap
	t.Cleanup(func() {
		settings.DisplayName = originalDisplayName
		common.OptionMap = originalOptionMap
	})
	common.OptionMap = map[string]string{}

	tests := []struct {
		name        string
		displayName string
		want        string
	}{
		{
			name:        "custom name is trimmed",
			displayName: "  Acme SSO  ",
			want:        "Acme SSO",
		},
		{
			name:        "whitespace-only name falls back",
			displayName: "   ",
			want:        "OIDC",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings.DisplayName = tt.displayName
			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)

			GetStatus(context)

			var payload struct {
				Success bool           `json:"success"`
				Data    map[string]any `json:"data"`
			}
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
			require.True(t, payload.Success)
			assert.Equal(t, tt.want, payload.Data["oidc_display_name"])
		})
	}
}

func TestLegalDocumentsFollowTemplateAndLanguage(t *testing.T) {
	settings := system_setting.GetLegalSettings()
	original := *settings
	t.Cleanup(func() { *settings = original })

	settings.UserAgreement = ""
	settings.PrivacyPolicy = ""
	settings.AgreementTemplateEnabled = true
	settings.PrivacyPolicyTemplateEnabled = false
	settings.EntityName = "MeowArch Inc."
	settings.ContactEmail = "legal@meowarch.example"

	// Status advertises the template even when the stored document is empty.
	statusResponse := httptest.NewRecorder()
	statusContext, _ := gin.CreateTestContext(statusResponse)
	statusContext.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)
	GetStatus(statusContext)
	var status struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(statusResponse.Body.Bytes(), &status))
	assert.Equal(t, true, status.Data["user_agreement_enabled"])
	assert.Equal(t, false, status.Data["privacy_policy_enabled"])
	legalVersions, ok := status.Data["legal_versions"].(map[string]any)
	require.True(t, ok, "status publishes the legal version snapshot")
	agreementView := legalVersions["agreement"].(map[string]any)
	assert.Equal(t, true, agreementView["enabled"])
	assert.Equal(t, settings.AgreementVersion(), agreementView["version"])
	privacyView := legalVersions["privacy"].(map[string]any)
	assert.Equal(t, false, privacyView["enabled"])
	assert.Equal(t, "", privacyView["version"])

	request := func(path, acceptLanguage string) (*httptest.ResponseRecorder, string) {
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(http.MethodGet, path, nil)
		context.Request.Header.Set("Accept-Language", acceptLanguage)
		if path == "/api/user-agreement" {
			GetUserAgreement(context)
		} else {
			GetPrivacyPolicy(context)
		}
		var payload publicContentResponse
		if response.Code == http.StatusOK {
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
		}
		return response, payload.Data
	}

	response, english := request("/api/user-agreement", "en-US,en;q=0.9")
	assert.Equal(t, http.StatusOK, response.Code)
	assert.Contains(t, response.Header().Get("Vary"), "Accept-Language")
	assert.Contains(t, english, "MeowArch Inc.")
	assert.Contains(t, english, "legal@meowarch.example")

	_, chinese := request("/api/user-agreement", "zh-CN")
	assert.Contains(t, chinese, "MeowArch Inc.")
	assert.NotEqual(t, english, chinese)

	// A disabled document stays empty regardless of language.
	privacyResponse, privacy := request("/api/privacy-policy", "zh-CN")
	assert.Equal(t, http.StatusOK, privacyResponse.Code)
	assert.Empty(t, privacy)

	// Changing the entity changes the ETag so caches pick up the new text.
	settings.EntityName = "Another Entity LLC"
	_, updated := request("/api/user-agreement", "en")
	assert.Contains(t, updated, "Another Entity LLC")
	assert.NotEqual(t, english, updated)

	// The published version tracks the changed content.
	require.NoError(t, common.Unmarshal(statusResponse.Body.Bytes(), &status))
	updatedStatusResponse := httptest.NewRecorder()
	updatedStatusContext, _ := gin.CreateTestContext(updatedStatusResponse)
	updatedStatusContext.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)
	GetStatus(updatedStatusContext)
	var updatedStatus struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(updatedStatusResponse.Body.Bytes(), &updatedStatus))
	updatedAgreement := updatedStatus.Data["legal_versions"].(map[string]any)["agreement"].(map[string]any)
	assert.NotEqual(t, agreementView["version"], updatedAgreement["version"])
}
