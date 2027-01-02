// Package netease 对接 Flec 音乐网关和独立的 NeteaseCloudMusicApi。
package netease

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"flec_blog/pkg/musicapi"
)

const songURLPath = "/song/url"

var (
	ErrUnavailable = musicapi.ErrUnavailable
	ErrExpired     = musicapi.ErrExpired
	ErrLimited     = musicapi.ErrLimited
	ErrNoAudio     = musicapi.ErrNoAudio
)

type Profile = musicapi.Profile
type Song = musicapi.Song
type Audio = musicapi.Audio

type Client struct {
	gateway  *musicapi.Gateway
	resumeAt atomic.Int64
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

// 登录状态和音源按当次授权读取。凭据仅随 POST 正文发送给指定服务。
func (c *Client) post(ctx context.Context, path string, body map[string]string, dest any) error {
	if c == nil {
		return ErrUnavailable
	}
	if path != "/logout" && time.Now().Unix() < c.resumeAt.Load() {
		return ErrLimited
	}
	res, err := c.gateway.Post(ctx, path, body)
	if err != nil {
		return err
	}
	raw := res.Body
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
			c.resumeAt.Store(res.RetryAt())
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

type album struct{ Name, PicURL string }

type track struct {
	ID        int64
	Name      string
	Ar        []struct{ Name string }
	Al, Album album
	Dt        int
}

func (t track) song() Song {
	artists := make([]string, 0, len(t.Ar))
	for _, artist := range t.Ar {
		artists = append(artists, artist.Name)
	}
	return Song{
		ID: t.ID, Name: t.Name, Artist: strings.Join(artists, " / "), Duration: t.Dt / 1000,
		Album: cmp.Or(t.Al.Name, t.Album.Name), Cover: cmp.Or(t.Al.PicURL, t.Album.PicURL),
	}
}

// Tracks 读取动态中的单曲、专辑或歌手热门歌曲，按曲目 ID 一一匹配播放权限。
func (c *Client) Tracks(ctx context.Context, kind, id string) ([]Song, error) {
	var result struct {
		Songs, HotSongs []track
		Album           album
	}
	path, param := "", "id"
	switch kind {
	case "song":
		path, param = "/song/detail", "ids"
	case "album":
		path = "/album"
	case "artist":
		path = "/artists"
	default:
		return nil, ErrNoAudio
	}
	if err := c.post(ctx, path, map[string]string{param: id}, &result); err != nil {
		return nil, err
	}
	items := result.Songs
	if kind == "artist" {
		items = result.HotSongs
	}
	songs := make([]Song, 0, len(items))
	for _, item := range items {
		if item.ID <= 0 || (kind == "song" && strconv.FormatInt(item.ID, 10) != id) {
			continue
		}
		song := item.song()
		if kind == "album" && song.Cover == "" {
			song.Cover = result.Album.PicURL
		}
		songs = append(songs, song)
	}
	if len(songs) == 0 {
		return nil, ErrNoAudio
	}
	return songs, nil
}

// Search 仅搜索公开单曲，授权留到播放时按曲目校验。
func (c *Client) Search(ctx context.Context, keyword string) ([]Song, error) {
	var response struct{ Result struct{ Songs []track } }
	params := map[string]string{"keywords": keyword, "type": "1", "limit": "20"}
	if err := c.post(ctx, "/cloudsearch", params, &response); err != nil {
		return nil, err
	}
	songs := make([]Song, 0, len(response.Result.Songs))
	for _, item := range response.Result.Songs {
		if item.ID > 0 && item.Name != "" {
			songs = append(songs, item.song())
		}
	}
	return songs, nil
}

// 榜单也是公开歌单。曲目、封面和歌词请求均使用访客身份。
func (c *Client) Playlist(ctx context.Context, id string) ([]Song, error) {
	// 多取一首判断是否有下一页，避免整页歌单额外请求空页。
	const pageSize = 500
	const maxTracks = 10000
	var songs []Song
	for offset := 0; offset < maxTracks; offset += pageSize {
		var page struct{ Songs []track }
		params := map[string]string{"id": id, "limit": strconv.Itoa(pageSize + 1), "offset": strconv.Itoa(offset)}
		if err := c.post(ctx, "/playlist/track/all", params, &page); err != nil {
			return nil, err
		}
		for _, song := range page.Songs[:min(len(page.Songs), pageSize)] {
			if song.ID <= 0 {
				continue
			}
			songs = append(songs, song.song())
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
