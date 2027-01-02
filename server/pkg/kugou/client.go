// Package kugou 对接站长自建、以 platform=lite 运行的 KuGouMusicApi。
package kugou

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"flec_blog/pkg/musicapi"
)

var ErrPlatform = errors.New("请将 KuGouMusicApi 的 platform 设置为 lite")

type Client struct {
	gateway  *musicapi.Gateway
	resumeAt atomic.Int64
}

func New(endpoint string) *Client {
	gateway := musicapi.NewGateway(endpoint)
	if gateway == nil {
		return nil
	}
	return &Client{gateway: gateway}
}

// 酷狗的错误码可能随 HTTP 502 一起返回，音源接口使用 errcode。
func (c *Client) post(ctx context.Context, path string, params map[string]any, dest any) (http.Header, error) {
	if c == nil {
		return nil, musicapi.ErrUnavailable
	}
	if time.Now().Unix() < c.resumeAt.Load() {
		return nil, musicapi.ErrLimited
	}
	res, err := c.gateway.Post(ctx, path, params)
	if err != nil {
		return nil, err
	}
	var result struct {
		Status    int
		Code      int
		ErrorCode int `json:"error_code"`
		ErrCode   int
	}
	decodeErr := json.Unmarshal(res.Body, &result)
	for _, code := range []int{res.StatusCode, result.ErrorCode, result.ErrCode} {
		switch code {
		case 429, 20014, 20028, 20030, 34139:
			c.resumeAt.Store(res.RetryAt())
			return nil, musicapi.ErrLimited
		case 401, 20017, 20018:
			return nil, musicapi.ErrExpired
		}
	}
	// /login/qr/create 由网关生成，使用 code=200，其余接口使用 status=1。
	if decodeErr != nil || res.StatusCode != http.StatusOK || result.ErrorCode != 0 || result.ErrCode != 0 ||
		(result.Status != 1 && !(path == "/login/qr/create" && result.Code == 200)) {
		if path == "/song/url" && (result.Status == 2 || result.Status == 3 || result.ErrorCode == 39901) {
			return nil, musicapi.ErrNoAudio
		}
		return nil, musicapi.ErrUnavailable
	}
	if json.Unmarshal(res.Body, dest) != nil {
		return nil, musicapi.ErrUnavailable
	}
	return res.Header, nil
}

type challenge struct {
	Key    string
	Device map[string]string
}

func (c *Client) LoginQR(ctx context.Context) (string, string, error) {
	var key struct{ Data struct{ QRCode string } }
	header, err := c.post(ctx, "/login/qr/key", map[string]any{}, &key)
	if err != nil {
		return "", "", err
	}
	if key.Data.QRCode == "" || len(key.Data.QRCode) > 512 {
		return "", "", musicapi.ErrUnavailable
	}
	// 沿用该次扫码由自建服务分配的设备信息，每份授权独立保存。
	pending := challenge{Key: key.Data.QRCode, Device: make(map[string]string)}
	for _, value := range header.Values("Set-Cookie") {
		cookie, err := http.ParseSetCookie(value)
		if err != nil {
			continue
		}
		switch cookie.Name {
		case "KUGOU_API_PLATFORM":
			if cookie.Value != "lite" {
				return "", "", ErrPlatform
			}
		case "KUGOU_API_MID", "KUGOU_API_GUID", "KUGOU_API_DEV", "KUGOU_API_MAC", "KUGOU_API_WEBGL", "dfid":
			pending.Device[cookie.Name] = cookie.Value
		}
	}
	var qr struct{ Data struct{ URL, Base64 string } }
	if _, err = c.post(ctx, "/login/qr/create", map[string]any{"key": pending.Key, "qrimg": true}, &qr); err != nil {
		return "", "", err
	}
	link, err := url.Parse(qr.Data.URL)
	if err != nil || link.Scheme != "https" || link.User != nil || link.Host != "h5.kugou.com" ||
		link.Path != "/apps/loginQRCode/html/index.html" || link.Query().Get("qrcode") != pending.Key ||
		!strings.HasPrefix(qr.Data.Base64, "data:image/png;base64,") || len(qr.Data.Base64) > 128<<10 {
		return "", "", musicapi.ErrUnavailable
	}
	raw, err := json.Marshal(pending)
	return string(raw), qr.Data.Base64, err
}

func (c *Client) CheckQR(ctx context.Context, key string) (string, string, error) {
	var pending challenge
	if json.Unmarshal([]byte(key), &pending) != nil || pending.Key == "" || pending.Device == nil {
		return "expired", "", nil
	}
	var result struct {
		Data struct {
			Status json.Number
			UserID json.Number
			Token  string
			DFID   string
		}
	}
	params := map[string]any{"key": pending.Key, "cookie": pending.Device}
	if _, err := c.post(ctx, "/login/qr/check", params, &result); err != nil {
		return "", "", err
	}
	switch result.Data.Status {
	case "0":
		return "expired", "", nil
	case "1":
		return "waiting", "", nil
	case "2":
		return "scanned", "", nil
	case "4":
		id, err := result.Data.UserID.Int64()
		if err != nil || id <= 0 || result.Data.Token == "" || len(result.Data.Token) > 4096 {
			return "", "", musicapi.ErrUnavailable
		}
	default:
		return "", "", musicapi.ErrUnavailable
	}
	// 网关的播放接口需要设备标识。只在站长确认登录时初始化一次。
	cookie := pending.Device
	if result.Data.DFID != "" {
		cookie["dfid"] = result.Data.DFID
	}
	if cookie["dfid"] == "" {
		var device struct{ Data struct{ DFID string } }
		if _, err := c.post(ctx, "/register/dev", map[string]any{"cookie": cookie}, &device); err != nil {
			return "", "", err
		}
		if device.Data.DFID == "" {
			return "", "", musicapi.ErrUnavailable
		}
		cookie["dfid"] = device.Data.DFID
	}
	cookie["userid"], cookie["token"] = result.Data.UserID.String(), result.Data.Token
	raw, err := json.Marshal(cookie)
	return "connected", string(raw), err
}

type membership struct {
	UserID  json.Number
	IsVIP   json.Number `json:"is_vip"`
	VIPType json.Number `json:"vip_type"`
	Plans   []struct {
		Business string      `json:"busi_type"`
		Product  string      `json:"product_type"`
		IsVIP    json.Number `json:"is_vip"`
	} `json:"busi_vip"`
}

func (m membership) active() bool {
	vipType, _ := m.VIPType.Int64()
	if m.IsVIP == "1" || (m.IsVIP == "" && vipType > 0) {
		return true
	}
	// 概念版赠送的会员也以 is_vip 为准，实际播放范围由逐曲响应决定。
	for _, plan := range m.Plans {
		if plan.IsVIP != "1" || (plan.Business != "" && plan.Business != "concept") {
			continue
		}
		switch plan.Product {
		case "svip", "tvip", "wvip":
			return true
		}
	}
	return false
}

func (c *Client) Profile(ctx context.Context, credential string) (musicapi.Profile, error) {
	var cookie map[string]string
	if json.Unmarshal([]byte(credential), &cookie) != nil || cookie["token"] == "" || cookie["userid"] == "" {
		return musicapi.Profile{}, musicapi.ErrExpired
	}
	params := map[string]any{"cookie": cookie}
	var user struct {
		Data struct {
			UserID   json.Number
			Nickname string
		}
	}
	if _, err := c.post(ctx, "/user/detail", params, &user); err != nil {
		return musicapi.Profile{}, err
	}
	id, err := user.Data.UserID.Int64()
	if err != nil || id <= 0 || user.Data.UserID.String() != cookie["userid"] {
		return musicapi.Profile{}, musicapi.ErrUnavailable
	}
	var vip struct{ Data *membership }
	if _, err := c.post(ctx, "/user/vip/detail", params, &vip); err != nil {
		return musicapi.Profile{}, err
	}
	if vip.Data == nil || (vip.Data.UserID != "" && vip.Data.UserID != user.Data.UserID) {
		return musicapi.Profile{}, musicapi.ErrUnavailable
	}
	profile := musicapi.Profile{UserID: id, Nickname: user.Data.Nickname}
	if vip.Data.active() {
		profile.VIPType = 1
	}
	return profile, nil
}

var songHash = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)

// SongHash 从 Meting 的曲目或播放链接中提取酷狗标识，保留旧的数字歌单 ID。
func SongHash(hash, rawURL string) string {
	if hash == "" {
		u, err := url.Parse(rawURL)
		if err != nil {
			return ""
		}
		q := u.Query()
		if q.Get("server") != "kugou" || q.Get("type") != "url" {
			return ""
		}
		hash = q.Get("id")
	}
	if !songHash.MatchString(hash) {
		return ""
	}
	return strings.ToLower(hash)
}

func (c *Client) Audio(ctx context.Context, hash, credential string) (musicapi.Audio, error) {
	if !songHash.MatchString(hash) || credential == "" {
		return musicapi.Audio{}, musicapi.ErrNoAudio
	}
	var result struct {
		URL         []string
		Hash        string
		StdHash     string `json:"std_hash"`
		ExtName     string
		PrivStatus  *int              `json:"priv_status"`
		FreePart    int               `json:"is_free_part"`
		FailProcess []json.RawMessage `json:"fail_process"`
	}
	params := map[string]any{"hash": hash, "quality": "128", "cookie": json.RawMessage(credential)}
	if _, err := c.post(ctx, "/song/url", params, &result); err != nil {
		return musicapi.Audio{}, err
	}
	if len(result.URL) == 0 || result.URL[0] == "" || (result.ExtName != "" && !strings.EqualFold(result.ExtName, "mp3")) ||
		(result.Hash != "" && !strings.EqualFold(result.Hash, hash) && !strings.EqualFold(result.StdHash, hash)) {
		return musicapi.Audio{}, musicapi.ErrNoAudio
	}
	preview := result.FreePart != 0 || len(result.FailProcess) > 0 || (result.PrivStatus != nil && *result.PrivStatus <= 0)
	return musicapi.Audio{URL: result.URL[0], Preview: preview}, nil
}
