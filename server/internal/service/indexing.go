package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"flec_blog/internal/model"
	"flec_blog/internal/repository"
	"flec_blog/pkg/errcode"

	"golang.org/x/net/idna"
)

var (
	indexNowKey    = regexp.MustCompile(`^[a-zA-Z0-9-]{8,128}$`)
	baiduToken     = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
	indexingDomain = regexp.MustCompile(`^([a-z0-9-]{1,63}\.)+[a-z][a-z0-9-]{1,62}$`)
	localDomain    = regexp.MustCompile(`(^|\.)(localhost|localdomain|local|lan|internal|home\.arpa)$`)
	globalIPv6     = netip.MustParsePrefix("2000::/3")
)

func (s *SettingService) validateIndexingConfig(cfg map[string]string) error {
	for _, key := range []string{"indexnow.enabled", "baidu.enabled"} {
		if cfg[key] != "true" && cfg[key] != "false" {
			return errcode.InvalidParams
		}
	}
	if cfg["indexnow.enabled"] == "true" && !indexNowKey.MatchString(cfg["indexnow.key"]) {
		return errcode.InvalidParams.WithKey("setting.indexing.invalidKey").WithMsg("IndexNow 密钥须为 8 到 128 位字母、数字或连字符")
	}
	if cfg["baidu.enabled"] == "true" && !baiduToken.MatchString(cfg["baidu.token"]) {
		return errcode.InvalidParams.WithKey("setting.indexing.invalidToken").WithMsg("请填写百度普通收录的推送 Token")
	}
	var blogURL string
	if cfg["site_url"] == "" {
		if cfg["indexnow.enabled"] != "true" && cfg["baidu.enabled"] != "true" {
			return nil
		}
		basic, err := s.repo.GetByGroup(model.SettingGroupBasic)
		if err != nil {
			return err
		}
		blogURL = basic[KeyBasicBlogURL]
	}
	_, err := indexingSite(cfg["site_url"], blogURL)
	return err
}

func (s *SettingService) CheckIndexNowKey(key string) (bool, error) {
	if !indexNowKey.MatchString(key) {
		return false, nil
	}
	cfg, err := s.repo.GetByGroup(model.SettingGroupIndexing)
	if err != nil {
		return false, err
	}
	return cfg["indexnow.enabled"] == "true" && cfg["indexnow.key"] == key, nil
}

func publicIndexingHost(host string) bool {
	ip, err := netip.ParseAddr(host)
	if err != nil {
		// 要求完整域名，避免把单段主机名或 127.1 之类的简写当作公网域名。
		return host != "blog.your-domain.com" && len(host) <= 253 && indexingDomain.MatchString(host) && !localDomain.MatchString(host)
	}
	if ip.Is6() {
		return globalIPv6.Contains(ip)
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	// 排除本地网络、运营商共享地址、基准测试和保留地址段。
	v4 := ip.As4()
	return v4[0] != 0 && v4[0] < 240 &&
		!(v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127) &&
		!(v4[0] == 198 && (v4[1] == 18 || v4[1] == 19))
}

// 仅留空时继承基本配置。定时发布和重试时也要校验当下实际使用的地址。
func indexingSite(override, blogURL string) (*url.URL, error) {
	invalid := errcode.InvalidParams.WithKey("setting.indexing.invalidSite").WithMsg("请填写以 https:// 或 http:// 开头的公网博客地址")
	raw := strings.TrimSpace(override)
	if raw == "" {
		raw = strings.TrimSpace(blogURL)
	}
	site, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil || (site.Scheme != "https" && site.Scheme != "http") || site.Hostname() == "" ||
		site.User != nil || strings.HasSuffix(site.Host, ":") || strings.ContainsAny(raw, "?#\\ ") {
		return nil, invalid
	}
	host := site.Hostname()
	if !strings.Contains(host, ":") {
		host, err = idna.Lookup.ToASCII(host)
		if err != nil {
			return nil, invalid
		}
		host = strings.TrimSuffix(host, ".")
	}
	if !publicIndexingHost(host) {
		return nil, invalid
	}
	if port := site.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return nil, invalid
		}
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	site.Host = host
	return site, nil
}

// PushPendingURLs 由调度器处理定时发布、重启后待提交的链接和临时失败的请求。
func (s *ArticleService) PushPendingURLs() error {
	return s.pushPendingURLs(context.Background())
}

func (s *ArticleService) pushPendingURLs(ctx context.Context) error {
	// 每个实例只运行一个推送任务。快速连续发布时，余下的链接由下一轮调度处理。
	if !s.indexingMu.TryLock() {
		return nil
	}
	defer s.indexingMu.Unlock()

	// 单次请求超时为 8 秒，每轮最多串行处理 6 个渠道请求，在下次调度前结束。
	ctx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	settings := repository.NewSettingRepository(s.db.WithContext(ctx))
	for range 6 {
		task, err := s.articleRepo.ClaimIndexingTask(ctx)
		if err != nil || task == nil {
			return err
		}
		cfg, err := settings.GetByGroup(model.SettingGroupIndexing)
		if err != nil {
			return err
		}
		if cfg[task.Provider+".enabled"] == "true" {
			log := slog.With("article_id", task.ArticleID, "provider", task.Provider, "attempt", task.Attempts)
			retry, err := s.submitArticleURL(ctx, task, cfg)
			if err != nil {
				log.WarnContext(ctx, "文章链接推送失败", "err", err, "retry", retry && task.NextAttemptAt != nil)
			} else {
				log.InfoContext(ctx, "文章链接已提交")
			}
			if retry {
				continue
			}
		}
		if err := s.articleRepo.FinishIndexingTask(ctx, task); err != nil {
			return err
		}
	}
	return nil
}

func indexingRequest(ctx context.Context, task *repository.IndexingTask, cfg map[string]string) (*http.Request, error) {
	site, err := indexingSite(cfg["site_url"], task.BlogURL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(task.Slug) == "" || task.Slug == "." || task.Slug == ".." {
		return nil, errors.New("文章 slug 无效")
	}
	articleURL := site.String() + "/posts/" + url.PathEscape(task.Slug)
	var endpoint, contentType string
	var body io.Reader
	switch task.Provider {
	case "indexnow":
		key := cfg["indexnow.key"]
		if !indexNowKey.MatchString(key) {
			return nil, errors.New("IndexNow 密钥无效")
		}
		payload, err := json.Marshal(map[string]any{
			"host":        site.Host,
			"key":         key,
			"keyLocation": site.String() + "/" + key + ".txt",
			"urlList":     []string{articleURL},
		})
		if err != nil {
			return nil, err
		}
		endpoint = "https://api.indexnow.org/indexnow"
		contentType = "application/json; charset=utf-8"
		body = bytes.NewReader(payload)
	case "baidu":
		token := cfg["baidu.token"]
		if !baiduToken.MatchString(token) {
			return nil, errors.New("百度推送 Token 无效")
		}
		// 百度普通收录接口要求 site 中的协议分隔符保留原样。
		endpoint = "http://data.zz.baidu.com/urls?site=" + site.Scheme + "://" + site.Host + "&token=" + url.QueryEscape(token)
		contentType = "text/plain"
		body = strings.NewReader(articleURL)
	default:
		return nil, errors.New("未知的链接推送渠道")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return nil, errors.New("构建链接推送请求失败")
	}
	req.Header.Set("Content-Type", contentType)
	return req, nil
}

// 只重试临时故障。HTTP 错误和服务商原始响应可能含有凭据，日志只记录状态和已知错误。
func (s *ArticleService) submitArticleURL(ctx context.Context, task *repository.IndexingTask, cfg map[string]string) (retry bool, err error) {
	req, err := indexingRequest(ctx, task, cfg)
	if err != nil {
		return false, err
	}
	res, err := s.indexingClient.Do(req)
	if err != nil {
		return true, errors.New("链接推送请求失败或超时")
	}
	defer func() { _ = res.Body.Close() }()
	status := res.StatusCode
	if task.Provider == "indexnow" && status == http.StatusAccepted {
		return false, nil
	}
	if status != http.StatusOK {
		retry = status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500
		return retry, fmt.Errorf("推送接口返回 HTTP %d", status)
	}
	if task.Provider == "baidu" {
		var result struct{ Success, Error int }
		if err := json.NewDecoder(io.LimitReader(res.Body, 16<<10)).Decode(&result); err != nil {
			return true, errors.New("百度推送响应格式异常")
		}
		if result.Error != 0 {
			return false, fmt.Errorf("百度未接收链接，错误码 %d", result.Error)
		}
		if result.Success != 1 {
			return false, errors.New("百度未接收链接，请检查站点和文章地址")
		}
	}
	return false, nil
}
