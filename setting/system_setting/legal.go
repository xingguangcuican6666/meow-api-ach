package system_setting

import (
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/setting/config"
)

// LegalSettings holds the administrator-provided user agreement and privacy
// policy plus the optional built-in templates.
type LegalSettings struct {
	UserAgreement string `json:"user_agreement"`
	PrivacyPolicy string `json:"privacy_policy"`

	// AgreementTemplateEnabled and PrivacyPolicyTemplateEnabled put the
	// built-in template below the administrator's own document, so users get a
	// usable policy as soon as the entity details are filled in.
	AgreementTemplateEnabled     bool `json:"agreement_template_enabled"`
	PrivacyPolicyTemplateEnabled bool `json:"privacy_policy_template_enabled"`

	// EntityName and ContactEmail fill the template placeholders.
	EntityName   string `json:"entity_name"`
	ContactEmail string `json:"contact_email"`
}

var defaultLegalSettings = LegalSettings{
	UserAgreement: "",
	PrivacyPolicy: "",
}

func init() {
	config.GlobalConfig.Register("legal", &defaultLegalSettings)
}

func GetLegalSettings() *LegalSettings {
	return &defaultLegalSettings
}

// UserAgreementEnabled reports whether the user agreement should be shown,
// either because content was provided or because its template is enabled.
func (s *LegalSettings) UserAgreementEnabled() bool {
	return strings.TrimSpace(s.UserAgreement) != "" || s.AgreementTemplateEnabled
}

// PrivacyPolicyEnabled reports whether the privacy policy should be shown.
func (s *LegalSettings) PrivacyPolicyEnabled() bool {
	return strings.TrimSpace(s.PrivacyPolicy) != "" || s.PrivacyPolicyTemplateEnabled
}

// EffectiveUserAgreement returns the document users should read in lang.
// Without its template it is the raw administrator content; with it enabled,
// the stored document comes first and the built-in text is appended.
func (s *LegalSettings) EffectiveUserAgreement(lang string) string {
	if !s.AgreementTemplateEnabled {
		return s.UserAgreement
	}
	agreement, _ := s.TemplateDefaults(lang)
	return composeLegalDocument(strings.TrimSpace(s.UserAgreement), agreement)
}

// EffectivePrivacyPolicy is EffectiveUserAgreement's counterpart.
func (s *LegalSettings) EffectivePrivacyPolicy(lang string) string {
	if !s.PrivacyPolicyTemplateEnabled {
		return s.PrivacyPolicy
	}
	_, privacy := s.TemplateDefaults(lang)
	return composeLegalDocument(strings.TrimSpace(s.PrivacyPolicy), privacy)
}

// TemplateDefaults returns the built-in template text for lang with the
// placeholders already substituted. Languages without built-in text read the
// English template.
func (s *LegalSettings) TemplateDefaults(lang string) (string, string) {
	agreement, privacy := builtinLegalTemplates(languageFamily(lang))
	return s.fillPlaceholders(agreement), s.fillPlaceholders(privacy)
}

func (s *LegalSettings) fillPlaceholders(template string) string {
	if template == "" {
		return ""
	}
	entity := strings.TrimSpace(s.EntityName)
	if entity == "" {
		entity = "the service operator"
	}
	contact := strings.TrimSpace(s.ContactEmail)
	if contact == "" {
		contact = "support@example.com"
	}
	replacer := strings.NewReplacer(
		"{{entity}}", entity,
		"{{contact_email}}", contact,
	)
	return strings.TrimSpace(replacer.Replace(template))
}

// languageFamily maps a browser or interface language code onto the template
// language we render: `zh-TW` / `zhTW` / `zh-Hant` become `zh-TW`, every other
// Chinese tag becomes `zh-CN`, and other languages keep their primary subtag.
func languageFamily(lang string) string {
	normalized := strings.ToLower(strings.TrimSpace(lang))
	normalized = strings.ReplaceAll(normalized, "_", "-")
	switch {
	case normalized == "":
		return "en"
	case normalized == "zhtw", normalized == "zh-tw", normalized == "zh-hk",
		normalized == "zh-mo", strings.HasPrefix(normalized, "zh-hant"):
		return "zh-TW"
	case normalized == "zhcn", strings.HasPrefix(normalized, "zh"):
		return "zh-CN"
	}
	if base, _, ok := strings.Cut(normalized, "-"); ok {
		return base
	}
	return normalized
}

// BuiltinLegalLanguages lists the languages with built-in template text.
func BuiltinLegalLanguages() []string {
	return []string{"en", "zh-CN", "zh-TW"}
}

// composeLegalDocument keeps the administrator's document first and appends
// the template below it, separated by a horizontal rule.
func composeLegalDocument(base string, template string) string {
	switch {
	case template == "":
		return base
	case base == "":
		return template
	default:
		return fmt.Sprintf("%s\n\n---\n\n%s", base, template)
	}
}
