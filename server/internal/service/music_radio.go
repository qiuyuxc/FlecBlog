package service

import (
	"context"
	"net/http"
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

// RequireRadio 每次请求都读开关，关闭后已签发的曲目凭证和缓存同样停止生效。
func (s *MusicService) RequireRadio(ctx context.Context) error {
	var enabled bool
	if err := s.db.WithContext(ctx).Raw(`SELECT EXISTS (SELECT 1 FROM theme_configs WHERE key = ? AND value = 'true')`, radioEnabledKey).Scan(&enabled).Error; err != nil {
		return err
	}
	if !enabled {
		return errcode.NotFound
	}
	return nil
}

// RadioSearch 只查询公开曲库，两个平台各自使用自己的搜索和播放权限。
func (s *MusicService) RadioSearch(ctx context.Context, provider, keyword string) ([]RadioTrack, error) {
	if provider != "netease" && provider != "kugou" {
		return nil, errcode.InvalidParams
	}
	if strings.TrimSpace(keyword) == "" || utf8.RuneCountInString(keyword) > 64 || strings.IndexFunc(keyword, unicode.IsControl) >= 0 {
		return nil, errcode.InvalidParams
	}
	keyword = strings.TrimSpace(keyword)
	source := musicSource{server: provider, id: keyword}
	if (provider == "netease" && s.netease == nil) || (provider == "kugou" && s.kugou == nil) {
		source.meting = s.settings.MetingAPI()
	}
	cacheKey := hashToken(provider + "\x00" + source.meting + "\x00" + keyword)
	value, err, _ := s.requests.Do("radio-search:"+cacheKey, func() (any, error) {
		s.mu.Lock()
		page, found := s.radioSearches[cacheKey]
		s.mu.Unlock()
		if found && time.Now().Before(page.until) {
			return page.tracks, nil
		}
		var songs []musicapi.Song
		var err error
		switch {
		case source.meting != "":
			songs, err = s.metingTracks(ctx, source, "search")
		case provider == "netease":
			songs, err = s.netease.Search(ctx, keyword)
		default:
			songs, err = s.kugou.Search(ctx, keyword)
		}
		if err != nil {
			return nil, err
		}
		tracks, err := s.radioTracks(provider, songs)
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

func (s *MusicService) radioTracks(provider string, songs []musicapi.Song) ([]RadioTrack, error) {
	tracks := make([]RadioTrack, 0, min(len(songs), radioPageSize))
	seen := make(map[string]bool)
	for _, song := range songs {
		identity := song.URL
		if song.ID > 0 {
			identity = strconv.FormatInt(song.ID, 10)
		} else if song.KugouHash != "" {
			identity = song.KugouHash
		}
		if identity == "" || seen[identity] || song.Name == "" {
			continue
		}
		seen[identity] = true
		key := hashToken("radio:" + provider + ":" + identity)[:32]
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
		track := MusicTrack{Key: key, Name: song.Name, Artist: song.Artist}
		if u, err := utils.ValidateURL(song.Cover); err == nil && u.User == nil && u.RawQuery == "" {
			u.Scheme = "https"
			u.Fragment = ""
			track.Cover = u.String()
		}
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

func (s *MusicService) radioSong(key, token string) (musicapi.Song, error) {
	var song musicapi.Song
	if len(key) != 32 || token == "" || s.radioCodec.Decode("radio:"+key, token, &song) != nil {
		return musicapi.Song{}, musicapi.ErrNoAudio
	}
	return song, nil
}

func (s *MusicService) ServeRadioAudio(w http.ResponseWriter, r *http.Request, key, token string) error {
	song, err := s.radioSong(key, token)
	if err != nil {
		return err
	}
	return s.serveSongAudio(w, r, "radio:"+key, song)
}

func (s *MusicService) RadioLyrics(ctx context.Context, key, token string) (string, error) {
	song, err := s.radioSong(key, token)
	if err != nil {
		return "", err
	}
	return s.songLyrics(ctx, song)
}
