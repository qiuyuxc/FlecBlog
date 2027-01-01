package v1

import (
	"log/slog"
	"net/http"
	"strconv"

	"flec_blog/internal/dto"
	"flec_blog/internal/model"
	"flec_blog/internal/service"
	"flec_blog/pkg/auth"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"
	"flec_blog/pkg/upload"
	"flec_blog/pkg/utils"
	"flec_blog/pkg/wechat"

	"github.com/gin-gonic/gin"
)

// UserController 用户控制器
type UserController struct {
	userService         *service.UserService
	verificationService *service.VerificationService
	settingService      *service.SettingService
}

// NewUserController 创建用户控制器
func NewUserController(userService *service.UserService, verificationService *service.VerificationService, settingService *service.SettingService) *UserController {
	return &UserController{
		userService:         userService,
		verificationService: verificationService,
		settingService:      settingService,
	}
}

// ============ 认证接口 ============

// SendRegistrationCode 发送注册验证码
//
//	@Summary		发送注册验证码
//	@Description	邮箱注册启用验证时，发送 6 位验证码，有效期 10 分钟，同一邮箱每分钟限发一次
//	@Tags			认证
//	@Accept			json
//	@Produce		json
//	@Param			request body dto.RegistrationCodeRequest true "邮箱地址"
//	@Param			X-Captcha-Ticket header string false "收到 428 后重试时提供的一次性验证票据"
//	@Success		200 {object} response.Response
//	@Failure		400,403,409,428,429,503 {object} response.Response
//	@Router			/auth/register/code [post]
func (c *UserController) SendRegistrationCode(ctx *gin.Context) {
	var req dto.RegistrationCodeRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}
	if err := c.verificationService.SendRegistrationCode(ctx.Request.Context(), req.Email); err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, nil)
}

// Register 用户注册
//
//	@Summary		用户注册
//	@Description	邮箱密码注册。需验证邮箱时先发送注册验证码，提交时携带 code
//	@Tags			认证
//	@Accept			json
//	@Produce		json
//	@Param			request	body		dto.RegisterRequest	true	"注册信息"
//	@Param			X-Captcha-Ticket header string false "收到 428 后重试时提供的一次性验证票据"
//	@Success		200		{object}	response.Response{data=dto.LoginResponse}
//	@Failure		400,403,409,428,429,500 {object} response.Response
//	@Router			/auth/register [post]
func (c *UserController) Register(ctx *gin.Context) {
	var req dto.RegisterRequest

	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	var verification *model.Verification
	if ctx.GetBool(service.KeyEmailVerification) {
		var err error
		verification, err = c.verificationService.VerifyRegistrationCode(req.Email, req.Code)
		if err != nil {
			response.Error(ctx, err)
			return
		}
	}
	host := upload.ExtractHostFromContext(ctx)
	loginResp, refreshToken, err := c.userService.Register(ctx.Request.Context(), &req, host, verification)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	// 设置 refresh token 到 HttpOnly Cookie
	c.sendLogin(ctx, loginResp, refreshToken, "")
}

// Login 用户登录
//
//	@Summary		用户登录
//	@Description	邮箱密码登录，已开启两步验证时返回短期 challenge，验证通过后签发会话
//	@Tags			认证
//	@Accept			json
//	@Produce		json
//	@Param			target query string false "后台登录传 admin"
//	@Param			request	body		dto.LoginRequest	true	"登录信息"
//	@Success		200		{object}	response.Response{data=dto.LoginResponse}
//	@Failure		400		{object}	response.Response
//	@Failure		401		{object}	response.Response
//	@Failure		403		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/auth/login [post]
func (c *UserController) Login(ctx *gin.Context) {
	var req dto.LoginRequest

	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	loginResp, refreshToken, err := c.userService.Login(&req, ctx.Query("target") == "admin")
	if err != nil {
		response.Error(ctx, err)
		return
	}

	c.sendLogin(ctx, loginResp, refreshToken, req.WechatCode)
}

// 微信绑定与 Cookie 签发都必须等到两步验证成功后。
func (c *UserController) sendLogin(ctx *gin.Context, result *dto.LoginResponse, refreshToken, wechatCode string) {
	ctx.Header("Cache-Control", "no-store")
	if result.AccessToken != "" && result.Source.Method == "password" && !result.Source.Admin && wechatCode != "" {
		settings, err := c.settingService.GetByGroup(model.SettingGroupOAuth)
		if err == nil && settings[service.KeyOAuthWechatEnabled] == "true" {
			appID := settings[service.KeyOAuthWechatAppID]
			secret := settings[service.KeyOAuthWechatSecret]
			if openID, err := wechat.Code2Session(appID, secret, wechatCode); err == nil && openID != "" {
				_ = c.userService.BindWechatToUser(result.User.ID, openID)
			}
		}
	}
	auth.SetRefreshTokenCookie(ctx, refreshToken, result.Source.Admin)
	response.Success(ctx, result)
}

// WechatLogin 微信小程序登录
//
//	@Summary		微信小程序登录
//	@Description	使用微信小程序 wx.login 获取的 code 进行登录
//	@Tags			认证
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.WechatLoginRequest	true	"微信登录请求"
//	@Success		200		{object}	response.Response{data=dto.LoginResponse}
//	@Failure		400		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/auth/wechat [post]
func (c *UserController) WechatLogin(ctx *gin.Context) {
	var req dto.WechatLoginRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	// 读取微信小程序配置
	settings, err := c.settingService.GetByGroup("oauth")
	if err != nil {
		response.Error(ctx, errcode.WechatConfigFailed)
		return
	}

	if settings[service.KeyOAuthWechatEnabled] != "true" {
		response.Error(ctx, errcode.WechatLoginDisabled)
		return
	}

	appID := settings[service.KeyOAuthWechatAppID]
	appSecret := settings[service.KeyOAuthWechatSecret]
	if appID == "" || appSecret == "" {
		response.Error(ctx, errcode.WechatNotConfigured)
		return
	}

	// 调用微信 code2session 接口获取 openid
	openID, err := wechat.Code2Session(appID, appSecret, req.Code)
	if err != nil {
		slog.ErrorContext(ctx.Request.Context(), "微信 code2session 失败", slog.Any("err", err))
		response.Error(ctx, errcode.WechatLoginFailed)
		return
	}

	// 登录或创建用户
	loginResp, refreshToken, err := c.userService.LoginByWechat(ctx.Request.Context(), openID)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	c.sendLogin(ctx, loginResp, refreshToken, "")
}

// GetWechatQRCode 获取微信扫码登录二维码
//
//	@Summary		获取微信扫码登录二维码
//	@Description	创建 scene 并生成小程序码，scene 通过 X-Scene 响应头返回
//	@Tags			认证
//	@Produce		image/png
//	@Success		200	{file}	binary
//	@Failure		400	{object}	response.Response
//	@Failure		500	{object}	response.Response
//	@Router			/auth/wechat/qrcode [get]
func (c *UserController) GetWechatQRCode(ctx *gin.Context) {
	// 读取微信配置
	settings, err := c.settingService.GetByGroup("oauth")
	if err != nil {
		response.Error(ctx, errcode.WechatConfigFailed)
		return
	}
	if settings[service.KeyOAuthWechatEnabled] != "true" {
		response.Error(ctx, errcode.WechatLoginDisabled)
		return
	}
	appID := settings[service.KeyOAuthWechatAppID]
	appSecret := settings[service.KeyOAuthWechatSecret]
	if appID == "" || appSecret == "" {
		response.Error(ctx, errcode.WechatNotConfigured)
		return
	}

	// 创建 scene
	scene := c.userService.CreateWechatLoginScene()

	// 生成小程序码
	qrCode, err := wechat.GetUnlimitedQRCode(appID, appSecret, scene)
	if err != nil {
		slog.ErrorContext(ctx.Request.Context(), "生成微信小程序码失败", slog.Any("err", err))
		response.Error(ctx, errcode.WechatLoginFailed)
		return
	}

	ctx.Header("X-Scene", scene)
	ctx.Data(http.StatusOK, "image/png", qrCode)
}

// PollWechatScene 轮询微信扫码登录状态
//
//	@Summary		轮询微信扫码登录状态
//	@Description	Blog 端轮询此接口等待用户扫码确认
//	@Tags			认证
//	@Produce		json
//	@Param			scene	path		string	true	"场景值"
//	@Success		200		{object}	response.Response{data=dto.WechatPollResponse}
//	@Failure		400		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/auth/wechat/scene/{scene} [get]
func (c *UserController) PollWechatScene(ctx *gin.Context) {
	scene := ctx.Param("scene")
	if scene == "" {
		response.Error(ctx, errcode.SceneRequired)
		return
	}

	status, confirmed, exists := c.userService.GetWechatLoginScene(scene)
	if !exists {
		response.Success(ctx, dto.WechatPollResponse{Status: "expired"})
		return
	}

	switch status {
	case "pending":
		response.Success(ctx, dto.WechatPollResponse{Status: "pending"})
	case "confirmed":
		loginResp, refreshToken, err := c.userService.LoginByWechatScene(confirmed)
		if err != nil {
			response.Success(ctx, dto.WechatPollResponse{Status: "expired"})
			return
		}
		ctx.Header("Cache-Control", "no-store")
		auth.SetRefreshTokenCookie(ctx, refreshToken, false)
		response.Success(ctx, dto.WechatPollResponse{
			Status:      "confirmed",
			AccessToken: loginResp.AccessToken,
			Challenge:   loginResp.Challenge,
		})
	default:
		response.Success(ctx, dto.WechatPollResponse{Status: "expired"})
	}
}

// ConfirmWechatLogin 小程序确认扫码登录授权
//
//	@Summary		小程序确认扫码登录授权
//	@Description	小程序用户通过微信身份确认授权
//	@Tags			认证
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.WechatConfirmRequest	true	"确认请求"
//	@Success		200		{object}	response.Response
//	@Failure		400		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/auth/wechat/confirm [post]
func (c *UserController) ConfirmWechatLogin(ctx *gin.Context) {
	var req dto.WechatConfirmRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	// 读取微信配置
	settings, err := c.settingService.GetByGroup("oauth")
	if err != nil {
		response.Error(ctx, errcode.WechatConfigFailed)
		return
	}
	appID := settings[service.KeyOAuthWechatAppID]
	appSecret := settings[service.KeyOAuthWechatSecret]
	if appID == "" || appSecret == "" {
		response.Error(ctx, errcode.WechatNotConfigured)
		return
	}

	// 用 code 换 openid
	openID, err := wechat.Code2Session(appID, appSecret, req.Code)
	if err != nil {
		response.Error(ctx, errcode.WechatVerifyFailed)
		return
	}

	// 通过 openid 查找或创建用户
	user, err := c.userService.WechatUser(ctx.Request.Context(), openID)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	if !c.userService.ConfirmWechatLoginScene(req.Scene, user) {
		response.Error(ctx, errcode.WechatSceneExpired)
		return
	}

	response.Success(ctx, nil)
}

// RefreshToken 刷新token
//
//	@Summary		刷新token
//	@Description	刷新访问令牌
//	@Param			target query string false "后台登录传 admin"
//	@Tags			认证
//	@Accept			json
//	@Produce		json
//	@Success		200		{object}	response.Response{data=dto.LoginResponse}
//	@Failure		400		{object}	response.Response
//	@Failure		401		{object}	response.Response
//	@Failure		403		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/auth/refresh [post]
func (c *UserController) RefreshToken(ctx *gin.Context) {
	admin := ctx.Query("target") == "admin"
	refreshToken := auth.GetRefreshTokenFromCookie(ctx, admin)
	if refreshToken == "" {
		response.Error(ctx, errcode.RefreshTokenRequired)
		return
	}

	refreshResp, newRefreshToken, err := c.userService.RefreshToken(refreshToken, admin)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	// 设置新的 refresh token 到 Cookie（Refresh Token 轮换）
	auth.SetRefreshTokenCookie(ctx, newRefreshToken, admin)

	response.Success(ctx, refreshResp)
}

// ForgotPassword 重置密码请求
//
//	@Summary		重置密码请求
//	@Description	通过邮箱找回密码，发送重置验证码
//	@Tags			认证
//	@Accept			json
//	@Produce		json
//	@Param			request	body		dto.ForgotPasswordRequest	true	"邮箱地址"
//	@Success		200		{object}	response.Response
//	@Failure		400		{object}	response.Response
//	@Failure		403		{object}	response.Response
//	@Failure		404		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/auth/forgot-password [post]
func (c *UserController) ForgotPassword(ctx *gin.Context) {
	var req dto.ForgotPasswordRequest

	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	if err := c.verificationService.SendPasswordReset(ctx, &req); err != nil {
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, nil)
}

// ResetPassword 重置密码
//
//	@Summary		重置密码
//	@Description	凭验证码设置新密码，成功后需重新登录
//	@Tags			认证
//	@Accept			json
//	@Produce		json
//	@Param			request	body		dto.ResetPasswordRequest	true	"重置密码信息"
//	@Success		200		{object}	response.Response
//	@Failure		400		{object}	response.Response
//	@Failure		401		{object}	response.Response
//	@Failure		429		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/auth/reset-password [post]
func (c *UserController) ResetPassword(ctx *gin.Context) {
	var req dto.ResetPasswordRequest

	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	if err := c.verificationService.ResetPassword(ctx.Request.Context(), &req); err != nil {
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, nil)
}

// Logout 用户登出
//
//	@Summary		用户登出
//	@Description	将当前 token 加入黑名单并清除 Refresh Token Cookie
//	@Tags			认证
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		500	{object}	response.Response
//	@Router			/auth/logout [post]
func (c *UserController) Logout(ctx *gin.Context) {
	token := ctx.GetHeader("Authorization")
	if token == "" {
		response.Error(ctx, errcode.TokenMissing)
		return
	}

	if len(token) > 7 && token[:7] == "Bearer " {
		token = token[7:]
	}

	// 从 Cookie 获取 refresh token
	admin := ctx.MustGet("login_source").(utils.LoginSource).Admin
	refreshToken := auth.GetRefreshTokenFromCookie(ctx, admin)

	if err := c.userService.Logout(ctx.Request.Context(), token, refreshToken); err != nil {
		response.Error(ctx, err)
		return
	}

	// 清除 Refresh Token Cookie
	auth.ClearRefreshTokenCookie(ctx, admin)

	response.Success(ctx, nil)
}

// ============ 用户信息接口 ============

// GetProfile 获取用户信息
//
//	@Summary		个人资料
//	@Description	获取当前登录用户的信息
//	@Tags			用户
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.Response{data=dto.UserResponse}
//	@Failure		401	{object}	response.Response
//	@Failure		500	{object}	response.Response
//	@Router			/user/profile [get]
//	@Router			/admin/profile [get]
func (c *UserController) GetProfile(ctx *gin.Context) {
	userID, exists := ctx.Get("user_id")
	if !exists {
		response.Error(ctx, errcode.UserNotFound)
		return
	}

	userInfo, err := c.userService.Get(userID.(uint))
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, userInfo)
}

// UpdateForWeb 更新用户信息
//
//	@Summary		更新资料
//	@Description	修改用户资料信息
//	@Tags			用户
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.UpdateUserRequest	true	"用户信息"
//	@Success		200		{object}	response.Response{data=dto.UserResponse}
//	@Failure		400		{object}	response.Response
//	@Failure		401		{object}	response.Response
//	@Failure		409		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/user/profile [patch]
func (c *UserController) UpdateForWeb(ctx *gin.Context) {
	userID, exists := ctx.Get("user_id")
	if !exists {
		response.Error(ctx, errcode.UserNotFound)
		return
	}

	var req dto.UpdateUserRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	if err := c.userService.UpdateForWeb(userID.(uint), &req); err != nil {
		response.Error(ctx, err)
		return
	}

	userInfo, err := c.userService.Get(userID.(uint))
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, userInfo)
}

// ChangePassword 修改当前用户密码
//
//	@Summary		修改密码
//	@Description	修改密码，需提供旧密码验证
//	@Tags			用户
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.ChangePasswordRequest	true	"密码信息"
//	@Success		200		{object}	response.Response
//	@Failure		400		{object}	response.Response
//	@Failure		401		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/user/password [put]
func (c *UserController) ChangePassword(ctx *gin.Context) {
	userID, exists := ctx.Get("user_id")
	if !exists {
		response.Error(ctx, errcode.UserNotFound)
		return
	}

	var req dto.ChangePasswordRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	if err := c.userService.ChangePassword(userID.(uint), req.OldPassword, req.NewPassword); err != nil {
		response.Error(ctx, err)
		return
	}

	auth.ClearRefreshTokenCookie(ctx, ctx.MustGet("login_source").(utils.LoginSource).Admin)

	response.Success(ctx, nil)
}

// SetPassword OAuth用户设置密码
//
//	@Summary		设置密码
//	@Description	OAuth 注册用户首次设置密码，无需旧密码验证
//	@Tags			用户
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.SetPasswordRequest	true	"密码信息"
//	@Success		200		{object}	response.Response
//	@Failure		400		{object}	response.Response
//	@Failure		401		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/user/password [post]
func (c *UserController) SetPassword(ctx *gin.Context) {
	userID, exists := ctx.Get("user_id")
	if !exists {
		response.Error(ctx, errcode.UserNotFound)
		return
	}

	var req dto.SetPasswordRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	if err := c.userService.SetPassword(userID.(uint), req.Password, req.ConfirmPassword); err != nil {
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, nil)
}

// DeactivateAccount 用户注销账号
//
//	@Summary		注销账号
//	@Description	主动注销自己的账号，需提供密码验证，注销后账号将被软删除
//	@Tags			用户
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.DeactivateAccountRequest	true	"注销账号信息"
//	@Success		200		{object}	response.Response
//	@Failure		400		{object}	response.Response
//	@Failure		401		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/user/deactivate [delete]
func (c *UserController) DeactivateAccount(ctx *gin.Context) {
	userID, exists := ctx.Get("user_id")
	if !exists {
		response.Error(ctx, errcode.UserNotFound)
		return
	}

	var req dto.DeactivateAccountRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	if err := c.userService.DeactivateAccount(userID.(uint), req.Password); err != nil {
		response.Error(ctx, err)
		return
	}

	auth.ClearRefreshTokenCookie(ctx, ctx.MustGet("login_source").(utils.LoginSource).Admin)

	response.Success(ctx, nil)
}

// UnbindOAuth 解绑第三方账号
//
//	@Summary		解绑第三方账号
//	@Description	解绑已绑定的第三方账号
//	@Tags			用户
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			provider	path		string	true	"提供商 (feishu/github/gitee/google/qq/microsoft/oidc)"
//	@Success		200			{object}	response.Response
//	@Failure		400			{object}	response.Response
//	@Failure		401			{object}	response.Response
//	@Failure		500			{object}	response.Response
//	@Router			/user/oauth/{provider} [delete]
func (c *UserController) UnbindOAuth(ctx *gin.Context) {
	// 验证用户登录状态
	userID, exists := ctx.Get("user_id")
	if !exists {
		response.Error(ctx, errcode.NotLoggedIn)
		return
	}

	// 验证提供商类型
	provider := ctx.Param("provider")
	if !service.IsOAuthProvider(provider) {
		response.Error(ctx, errcode.LoginTypeUnsupported)
		return
	}

	// 执行解绑
	if err := c.userService.UnbindOAuth(userID.(uint), provider); err != nil {
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, nil)
}

// ============ 后台管理接口 ============

// List 获取用户列表
//
//	@Summary		用户列表
//	@Description	获取所有用户，支持多种筛选条件
//	@Tags			用户管理
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page		query		int		false	"页码"	default(1)
//	@Param			page_size	query		int		false	"每页数量"	default(10)
//	@Param			keyword		query		string	false	"搜索关键词（邮箱、昵称）"
//	@Param			role		query		string	false	"角色筛选（super_admin/admin/user/guest）"
//	@Param			is_enabled	query		bool	false	"状态筛选（true:启用 false:禁用）"
//	@Param			is_deleted	query		bool	false	"是否已删除（true:已删除 false:未删除）"
//	@Param			login_method	query		string	false	"登录方式筛选（password/feishu/github/gitee/google/qq/microsoft/oidc）"
//	@Param			last_login_start	query		string	false	"最后登录开始时间（格式：2006-01-02）"
//	@Param			last_login_end	query		string	false	"最后登录结束时间（格式：2006-01-02）"
//	@Param			start_time	query		string	false	"注册开始时间（格式：2006-01-02）"
//	@Param			end_time	query		string	false	"注册结束时间（格式：2006-01-02）"
//	@Success		200			{object}	response.Response{data=response.PageResult}
//	@Failure		400			{object}	response.Response
//	@Failure		401			{object}	response.Response
//	@Failure		403			{object}	response.Response
//	@Failure		500			{object}	response.Response
//	@Router			/admin/users [get]
func (c *UserController) List(ctx *gin.Context) {
	var req dto.ListUsersRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	users, total, err := c.userService.List(&req)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.PageSuccess(ctx, users, total, req.Page, req.PageSize)
}

// Create 创建用户
//
//	@Summary		创建用户
//	@Description	创建新用户
//	@Tags			用户管理
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.AdminCreateUserRequest	true	"用户信息"
//	@Success		201		{object}	response.Response{data=dto.UserResponse}
//	@Failure		400		{object}	response.Response
//	@Failure		401		{object}	response.Response
//	@Failure		403		{object}	response.Response
//	@Failure		409		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/admin/users [post]
func (c *UserController) Create(ctx *gin.Context) {
	var req dto.AdminCreateUserRequest

	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	operator, ok := ctx.Get("user")
	if !ok {
		response.Error(ctx, errcode.CurrentUserNotFound)
		return
	}

	authUser, ok := operator.(*model.User)
	if !ok || authUser == nil {
		response.Error(ctx, errcode.CurrentUserInvalid)
		return
	}

	host := upload.ExtractHostFromContext(ctx)
	user, err := c.userService.Create(authUser, &req, host)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.Created(ctx, user)
}

// Update 更新用户
//
//	@Summary		更新用户
//	@Description	修改用户信息
//	@Tags			用户管理
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		int							true	"用户 ID"
//	@Param			request	body		dto.AdminUpdateUserRequest	true	"用户信息（包含可选的密码字段）"
//	@Success		200		{object}	response.Response
//	@Failure		400		{object}	response.Response
//	@Failure		401		{object}	response.Response
//	@Failure		403		{object}	response.Response
//	@Failure		409		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/admin/users/{id} [put]
func (c *UserController) Update(ctx *gin.Context) {
	userID, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil {
		response.Error(ctx, errcode.InvalidUserID)
		return
	}

	var req dto.AdminUpdateUserRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	operator, ok := ctx.Get("user")
	if !ok {
		response.Error(ctx, errcode.CurrentUserNotFound)
		return
	}

	authUser, ok := operator.(*model.User)
	if !ok || authUser == nil {
		response.Error(ctx, errcode.CurrentUserInvalid)
		return
	}

	if err := c.userService.Update(authUser, uint(userID), &req); err != nil {
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, nil)
}

// Delete 删除用户
//
//	@Summary		删除用户
//	@Description	软删除用户
//	@Tags			用户管理
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		int	true	"用户 ID"
//	@Success		200	{object}	response.Response
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Failure		500	{object}	response.Response
//	@Router			/admin/users/{id} [delete]
func (c *UserController) Delete(ctx *gin.Context) {
	c.manageUser(ctx, c.userService.Delete)
}

func (c *UserController) Restore(ctx *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"omitempty,email,max=100"`
	}
	if ctx.Request.ContentLength != 0 {
		if err := ctx.ShouldBindJSON(&req); err != nil {
			response.Error(ctx, errcode.InvalidEmail)
			return
		}
	}
	c.manageUser(ctx, func(operator *model.User, id uint) error {
		return c.userService.Restore(operator, id, req.Email)
	})
}

func (c *UserController) ReleaseEmail(ctx *gin.Context) {
	c.manageUser(ctx, c.userService.ReleaseEmail)
}

func (c *UserController) Purge(ctx *gin.Context) {
	c.manageUser(ctx, c.userService.Purge)
}

func (c *UserController) manageUser(ctx *gin.Context, action func(*model.User, uint) error) {
	userID, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil || userID == 0 {
		response.Error(ctx, errcode.InvalidUserID)
		return
	}
	operator, _ := ctx.Get("user")
	authUser, ok := operator.(*model.User)
	if !ok || authUser == nil {
		response.Error(ctx, errcode.CurrentUserInvalid)
		return
	}
	if err := action(authUser, uint(userID)); err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, nil)
}
