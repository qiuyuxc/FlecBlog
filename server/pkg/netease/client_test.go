package netease

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestPlaybackEntitlementsAndRateLimit(t *testing.T) {
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var params map[string]string
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&params) != nil || r.URL.Query().Has("cookie") {
			t.Error("请求应使用 JSON 正文传参")
		}
		switch r.URL.Path {
		case "/login/status":
			io.WriteString(w, `{"data":{"code":200,"profile":{"userId":1,"vipType":11}}}`)
		case "/song/url":
			if params["br"] != "128000" || params["level"] != "" || r.URL.Query().Get("timestamp") == "" {
				t.Error("标准音质应直接通过 /song/url 的 br 参数获取，并隔离网关缓存")
			}
			switch params["id"] {
			case "10":
				if _, ok := params["cookie"]; ok {
					t.Error("匿名试听不应携带凭据")
				}
				io.WriteString(w, `{"code":200,"data":[{"id":10,"code":200,"url":"https://example.org/song"}]}`)
			case "11":
				if params["cookie"] != "example" {
					t.Error("已授权播放缺少凭据")
				}
				io.WriteString(w, `{"code":200,"data":[{"id":11,"code":200,"url":"https://example.org/song"}]}`)
			case "12":
				io.WriteString(w, `{"code":200,"data":[{"id":12,"code":200,"url":"https://example.org/trial","freeTrialInfo":{"start":15,"end":45}}]}`)
			case "13":
				io.WriteString(w, `{"code":200,"data":[{"id":13,"code":404,"url":null}]}`)
			default:
				w.Header().Set("Retry-After", "120")
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"code":-460}`)
			}
		default:
			t.Error("请求了未使用的接口")
		}
	}))
	defer api.Close()
	c := New(api.URL)
	profile, err := c.Profile(t.Context(), "example")
	if err != nil || profile.VIPType != 11 {
		t.Fatal("无法解析网关的嵌套登录状态", err)
	}
	for _, tc := range []struct {
		id      int64
		cookie  string
		preview bool
	}{{10, "", true}, {11, "example", false}, {12, "example", true}} {
		audio, err := c.Audio(t.Context(), tc.id, tc.cookie)
		if err != nil || audio.Preview != tc.preview {
			t.Fatalf("曲目 %d 的试听状态错误 %v", tc.id, err)
		}
	}
	if _, err := c.Audio(t.Context(), 13, "example"); !errors.Is(err, ErrNoAudio) {
		t.Fatal("平台无可用音源，应直接跳过")
	}
	resume := time.Now().Add(120 * time.Second).Unix()
	for range 2 {
		if _, err := c.Audio(t.Context(), 14, "example"); !errors.Is(err, ErrLimited) {
			t.Fatal("上游限流时应停止请求")
		}
	}
	if calls.Load() != 6 || c.resumeAt.Load() < resume {
		t.Fatal("上游返回 -460 后应遵守 Retry-After，暂停请求")
	}
}

func TestPlaylistIncludesLaterPagesWithoutCredentials(t *testing.T) {
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var params map[string]string
		if r.URL.Path != "/playlist/track/all" || json.NewDecoder(r.Body).Decode(&params) != nil ||
			params["id"] != "1234" || params["cookie"] != "" {
			t.Error("歌单列表只应按公开歌单 ID 请求")
		}
		limit, _ := strconv.Atoi(params["limit"])
		offset, _ := strconv.Atoi(params["offset"])
		var songs []map[string]int
		for i := offset; i < min(offset+limit, 1000); i++ {
			songs = append(songs, map[string]int{"id": i + 1})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "songs": songs})
	}))
	defer api.Close()
	songs, err := New(api.URL).Playlist(t.Context(), "1234")
	if err != nil || len(songs) != 1000 || calls.Load() != 2 {
		t.Fatalf("歌单分页失败，曲目数 %d，请求数 %d，错误 %v", len(songs), calls.Load(), err)
	}
	for i, song := range songs {
		if song.ID != int64(i+1) {
			t.Fatal("歌单分页出现曲目遗漏或重复")
		}
	}
}

func TestProfileOnlyExpiresOnLoginFailure(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var params map[string]string
		_ = json.NewDecoder(r.Body).Decode(&params)
		switch params["cookie"] {
		case "redirect":
			http.Redirect(w, r, "/moved", http.StatusMovedPermanently)
		case "temporary":
			io.WriteString(w, `{"code":200,"data":{"code":500}}`)
		case "expired":
			io.WriteString(w, `{"data":{"code":200,"profile":null}}`)
		}
	}))
	defer api.Close()
	c := New(api.URL)
	for _, cookie := range []string{"redirect", "temporary"} {
		if _, err := c.Profile(t.Context(), cookie); !errors.Is(err, ErrUnavailable) {
			t.Fatal("网关暂时异常时应保留授权", err)
		}
	}
	if _, err := c.Profile(t.Context(), "expired"); !errors.Is(err, ErrExpired) {
		t.Fatal("账号退出时应清除授权", err)
	}
}
