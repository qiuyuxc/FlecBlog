package service

import (
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"flec_blog/config"
	"flec_blog/internal/dto"
)

func TestMomentMusicUsesPublishedSource(t *testing.T) {
	const hash = "aaaa1111bbbb2222cccc3333dddd4444"
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Cookie") != "" || strings.Contains(string(body), `"cookie"`) {
			t.Error("动态音乐详情应匿名查询")
		}
		switch r.URL.Path {
		case "/netease/song/detail":
			io.WriteString(w, `{"code":200,"songs":[{"id":12,"name":"Other"},{"id":24,"name":"Song","album":{"picUrl":"//img.example.org/400.jpg"}}]}`)
		case "/kugou/audio":
			io.WriteString(w, `{"status":1,"data":[{"hash":"`+hash+`","audio_name":"Artist - Song","trans_param":{"union_cover":"http://img.example.org/{size}.jpg"}}]}`)
		default:
			t.Error("动态不应使用电台或悬浮播放器的曲目", r.URL.Path)
		}
	}))
	defer gateway.Close()
	svc := NewMusicService(nil, nil, &config.Config{MusicGatewayURL: gateway.URL, JWT: config.JWTConfig{Secret: rand.Text()}})
	for _, music := range []dto.MomentMusic{
		{Server: "netease", Type: "song", ID: "24"},
		{Server: "kugou", Type: "song", ID: strings.ToUpper(hash)},
	} {
		if err := normalizeMomentMusic(t.Context(), &music); err != nil {
			t.Fatal(err)
		}
		source := svc.momentSource(music)
		preview, err := svc.ResolveMomentMusic(t.Context(), music)
		if err != nil || preview.Cover != "https://img.example.org/400.jpg" {
			t.Fatal("动态解析应取得所选歌曲的封面", music.Server, err)
		}
		// 旧动态只有平台、类型和 ID。新选曲附带名称，播放时仍须使用同一平台和标识。
		for _, title := range []string{"", "Song"} {
			music.Name = title
			songs, err := svc.momentSongs(t.Context(), source, music)
			if err != nil || len(songs) != 1 || songs[0].Name != "Song" || songs[0].AccountProvider() != music.Server {
				t.Fatal("动态曲目未关联对应的授权平台", music.Server, err)
			}
			if music.Server == "kugou" && songs[0].KugouHash != hash || music.Server == "netease" && songs[0].ID != 24 {
				t.Fatal("动态音乐标识不匹配", music.Server)
			}
			if source.displayCover(songs[0].Cover) != preview.Cover {
				t.Fatal("旧动态应能补回解析预览中的封面", music.Server)
			}
		}
	}
}

func TestMomentMissingCoverPreservesSong(t *testing.T) {
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer gateway.Close()
	svc := NewMusicService(nil, nil, &config.Config{MusicGatewayURL: gateway.URL, JWT: config.JWTConfig{Secret: rand.Text()}})
	music := dto.MomentMusic{Server: "netease", Type: "song", ID: "24", Name: "Song"}
	songs, err := svc.momentSongs(t.Context(), svc.momentSource(music), music)
	if err != nil || len(songs) != 1 || songs[0].Name != music.Name || songs[0].ID != 24 {
		t.Fatal("封面服务不可用时应保留已选曲目", err)
	}
}

func TestMomentLegacyKugouCoverMatchesHash(t *testing.T) {
	const hash = "aaaa1111bbbb2222cccc3333dddd4444"
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/audio":
			io.WriteString(w, `{"status":1,"data":[{"hash":"`+hash+`","audio_name":"Artist - Song"}]}`)
		case "/search":
			io.WriteString(w, `{"status":1,"data":{"lists":[
				{"FileHash":"bbbb1111bbbb2222cccc3333dddd4444","SongName":"Song","Image":"https://img.example.org/other.jpg"},
				{"FileHash":"`+hash+`","SongName":"Song","AlbumImage":"http://img.example.org/{size}/album.jpg"}
			]}}`)
		default:
			t.Error("意外请求", r.URL.Path)
		}
	}))
	defer gateway.Close()
	svc := NewMusicService(nil, nil, &config.Config{KugouAPIURL: gateway.URL, JWT: config.JWTConfig{Secret: rand.Text()}})
	preview, err := svc.ResolveMomentMusic(t.Context(), dto.MomentMusic{Server: "kugou", Type: "song", ID: hash})
	if err != nil || preview.Cover != "https://img.example.org/400/album.jpg" {
		t.Fatal("同名歌曲应按标识匹配封面", err)
	}
}

func TestMomentMetingCover(t *testing.T) {
	source := musicSource{server: "netease", meting: "https://meting.example.org/api"}
	public := "https://img.example.org/album.jpg?param=400y400"
	picture := source.meting + "?server=netease&type=pic&id=24&auth=" + strings.Repeat("a", 40)
	if musicCover(public) != public || source.displayCover(picture) != picture || musicCover(picture) != "" {
		t.Fatal("应保留尺寸参数，带签名的 Meting 图片只能临时展示")
	}
	for _, raw := range []string{
		public + "&token=private", picture + "&type=url", strings.Replace(picture, "type=pic", "type=url", 1),
		strings.Replace(picture, "meting.example.org", "other.example.org", 1),
	} {
		if source.displayCover(raw) != "" {
			t.Fatal("不应将音源或其他临时链接作为图片")
		}
	}
}

func TestMomentMusicRejectsInvalidReferences(t *testing.T) {
	for _, music := range []dto.MomentMusic{
		{Server: "netease", Type: "song", ID: "1,2"},
		{Server: "netease", Type: "song", ID: "9999999999999999999"},
		{Server: "kugou", Type: "song", ID: "http://example.org/song"},
		{Server: "kugou", Type: "search", ID: "1234"},
	} {
		if normalizeMomentMusic(t.Context(), &music) == nil {
			t.Fatal("应拒绝无效的动态音乐引用", music)
		}
	}
}
