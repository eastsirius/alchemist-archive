package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/config"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
	"gitee.com/eastsirius/alchemist-archive/internal/service"
)

func (h *Handler) publicInfo(c *gin.Context) {
	required, err := h.svc.SetupRequired(c.Request.Context())
	if err != nil {
		h.respondError(c, err)
		return
	}

	appName := service.DefaultSettings().AppName
	if settings, err := h.svc.GetSettings(c.Request.Context()); err == nil {
		appName = settings.AppName
	}

	authSource := model.AuthSourceLocal
	if h.cfg.AppMode == config.ModeFnOS {
		authSource = model.AuthSourceFnOS
	}

	c.JSON(http.StatusOK, gin.H{
		"version":        h.cfg.Version,
		"mode":           h.cfg.AppMode,
		"auth_source":    authSource,
		"setup_required": required,
		"app_name":       appName,
		"locales":        h.i18n.Supported(),
		"default_locale": h.i18n.Default(),
	})
}

func (h *Handler) setupAdmin(c *gin.Context) {
	var req struct {
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		h.abort(c, apperr.InvalidRequest)
		return
	}
	user, err := h.svc.SetupAdmin(c.Request.Context(), req.Password, req.DisplayName)
	if err != nil {
		h.respondError(c, err)
		return
	}
	if err := h.startSession(c, user); err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.meView(user))
}

func (h *Handler) login(c *gin.Context) {
	key := c.ClientIP()
	if h.limiter.blocked(key) {
		h.abort(c, apperr.RateLimited)
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		h.abort(c, apperr.InvalidRequest)
		return
	}
	user, err := h.svc.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		h.limiter.fail(key)
		h.respondError(c, err)
		return
	}
	h.limiter.reset(key)
	if err := h.startSession(c, user); err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.meView(user))
}

func (h *Handler) me(c *gin.Context) {
	user := currentUser(c)
	if user == nil {
		h.abort(c, apperr.Unauthorized)
		return
	}
	c.JSON(http.StatusOK, h.meView(user))
}

func (h *Handler) logout(c *gin.Context) {
	p := currentPrincipal(c)
	if p != nil {
		if err := h.svc.Logout(c.Request.Context(), p.TokenHash); err != nil {
			h.respondError(c, err)
			return
		}
	}
	h.clearSessionCookies(c)
	c.Status(http.StatusNoContent)
}

func (h *Handler) changePassword(c *gin.Context) {
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		h.abort(c, apperr.InvalidRequest)
		return
	}
	p := currentPrincipal(c)
	if p == nil {
		h.abort(c, apperr.Unauthorized)
		return
	}
	if err := h.svc.ChangePassword(c.Request.Context(), p.User.ID, req.OldPassword, req.NewPassword, p.TokenHash); err != nil {
		h.respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok", "version": h.cfg.Version})
}

func (h *Handler) meView(user *model.User) gin.H {
	return gin.H{
		"user":      user,
		"is_admin":  user.IsPlatformAdmin,
		"read_only": !user.IsPlatformAdmin,
		"mode":      h.cfg.AppMode,
	}
}

func (h *Handler) startSession(c *gin.Context, user *model.User) error {
	token, csrf, err := h.svc.NewSession(c.Request.Context(), user, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		return err
	}
	h.setSessionCookies(c, token, csrf)
	return nil
}
