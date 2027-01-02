package service

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"flec_blog/pkg/errcode"
	"flec_blog/pkg/musicapi"
	"flec_blog/pkg/utils"
)

const (
	radioEnabledKey = "music_radio_enabled"
	radioSourceKey  = "music_radio_source"
	radioPageSize   = 20
)

// RadioTrack 仅返回展示信息和本站签发的短期曲目凭证。
type RadioTrack struct {
	MusicTrack
	Provider string `json:"provider"`
	Album    string `json:"album,omitempty"`
	Duration int    `json:"duration,omitempty"`
	Token    string `json:"token"`
}

type radioSearchPage struct {
	tracks []RadioTrack
	until  time.Time
}

func validRadioSource(value string) bool {
	return value == "all" || value == "netease" || value == "kugou"
}

// RadioSource 在同一查询中读取电台开关和平台。旧站点仅设置过开关，默认允许两个平台。
func (s *MusicService) RadioSource(ctx context.Context) (string, error) {
	var source string
	err := s.db.WithContext(ctx).Raw(`SELECT COALESCE((SELECT value FROM theme_configs WHERE key = ?), 'all')
		FROM theme_configs WHERE key = ? AND value = 'true'`, radioSourceKey, radioEnabledKey).Scan(&source).Error
	if err != nil {
		return "", err
	}
	if !validRadioSource(source) {
		return "", errcode.NotFound
	}
	return source, nil
}

func (s *MusicService) searchSource(provider, keyword string) (musicSource, error) {
	if provider != "netease" && provider != "kugou" {
		return musicSource{}, errcode.InvalidParams
	}
	if strings.TrimSpace(keyword) == "" || utf8.RuneCountInString(keyword) > 64 || strings.IndexFunc(keyword, unicode.IsControl) >= 0 {
		return musicSource{}, errcode.InvalidParams
	}
	source := musicSource{server: provider, id: strings.TrimSpace(keyword)}
	if (provider == "netease" && s.netease == nil) || (provider == "kugou" && s.kugou == nil) {
		source.meting = s.settings.MetingAPI()
	}
	return source, nil
}

// RadioSearch 只查询公开曲库，两个平台各自使用自己的搜索和播放权限。
func (s *MusicService) RadioSearch(ctx context.Context, provider, keyword string) ([]RadioTrack, error) {
	source, err := s.searchSource(provider, keyword)
	if err != nil {
		return nil, err
	}
	cacheKey := hashToken(provider + "\x00" + source.meting + "\x00" + source.id)
	value, err, _ := s.requests.Do("radio-search:"+cacheKey, func() (any, error) {
		s.mu.Lock()
		page, found := s.radioSearches[cacheKey]
		s.mu.Unlock()
		if found && time.Now().Before(page.until) {
			return page.tracks, nil
		}
		songs, err := s.searchSongs(ctx, source)
		if err != nil {
			return nil, err
		}
		tracks, err := s.radioTracks(source, songs)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, exists := s.radioSearches[cacheKey]; !exists && len(s.radioSearches) >= 128 {
			oldest := ""
			for key, cached := range s.radioSearches {
				if oldest == "" || cached.until.Before(s.radioSearches[oldest].until) {
					oldest = key
				}
			}
			delete(s.radioSearches, oldest)
		}
		s.radioSearches[cacheKey] = radioSearchPage{tracks: tracks, until: time.Now().Add(3 * time.Minute)}
		return tracks, nil
	})
	if err != nil {
		return nil, err
	}
	return value.([]RadioTrack), nil
}

func (s *MusicService) searchSongs(ctx context.Context, source musicSource) ([]musicapi.Song, error) {
	if source.meting != "" {
		return s.metingTracks(ctx, source, "search")
	}
	if source.server == "netease" {
		return s.netease.Search(ctx, source.id)
	}
	return s.kugou.Search(ctx, source.id)
}

func radioTrackKey(provider string, song musicapi.Song) string {
	identity := song.URL
	if song.ID > 0 {
		identity = strconv.FormatInt(song.ID, 10)
	} else if song.KugouHash != "" {
		identity = song.KugouHash
	}
	if identity == "" {
		return ""
	}
	return hashToken("radio:" + provider + ":" + identity)[:32]
}

func (s *MusicService) radioTracks(source musicSource, songs []musicapi.Song) ([]RadioTrack, error) {
	provider := source.server
	tracks := make([]RadioTrack, 0, min(len(songs), radioPageSize))
	seen := make(map[string]bool)
	for _, song := range songs {
		key := radioTrackKey(provider, song)
		if key == "" || seen[key] || song.Name == "" {
			continue
		}
		seen[key] = true
		// 只封装解析所需的公开数据。每次播放再读取对应平台的当前授权。
		ref := musicapi.Song{ID: song.ID, KugouHash: song.KugouHash, URL: song.URL}
		if song.KugouHash != "" {
			ref.Name = song.Name // 未授权时按曲名查找同一标识的试听版本。
		}
		// 部分 Meting 实例直接返回整篇歌词。超长歌词不应影响音频或同页其他曲目。
		if len(song.Lyric) <= 1024 {
			ref.Lyric = song.Lyric
		}
		token, err := s.radioCodec.Encode("radio:"+key, ref)
		if err != nil {
			continue
		}
		track := MusicTrack{Key: key, Name: song.Name, Artist: song.Artist, Cover: source.displayCover(song.Cover)}
		tracks = append(tracks, RadioTrack{MusicTrack: track, Provider: provider, Album: song.Album, Duration: song.Duration, Token: token})
		if len(tracks) == radioPageSize {
			break
		}
	}
	if len(seen) > 0 && len(tracks) == 0 {
		return nil, musicapi.ErrUnavailable
	}
	return tracks, nil
}

var (
	coverSize    = regexp.MustCompile(`^\d{1,5}([xy]\d{1,5})?$`)
	metingPicID  = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
	metingPicSig = regexp.MustCompile(`^[a-fA-F0-9]{32,64}$`)
)

// 只保存长期有效的图片和尺寸参数。Meting 的临时封面由当前曲目重新取得。
func musicCover(raw string) string {
	return musicSource{}.displayCover(raw)
}

func (source musicSource) displayCover(raw string) string {
	raw = strings.ReplaceAll(strings.TrimSpace(raw), "{size}", "400")
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	u, err := utils.ValidateURL(raw)
	if err != nil || u.User != nil || len(raw) > 2048 {
		return ""
	}
	if u.RawQuery != "" && !source.coverQuery(u) {
		return ""
	}
	u.Scheme = "https"
	u.Fragment = ""
	return u.String()
}

func (source musicSource) coverQuery(u *url.URL) bool {
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for _, values := range q {
		if len(values) != 1 {
			return false
		}
	}
	if len(q) == 1 {
		return coverSize.MatchString(q.Get("param")) || coverSize.MatchString(q.Get("size"))
	}
	// 仅接受本站配置的 Meting 为该平台返回的公开图片链接，排除音源和其他查询参数。
	api, err := url.Parse(source.meting)
	if err != nil || api.Host != u.Host || api.Path != u.Path || q.Get("type") != "pic" ||
		q.Get("server") != source.server || !metingPicID.MatchString(q.Get("id")) {
		return false
	}
	return len(q) == 3 || (len(q) == 4 && metingPicSig.MatchString(q.Get("auth")))
}

func (s *MusicService) radioSong(source, key, token string) (musicapi.Song, error) {
	var song musicapi.Song
	if len(key) != 32 || token == "" || s.radioCodec.Decode("radio:"+key, token, &song) != nil {
		return musicapi.Song{}, musicapi.ErrNoAudio
	}
	// 凭证签发时的曲目标识已经包含平台，Meting 试听和旧版凭证也能按当前设置校验。
	if source != "all" && radioTrackKey(source, song) != key {
		return musicapi.Song{}, errcode.NotFound
	}
	return song, nil
}

func (s *MusicService) ServeRadioAudio(w http.ResponseWriter, r *http.Request, source, key, token string) error {
	song, err := s.radioSong(source, key, token)
	if err != nil {
		return err
	}
	return s.serveSongAudio(w, r, "radio:"+key, song)
}

func (s *MusicService) RadioLyrics(ctx context.Context, source, key, token string) (string, error) {
	song, err := s.radioSong(source, key, token)
	if err != nil {
		return "", err
	}
	return s.songLyrics(ctx, song)
}
