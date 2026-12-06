package controller

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
)

func resolvePreviewBaseURL(c *gin.Context, requested string) string {
	for _, candidate := range []string{requested, c.GetHeader("Origin")} {
		parsed, err := url.Parse(strings.TrimSpace(candidate))
		if err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" {
			return parsed.Scheme + "://" + parsed.Host
		}
	}
	if host := strings.TrimSpace(c.Request.Host); host != "" {
		scheme := "http"
		if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		return scheme + "://" + host
	}
	return system_setting.ServerAddress
}

func GetEmailTemplateDefaults(c *gin.Context) {
	baseURL := resolvePreviewBaseURL(c, "")
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"default_layout_html": system_setting.DefaultEmailLayoutHTML(),
			"languages":           system_setting.SupportedEmailTemplateLanguages,
			"scenes":              service.EmailTemplateScenes(),
			"variables":           service.EmailTemplateVariables(),
			"system_name":         common.SystemName,
			"logo_url":            service.ResolveEmailLogoURLWithBase(baseURL),
		},
	})
}

type emailTemplatePreviewRequest struct {
	Lang       string `json:"lang"`
	Scene      string `json:"scene"`
	LayoutHTML string `json:"layout_html"`
	BaseURL    string `json:"base_url"`
}

func PreviewEmailTemplate(c *gin.Context) {
	var req emailTemplatePreviewRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	baseURL := resolvePreviewBaseURL(c, req.BaseURL)
	subject, renderedHTML, err := service.RenderEmailPreview(req.Lang, req.Scene, req.LayoutHTML, baseURL)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"subject": subject,
			"html":    renderedHTML,
		},
	})
}
