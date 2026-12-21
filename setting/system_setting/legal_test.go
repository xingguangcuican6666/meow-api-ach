package system_setting

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/config"
)

func TestLegalSettingsEffectiveDocuments(t *testing.T) {
	settings := &LegalSettings{
		EntityName:   "  MeowArch Inc.  ",
		ContactEmail: "privacy@meowarch.example",
	}
	assert.False(t, settings.UserAgreementEnabled())
	assert.False(t, settings.PrivacyPolicyEnabled())
	assert.Empty(t, settings.EffectiveUserAgreement("zh-CN"))

	settings.AgreementTemplateEnabled = true
	assert.True(t, settings.UserAgreementEnabled())
	assert.False(t, settings.PrivacyPolicyEnabled())

	agreement := settings.EffectiveUserAgreement("zh-CN")
	assert.Contains(t, agreement, "MeowArch Inc.")
	assert.Contains(t, agreement, "privacy@meowarch.example")
	assert.NotContains(t, agreement, "{{entity}}")
	assert.NotContains(t, agreement, "{{contact_email}}")

	english := settings.EffectiveUserAgreement("fr")
	assert.Contains(t, english, "MeowArch Inc.")
	assert.NotEqual(t, agreement, english)

	traditional := settings.EffectiveUserAgreement("zh-TW")
	assert.Contains(t, traditional, "條款")
	assert.NotEqual(t, agreement, traditional)

	settings.PrivacyPolicyTemplateEnabled = true
	assert.True(t, settings.PrivacyPolicyEnabled())
	assert.Contains(t, settings.EffectivePrivacyPolicy("en"), "MeowArch Inc.")
}

func TestLegalSettingsPlacesCustomContentBeforeTemplate(t *testing.T) {
	settings := &LegalSettings{
		UserAgreement:                "Custom clause",
		PrivacyPolicy:                "",
		AgreementTemplateEnabled:     true,
		PrivacyPolicyTemplateEnabled: true,
	}
	agreement := settings.EffectiveUserAgreement("en")
	assert.True(t, strings.HasPrefix(agreement, "Custom clause\n\n---\n\n"))
	assert.Contains(t, agreement, "## Accounts")

	privacy := settings.EffectivePrivacyPolicy("en")
	assert.False(t, strings.HasPrefix(privacy, "---"))
	assert.Contains(t, privacy, "## Scope")
}

func TestLegalSettingsWithoutTemplateReturnsRawContent(t *testing.T) {
	settings := &LegalSettings{
		UserAgreement: "https://example.com/terms",
		EntityName:    "MeowArch Inc.",
	}
	assert.Equal(t, "https://example.com/terms", settings.EffectiveUserAgreement("zh-CN"))
	_, privacy := settings.TemplateDefaults("zh-CN")
	assert.Contains(t, privacy, "MeowArch Inc.")
}

func TestLegalSettingsFallbackPlaceholders(t *testing.T) {
	settings := &LegalSettings{}
	_, privacy := settings.TemplateDefaults("en")
	assert.Contains(t, privacy, "the service operator")
	assert.Contains(t, privacy, "support@example.com")
}

func TestLegalSettingsPersistenceRoundTrip(t *testing.T) {
	settings := &LegalSettings{
		UserAgreement:            "Custom clause",
		AgreementTemplateEnabled: true,
		EntityName:               "MeowArch Inc.",
		ContactEmail:             "privacy@meowarch.example",
	}
	manager := config.NewConfigManager()
	manager.Register("legal", settings)

	saved := make(map[string]string)
	require.NoError(t, manager.SaveToDB(func(key, value string) error {
		saved[key] = value
		return nil
	}))
	assert.Equal(t, "true", saved["legal.agreement_template_enabled"])
	assert.Equal(t, "MeowArch Inc.", saved["legal.entity_name"])

	settings.AgreementTemplateEnabled = false
	settings.EntityName = ""
	require.NoError(t, manager.LoadFromDB(saved))
	assert.True(t, settings.AgreementTemplateEnabled)
	assert.Equal(t, "MeowArch Inc.", settings.EntityName)
	assert.Contains(t, settings.EffectiveUserAgreement("en"), "Custom clause")
}

func TestLegalSettingsVersionFollowsEffectiveContent(t *testing.T) {
	settings := &LegalSettings{}
	assert.Empty(t, settings.AgreementVersion(), "a disabled document carries no version")
	assert.Empty(t, settings.PrivacyVersion())

	settings.AgreementTemplateEnabled = true
	settings.EntityName = "MeowArch Inc."
	base := settings.AgreementVersion()
	require.NotEmpty(t, base)

	// Placeholder changes flow into the template and therefore the version.
	settings.EntityName = "MeowArch LLC"
	assert.NotEqual(t, base, settings.AgreementVersion())

	// Template contents and custom text both change the version.
	beforeTemplate := settings.AgreementVersion()
	settings.AgreementTemplateEnabled = false
	settings.UserAgreement = "raw agreement"
	assert.NotEqual(t, beforeTemplate, settings.AgreementVersion())
	settings.UserAgreement = "raw agreement v2"
	assert.NotEqual(t, "raw agreement", settings.UserAgreement)
	assert.NotEmpty(t, settings.AgreementVersion())
}

func TestLegalSettingsConsentRecords(t *testing.T) {
	settings := &LegalSettings{AgreementTemplateEnabled: true, EntityName: "MeowArch Inc."}
	published := dto.UserSetting{}
	require.True(t, settings.ConsentRequired(published), "no record yet means consent is owed")

	accepted, changed := settings.AcceptVersionRecords(published, 1700000000)
	require.True(t, changed)
	assert.Equal(t, settings.AgreementVersion(), accepted.LegalAgreementVersion)
	assert.Empty(t, accepted.LegalPrivacyVersion, "a disabled document is not recorded")
	assert.Equal(t, int64(1700000000), accepted.LegalAcceptedAt)
	assert.False(t, settings.ConsentRequired(accepted))

	// Accepting again without a new document is a no-op.
	_, changed = settings.AcceptVersionRecords(accepted, 1700001000)
	assert.False(t, changed)
	assert.Equal(t, int64(1700000000), accepted.LegalAcceptedAt)

	// A published change invalidates earlier consent.
	settings.EntityName = "MeowArch LLC"
	assert.True(t, settings.ConsentRequired(accepted))
	updated, changed := settings.AcceptVersionRecords(accepted, 1700002000)
	require.True(t, changed)
	assert.Equal(t, settings.AgreementVersion(), updated.LegalAgreementVersion)
	assert.Equal(t, int64(1700002000), updated.LegalAcceptedAt)

	// Disabling the document removes the consent requirement.
	settings.AgreementTemplateEnabled = false
	assert.False(t, settings.ConsentRequired(dto.UserSetting{}))

	snapshot := settings.Snapshot()
	assert.False(t, snapshot.Agreement.Enabled)
	assert.Empty(t, snapshot.Agreement.Version)
}
