package v1

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"flec_blog/config"
	"flec_blog/internal/model"
	"flec_blog/internal/repository"
	"flec_blog/internal/service"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type PageController struct {
	Pages  *repository.PageRepository
	Stats  *service.StatsService
	Config *config.Config
}

var pagePath = regexp.MustCompile(`^(/[\pL\pN_-][\pL\pN_.-]*)+$`)
var reservedPage = regexp.MustCompile(`(?i)^/(about|announcements|archive|ask|categories|category|cookies|copyright|donations/epay|fcircle|feedback|friend|lotteries|message|moment|notifications|oauth|oidc|posts|privacy|profile|radio|statistics|status|subscribe|tag|tags|go|api|admin|uploads|_nuxt|_ipx|__.*|sitemap.*\.xml|rss\.xml|atom\.xml|robots\.txt|manifest\.json|sw\.js|favicon\.ico|avatar\.webp|bg\.webp)(/|$)`)

func normalizePagePath(path string) (string, bool) {
	path = strings.TrimSuffix(strings.TrimSpace(path), "/")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path, len([]rune(path)) <= 240 && pagePath.MatchString(path) && !reservedPage.MatchString(path)
}

func pageID(ctx *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil || id == 0 {
		response.Error(ctx, errcode.InvalidParams)
		return 0, false
	}
	return uint(id), true
}

func pageResult(ctx *gin.Context, data any, err error) {
	var sqlErr interface{ SQLState() string }
	switch {
	case err == nil:
		response.Success(ctx, data)
	case errors.Is(err, gorm.ErrRecordNotFound):
		response.Error(ctx, errcode.NotFound)
	case errors.Is(err, repository.ErrLinkLoop):
		ctx.JSON(http.StatusBadRequest, response.Response{Code: 10001, Message: err.Error(), MessageKey: "link.loop"})
	case errors.As(err, &sqlErr) && sqlErr.SQLState() == "23505":
		ctx.JSON(http.StatusConflict, response.Response{Code: 10006, Message: "该路径已被页面或链接占用", MessageKey: "page.duplicate"})
	default:
		response.Error(ctx, err)
	}
}

func (c *PageController) Published(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	path, ok := normalizePagePath(ctx.Query("path"))
	if !ok {
		response.Error(ctx, errcode.NotFound)
		return
	}
	page, err := c.Pages.Published(ctx.Request.Context(), path)
	if err != nil {
		pageResult(ctx, nil, err)
		return
	}
	if page.TargetURL != "" {
		response.Success(ctx, gin.H{"id": page.ID, "path": page.Path, "target_url": page.TargetURL})
		return
	}
	response.Success(ctx, gin.H{"id": page.ID, "title": page.Title, "html": page.HTML})
}

func (c *PageController) Visit(ctx *gin.Context) {
	id, ok := pageID(ctx)
	if !ok {
		return
	}
	pageResult(ctx, nil, c.Stats.RecordPageVisitor(id, ctx.ClientIP(), ctx.Request.UserAgent()))
}

func (c *PageController) List(ctx *gin.Context) {
	var query struct {
		Page int `form:"page,default=1" binding:"min=1"`
		Size int `form:"page_size,default=20" binding:"min=1,max=100"`
	}
	if ctx.ShouldBindQuery(&query) != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	pages, total, err := c.Pages.List(ctx.Request.Context(), query.Page, query.Size)
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.PageSuccess(ctx, pages, total, query.Page, query.Size)
}

func (c *PageController) Get(ctx *gin.Context) {
	id, ok := pageID(ctx)
	if !ok {
		return
	}
	page, err := c.Pages.Get(ctx.Request.Context(), id)
	pageResult(ctx, page, err)
}

func (c *PageController) Save(ctx *gin.Context) {
	var input struct {
		Title   string `json:"title" binding:"required,max=120"`
		Path    string `json:"path" binding:"required"`
		HTML    string `json:"html" binding:"required"`
		Enabled bool   `json:"enabled"`
	}
	if ctx.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Title) == "" || strings.TrimSpace(input.HTML) == "" {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	c.save(ctx, model.CustomPage{Title: strings.TrimSpace(input.Title), Path: input.Path, HTML: input.HTML, Enabled: input.Enabled})
}

func (c *PageController) save(ctx *gin.Context, page model.CustomPage) {
	path, ok := normalizePagePath(page.Path)
	if !ok {
		ctx.JSON(http.StatusBadRequest, response.Response{Code: 10001, Message: "路径无效或与系统路由冲突", MessageKey: "page.invalidPath"})
		return
	}
	page.Path = path
	if ctx.Request.Method == http.MethodPut {
		page.ID, ok = pageID(ctx)
		if !ok {
			return
		}
	}
	err := c.Pages.Save(ctx.Request.Context(), &page)
	pageResult(ctx, gin.H{"id": page.ID}, err)
}

func (c *PageController) SetEnabled(ctx *gin.Context) {
	id, ok := pageID(ctx)
	if !ok {
		return
	}
	var input struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if ctx.ShouldBindJSON(&input) != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	pageResult(ctx, nil, c.Pages.SetEnabled(ctx.Request.Context(), id, *input.Enabled))
}

func (c *PageController) Delete(ctx *gin.Context) {
	id, ok := pageID(ctx)
	if !ok {
		return
	}
	pageResult(ctx, nil, c.Pages.Delete(ctx.Request.Context(), id))
}
