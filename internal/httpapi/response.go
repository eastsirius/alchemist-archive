package httpapi

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/config"
	bizI18n "gitee.com/eastsirius/alchemist-archive/internal/i18n"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
	"gitee.com/eastsirius/alchemist-archive/internal/service"
)

const (
	ctxLocale    = "archive.locale"
	ctxPrincipal = "archive.principal"
)

// Principal 是当前请求的已认证主体。
type Principal struct {
	User      *model.User
	Session   *model.Session
	TokenHash string
}

func currentUser(c *gin.Context) *model.User {
	p := currentPrincipal(c)
	if p == nil {
		return nil
	}
	return p.User
}

func currentPrincipal(c *gin.Context) *Principal {
	v, ok := c.Get(ctxPrincipal)
	if !ok {
		return nil
	}
	p, _ := v.(*Principal)
	return p
}

func locale(c *gin.Context) string {
	if v, ok := c.Get(ctxLocale); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// respondError 输出统一的本地化错误结构。
func (h *Handler) respondError(c *gin.Context, err error) {
	e := apperr.From(err)
	if e == apperr.Internal {
		h.log.Error("请求处理失败", "error", err, "path", c.Request.URL.Path)
	}
	msg := h.i18n.T(locale(c), e.Key)
	c.AbortWithStatusJSON(e.Status, gin.H{
		"error": gin.H{
			"code":        e.Code,
			"message":     msg,
			"message_key": e.Key,
		},
	})
}

func (h *Handler) abort(c *gin.Context, err error) {
	h.respondError(c, err)
}

// Handler 持有 HTTP 层依赖。
type Handler struct {
	cfg     config.Config
	svc     *service.Service
	i18n    *bizI18n.Service
	log     *slog.Logger
	limiter *loginLimiter
}
