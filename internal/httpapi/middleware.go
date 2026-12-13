package httpapi

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/auth"
	"gitee.com/eastsirius/alchemist-archive/internal/config"
)

const (
	sessionCookieName = "archive_session"
	csrfCookieName    = "archive_csrf"
	// GatewayPrefix 是飞牛统一网关注册的访问前缀。
	GatewayPrefix = "/app/alchemist-archive"
)

func (h *Handler) localeMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(ctxLocale, h.i18n.Match(c.GetHeader("Accept-Language")))
		c.Next()
	}
}

func requestLogger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Info("http_request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", c.ClientIP(),
		)
	}
}

func (h *Handler) authMiddleware() gin.HandlerFunc {
	if h.cfg.AppMode == config.ModeFnOS {
		return h.fnosAuthMiddleware()
	}
	return h.localAuthMiddleware()
}

func (h *Handler) fnosAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := strings.TrimSpace(c.GetHeader("X-Trim-Userid"))
		username := strings.TrimSpace(c.GetHeader("X-Trim-Username"))
		if uid == "" || username == "" {
			h.abort(c, apperr.Unauthorized)
			return
		}
		isAdmin, _ := strconv.ParseBool(strings.TrimSpace(c.GetHeader("X-Trim-Isadmin")))
		user, err := h.svc.FnOSUser(c.Request.Context(), uid, username, isAdmin)
		if err != nil {
			h.abort(c, err)
			return
		}
		if user.IsDisabled {
			h.abort(c, apperr.Disabled)
			return
		}
		c.Set(ctxPrincipal, &Principal{User: user})
		c.Next()
	}
}

func (h *Handler) localAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, err := c.Cookie(sessionCookieName)
		if err != nil || raw == "" {
			h.abort(c, apperr.Unauthorized)
			return
		}
		user, sess, err := h.svc.SessionUser(c.Request.Context(), raw)
		if err != nil {
			h.clearSessionCookies(c)
			h.abort(c, err)
			return
		}
		c.Set(ctxPrincipal, &Principal{User: user, Session: sess, TokenHash: auth.HashToken(raw)})
		c.Next()
	}
}

func (h *Handler) csrfMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		cookie, err := c.Cookie(csrfCookieName)
		header := c.GetHeader("X-CSRF-Token")
		if err != nil || cookie == "" || header == "" ||
			subtle.ConstantTimeCompare([]byte(cookie), []byte(header)) != 1 {
			h.abort(c, apperr.CSRF)
			return
		}
		c.Next()
	}
}

func (h *Handler) requireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := currentUser(c)
		if user == nil {
			h.abort(c, apperr.Unauthorized)
			return
		}
		if !user.IsPlatformAdmin {
			h.abort(c, apperr.NotAdmin)
			return
		}
		c.Next()
	}
}

func (h *Handler) setSessionCookies(c *gin.Context, token, csrf string) {
	maxAge := int(h.cfg.SessionTTL.Seconds())
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessionCookieName, token, maxAge, "/", "", h.cfg.CookieSecure, true)
	c.SetCookie(csrfCookieName, csrf, maxAge, "/", "", h.cfg.CookieSecure, false)
}

func (h *Handler) clearSessionCookies(c *gin.Context) {
	c.SetCookie(sessionCookieName, "", -1, "/", "", h.cfg.CookieSecure, true)
	c.SetCookie(csrfCookieName, "", -1, "/", "", h.cfg.CookieSecure, false)
}

// loginLimiter 是内存级登录失败限流。
type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string]*loginAttempt
	max      int
	window   time.Duration
}

type loginAttempt struct {
	count int
	first time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: map[string]*loginAttempt{}, max: 5, window: 15 * time.Minute}
}

func (l *loginLimiter) blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.attempts[key]
	if !ok {
		return false
	}
	if time.Since(a.first) > l.window {
		delete(l.attempts, key)
		return false
	}
	return a.count >= l.max
}

func (l *loginLimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.attempts[key]
	if !ok || time.Since(a.first) > l.window {
		l.attempts[key] = &loginAttempt{count: 1, first: time.Now()}
		return
	}
	a.count++
}

func (l *loginLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, key)
}
