package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/service"
)

func (h *Handler) listBackupTasks(c *gin.Context) {
	page, pageSize := pagination(c)
	items, total, err := h.svc.ListBackupTasks(c.Request.Context(), c.Query("query"), page, pageSize)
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

func (h *Handler) getBackupTask(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.BackupTaskNotFound)
		return
	}
	task, err := h.svc.GetBackupTask(c.Request.Context(), id)
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, task)
}

func (h *Handler) createBackupTask(c *gin.Context) {
	var req service.BackupTaskInput
	if err := c.ShouldBindJSON(&req); err != nil {
		h.abort(c, apperr.InvalidRequest)
		return
	}
	task, err := h.svc.CreateBackupTask(c.Request.Context(), currentUser(c), req)
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, task)
}

func (h *Handler) updateBackupTask(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.BackupTaskNotFound)
		return
	}
	var req service.BackupTaskInput
	if err := c.ShouldBindJSON(&req); err != nil {
		h.abort(c, apperr.InvalidRequest)
		return
	}
	task, err := h.svc.UpdateBackupTask(c.Request.Context(), currentUser(c), id, req)
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, task)
}

func (h *Handler) deleteBackupTask(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.BackupTaskNotFound)
		return
	}
	if err := h.svc.DeleteBackupTask(c.Request.Context(), id); err != nil {
		h.respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
