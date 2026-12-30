package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
)

func TestStaticCache(t *testing.T) {
	gin.SetMode(gin.TestMode)

	get := func(content, etag string) *httptest.ResponseRecorder {
		files := fstest.MapFS{"js/index.js": {Data: []byte(content)}}
		r := gin.New()
		r.Group("/", staticCache(files)).StaticFS("/static", http.FS(files))

		req := httptest.NewRequest(http.MethodGet, "/static/js/index.js", nil)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	first := get("old", "")
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || etag == "" || first.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("code %d, headers %v", first.Code, first.Header())
	}

	if w := get("old", etag); w.Code != http.StatusNotModified {
		t.Errorf("unchanged file: code %d, want 304", w.Code)
	}
	// CDN 压缩后会把 ETag 改成弱校验
	if w := get("old", "W/"+etag); w.Code != http.StatusNotModified {
		t.Errorf("unchanged file with weak ETag: code %d, want 304", w.Code)
	}
	if w := get("new", etag); w.Code != http.StatusOK || w.Body.String() != "new" {
		t.Errorf("changed file: code %d, body %q", w.Code, w.Body)
	}
}
