// Package feishu 实现飞书企业自建应用的网页授权。
package feishu

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"flec_blog/config"

	"github.com/markbates/goth"
	"golang.org/x/oauth2"
)

const userInfoURL = "https://open.feishu.cn/open-apis/authen/v1/user_info"

// APIError 仅保留可安全记录的阶段和数字错误码，飞书原始响应可能包含敏感信息。
type APIError struct {
	Stage      string
	HTTPStatus int
	Code       int
}

func (e *APIError) Error() string { return "飞书授权失败: " + e.Stage }

type Provider struct {
	name      string
	tenantKey string
	config    oauth2.Config
	client    *http.Client
}

func New(cfg config.FeishuConfig) *Provider {
	return &Provider{
		name:      "feishu",
		tenantKey: cfg.TenantKey,
		config: oauth2.Config{
			ClientID: cfg.AppID, ClientSecret: cfg.AppSecret, RedirectURL: cfg.RedirectURL,
			Endpoint: oauth2.Endpoint{
				AuthURL: "https://accounts.feishu.cn/open-apis/authen/v1/authorize",
				// 飞书「获取授权码」的 code_challenge 说明要求这个网页入口暂时搭配 v2。
				TokenURL: "https://open.feishu.cn/open-apis/authen/v2/oauth/token",
			},
		},
		client: &http.Client{
			Timeout:       15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (p *Provider) Name() string                { return p.name }
func (p *Provider) SetName(name string)         { p.name = name }
func (p *Provider) Debug(bool)                  {}
func (p *Provider) RefreshTokenAvailable() bool { return false }
func (p *Provider) RefreshToken(string) (*oauth2.Token, error) {
	return nil, errors.New("飞书登录未申请离线访问权限")
}

type session struct {
	URL         string
	Verifier    string
	accessToken string
}

func (p *Provider) BeginAuth(state string) (goth.Session, error) {
	verifier := oauth2.GenerateVerifier()
	return &session{
		URL:      p.config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)),
		Verifier: verifier,
	}, nil
}

func (s *session) GetAuthURL() (string, error) { return s.URL, nil }

func (s *session) Marshal() string {
	data, _ := json.Marshal(s)
	return string(data)
}

func (p *Provider) UnmarshalSession(data string) (goth.Session, error) {
	var s session
	if err := json.Unmarshal([]byte(data), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (s *session) Authorize(provider goth.Provider, params goth.Params) (string, error) {
	p := provider.(*Provider)
	if params.Get("code") == "" || len(s.Verifier) < 43 || len(s.Verifier) > 128 {
		return "", &APIError{Stage: "pkce_session"}
	}
	// v2 要求 JSON。授权码为一次性，失败时由用户重新发起完整授权。
	body, err := json.Marshal(map[string]string{
		"grant_type": "authorization_code", "client_id": p.config.ClientID,
		"client_secret": p.config.ClientSecret, "redirect_uri": p.config.RedirectURL,
		"code": params.Get("code"), "code_verifier": s.Verifier,
	})
	if err != nil {
		return "", err
	}
	s.Verifier = ""
	resp, err := p.client.Post(p.config.Endpoint.TokenURL, "application/json; charset=utf-8", bytes.NewReader(body))
	if err != nil {
		return "", &APIError{Stage: "token_transport"}
	}
	defer resp.Body.Close()
	var token struct {
		Code        int    `json:"code"`
		Error       string `json:"error"`
		AccessToken string `json:"access_token"`
	}
	token.Code = -1
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&token) != nil || resp.StatusCode != http.StatusOK || token.Code != 0 || token.Error != "" || token.AccessToken == "" {
		return "", &APIError{Stage: "token_v2", HTTPStatus: resp.StatusCode, Code: token.Code}
	}
	s.accessToken = token.AccessToken
	return s.accessToken, nil
}

func (p *Provider) FetchUser(s goth.Session) (goth.User, error) {
	token := s.(*session).accessToken
	if token == "" || p.tenantKey == "" {
		return goth.User{}, errors.New("缺少飞书令牌或企业标识")
	}
	req, err := http.NewRequest(http.MethodGet, userInfoURL, nil)
	if err != nil {
		return goth.User{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := p.client.Do(req)
	if err != nil {
		return goth.User{}, &APIError{Stage: "user_info_transport"}
	}
	defer resp.Body.Close()
	var result struct {
		Code int `json:"code"`
		Data struct {
			TenantKey       string `json:"tenant_key"`
			OpenID          string `json:"open_id"`
			Name            string `json:"name"`
			AvatarURL       string `json:"avatar_url"`
			Email           string `json:"email"`
			EnterpriseEmail string `json:"enterprise_email"`
		} `json:"data"`
	}
	result.Code = -1
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil || resp.StatusCode != http.StatusOK || result.Code != 0 {
		return goth.User{}, &APIError{Stage: "user_info", HTTPStatus: resp.StatusCode, Code: result.Code}
	}
	u := result.Data
	if u.TenantKey != p.tenantKey {
		return goth.User{}, &APIError{Stage: "tenant_key"}
	}
	if strings.TrimSpace(u.OpenID) == "" {
		return goth.User{}, &APIError{Stage: "open_id"}
	}
	// Open ID 的作用域为应用。切换企业或应用后，旧绑定不能匹配新身份。
	id := sha256.Sum256([]byte(u.TenantKey + "\x00" + p.config.ClientID + "\x00" + u.OpenID))
	email := u.EnterpriseEmail
	if email == "" {
		email = u.Email
	}
	return goth.User{Provider: p.name, UserID: base64.RawURLEncoding.EncodeToString(id[:]), Name: u.Name, Email: email, AvatarURL: u.AvatarURL}, nil
}
