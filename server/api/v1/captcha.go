package v1

import (
	_ "embed"
	"html/template"
	"net/http"

	"flec_blog/internal/model"
	"flec_blog/internal/service"
	"flec_blog/pkg/auth"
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
	c.require(ctx, false)
}

func (c *CaptchaController) RequireComment(ctx *gin.Context) {
	c.require(ctx, true)
}

// Registration 在发码前做人机验证。关闭邮件验证码时，改在提交注册时验证。
func (c *CaptchaController) Registration(sendCode bool) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		basic, err := c.Settings.GetByGroup(model.SettingGroupBasic, true)
		if err != nil {
			response.Error(ctx, err)
			ctx.Abort()
			return
		}
		verifyEmail := basic[service.KeyEmailVerification] != "false"
		if basic[service.KeyEmailRegistration] == "false" || (sendCode && !verifyEmail) {
			response.Error(ctx, errcode.EmailRegistrationClosed)
			ctx.Abort()
			return
		}
		ctx.Set(service.KeyEmailVerification, verifyEmail)
		if sendCode || !verifyEmail {
			c.Require(ctx)
		}
	}
}

func (c *CaptchaController) require(ctx *gin.Context, comment bool) {
	cfg, err := c.Settings.GetByGroup(model.SettingGroupCaptcha, true)
	if err != nil {
		response.Error(ctx, err)
		ctx.Abort()
		return
	}
	provider := cfg["provider"]
	if provider == "off" {
		return
	}
	ticket := ctx.GetHeader("X-Captcha-Ticket")
	if comment {
		pass, _ := ctx.Cookie(auth.CommentPassCookie)
		allowed, newPass := c.Captcha.AllowComment(ctx.Request.Context(), ctx.GetUint("user_id"), provider, ctx.ClientIP(), ticket, pass)
		if newPass != "" {
			auth.SetCommentPassCookie(ctx, newPass, service.CommentPassTTL)
		}
		if allowed {
			return
		}
	} else if c.Captcha.Consume(ctx.Request.Context(), ticket, provider, ctx.ClientIP()) {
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
		public["assets"] = service.CapAssets(cfg["cap.endpoint"])
		public["widgetUrl"] = cfg["cap.widget_url"]
	case "aliyun":
		public["region"] = cfg["aliyun.region"]
		public["prefix"] = cfg["aliyun.prefix"]
		public["scene"] = cfg["aliyun.scene_id"]
	}
	_ = captchaWidget.Execute(ctx.Writer, public)
}

func (c *CaptchaController) CapWidget(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("X-Content-Type-Options", "nosniff")
	cfg, err := c.Settings.GetByGroup(model.SettingGroupCaptcha)
	if err != nil || cfg["provider"] != "cap" || !service.ValidCaptchaConfig(cfg) {
		ctx.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	data, status := c.Captcha.FetchCapResource(ctx.Request, cfg["cap.endpoint"], ctx.Param("resource"), ctx.ClientIP())
	if data == nil {
		ctx.AbortWithStatus(status)
		return
	}
	if ctx.Request.Method == http.MethodGet {
		ctx.Data(status, "application/wasm", data)
		return
	}
	ctx.Data(status, "application/json", data)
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
