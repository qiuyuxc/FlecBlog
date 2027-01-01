package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"flec_blog/pkg/panel"
)

// PanelProvider 通过 Panel 代理调用 AI
type PanelProvider struct {
	client *panel.Client
}

func NewPanelProvider() *PanelProvider {
	client := panel.New()
	client.HTTPClient.Timeout = 60 * time.Second
	client.ExtraHeaders = map[string]string{"X-AI-Mode": "immediate"}
	return &PanelProvider{
		client: client,
	}
}

func (p *PanelProvider) callPanel(ctx context.Context, messages []OpenAIMessage) (string, error) {
	reqBody := OpenAIRequest{Messages: messages}
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("序列化请求失败: %w", err)
	}

	var openaiResp OpenAIResponse
	if err := p.client.Post(ctx, "/api/ai", bytes.NewBuffer(jsonData), &openaiResp); err != nil {
		return "", fmt.Errorf("panel AI 调用失败: %w", err)
	}

	if len(openaiResp.Choices) == 0 {
		return "", fmt.Errorf("panel AI 代理返回空结果")
	}

	return strings.TrimSpace(openaiResp.Choices[0].Message.Content), nil
}

func (p *PanelProvider) Test() error {
	reqBody := OpenAIRequest{
		Messages: []OpenAIMessage{{Role: "user", Content: "hi"}},
	}
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("序列化请求失败: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var openaiResp OpenAIResponse
	if err := p.client.Post(ctx, "/api/ai", bytes.NewBuffer(jsonData), &openaiResp); err != nil {
		return err
	}

	if len(openaiResp.Choices) == 0 {
		return fmt.Errorf("panel 响应解析失败")
	}
	return nil
}

func (p *PanelProvider) GenerateSummary(content string) (string, error) {
	prompt := resolvePrompt("", defaultSummaryPrompt) + "\n\n文章内容：\n" + content
	for i := 0; i < 3; i++ {
		result, err := p.callPanel(context.Background(), []OpenAIMessage{{Role: "user", Content: prompt}})
		if err != nil {
			return "", err
		}
		summary := strings.TrimSpace(result)
		if summary != "" && len([]rune(summary)) <= 150 {
			return summary, nil
		}
	}
	return "", fmt.Errorf("未能生成符合要求的摘要")
}

func (p *PanelProvider) GenerateAISummary(content string) (string, error) {
	prompt := resolvePrompt("", defaultAISummaryPrompt) + "\n\n文章内容：\n" + content
	for i := 0; i < 3; i++ {
		result, err := p.callPanel(context.Background(), []OpenAIMessage{{Role: "user", Content: prompt}})
		if err != nil {
			return "", err
		}
		summary := strings.TrimSpace(result)
		if summary != "" && len([]rune(summary)) <= 300 {
			return summary, nil
		}
	}
	return "", fmt.Errorf("未能生成符合要求的AI摘要")
}

func (p *PanelProvider) GenerateTitle(content string) ([]string, error) {
	for i := 0; i < 3; i++ {
		prompt := resolvePrompt("", defaultTitlePrompt) + "\n\n文章核心内容：\n" + content + "\n\n标题："
		result, err := p.callPanel(context.Background(), []OpenAIMessage{{Role: "user", Content: prompt}})
		if err != nil {
			return nil, err
		}
		title := strings.TrimSpace(result)
		if title != "" && len([]rune(title)) >= 8 && len([]rune(title)) <= 30 {
			return []string{title}, nil
		}
	}
	return nil, fmt.Errorf("未能生成符合要求的标题")
}
