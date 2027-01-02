package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"flec_blog/config"
	"flec_blog/pkg/auth"
	"flec_blog/pkg/kugou"
	"flec_blog/pkg/musicapi"
	"flec_blog/pkg/netease"
	"flec_blog/pkg/utils"

	"github.com/gorilla/securecookie"
	"github.com/ulule/limiter/v3"
	"github.com/ulule/limiter/v3/drivers/store/memory"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
)

// 网易云官方榜单是固定 ID 的公开歌单，曲目随榜单更新。
var musicCharts = map[string]string{
	"hot":      "3778678",
	"new":      "3779629",
	"rising":   "19723756",
	"original": "2884035",
}

var playlistNumber = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)

func playlistID(server, chart, id string) string {
	switch server {
	case "netease_top":
		if selected := musicCharts[chart]; selected != "" {
			return selected
		}
		return musicCharts["hot"]
	case "netease", "":
		return strings.TrimSpace(id)
	default:
		return ""
	}
}

func publicMusicConfig(values map[string]any) {
	// 只公开选中的来源。酷狗的歌单号和概念版分享链接单独保存。
	switch values["music_server"] {
	case "netease_top":
		chart, _ := values["music_chart"].(string)
		values["music_id"] = playlistID("netease_top", chart, "")
		values["music_server"] = "netease"
	case "kugou":
		id, _ := values["music_kugou_id"].(string)
		if kugou.IsCollectionID(id) {
			// 自建歌单标识含创建者账号，前台只需要一个能区分歌单的缓存键。
			id = hashToken("kugou:" + id)[:32]
		}
		values["music_id"] = id
	}
	share, _ := values["music_kugou_share"].(string)
	if values["music_server"] != "kugou" || !kugouShareLink.MatchString(share) {
		delete(values, "music_kugou_share")
	}
	delete(values, "music_kugou_id")
	delete(values, "music_chart")
	values["music_managed"] = true
}

type MusicService struct {
	db         *gorm.DB
	settings   *SettingService
	netease    *netease.Client
	kugou      *kugou.Client
	codec      *securecookie.SecureCookie
	radioCodec *securecookie.SecureCookie
	media      *http.Client
	streaming  *http.Client
	requests   singleflight.Group
	playLimit  *limiter.Limiter

	Authorizations map[string]*MusicAuthorization
	mu             sync.Mutex
	playlist       *musicPlaylist
	streams        map[string]musicStream
	radioSearches  map[string]radioSearchPage
	momentLists    map[string]*musicPlaylist
}

func NewMusicService(db *gorm.DB, settings *SettingService, cfg *config.Config) *MusicService {
	// 旧地址继续绑定原授权。聚合网关的访问令牌仅随对应的内网请求发送。
	endpoint := func(provider, override string) (string, string) {
		if override != "" || cfg.MusicGatewayURL == "" {
			return override, ""
		}
		return cfg.MusicGatewayURL + "/" + provider, cfg.MusicGatewayToken
	}
	neteaseURL, neteaseToken := endpoint("netease", cfg.NeteaseAPIURL)
	kugouURL, kugouToken := endpoint("kugou", cfg.KugouAPIURL)
	media := utils.NewSafeHTTPClient(30 * time.Second)
	s := &MusicService{
		db: db, settings: settings,
		netease:       netease.NewWithToken(neteaseURL, neteaseToken),
		kugou:         kugou.NewWithToken(kugouURL, kugouToken),
		codec:         auth.Codec(cfg.JWT.Secret, 0).MaxLength(32 << 10),
		radioCodec:    auth.Codec(cfg.JWT.Secret, 6*time.Hour),
		radioSearches: make(map[string]radioSearchPage),
		momentLists:   make(map[string]*musicPlaylist),
		media:         media,
		// 音频下载可能随浏览器播放进度持续数分钟，复用相同的拨号和重定向检查。
		streaming: &http.Client{Transport: media.Transport, CheckRedirect: media.CheckRedirect, Timeout: 15 * time.Minute},
		playLimit: limiter.New(memory.NewStore(), limiter.Rate{Period: time.Minute, Limit: 30}),
		streams:   make(map[string]musicStream),
	}
	s.Authorizations = map[string]*MusicAuthorization{
		"netease": {music: s, provider: "netease", endpoint: neteaseURL},
		"kugou":   {music: s, provider: "kugou", endpoint: kugouURL},
	}
	if s.netease != nil {
		s.Authorizations["netease"].client = s.netease
	}
	if s.kugou != nil {
		s.Authorizations["kugou"].client = s.kugou
	}
	return s
}

type MusicTrack struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Artist string `json:"artist"`
	Cover  string `json:"cover"`
}

type musicSource struct {
	server string
	id     string
	meting string
}

type musicPlaylist struct {
	source musicSource
	until  time.Time
	tracks []MusicTrack
	songs  map[string]musicapi.Song
}

// 每次播放先读取当前选择。切换平台或榜单时，即使浏览器仍有旧列表也无法继续解析旧曲目。
func (s *MusicService) source(ctx context.Context) (musicSource, error) {
	var rows []struct{ Key, Value string }
	err := s.db.WithContext(ctx).Table("theme_configs").Select("key, value").
		Where("key IN ?", []string{"music_server", "music_id", "music_chart", "music_kugou_id"}).Find(&rows).Error
	if err != nil {
		return musicSource{}, err
	}
	config := make(map[string]string, len(rows))
	for _, row := range rows {
		config[row.Key] = row.Value
	}
	source := musicSource{server: "netease"}
	if config["music_server"] == "kugou" {
		source.server = "kugou"
		source.id = config["music_kugou_id"]
		if !validKugouPlaylistID(source.id) {
			return musicSource{}, musicapi.ErrNoAudio
		}
	} else {
		source.id = playlistID(config["music_server"], config["music_chart"], config["music_id"])
		if !playlistNumber.MatchString(source.id) {
			return musicSource{}, musicapi.ErrNoAudio
		}
	}
	if source.server == "kugou" || s.netease == nil {
		source.meting = s.settings.MetingAPI()
	}
	return source, nil
}

func (s *MusicService) currentPlaylist(ctx context.Context) (*musicPlaylist, error) {
	source, err := s.source(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	playlist := s.playlist
	s.mu.Unlock()
	if playlist != nil && playlist.source == source && time.Now().Before(playlist.until) {
		return playlist, nil
	}
	// 保留已打开的网易云歌单中的曲目标识，其他平台使用独立的缓存键。
	listKey := source.id
	if source.server != "netease" {
		listKey = source.server + ":" + source.id
	}
	result, err, _ := s.requests.Do("playlist:"+listKey+":"+source.meting, func() (any, error) {
		songs, err := s.playlistSongs(ctx, source)
		if err != nil {
			return nil, err
		}
		list, err := buildMusicPlaylist(source, listKey, songs)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		s.playlist = list
		s.mu.Unlock()
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return result.(*musicPlaylist), nil
}

func (s *MusicService) playlistSongs(ctx context.Context, source musicSource) ([]musicapi.Song, error) {
	if source.server == "kugou" && kugou.IsCollectionID(source.id) {
		return s.kugou.Collection(ctx, source.id)
	}
	if source.meting != "" {
		return s.metingTracks(ctx, source, "playlist")
	}
	return s.netease.Playlist(ctx, source.id)
}

func buildMusicPlaylist(source musicSource, listKey string, songs []musicapi.Song) (*musicPlaylist, error) {
	list := &musicPlaylist{source: source, until: time.Now().Add(5 * time.Minute), songs: make(map[string]musicapi.Song)}
	for index, song := range songs {
		identity := strconv.FormatInt(song.ID, 10)
		if song.KugouHash != "" {
			identity = song.KugouHash
		} else if song.ID == 0 {
			// Meting 的临时链接会轮换，同名曲目的不同版本也应有独立的缓存。
			identity = source.meting + "\x00" + strconv.Itoa(index) + "\x00" + song.Name + "\x00" + song.Artist
		}
		key := hashToken(listKey + "\x00" + identity)[:32]
		if _, ok := list.songs[key]; ok {
			continue
		}
		list.songs[key] = song
		list.tracks = append(list.tracks, MusicTrack{Key: key, Name: song.Name, Artist: song.Artist, Cover: song.Cover})
	}
	if len(list.tracks) == 0 {
		return nil, musicapi.ErrNoAudio
	}
	return list, nil
}

func (s *MusicService) Playlist(ctx context.Context) ([]MusicTrack, error) {
	list, err := s.currentPlaylist(ctx)
	if err != nil {
		return nil, err
	}
	return list.tracks, nil
}

// 访客只提交当前列表中的曲目标识，不能指定外部 URL、歌单或任意歌曲 ID。
func (s *MusicService) findSong(ctx context.Context, key string) (musicapi.Song, error) {
	if len(key) != 32 {
		return musicapi.Song{}, musicapi.ErrNoAudio
	}
	list, err := s.currentPlaylist(ctx)
	if err != nil {
		return musicapi.Song{}, err
	}
	song, ok := list.songs[key]
	if !ok {
		return musicapi.Song{}, musicapi.ErrNoAudio
	}
	return song, nil
}

func (s *MusicService) metingTracks(ctx context.Context, source musicSource, kind string) ([]musicapi.Song, error) {
	u, err := utils.ValidateURL(source.meting)
	if err != nil {
		return nil, musicapi.ErrUnavailable
	}
	query := u.Query()
	query.Set("server", source.server)
	query.Set("type", kind)
	query.Set("id", source.id)
	u.RawQuery = query.Encode()
	res, err := utils.SafeGet(ctx, u.String(), s.media)
	if err != nil {
		return nil, musicapi.ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, musicapi.ErrUnavailable
	}
	const maxSize = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if err != nil || len(raw) > maxSize {
		return nil, musicapi.ErrUnavailable
	}
	// 与旧播放器一致，兼容只返回单个曲目对象的 Meting 服务。
	type entry struct {
		Name, Title, Artist, Author, Pic, Cover, URL, LRC, Hash string
		ID                                                      json.RawMessage
	}
	var entries []entry
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 && raw[0] == '{' {
		entries = make([]entry, 1)
		err = json.Unmarshal(raw, &entries[0])
	} else {
		err = json.Unmarshal(raw, &entries)
	}
	if err != nil {
		return nil, musicapi.ErrUnavailable
	}
	songs := make([]musicapi.Song, 0, len(entries))
	for _, item := range entries {
		if item.URL == "" {
			continue
		}
		if item.Name == "" {
			item.Name = item.Title
		}
		if item.Artist == "" {
			item.Artist = item.Author
		}
		if item.Pic == "" {
			item.Pic = item.Cover
		}
		song := musicapi.Song{Name: item.Name, Artist: item.Artist, Cover: item.Pic, URL: item.URL, Lyric: item.LRC}
		if kind == "search" {
			song.MetingID = metingSelectionID(source.server, item.ID, item.Hash, item.URL)
		}
		if source.server == "kugou" && s.kugou != nil {
			song.KugouHash = kugou.SongHash(item.Hash, item.URL)
		}
		songs = append(songs, song)
	}
	return songs, nil
}

func (s *MusicService) Lyrics(ctx context.Context, key string) (string, error) {
	song, err := s.findSong(ctx, key)
	if err != nil {
		return "", err
	}
	return s.songLyrics(ctx, song)
}

func (s *MusicService) songLyrics(ctx context.Context, song musicapi.Song) (string, error) {
	if song.ID != 0 {
		return s.netease.Lyrics(ctx, song.ID)
	}
	if song.KugouHash != "" && song.URL == "" {
		return s.kugou.Lyrics(ctx, song.KugouHash)
	}
	if !strings.HasPrefix(song.Lyric, "http") {
		return song.Lyric, nil
	}
	res, err := utils.SafeGet(ctx, song.Lyric, s.media)
	if err != nil {
		return "", musicapi.ErrUnavailable
	}
	defer res.Body.Close()
	text, err := io.ReadAll(io.LimitReader(res.Body, 256<<10))
	if err != nil || res.StatusCode != http.StatusOK {
		return "", musicapi.ErrUnavailable
	}
	return string(text), nil
}
