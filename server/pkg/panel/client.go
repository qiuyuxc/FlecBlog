package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var ErrDisabled = errors.New("未启用自建 Panel，请检查 PANEL_URL 和 PANEL_ENABLED")

// 同一自建面板的注册、通知、AI 和文件客户端共享站点凭据。
var clientKeys sync.Map

// 站点地址由包级状态提供，避免各 Client 实例并发写 ExtraHeaders
var currentSiteURL atomic.Pointer[string]

// SetSiteURL 更新上报的站点地址
func SetSiteURL(siteURL string) {
	for i := 0; i < len(siteURL); i++ {
		b := siteURL[i]
		if (b < 0x20 && b != '\t') || b == 0x7f {
			siteURL = ""
			break
		}
	}
	currentSiteURL.Store(&siteURL)
}

// Client Panel API 客户端
type Client struct {
	BaseURL      string
	HTTPClient   *http.Client
	ExtraHeaders map[string]string
}

func configuredURL() string {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("PANEL_ENABLED"))) {
	case "", "1", "true", "on", "yes":
	default:
		return ""
	}
	raw := strings.TrimRight(strings.TrimSpace(os.Getenv("PANEL_URL")), "/")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" ||
		u.User != nil || strings.ContainsAny(raw, "?#\\ ") {
		return ""
	}
	return u.String()
}

// Enabled 仅在站长显式指定自建面板地址时启用。
func Enabled() bool {
	return configuredURL() != ""
}

func New() *Client {
	return &Client{
		BaseURL: configuredURL(),
		HTTPClient: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *Client) SetClientKey(key string) {
	clientKeys.Store(c.BaseURL, key)
}

func (c *Client) ClientKey() string {
	value, _ := clientKeys.Load(c.BaseURL)
	key, _ := value.(string)
	return key
}

// Register 注册或心跳
func (c *Client) Register(ctx context.Context, version string) error {
	data, _ := json.Marshal(map[string]string{
		"version":    version,
		"client_key": c.ClientKey(),
		"api_key":    os.Getenv("PANEL_API_KEY"),
		"api_url":    os.Getenv("API_URL"),
	})

	var result struct {
		ClientKey string `json:"client_key"`
		Status    string `json:"status"`
	}
	if err := c.Post(ctx, "/api/register", bytes.NewReader(data), &result); err != nil {
		return err
	}
	if result.ClientKey != "" {
		c.SetClientKey(result.ClientKey)
		return nil
	}
	if result.Status == "ok" {
		return nil // 心跳返回 {status:"ok"}，无 client_key，正常
	}
	return fmt.Errorf("注册响应缺少 client_key 或 status")
}

// Version 版本信息
type Version struct {
	ID      int    `json:"id"`
	Version string `json:"version"`
	Date    string `json:"date"`
	Changes string `json:"changes"`
}

// Announcement 自建面板公告
type Announcement struct {
	ID      int    `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Link    string `json:"link"`
}

// Ping 校验与自建面板的连通性和授权状态。
func (c *Client) Ping(ctx context.Context) error {
	return c.request(ctx, http.MethodGet, "/api/ping", "", nil, &struct{}{})
}

// FetchVersions 获取已启用的版本列表
func (c *Client) FetchVersions(ctx context.Context) ([]Version, error) {
	var versions []Version
	if err := c.request(ctx, http.MethodGet, "/api/versions", "", nil, &versions); err != nil {
		return nil, err
	}
	return versions, nil
}

// FetchAnnouncements 获取最近公告
func (c *Client) FetchAnnouncements(ctx context.Context) ([]Announcement, error) {
	var announcements []Announcement
	if err := c.request(ctx, http.MethodGet, "/api/announcements", "", nil, &announcements); err != nil {
		return nil, err
	}
	return announcements, nil
}

func (c *Client) setCommonHeaders(req *http.Request) {
	for k, v := range c.ExtraHeaders {
		req.Header.Set(k, v)
	}
	if siteURL := currentSiteURL.Load(); siteURL != nil && *siteURL != "" {
		req.Header.Set("X-Site-Url", *siteURL)
	}
	if key := c.ClientKey(); key != "" {
		req.Header.Set("X-Client-Key", key)
	}
	req.Header.Set("User-Agent", "FlecBlog-PanelClient")
}

func (c *Client) Post(ctx context.Context, path string, body io.Reader, out any) error {
	return c.request(ctx, http.MethodPost, path, "application/json", body, out)
}

// Delete 发送 DELETE 请求
func (c *Client) Delete(ctx context.Context, path string) error {
	return c.request(ctx, http.MethodDelete, path, "", nil, &struct{}{})
}

// PostMultipart 发送 multipart/form-data 请求
func (c *Client) PostMultipart(ctx context.Context, path string,
	fileField string, fileName string, fileReader io.Reader, out any) error {
	if c.BaseURL == "" {
		return ErrDisabled
	}
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile(fileField, fileName)
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, fileReader); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}

	return c.request(ctx, http.MethodPost, path, writer.FormDataContentType(), &buf, out)
}

func (c *Client) request(ctx context.Context, method, path, contentType string, body io.Reader, out any) error {
	if c.BaseURL == "" {
		return ErrDisabled
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	c.setCommonHeaders(req)
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("request failed: status=%d", resp.StatusCode)
	}

	return json.NewDecoder(resp.Body).Decode(out)
}
