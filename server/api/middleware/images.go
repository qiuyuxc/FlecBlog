package middleware

import (
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

// 本地存储支持自定义文件名，允许浏览器复用图片并在过期后按 Last-Modified 重新验证。
func CacheUploadedImages(c *gin.Context) {
	switch strings.ToLower(path.Ext(c.Request.URL.Path)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".svg", ".ico":
		c.Header("Cache-Control", "public, max-age=3600, stale-while-revalidate=86400")
	}
	c.Next()
	if c.Writer.Status() >= 400 && !c.Writer.Written() {
		c.Header("Cache-Control", "")
	}
}
