package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/golang-migrate/migrate/v4"

	"rbac/server/internal/app"
	"rbac/server/internal/config"
	"rbac/server/internal/infra/cache"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/module/job"
	"rbac/server/internal/pkg/idgen"
	"rbac/server/internal/pkg/validate"
	"rbac/server/internal/router"
)

const usage = `用法: server [-c config.yaml] <命令>

命令:
  serve                 启动 HTTP 服务（默认）
  migrate up            执行全部迁移
  migrate down [n]      回滚 n 步（默认 1）
  migrate version       查看当前迁移版本
  migrate force <v>     强制设置版本（修复 dirty 状态）
`

func main() {
	cfgPath := flag.String("c", envOr("APP_CONFIG", "config.yaml"), "配置文件路径")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "load config:", err)
		os.Exit(1)
	}
	setupLogger(cfg.Log)

	args := flag.Args()
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "serve":
		err = serve(cfg)
	case "migrate":
		err = runMigrate(cfg, args[1:])
	default:
		flag.Usage()
		os.Exit(2)
	}
	if err != nil {
		slog.Error("exit with error", "error", err)
		os.Exit(1)
	}
}

func serve(cfg *config.Config) error {
	if err := idgen.Init(cfg.Snowflake.Node); err != nil {
		return err
	}
	if cfg.Database.AutoMigrate {
		if err := db.MigrateUp(cfg.Database); err != nil {
			return fmt.Errorf("auto migrate: %w", err)
		}
	}
	if _, err := db.Open(cfg.Database); err != nil {
		return err
	}
	c, err := cache.New(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)
	if err != nil {
		return fmt.Errorf("connect redis: %w", err)
	}
	if cfg.Redis.Addr == "" {
		slog.Warn("redis not configured, using in-memory cache (single instance only)")
	}
	validate.Setup()
	validate.RegisterCustom()

	a := app.New(cfg, c)
	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()
	waitJobs := job.StartScheduler(bgCtx, a)

	srv := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           router.New(a),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	go func() {
		slog.Info("server started", "addr", cfg.Server.Addr, "env", cfg.App.Env, "demoMode", cfg.IsDemo(), "tenantEnabled", cfg.Tenant.Enabled, "features", a.Features.EnabledList(), "db", cfg.Database.Driver)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("listen failed", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("shutting down")
	// 先停止定时任务调度并通知 SSE 长连接退出，避免阻塞 srv.Shutdown
	bgCancel()
	if a.SSE != nil {
		a.SSE.Close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	shutdownErr := srv.Shutdown(ctx)
	// 等待已触发的定时任务 goroutine 收尾后再排空日志队列与关闭数据库连接
	waitJobs()
	if err := a.Close(); err != nil {
		slog.Warn("app close error", "error", err)
	}
	if err := db.Close(); err != nil {
		slog.Warn("db close error", "error", err)
	}
	return shutdownErr
}

func runMigrate(cfg *config.Config, args []string) error {
	if len(args) == 0 {
		return errors.New("missing migrate sub-command: up | down | version | force")
	}
	m, closeFn, err := db.NewMigrator(cfg.Database)
	if err != nil {
		return err
	}
	defer closeFn()

	switch args[0] {
	case "up":
		err = m.Up()
	case "down":
		n := 1
		if len(args) > 1 {
			if n, err = strconv.Atoi(args[1]); err != nil {
				return err
			}
		}
		err = m.Steps(-n)
	case "force":
		if len(args) < 2 {
			return errors.New("usage: migrate force <version>")
		}
		v, convErr := strconv.Atoi(args[1])
		if convErr != nil {
			return convErr
		}
		err = m.Force(v)
	case "version":
	default:
		return fmt.Errorf("unknown migrate sub-command %q", args[0])
	}
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	v, dirty, verr := m.Version()
	if verr != nil && !errors.Is(verr, migrate.ErrNilVersion) {
		return verr
	}
	slog.Info("migration status", "version", v, "dirty", dirty)
	return nil
}

func setupLogger(c config.LogConfig) {
	var level slog.Level
	switch strings.ToLower(c.Level) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler = slog.NewTextHandler(os.Stdout, opts)
	if c.Format == "json" {
		h = slog.NewJSONHandler(os.Stdout, opts)
	}
	slog.SetDefault(slog.New(h))
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
