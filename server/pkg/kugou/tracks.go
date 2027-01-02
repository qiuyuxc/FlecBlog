package kugou

import (
	"cmp"
	"context"
	"strings"

	"flec_blog/pkg/musicapi"
)

type audioInfo struct {
	Name   string `json:"audio_name"`
	Artist string `json:"author_name"`
}

// 聚合网关和独立服务的单曲、搜索和专辑接口使用不同的封面字段。
type trackArtwork struct {
	Image, AlbumImage, Cover string
	SizableCover             string                 `json:"sizable_cover"`
	AlbumInfo                struct{ Cover string } `json:"album_info"`
	TransParam               struct {
		UnionCover string `json:"union_cover"`
	} `json:"trans_param"`
}

func (art trackArtwork) cover() string {
	return cmp.Or(art.Image, art.AlbumImage, art.Cover, art.SizableCover, art.AlbumInfo.Cover, art.TransParam.UnionCover)
}

func (info audioInfo) song(hash, cover string) musicapi.Song {
	// 单曲接口的 audio_name 常为「歌手 - 歌名」，与自建歌单使用相同格式。
	if info.Artist == "" {
		return collectionSong{Hash: hash, Name: info.Name, Cover: cover}.song()
	}
	return musicapi.Song{
		KugouHash: strings.ToLower(hash), Name: info.Name, Artist: info.Artist, Cover: coverURL(cover),
	}
}

// Tracks 匿名读取动态音乐的曲目信息，只保留标准曲目 hash。
func (c *Client) Tracks(ctx context.Context, kind, id string) ([]musicapi.Song, error) {
	if kind == "album" {
		return c.albumTracks(ctx, id)
	}
	var path string
	var params map[string]any
	switch kind {
	case "song":
		if !songHash.MatchString(id) {
			return nil, musicapi.ErrNoAudio
		}
		path, params = "/audio", map[string]any{"hash": id}
	case "artist":
		path, params = "/artist/audios", map[string]any{"id": id, "sort": "hot", "pagesize": 30}
	default:
		return nil, musicapi.ErrNoAudio
	}
	var result struct {
		Data []struct {
			audioInfo
			trackArtwork
			Hash      string
			Published *apiNumber `json:"is_publish"`
		}
	}
	if _, err := c.post(ctx, path, params, &result); err != nil {
		return nil, err
	}
	var songs []musicapi.Song
	for _, item := range result.Data {
		if !songHash.MatchString(item.Hash) || item.Name == "" || (item.Published != nil && *item.Published == 0) ||
			(kind == "song" && !strings.EqualFold(item.Hash, id)) {
			continue
		}
		songs = append(songs, item.song(item.Hash, item.cover()))
	}
	if len(songs) == 0 {
		return nil, musicapi.ErrNoAudio
	}
	return songs, nil
}

func (c *Client) albumTracks(ctx context.Context, id string) ([]musicapi.Song, error) {
	const pageSize = 30
	var songs []musicapi.Song
	for page := 1; (page-1)*pageSize < 10000; page++ {
		var result struct {
			Data struct {
				Total apiNumber
				Songs []struct {
					trackArtwork
					Audio struct{ Hash string } `json:"audio_info"`
					Base  struct {
						audioInfo
						Published *apiNumber `json:"is_publish"`
					}
				}
			}
		}
		params := map[string]any{"id": id, "page": page, "pagesize": pageSize}
		if _, err := c.post(ctx, "/album/songs", params, &result); err != nil {
			return nil, err
		}
		for _, row := range result.Data.Songs {
			if !songHash.MatchString(row.Audio.Hash) || row.Base.Name == "" || (row.Base.Published != nil && *row.Base.Published == 0) {
				continue
			}
			songs = append(songs, row.Base.song(row.Audio.Hash, row.cover()))
		}
		if len(result.Data.Songs) < pageSize || page*pageSize >= int(result.Data.Total) {
			break
		}
	}
	if len(songs) == 0 {
		return nil, musicapi.ErrNoAudio
	}
	return songs, nil
}
