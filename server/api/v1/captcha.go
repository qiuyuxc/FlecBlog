package v1

import (
	_ "embed"
	"html/template"
	"net/http"
	"strings"

	"flec_blog/internal/model"
	"flec_blog/internal/service"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"
	"github.com/gin-gonic/gin"
)

//go:embed captcha.html
var captchaHTML string

var captchaWidget = template.Must(template.New("widget").Parse(captchaHTML))

type CaptchaController struct {
	Settings *service.SettingService
	Captcha  *service.CaptchaService
}

func (c *CaptchaController) Require(ctx *gin.Context) {
	if _, authenticated := ctx.Get("user_id"); authenticated {
		return
	}
	cfg, err := c.Settings.GetByGroup(model.SettingGroupCaptcha, true)
	if err != nil {
		response.Error(ctx, err)
		ctx.Abort()
		return
	}
	provider := cfg["provider"]
	if provider == "off" || c.Captcha.Consume(ctx.Request.Context(), ctx.GetHeader("X-Captcha-Ticket"), provider, ctx.ClientIP()) {
		return
	}
	ctx.AbortWithStatusJSON(http.StatusPreconditionRequired, response.Response{Code: 10428, MessageKey: "captcha.required", Message: "请先完成人机验证"})
}

func (c *CaptchaController) Widget(ctx *gin.Context) {
	cfg, err := c.Settings.GetByGroup(model.SettingGroupCaptcha)
	if err != nil || !service.ValidCaptchaConfig(cfg) {
		ctx.AbortWithStatus(503)
		return
	}
	ctx.Header("Content-Type", "text/html; charset=utf-8")
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Referrer-Policy", "origin")
	// 仅传递当前控件需要的公开参数。模板在 JS 上下文中对值转义。
	public := map[string]string{"provider": cfg["provider"]}
	switch cfg["provider"] {
	case "geetest":
		public["captchaId"] = cfg["geetest.captcha_id"]
	case "cap":
		public["endpoint"] = strings.TrimRight(cfg["cap.endpoint"], "/") + "/"
	case "aliyun":
		public["region"] = cfg["aliyun.region"]
		public["prefix"] = cfg["aliyun.prefix"]
		public["scene"] = cfg["aliyun.scene_id"]
	}
	_ = captchaWidget.Execute(ctx.Writer, public)
}

func (c *CaptchaController) Verify(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 64<<10)
	var proof service.CaptchaProof
	if ctx.ShouldBindJSON(&proof) != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	cfg, err := c.Settings.GetByGroup(model.SettingGroupCaptcha)
	if err != nil {
		response.Error(ctx, err)
		return
	}
	if !c.Captcha.Verify(ctx.Request.Context(), cfg, proof) {
		ctx.AbortWithStatusJSON(http.StatusForbidden, response.Response{Code: 10403, MessageKey: "captcha.failed", Message: "人机验证失败"})
		return
	}
	ticket, err := c.Captcha.Issue(ctx.Request.Context(), cfg["provider"], ctx.ClientIP())
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, gin.H{"ticket": ticket})
}
