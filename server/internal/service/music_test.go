package service

import (
	"bytes"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"flec_blog/config"
	"flec_blog/pkg/musicapi"
)

func TestMusicAuthorizationPreservesAndScopesExistingGrant(t *testing.T) {
	const endpoint = "https://music.example.org"
	svc := NewMusicService(nil, nil, &config.Config{
		NeteaseAPIURL: endpoint, KugouAPIURL: endpoint,
		JWT: config.JWTConfig{Secret: rand.Text()},
	})
	grant := musicGrant{OwnerID: 7, Revision: "existing", Connected: true}
	legacy, err := svc.codec.Encode("netease:"+endpoint+":7:existing:true", "original")
	if err != nil {
		t.Fatal(err)
	}
	var decoded string
	if svc.codec.Decode(svc.Authorizations["netease"].credentialName(grant), legacy, &decoded) != nil || decoded != "original" {
		t.Fatal("升级后应能读取旧网易云授权")
	}
	if svc.codec.Decode(svc.Authorizations["kugou"].credentialName(grant), legacy, &decoded) == nil {
		t.Fatal("同一部署地址下也必须按平台隔离授权")
	}
}

func TestMusicChartReplacesPersonalPlaylist(t *testing.T) {
	config := map[string]any{"music_server": "netease_top", "music_chart": "rising", "music_id": "99887766"}
	publicMusicConfig(config)
	if config["music_server"] != "netease" || config["music_id"] != "19723756" || config["music_chart"] != nil {
		t.Fatal("榜单模式只能返回榜单 ID")
	}
	if playlistID("netease_top", "", "99887766") != "3778678" || playlistID("tencent", "hot", "99887766") != "" {
		t.Fatal("默认榜单或 QQ 音乐平台解析错误")
	}
}

func TestKugouOnlyPublishesSelectedPlaylistAndShare(t *testing.T) {
	const share = "https://t1.kugou.com/Example1"
	config := map[string]any{
		"music_server": "kugou", "music_id": "98765", "music_chart": "hot",
		"music_kugou_id": "12345678901234567", "music_kugou_share": share,
	}
	publicMusicConfig(config)
	if config["music_server"] != "kugou" || config["music_id"] != "12345678901234567" ||
		config["music_kugou_share"] != share || config["music_chart"] != nil || config["music_kugou_id"] != nil {
		t.Fatal("酷狗模式只应公开当前歌单和分享链接")
	}
	for _, server := range []string{"netease", "netease_top", "tencent"} {
		values := map[string]any{"music_server": server, "music_kugou_id": "12345", "music_kugou_share": share}
		publicMusicConfig(values)
		if values["music_kugou_share"] != nil || values["music_kugou_id"] != nil {
			t.Fatal("切换来源后应隐藏酷狗配置")
		}
	}
	for _, invalid := range []string{"https://t1.kugou.com.example.org/a", "javascript:alert(1)", share + "?token=x"} {
		values := map[string]any{"music_server": "kugou", "music_id": "98765", "music_kugou_share": invalid}
		publicMusicConfig(values)
		if values["music_kugou_share"] != nil || values["music_id"] != "" {
			t.Fatal("应隐藏无效链接和此前填写的其他平台歌单号")
		}
	}
}

func TestMusicPreviewAcceptsPartialContentFromStart(t *testing.T) {
	frame := make([]byte, 384)
	copy(frame, []byte{0xff, 0xfb, 0x94, 0})
	for _, tc := range []struct {
		status int
		span   string
		ok     bool
	}{
		{http.StatusOK, "", true},
		{http.StatusPartialContent, "bytes 0-383/768", true},
		{http.StatusPartialContent, "bytes 384-767/768", false},
		{http.StatusRequestedRangeNotSatisfiable, "bytes */768", false},
	} {
		cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Range") != "bytes=0-4194303" || r.Header.Get("Cookie") != "" {
				t.Error("试听只应请求固定开头的音频范围")
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			if tc.span != "" {
				w.Header().Set("Content-Range", tc.span)
			}
			w.WriteHeader(tc.status)
			_, _ = w.Write(frame)
		}))
		svc := &MusicService{media: cdn.Client()}
		clip, err := svc.preview(t.Context(), cdn.URL+"/song.mp3")
		cdn.Close()
		if tc.ok && (err != nil || !bytes.Equal(clip, frame)) {
			t.Errorf("无法读取 %d %q 的试听音频: %v", tc.status, tc.span, err)
		}
		if !tc.ok && !errors.Is(err, musicapi.ErrNoAudio) {
			t.Errorf("应拒绝 %d %q 的音频范围", tc.status, tc.span)
		}
	}
}

func TestMP3PreviewLimitsDurationAcrossBitrates(t *testing.T) {
	// MPEG-1 Layer III，48 kHz，每帧 1152 个采样。交替使用 128 kbps 和 192 kbps。
	var audio bytes.Buffer
	audio.WriteString("ID3\x04\x00\x00\x00\x00\x00\x04test")
	for range 750 {
		for _, rate := range []struct {
			header byte
			bytes  int
		}{{0x94, 384}, {0xb4, 576}} {
			audio.Write([]byte{0xff, 0xfb, rate.header, 0})
			audio.Write(make([]byte, rate.bytes-4))
		}
	}
	preview, err := mp3Preview(&audio)
	if err != nil || len(preview) != (384+576)*625 {
		t.Fatalf("试听应恰好包含 1250 帧，实际字节数 %d，错误 %v", len(preview), err)
	}
	if _, err = mp3Preview(bytes.NewBufferString("audio unavailable")); !errors.Is(err, musicapi.ErrNoAudio) {
		t.Fatal("不可解析的音频应停止播放")
	}
}
