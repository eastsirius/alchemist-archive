package webui

import "embed"

// Dist 是构建后的前端静态资源。
//
//go:embed all:dist
var Dist embed.FS

// IndexPath 是 SPA 入口在 Dist 中的路径。
const IndexPath = "dist/index.html"
