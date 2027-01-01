package ai

import (
	"fmt"
	"os"

	"flec_blog/config"
	"flec_blog/pkg/panel"
)

// Provider AI服务提供商接口
type Provider interface {
	GenerateSummary(content string) (string, error)
	GenerateAISummary(content string) (string, error)
	GenerateTitle(content string) ([]string, error)
	Test() error
}

// GetProvider 根据配置获取AI服务提供商
func GetProvider(cfg *config.AIConfig) (Provider, error) {
	hasLocalCfg := cfg != nil && cfg.BaseURL != "" && cfg.APIKey != "" && cfg.Model != ""

	if hasLocalCfg {
		return NewOpenAIClient(cfg), nil
	}

	if panel.Enabled() && os.Getenv("PANEL_API_KEY") != "" {
		return NewPanelProvider(), nil
	}

	return nil, fmt.Errorf("请配置 AI 服务地址、API Key 和模型，或启用自建 Panel 的 AI 服务")
}
