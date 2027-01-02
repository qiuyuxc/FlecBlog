package service

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"flec_blog/config"
	"flec_blog/pkg/musicapi"
)

func TestMusicGatewayScopesTokenAndLegacyOverrides(t *testing.T) {
	token := rand.Text()
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("聚合网关缺少访问令牌")
		}
		switch r.URL.Path {
		case "/music/netease/lyric":
			io.WriteString(w, `{"code":200,"lrc":{"lyric":"gateway"}}`)
		case "/music/kugou/user/detail":
			io.WriteString(w, `{"status":1,"data":{"nickname":"Owner"}}`)
		case "/music/kugou/user/vip/detail":
			io.WriteString(w, `{"status":1,"data":{"is_vip":"0","vip_type":""}}`)
		default:
			t.Error("意外的聚合网关路径", r.URL.Path)
		}
	}))
	defer gateway.Close()
	legacy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.URL.Path != "/lyric" {
			t.Error("独立服务应使用原有路径且不接收聚合网关令牌")
		}
		io.WriteString(w, `{"code":200,"lrc":{"lyric":"legacy"}}`)
	}))
	defer legacy.Close()
	t.Setenv("MUSIC_GATEWAY_URL", gateway.URL+"/music/")
	t.Setenv("MUSIC_GATEWAY_TOKEN", token)
	t.Setenv("NETEASE_API_URL", "")
	t.Setenv("KUGOU_API_URL", "")
	t.Setenv("JWT_SECRET", rand.Text())
	t.Setenv("DB_PASSWORD", rand.Text())
	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	svc := NewMusicService(nil, nil, cfg)
	if lyric, err := svc.netease.Lyrics(t.Context(), 1); err != nil || lyric != "gateway" {
		t.Fatal("聚合网关网易云查询失败", err)
	}
	profile, err := svc.kugou.Profile(t.Context(), `{"userid":"123","token":"`+rand.Text()+`"}`)
	if err != nil || profile.UserID != 123 || profile.VIPType != 0 {
		t.Fatal("聚合网关酷狗会员查询失败", err)
	}
	cfg.NeteaseAPIURL = legacy.URL
	override := NewMusicService(nil, nil, cfg)
	if lyric, err := override.netease.Lyrics(t.Context(), 1); err != nil || lyric != "legacy" {
		t.Fatal("独立服务覆盖失败", err)
	}
	if svc.Authorizations["netease"].endpoint == override.Authorizations["netease"].endpoint ||
		svc.Authorizations["kugou"].endpoint != override.Authorizations["kugou"].endpoint {
		t.Fatal("仅覆盖的平台应切换授权地址")
	}
}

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

func TestKugouPlaylistInput(t *testing.T) {
	const id = "collection_3_123_7_0"
	for input, want := range map[string]string{
		"": "", " 9167490 ": "9167490", id: id,
		"复制歌单 https://activity.kugou.com/share/index.html?specialid=-2147483648&global_specialid=" + id + " 来自酷狗": id,
		"https://www.kugou.com/yy/special/single/9167490.html":                                                    "9167490",
		"https://activity.kugou.com/share/?global_collection_id=" + id:                                            id,
	} {
		if got, err := normalizeKugouPlaylistID(t.Context(), input); err != nil || got != want {
			t.Errorf("无法识别歌单 %q，结果 %q，错误 %v", input, got, err)
		}
	}
	for _, invalid := range []string{"-2147483648", id + "_1", "collection_3_1_1_" + strings.Repeat("1", 20),
		"https://activity.kugou.com.example.org/?global_specialid=" + id, "https://www.kugou.com/song/?id=12"} {
		if _, err := normalizeKugouPlaylistID(t.Context(), invalid); err == nil {
			t.Errorf("不应将 %q 识别为歌单", invalid)
		}
	}
	values := map[string]any{"music_server": "kugou", "music_kugou_id": id}
	publicMusicConfig(values)
	key, _ := values["music_id"].(string)
	if key == "" || strings.Contains(key, id) || values["music_kugou_id"] != nil {
		t.Fatal("自建歌单只应向前台提供缓存键")
	}
}

func TestKugouCollectionPreviewRequiresExactTrack(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef"
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("type") != "search" || q.Get("server") != "kugou" || q.Get("id") != "Title" ||
			r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("公开试听应仅按曲名查询")
		}
		io.WriteString(w, `[{"name":"Title","hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","url":"wrong"},`+
			`{"name":"Title","url":"https://example.org/?type=url&server=kugou&id=`+hash+`","lrc":"[00:01]text"}]`)
	}))
	defer api.Close()
	cfg := &config.Config{MusicGatewayURL: api.URL, MusicGatewayToken: rand.Text(), Basic: config.BasicConfig{MetingAPI: api.URL}}
	settings := NewSettingService(nil)
	settings.SetConfig(cfg)
	svc := NewMusicService(nil, settings, cfg)
	svc.media = api.Client()
	song := musicapi.Song{Name: "Title", KugouHash: hash}
	audio, err := svc.resolveAudio(t.Context(), song, musicAccount{})
	if err != nil || !audio.Preview || !strings.HasSuffix(audio.URL, hash) {
		t.Fatal("应使用完全匹配的公开试听", err)
	}
	song.KugouHash = strings.Repeat("b", 32)
	if _, err := svc.resolveAudio(t.Context(), song, musicAccount{}); !errors.Is(err, musicapi.ErrNoAudio) {
		t.Fatal("同名曲目的其他版本不能替代原音源", err)
	}
}

func TestKugouCDNUsesReturnedScheme(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef"
	const url = "http://webfs.kugou.com/audio.mp3"
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"status":1,"priv_status":1,"url":["`+url+`"]}`)
	}))
	defer api.Close()
	svc := NewMusicService(nil, nil, &config.Config{KugouAPIURL: api.URL})
	audio, err := svc.resolveAudio(t.Context(), musicapi.Song{KugouHash: hash}, musicAccount{revision: "active", cookie: "{}"})
	if err != nil || audio.Preview || audio.URL != url {
		t.Fatal("需保留酷狗返回的 CDN 协议", err)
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
