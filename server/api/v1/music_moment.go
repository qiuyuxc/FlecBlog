package v1

import (
	"net/http"
	"strconv"

	"flec_blog/internal/dto"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"

	"github.com/gin-gonic/gin"
)

// SearchMomentMusic 给动态编辑器提供可保存的单曲信息。
// @Summary 搜索动态音乐
// @Tags 动态管理
// @Security BearerAuth
// @Accept json
// @Param request body MusicSearchRequest true "平台和关键词"
// @Success 200 {object} response.Response{data=[]dto.MomentMusic}
// @Router /admin/moments/music/search [post]
func (c *MusicController) SearchMomentMusic(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 4096)
	var request MusicSearchRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	items, err := c.Music.SearchMomentMusic(ctx.Request.Context(), request.Provider, request.Keyword)
	musicResponse(ctx, items, err)
}

// ResolveMomentMusic 按编辑器输入的来源预览音乐。
// @Summary 解析动态音乐
// @Tags 动态管理
// @Security BearerAuth
// @Accept json
// @Param request body dto.MomentMusic true "平台、类型和 ID"
// @Success 200 {object} response.Response{data=dto.MomentMusic}
// @Router /admin/moments/music/resolve [post]
func (c *MusicController) ResolveMomentMusic(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 8192)
	var request dto.MomentMusic
	if err := ctx.ShouldBindJSON(&request); err != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	item, err := c.Music.ResolveMomentMusic(ctx.Request.Context(), request)
	musicResponse(ctx, item, err)
}

func momentMusicID(ctx *gin.Context) uint {
	ctx.Header("Cache-Control", "private, no-store")
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil || id == 0 {
		response.Error(ctx, errcode.NotFound)
		return 0
	}
	return uint(id)
}

// MomentTracks 仅返回已发布动态选定的曲目。
// @Summary 动态音乐列表
// @Tags 音乐播放器
// @Param id path int true "动态 ID"
// @Success 200 {object} response.Response{data=[]service.MusicTrack}
// @Router /music/moments/{id}/playlist [get]
func (c *MusicController) MomentTracks(ctx *gin.Context) {
	id := momentMusicID(ctx)
	if id == 0 {
		return
	}
	tracks, err := c.Music.MomentTracks(ctx.Request.Context(), id)
	musicResponse(ctx, tracks, err)
}

// MomentAudio 按曲目所属平台检查当前授权。
// @Summary 播放动态音乐
// @Tags 音乐播放器
// @Param id path int true "动态 ID"
// @Param key path string true "站内曲目标识"
// @Success 200 {file} binary
// @Success 206 {file} binary
// @Router /music/moments/{id}/audio/{key} [get]
func (c *MusicController) MomentAudio(ctx *gin.Context) {
	id := momentMusicID(ctx)
	if id == 0 {
		return
	}
	if err := c.Music.ServeMomentAudio(ctx.Writer, ctx.Request, id, ctx.Param("key")); err != nil {
		musicResponse(ctx, nil, err)
	}
}

// MomentLyrics 返回动态中选定曲目的歌词。
// @Summary 动态音乐歌词
// @Tags 音乐播放器
// @Param id path int true "动态 ID"
// @Param key path string true "站内曲目标识"
// @Success 200 {string} string
// @Router /music/moments/{id}/lyrics/{key} [get]
func (c *MusicController) MomentLyrics(ctx *gin.Context) {
	id := momentMusicID(ctx)
	if id == 0 {
		return
	}
	lyrics, err := c.Music.MomentLyrics(ctx.Request.Context(), id, ctx.Param("key"))
	if err != nil {
		musicResponse(ctx, nil, err)
		return
	}
	ctx.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(lyrics))
}
