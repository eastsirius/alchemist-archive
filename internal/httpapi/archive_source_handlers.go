package httpapi

import (
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
)

func (h *Handler) listArchiveSourceFiles(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	view, err := h.svc.ListArchiveSourceFiles(c.Request.Context(), id, c.Query("path"))
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) getArchiveSourceFileHistory(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	view, err := h.svc.GetArchiveSourceFileHistory(c.Request.Context(), id, c.Query("path"))
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) downloadArchiveSourceFile(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		h.abort(c, apperr.ArchiveNotFound)
		return
	}
	download, err := h.svc.OpenArchiveSourceFile(c.Request.Context(), id, c.Query("path"))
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
