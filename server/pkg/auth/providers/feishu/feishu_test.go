package feishu

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"flec_blog/config"

	"golang.org/x/oauth2"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestEnterpriseAuthorization(t *testing.T) {
	cfg := config.FeishuConfig{AppID: "cli_test", AppSecret: "test", TenantKey: "internal", RedirectURL: "https://api.example.org/api/v1/auth/feishu/callback"}
	p := New(cfg)
	session, err := p.BeginAuth("state")
	if err != nil {
		t.Fatal(err)
	}
	target, err := session.GetAuthURL()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Host != "accounts.feishu.cn" || q.Get("client_id") != cfg.AppID || q.Get("state") != "state" ||
		q.Get("redirect_uri") != cfg.RedirectURL || q.Has("client_secret") || q.Get("code_challenge_method") != "S256" {
		t.Fatal("飞书授权参数错误")
	}
	info := `{"code":0,"data":{"tenant_key":"internal","open_id":"ou_a","name":"Member"}}`
	p.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.String() {
		case "https://open.feishu.cn/open-apis/authen/v2/oauth/token":
			var payload map[string]string
			if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json; charset=utf-8" ||
				json.NewDecoder(r.Body).Decode(&payload) != nil || payload["grant_type"] != "authorization_code" ||
				payload["client_id"] != cfg.AppID || payload["client_secret"] != cfg.AppSecret || payload["code"] != "one-time" ||
				payload["redirect_uri"] != q.Get("redirect_uri") || oauth2.S256ChallengeFromVerifier(payload["code_verifier"]) != q.Get("code_challenge") {
				t.Fatal("飞书换取令牌时缺少凭据或 PKCE 参数不匹配")
			}
			body = `{"code":0,"access_token":"test-token","token_type":"Bearer"}`
		case userInfoURL:
			if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer test-token" {
				t.Fatal("获取用户信息时授权头错误")
			}
			body = info
		default:
			t.Fatal("未知飞书接口")
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	session, err = p.UnmarshalSession(session.Marshal())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Authorize(p, url.Values{"code": {"one-time"}}); err != nil {
		t.Fatal(err)
	}
	user, err := p.FetchUser(session)
	if err != nil || user.UserID == "" || user.Name != "Member" || user.Email != "" {
		t.Fatal("企业内部成员应能在没有邮箱权限时登录", err)
	}
	for _, invalid := range []string{
		`{"code":0,"data":{"tenant_key":"external","open_id":"ou_a"}}`,
		`{"code":0,"data":{"open_id":"ou_a"}}`,
		`{"code":0,"data":{"tenant_key":"internal"}}`,
		`{"code":20021,"data":{"tenant_key":"internal","open_id":"ou_a"}}`,
	} {
		info = invalid
		if _, err := p.FetchUser(session); err == nil {
			t.Errorf("接受了无效的企业身份 %s", info)
		}
	}
}

func TestTokenFailureIsRedactedAndNotRetried(t *testing.T) {
	p := New(config.FeishuConfig{AppID: "cli_test", AppSecret: "test"})
	login, err := p.BeginAuth("state")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	p.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(
			`{"code":20049,"error":"invalid_grant","error_description":"sensitive"}`))}, nil
	})
	_, err = login.Authorize(p, url.Values{"code": {"one-time"}})
	var failure *APIError
	if !errors.As(err, &failure) || failure.Code != 20049 || failure.HTTPStatus != 400 || strings.Contains(err.Error(), "sensitive") || calls != 1 {
		t.Fatal("换取失败时应保留数字错误码，禁止回显原始响应或重试授权码")
	}
}
