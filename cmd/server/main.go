package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"gitee.com/eastsirius/alchemist-archive/internal/app"
	"gitee.com/eastsirius/alchemist-archive/internal/config"
)

// version 由构建时通过 -ldflags 注入。
var version = "dev"

func main() {
	cfg, err := config.Load(version)
	if err != nil {
		slog.Error("加载配置失败", "error", err)
		os.Exit(1)
	}
	log := newLogger(cfg)
	if err := run(cfg, log); err != nil {
		log.Error("服务退出", "error", err)
		os.Exit(1)
	}
}

func run(cfg config.Config, log *slog.Logger) error {
	gin.SetMode(gin.ReleaseMode)
	application, err := app.New(cfg, log)
	if err != nil {
		return err
	}
	defer application.Close()

	srv := &http.Server{
		Handler:           application.Router,
		ReadHeaderTimeout: 15 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 2)

	if cfg.AppMode == config.ModeFnOS {
		if err := os.MkdirAll(filepath.Dir(cfg.AppSocket), 0o755); err != nil {
			return err
		}
		_ = os.Remove(cfg.AppSocket)
		ln, err := net.Listen("unix", cfg.AppSocket)
		if err != nil {
			return err
		}
		if err := os.Chmod(cfg.AppSocket, 0o666); err != nil {
			log.Warn("设置 Socket 权限失败", "error", err, "socket", cfg.AppSocket)
		}
		log.Info("服务启动", "mode", cfg.AppMode, "socket", cfg.AppSocket, "version", cfg.Version)
		go func() {
			if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- err
			}
		}()
		if cfg.DevFnOSHTTP != "" {
			log.Warn("已启用飞牛模式本地调试 HTTP 监听，仅用于开发测试", "addr", cfg.DevFnOSHTTP)
			devSrv := &http.Server{Addr: cfg.DevFnOSHTTP, Handler: application.Router, ReadHeaderTimeout: 15 * time.Second}
			go func() {
				if err := devSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
					errCh <- err
				}
			}()
			defer devSrv.Close()
		}
	} else {
		srv.Addr = cfg.HTTPAddr
		log.Info("服务启动", "mode", cfg.AppMode, "addr", cfg.HTTPAddr, "version", cfg.Version)
		go func() {
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- err
			}
		}()
	}

	select {
	case <-ctx.Done():
		log.Info("收到退出信号，开始关闭服务")
	case err := <-errCh:
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Warn("HTTP 服务关闭超时", "error", err)
	}
	return nil
}

func newLogger(cfg config.Config) *slog.Logger {
	level := slog.LevelInfo
	switch strings.ToLower(cfg.LogLevel) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	opts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	if strings.EqualFold(cfg.LogFormat, "text") {
		handler = slog.NewTextHandler(os.Stdout, opts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}
	return slog.New(handler)
}
