package feishu

import (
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
		case "https://accounts.feishu.cn/oauth/v3/token":
			if r.Method != "POST" || r.FormValue("client_secret") != cfg.AppSecret || r.FormValue("code") != "one-time" ||
				oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != q.Get("code_challenge") {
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
