package db

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"rbac/server/internal/config"
)

var global *gorm.DB

// Open 按配置打开数据库（postgres | mysql），并注册多租户回调。
func Open(cfg config.DatabaseConfig) (*gorm.DB, error) {
	var dialector gorm.Dialector
	switch cfg.Driver {
	case "postgres":
		dialector = postgres.Open(cfg.DSN)
	case "mysql":
		dialector = mysql.Open(cfg.DSN)
	default:
		return nil, fmt.Errorf("unsupported database driver %q", cfg.Driver)
	}

	gdb, err := gorm.Open(dialector, &gorm.Config{
		Logger:                                   logger.Default.LogMode(logLevel(cfg.LogLevel)),
		NowFunc:                                  func() time.Time { return time.Now().UTC() },
		DisableForeignKeyConstraintWhenMigrating: true,
		TranslateError:                           true,
	})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(time.Hour)
	sqlDB.SetConnMaxIdleTime(10 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	if err := registerTenantCallbacks(gdb); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	global = gdb
	slog.Info("database connected", "driver", cfg.Driver)
	return gdb, nil
}

// SetGlobal 设置全局实例（测试用）。
func SetGlobal(g *gorm.DB) { global = g }

// Ready 数据库是否已初始化。
func Ready() bool { return global != nil }

// Close 关闭底层数据库连接池（服务优雅停机时调用）。
func Close() error {
	if global == nil {
		return nil
	}
	sqlDB, err := global.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// Raw 返回底层 *gorm.DB（仅供监控等系统级诊断使用，严禁业务代码绕过 From(ctx)）。
func Raw() *gorm.DB { return global }

// From 返回绑定了请求上下文的 *gorm.DB。所有数据库访问都应通过它进行，
// 以便自动租户过滤从 context 读取当前租户。
func From(ctx context.Context) *gorm.DB {
	return global.WithContext(ctx)
}

// Tx 在事务中执行 fn。
func Tx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return From(ctx).Transaction(fn)
}

func logLevel(s string) logger.LogLevel {
	switch strings.ToLower(s) {
	case "silent":
		return logger.Silent
	case "error":
		return logger.Error
	case "info":
		return logger.Info
	default:
		return logger.Warn
	}
}
