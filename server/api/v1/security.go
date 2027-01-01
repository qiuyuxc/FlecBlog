package v1

import (
	"flec_blog/internal/dto"
	"flec_blog/internal/model"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"
	"flec_blog/pkg/utils"

	"github.com/gin-gonic/gin"
)

// CompleteLogin 完成 OAuth 回跳或两步验证
//
// @Summary 使用一次性凭据完成登录
// @Tags 认证
// @Accept json
// @Produce json
// @Param target query string false "后台登录传 admin"
// @Param request body dto.CompleteLoginRequest true "登录凭据及动态码或恢复码"
// @Success 200 {object} response.Response{data=dto.LoginResponse}
// @Router /auth/complete [post]
func (c *UserController) CompleteLogin(ctx *gin.Context) {
	var req dto.CompleteLoginRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	result, refresh, err := c.userService.CompleteLogin(&req, ctx.Query("target") == "admin")
	if err != nil {
		response.Error(ctx, err)
		return
	}
	c.sendLogin(ctx, result, refresh, req.WechatCode)
}

// SetupTwoFactor 配对验证器
//
// @Summary 生成验证器密钥与二维码
// @Tags 用户
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body object true "发送空对象生成配对密钥，兼容在此步提交 password"
// @Success 200 {object} response.Response{data=dto.TwoFactorSetup}
// @Router /user/2fa/setup [post]
func (c *UserController) SetupTwoFactor(ctx *gin.Context) {
	var req struct {
		Password string `json:"password"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	user := ctx.MustGet("user").(*model.User)
	setup, err := c.userService.SetupTwoFactor(user, req.Password)
	if err != nil {
		response.Error(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	response.Success(ctx, setup)
}

// EnableTwoFactor 启用两步验证
//
// @Summary 验证动态码并启用两步验证，返回新会话及一次性恢复码
// @Tags 用户
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body dto.TwoFactorCode true "配对凭据、新密钥生成的动态码和所需的当前登录密码"
// @Success 200 {object} response.Response{data=dto.LoginResponse}
// @Router /user/2fa/enable [post]
func (c *UserController) EnableTwoFactor(ctx *gin.Context) {
	c.changeTwoFactor(ctx, true)
}

// DisableTwoFactor 关闭两步验证
//
// @Summary 验证动态码或恢复码后关闭两步验证并返回新会话
// @Tags 用户
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body dto.TwoFactorCode true "动态码或恢复码"
// @Success 200 {object} response.Response{data=dto.LoginResponse}
// @Router /user/2fa/disable [post]
func (c *UserController) DisableTwoFactor(ctx *gin.Context) {
	c.changeTwoFactor(ctx, false)
}

func (c *UserController) changeTwoFactor(ctx *gin.Context, enable bool) {
	var req dto.TwoFactorCode
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	user := ctx.MustGet("user").(*model.User)
	source := ctx.MustGet("login_source").(utils.LoginSource)
	result, refresh, err := c.userService.ChangeTwoFactor(user, source, &req, enable)
	if err != nil {
		response.Error(ctx, err)
		return
	}
	c.sendLogin(ctx, result, refresh, "")
}
