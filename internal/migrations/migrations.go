package migrations

import (
	"database/sql"
	"embed"
	"fmt"

	"github.com/pressly/goose/v3"

	"gitee.com/eastsirius/alchemist-archive/internal/config"

	// 数据库驱动（database/sql 层，供 goose 使用）
	_ "github.com/glebarez/go-sqlite"
)

//go:embed sqlite/*.sql
var migrationFS embed.FS

// Run 执行全部 SQLite 迁移。
func Run(cfg config.Config) error {
	db, err := sql.Open("sqlite", cfg.DBPath)
	if err != nil {
		return fmt.Errorf("打开迁移数据库失败: %w", err)
	}
	defer db.Close()

	goose.SetBaseFS(migrationFS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return fmt.Errorf("设置迁移方言失败: %w", err)
	}
	if err := goose.Up(db, "sqlite"); err != nil {
		return fmt.Errorf("执行数据库迁移失败: %w", err)
	}
	return nil
}
