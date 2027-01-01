package v1

import (
	"errors"
	"net/http"

	"flec_blog/internal/service"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/netease"
	"flec_blog/pkg/response"

	"github.com/gin-gonic/gin"
)

type MusicController struct {
	Music *service.MusicService
}

func musicResponse(ctx *gin.Context, data any, err error) {
	ctx.Header("Cache-Control", "private, no-store")
	switch {
	case err == nil:
		response.Success(ctx, data)
	case errors.Is(err, netease.ErrNoAudio):
		response.Error(ctx, errcode.NotFound.WithMsg(err.Error()).WithKey("music.unplayable"))
	case errors.Is(err, netease.ErrLimited):
		response.Error(ctx, errcode.RateLimited)
	case errors.Is(err, netease.ErrExpired), errors.Is(err, netease.ErrUnavailable):
		response.Error(ctx, errcode.ServerError.WithHTTPStatus(http.StatusBadGateway).
			WithMsg(err.Error()).WithKey("music.unavailable"))
	default:
		response.Error(ctx, err)
	}
}

// Status 返回站长的授权状态。
// @Summary 查询网易云音乐授权
// @Tags 音乐播放器
// @Security BearerAuth
// @Success 200 {object} response.Response{data=service.MusicStatus}
// @Router /admin/music/netease [get]
func (c *MusicController) Status(ctx *gin.Context) {
	status, err := c.Music.Status(ctx.Request.Context())
	musicResponse(ctx, status, err)
}

// BeginQR 发起一次网易云扫码授权。
// @Summary 获取网易云登录二维码
// @Tags 音乐播放器
// @Security BearerAuth
// @Success 200 {object} response.Response{data=service.MusicQR}
// @Router /admin/music/netease/qr [post]
func (c *MusicController) BeginQR(ctx *gin.Context) {
	qr, err := c.Music.BeginQR(ctx.Request.Context(), ctx.GetUint("user_id"))
	musicResponse(ctx, qr, err)
}

type musicQRRequest struct {
	ID string `json:"id" binding:"required,max=64"`
}

// CheckQR 仅发起扫码的站长可以确认授权。
// @Summary 查询扫码状态
// @Tags 音乐播放器
// @Security BearerAuth
// @Param request body musicQRRequest true "扫码请求"
// @Success 200 {object} response.Response{data=map[string]string}
// @Router /admin/music/netease/qr/check [post]
func (c *MusicController) CheckQR(ctx *gin.Context) {
	var request musicQRRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	state, err := c.Music.CheckQR(ctx.Request.Context(), ctx.GetUint("user_id"), request.ID)
	musicResponse(ctx, gin.H{"state": state}, err)
}

// Revoke 撤销授权或取消未完成的扫码。
// @Summary 撤销网易云授权
// @Tags 音乐播放器
// @Security BearerAuth
// @Param pending query string false "仅取消指定扫码请求"
// @Success 200 {object} response.Response{data=map[string]bool}
// @Router /admin/music/netease [delete]
func (c *MusicController) Revoke(ctx *gin.Context) {
	pending, cancel := ctx.GetQuery("pending")
	if cancel && (pending == "" || len(pending) > 64) {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	loggedOut, err := c.Music.Revoke(ctx.Request.Context(), ctx.GetUint("user_id"), pending)
	musicResponse(ctx, gin.H{"logged_out": loggedOut}, err)
}

// Playlist 只返回站内播放器选定的曲目。
// @Summary 读取站内播放器歌单
// @Tags 音乐播放器
// @Success 200 {object} response.Response{data=[]service.MusicTrack}
// @Router /music/playlist [get]
func (c *MusicController) Playlist(ctx *gin.Context) {
	tracks, err := c.Music.Playlist(ctx.Request.Context())
	musicResponse(ctx, tracks, err)
}

// Audio 根据当前授权决定播放或试听。
// @Summary 播放当前歌单曲目
// @Tags 音乐播放器
// @Param key path string true "站内曲目标识"
// @Success 200 {file} binary
// @Success 206 {file} binary
// @Router /music/audio/{key} [get]
func (c *MusicController) Audio(ctx *gin.Context) {
	if err := c.Music.ServeAudio(ctx.Writer, ctx.Request, ctx.Param("key")); err != nil {
		musicResponse(ctx, nil, err)
	}
}

// Lyrics 读取当前歌单曲目的歌词。
// @Summary 读取 LRC 歌词
// @Tags 音乐播放器
// @Param key path string true "站内曲目标识"
// @Success 200 {string} string
// @Router /music/lyrics/{key} [get]
func (c *MusicController) Lyrics(ctx *gin.Context) {
	lyrics, err := c.Music.Lyrics(ctx.Request.Context(), ctx.Param("key"))
	if err != nil {
		musicResponse(ctx, nil, err)
		return
	}
	ctx.Header("Cache-Control", "public, max-age=300")
	ctx.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(lyrics))
}
