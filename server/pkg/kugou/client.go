// Package kugou 对接 Flec 音乐网关和独立的酷狗概念版服务。
package kugou

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"flec_blog/pkg/musicapi"
)

var ErrPlatform = errors.New("请使用 Flec 音乐网关或将独立酷狗服务的 platform 设置为 lite")

type Client struct {
	gateway  *musicapi.Gateway
	resumeAt atomic.Int64
}

// 网关不同版本会将状态码和账号 ID 作为数字或字符串返回。
type apiNumber int64

func (n *apiNumber) UnmarshalJSON(raw []byte) error {
	value := string(raw)
	if len(raw) > 0 && raw[0] == '"' {
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
		value = strings.TrimSpace(value)
	}
	if value == "" || value == "null" {
		*n = 0
		return nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return err
	}
	*n = apiNumber(parsed)
	return nil
}

func New(endpoint string) *Client {
	return NewWithToken(endpoint, "")
}

func NewWithToken(endpoint, token string) *Client {
	gateway := musicapi.NewGatewayWithToken(endpoint, token)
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
		Status    *apiNumber
		Code      apiNumber
		ErrorCode apiNumber `json:"error_code"`
		ErrCode   apiNumber
	}
	decodeErr := json.Unmarshal(res.Body, &result)
	for _, code := range []apiNumber{apiNumber(res.StatusCode), result.ErrorCode, result.ErrCode} {
		switch code {
		case 429, 20014, 20028, 20030, 34139:
			c.resumeAt.Store(res.RetryAt())
			return nil, musicapi.ErrLimited
		case 401, 20017, 20018:
			return nil, musicapi.ErrExpired
		}
	}
	// 兼容只用 code=200 表示成功的网关。酷狗明确给出 status 时以其为准。
	success := result.Code == 200 && (path == "/login/qr/create" || path == "/user/detail" || path == "/user/vip/detail")
	if path == "/search/lyric" || path == "/lyric" {
		success = result.Status != nil && *result.Status == 200
	} else if result.Status != nil {
		success = *result.Status == 1
	}
	// 独立服务会保留歌词查询的成功码 errcode=200。
	validCode := result.ErrCode == 0 || (path == "/search/lyric" && result.ErrCode == 200)
	if decodeErr != nil || res.StatusCode != http.StatusOK || result.ErrorCode != 0 || !validCode || !success {
		denied := result.Status != nil && (*result.Status == 2 || *result.Status == 3)
		if path == "/playlist/track/all" && denied {
			return nil, musicapi.ErrNoAudio
		}
		if path == "/song/url" && (denied || result.ErrorCode == 39901 || result.ErrCode == 39901) {
			return nil, musicapi.ErrNoAudio
		}
		return nil, musicapi.ErrUnavailable
	}
	if json.Unmarshal(res.Body, dest) != nil {
		slog.WarnContext(ctx, "酷狗接口响应字段格式异常", "path", path)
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
	if appID := link.Query().Get("appid"); appID != "" && appID != "3116" {
		return "", "", ErrPlatform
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

type accountIdentity struct {
	UserID      apiNumber
	SnakeUserID apiNumber `json:"user_id"`
}

// 概念版的个人详情可省略 userid 或返回空值。扫码确认的 userid 是授权主体。
func (a accountIdentity) matches(id int64) bool {
	return (a.UserID == 0 || int64(a.UserID) == id) && (a.SnakeUserID == 0 || int64(a.SnakeUserID) == id)
}

type membership struct {
	accountIdentity
	IsVIP   *apiNumber `json:"is_vip"`
	VIPType apiNumber  `json:"vip_type"`
	Plans   []struct {
		Business string    `json:"busi_type"`
		Product  string    `json:"product_type"`
		IsVIP    apiNumber `json:"is_vip"`
	} `json:"busi_vip"`
}

func (m membership) active() bool {
	if (m.IsVIP != nil && *m.IsVIP == 1) || (m.IsVIP == nil && m.VIPType > 0) {
		return true
	}
	// 概念版赠送的会员也以 is_vip 为准，实际播放范围由逐曲响应决定。
	for _, plan := range m.Plans {
		if plan.IsVIP != 1 || (plan.Business != "" && plan.Business != "concept") {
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
	if json.Unmarshal([]byte(credential), &cookie) != nil || cookie["token"] == "" {
		return musicapi.Profile{}, musicapi.ErrExpired
	}
	id, err := strconv.ParseInt(cookie["userid"], 10, 64)
	if err != nil || id <= 0 {
		return musicapi.Profile{}, musicapi.ErrExpired
	}
	params := map[string]any{"cookie": cookie}
	var user struct {
		Data struct {
			accountIdentity
			Nickname    json.RawMessage
			NickNameAlt json.RawMessage `json:"nick_name"`
		}
	}
	if _, err := c.post(ctx, "/user/detail", params, &user); err != nil {
		return musicapi.Profile{}, err
	}
	if !user.Data.matches(id) {
		slog.WarnContext(ctx, "酷狗用户详情与扫码账号不一致")
		return musicapi.Profile{}, musicapi.ErrUnavailable
	}
	var vip struct{ Data *membership }
	if _, err := c.post(ctx, "/user/vip/detail", params, &vip); err != nil {
		return musicapi.Profile{}, err
	}
	if vip.Data == nil || !vip.Data.matches(id) {
		slog.WarnContext(ctx, "酷狗会员信息缺失或与扫码账号不一致")
		return musicapi.Profile{}, musicapi.ErrUnavailable
	}
	// 昵称仅供后台展示，缺失或格式异常时由后台显示平台名。
	profile := musicapi.Profile{UserID: id}
	_ = json.Unmarshal(user.Data.Nickname, &profile.Nickname)
	if profile.Nickname == "" {
		_ = json.Unmarshal(user.Data.NickNameAlt, &profile.Nickname)
	}
	if vip.Data.active() {
		profile.VIPType = 1
	}
	return profile, nil
}

var songHash = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)

// Search 只读取公开搜索结果的标准音质标识。
func (c *Client) Search(ctx context.Context, keyword string) ([]musicapi.Song, error) {
	var response struct {
		Data struct {
			Lists []struct {
				FileHash, SongName, SingerName, AlbumName string
				Image, AlbumImage                         string
				Duration                                  apiNumber
			}
		}
	}
	params := map[string]any{"keywords": keyword, "type": "song", "pagesize": 20}
	if _, err := c.post(ctx, "/search", params, &response); err != nil {
		return nil, err
	}
	songs := make([]musicapi.Song, 0, len(response.Data.Lists))
	for _, item := range response.Data.Lists {
		if !songHash.MatchString(item.FileHash) || item.SongName == "" {
			continue
		}
		cover := item.Image
		if cover == "" {
			cover = item.AlbumImage
		}
		songs = append(songs, musicapi.Song{
			KugouHash: strings.ToLower(item.FileHash), Name: item.SongName, Artist: item.SingerName,
			Album: item.AlbumName, Cover: coverURL(cover), Duration: int(item.Duration),
		})
	}
	return songs, nil
}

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
		PrivStatus  *apiNumber        `json:"priv_status"`
		FreePart    apiNumber         `json:"is_free_part"`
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

var collectionID = regexp.MustCompile(`^collection_(?:[0-9]{1,19}_){3}[0-9]{1,19}$`)

func IsCollectionID(id string) bool {
	return collectionID.MatchString(id)
}

type collectionSong struct {
	Hash       string
	Name       string
	Cover      string
	Shield     apiNumber
	SingerInfo []struct {
		Name string
	}
	TransParam struct {
		UnionCover string `json:"union_cover"`
	} `json:"trans_param"`
}

func (item collectionSong) song() musicapi.Song {
	artists := make([]string, 0, len(item.SingerInfo))
	for _, singer := range item.SingerInfo {
		if name := strings.TrimSpace(singer.Name); name != "" {
			artists = append(artists, name)
		}
	}
	name := strings.TrimSpace(item.Name)
	if prefix, title, ok := strings.Cut(name, " - "); ok && title != "" {
		name = strings.TrimSpace(title)
		if len(artists) == 0 {
			artists = append(artists, strings.TrimSpace(prefix))
		}
	}
	cover := item.Cover
	if cover == "" {
		cover = item.TransParam.UnionCover
	}
	return musicapi.Song{
		Name:      name,
		Artist:    strings.Join(artists, "、"),
		Cover:     coverURL(cover),
		KugouHash: strings.ToLower(item.Hash),
	}
}

func coverURL(cover string) string {
	if strings.HasPrefix(cover, "http://") {
		cover = "https://" + strings.TrimPrefix(cover, "http://")
	}
	return strings.ReplaceAll(cover, "{size}", "400")
}

// Collection 按 global_specialid 匿名读取公开自建歌单，授权只参与逐曲播放。
func (c *Client) Collection(ctx context.Context, id string) ([]musicapi.Song, error) {
	if !IsCollectionID(id) {
		return nil, musicapi.ErrNoAudio
	}
	const pageSize = 200
	const maxTracks = 10000
	var songs []musicapi.Song
	for offset := 0; offset < maxTracks; offset += pageSize {
		var page struct {
			Data struct {
				Count    apiNumber
				Begin    *apiNumber `json:"begin_idx"`
				ListInfo struct {
					Private apiNumber `json:"is_pri"`
					ID      string    `json:"global_collection_id"`
				} `json:"list_info"`
				Songs []collectionSong
			}
		}
		params := map[string]any{"id": id, "page": offset/pageSize + 1, "pagesize": pageSize}
		if _, err := c.post(ctx, "/playlist/track/all", params, &page); err != nil {
			return nil, err
		}
		data := page.Data
		if data.ListInfo.Private != 0 || (data.ListInfo.ID != "" && data.ListInfo.ID != id) {
			return nil, musicapi.ErrNoAudio
		}
		if data.Begin != nil && int(*data.Begin) != offset {
			return nil, musicapi.ErrUnavailable
		}
		for _, item := range data.Songs[:min(len(data.Songs), pageSize)] {
			if item.Shield == 0 && songHash.MatchString(item.Hash) {
				songs = append(songs, item.song())
			}
		}
		// 上游的 count 和 begin_idx 包含没有 hash 的屏蔽行。
		if len(data.Songs) < pageSize || (data.Count > 0 && apiNumber(offset+pageSize) >= data.Count) {
			break
		}
	}
	if len(songs) == 0 {
		return nil, musicapi.ErrNoAudio
	}
	return songs, nil
}

// Lyrics 以曲目 hash 查询公开歌词。下载参数只在服务端与音乐网关之间传递。
func (c *Client) Lyrics(ctx context.Context, hash string) (string, error) {
	if !songHash.MatchString(hash) {
		return "", musicapi.ErrNoAudio
	}
	var search struct {
		Candidates []struct {
			ID        json.Number
			AccessKey string
		}
	}
	if _, err := c.post(ctx, "/search/lyric", map[string]any{"hash": hash}, &search); err != nil {
		return "", err
	}
	if len(search.Candidates) == 0 {
		return "", nil
	}
	match := search.Candidates[0]
	if id, err := match.ID.Int64(); err != nil || id <= 0 || match.AccessKey == "" || len(match.AccessKey) > 512 {
		return "", musicapi.ErrUnavailable
	}
	params := map[string]any{"id": match.ID.String(), "accesskey": match.AccessKey, "fmt": "lrc", "decode": true}
	var lyric struct{ DecodeContent string }
	if _, err := c.post(ctx, "/lyric", params, &lyric); err != nil {
		return "", err
	}
	if len(lyric.DecodeContent) > 256<<10 {
		return "", musicapi.ErrUnavailable
	}
	return lyric.DecodeContent, nil
}
