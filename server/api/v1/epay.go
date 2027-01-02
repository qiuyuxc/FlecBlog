package v1

import (
	"net/http"

	"flec_blog/internal/dto"
	"flec_blog/internal/service"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"

	"github.com/gin-gonic/gin"
)

type EPayController struct {
	Payments *service.EPayService
}

// Checkout 创建文章赞赏订单。
// @Summary 获取易支付收银台地址
// @Tags 赞赏
// @Accept json
// @Produce json
// @Param request body dto.EPayCheckoutRequest true "文章 ID 和人民币金额"
// @Success 200 {object} response.Response{data=dto.EPayCheckout}
// @Failure 400,404,429 {object} response.Response
// @Router /donations/epay [post]
func (c *EPayController) Checkout(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 1024)
	var req dto.EPayCheckoutRequest
	if ctx.ShouldBindJSON(&req) != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	req.UserID = ctx.GetUint("user_id")
	result, err := c.Payments.Checkout(ctx.Request.Context(), req)
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, result)
}

// Notify 接收易支付 V1 异步通知。
// @Summary 易支付异步通知
// @Tags 赞赏
// @Produce plain
// @Success 200 {string} string "success"
// @Failure 400 {string} string "fail"
// @Router /donations/epay/notify [get]
// @Router /donations/epay/notify [post]
func (c *EPayController) Notify(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	r := ctx.Request
	r.Body = http.MaxBytesReader(ctx.Writer, r.Body, 8192)
	if len(r.URL.RawQuery) > 8192 || r.ParseForm() != nil || c.Payments.Notify(r.Context(), r.Form) != nil {
		ctx.String(http.StatusBadRequest, "fail")
		return
	}
	ctx.String(http.StatusOK, "success")
}

// Status 查询赞赏结果。
// @Summary 查询易支付订单状态
// @Tags 赞赏
// @Param order path string true "商户订单号"
// @Produce json
// @Success 200 {object} response.Response{data=dto.EPayStatus}
// @Failure 404,429 {object} response.Response
// @Router /donations/epay/orders/{order} [get]
func (c *EPayController) Status(ctx *gin.Context) {
	ctx.Header("Cache-Control", "private, no-store")
	status, err := c.Payments.Status(ctx.Request.Context(), ctx.Param("order"))
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, status)
}

// Orders 查询文章赞赏订单及当前筛选范围内的实收合计。
// @Summary 赞赏订单管理
// @Tags 赞赏
// @Security BearerAuth
// @Param query query dto.DonationQuery false "查询条件"
// @Success 200 {object} response.Response{data=dto.DonationOrders}
// @Router /admin/donations/orders [get]
func (c *EPayController) Orders(ctx *gin.Context) {
	ctx.Header("Cache-Control", "private, no-store")
	var query dto.DonationQuery
	if ctx.ShouldBindQuery(&query) != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	orders, err := c.Payments.Orders(ctx.Request.Context(), query)
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, orders)
}
