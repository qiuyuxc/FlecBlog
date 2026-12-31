package utils

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"flec_blog/pkg/i18n"
)

var (
	ipAPIURL   = "http://ip-api.com/json/%s?lang=zh-CN"
	ipLanguage = "zh-CN"
	ipMu       sync.RWMutex
	ipCache    = make(map[string]ipCacheEntry)
)

// SetIPApiURL 设置 IP 归属地查询 API URL
func SetIPApiURL(url, language string) {
	ipMu.Lock()
	defer ipMu.Unlock()
	if url != "" {
		ipAPIURL = url
	}
	if language == "en" {
		ipLanguage = "en"
	} else if language != "" {
		ipLanguage = "zh-CN"
	}
}

var httpClient = NewSafeHTTPClient(5 * time.Second)

type ipAPIResponse struct {
	Status      string `json:"status"`
	Country     string `json:"country"`
	CountryCode string `json:"countryCode"`
	RegionName  string `json:"regionName"`
	City        string `json:"city"`
}

type ipCacheEntry struct {
	info    ipAPIResponse
	expires time.Time
}

// 评论验证和归属地展示复用查询结果。目标地址包含服务配置、IP 和语言。
func lookupIP(ctx context.Context, ipAddr net.IP) ipAPIResponse {
	ipMu.RLock()
	target := strings.Replace(fmt.Sprintf(ipAPIURL, ipAddr.String()), "lang=zh-CN", "lang="+ipLanguage, 1)
	cached := ipCache[target]
	ipMu.RUnlock()
	if time.Now().Before(cached.expires) {
		return cached.info
	}
	resp, err := SafeGet(ctx, target, httpClient)
	if err != nil {
		return ipAPIResponse{}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ipAPIResponse{}
	}
	var result ipAPIResponse
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 64<<10))
	if err := decoder.Decode(&result); err != nil || result.Status != "success" {
		return ipAPIResponse{}
	}
	ipMu.Lock()
	if len(ipCache) >= 4096 {
		clear(ipCache)
	}
	ipCache[target] = ipCacheEntry{info: result, expires: time.Now().Add(30 * time.Minute)}
	ipMu.Unlock()
	return result
}

// IsMainlandIP 仅对归属地服务明确识别的中国大陆公网 IP 放宽验证。
func IsMainlandIP(ctx context.Context, ip string) bool {
	addr := net.ParseIP(ip)
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	info := lookupIP(ctx, addr)
	if info.CountryCode != "" {
		return strings.EqualFold(info.CountryCode, "CN")
	}
	return info.Country == "中国" || info.Country == "中國" || strings.EqualFold(info.Country, "China")
}

// GetIPLocation 获取 IP 地址的地理位置
func GetIPLocation(ip string) string {
	ipAddr := net.ParseIP(ip)
	if ipAddr == nil {
		return i18n.Text("common.unknown")
	}
	if ipAddr.IsLoopback() || ipAddr.IsPrivate() {
		return i18n.Text("common.local")
	}
	result := lookupIP(context.Background(), ipAddr)

	var parts []string
	if result.Country != "" {
		parts = append(parts, result.Country)
	}
	if result.RegionName != "" && result.RegionName != result.Country {
		parts = append(parts, result.RegionName)
	}
	if result.City != "" && result.City != result.RegionName {
		parts = append(parts, result.City)
	}

	if len(parts) == 0 {
		return i18n.Text("common.unknown")
	}
	return strings.Join(parts, " ")
}
