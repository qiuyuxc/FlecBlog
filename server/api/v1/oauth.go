package v1

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"flec_blog/config"
	"flec_blog/internal/service"
	"flec_blog/pkg/auth"
	"flec_blog/pkg/auth/providers/feishu"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"
	"flec_blog/pkg/upload"
	"flec_blog/pkg/utils"

	"github.com/gin-gonic/gin"
	"github.com/markbates/goth"
)

const oauthTTL = 10 * time.Minute

// 授权目的、绑定身份和 PKCE 校验值仅存于加密的 HttpOnly Cookie。发给提供商的 state 为随机值。
type oauthFlow struct {
	State     string
	Session   string
	Admin     bool
	Redirect  string
	BindToken string
}

func (f oauthFlow) returnURL(site config.BasicConfig, params url.Values) string {
	base, path := site.BlogURL, "/oauth/callback"
	if base == "" {
		base = "http://localhost:3000"
	}
	if f.Admin {
		base, path = site.AdminURL, "/login"
	}
	if f.BindToken != "" {
		path = "/profile"
		if f.Admin {
			path = "/"
		}
	}
	if len(params) > 0 {
		path += "?" + params.Encode()
	}
	return strings.TrimRight(base, "/") + path
}

func (f oauthFlow) fail(ctx *gin.Context, site config.BasicConfig, err error) {
	key := "oauth.loginFailed"
	switch err {
	case errcode.OAuthRegistrationClosed, errcode.EmailExists, errcode.OAuthAlreadyBound, errcode.PermissionDenied, errcode.AccountDisabled, errcode.LoginTypeUnsupported:
		key = err.(*errcode.Error).GetKey()
	}
	// 第三方返回的错误可能含有凭据，日志和 URL 只使用站内错误标识。
	fields := []any{"provider", ctx.Param("provider"), "reason", key}
	if failure, ok := err.(*feishu.APIError); ok {
		fields = append(fields, "stage", failure.Stage, "http_status", failure.HTTPStatus, "feishu_code", failure.Code)
	} else if err == errcode.LoginExpired {
		fields = append(fields, "stage", "state_or_cookie")
	} else if ctx.Query("error") != "" || ctx.Query("code") == "" && strings.HasSuffix(ctx.Request.URL.Path, "/callback") {
		fields = append(fields, "stage", "authorization")
	}
	slog.WarnContext(ctx.Request.Context(), "OAuth 授权失败", fields...)
	params := url.Values{"error": {key}}
	if f.BindToken != "" {
		params.Set("bind", "error")
	}
	ctx.Redirect(http.StatusFound, f.returnURL(site, params))
}

// AdminProviders 返回当前已启用且允许在管理端登录的平台
//
// @Summary 后台 OAuth 登录方式
// @Tags 认证
// @Success 200 {object} response.Response{data=[]string}
// @Router /auth/admin/providers [get]
func (c *UserController) AdminProviders(ctx *gin.Context) {
	cfg, _ := c.settingService.OAuthSettings()
	providers := make([]string, 0, len(cfg.AdminProviders))
	for _, name := range cfg.AdminProviders {
		if _, err := c.settingService.OAuthProvider(name, true); err == nil {
			providers = append(providers, name)
		}
	}
	ctx.Header("Cache-Control", "no-store")
	response.Success(ctx, providers)
}

// BeginAuth 第三方登录
//
// @Summary 跳转到第三方授权页面
// @Tags 认证
// @Param provider path string true "提供商 (feishu/github/gitee/google/qq/microsoft/oidc)"
// @Param target query string false "后台登录传 admin"
// @Param redirect query string false "博客登录成功后返回的站内路径"
// @Router /auth/{provider} [get]
func (c *UserController) BeginAuth(ctx *gin.Context) {
	flow := oauthFlow{Admin: ctx.Query("target") == "admin"}
	_, site := c.settingService.OAuthSettings()
	if ctx.Query("action") == "bind" {
		// 兼容旧版博客的绑定链接，新客户端通过带 Authorization 的 POST 发起。
		flow.BindToken = ctx.Query("token")
		user, source, err := c.userService.ValidateToken(flow.BindToken)
		if err != nil || flow.Admin || source.Admin || !c.userService.CanManageLogin(user, source) {
			flow.fail(ctx, site, errcode.PermissionDenied)
			return
		}
	}
	redirect := ctx.Query("redirect")
	if !flow.Admin && strings.HasPrefix(redirect, "/") && !strings.HasPrefix(redirect, "//") && !strings.Contains(redirect, "\\") {
		flow.Redirect = redirect
	}
	target, err := c.beginOAuth(ctx, flow)
	if err != nil {
		flow.fail(ctx, site, err)
		return
	}
	ctx.Redirect(http.StatusFound, target)
}

// BeginBind 绑定当前用户的第三方账号
//
// @Summary 获取账号绑定授权地址
// @Tags 用户
// @Security BearerAuth
// @Param provider path string true "提供商"
// @Success 200 {object} response.Response{data=map[string]string}
// @Router /user/oauth/{provider} [post]
func (c *UserController) BeginBind(ctx *gin.Context) {
	token, ok := strings.CutPrefix(ctx.GetHeader("Authorization"), "Bearer ")
	if !ok || token == "" {
		response.Error(ctx, errcode.Unauthorized)
		return
	}
	source := ctx.MustGet("login_source").(utils.LoginSource)
	target, err := c.beginOAuth(ctx, oauthFlow{Admin: source.Admin, BindToken: token})
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, gin.H{"url": target})
}

func (c *UserController) beginOAuth(ctx *gin.Context, flow oauthFlow) (string, error) {
	name := ctx.Param("provider")
	provider, err := c.settingService.OAuthProvider(name, flow.Admin)
	if err != nil {
		return "", err
	}
	flow.State = rand.Text()
	session, err := provider.BeginAuth(flow.State)
	if err != nil {
		return "", err
	}
	target, err := session.GetAuthURL()
	if err != nil {
		return "", err
	}
	flow.Session = session.Marshal()
	cfg, _ := c.settingService.OAuthSettings()
	cookieName := "flec_oauth_" + name
	value, err := auth.Codec(cfg.SessionSecret, oauthTTL).Encode(cookieName, flow)
	if err != nil {
		return "", err
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Referrer-Policy", "no-referrer")
	auth.SetOAuthCookie(ctx, cookieName, value, oauthTTL)
	return target, nil
}

func fetchOAuthUser(provider goth.Provider, flow oauthFlow, code string) (goth.User, error) {
	session, err := provider.UnmarshalSession(flow.Session)
	if err != nil {
		return goth.User{}, err
	}
	if _, err = session.Authorize(provider, url.Values{"code": {code}}); err != nil {
		return goth.User{}, err
	}
	return provider.FetchUser(session)
}

// AuthCallback 第三方认证回调
//
// @Summary 校验授权状态，完成绑定或跳转到前端完成登录
// @Tags 认证
// @Param provider path string true "提供商"
// @Router /auth/{provider}/callback [get]
func (c *UserController) AuthCallback(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Referrer-Policy", "no-referrer")
	cfg, site := c.settingService.OAuthSettings()
	name := ctx.Param("provider")
	cookieName := "flec_oauth_" + name
	value, _ := ctx.Cookie(cookieName)
	var flow oauthFlow
	if !service.IsOAuthProvider(name) || auth.Codec(cfg.SessionSecret, oauthTTL).Decode(cookieName, value, &flow) != nil ||
		flow.State == "" || flow.State != ctx.Query("state") {
		flow.fail(ctx, site, errcode.LoginExpired)
		return
	}
	auth.SetOAuthCookie(ctx, cookieName, "", -time.Second)
	provider, err := c.settingService.OAuthProvider(name, flow.Admin)
	if err != nil || ctx.Query("error") != "" || ctx.Query("code") == "" {
		flow.fail(ctx, site, err)
		return
	}
	identity, err := fetchOAuthUser(provider, flow, ctx.Query("code"))
	if err != nil || identity.UserID == "" || (name == "gitee" && identity.UserID == "0") {
		flow.fail(ctx, site, err)
		return
	}
	host := upload.ExtractHostFromContext(ctx)
	if flow.BindToken != "" {
		user, source, err := c.userService.ValidateToken(flow.BindToken)
		if err != nil || source.Admin != flow.Admin || !c.userService.CanManageLogin(user, source) {
			flow.fail(ctx, site, errcode.PermissionDenied)
			return
		}
		if _, err = c.userService.BindOAuth(user.ID, name, identity.UserID, identity.Email, identity.AvatarURL, host); err != nil {
			flow.fail(ctx, site, err)
			return
		}
		ctx.Redirect(http.StatusFound, flow.returnURL(site, url.Values{"bind": {"success"}, "provider": {name}}))
		return
	}
	nickname := identity.NickName
	if nickname == "" {
		nickname = identity.Name
	}
	if nickname == "" {
		nickname = "用户" + strconv.FormatInt(time.Now().UnixMilli()%1000000, 10)
	}
	if identity.Email == "" {
		identity.Email = name + "_" + identity.UserID + utils.VirtualEmailSuffix
	}
	result, _, err := c.userService.LoginBySocial(ctx.Request.Context(), name, identity.UserID, identity.Email, nickname, identity.AvatarURL, host, flow.Admin)
	if err != nil {
		flow.fail(ctx, site, err)
		return
	}
	params := url.Values{}
	if flow.Redirect != "" {
		params.Set("redirect", flow.Redirect)
	}
	fragment := url.Values{"challenge": {result.Challenge}}
	if result.TwoFactorRequired {
		fragment.Set("two_factor", "1")
	}
	ctx.Redirect(http.StatusFound, flow.returnURL(site, params)+"#"+fragment.Encode())
}
