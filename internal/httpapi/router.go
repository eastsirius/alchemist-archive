package httpapi

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/config"
	bizI18n "gitee.com/eastsirius/alchemist-archive/internal/i18n"
	"gitee.com/eastsirius/alchemist-archive/internal/service"
)

// New 创建 HTTP 路由。
func New(cfg config.Config, svc *service.Service, i18nSvc *bizI18n.Service, log *slog.Logger) *gin.Engine {
	h := &Handler{
		cfg:     cfg,
		svc:     svc,
		i18n:    i18nSvc,
		log:     log,
		limiter: newLoginLimiter(),
	}

	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.Use(gin.Recovery(), requestLogger(log), h.localeMiddleware())

	for _, prefix := range []string{"", GatewayPrefix} {
		api := r.Group(prefix + "/api/v1")
		api.GET("/system/public-info", h.publicInfo)
		api.POST("/setup/admin", h.setupAdmin)
		api.POST("/auth/login", h.login)

		authed := api.Group("")
		authed.Use(h.authMiddleware())
		if cfg.AppMode == config.ModeStandalone {
			authed.Use(h.csrfMiddleware())
		}
		authed.GET("/me", h.me)
		authed.POST("/auth/logout", h.logout)
		authed.POST("/auth/password", h.changePassword)

		authed.GET("/archives", h.listArchives)
		authed.GET("/archives/:id", h.getArchive)
		authed.GET("/archives/:id/operations", h.listArchiveOperations)
		authed.GET("/archives/:id/backup-records", h.listArchiveBackupRecords)
		authed.GET("/archives/:id/source/files", h.listArchiveSourceFiles)
		authed.GET("/archives/:id/source/files/history", h.getArchiveSourceFileHistory)
		authed.GET("/archives/:id/source/download", h.downloadArchiveSourceFile)
		authed.GET("/archives/:id/versions", h.listArchiveVersions)
		authed.GET("/archives/:id/versions/:version", h.getArchiveVersion)
		authed.GET("/archives/:id/versions/:version/files", h.listArchiveVersionFiles)
		authed.GET("/archives/:id/versions/:version/download", h.downloadArchiveFile)
		authed.GET("/archives/:id/files/history", h.getArchiveFileHistory)
		authed.GET("/backup-tasks", h.listBackupTasks)
		authed.GET("/backup-tasks/:id", h.getBackupTask)
		authed.GET("/backup-runs", h.listBackupRuns)
		authed.GET("/backup-runs/:id", h.getBackupRun)

		admin := authed.Group("/admin")
		admin.Use(h.requireAdmin())
		admin.GET("/users", h.listUsers)
		admin.POST("/users", h.createUser)
		admin.PATCH("/users/:id", h.updateUser)
		admin.POST("/users/:id/password", h.resetUserPassword)
		admin.GET("/settings", h.getSettings)
		admin.PUT("/settings", h.updateSettings)
		admin.GET("/fs/dirs", h.listDirectories)

		writes := authed.Group("")
		writes.Use(h.requireAdmin())
		writes.POST("/archives", h.createArchive)
		writes.PATCH("/archives/:id", h.updateArchive)
		writes.DELETE("/archives/:id", h.deleteArchive)
		writes.POST("/archives/:id/backups", h.startArchiveBackup)
		writes.POST("/archives/:id/versions/delete", h.deleteArchiveVersions)
		writes.POST("/backup-tasks", h.createBackupTask)
		writes.PATCH("/backup-tasks/:id", h.updateBackupTask)
		writes.DELETE("/backup-tasks/:id", h.deleteBackupTask)
		writes.POST("/backup-tasks/:id/run", h.notImplemented)

		r.GET(prefix+"/healthz", h.health)
	}

	r.NoRoute(h.serveStatic)
	return r
}
