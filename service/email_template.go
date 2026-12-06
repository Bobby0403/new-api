package service

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

type EmailTemplateSceneInfo struct {
	ID       string `json:"id"`
	Category string `json:"category"`
}

type EmailTemplateVariableInfo struct {
	Name        string `json:"name"`
	Placeholder string `json:"placeholder"`
}

func EmailTemplateScenes() []EmailTemplateSceneInfo {
	return []EmailTemplateSceneInfo{
		{ID: "verification", Category: "account"},
		{ID: "password_reset", Category: "account"},
		{ID: "email_binding_new", Category: "account"},
		{ID: "email_binding_old", Category: "account"},
		{ID: "security_notice", Category: "account"},
		{ID: "quota_low", Category: "quota"},
		{ID: "subscription_quota_low", Category: "quota"},
		{ID: "channel_disabled", Category: "channel"},
		{ID: "channel_enabled", Category: "channel"},
		{ID: "channel_test_completed", Category: "channel"},
		{ID: "channel_upstream_update", Category: "channel"},
		{ID: "channel_plugin_scheduled", Category: "channel"},
	}
}

func EmailTemplateVariables() []EmailTemplateVariableInfo {
	return []EmailTemplateVariableInfo{
		{Name: "SystemName", Placeholder: "{{.SystemName}}"},
		{Name: "LogoURL", Placeholder: "{{.LogoURL}}"},
		{Name: "Title", Placeholder: "{{.Title}}"},
		{Name: "Body", Placeholder: "{{.Body}}"},
		{Name: "Footer", Placeholder: "{{.Footer}}"},
		{Name: "Year", Placeholder: "{{.Year}}"},
		{Name: "ServerAddress", Placeholder: "{{.ServerAddress}}"},
	}
}

func NormalizeEmailTemplateLang(lang string) string {
	trimmed := strings.TrimSpace(lang)
	if trimmed == "" {
		trimmed = strings.TrimSpace(common.DefaultLanguage)
	}
	lower := strings.ToLower(strings.ReplaceAll(trimmed, "_", "-"))
	switch {
	case lower == "zh-tw" || lower == "zhtw" || lower == "zh-hk" || lower == "zh-hant":
		return i18n.LangZhTW
	case strings.HasPrefix(lower, "zh"):
		return i18n.LangZhCN
	case strings.HasPrefix(lower, "en"):
		return i18n.LangEn
	default:
		return i18n.DefaultLang
	}
}

func ResolveEmailLogoURL() string {
	return ResolveEmailLogoURLWithBase(system_setting.ServerAddress)
}

func ResolveEmailLogoURLWithBase(baseURL string) string {
	logo := strings.TrimSpace(common.Logo)
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = strings.TrimRight(strings.TrimSpace(system_setting.ServerAddress), "/")
	}
	if logo != "" {
		lower := strings.ToLower(logo)
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "data:image/") {
			return logo
		}
		if strings.HasPrefix(logo, "/") && base != "" {
			return base + logo
		}
		return logo
	}
	if base != "" {
		return base + "/logo.png"
	}
	return "/logo.png"
}

func resolveEmailLayoutHTML(normLang string) string {
	layouts := system_setting.GetEmailTemplateLayoutsCopy()
	if custom := strings.TrimSpace(layouts[normLang]); custom != "" {
		return custom
	}
	defaultLang := NormalizeEmailTemplateLang("")
	if custom := strings.TrimSpace(layouts[defaultLang]); custom != "" {
		return custom
	}
	if custom := strings.TrimSpace(layouts[i18n.LangEn]); custom != "" {
		return custom
	}
	return system_setting.DefaultEmailLayoutHTML()
}

func renderEmailLayoutWithSource(layoutHTML, normLang, subject, bodyHTML, baseURL string) (string, error) {
	tmpl, err := template.New("email_layout").Parse(layoutHTML)
	if err != nil {
		return "", err
	}
	server := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if server == "" {
		server = strings.TrimRight(strings.TrimSpace(system_setting.ServerAddress), "/")
	}
	data := system_setting.EmailTemplateData{
		SystemName:    common.SystemName,
		LogoURL:       ResolveEmailLogoURLWithBase(server),
		Title:         subject,
		Body:          template.HTML(bodyHTML),
		Footer:        i18n.Translate(normLang, i18n.MsgEmailTemplateFooter),
		Year:          time.Now().Year(),
		ServerAddress: server,
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func isASCIIAlphaNum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// spaceSystemNameInCJK inserts a single space between an ASCII-bounded
// SystemName and adjacent Han characters while leaving CJK-named systems and
// string boundaries untouched.
func spaceSystemNameInCJK(text, systemName string) string {
	if systemName == "" || !strings.Contains(text, systemName) {
		return text
	}
	first, _ := utf8.DecodeRuneInString(systemName)
	last, _ := utf8.DecodeLastRuneInString(systemName)
	needLeadCheck := isASCIIAlphaNum(first)
	needTrailCheck := isASCIIAlphaNum(last)
	if !needLeadCheck && !needTrailCheck {
		return text
	}

	var b strings.Builder
	b.Grow(len(text) + 4)
	offset := 0
	for {
		idx := strings.Index(text[offset:], systemName)
		if idx < 0 {
			b.WriteString(text[offset:])
			break
		}
		matchStart := offset + idx
		matchEnd := matchStart + len(systemName)
		b.WriteString(text[offset:matchStart])
		if needLeadCheck && matchStart > 0 {
			prev, _ := utf8.DecodeLastRuneInString(text[:matchStart])
			if unicode.Is(unicode.Han, prev) {
				b.WriteByte(' ')
			}
		}
		b.WriteString(systemName)
		if needTrailCheck && matchEnd < len(text) {
			next, _ := utf8.DecodeRuneInString(text[matchEnd:])
			if unicode.Is(unicode.Han, next) {
				b.WriteByte(' ')
			}
		}
		offset = matchEnd
	}
	return b.String()
}

// RenderEmail formats the subject and wraps a scene's HTML body inside the
// active branded layout template for the target language.
func RenderEmail(lang, subject, bodyHTML string) (string, string) {
	formattedSubject := spaceSystemNameInCJK(subject, common.SystemName)
	formattedBody := spaceSystemNameInCJK(bodyHTML, common.SystemName)
	normLang := NormalizeEmailTemplateLang(lang)
	layoutHTML := resolveEmailLayoutHTML(normLang)
	if rendered, err := renderEmailLayoutWithSource(layoutHTML, normLang, formattedSubject, formattedBody, ""); err == nil {
		return formattedSubject, rendered
	}
	if rendered, err := renderEmailLayoutWithSource(system_setting.DefaultEmailLayoutHTML(), normLang, formattedSubject, formattedBody, ""); err == nil {
		return formattedSubject, rendered
	}
	return formattedSubject, formattedBody
}

// RenderEmailHTML wraps a scene's rendered HTML body inside the active branded
// layout template for the target language, falling back to the built-in layout
// if a custom layout cannot be rendered.
func RenderEmailHTML(lang, subject, bodyHTML string) string {
	_, rendered := RenderEmail(lang, subject, bodyHTML)
	return rendered
}

// FormatEmailCodeBlock renders a prominent, standalone verification code card
// suitable for email clients.
func FormatEmailCodeBlock(code string) string {
	escaped := html.EscapeString(code)
	return fmt.Sprintf(
		`<table role="presentation" width="100%%" cellspacing="0" cellpadding="0" border="0" style="margin:20px 0;">`+
			`<tr>`+
			`<td align="center" style="padding:18px 20px;background-color:#f8fafc;border:1px solid #e2e8f0;border-radius:12px;">`+
			`<span style="display:inline-block;font-family:'SFMono-Regular',Consolas,'Liberation Mono',Menlo,monospace;font-size:32px;line-height:1.2;font-weight:700;letter-spacing:8px;text-indent:8px;color:#0f172a;"><strong>%s</strong></span>`+
			`</td>`+
			`</tr>`+
			`</table>`,
		escaped,
	)
}

// FormatNotifyEmailBody turns a notification body into clean HTML paragraphs.
// Existing trusted HTML markup (such as links in low-quota notices) is kept
// intact; plain-text multi-line notices are HTML-escaped with line breaks.
func FormatNotifyEmailBody(content string) string {
	if strings.Contains(content, "<a ") || strings.Contains(content, "<br") || strings.Contains(content, "<p>") {
		return fmt.Sprintf("<p>%s</p>", content)
	}
	escaped := html.EscapeString(content)
	escaped = strings.ReplaceAll(escaped, "\r\n", "\n")
	escaped = strings.ReplaceAll(escaped, "\n", "<br/>")
	return fmt.Sprintf("<p>%s</p>", escaped)
}

func RenderEmailPreview(lang, sceneID, draftLayoutHTML, previewBaseURL string) (string, string, error) {
	normLang := NormalizeEmailTemplateLang(lang)
	trimmedDraft := strings.TrimSpace(draftLayoutHTML)
	if trimmedDraft != "" {
		if err := system_setting.ValidateEmailTemplateLayoutHTML(trimmedDraft); err != nil {
			return "", "", err
		}
	}
	subject, bodyHTML := buildSampleEmailScene(normLang, sceneID)
	subject = spaceSystemNameInCJK(subject, common.SystemName)
	bodyHTML = spaceSystemNameInCJK(bodyHTML, common.SystemName)
	layoutHTML := trimmedDraft
	if layoutHTML == "" {
		layoutHTML = resolveEmailLayoutHTML(normLang)
	}
	rendered, err := renderEmailLayoutWithSource(layoutHTML, normLang, subject, bodyHTML, previewBaseURL)
	if err != nil {
		return "", "", err
	}
	return subject, rendered, nil
}

func buildSampleEmailScene(lang, sceneID string) (string, string) {
	systemName := map[string]any{"SystemName": common.SystemName}
	server := strings.TrimRight(strings.TrimSpace(system_setting.ServerAddress), "/")
	if server == "" {
		server = "https://api.example.com"
	}
	switch sceneID {
	case "password_reset":
		link := server + "/user/reset?email=user%40example.com&token=sample-token-123456"
		linkParams := map[string]any{"Link": link}
		subject := i18n.Translate(lang, i18n.MsgEmailPasswordResetSubject, systemName)
		body := fmt.Sprintf("<p>%s</p><p>%s</p><p>%s</p><p>%s</p>",
			i18n.Translate(lang, i18n.MsgEmailPasswordResetGreeting, systemName),
			i18n.Translate(lang, i18n.MsgEmailPasswordResetLink, linkParams),
			i18n.Translate(lang, i18n.MsgEmailPasswordResetLinkFallback, linkParams),
			i18n.Translate(lang, i18n.MsgEmailPasswordResetValidity, map[string]any{"Minutes": common.VerificationValidMinutes}))
		return subject, body
	case "email_binding_new":
		subject := i18n.Translate(lang, i18n.MsgEmailBindingSubject, systemName)
		body := fmt.Sprintf("<p>%s</p>%s<p>%s</p>",
			i18n.Translate(lang, i18n.MsgEmailBindingNewIntro),
			FormatEmailCodeBlock("839204"),
			i18n.Translate(lang, i18n.MsgEmailBindingNewValidity, map[string]any{"Minutes": 10}))
		return subject, body
	case "email_binding_old":
		subject := i18n.Translate(lang, i18n.MsgEmailBindingSubject, systemName)
		body := fmt.Sprintf("<p>%s</p>%s<p>%s</p>",
			i18n.Translate(lang, i18n.MsgEmailBindingOldIntro),
			FormatEmailCodeBlock("417592"),
			i18n.Translate(lang, i18n.MsgEmailBindingOldValidity, map[string]any{"Minutes": 10}))
		return subject, body
	case "security_notice":
		event := html.EscapeString(i18n.Translate(lang, i18n.MsgSecurityEventPasswordUpdated))
		subject := i18n.Translate(lang, i18n.MsgEmailSecurityNoticeSubject, systemName)
		body := fmt.Sprintf("<p>%s</p><p>%s</p>",
			i18n.Translate(lang, i18n.MsgEmailSecurityNoticeChanged, map[string]any{"Event": event}),
			i18n.Translate(lang, i18n.MsgEmailSecurityNoticeAdvice))
		return subject, body
	case "quota_low":
		prompt := i18n.Translate(lang, i18n.MsgNotifyQuotaLowTitle)
		content := i18n.Translate(lang, i18n.MsgNotifyQuotaLowEmail, map[string]any{
			"Prompt": prompt,
			"Quota":  "$1.25",
			"Link":   server + "/console/topup",
		})
		return prompt, FormatNotifyEmailBody(content)
	case "subscription_quota_low":
		prompt := i18n.Translate(lang, i18n.MsgNotifySubscriptionQuotaLowTitle)
		content := i18n.Translate(lang, i18n.MsgNotifyQuotaLowEmail, map[string]any{
			"Prompt": prompt,
			"Quota":  "$2.50",
			"Link":   server + "/console/topup",
		})
		return prompt, FormatNotifyEmailBody(content)
	case "channel_disabled":
		params := map[string]any{"Name": "OpenAI Primary", "Id": 12, "Reason": "insufficient_quota (HTTP 429)"}
		return i18n.Translate(lang, i18n.MsgChannelNotifyDisabledSubject, params),
			FormatNotifyEmailBody(i18n.Translate(lang, i18n.MsgChannelNotifyDisabledContent, params))
	case "channel_enabled":
		params := map[string]any{"Name": "OpenAI Primary", "Id": 12}
		return i18n.Translate(lang, i18n.MsgChannelNotifyEnabledSubject, params),
			FormatNotifyEmailBody(i18n.Translate(lang, i18n.MsgChannelNotifyEnabledContent, params))
	case "channel_test_completed":
		return i18n.Translate(lang, i18n.MsgChannelTestCompletedSubject),
			FormatNotifyEmailBody(i18n.Translate(lang, i18n.MsgChannelTestCompletedContent))
	case "channel_upstream_update":
		subject := i18n.Translate(lang, i18n.MsgChannelUpstreamUpdateNotifySubject)
		summary := i18n.Translate(lang, i18n.MsgChannelUpstreamUpdateSummary, map[string]any{
			"Checked": 8, "Changed": 2, "Added": 3, "Removed": 1, "AutoAdded": 3, "Failed": 0,
		})
		added := i18n.Translate(lang, i18n.MsgChannelUpstreamUpdateAddedModels, map[string]any{
			"Shown": 2, "Total": 3, "Models": "gpt-6-luna, gpt-image-2.5-flare",
		})
		return subject, FormatNotifyEmailBody(summary + "\n" + added)
	case "channel_plugin_scheduled":
		subject := i18n.Translate(lang, i18n.MsgChannelNotifyScheduledSubject, map[string]any{"Name": "Provider Plugin", "Id": 7})
		return subject, FormatNotifyEmailBody("Scheduled plugin health check completed. Account balance synced.")
	default:
		subject := i18n.Translate(lang, i18n.MsgEmailVerificationSubject, systemName)
		body := fmt.Sprintf("<p>%s</p>%s<p>%s</p>",
			i18n.Translate(lang, i18n.MsgEmailVerificationGreeting, systemName),
			FormatEmailCodeBlock("529418"),
			i18n.Translate(lang, i18n.MsgEmailVerificationValidity, map[string]any{"Minutes": common.VerificationValidMinutes}))
		return subject, body
	}
}
