package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"flec_blog/pkg/i18n"
	"flec_blog/pkg/panel"
)

const (
	releaseRepo = "qiuyuxc/FlecBlog"
	releasesURL = "https://github.com/" + releaseRepo + "/releases"
	releasesAPI = "https://api.github.com/repos/" + releaseRepo + "/releases?per_page=30"
)

// 后台的状态刷新和更新详情共用一次请求。锁只保护版本缓存，不阻塞系统状态读取。
type releaseCache struct {
	mu       sync.Mutex
	until    time.Time
	versions []panel.Version
}

func (s *SystemService) availableVersions(ctx context.Context) ([]panel.Version, error) {
	cache := &s.releases
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if time.Now().Before(cache.until) {
		return cache.versions, nil
	}

	var versions []panel.Version
	var err error
	if s.panelClient.BaseURL != "" {
		versions, err = s.panelClient.FetchVersions(ctx)
	} else {
		versions, err = githubReleases(ctx, s.panelClient.HTTPClient)
	}
	// 只缓存成功结果，首次注册未完成或网络超时后允许立即重试。
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, errors.New(i18n.Text("system.noVersionInfo"))
	}
	// 按版本号排序，旧分支的补丁可能比主版本发布得更晚。
	slices.SortStableFunc(versions, func(a, b panel.Version) int {
		cmp, _ := compareVersion(b.Version, a.Version)
		return cmp
	})
	cache.versions = versions
	cache.until = time.Now().Add(panelSyncInterval)
	return versions, nil
}

// GitHub 只接收公共仓库的只读请求，不附加面板凭据、站点或 API 地址。
func githubReleases(ctx context.Context, client *http.Client) ([]panel.Version, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesAPI, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "FlecBlog-Update")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("获取 GitHub 发布记录失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub Releases HTTP %d", resp.StatusCode)
	}
	var releases []struct {
		ID          int       `json:"id"`
		Tag         string    `json:"tag_name"`
		PublishedAt time.Time `json:"published_at"`
		Body        string    `json:"body"`
		Draft       bool      `json:"draft"`
		Prerelease  bool      `json:"prerelease"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&releases); err != nil {
		return nil, fmt.Errorf("解析 GitHub 发布记录失败: %w", err)
	}
	var versions []panel.Version
	for _, release := range releases {
		if release.Draft || release.Prerelease || release.PublishedAt.IsZero() {
			continue
		}
		version := strings.TrimPrefix(release.Tag, "v")
		parsed, err := parseVersion(version)
		if err != nil || len(parsed.prerelease) != 0 {
			continue
		}
		versions = append(versions, panel.Version{
			ID:      release.ID,
			Version: version,
			Date:    release.PublishedAt.Format(time.DateOnly),
			Changes: release.Body,
		})
	}
	return versions, nil
}
