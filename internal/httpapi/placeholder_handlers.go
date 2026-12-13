package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
)

func (h *Handler) listArchives(c *gin.Context) {
	h.emptyList(c)
}

func (h *Handler) listBackupTasks(c *gin.Context) {
	h.emptyList(c)
}

func (h *Handler) listBackupRuns(c *gin.Context) {
	h.emptyList(c)
}

func (h *Handler) emptyList(c *gin.Context) {
	page := parsePositiveInt(c.DefaultQuery("page", "1"), 1)
	pageSize := parsePositiveInt(c.DefaultQuery("page_size", "20"), 20)
	if pageSize > 100 {
		pageSize = 100
	}
	c.JSON(http.StatusOK, gin.H{
		"items":     []any{},
		"total":     0,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *Handler) notImplemented(c *gin.Context) {
	h.abort(c, apperr.NotImplemented)
}
