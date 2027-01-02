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

func TestPlaybackRestrictions(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef"
	const credential = `{"userid":"123","token":"test-token"}`
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			io.WriteString(w, `{"status":1,"priv_status":0,"url":["https://webfs.kugou.com/sample.mp3"]}`)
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
