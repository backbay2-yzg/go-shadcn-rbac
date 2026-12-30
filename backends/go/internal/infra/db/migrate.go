package db

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"rbac/server/internal/config"
)

// NewMigrator 基于 db/migrations/<driver>/ 目录创建迁移器。
// 使用 os.DirFS 读取目录，避免 file:// URL 对非 ASCII 路径的兼容问题。
func NewMigrator(cfg config.DatabaseConfig) (*migrate.Migrate, func(), error) {
	dir := filepath.Join(cfg.MigrationsDir, cfg.Driver)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, nil, fmt.Errorf("migrations dir not found: %s", dir)
	}
	src, err := iofs.New(os.DirFS(dir), ".")
	if err != nil {
		return nil, nil, err
	}

	var (
		driverName string
		dsn        = cfg.DSN
	)
	switch cfg.Driver {
	case "postgres":
		driverName = "pgx"
	case "mysql":
		driverName = "mysql"
		dsn = ensureMySQLParam(dsn, "multiStatements", "true")
	}
	sqlDB, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, nil, err
	}

	var drv database.Driver
	switch cfg.Driver {
	case "postgres":
		drv, err = migratepgx.WithInstance(sqlDB, &migratepgx.Config{})
	case "mysql":
		drv, err = migratemysql.WithInstance(sqlDB, &migratemysql.Config{})
	}
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, err
	}

	m, err := migrate.NewWithInstance("iofs", src, cfg.Driver, drv)
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, err
	}
	closeFn := func() {
		_, _ = m.Close()
	}
	return m, closeFn, nil
}

// MigrateUp 执行全部未执行的迁移。
func MigrateUp(cfg config.DatabaseConfig) error {
	m, closeFn, err := NewMigrator(cfg)
	if err != nil {
		return err
	}
	defer closeFn()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	v, dirty, _ := m.Version()
	slog.Info("migrations applied", "version", v, "dirty", dirty)
	return nil
}

func ensureMySQLParam(dsn, key, val string) string {
	tail := dsn
	if slash := strings.LastIndex(dsn, "/"); slash >= 0 {
		tail = dsn[slash+1:]
	}
	if qIdx := strings.Index(tail, "?"); qIdx >= 0 {
		for _, part := range strings.Split(tail[qIdx+1:], "&") {
			if k, _, ok := strings.Cut(part, "="); ok && k == key {
				return dsn
			}
		}
		return dsn + "&" + key + "=" + val
	}
	return dsn + "?" + key + "=" + val
}
