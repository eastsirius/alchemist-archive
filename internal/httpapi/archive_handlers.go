package httpapi

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/service"
)

func parseIDParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func pagination(c *gin.Context) (page, pageSize int) {
	page = parsePositiveInt(c.DefaultQuery("page", "1"), 1)
	pageSize = parsePositiveInt(c.DefaultQuery("page_size", "20"), 20)
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

func (h *Handler) listArchives(c *gin.Context) {
	page, pageSize := pagination(c)
	items, total, err := h.svc.ListArchives(c.Request.Context(), c.Query("query"), page, pageSize)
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

func (h *Handler) getArchive(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	archive, err := h.svc.GetArchive(c.Request.Context(), id)
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, archive)
}

func (h *Handler) createArchive(c *gin.Context) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		DataDir     string `json:"data_dir"`
		BackupDir   string `json:"backup_dir"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		h.abort(c, apperr.InvalidRequest)
		return
	}
	archive, err := h.svc.CreateArchive(c.Request.Context(), currentUser(c), service.ArchiveCreateInput{
		Name:        req.Name,
		Description: req.Description,
		DataDir:     req.DataDir,
		BackupDir:   req.BackupDir,
	})
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, archive)
}

func (h *Handler) updateArchive(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	var req struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		DataDir     *string `json:"data_dir"`
		BackupDir   *string `json:"backup_dir"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		h.abort(c, apperr.InvalidRequest)
		return
	}
	archive, err := h.svc.UpdateArchive(c.Request.Context(), currentUser(c), id, service.ArchiveUpdateInput{
		Name:        req.Name,
		Description: req.Description,
		DataDir:     req.DataDir,
		BackupDir:   req.BackupDir,
	})
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, archive)
}

func (h *Handler) deleteArchive(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	deleteBackupData := false
	if raw := c.Query("delete_backup_data"); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			h.abort(c, apperr.InvalidRequest)
			return
		}
		deleteBackupData = parsed
	}
	if err := h.svc.DeleteArchive(c.Request.Context(), id, deleteBackupData); err != nil {
		h.respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) startArchiveBackup(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	if err := h.svc.StartArchiveBackup(c.Request.Context(), currentUser(c), id); err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"status": "running"})
}

func (h *Handler) listArchiveOperations(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	page, pageSize := pagination(c)
	items, total, err := h.svc.ListArchiveOperations(c.Request.Context(), id, page, pageSize)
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
