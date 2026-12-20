package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
)

func (h *Handler) listBackupRuns(c *gin.Context) {
	page, pageSize := pagination(c)
	items, total, err := h.svc.ListBackupRuns(c.Request.Context(), c.Query("query"), c.Query("status"), page, pageSize)
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *Handler) getBackupRun(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.BackupRunNotFound)
		return
	}
	run, err := h.svc.GetBackupRun(c.Request.Context(), id)
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

func (h *Handler) listArchiveBackupRecords(c *gin.Context) {
	archiveID, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	page, pageSize := pagination(c)
	items, total, err := h.svc.ListArchiveBackupRecords(c.Request.Context(), archiveID, page, pageSize)
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}
