package service

import (
	"net/url"
	"slices"
	"strings"

	"flec_blog/config"
	"flec_blog/pkg/errcode"

	"github.com/markbates/goth"
)

const (
	keyFeishuFrontend     = "feishu.frontend_enabled"
	KeyFeishuFrontendHint = "feishu.frontend_hint"
)

// 微信小程序的扫码流程与这些网页授权提供商使用不同的接口。
func IsOAuthProvider(provider string) bool {
	switch provider {
	case "feishu", "github", "gitee", "google", "qq", "microsoft", "oidc":
		return true
	}
	return false
}

func loadOAuthConfig(values map[string]string) config.OAuthConfig {
	provider := func(name string) config.OAuthProviderConfig {
		return config.OAuthProviderConfig{
			Enabled:      values[name+".enabled"] == "true",
			ClientID:     values[name+".client_id"],
			ClientSecret: values[name+".client_secret"],
			RedirectURL:  values[name+".redirect_url"],
		}
	}
	// 旧配置缺少该项时使用默认值。管理员主动清空名单时仅允许密码登录。
	allowed, ok := values[KeyOAuthAdminProviders]
	if !ok {
		allowed = "feishu"
	}
	cfg := config.OAuthConfig{
		WechatEnabled: values[KeyOAuthWechatEnabled] == "true",
		Github:        provider("github"),
		Gitee:         provider("gitee"),
		Google:        provider("google"),
		QQ:            provider("qq"),
		Microsoft:     provider("microsoft"),
		OIDC: config.OIDCConfig{
			Enabled:      values["oidc.enabled"] == "true",
			IssuerURL:    values["oidc.issuer_url"],
			ClientID:     values["oidc.client_id"],
			ClientSecret: values["oidc.client_secret"],
			RedirectURL:  values["oidc.redirect_url"],
		},
		Feishu: config.FeishuConfig{
			Enabled:         values["feishu.enabled"] == "true",
			FrontendEnabled: values[keyFeishuFrontend] == "true",
			AppID:           values["feishu.app_id"],
			AppSecret:       values["feishu.app_secret"],
			TenantKey:       values["feishu.tenant_key"],
			RedirectURL:     values["feishu.redirect_url"],
		},
	}
	for _, name := range strings.Split(allowed, ",") {
		if IsOAuthProvider(name) && !slices.Contains(cfg.AdminProviders, name) {
			cfg.AdminProviders = append(cfg.AdminProviders, name)
		}
	}
	return cfg
}

func validateOAuthUpdate(current, updates map[string]string) error {
	if _, supplied := updates[KeyOAuthSessionSecret]; supplied {
		return errcode.InvalidParams
	}
	if list, ok := updates[KeyOAuthAdminProviders]; ok && list != "" {
		var names []string
		for _, item := range strings.Split(list, ",") {
			name := strings.TrimSpace(item)
			if !IsOAuthProvider(name) {
				return errcode.LoginTypeUnsupported
			}
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		updates[KeyOAuthAdminProviders] = strings.Join(names, ",")
	}
	for key, value := range updates {
		if !strings.HasPrefix(key, "feishu.") {
			continue
		}
		trimmed := strings.TrimSpace(value)
		if key != KeyFeishuFrontendHint || trimmed == "" {
			value = trimmed
		}
		current[key] = value
		updates[key] = value
	}
	if value, ok := updates[keyFeishuFrontend]; ok && value != "true" && value != "false" {
		return errcode.InvalidParams
	}
	if enabled, ok := current["feishu.enabled"]; !ok || enabled == "false" {
		return nil
	}
	feishu := loadOAuthConfig(current).Feishu
	callback, err := url.Parse(feishu.RedirectURL)
	if !feishu.Enabled || feishu.AppID == "" || feishu.AppSecret == "" || feishu.TenantKey == "" || err != nil ||
		(callback.Scheme != "https" && callback.Scheme != "http") || callback.Hostname() == "" || callback.User != nil ||
		!strings.HasSuffix(callback.Path, "/auth/feishu/callback") || callback.Fragment != "" || callback.RawQuery != "" {
		return errcode.InvalidParams.WithKey("setting.oauth.invalidFeishu").WithMsg("请填写飞书应用凭据、企业标识和正确的回调地址")
	}
	return nil
}

func (s *SettingService) OAuthSettings() (config.OAuthConfig, config.BasicConfig) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config.OAuth, s.config.Basic
}

// OAuthProvider 在授权、回调和会话校验时按登录入口检查当前策略。
func (s *SettingService) OAuthProvider(name string, admin bool) (goth.Provider, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !IsOAuthProvider(name) || (admin && !slices.Contains(s.config.OAuth.AdminProviders, name)) {
		return nil, errcode.LoginTypeUnsupported
	}
	if !admin && name == "feishu" && !s.config.OAuth.Feishu.FrontendEnabled {
		return nil, errcode.LoginTypeUnsupported
	}
	p, err := goth.GetProvider(name)
	if err != nil {
		return nil, errcode.LoginTypeUnsupported
	}
	return p, nil
}
