package httpapi

import (
	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
)

func (h *Handler) notImplemented(c *gin.Context) {
	h.abort(c, apperr.NotImplemented)
}
