package v1

import (
	"errors"
	"html"
	"regexp"
	"strconv"
	"strings"

	"flec_blog/internal/model"
	"flec_blog/internal/repository"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"
	"flec_blog/pkg/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AnnouncementController struct {
	Announcements *repository.AnnouncementRepository
}

var announcementLineBreak = regexp.MustCompile(`(?i)<br\s*/?>|</p\s*>|[\r\n]`)

func (c *AnnouncementController) Published(ctx *gin.Context) { c.list(ctx, true) }
func (c *AnnouncementController) List(ctx *gin.Context)      { c.list(ctx, false) }

func (c *AnnouncementController) list(ctx *gin.Context, publishedOnly bool) {
	var query struct {
		Page    int  `form:"page,default=1" binding:"min=1"`
		Size    int  `form:"page_size,default=20" binding:"min=1,max=100"`
		Summary bool `form:"summary"`
	}
	if ctx.ShouldBindQuery(&query) != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	rows, total, err := c.Announcements.List(ctx.Request.Context(), publishedOnly, query.Page, query.Size)
	if err != nil {
		response.Error(ctx, err)
		return
	}
	if publishedOnly && query.Summary {
		// 首页和公告中心只需要标题。旧主题迁入的无标题公告用纯文本摘录代替。
		items := make([]gin.H, 0, len(rows))
		for _, row := range rows {
			title := row.Title
			if title == "" {
				line := announcementLineBreak.Split(row.Content, 2)[0]
				title = strings.TrimSpace(html.UnescapeString(utils.GenerateExcerpt(line, "", 100)))
			}
			items = append(items, gin.H{"id": row.ID, "title": title, "published_at": row.PublishedAt})
		}
		response.PageSuccess(ctx, items, total, query.Page, query.Size)
		return
	}
	response.PageSuccess(ctx, rows, total, query.Page, query.Size)
}

func (c *AnnouncementController) Detail(ctx *gin.Context) {
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil || id == 0 {
		response.Error(ctx, errcode.InvalidID)
		return
	}
	item, err := c.Announcements.GetPublished(ctx.Request.Context(), uint(id))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Error(ctx, errcode.NotFound)
		return
	}
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, item)
}

func (c *AnnouncementController) Save(ctx *gin.Context) {
	var input struct {
		Title     string `json:"title" binding:"max=120"`
		Content   string `json:"content" binding:"required,max=20000"`
		IsPublish bool   `json:"is_publish"`
	}
	if ctx.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Content) == "" {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	item := model.Announcement{Title: strings.TrimSpace(input.Title), Content: strings.TrimSpace(input.Content), IsPublish: input.IsPublish}
	if ctx.Param("id") != "" {
		id, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
		if err != nil || id == 0 {
			response.Error(ctx, errcode.InvalidID)
			return
		}
		item.ID = uint(id)
	}
	err := c.Announcements.Save(ctx.Request.Context(), &item)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Error(ctx, errcode.NotFound)
		return
	}
	if err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, gin.H{"id": item.ID})
}

func (c *AnnouncementController) Delete(ctx *gin.Context) {
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil || id == 0 {
		response.Error(ctx, errcode.InvalidID)
		return
	}
	if err := c.Announcements.Delete(ctx.Request.Context(), uint(id)); err != nil {
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, nil)
}
