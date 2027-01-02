// Package musicapi 提供站长自建音乐服务共用的请求边界和播放数据。
package musicapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrUnavailable = errors.New("音乐服务暂不可用")
	ErrExpired     = errors.New("音乐账号授权已失效")
	ErrLimited     = errors.New("音乐服务请求受限")
	ErrNoAudio     = errors.New("该曲目暂无可播放的音源")
)

type Profile struct {
	UserID   int64
	Nickname string
	VIPType  int
}

type Song struct {
	ID        int64
	KugouHash string
	MetingID  string `json:"-"` // 仅供编辑器选曲，匿名 Meting 结果不携带账号播放权限
	Name      string
	Artist    string
	Album     string
	Duration  int // 秒
	Cover     string
	URL       string
	Lyric     string
}

// AccountProvider 仅允许带平台曲目标识的歌曲使用对应站长的授权。
func (s Song) AccountProvider() string {
	if s.ID != 0 {
		return "netease"
	}
	if s.KugouHash != "" {
		return "kugou"
	}
	return ""
}

type Audio struct {
	URL     string
	Preview bool
}

type Gateway struct {
	endpoint string
	token    string
	http     *http.Client
}

// NewGateway 只使用部署环境指定的地址。明文 HTTP 仅允许回环地址及容器内网。
func NewGateway(endpoint string) *Gateway {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(endpoint, "?#\\ ") ||
		(u.Scheme != "https" && u.Scheme != "http") {
		return nil
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if u.Scheme == "http" {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, ErrUnavailable
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, ErrUnavailable
			}
			for _, ip := range ips {
				if ip.IP.IsLoopback() || ip.IP.IsPrivate() {
					return dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
				}
			}
			return nil, ErrUnavailable
		}
	}
	return &Gateway{endpoint: strings.TrimRight(endpoint, "/"), http: &http.Client{
		Transport:     transport,
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func NewGatewayWithToken(endpoint, token string) *Gateway {
	gateway := NewGateway(endpoint)
	if gateway != nil {
		gateway.token = token
	}
	return gateway
}

type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// Post 仅在 JSON 正文发送音乐账号凭据。时间戳隔离旧服务按 URL 缓存的响应。
func (g *Gateway) Post(ctx context.Context, path string, body any) (Response, error) {
	endpoint := g.endpoint + path + "?timestamp=" + strconv.FormatInt(time.Now().UnixNano(), 10)
	data, err := json.Marshal(body)
	if err != nil {
		return Response{}, ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return Response{}, ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	res, err := g.http.Do(req)
	if err != nil {
		return Response{}, ErrUnavailable
	}
	defer res.Body.Close()
	const maxSize = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if err != nil || len(raw) > maxSize {
		return Response{}, ErrUnavailable
	}
	return Response{StatusCode: res.StatusCode, Header: res.Header, Body: raw}, nil
}

func (r Response) RetryAt() int64 {
	seconds, _ := strconv.Atoi(r.Header.Get("Retry-After"))
	return time.Now().Unix() + int64(min(86400, max(60, seconds)))
}
