package httpapi

import (
	"mime"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
)

func parseVersionParam(c *gin.Context) (int64, bool) {
	versionNo, err := strconv.ParseInt(c.Param("version"), 10, 64)
	if err != nil || versionNo <= 0 {
		return 0, false
	}
	return versionNo, true
}

func (h *Handler) listArchiveVersions(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	page, pageSize := pagination(c)
	items, total, err := h.svc.ListArchiveVersions(c.Request.Context(), id, page, pageSize)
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

func (h *Handler) getArchiveVersion(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	versionNo, ok := parseVersionParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveVersionNotFound)
		return
	}
	view, err := h.svc.GetArchiveVersion(c.Request.Context(), id, versionNo)
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) listArchiveVersionFiles(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	versionNo, ok := parseVersionParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveVersionNotFound)
		return
	}
	view, err := h.svc.ListArchiveVersionFiles(c.Request.Context(), id, versionNo, c.Query("path"))
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) getArchiveFileHistory(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	var versionNo *int64
	if raw := c.Query("version"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			h.abort(c, apperr.ArchiveVersionNotFound)
			return
		}
		versionNo = &parsed
	}
	view, err := h.svc.GetArchiveFileHistory(c.Request.Context(), id, c.Query("path"), versionNo)
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) downloadArchiveFile(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	versionNo, ok := parseVersionParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveVersionNotFound)
		return
	}
	download, err := h.svc.OpenArchiveFile(c.Request.Context(), id, versionNo, c.Query("path"))
	if err != nil {
		h.respondError(c, err)
		return
	}
	defer download.File.Close()

	c.Header("Content-Type", "application/octet-stream")
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": download.Name})
	if disposition == "" {
		disposition = `attachment; filename="download"`
	}
	c.Header("Content-Disposition", disposition)
	http.ServeContent(c.Writer, c.Request, download.Name, download.ModTime, download.File)
}

func (h *Handler) deleteArchiveVersions(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	var req struct {
		Versions []int64 `json:"versions"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		h.abort(c, apperr.InvalidRequest)
		return
	}
	if err := h.svc.StartArchiveVersionDelete(c.Request.Context(), currentUser(c), id, req.Versions); err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"status": "running"})
}
