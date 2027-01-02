package service

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"flec_blog/config"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/musicapi"
)

func TestRadioSearchAndPlaybackCredentials(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef"
	var calls atomic.Int32
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body map[string]any
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&body) != nil ||
			body["keywords"] != "歌曲" || body["cookie"] != nil || r.Header.Get("Cookie") != "" {
			t.Error("搜索应按关键词匿名查询")
		}
		switch r.URL.Path {
		case "/netease/cloudsearch":
			io.WriteString(w, `{"code":200,"result":{"songs":[{"id":123,"name":"Title","ar":[{"name":"Artist"}],"al":{"name":"Album"},"dt":123456},{"id":123,"name":"Duplicate"}]}}`)
		case "/kugou/search":
			io.WriteString(w, `{"status":1,"data":{"lists":[{"FileHash":"`+hash+`","SongName":"Title","SingerName":"Artist","AlbumName":"Album","Duration":"123"},{"FileHash":"invalid","SongName":"Skip"}]}}`)
		default:
			t.Error("意外的网关请求", r.URL.Path)
		}
	}))
	defer gateway.Close()
	svc := NewMusicService(nil, nil, &config.Config{MusicGatewayURL: gateway.URL, JWT: config.JWTConfig{Secret: rand.Text()}})
	search := func(provider, keyword string) RadioTrack {
		t.Helper()
		results, err := svc.RadioSearch(t.Context(), provider, keyword)
		if err != nil || len(results) != 1 {
			t.Fatal("应只返回一首有效曲目", err)
		}
		track := results[0]
		if track.Provider != provider || track.Artist != "Artist" || track.Album != "Album" || track.Duration != 123 {
			t.Fatal("曲目信息或时长单位不正确")
		}
		ref, err := svc.radioSong(provider, track.Key, track.Token)
		if err != nil || ref.AccountProvider() != provider {
			t.Fatal("曲目凭证未能还原正确的平台", err)
		}
		return track
	}
	netease := search("netease", " 歌曲 ")
	kugou := search("kugou", "歌曲")
	if search("netease", "歌曲").Key != netease.Key || calls.Load() != 2 {
		t.Fatal("相同关键词应按平台分别缓存")
	}
	data, err := json.Marshal(kugou)
	if err != nil || bytes.Contains(data, []byte(hash)) {
		t.Fatal("搜索响应泄露了上游曲目标识")
	}
	if _, err := svc.radioSong("kugou", netease.Key, netease.Token); !errors.Is(err, errcode.NotFound) {
		t.Fatal("仅开放酷狗时，已签发的网易云凭证应停用")
	}
	for _, token := range []string{"", netease.Token, kugou.Token + "x"} {
		if _, err := svc.radioSong("all", kugou.Key, token); !errors.Is(err, musicapi.ErrNoAudio) {
			t.Fatal("应拒绝空、错配或修改过的曲目凭证")
		}
	}
	svc.radioCodec.MaxAge(-1)
	if _, err := svc.radioSong("all", kugou.Key, kugou.Token); !errors.Is(err, musicapi.ErrNoAudio) {
		t.Fatal("过期凭证应失效")
	}
}

func TestRadioSearchValidationAndMeting(t *testing.T) {
	const source = "https://audio.example.org/track?temporary=private"
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("server") != "kugou" || q.Get("type") != "search" || q.Get("id") != "A & B" {
			t.Error("Meting 搜索参数错误")
		}
		io.WriteString(w, `[{"name":"Track","url":"`+source+`","lrc":"`+strings.Repeat("长歌词", 600)+`"}]`)
	}))
	defer api.Close()
	cfg := &config.Config{JWT: config.JWTConfig{Secret: rand.Text()}, Basic: config.BasicConfig{MetingAPI: api.URL}}
	settings := NewSettingService(nil)
	settings.SetConfig(cfg)
	svc := NewMusicService(nil, settings, cfg)
	svc.media = api.Client()
	for _, input := range [][2]string{{"unknown", "A"}, {"netease", " "}, {"kugou", "a\nb"}, {"netease", strings.Repeat("长", 65)}} {
		if _, err := svc.RadioSearch(t.Context(), input[0], input[1]); !errors.Is(err, errcode.InvalidParams) {
			t.Fatal("应先拒绝不支持的平台和无效关键词")
		}
	}
	tracks, err := svc.RadioSearch(t.Context(), "kugou", "A & B")
	if err != nil || len(tracks) != 1 {
		t.Fatal("应能通过 Meting 搜索", err)
	}
	data, err := json.Marshal(tracks)
	if err != nil || bytes.Contains(data, []byte("audio.example.org")) {
		t.Fatal("搜索结果应隐藏临时音源地址")
	}
	if _, err := svc.radioSong("netease", tracks[0].Key, tracks[0].Token); !errors.Is(err, errcode.NotFound) {
		t.Fatal("即使是匿名试听，电台也应限制平台")
	}
	song, err := svc.radioSong("kugou", tracks[0].Key, tracks[0].Token)
	if err != nil || song.URL != source || song.AccountProvider() != "" {
		t.Fatal("Meting 试听应使用匿名音源", err)
	}
}
