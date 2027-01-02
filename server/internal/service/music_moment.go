package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"flec_blog/internal/dto"
	"flec_blog/internal/model"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/kugou"
	"flec_blog/pkg/musicapi"
)

func metingSelectionID(provider string, id json.RawMessage, hash, rawURL string) string {
	if provider == "kugou" {
		if key := kugou.SongHash(hash, rawURL); key != "" {
			return key
		}
	}
	if len(id) > 0 && string(id) != "null" {
		return strings.Trim(string(id), `"`)
	}
	link, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return link.Query().Get("id")
}

// 只有编辑时才解析分享链接。前台按数据库中的平台和固定标识读取音乐。
func normalizeMomentMusic(ctx context.Context, music *dto.MomentMusic) error {
	if music == nil {
		return nil
	}
	music.ID = strings.TrimSpace(music.ID)
	if music.Server == "kugou" {
		switch music.Type {
		case "playlist":
			id, err := normalizeKugouPlaylistID(ctx, music.ID)
			if err != nil {
				return err
			}
			music.ID = id
		case "song":
			music.ID = strings.ToLower(music.ID)
		}
	}
	if !validMomentMusic(*music) {
		return errcode.InvalidParams.WithKey("momentForm.musicParseFailed").WithMsg("请检查音乐平台、类型和 ID")
	}
	if music.Type != "song" || music.Server == "tencent" {
		music.Name, music.Artist, music.Cover = "", "", ""
	} else {
		music.Name = strings.TrimSpace(music.Name)
		music.Cover = musicCover(music.Cover)
	}
	return nil
}

func validMomentMusic(music dto.MomentMusic) bool {
	switch music.Type {
	case "song", "album", "artist", "playlist":
	default:
		return false
	}
	switch music.Server {
	case "tencent":
		return music.ID != "" && len(music.ID) <= 256
	case "kugou":
		if music.Type == "song" {
			return kugou.SongHash(music.ID, "") != ""
		}
		if music.Type == "playlist" {
			return validKugouPlaylistID(music.ID)
		}
		return playlistNumber.MatchString(music.ID)
	case "netease":
		id, err := strconv.ParseInt(music.ID, 10, 64)
		return err == nil && id > 0 && playlistNumber.MatchString(music.ID)
	}
	return false
}

// SearchMomentMusic 管理端选曲使用公开曲库，只回填可长期保存的标识和展示信息。
func (s *MusicService) SearchMomentMusic(ctx context.Context, provider, keyword string) ([]dto.MomentMusic, error) {
	source, err := s.searchSource(provider, keyword)
	if err != nil {
		return nil, err
	}
	songs, err := s.searchSongs(ctx, source)
	if err != nil {
		return nil, err
	}
	items := make([]dto.MomentMusic, 0, min(len(songs), radioPageSize))
	seen := make(map[string]bool)
	for _, song := range songs {
		id := song.MetingID
		if song.ID > 0 {
			id = strconv.FormatInt(song.ID, 10)
		} else if song.KugouHash != "" {
			id = song.KugouHash
		}
		item := dto.MomentMusic{Server: provider, Type: "song", ID: id, Name: song.Name, Artist: song.Artist, Cover: source.displayCover(song.Cover)}
		if item.Name == "" || seen[id] || !validMomentMusic(item) {
			continue
		}
		seen[id] = true
		items = append(items, item)
		if len(items) == radioPageSize {
			break
		}
	}
	return items, nil
}

func (s *MusicService) momentSource(music dto.MomentMusic) musicSource {
	source := musicSource{server: music.Server, id: music.ID}
	// 酷狗的数字歌单由 Meting 列出曲目，播放仍按每首歌的标准 hash 检查授权。
	numericPlaylist := music.Server == "kugou" && music.Type == "playlist" && !kugou.IsCollectionID(music.ID)
	if music.Server == "tencent" || numericPlaylist || (music.Server == "netease" && s.netease == nil) ||
		(music.Server == "kugou" && s.kugou == nil) {
		source.meting = s.settings.MetingAPI()
	}
	return source
}

func (s *MusicService) momentSongs(ctx context.Context, source musicSource, music dto.MomentMusic) ([]musicapi.Song, error) {
	if music.Type == "playlist" {
		songs, err := s.playlistSongs(ctx, source)
		// 数字歌单的 Meting 图片可能失效，仅为首屏曲目补查一次原平台封面。
		if len(songs) > 0 && songs[0].KugouHash != "" && s.kugou != nil {
			s.fillMomentCover(ctx, &songs[0], dto.MomentMusic{Server: "kugou", Type: "song", ID: songs[0].KugouHash})
		}
		return songs, err
	}
	if source.meting != "" {
		songs, err := s.metingTracks(ctx, source, music.Type)
		if music.Type == "song" && len(songs) > 0 && source.displayCover(songs[0].Cover) == "" {
			songs[0].Cover = musicCover(music.Cover)
		}
		return songs, err
	}
	if music.Type != "song" || music.Name == "" {
		return s.momentDetails(ctx, music)
	}
	// 旧动态可能已保存歌名但缺封面。补图失败时照常使用原曲目播放。
	song := musicapi.Song{Name: music.Name, Artist: music.Artist, Cover: musicCover(music.Cover)}
	if music.Server == "netease" {
		song.ID, _ = strconv.ParseInt(music.ID, 10, 64)
	} else {
		song.KugouHash = music.ID
	}
	s.fillMomentCover(ctx, &song, music)
	return []musicapi.Song{song}, nil
}

func (s *MusicService) fillMomentCover(ctx context.Context, song *musicapi.Song, music dto.MomentMusic) {
	if musicCover(song.Cover) != "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if tracks, _ := s.momentDetails(ctx, music); len(tracks) > 0 && musicCover(tracks[0].Cover) != "" {
		song.Cover = tracks[0].Cover
	}
}

func (s *MusicService) momentDetails(ctx context.Context, music dto.MomentMusic) ([]musicapi.Song, error) {
	if music.Server == "netease" {
		return s.netease.Tracks(ctx, music.Type, music.ID)
	}
	songs, err := s.kugou.Tracks(ctx, music.Type, music.ID)
	if err != nil || music.Type != "song" || len(songs) == 0 || musicCover(songs[0].Cover) != "" {
		return songs, err
	}
	// 旧网关和独立服务的单曲接口可能只给歌名。只接受同一 Hash 对应的搜索封面。
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	matches, _ := s.kugou.Search(ctx, songs[0].Name)
	for _, match := range matches {
		if match.KugouHash == songs[0].KugouHash && match.Cover != "" {
			songs[0].Cover = match.Cover
			break
		}
	}
	return songs, nil
}

// ResolveMomentMusic 手动输入 ID 后预览第一首歌，歌单等多曲来源仍保存来源 ID。
func (s *MusicService) ResolveMomentMusic(ctx context.Context, music dto.MomentMusic) (*dto.MomentMusic, error) {
	music.Name, music.Artist, music.Cover = "", "", ""
	if err := normalizeMomentMusic(ctx, &music); err != nil {
		return nil, err
	}
	source := s.momentSource(music)
	songs, err := s.momentSongs(ctx, source, music)
	if err != nil {
		return nil, err
	}
	if len(songs) == 0 {
		return nil, musicapi.ErrNoAudio
	}
	music.Name, music.Artist, music.Cover = songs[0].Name, songs[0].Artist, source.displayCover(songs[0].Cover)
	return &music, nil
}

// 每次读取列表、音频和歌词时都先检查当前发布内容。撤下或更换音乐后旧曲目标识失效。
func (s *MusicService) momentPlaylist(ctx context.Context, id uint) (*musicPlaylist, error) {
	var row struct{ Music string }
	err := s.db.WithContext(ctx).Model(&model.Moment{}).Select("content ->> 'music' AS music").
		Where("id = ? AND is_publish", id).Find(&row).Error
	if err != nil {
		return nil, err
	}
	var music dto.MomentMusic
	if json.Unmarshal([]byte(row.Music), &music) != nil || music.Server == "tencent" || !validMomentMusic(music) {
		return nil, errcode.NotFound
	}
	source := s.momentSource(music)
	cacheKey := "moment:" + strconv.FormatUint(uint64(id), 10) + ":" + hashToken(row.Music+"\x00"+source.meting)
	value, err, _ := s.requests.Do(cacheKey, func() (any, error) {
		s.mu.Lock()
		cached := s.momentLists[cacheKey]
		s.mu.Unlock()
		if cached != nil && time.Now().Before(cached.until) {
			return cached, nil
		}
		songs, err := s.momentSongs(ctx, source, music)
		if err != nil {
			return nil, err
		}
		for i := range songs {
			songs[i].Cover = source.displayCover(songs[i].Cover)
		}
		list, err := buildMusicPlaylist(source, cacheKey, songs)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.momentLists) >= 32 {
			oldest := ""
			for key, item := range s.momentLists {
				if oldest == "" || item.until.Before(s.momentLists[oldest].until) {
					oldest = key
				}
			}
			delete(s.momentLists, oldest)
		}
		s.momentLists[cacheKey] = list
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return value.(*musicPlaylist), nil
}

func (s *MusicService) MomentTracks(ctx context.Context, id uint) ([]MusicTrack, error) {
	list, err := s.momentPlaylist(ctx, id)
	if err != nil {
		return nil, err
	}
	return list.tracks, nil
}

func (s *MusicService) momentSong(ctx context.Context, id uint, key string) (musicapi.Song, error) {
	if len(key) != 32 {
		return musicapi.Song{}, musicapi.ErrNoAudio
	}
	list, err := s.momentPlaylist(ctx, id)
	if err != nil {
		return musicapi.Song{}, err
	}
	song, ok := list.songs[key]
	if !ok {
		return musicapi.Song{}, musicapi.ErrNoAudio
	}
	return song, nil
}

func (s *MusicService) ServeMomentAudio(w http.ResponseWriter, request *http.Request, id uint, key string) error {
	song, err := s.momentSong(request.Context(), id, key)
	if err != nil {
		return err
	}
	return s.serveSongAudio(w, request, "moment:"+key, song)
}

func (s *MusicService) MomentLyrics(ctx context.Context, id uint, key string) (string, error) {
	song, err := s.momentSong(ctx, id, key)
	if err != nil {
		return "", err
	}
	return s.songLyrics(ctx, song)
}
