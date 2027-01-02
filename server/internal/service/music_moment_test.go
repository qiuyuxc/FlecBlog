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
			io.WriteString(w, `{"code":200,"songs":[{"id":12,"name":"Other"},{"id":24,"name":"Song"}]}`)
		case "/kugou/audio":
			io.WriteString(w, `{"status":1,"data":[{"hash":"`+hash+`","audio_name":"Artist - Song"}]}`)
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
