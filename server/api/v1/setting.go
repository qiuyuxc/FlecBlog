package v1

import (
	"log/slog"
	"net/http"
	"strconv"

	"flec_blog/internal/model"
	"flec_blog/internal/service"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"
	"flec_blog/pkg/upload"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// SettingController 配置控制器
type SettingController struct {
	status         *service.StatusService
	settingService *service.SettingService
	db             *gorm.DB
	uploadManager  *upload.Manager // 上传管理器（用于热重载上传配置）
}

// NewSettingController 创建配置控制器
func NewSettingController(settingService *service.SettingService, db *gorm.DB, uploadManager *upload.Manager) *SettingController {
	return &SettingController{
		status:         service.NewStatusService(),
		settingService: settingService,
		db:             db,
		uploadManager:  uploadManager,
	}
}

func (c *SettingController) Status(ctx *gin.Context) {
	basic, err := c.settingService.GetByGroup(model.SettingGroupBasic)
	if err != nil {
		response.Error(ctx, err)
		return
	}
	page, err := c.status.Get(ctx.Request.Context(), basic["uptime_kuma_url"])
	if err != nil {
		ctx.JSON(502, response.Response{Code: 502, Message: "暂时无法读取监控数据"})
		return
	}
	ctx.Header("Cache-Control", "public, max-age=30")
	response.Success(ctx, page)
}

// ============ 后台管理接口 ============

// GetGroup 获取某个分组的所有配置
//
//	@Summary		获取配置分组
//	@Description	获取指定分组的配置键值对。仅超级管理员可查看完整的人机验证和自动推送配置
//	@Tags			配置管理
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			group	path		string	true	"配置分组"	Enums(basic, notification, upload, ai, oauth, admin, captcha, indexing, epay)
//	@Success		200		{object}	response.Response{data=map[string]string}
//	@Failure		400		{object}	response.Response
//	@Failure		401		{object}	response.Response
//	@Failure		403		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/admin/settings/{group} [get]
func (c *SettingController) GetGroup(ctx *gin.Context) {
	group := ctx.Param("group")
	if group == "" {
		response.Error(ctx, errcode.SettingGroupRequired)
		return
	}

	// 获取调用者角色
	var callerRole string
	if current, ok := ctx.Get("user"); ok {
		if user, ok := current.(*model.User); ok {
			callerRole = string(user.Role)
		}
	}

	// 使用服务层方法获取所有配置项
	settingsMap, err := c.settingService.GetGroupForCaller(group, callerRole)
	if err != nil {
		slog.ErrorContext(ctx.Request.Context(), "获取配置失败",
			slog.String("group", group), slog.String("caller", callerRole), slog.Any("err", err))
		response.Error(ctx, errcode.GetSettingFailed)
		return
	}

	response.Success(ctx, settingsMap)
}

// UpdateGroup 更新某个分组的配置
//
//	@Summary		更新配置分组
//	@Description	批量更新指定分组的配置项，限超级管理员。captcha 分组的 cap.widget_url 为备用控件脚本的完整 HTTPS 地址，留空仅使用自托管资源。indexing 分组的 site_url 为推送用的公网博客地址，留空使用 basic 分组的 blog_url。
//	@Tags			配置管理
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			group	path		string				true	"配置分组"	Enums(basic, notification, upload, ai, oauth, admin, captcha, indexing, epay)
//	@Param			request	body		map[string]string	true	"配置更新内容"
//	@Success		200		{object}	response.Response
//	@Failure		400		{object}	response.Response
//	@Failure		401		{object}	response.Response
//	@Failure		403		{object}	response.Response
//	@Failure		500		{object}	response.Response
//	@Router			/admin/settings/{group} [patch]
func (c *SettingController) UpdateGroup(ctx *gin.Context) {
	group := ctx.Param("group")
	if group == "" {
		response.Error(ctx, errcode.SettingGroupRequired)
		return
	}

	var settings map[string]string
	if err := ctx.ShouldBindJSON(&settings); err != nil {
		response.ValidateFailed(ctx, err.Error())
		return
	}

	if len(settings) == 0 {
		response.Error(ctx, errcode.SettingContentRequired)
		return
	}
	if group == model.SettingGroupBasic {
		for _, key := range []string{"show_visit_stats", service.KeyEmailRegistration, service.KeyOAuthRegistration, service.KeyEmailVerification} {
			if value, ok := settings[key]; ok && value != "true" && value != "false" {
				response.Error(ctx, errcode.InvalidParams)
				return
			}
		}
	}
	if group == model.SettingGroupBasic && settings["uptime_kuma_url"] != "" {
		if _, _, err := service.KumaEndpoint(settings["uptime_kuma_url"]); err != nil {
			response.ValidateFailed(ctx, err.Error())
			return
		}
	}
	if value, ok := settings["trash_retention_days"]; group == model.SettingGroupUpload && ok {
		days, err := strconv.Atoi(value)
		if err != nil || days < 1 || days > 3650 {
			response.Error(ctx, errcode.InvalidParams.WithKey("setting.upload.invalidRetention").WithMsg("回收站保留天数应为 1 到 3650 之间的整数"))
			return
		}
		settings["trash_retention_days"] = strconv.Itoa(days)
	}

	// 调用 service 更新配置
	if err := c.settingService.UpdateGroup(group, settings); err != nil {
		if _, ok := err.(*errcode.Error); ok {
			response.Error(ctx, err)
			return
		}
		if err == service.ErrCapWidgetURL {
			response.Error(ctx, errcode.InvalidParams.WithKey("captcha.invalidWidgetUrl").WithMsg(err.Error()))
			return
		}
		if err == service.ErrCaptchaConfig {
			response.Error(ctx, errcode.InvalidParams.WithKey("captcha.invalidConfig").WithMsg(err.Error()))
			return
		}
		slog.ErrorContext(ctx.Request.Context(), "更新配置失败", slog.String("group", group), slog.Any("err", err))
		response.Error(ctx, errcode.UpdateSettingFailed)
		return
	}

	// 上传配置更新后重新加载存储实例
	if group == model.SettingGroupUpload && c.uploadManager != nil {
		_ = c.uploadManager.ReloadStorage()
	}

	response.Success(ctx, nil)
}

// ResetMCPSecret 重置 MCP Secret
//
//	@Summary		重置 MCP Secret
//	@Description	重新生成并返回 MCP Secret，限超级管理员
//	@Tags			配置管理
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.Response{data=map[string]string}
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Failure		500	{object}	response.Response
//	@Router			/admin/settings/ai/mcp-secret/reset [put]
func (c *SettingController) ResetMCPSecret(ctx *gin.Context) {
	secret, err := c.settingService.ResetMCPSecret()
	if err != nil {
		slog.ErrorContext(ctx.Request.Context(), "重置 MCP Secret 失败", slog.Any("err", err))
		response.Error(ctx, errcode.ResetMCPSecretFailed)
		return
	}

	response.Success(ctx, gin.H{"secret": secret})
}

// ============ 前台公开接口 ============

// CheckIndexNowKey 仅验证博客前台收到的文件名，密钥不出现在公开配置或请求日志中。
func (c *SettingController) CheckIndexNowKey(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	valid, err := c.settingService.CheckIndexNowKey(ctx.GetHeader("X-IndexNow-Key"))
	if err != nil {
		response.Error(ctx, err)
		return
	}
	if !valid {
		ctx.Status(http.StatusNotFound)
		return
	}
	ctx.Status(http.StatusNoContent)
}

// GetPublicSettingGroup 获取公开的配置分组
//
//	@Summary		获取配置分组
//	@Description	获取指定分组的公开配置项，根据配置项可见性规则筛选
//	@Tags			配置
//	@Accept			json
//	@Produce		json
//	@Param			group	path		string	true	"配置分组"	Enums(basic, oauth, upload, admin, captcha, epay)
//	@Success		200	{object}	response.Response{data=map[string]string}
//	@Failure		400	{object}	response.Response
//	@Failure		500	{object}	response.Response
//	@Router			/settings/{group} [get]
func (c *SettingController) GetPublicSettingGroup(ctx *gin.Context) {
	group := ctx.Param("group")
	if group == "" {
		response.Error(ctx, errcode.SettingGroupRequired)
		return
	}

	// 使用通用方法获取该分组的公开配置
	settings, err := c.settingService.GetByGroup(group, true)
	if err != nil {
		slog.ErrorContext(ctx.Request.Context(), "获取公开配置失败", slog.String("group", group), slog.Any("err", err))
		response.Error(ctx, errcode.GetSettingFailed)
		return
	}
	if group == model.SettingGroupEPay {
		ctx.Header("Cache-Control", "no-store")
	}
	if group == model.SettingGroupOAuth {
		ctx.Header("Cache-Control", "no-store")
		// 旧版博客和小程序只读 feishu.enabled，公开值须反映博客实际可用性。
		if _, err := c.settingService.OAuthProvider("feishu", false); err != nil {
			settings["feishu.enabled"] = "false"
			delete(settings, service.KeyFeishuFrontendHint)
		}
	}

	response.Success(ctx, settings)
}
