package kugou

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"flec_blog/pkg/musicapi"
)

func TestConceptLoginAndPlayback(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef"
	var check atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var params struct {
			Key, Hash, Quality string
			Cookie             map[string]string
		}
		if r.Method != http.MethodPost || r.URL.Query().Get("timestamp") == "" || len(r.URL.Query()) != 1 ||
			r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || json.NewDecoder(r.Body).Decode(&params) != nil {
			t.Error("认证参数只能通过 JSON 正文发送给网关")
		}
		cookie := params.Cookie
		if cookie["extra"] != "" {
			t.Error("不应保存与本次授权无关的 Cookie")
		}
		switch r.URL.Path {
		case "/login/qr/key":
			w.Header().Add("Set-Cookie", "KUGOU_API_PLATFORM=lite; Path=/")
			w.Header().Add("Set-Cookie", "KUGOU_API_MID=site-device; Path=/")
			w.Header().Add("Set-Cookie", "extra=discard; Path=/")
			io.WriteString(w, `{"status":1,"data":{"qrcode":"test-qr"}}`)
		case "/login/qr/create":
			io.WriteString(w, `{"code":200,"data":{"url":"https://h5.kugou.com/apps/loginQRCode/html/index.html?qrcode=test-qr","base64":"data:image/png;base64,cXI="}}`)
		case "/login/qr/check":
			if params.Key != "test-qr" || cookie["KUGOU_API_MID"] != "site-device" {
				t.Error("扫码轮询应绑定原设备和原二维码")
			}
			state := []int{1, 2, 4}[check.Add(1)-1]
			fmt.Fprintf(w, `{"status":1,"data":{"status":%d,"userid":"123","token":"test-token"}}`, state)
		case "/register/dev":
			if cookie["token"] != "" || cookie["KUGOU_API_MID"] != "site-device" {
				t.Error("只应使用本次扫码的设备信息")
			}
			io.WriteString(w, `{"status":1,"data":{"dfid":"test-device"}}`)
		case "/user/detail":
			io.WriteString(w, `{"status":1,"data":{"userid":123,"nickname":"Owner"}}`)
		case "/user/vip/detail":
			io.WriteString(w, `{"status":1,"data":{"userid":123,"is_vip":0,"busi_vip":[{"busi_type":"concept","product_type":"svip","is_vip":1,"is_paid_vip":0}]}}`)
		case "/song/url":
			if params.Hash != hash || params.Quality != "128" || cookie["userid"] != "123" || cookie["token"] != "test-token" || cookie["dfid"] != "test-device" {
				t.Error("播放应使用指定曲目和本次授权")
			}
			io.WriteString(w, `{"status":1,"priv_status":1,"extName":"mp3","url":["https://webfs.kugou.com/audio.mp3"]}`)
		default:
			t.Error("调用了意外接口", r.URL.Path)
		}
	}))
	defer api.Close()
	c := New(api.URL)
	key, image, err := c.LoginQR(t.Context())
	if err != nil || !strings.HasPrefix(image, "data:image/png;base64,") {
		t.Fatal("生成二维码失败", err)
	}
	var credential string
	for _, expected := range []string{"waiting", "scanned", "connected"} {
		state, value, err := c.CheckQR(t.Context(), key)
		if err != nil || state != expected || (value != "") != (expected == "connected") {
			t.Fatalf("扫码状态 %s，预期 %s，错误 %v", state, expected, err)
		}
		credential = value
	}
	profile, err := c.Profile(t.Context(), credential)
	if err != nil || profile.Nickname != "Owner" || profile.VIPType == 0 {
		t.Fatal("概念版有效的赠送会员应生效", err)
	}
	audio, err := c.Audio(t.Context(), hash, credential)
	if err != nil || audio.Preview || audio.URL != "https://webfs.kugou.com/audio.mp3" {
		t.Fatal("解析会员音源失败", err)
	}
}

func TestProfileUsesScannedIDWhenDetailOmitsIt(t *testing.T) {
	for _, tc := range []struct {
		name      string
		detail    string
		vip       string
		queryVIP  bool
		wantError bool
	}{
		{"nickname only", `{"nickname":"Owner"}`, `{"userid":123,"is_vip":1}`, true, false},
		{"blank id", `{"userid":""}`, `{"is_vip":1}`, true, false},
		{"optional display fields", `{"userid":null,"nickname":0}`, `{"userid":"123","is_vip":"1"}`, true, false},
		{"zero id", `{"userid":"0"}`, `{"vip_type":"1"}`, true, false},
		{"snake case", `{"user_id":"123"}`, `{"user_id":123,"is_vip":1}`, true, false},
		{"malformed id", `{"userid":"invalid"}`, `{}`, false, true},
		{"conflicting ids", `{"userid":123,"user_id":456}`, `{}`, false, true},
		{"other account in detail", `{"userid":456}`, `{}`, false, true},
		{"other account in vip", `{"nickname":"Owner"}`, `{"user_id":"456","is_vip":1}`, true, true},
		{"missing vip", `{}`, `null`, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var checked atomic.Bool
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var params struct{ Cookie map[string]string }
				if json.NewDecoder(r.Body).Decode(&params) != nil || params.Cookie["userid"] != "123" || params.Cookie["token"] == "" {
					t.Error("用户详情与会员查询必须使用同一次扫码确认的账号")
				}
				switch r.URL.Path {
				case "/user/detail":
					fmt.Fprintf(w, `{"status":"1","error_code":"0","data":%s}`, tc.detail)
				case "/user/vip/detail":
					checked.Store(true)
					fmt.Fprintf(w, `{"status":1,"data":%s}`, tc.vip)
				default:
					t.Error("调用了意外接口", r.URL.Path)
				}
			}))
			defer api.Close()
			credential, _ := json.Marshal(map[string]string{"userid": "123", "token": t.Name()})
			profile, err := New(api.URL).Profile(t.Context(), string(credential))
			if checked.Load() != tc.queryVIP || (err != nil) != tc.wantError {
				t.Fatalf("会员查询 %t，错误 %v", checked.Load(), err)
			}
			if !tc.wantError && (profile.UserID != 123 || profile.VIPType == 0) {
				t.Fatal("应使用扫码确认的账号和会员接口返回的权益")
			}
		})
	}
}

func TestProfileWithCodeOnlyRejectsExplicitFailure(t *testing.T) {
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			io.WriteString(w, `{"code":200,"data":{"nick_name":"Owner"}}`)
		case 2:
			io.WriteString(w, `{"code":"200","data":{"is_vip":0,"vip_type":"1"}}`)
		case 3:
			io.WriteString(w, `{"code":200,"status":0,"data":{}}`)
		default:
			t.Error("用户详情明确失败时应中止授权")
		}
	}))
	defer api.Close()
	credential, _ := json.Marshal(map[string]string{"userid": "123", "token": t.Name()})
	client := New(api.URL)
	profile, err := client.Profile(t.Context(), string(credential))
	if err != nil || profile.Nickname != "Owner" || profile.VIPType != 0 {
		t.Fatal("应识别昵称且以明确的 is_vip=0 为准", err)
	}
	if _, err := client.Profile(t.Context(), string(credential)); !errors.Is(err, musicapi.ErrUnavailable) || calls.Load() != 3 {
		t.Fatal("应优先处理酷狗返回的失败状态", err)
	}
}

func TestPlaybackRestrictions(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef"
	const credential = `{"userid":"123","token":"test-token"}`
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			io.WriteString(w, `{"status":1,"priv_status":"0","url":["https://webfs.kugou.com/sample.mp3"]}`)
		case 2:
			io.WriteString(w, `{"status":2,"url":["https://webfs.kugou.com/blocked.mp3"]}`)
		case 3:
			w.WriteHeader(http.StatusBadGateway)
			io.WriteString(w, `{"status":0,"error_code":20018}`)
		case 4:
			w.WriteHeader(http.StatusBadGateway)
			io.WriteString(w, `{"status":0,"errcode":20028}`)
		default:
			t.Error("验证受限后仍在请求音源")
		}
	}))
	defer api.Close()
	c := New(api.URL)
	if audio, err := c.Audio(t.Context(), hash, credential); err != nil || !audio.Preview {
		t.Fatal("受限片段只能试听", err)
	}
	for _, expected := range []error{musicapi.ErrNoAudio, musicapi.ErrExpired, musicapi.ErrLimited, musicapi.ErrLimited} {
		if _, err := c.Audio(t.Context(), hash, credential); !errors.Is(err, expected) {
			t.Fatalf("应返回 %v，实际 %v", expected, err)
		}
	}
}

func TestMetingSongHash(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef"
	const prefix = "https://meting.example.org/api?server=kugou&type=url&id="
	if SongHash("", prefix+strings.ToUpper(hash)+"&auth=example") != hash || SongHash(hash, "") != hash {
		t.Fatal("无法读取酷狗曲目标识")
	}
	for _, raw := range []string{prefix + "12345", prefix + hash + "0", "https://example.org/?server=netease&type=url&id=" + hash} {
		if SongHash("", raw) != "" {
			t.Error("无法识别的链接只应走公开试听")
		}
	}
}

func TestCollectionPaginatesWithoutCredentials(t *testing.T) {
	const id = "collection_3_123_7_0"
	const hash = "0123456789abcdef0123456789abcdef"
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var params struct {
			ID             string
			Page, Pagesize int
			Cookie         json.RawMessage
		}
		page := int(calls.Add(1))
		if r.Method != http.MethodPost || r.URL.Path != "/playlist/track/all" || json.NewDecoder(r.Body).Decode(&params) != nil ||
			params.ID != id || params.Page != page || params.Pagesize <= 0 || page > 2 || params.Cookie != nil || r.Header.Get("Cookie") != "" {
			t.Error("自建歌单必须按页匿名读取")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var rows string
		if page == 1 {
			rows = `{"name":"A - Title","hash":"` + strings.ToUpper(hash) + `","singerinfo":[{"name":"A"},{"name":"B"}],"trans_param":{"union_cover":"http://img.example.org/{size}"}}` + strings.Repeat(`,{"shield":1}`, params.Pagesize-1)
		} else {
			rows = `{"name":"Singer - Next","hash":"` + strings.Repeat("a", 32) + `"}`
		}
		fmt.Fprintf(w, `{"status":"1","data":{"list_info":{"global_collection_id":%q,"is_pri":"0"},"count":"%d","begin_idx":%d,"songs":[%s]}}`, id, params.Pagesize+1, (page-1)*params.Pagesize, rows)
	}))
	defer api.Close()
	tracks, err := New(api.URL).Collection(t.Context(), id)
	if err != nil || calls.Load() != 2 || len(tracks) != 2 {
		t.Fatal("屏蔽行不能截断歌单", err)
	}
	if tracks[0].Name != "Title" || tracks[0].Artist != "A、B" || tracks[0].KugouHash != hash || tracks[0].Cover != "https://img.example.org/400" ||
		tracks[1].Name != "Next" || tracks[1].Artist != "Singer" {
		t.Fatal("曲名、歌手、封面或酷狗标识错误")
	}
}

func TestCollectionRejectsPrivateAndMismatchedPlaylists(t *testing.T) {
	const id = "collection_3_123_7_0"
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := `{"is_pri":1}`
		if calls.Add(1) == 2 {
			info = `{"global_collection_id":"collection_3_123_8_0"}`
		}
		fmt.Fprintf(w, `{"status":1,"data":{"list_info":%s,"songs":[{"hash":"0123456789abcdef0123456789abcdef"}]}}`, info)
	}))
	defer api.Close()
	client := New(api.URL)
	for _, playlist := range []string{"-2147483648", "collection_3_123_7", id, id} {
		if songs, err := client.Collection(t.Context(), playlist); len(songs) != 0 || !errors.Is(err, musicapi.ErrNoAudio) {
			t.Fatal("无效、私密或不匹配的歌单不可用于前台", err)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("无效歌单标识不应触发请求")
	}
}

func TestCollectionLyricsUsePublicHash(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef"
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var params struct {
			Hash, ID, AccessKey, Fmt string
			Decode                   bool
			Cookie                   json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&params) != nil || params.Cookie != nil || r.Header.Get("Cookie") != "" {
			t.Error("歌词查询应为匿名请求")
		}
		switch r.URL.Path {
		case "/search/lyric":
			if params.Hash != hash {
				t.Error("未按原曲标识查询")
			}
			io.WriteString(w, `{"status":200,"errcode":200,"candidates":[{"id":"456","accesskey":"sample"}]}`)
		case "/lyric":
			if params.ID != "456" || params.AccessKey != "sample" || params.Fmt != "lrc" || !params.Decode {
				t.Error("歌词下载参数不正确")
			}
			io.WriteString(w, `{"status":200,"error_code":0,"decodeContent":"[00:01]text"}`)
		default:
			t.Error("调用了意外接口", r.URL.Path)
		}
	}))
	defer api.Close()
	if text, err := New(api.URL).Lyrics(t.Context(), hash); err != nil || text != "[00:01]text" {
		t.Fatal("未取得匹配歌词", err)
	}
}
