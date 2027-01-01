package auth

import (
	"net/http"
	"time"

	"flec_blog/pkg/utils"

	"github.com/gin-gonic/gin"
)

const CommentPassCookie = "comment_pass"

func SetCommentPassCookie(ctx *gin.Context, pass string, ttl time.Duration) {
	ctx.SetSameSite(getSameSiteMode(ctx))
	ctx.SetCookie(CommentPassCookie, pass, int(ttl.Seconds()), ctx.Request.URL.Path, "", isHTTPS(ctx), true)
}

func refreshCookieName(admin bool) string {
	if admin {
		return "admin_refresh_token"
	}
	return "refresh_token"
}

// SetRefreshTokenCookie 前后台独立轮换刷新令牌，防止同一浏览器的两个登录互相覆盖。
func SetRefreshTokenCookie(ctx *gin.Context, refreshToken string, admin bool) {
	if refreshToken == "" {
		return
	}
	ctx.SetSameSite(getSameSiteMode(ctx))
	ctx.SetCookie(
		refreshCookieName(admin),
		refreshToken,
		utils.RefreshTokenExpireHours*3600,
		"/",
		"",
		isHTTPS(ctx),
		true,
	)
}

// ClearRefreshTokenCookie 清除 refresh token Cookie
func ClearRefreshTokenCookie(ctx *gin.Context, admin bool) {
	ctx.SetSameSite(getSameSiteMode(ctx))
	ctx.SetCookie(
		refreshCookieName(admin),
		"",
		-1,
		"/",
		"",
		isHTTPS(ctx),
		true,
	)
}

// GetRefreshTokenFromCookie 从 Cookie 获取 refresh token
func GetRefreshTokenFromCookie(ctx *gin.Context, admin bool) string {
	token, _ := ctx.Cookie(refreshCookieName(admin))
	return token
}

func SetOAuthCookie(ctx *gin.Context, name, value string, ttl time.Duration) {
	ctx.SetSameSite(getSameSiteMode(ctx))
	ctx.SetCookie(name, value, int(ttl.Seconds()), "/", "", isHTTPS(ctx), true)
}

// getSameSiteMode HTTPS 用 None（兼容跨域），HTTP 用 Lax（开发环境）
func getSameSiteMode(ctx *gin.Context) http.SameSite {
	if isHTTPS(ctx) {
		return http.SameSiteNoneMode
	}
	return http.SameSiteLaxMode
}

// isHTTPS 判断是否为 HTTPS
func isHTTPS(ctx *gin.Context) bool {
	if ctx.Request.TLS != nil {
		return true
	}
	return ctx.GetHeader("X-Forwarded-Proto") == "https"
}
