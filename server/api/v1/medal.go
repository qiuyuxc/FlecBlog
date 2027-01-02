package v1

import (
	"errors"
	"net/http"
	"strings"

	"flec_blog/internal/model"
	"flec_blog/internal/repository"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type MedalController struct {
	Medals *repository.MedalRepository
}

type MedalInput struct {
	Name      string `json:"name" binding:"required,max=24"`
	Icon      string `json:"icon" binding:"required,max=12"`
	Minutes   *int   `json:"minutes" binding:"required,min=0,max=52560000"`
	IsEnabled bool   `json:"is_enabled"`
}

// List 注册时长勋章。
// @Summary 查看勋章规则
// @Tags 勋章管理
// @Security BearerAuth
// @Success 200 {object} response.Response{data=[]model.Medal}
// @Router /admin/medals [get]
func (c *MedalController) List(ctx *gin.Context) {
	items, err := c.Medals.List(ctx.Request.Context())
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, items)
}

// Save 创建或更新勋章。
// @Summary 保存勋章规则
// @Tags 勋章管理
// @Security BearerAuth
// @Param id path int true "勋章 ID"
// @Param request body MedalInput true "注册时长（分钟），0 表示注册即得"
// @Success 200 {object} response.Response{data=model.Medal}
// @Router /admin/medals [post]
// @Router /admin/medals/{id} [put]
func (c *MedalController) Save(ctx *gin.Context) {
	var input MedalInput
	if ctx.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.Icon) == "" {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	item := model.Medal{Name: strings.TrimSpace(input.Name), Icon: strings.TrimSpace(input.Icon), Minutes: *input.Minutes, IsEnabled: input.IsEnabled}
	if ctx.Param("id") != "" {
		var ok bool
		if item.ID, ok = pageID(ctx); !ok {
			return
		}
	}
	err := c.Medals.Save(ctx.Request.Context(), &item)
	var sqlErr interface{ SQLState() string }
	switch {
	case err == nil:
		response.Success(ctx, item)
	case errors.Is(err, gorm.ErrRecordNotFound):
		response.Error(ctx, errcode.NotFound)
	case errors.Is(err, gorm.ErrDuplicatedKey) || (errors.As(err, &sqlErr) && sqlErr.SQLState() == "23505"):
		response.Error(ctx, errcode.InvalidParams.WithKey("medal.duplicate").WithMsg("该时长已有勋章").WithHTTPStatus(http.StatusConflict))
	default:
		response.Error(ctx, err)
	}
}

// Delete 删除勋章规则。
// @Summary 删除勋章规则
// @Tags 勋章管理
// @Security BearerAuth
// @Param id path int true "勋章 ID"
// @Success 200 {object} response.Response
// @Router /admin/medals/{id} [delete]
func (c *MedalController) Delete(ctx *gin.Context) {
	id, ok := pageID(ctx)
	if !ok {
		return
	}
	if err := c.Medals.Delete(ctx.Request.Context(), id); err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, nil)
}
