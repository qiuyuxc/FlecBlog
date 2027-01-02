// Package netease 对接站长自建的 NeteaseCloudMusicApi。
package netease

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
	"sync/atomic"
	"time"
)

const songURLPath = "/song/url"

var (
	ErrUnavailable = errors.New("网易云音乐服务暂不可用")
	ErrExpired     = errors.New("网易云音乐授权已失效")
	ErrLimited     = errors.New("网易云音乐服务请求受限")
	ErrNoAudio     = errors.New("该曲目暂无可播放的音源")
)

type Client struct {
	endpoint string
	http     *http.Client
	resumeAt atomic.Int64
}

// New 不接受前端传来的网关地址。明文 HTTP 仅允许回环地址及容器内网。
func New(endpoint string) *Client {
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
	return &Client{endpoint: strings.TrimRight(endpoint, "/"), http: &http.Client{
		Transport:     transport,
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// 登录状态和音源按当次授权读取。凭据仅随 POST 正文发送给指定服务。
func (c *Client) post(ctx context.Context, path string, body map[string]string, dest any) error {
	if c == nil {
		return ErrUnavailable
	}
	if path != "/logout" && time.Now().Unix() < c.resumeAt.Load() {
		return ErrLimited
	}
	endpoint := c.endpoint + path
	if strings.HasPrefix(path, "/login/") || path == songURLPath || path == "/logout" {
		endpoint += "?timestamp=" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	}
	data, err := json.Marshal(body)
	if err != nil {
		return ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer res.Body.Close()
	const maxSize = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if err != nil || len(raw) > maxSize {
		return ErrUnavailable
	}
	var result struct{ Code int }
	_ = json.Unmarshal(raw, &result)
	if path == "/login/status" && (result.Code == 0 || result.Code == 200) {
		// 部分版本将状态码和 profile 一起包在 data 中。
		var status struct{ Data struct{ Code int } }
		if json.Unmarshal(raw, &status) == nil && status.Data.Code != 0 {
			result.Code = status.Data.Code
		}
	}
	for _, code := range []int{res.StatusCode, result.Code} {
		switch code {
		case -460, 405, 429, 509:
			seconds, _ := strconv.Atoi(res.Header.Get("Retry-After"))
			c.resumeAt.Store(time.Now().Unix() + int64(min(86400, max(60, seconds))))
			return ErrLimited
		}
	}
	// 网关的 HTTP 重定向或服务故障不代表账号退出，保留授权供稍后重试。
	if result.Code == 301 || result.Code == 401 || res.StatusCode == http.StatusUnauthorized {
		return ErrExpired
	}
	if res.StatusCode != http.StatusOK || (result.Code != 200 && path != "/login/qr/check") {
		return ErrUnavailable
	}
	if dest != nil && json.Unmarshal(raw, dest) != nil {
		return ErrUnavailable
	}
	return nil
}

func (c *Client) LoginQR(ctx context.Context) (key, image string, err error) {
	var challenge struct{ Data struct{ Unikey string } }
	if err = c.post(ctx, "/login/qr/key", map[string]string{}, &challenge); err != nil {
		return "", "", err
	}
	key = challenge.Data.Unikey
	if key == "" || len(key) > 512 {
		return "", "", ErrUnavailable
	}
	var qr struct{ Data struct{ QRImg, QRURL string } }
	if err = c.post(ctx, "/login/qr/create", map[string]string{"key": key, "qrimg": "true"}, &qr); err != nil {
		return "", "", err
	}
	link, err := url.Parse(qr.Data.QRURL)
	if err != nil || link.Scheme != "https" || link.Host != "music.163.com" || link.Path != "/login" ||
		!strings.HasPrefix(qr.Data.QRImg, "data:image/png;base64,") || len(qr.Data.QRImg) > 128<<10 {
		return "", "", ErrUnavailable
	}
	return key, qr.Data.QRImg, nil
}

func (c *Client) CheckQR(ctx context.Context, key string) (state, cookie string, err error) {
	var result struct {
		Code   int
		Cookie string
	}
	if err = c.post(ctx, "/login/qr/check", map[string]string{"key": key}, &result); err != nil {
		return "", "", err
	}
	switch result.Code {
	case 800:
		return "expired", "", nil
	case 801:
		return "waiting", "", nil
	case 802:
		return "scanned", "", nil
	case 803:
		if result.Cookie != "" && len(result.Cookie) <= 12<<10 {
			return "connected", result.Cookie, nil
		}
	}
	return "", "", ErrUnavailable
}

type Profile struct {
	UserID   int64
	Nickname string
	VIPType  int
}

func (c *Client) Profile(ctx context.Context, cookie string) (Profile, error) {
	var result struct {
		Data *struct{ Profile Profile }
	}
	if err := c.post(ctx, "/login/status", map[string]string{"cookie": cookie}, &result); err != nil {
		return Profile{}, err
	}
	if result.Data == nil {
		return Profile{}, ErrUnavailable
	}
	if result.Data.Profile.UserID <= 0 {
		return Profile{}, ErrExpired
	}
	return result.Data.Profile, nil
}

func (c *Client) Logout(ctx context.Context, cookie string) error {
	return c.post(ctx, "/logout", map[string]string{"cookie": cookie}, nil)
}

type Song struct {
	ID     int64
	Name   string
	Artist string
	Cover  string
	URL    string
	Lyric  string
}

// 榜单也是公开歌单。曲目、封面和歌词请求均使用访客身份。
func (c *Client) Playlist(ctx context.Context, id string) ([]Song, error) {
	// 多取一首判断是否有下一页，避免整页歌单额外请求空页。
	const pageSize = 500
	const maxTracks = 10000
	var songs []Song
	for offset := 0; offset < maxTracks; offset += pageSize {
		var page struct {
			Songs []struct {
				ID   int64
				Name string
				Ar   []struct{ Name string }
				Al   struct{ PicURL string }
			}
		}
		params := map[string]string{"id": id, "limit": strconv.Itoa(pageSize + 1), "offset": strconv.Itoa(offset)}
		if err := c.post(ctx, "/playlist/track/all", params, &page); err != nil {
			return nil, err
		}
		for _, song := range page.Songs[:min(len(page.Songs), pageSize)] {
			if song.ID <= 0 {
				continue
			}
			artists := make([]string, 0, len(song.Ar))
			for _, artist := range song.Ar {
				artists = append(artists, artist.Name)
			}
			songs = append(songs, Song{ID: song.ID, Name: song.Name, Artist: strings.Join(artists, " / "), Cover: song.Al.PicURL})
		}
		if len(page.Songs) <= pageSize {
			break
		}
	}
	return songs, nil
}

func (c *Client) Lyrics(ctx context.Context, id int64) (string, error) {
	var result struct{ LRC struct{ Lyric string } }
	err := c.post(ctx, "/lyric", map[string]string{"id": strconv.FormatInt(id, 10)}, &result)
	return result.LRC.Lyric, err
}

type Audio struct {
	URL     string
	Preview bool
}

func (c *Client) Audio(ctx context.Context, id int64, cookie string) (Audio, error) {
	// /song/url 按比特率指定音质。标准档适用于全曲和按 MP3 帧裁剪的试听。
	params := map[string]string{"id": strconv.FormatInt(id, 10), "br": "128000"}
	if cookie != "" {
		params["cookie"] = cookie
	}
	var result struct {
		Data []struct {
			ID            int64
			Code          int
			URL           string
			FreeTrialInfo *struct{}
		}
	}
	if err := c.post(ctx, songURLPath, params, &result); err != nil {
		return Audio{}, err
	}
	if len(result.Data) != 1 || result.Data[0].ID != id || result.Data[0].Code != 200 || result.Data[0].URL == "" {
		return Audio{}, ErrNoAudio
	}
	stream := result.Data[0]
	return Audio{URL: stream.URL, Preview: cookie == "" || stream.FreeTrialInfo != nil}, nil
}
