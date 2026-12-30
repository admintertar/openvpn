package main

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// staticCache 让浏览器和 CDN 每次先确认静态文件有没有更新，避免升级后继续使用旧页面。
// 内嵌文件没有修改时间，因此用内容哈希作为 ETag，没有变化时只返回 304。
func staticCache(files fs.FS) gin.HandlerFunc {
	etags := make(map[string]string)
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		etags[name] = fmt.Sprintf(`"%x"`, sha256.Sum256(data))
		return nil
	})
	if err != nil {
		panic(err)
	}

	return func(c *gin.Context) {
		// private 让 CDN 不缓存也不改写有效期，Cloudflare 默认会把 no-cache 改成缓存 4 小时
		c.Header("Cache-Control", "private, no-cache")
		if etag, ok := etags[strings.TrimPrefix(c.Param("filepath"), "/")]; ok &&
			(c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead) {
			c.Header("ETag", etag)
		}
		c.Next()
	}
}
