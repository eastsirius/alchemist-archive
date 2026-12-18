package backup

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSnapshotListDirAndGetFile(t *testing.T) {
	env := newTestEnv(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "aaa", base)
	writeTestFile(t, filepath.Join(env.dataDir, ".hidden"), "hh", base)
	writeTestFile(t, filepath.Join(env.dataDir, "sub", "b.txt"), "bbb", base)
	writeTestFile(t, filepath.Join(env.dataDir, "sub", "deep", "c.txt"), "ccc", base)
	res := env.runBackup(t)

	snap, err := OpenSnapshot(env.backupDir, res.VersionNo)
	if err != nil {
		t.Fatalf("打开快照失败: %v", err)
	}
	defer snap.Close()

	rootEntries, err := snap.ListDir("")
	if err != nil {
		t.Fatalf("列出根目录失败: %v", err)
	}
	if len(rootEntries) != 3 {
		t.Fatalf("根目录条目数 = %d, want 3: %+v", len(rootEntries), rootEntries)
	}
	if rootEntries[0].Type != "dir" || rootEntries[0].Name != "sub" {
		t.Fatalf("目录应排在前面: %+v", rootEntries)
	}
	if rootEntries[1].Type != "file" || rootEntries[1].Name != ".hidden" || rootEntries[2].Name != "a.txt" {
		t.Fatalf("文件排序错误: %+v", rootEntries)
	}

	subEntries, err := snap.ListDir("sub")
	if err != nil {
		t.Fatalf("列出子目录失败: %v", err)
	}
	if len(subEntries) != 2 || subEntries[0].Type != "dir" || subEntries[0].Name != "deep" ||
		subEntries[1].Type != "file" || subEntries[1].Name != "b.txt" || subEntries[1].Path != "sub/b.txt" {
		t.Fatalf("子目录列表错误: %+v", subEntries)
	}
	if subEntries[1].Size != 3 || subEntries[1].ContentVersion != 1 {
		t.Fatalf("文件条目属性错误: %+v", subEntries[1])
	}

	file, err := snap.GetFile("sub/deep/c.txt")
	if err != nil {
		t.Fatalf("查询文件失败: %v", err)
	}
	if file.RelPath != "sub/deep/c.txt" || file.Size != 3 || file.StoragePath != "sub/deep/c.txt" {
		t.Fatalf("文件记录错误: %+v", file)
	}
	if _, err := snap.GetFile("missing.txt"); err != ErrFileNotFound {
		t.Fatalf("不存在文件应返回 ErrFileNotFound，实际 %v", err)
	}
	empty, err := snap.ListDir("nope")
	if err != nil {
		t.Fatalf("列出不存在目录不应报错: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("不存在目录应为空: %+v", empty)
	}
}

func TestOpenSnapshotOldSchemaWithoutStoragePath(t *testing.T) {
	root := t.TempDir()
	backupDir := filepath.Join(root, "backup")
	versionDir := filepath.Join(backupDir, "1700000000000")
	if err := os.MkdirAll(filepath.Join(versionDir, SnapshotDirName), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	// 主备份数据库（新结构即可，只需版本记录）
	if err := InitRepo(backupDir); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	repo, err := OpenRepo(backupDir)
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}
	if err := repo.ApplyVersion(Version{
		VersionNo: 1, DirName: "1700000000000", BackupAtMs: 1700000000000,
		StartedAt: time.Now(), FinishedAt: time.Now(),
	}, nil, nil, LogInput{OpType: OpBackupCreate, Status: StatusSuccess, VersionNo: int64Ptr(1)}); err != nil {
		t.Fatalf("写入版本失败: %v", err)
	}
	_ = repo.Close()

	// 旧版快照数据库（files 表无 storage_path 列）
	db, err := sql.Open("sqlite", filepath.Join(versionDir, SnapshotDirName, BackupDBName))
	if err != nil {
		t.Fatalf("打开旧快照失败: %v", err)
	}
	if _, err := db.Exec(`
		CREATE TABLE files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			rel_path TEXT NOT NULL UNIQUE,
			size INTEGER NOT NULL,
			file_hash TEXT NOT NULL,
			birth_time_ns INTEGER NOT NULL DEFAULT 0,
			mtime_ns INTEGER NOT NULL,
			mode INTEGER NOT NULL DEFAULT 0,
			content_version INTEGER NOT NULL DEFAULT 0,
			created_at_ns INTEGER NOT NULL,
			updated_at_ns INTEGER NOT NULL
		);
		INSERT INTO files (rel_path, size, file_hash, mtime_ns, mode, content_version, created_at_ns, updated_at_ns)
		VALUES ('docs/a.txt', 3, 'hash', 123, 420, 1, 1, 1);`); err != nil {
		t.Fatalf("构造旧快照失败: %v", err)
	}
	_ = db.Close()

	snap, err := OpenSnapshot(backupDir, 1)
	if err != nil {
		t.Fatalf("打开旧快照失败: %v", err)
	}
	defer snap.Close()
	f, err := snap.GetFile("docs/a.txt")
	if err != nil {
		t.Fatalf("读取旧快照文件失败: %v", err)
	}
	if f.StoragePath != "docs/a.txt" {
		t.Fatalf("旧快照 storage_path 应回退为 rel_path，实际 %q", f.StoragePath)
	}
	entries, err := snap.ListDir("docs")
	if err != nil || len(entries) != 1 || entries[0].Name != "a.txt" {
		t.Fatalf("旧快照目录列表错误: entries=%+v err=%v", entries, err)
	}
}

func int64Ptr(v int64) *int64 { return &v }
