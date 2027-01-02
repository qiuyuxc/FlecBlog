package service

import (
	"crypto/rand"
	"slices"
	"testing"
	"time"

	"flec_blog/config"
	"flec_blog/internal/dto"
	"flec_blog/internal/model"
	"flec_blog/pkg/auth"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/utils"

	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/bcrypt"
)

func TestAdminOAuthPolicy(t *testing.T) {
	values := map[string]string{"github.enabled": "true", "github.client_id": "test"}
	cfg := &config.Config{OAuth: loadOAuthConfig(values)}
	if !slices.Equal(cfg.OAuth.AdminProviders, []string{"feishu"}) {
		t.Fatal("旧配置应只默认允许飞书")
	}
	auth.UpdateConfig(&cfg.OAuth)
	t.Cleanup(func() { auth.UpdateConfig(&config.OAuthConfig{}) })
	svc := &UserService{settings: &SettingService{config: cfg}}
	user := &model.User{Role: model.RoleAdmin, IsEnabled: true, GithubID: "github-user"}
	source := utils.LoginSource{Method: "github", Binding: svc.bindingHash(user, "github")}
	if svc.checkLoginSource(user, source) != nil || svc.CanManageLogin(user, source) {
		t.Fatal("非名单中的平台仅能登录博客")
	}
	source.Admin = true
	if svc.checkLoginSource(user, source) == nil {
		t.Fatal("后台默认不接受 GitHub")
	}
	cfg.OAuth.AdminProviders = []string{"github"}
	if err := svc.checkLoginSource(user, source); err != nil {
		t.Fatal(err)
	}
	user.Role = model.RoleUser
	if svc.checkLoginSource(user, source) != errcode.PermissionDenied {
		t.Fatal("普通成员不能登录后台")
	}
	values[KeyOAuthAdminProviders] = ""
	if len(loadOAuthConfig(values).AdminProviders) != 0 {
		t.Fatal("应允许主动清空后台名单")
	}
	if validateOAuthUpdate(values, map[string]string{KeyOAuthAdminProviders: "github,unknown"}) == nil {
		t.Fatal("不应允许未知提供商")
	}
	if validateOAuthUpdate(values, map[string]string{"feishu.enabled": "true"}) == nil {
		t.Fatal("缺少租户和应用凭据时禁止启用飞书")
	}
}

func TestFeishuFrontendRequiresOptIn(t *testing.T) {
	values := map[string]string{
		"feishu.enabled": "true", "feishu.app_id": "cli_test", "feishu.app_secret": rand.Text(),
		"feishu.tenant_key": "tenant", "feishu.redirect_url": "https://example.org/auth/feishu/callback",
	}
	cfg := &config.Config{OAuth: loadOAuthConfig(values)}
	auth.UpdateConfig(&cfg.OAuth)
	t.Cleanup(func() { auth.UpdateConfig(&config.OAuthConfig{}) })
	svc := &UserService{settings: &SettingService{config: cfg}}
	user := &model.User{IsEnabled: true, Role: model.RoleAdmin, FeishuID: "member"}
	blog := utils.LoginSource{Method: "feishu", Binding: svc.bindingHash(user, "feishu")}
	admin := blog
	admin.Admin = true
	if svc.checkLoginSource(user, blog) != errcode.LoginTypeUnsupported || svc.checkLoginSource(user, admin) != nil {
		t.Fatal("缺少前台开关时，飞书只应在后台名单内生效")
	}
	const hint = "  请使用企业账号\n登录飞书  "
	updates := map[string]string{keyFeishuFrontend: "true", KeyFeishuFrontendHint: hint}
	if err := validateOAuthUpdate(values, updates); err != nil {
		t.Fatal(err)
	}
	if updates[KeyFeishuFrontendHint] != hint {
		t.Fatal("应保留自定义登录提示中的空格和换行")
	}
	values[KeyOAuthAdminProviders] = ""
	cfg.OAuth = loadOAuthConfig(values)
	if svc.checkLoginSource(user, blog) != nil || svc.checkLoginSource(user, admin) != errcode.LoginTypeUnsupported {
		t.Fatal("允许前台飞书登录不能替代后台名单")
	}
	updates = map[string]string{keyFeishuFrontend: "false", KeyFeishuFrontendHint: " \t\n"}
	if err := validateOAuthUpdate(values, updates); err != nil {
		t.Fatal(err)
	}
	if updates[KeyFeishuFrontendHint] != "" {
		t.Fatal("纯空白登录提示应清空")
	}
	cfg.OAuth = loadOAuthConfig(values)
	if svc.checkLoginSource(user, blog) != errcode.LoginTypeUnsupported {
		t.Fatal("关闭前台开关后应拒绝旧飞书前台会话")
	}
	if err := validateOAuthUpdate(values, map[string]string{keyFeishuFrontend: "yes"}); err != errcode.InvalidParams {
		t.Fatal("应拒绝无效的飞书前台开关值")
	}
}

func TestTwoFactorEnrollmentAndReplay(t *testing.T) {
	svc := &UserService{config: &config.Config{JWT: config.JWTConfig{Secret: "test-only"}}}
	user := &model.User{Email: "member@example.org", Role: model.RoleAdmin, IsEnabled: true}
	user.ID = 1
	setup, err := svc.SetupTwoFactor(user, "")
	if err != nil || setup.PasswordRequired || user.TwoFactorSecret != "" {
		t.Fatal("配对前不能启用两步验证", err)
	}
	code, err := totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	req := &dto.TwoFactorCode{SetupToken: setup.SetupToken, Code: code}
	other := *user
	other.ID++
	if _, err = svc.enableTwoFactor(&other, req); err != errcode.TwoFactorSetupExpired {
		t.Fatal("配对凭据必须和用户绑定")
	}
	codes, err := svc.enableTwoFactor(user, req)
	if err != nil || len(codes) == 0 || user.TwoFactorSecret == setup.Secret {
		t.Fatal("配对失败", err)
	}
	result, refresh, err := svc.startLogin(user, "password", true, false)
	if err != nil || !result.TwoFactorRequired || result.Challenge == "" || result.User != nil || refresh != "" || result.AccessToken != "" {
		t.Fatal("第二步验证前不得签发会话", err)
	}
	if svc.verifySecondFactor(user, code) != errcode.TwoFactorInvalid {
		t.Fatal("配对码不能再次使用")
	}
	if svc.verifySecondFactor(user, codes[0]) != nil || svc.verifySecondFactor(user, codes[0]) != errcode.TwoFactorInvalid {
		t.Fatal("恢复码只能使用一次")
	}
	for range 4 {
		_ = svc.verifySecondFactor(user, "invalid")
	}
	if svc.verifySecondFactor(user, codes[1]) != errcode.TwoFactorLocked {
		t.Fatal("连续失败后应暂停验证")
	}
}

func TestTwoFactorShowsKeyBeforeConfirmation(t *testing.T) {
	svc := &UserService{config: &config.Config{JWT: config.JWTConfig{Secret: "setup-test"}}}
	password := "current password"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	user := &model.User{Email: "member@example.org", HasPassword: true, Password: string(hash)}
	user.ID = 5
	setup, err := svc.SetupTwoFactor(user, "")
	if err != nil || !setup.PasswordRequired || setup.Secret == "" || setup.QRCode == "" || user.TwoFactorSecret != "" {
		t.Fatal("应先提供新密钥和二维码", err)
	}
	code, err := totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	req := &dto.TwoFactorCode{SetupToken: setup.SetupToken, Code: code}
	if _, err = svc.enableTwoFactor(user, req); err != errcode.PasswordIncorrect || user.TwoFactorSecret != "" {
		t.Fatal("新密钥的动态码无法替代登录密码")
	}
	req.Password = password
	req.Code = "invalid"
	if _, err = svc.enableTwoFactor(user, req); err != errcode.TwoFactorSetupInvalid || user.TwoFactorSecret != "" {
		t.Fatal("配对失败时必须保持未启用状态")
	}
	req.Code = code
	if codes, err := svc.enableTwoFactor(user, req); err != nil || len(codes) != 8 {
		t.Fatal("首个验证码和密码正确应允许启用", err)
	}
}
