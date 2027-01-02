package service

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"flec_blog/pkg/errcode"
	"flec_blog/pkg/kugou"
	"flec_blog/pkg/musicapi"
	"flec_blog/pkg/utils"
)

var kugouShareLink = regexp.MustCompile(`^https://t[0-9]+\.kugou\.com/[a-zA-Z0-9_-]{1,128}/?$`)
var kugouLinkInText = regexp.MustCompile(`https?://[a-zA-Z0-9.-]+\.kugou\.com/[a-zA-Z0-9_./?&=%+#~-]+`)

func validKugouPlaylistID(id string) bool {
	return playlistNumber.MatchString(id) || kugou.IsCollectionID(id)
}

// 自建歌单只提供曲目标识，按需查询公开试听，避免同名曲目串版。
func (s *MusicService) kugouPreview(ctx context.Context, song musicapi.Song) (musicapi.Audio, error) {
	if song.Name == "" {
		return musicapi.Audio{}, musicapi.ErrNoAudio
	}
	source := musicSource{server: "kugou", id: song.Name, meting: s.settings.MetingAPI()}
	matches, err := s.metingTracks(ctx, source, "search")
	if err != nil {
		return musicapi.Audio{}, err
	}
	for _, match := range matches {
		if match.KugouHash == song.KugouHash {
			return musicapi.Audio{URL: match.URL, Preview: true}, nil
		}
	}
	return musicapi.Audio{}, musicapi.ErrNoAudio
}

func kugouIDFromLink(link *url.URL) string {
	if link.User != nil || link.Port() != "" || (link.Scheme != "https" && link.Scheme != "http") ||
		!strings.HasSuffix(strings.ToLower(link.Hostname()), ".kugou.com") {
		return ""
	}
	// 自建歌单的 specialid 可能是 -2147483648，使用完整的全局标识。
	query := link.Query()
	for _, key := range []string{"global_specialid", "global_collection_id", "id"} {
		if id := query.Get(key); kugou.IsCollectionID(id) {
			return id
		}
	}
	if id := query.Get("specialid"); playlistNumber.MatchString(id) {
		return id
	}
	if file, ok := strings.CutPrefix(link.Path, "/yy/special/single/"); ok {
		if id := strings.TrimSuffix(file, ".html"); playlistNumber.MatchString(id) {
			return id
		}
	}
	return ""
}

// 在站长保存配置时解析一次，只将歌单 ID 写入数据库。
func normalizeKugouPlaylistID(ctx context.Context, input string) (string, error) {
	value := strings.TrimSpace(input)
	if value == "" || validKugouPlaylistID(value) {
		return value, nil
	}
	invalid := errcode.InvalidParams.WithKey("music.invalidKugouID").WithMsg("请填写酷狗公开歌单的数字 ID、自建歌单 ID 或歌单分享链接")
	if len(value) > 4096 {
		return "", invalid
	}
	link, err := url.Parse(kugouLinkInText.FindString(value))
	if err != nil || link.Host == "" {
		return "", invalid
	}
	// 仅请求酷狗短链本身，直接读取跳转目标中的 ID。
	short := "https://" + link.Host + link.Path
	if kugouShareLink.MatchString(short) {
		client := utils.NewSafeHTTPClient(10 * time.Second)
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		res, err := utils.SafeGet(ctx, short, client)
		if err != nil {
			return "", errcode.ServerError.WithKey("music.unavailable").WithMsg("酷狗分享链接暂时无法访问")
		}
		res.Body.Close()
		link, err = res.Location()
		if err != nil || res.StatusCode < 300 || res.StatusCode >= 400 {
			return "", invalid
		}
	}
	if id := kugouIDFromLink(link); id != "" {
		return id, nil
	}
	return "", invalid
}
