package v1

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"flec_blog/internal/model"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/response"

	"github.com/gin-gonic/gin"
)

// 只接受站内绝对路径或完整的 HTTP(S) 地址。同站地址统一存为路径，以便检查循环跳转。
func linkTarget(raw, blogURL string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.Contains(raw, `\`) || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (!u.IsAbs() && !strings.HasPrefix(raw, "/")) || strings.HasPrefix(raw, "//") {
		return "", false
	}
	if u.IsAbs() {
		if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			return "", false
		}
		if port := u.Port(); port != "" {
			if _, err := strconv.ParseUint(port, 10, 16); err != nil {
				return "", false
			}
		}
		site, err := url.Parse(blogURL)
		if err != nil || !strings.EqualFold(site.Host, u.Host) || site.Scheme != u.Scheme {
			return raw, true
		}
		u.Scheme, u.Host = "", ""
		if u.Path == "" {
			u.Path = "/"
		}
	}
	if !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.Contains(u.Path, `\`) {
		return "", false
	}
	return u.String(), true
}

func (c *PageController) SaveLink(ctx *gin.Context) {
	var input struct {
		Title     string `json:"title" binding:"max=120"`
		Path      string `json:"path" binding:"required"`
		TargetURL string `json:"target_url" binding:"required,max=4096"`
		Enabled   *bool  `json:"enabled"`
	}
	if ctx.ShouldBindJSON(&input) != nil {
		response.Error(ctx, errcode.InvalidParams)
		return
	}
	target, ok := linkTarget(input.TargetURL, c.Config.Basic.BlogURL)
	if !ok {
		ctx.JSON(http.StatusBadRequest, response.Response{Code: 10001, Message: "请填写站内路径或完整的 HTTP(S) 网址", MessageKey: "link.invalidTarget"})
		return
	}
	c.save(ctx, model.CustomPage{
		Title: strings.TrimSpace(input.Title), Path: input.Path, TargetURL: target,
		Enabled: input.Enabled == nil || *input.Enabled,
	})
}

func (c *PageController) Redirect(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	id, ok := pageID(ctx)
	if !ok {
		return
	}
	// 外链在中转页确认后由浏览器直接访问，站内链接由博客端跳转。
	target := ctx.Query("target_url")
	external := ctx.Request.Method == http.MethodGet
	if target == "" || external == strings.HasPrefix(target, "/") {
		response.Error(ctx, errcode.NotFound)
		return
	}
	if strings.Contains(strings.ToLower(ctx.GetHeader("Sec-Purpose")+ctx.GetHeader("Purpose")), "prefetch") {
		ctx.Status(http.StatusNoContent)
		return
	}
	// 比对确认页上展示的地址，避免链接已被更改或暂停时仍然跳转。
	if err := c.Pages.RecordRedirect(ctx.Request.Context(), id, target); err != nil {
		pageResult(ctx, nil, err)
		return
	}
	if external {
		ctx.Header("Referrer-Policy", "no-referrer")
		ctx.Redirect(http.StatusFound, target)
		return
	}
	response.Success(ctx, nil)
}
