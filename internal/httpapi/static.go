package httpapi

import (
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/webui"
)

const fallbackHTML = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>炼金术师的档案室</title></head>
<body style="font-family: sans-serif; padding: 2rem;">
<h1>炼金术师的档案室</h1>
<p>前端资源尚未构建。请先执行前端构建脚本。</p>
</body></html>`

func (h *Handler) serveStatic(c *gin.Context) {
	reqPath := c.Request.URL.Path

	if reqPath == GatewayPrefix {
		c.Redirect(http.StatusFound, GatewayPrefix+"/")
		return
	}

	basePrefix := ""
	rest := reqPath
	if strings.HasPrefix(reqPath, GatewayPrefix+"/") {
		basePrefix = GatewayPrefix
		rest = strings.TrimPrefix(reqPath, GatewayPrefix)
	}

	if rest == "/api" || strings.HasPrefix(rest, "/api/") ||
		reqPath == "/api" || strings.HasPrefix(reqPath, "/api/") {
		h.abort(c, apperr.NotFound)
		return
	}
	if rest == "" {
		rest = "/"
	}
	clean := path.Clean("/" + rest)

	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		h.abort(c, apperr.NotFound)
		return
	}

	isIndex := clean == "/" || strings.HasSuffix(clean, "/index.html")
	if isIndex {
		h.serveIndex(c, basePrefix)
		return
	}

	data, err := webui.Dist.ReadFile("dist" + clean)
	if err != nil {
		if path.Ext(clean) != "" {
			h.abort(c, apperr.NotFound)
			return
		}
		// SPA 路由回退到 index.html
		h.serveIndex(c, basePrefix)
		return
	}

	contentType := mime.TypeByExtension(path.Ext(clean))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	if c.Request.Method == http.MethodHead {
		c.Header("Content-Type", contentType)
		c.Status(http.StatusOK)
		return
	}
	c.Data(http.StatusOK, contentType, data)
}

func (h *Handler) serveIndex(c *gin.Context, basePrefix string) {
	data, err := webui.Dist.ReadFile(webui.IndexPath)
	if err != nil {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(fallbackHTML))
		return
	}
	html := injectBase(string(data), basePrefix)
	c.Header("Cache-Control", "no-cache")
	if c.Request.Method == http.MethodHead {
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Status(http.StatusOK)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(html))
}

func injectBase(html, prefix string) string {
	href := "/"
	if prefix != "" {
		href = prefix + "/"
	}
	snippet := `<base href="` + href + `">` +
		`<script>window.__ARCHIVE_BASE__=` + strconv.Quote(href) + `;</script>`
	lower := strings.ToLower(html)
	if i := strings.Index(lower, "<head>"); i >= 0 {
		pos := i + len("<head>")
		return html[:pos] + snippet + html[pos:]
	}
	if i := strings.Index(lower, "</head>"); i >= 0 {
		return html[:i] + snippet + html[i:]
	}
	return snippet + html
}
