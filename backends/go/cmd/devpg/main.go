// Command devpg 启动本地开发用的内嵌 PostgreSQL（默认 127.0.0.1:5432，库 rbac，账号 postgres/postgres）。
// 数据持久化在用户目录下的 .rbac-dev-pg，与 backends/go/config.yaml 开箱匹配。
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
)

func main() {
	port := flag.Uint("port", 5432, "PostgreSQL 监听端口")
	dbName := flag.String("db", "rbac", "数据库名称")
	flag.Parse()

	home, err := os.UserHomeDir()
	if err != nil {
		home = os.TempDir()
	}
	base := filepath.Join(home, ".rbac-dev-pg")
	cfg := embeddedpostgres.DefaultConfig().
		Port(uint32(*port)).
		Database(*dbName).
		Username("postgres").
		Password("postgres").
		RuntimePath(filepath.Join(base, "runtime")).
		DataPath(filepath.Join(base, "data")).
		StartTimeout(60 * time.Second).
		Logger(os.Stdout)
	if repo := os.Getenv("RBAC_PG_REPO"); repo != "" {
		cfg = cfg.BinaryRepositoryURL(repo)
	} else {
		cfg = cfg.BinaryRepositoryURL("https://maven.aliyun.com/repository/public")
	}

	pg := embeddedpostgres.NewDatabase(cfg)
	if err := pg.Start(); err != nil {
		log.Fatalf("start postgres: %v", err)
	}
	fmt.Printf("PostgreSQL ready: host=127.0.0.1 port=%d user=postgres password=postgres dbname=%s\n", *port, *dbName)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	_ = pg.Stop()
}
