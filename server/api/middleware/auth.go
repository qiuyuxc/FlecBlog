package middleware

import (
	"crypto/subtle"
	"strings"

	"flec_blog/internal/model"
	"flec_blog/internal/service"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"
	"flec_blog/pkg/utils"

	"github.com/gin-gonic/gin"
)

// CommentAuth 携带登录凭据时必须验证，令牌失效由客户端刷新后重试。
func CommentAuth(users *service.UserService, settings *service.SettingService) gin.HandlerFunc {
	auth := Auth(users)
	return func(c *gin.Context) {
		if c.GetHeader("Authorization") != "" {
			auth(c)
			return
		}
		basic, err := settings.GetByGroup(model.SettingGroupBasic, true)
		if err != nil || basic["comment_require_login"] != "false" {
			response.Error(c, errcode.LoginRequired)
			c.Abort()
		}
	}
}

// Auth JWT认证中间件
// 验证请求头中的 Bearer Token，并将用户信息注入上下文
// 同时支持从 URL 参数 token 中获取（用于 OAuth 绑定等浏览器跳转场景）
// 使用: router.Use(middleware.Auth(userService))
// 上下文注入: c.Get("user") 和 c.Get("user_id")
func Auth(userService *service.UserService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var token string

		// 优先从 Authorization header 获取
		authHeader := c.GetHeader("Authorization")
		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && parts[0] == "Bearer" {
				token = parts[1]
			}
		}

		// 如果 header 中没有，尝试从 URL 参数获取（用于 OAuth 绑定跳转）
		if token == "" {
			token = c.Query("token")
		}

		if token == "" {
			response.Error(c, errcode.Unauthorized)
			c.Abort()
			return
		}

		user, source, err := userService.ValidateToken(token)
		if err != nil {
			response.Error(c, errcode.TokenError)
			c.Abort()
			return
		}

		c.Set("user", user)
		c.Set("user_id", user.ID)
		c.Set("login_source", source)
		c.Next()
	}
}

// ManageLogin 保护凭据变更入口，避免用受限的博客登录方式给管理员添加新凭据。
func ManageLogin(users *service.UserService) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("user").(*model.User)
		source := c.MustGet("login_source").(utils.LoginSource)
		if !users.CanManageLogin(user, source) {
			response.Error(c, errcode.PermissionDenied)
			c.Abort()
		}
	}
}

// OptionalAuth 可选JWT认证中间件
// 如果请求头中有有效的 Bearer Token，则将用户信息注入上下文
// 如果没有或无效，则继续执行，不中断请求（适用于支持游客和登录用户的接口）
// 使用: router.Use(middleware.OptionalAuth(userService))
// 上下文注入: c.Get("user") 和 c.Get("user_id") (可能为nil)
func OptionalAuth(userService *service.UserService) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			// 没有 token，继续执行（作为游客）
			c.Next()
			return
		}

		// 检查 Bearer token 格式
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			// token 格式无效，继续执行（作为游客）
			c.Next()
			return
		}

		// 验证 token
		user, _, err := userService.ValidateToken(parts[1])
		if err != nil {
			// token 无效，继续执行（作为游客）
			c.Next()
			return
		}

		// token 有效，设置用户信息
		c.Set("user", user)
		c.Set("user_id", user.ID)
		c.Next()
	}
}

// MCPAuth MCP 专用 Bearer 鉴权中间件
// 验证请求头中的 Bearer Token，与动态提供的 MCP Secret 进行比对
// 使用: router.Any("/mcp", middleware.MCPAuth(settingService.MCPSecret), mcpHandler)
func MCPAuth(secretProvider func() string) gin.HandlerFunc {
	if secretProvider == nil {
		secretProvider = func() string { return "" }
	}
	return func(c *gin.Context) {
		// 从 Authorization header 获取 Bearer token
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")

		// 获取当前 MCP Secret（支持热重载）
		secret := secretProvider()

		// 比对 token 与 secret
		if ok && token != "" && secret != "" &&
			subtle.ConstantTimeCompare([]byte(token), []byte(secret)) == 1 {
			c.Next()
			return
		}

		// 认证失败
		response.Error(c, errcode.Unauthorized)
		c.Abort()
	}
}
