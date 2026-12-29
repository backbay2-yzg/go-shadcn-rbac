package db

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestMigrationsParity 保证 postgres 与 mysql 两个迁移目录下的文件编号和名称一一对应。
func TestMigrationsParity(t *testing.T) {
	base := filepath.Join("..", "..", "..", "..", "..", "db", "migrations")
	pg := listSQL(t, filepath.Join(base, "postgres"))
	my := listSQL(t, filepath.Join(base, "mysql"))
	if len(pg) == 0 {
		t.Fatal("postgres migrations directory is empty")
	}
	if !slices.Equal(pg, my) {
		t.Fatalf("migrations mismatch:\n  postgres: %v\n  mysql:    %v", pg, my)
	}
}

func listSQL(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".sql" {
			out = append(out, e.Name())
		}
	}
	slices.Sort(out)
	return out
}
