package v1

import (
	"net/http"

	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"

	"github.com/gin-gonic/gin"
)

func (c *MusicController) RequireRadio(ctx *gin.Context) {
	ctx.Header("Cache-Control", "private, no-store")
	source, err := c.Music.RadioSource(ctx.Request.Context())
	if err != nil {
		response.Error(ctx, err)
		ctx.Abort()
		return
	}
	ctx.Set("radioSource", source)
	ctx.Next()
}

type MusicSearchRequest struct {
	Provider string `json:"provider" binding:"required,oneof=netease kugou"`
	Keyword  string `json:"keyword" binding:"required,max=64"`
}

// RadioSearch 搜索公开曲库。
// @Summary 电台点歌搜索
// @Tags 音乐播放器
// @Accept json
// @Param request body MusicSearchRequest true "平台和关键词"
// @Success 200 {object} response.Response{data=[]service.RadioTrack}
// @Router /music/radio/search [post]
func (c *MusicController) RadioSearch(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 4096)
	var request MusicSearchRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	if source := ctx.GetString("radioSource"); source != "all" && source != request.Provider {
		response.Error(ctx, errcode.NotFound)
		return
	}
	tracks, err := c.Music.RadioSearch(ctx.Request.Context(), request.Provider, request.Keyword)
	musicResponse(ctx, tracks, err)
}

// RadioAudio 只接受电台搜索结果中的配对凭证。
// @Summary 播放点歌曲目
// @Tags 音乐播放器
// @Param key path string true "站内曲目标识"
// @Param token query string true "曲目凭证"
// @Success 200 {file} binary
// @Success 206 {file} binary
// @Router /music/radio/audio/{key} [get]
func (c *MusicController) RadioAudio(ctx *gin.Context) {
	if err := c.Music.ServeRadioAudio(ctx.Writer, ctx.Request, ctx.GetString("radioSource"), ctx.Param("key"), ctx.Query("token")); err != nil {
		musicResponse(ctx, nil, err)
	}
}

// RadioLyrics 获取点歌曲目的 LRC 歌词。
// @Summary 读取点歌歌词
// @Tags 音乐播放器
// @Param key path string true "站内曲目标识"
// @Param token query string true "曲目凭证"
// @Success 200 {string} string
// @Router /music/radio/lyrics/{key} [get]
func (c *MusicController) RadioLyrics(ctx *gin.Context) {
	lyrics, err := c.Music.RadioLyrics(ctx.Request.Context(), ctx.GetString("radioSource"), ctx.Param("key"), ctx.Query("token"))
	if err != nil {
		musicResponse(ctx, nil, err)
		return
	}
	ctx.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(lyrics))
}
