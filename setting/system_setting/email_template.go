package system_setting

import (
	"bytes"
	"html/template"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

const (
	EmailTemplateLayoutsOptionKey = "email_template.layouts"
	maxEmailTemplateLayoutBytes   = 64 * 1024
)

var SupportedEmailTemplateLanguages = []string{"zh-CN", "zh-TW", "en"}

type EmailTemplateData struct {
	SystemName    string
	LogoURL       string
	Title         string
	Body          template.HTML
	Footer        string
	Year          int
	ServerAddress string
}

type EmailTemplateSettings struct {
	Layouts map[string]string `json:"layouts"`
}

var (
	emailTemplateMu              sync.RWMutex
	defaultEmailTemplateSettings = EmailTemplateSettings{
		Layouts: map[string]string{},
	}
)

func init() {
	config.GlobalConfig.Register("email_template", &defaultEmailTemplateSettings)
}

func GetEmailTemplateLayoutsCopy() map[string]string {
	emailTemplateMu.RLock()
	defer emailTemplateMu.RUnlock()
	copied := make(map[string]string, len(defaultEmailTemplateSettings.Layouts))
	maps.Copy(copied, defaultEmailTemplateSettings.Layouts)
	return copied
}

func SetEmailTemplateLayoutsForTest(layouts map[string]string) func() {
	emailTemplateMu.Lock()
	previous := make(map[string]string, len(defaultEmailTemplateSettings.Layouts))
	maps.Copy(previous, defaultEmailTemplateSettings.Layouts)
	next := make(map[string]string, len(layouts))
	maps.Copy(next, layouts)
	defaultEmailTemplateSettings.Layouts = next
	emailTemplateMu.Unlock()
	return func() {
		emailTemplateMu.Lock()
		defaultEmailTemplateSettings.Layouts = previous
		emailTemplateMu.Unlock()
	}
}

// DefaultEmailLayoutHTML returns the built-in branded HTML email shell that
// renders SystemName, LogoURL, Title, Body, Footer, Year, and ServerAddress.
func DefaultEmailLayoutHTML() string {
	return defaultEmailLayoutHTML
}

func ValidateEmailTemplateLayoutHTML(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if len(trimmed) > maxEmailTemplateLayoutBytes {
		return common.NewMessage("Email template HTML exceeds maximum allowed length")
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "<script") {
		return common.NewMessage("Email template HTML cannot contain script tags")
	}
	tmpl, err := template.New("email_layout").Parse(trimmed)
	if err != nil {
		return common.NewMessage("Invalid email template syntax: {{error}}", map[string]any{"error": err.Error()})
	}
	const sentinel = "__EMAIL_BODY_SENTINEL__"
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, EmailTemplateData{
		SystemName:    "System",
		LogoURL:       "https://example.com/logo.png",
		Title:         "Preview",
		Body:          template.HTML(sentinel),
		Footer:        "Automated message",
		Year:          2026,
		ServerAddress: "https://example.com",
	}); err != nil {
		return common.NewMessage("Email template failed to render: {{error}}", map[string]any{"error": err.Error()})
	}
	if !strings.Contains(buf.String(), sentinel) {
		return common.NewMessage("Email template must include {{.Body}}")
	}
	return nil
}

func ValidateEmailTemplateLayoutsJSON(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" {
		return nil
	}
	var layouts map[string]string
	if err := common.UnmarshalJsonStr(trimmed, &layouts); err != nil {
		return common.NewMessage("Email template configuration must be a valid JSON object")
	}
	for lang, htmlContent := range layouts {
		if !slices.Contains(SupportedEmailTemplateLanguages, lang) {
			return common.NewMessage("Unsupported email template language: {{lang}}", map[string]any{"lang": lang})
		}
		if err := ValidateEmailTemplateLayoutHTML(htmlContent); err != nil {
			return err
		}
	}
	return nil
}

const defaultEmailLayoutHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>{{.Title}}</title>
</head>
<body style="margin:0;padding:0;background-color:#f4f6f9;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,'Helvetica Neue',Arial,'PingFang SC','Microsoft YaHei',sans-serif;color:#111827;-webkit-font-smoothing:antialiased;">
  <table role="presentation" width="100%" cellspacing="0" cellpadding="0" border="0" style="background-color:#f4f6f9;padding:36px 16px;">
    <tr>
      <td align="center">
        <table role="presentation" width="100%" cellspacing="0" cellpadding="0" border="0" style="max-width:580px;background-color:#ffffff;border:1px solid #e5e7eb;border-radius:16px;overflow:hidden;box-shadow:0 4px 20px rgba(15,23,42,0.05);">
          <tr>
            <td style="padding:26px 32px 20px 32px;border-bottom:1px solid #f1f5f9;background-color:#ffffff;">
              <table role="presentation" cellspacing="0" cellpadding="0" border="0">
                <tr>
                  {{if .LogoURL}}
                  <td valign="middle" style="vertical-align:middle;padding-right:10px;">
                    <img src="{{.LogoURL}}" alt="{{.SystemName}}" width="32" height="32" style="display:block;width:32px;height:32px;border-radius:8px;object-fit:contain;" />
                  </td>
                  {{end}}
                  <td valign="middle" style="vertical-align:middle;">
                    <span style="display:block;font-size:19px;line-height:32px;font-weight:700;letter-spacing:-0.01em;color:#0f172a;">{{.SystemName}}</span>
                  </td>
                </tr>
              </table>
            </td>
          </tr>
          <tr>
            <td style="padding:28px 32px 24px 32px;">
              <h1 style="margin:0 0 18px 0;font-size:20px;line-height:1.4;font-weight:600;color:#0f172a;">{{.Title}}</h1>
              <div style="font-size:15px;line-height:1.75;color:#334155;word-break:break-word;">
                {{.Body}}
              </div>
            </td>
          </tr>
          <tr>
            <td style="padding:18px 32px 24px 32px;background-color:#f8fafc;border-top:1px solid #f1f5f9;">
              <p style="margin:0 0 8px 0;font-size:12px;line-height:1.6;color:#64748b;">{{.Footer}}</p>
              <p style="margin:0;font-size:12px;line-height:1.6;color:#94a3b8;">
                &copy; {{.Year}} {{if .ServerAddress}}<a href="{{.ServerAddress}}" style="color:#64748b;text-decoration:none;">{{.SystemName}}</a>{{else}}{{.SystemName}}{{end}}
              </p>
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`
