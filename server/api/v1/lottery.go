package v1

import (
	"flec_blog/internal/dto"
	"flec_blog/internal/service"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"

	"github.com/gin-gonic/gin"
)

type LotteryController struct {
	Lotteries *service.LotteryService
}

// Detail 获取公开抽奖，登录后包含本人的报名和中奖状态。
// @Summary 获取抽奖详情
// @Tags 抽奖
// @Param id path int true "抽奖 ID"
// @Success 200 {object} response.Response{data=dto.LotteryDetail}
// @Router /lotteries/{id} [get]
func (c *LotteryController) Detail(ctx *gin.Context) {
	ctx.Header("Cache-Control", "private, no-store")
	id, ok := pageID(ctx)
	if !ok {
		return
	}
	item, err := c.Lotteries.Detail(ctx.Request.Context(), id, ctx.GetUint("user_id"))
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, item)
}

// Join 同一账号重复报名只记一次。
// @Summary 参与抽奖
// @Tags 抽奖
// @Security BearerAuth
// @Param id path int true "抽奖 ID"
// @Success 200 {object} response.Response
// @Router /lotteries/{id}/join [post]
func (c *LotteryController) Join(ctx *gin.Context) {
	id, ok := pageID(ctx)
	if !ok {
		return
	}
	if err := c.Lotteries.Join(ctx.Request.Context(), id, ctx.GetUint("user_id")); err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, nil)
}

// List 查询抽奖活动。
// @Summary 抽奖管理列表
// @Tags 抽奖管理
// @Security BearerAuth
// @Param query query dto.LotteryQuery false "查询条件"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]dto.LotterySummary}}
// @Router /admin/lotteries [get]
func (c *LotteryController) List(ctx *gin.Context) {
	var q dto.LotteryQuery
	if ctx.ShouldBindQuery(&q) != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	items, total, err := c.Lotteries.List(ctx.Request.Context(), q)
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.PageSuccess(ctx, items, total, q.Page, q.Size)
}

// Save 创建或编辑抽奖。
// @Summary 保存抽奖活动
// @Tags 抽奖管理
// @Security BearerAuth
// @Param id path int true "抽奖 ID"
// @Param request body dto.LotteryInput true "抽奖信息"
// @Success 200 {object} response.Response
// @Router /admin/lotteries [post]
// @Router /admin/lotteries/{id} [put]
func (c *LotteryController) Save(ctx *gin.Context) {
	var id uint
	if ctx.Param("id") != "" {
		var ok bool
		if id, ok = pageID(ctx); !ok {
			return
		}
	}
	var input dto.LotteryInput
	if ctx.ShouldBindJSON(&input) != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	id, err := c.Lotteries.Save(ctx.Request.Context(), id, input)
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, gin.H{"id": id})
}

// Entries 查询参与者和中奖状态。
// @Summary 获取报名和中奖名单
// @Tags 抽奖管理
// @Security BearerAuth
// @Param id path int true "抽奖 ID"
// @Param page query int false "页码"
// @Param page_size query int false "每页数量"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]dto.LotteryEntry}}
// @Router /admin/lotteries/{id}/entries [get]
func (c *LotteryController) Entries(ctx *gin.Context) {
	id, ok := pageID(ctx)
	if !ok {
		return
	}
	var q dto.LotteryQuery
	if ctx.ShouldBindQuery(&q) != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	list, total, err := c.Lotteries.Entries(ctx.Request.Context(), id, q)
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.PageSuccess(ctx, list, total, q.Page, q.Size)
}

// Draw 随机开奖。
// @Summary 手动开奖
// @Tags 抽奖管理
// @Security BearerAuth
// @Param id path int true "抽奖 ID"
// @Success 200 {object} response.Response
// @Router /admin/lotteries/{id}/draw [post]
func (c *LotteryController) Draw(ctx *gin.Context) {
	id, ok := pageID(ctx)
	if !ok {
		return
	}
	if err := c.Lotteries.Draw(ctx.Request.Context(), id, false); err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, nil)
}

// Delete 删除活动及关联报名记录。
// @Summary 删除抽奖
// @Tags 抽奖管理
// @Security BearerAuth
// @Param id path int true "抽奖 ID"
// @Success 200 {object} response.Response
// @Router /admin/lotteries/{id} [delete]
func (c *LotteryController) Delete(ctx *gin.Context) {
	id, ok := pageID(ctx)
	if !ok {
		return
	}
	if err := c.Lotteries.Delete(ctx.Request.Context(), id); err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, nil)
}
