package backup

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

type testEnv struct {
	dataDir   string
	backupDir string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	root := t.TempDir()
	env := &testEnv{
		dataDir:   filepath.Join(root, "data"),
		backupDir: filepath.Join(root, "backup"),
	}
	if err := os.MkdirAll(env.dataDir, 0o755); err != nil {
		t.Fatalf("创建数据目录失败: %v", err)
	}
	if err := InitRepo(env.backupDir); err != nil {
		t.Fatalf("初始化备份数据库失败: %v", err)
	}
	return env
}

func (e *testEnv) runBackup(t *testing.T) *RunResult {
	t.Helper()
	res, err := Run(context.Background(), RunInput{
		ArchiveID:    1,
		ArchiveName:  "test",
		DataDir:      e.dataDir,
		BackupDir:    e.backupDir,
		OperatorID:   1,
		OperatorName: "admin",
	})
	if err != nil {
		t.Fatalf("执行备份失败: %v", err)
	}
	return res
}

func writeTestFile(t *testing.T, path, content string, mtime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatalf("设置文件时间失败: %v", err)
	}
}

func openRepo(t *testing.T, backupDir string) *Repo {
	t.Helper()
	repo, err := OpenRepo(backupDir)
	if err != nil {
		t.Fatalf("打开备份数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	return repo
}

func TestRunInitialAndUnchanged(t *testing.T) {
	env := newTestEnv(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "hello", base)
	writeTestFile(t, filepath.Join(env.dataDir, "sub", "b.txt"), "world", base)
	writeTestFile(t, filepath.Join(env.dataDir, ".hidden"), "secret", base)

	res := env.runBackup(t)
	if res.VersionNo != 1 {
		t.Fatalf("版本号 = %d, want 1", res.VersionNo)
	}
	if res.Stats.AddedCount != 3 || res.Stats.TotalFiles != 3 || res.Stats.TotalSize != 16 {
		t.Fatalf("首次备份统计错误: %+v", res.Stats)
	}
	if _, err := strconv.ParseInt(res.DirName, 10, 64); err != nil || len(res.DirName) < 13 {
		t.Fatalf("版本目录应为毫秒时间戳: %q", res.DirName)
	}
	for _, rel := range []string{"a.txt", "sub/b.txt", ".hidden"} {
		if _, err := os.Stat(filepath.Join(env.backupDir, res.DirName, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("版本目录缺少文件 %s: %v", rel, err)
		}
	}
	snapshot := filepath.Join(env.backupDir, res.DirName, SnapshotDirName, BackupDBName)
	verifySnapshot(t, snapshot, 1, 3)

	repo := openRepo(t, env.backupDir)
	files, err := repo.LoadFiles()
	if err != nil || len(files) != 3 {
		t.Fatalf("files 记录 = %d, err=%v", len(files), err)
	}
	for _, f := range files {
		if filepath.IsAbs(f.RelPath) {
			t.Fatalf("文件路径必须为相对路径: %s", f.RelPath)
		}
	}

	res2 := env.runBackup(t)
	if res2.VersionNo != 2 || res2.DirName <= res.DirName {
		t.Fatalf("第二次备份版本/目录异常: %+v", res2)
	}
	if res2.Stats.UnchangedCount != 3 || res2.Stats.AddedCount != 0 || res2.Stats.ModifiedCount != 0 {
		t.Fatalf("无变更备份统计错误: %+v", res2.Stats)
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, res2.DirName, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("未变更文件不应复制到新版本目录")
	}
	verifySnapshot(t, filepath.Join(env.backupDir, res2.DirName, SnapshotDirName, BackupDBName), 2, 3)
}

func verifySnapshot(t *testing.T, snapshotPath string, wantVersions, wantFiles int) {
	t.Helper()
	db, err := sql.Open("sqlite", snapshotPath)
	if err != nil {
		t.Fatalf("打开快照失败: %v", err)
	}
	defer db.Close()
	var versions, files int
	if err := db.QueryRow(`SELECT COUNT(*) FROM versions`).Scan(&versions); err != nil {
		t.Fatalf("查询快照版本失败: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM files`).Scan(&files); err != nil {
		t.Fatalf("查询快照文件失败: %v", err)
	}
	if versions != wantVersions || files != wantFiles {
		t.Fatalf("快照内容 versions=%d files=%d, want %d/%d", versions, files, wantVersions, wantFiles)
	}
}

func TestRunModifiedAddedDeleted(t *testing.T) {
	env := newTestEnv(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	writeTestFile(t, filepath.Join(env.dataDir, "modify.txt"), "aaaa", base)
	writeTestFile(t, filepath.Join(env.dataDir, "delete.txt"), "dddd", base)
	env.runBackup(t)

	// 同大小修改内容 + 修改时间变化 → hash 比对判定修改
	writeTestFile(t, filepath.Join(env.dataDir, "modify.txt"), "bbbb", base.Add(2*time.Second))
	writeTestFile(t, filepath.Join(env.dataDir, "add.txt"), "cccc", base)
	if err := os.Remove(filepath.Join(env.dataDir, "delete.txt")); err != nil {
		t.Fatalf("删除测试文件失败: %v", err)
	}
	res := env.runBackup(t)
	if res.Stats.ModifiedCount != 1 || res.Stats.AddedCount != 1 || res.Stats.DeletedCount != 1 {
		t.Fatalf("差异统计错误: %+v", res.Stats)
	}
	if data, err := os.ReadFile(filepath.Join(env.backupDir, res.DirName, "modify.txt")); err != nil || string(data) != "bbbb" {
		t.Fatalf("修改文件未正确备份: %q err=%v", string(data), err)
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, res.DirName, "add.txt")); err != nil {
		t.Fatalf("新增文件未备份: %v", err)
	}
	repo := openRepo(t, env.backupDir)
	changes, err := repo.ListChanges(2)
	if err != nil {
		t.Fatalf("查询变更记录失败: %v", err)
	}
	types := map[string]int{}
	for _, c := range changes {
		types[c.ChangeType]++
	}
	if types[ChangeModified] != 1 || types[ChangeAdded] != 1 || types[ChangeDeleted] != 1 {
		t.Fatalf("逐版本变更记录错误: %+v", changes)
	}
	files, _ := repo.LoadFiles()
	if len(files) != 2 {
		t.Fatalf("当前文件列表应为 2，实际 %d", len(files))
	}
}

func TestRunTimeChangeSameHashUnchanged(t *testing.T) {
	env := newTestEnv(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	path := filepath.Join(env.dataDir, "same.txt")
	writeTestFile(t, path, "content", base)
	env.runBackup(t)

	if err := os.Chtimes(path, base.Add(time.Hour), base.Add(time.Hour)); err != nil {
		t.Fatalf("修改时间失败: %v", err)
	}
	res := env.runBackup(t)
	if res.Stats.UnchangedCount != 1 || res.Stats.ModifiedCount != 0 {
		t.Fatalf("仅时间变化且 hash 一致应判为未变更: %+v", res.Stats)
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, res.DirName, "same.txt")); !os.IsNotExist(err) {
		t.Fatalf("未变更文件不应被复制")
	}
	repo := openRepo(t, env.backupDir)
	files, _ := repo.LoadFiles()
	if len(files) != 1 || files[0].MtimeNS != base.Add(time.Hour).UnixNano() {
		t.Fatalf("时间变化后应刷新文件属性: %+v", files)
	}
	changes, _ := repo.ListChanges(2)
	if len(changes) != 0 {
		t.Fatalf("未变更不应产生变更记录: %+v", changes)
	}
}

func TestRunRename(t *testing.T) {
	env := newTestEnv(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	writeTestFile(t, filepath.Join(env.dataDir, "old.txt"), "rename-me", base)
	env.runBackup(t)

	if err := os.Rename(
		filepath.Join(env.dataDir, "old.txt"),
		filepath.Join(env.dataDir, "new.txt"),
	); err != nil {
		t.Fatalf("重命名失败: %v", err)
	}
	res := env.runBackup(t)
	if res.Stats.RenamedCount != 1 || res.Stats.AddedCount != 0 || res.Stats.DeletedCount != 0 {
		t.Fatalf("重命名统计错误: %+v", res.Stats)
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, res.DirName, "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("重命名文件不应重复复制")
	}
	repo := openRepo(t, env.backupDir)
	changes, _ := repo.ListChanges(2)
	if len(changes) != 1 || changes[0].ChangeType != ChangeRenamed ||
		changes[0].OldPath != "old.txt" || changes[0].Path != "new.txt" ||
		changes[0].ContentVersion != 1 {
		t.Fatalf("重命名变更记录错误: %+v", changes)
	}
	files, _ := repo.LoadFiles()
	if len(files) != 1 || files[0].RelPath != "new.txt" || files[0].ContentVersion != 1 {
		t.Fatalf("重命名后文件记录错误: %+v", files)
	}
}

func TestRunPermissionChange(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不支持 Unix 权限位变更")
	}
	env := newTestEnv(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	path := filepath.Join(env.dataDir, "perm.txt")
	writeTestFile(t, path, "perm", base)
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatalf("设置权限失败: %v", err)
	}
	env.runBackup(t)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("修改权限失败: %v", err)
	}
	res := env.runBackup(t)
	if res.Stats.PermissionChangedCount != 1 || res.Stats.ModifiedCount != 0 {
		t.Fatalf("权限变更统计错误: %+v", res.Stats)
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, res.DirName, "perm.txt")); !os.IsNotExist(err) {
		t.Fatalf("仅权限变更不应复制文件")
	}
	repo := openRepo(t, env.backupDir)
	changes, _ := repo.ListChanges(2)
	if len(changes) != 1 || changes[0].ChangeType != ChangePermissionChanged ||
		changes[0].OldMode != 0o644 || changes[0].Mode != 0o600 || changes[0].ContentVersion != 1 {
		t.Fatalf("权限变更记录错误: %+v", changes)
	}
}

func TestRunFailureCleanupAndLog(t *testing.T) {
	env := newTestEnv(t)
	if err := os.RemoveAll(env.dataDir); err != nil {
		t.Fatalf("删除数据目录失败: %v", err)
	}
	_, err := Run(context.Background(), RunInput{
		ArchiveID: 1, ArchiveName: "test", DataDir: env.dataDir, BackupDir: env.backupDir,
		OperatorID: 1, OperatorName: "admin",
	})
	if err == nil {
		t.Fatal("数据目录不存在时备份应失败")
	}
	entries, _ := os.ReadDir(env.backupDir)
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".tmp" {
			t.Fatalf("失败后应清理暂存目录: %s", entry.Name())
		}
	}
	repo := openRepo(t, env.backupDir)
	latest, err := repo.LatestVersion()
	if err != nil || latest != nil {
		t.Fatalf("失败备份不应生成版本: %+v err=%v", latest, err)
	}
	logs, total, err := repo.ListOperations(1, 20)
	if err != nil || total != 1 || len(logs) != 1 || logs[0].Status != StatusFailed || logs[0].ErrorMessage == "" {
		t.Fatalf("应写入失败操作日志: total=%d logs=%+v err=%v", total, logs, err)
	}

	if err := os.MkdirAll(env.dataDir, 0o755); err != nil {
		t.Fatalf("重建数据目录失败: %v", err)
	}
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "ok", time.Now())
	res := env.runBackup(t)
	if res.VersionNo != 1 {
		t.Fatalf("失败备份不应消耗版本号: %d", res.VersionNo)
	}
}

func TestVersionDirNamingStrictlyIncreasing(t *testing.T) {
	env := newTestEnv(t)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "a", time.Now())
	r1 := env.runBackup(t)
	r2 := env.runBackup(t)
	r3 := env.runBackup(t)
	ts1, _ := strconv.ParseInt(r1.DirName, 10, 64)
	ts2, _ := strconv.ParseInt(r2.DirName, 10, 64)
	ts3, _ := strconv.ParseInt(r3.DirName, 10, 64)
	if !(ts1 < ts2 && ts2 < ts3) {
		t.Fatalf("版本目录时间戳应严格递增: %s, %s, %s", r1.DirName, r2.DirName, r3.DirName)
	}
}

func TestRecoverDir(t *testing.T) {
	env := newTestEnv(t)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "a", time.Now())
	env.runBackup(t)

	tmpDir := filepath.Join(env.backupDir, "9999999999999.tmp")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		t.Fatalf("创建残留目录失败: %v", err)
	}
	rollback := filepath.Join(env.backupDir, RollbackDBName)
	if err := copyRawFile(BackupDBPath(env.backupDir), rollback); err != nil {
		t.Fatalf("创建回滚副本失败: %v", err)
	}
	if err := RecoverDir(env.backupDir); err != nil {
		t.Fatalf("RecoverDir 失败: %v", err)
	}
	if _, err := os.Stat(tmpDir); !os.IsNotExist(err) {
		t.Fatal("残留暂存目录应被清理")
	}
	if _, err := os.Stat(rollback); !os.IsNotExist(err) {
		t.Fatal("回滚副本应被清理")
	}
	repo := openRepo(t, env.backupDir)
	latest, err := repo.LatestVersion()
	if err != nil || latest == nil || latest.VersionNo != 1 {
		t.Fatalf("恢复后备份数据库应可用: %+v err=%v", latest, err)
	}
}

func TestRunVersionDetailsAndStoragePath(t *testing.T) {
	env := newTestEnv(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "one", base)

	res1 := env.runBackup(t)
	repo := openRepo(t, env.backupDir)
	v1, err := repo.VersionByNo(1)
	if err != nil {
		t.Fatalf("读取版本 1 失败: %v", err)
	}
	if v1.TriggerType != TriggerManual || v1.OperatorID != 1 || v1.OperatorName != "admin" {
		t.Fatalf("版本触发信息错误: %+v", v1)
	}
	if v1.PhysicalFileCount != 1 || v1.PhysicalFileSize != 3 {
		t.Fatalf("版本 1 物理统计错误: %+v", v1)
	}
	files, _ := repo.LoadFiles()
	if len(files) != 1 || files[0].StoragePath != "a.txt" || files[0].ContentVersion != 1 {
		t.Fatalf("版本 1 文件存储路径错误: %+v", files)
	}

	// 重命名：不产生物理文件，storage_path 保持旧路径
	if err := os.Rename(filepath.Join(env.dataDir, "a.txt"), filepath.Join(env.dataDir, "b.txt")); err != nil {
		t.Fatalf("重命名失败: %v", err)
	}
	res2 := env.runBackup(t)
	v2, _ := repo.VersionByNo(2)
	if v2.PhysicalFileCount != 0 || v2.PhysicalFileSize != 0 {
		t.Fatalf("重命名版本不应产生物理文件: %+v", v2)
	}
	files, _ = repo.LoadFiles()
	if len(files) != 1 || files[0].RelPath != "b.txt" || files[0].StoragePath != "a.txt" || files[0].ContentVersion != 1 {
		t.Fatalf("重命名后应沿用旧存储路径与内容版本: %+v", files)
	}
	snap2, err := OpenSnapshot(env.backupDir, 2)
	if err != nil {
		t.Fatalf("打开快照 2 失败: %v", err)
	}
	sf, err := snap2.GetFile("b.txt")
	_ = snap2.Close()
	if err != nil || sf.StoragePath != "a.txt" || sf.ContentVersion != 1 {
		t.Fatalf("快照应记录重命名后的存储路径: %+v err=%v", sf, err)
	}

	// 修改内容：新版本产生 1 个物理文件，storage_path 更新为新路径
	writeTestFile(t, filepath.Join(env.dataDir, "b.txt"), "two", base.Add(3*time.Second))
	res3 := env.runBackup(t)
	v3, _ := repo.VersionByNo(3)
	if v3.PhysicalFileCount != 1 || v3.PhysicalFileSize != 3 {
		t.Fatalf("修改版本物理统计错误: %+v", v3)
	}
	files, _ = repo.LoadFiles()
	if len(files) != 1 || files[0].StoragePath != "b.txt" || files[0].ContentVersion != 3 {
		t.Fatalf("修改后存储路径/内容版本错误: %+v", files)
	}
	if res1.DirName == res2.DirName || res2.DirName == res3.DirName {
		t.Fatal("版本目录名应各不相同")
	}
}

func TestUpgradeRepoLegacyBackfill(t *testing.T) {
	root := t.TempDir()
	backupDir := filepath.Join(root, "backup")
	versionDir := filepath.Join(backupDir, "1700000000000")
	if err := os.MkdirAll(filepath.Join(versionDir, "sub"), 0o755); err != nil {
		t.Fatalf("创建版本目录失败: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(versionDir, ".archive"), 0o755); err != nil {
		t.Fatalf("创建快照目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(versionDir, "sub", "stored.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("写入物理文件失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(versionDir, ".archive", "archive.db"), []byte("snapshot"), 0o644); err != nil {
		t.Fatalf("写入快照占位失败: %v", err)
	}

	db, err := sql.Open("sqlite", BackupDBPath(backupDir))
	if err != nil {
		t.Fatalf("打开旧数据库失败: %v", err)
	}
	legacySQL := `
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE versions (
    version_no INTEGER PRIMARY KEY,
    dir_name TEXT NOT NULL UNIQUE,
    backup_at_ms INTEGER NOT NULL,
    started_at_ns INTEGER NOT NULL,
    finished_at_ns INTEGER NOT NULL,
    total_files INTEGER NOT NULL DEFAULT 0,
    total_size INTEGER NOT NULL DEFAULT 0,
    added_count INTEGER NOT NULL DEFAULT 0,
    modified_count INTEGER NOT NULL DEFAULT 0,
    deleted_count INTEGER NOT NULL DEFAULT 0,
    renamed_count INTEGER NOT NULL DEFAULT 0,
    permission_changed_count INTEGER NOT NULL DEFAULT 0,
    unchanged_count INTEGER NOT NULL DEFAULT 0
);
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
CREATE TABLE file_changes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    version_no INTEGER NOT NULL,
    change_type TEXT NOT NULL,
    path TEXT NOT NULL,
    old_path TEXT NOT NULL DEFAULT '',
    size INTEGER NOT NULL DEFAULT 0,
    file_hash TEXT NOT NULL DEFAULT '',
    content_version INTEGER NOT NULL DEFAULT 0,
    mode INTEGER NOT NULL DEFAULT 0,
    old_mode INTEGER NOT NULL DEFAULT 0,
    created_at_ns INTEGER NOT NULL
);
CREATE TABLE operation_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    op_type TEXT NOT NULL,
    version_no INTEGER,
    status TEXT NOT NULL,
    operator_id INTEGER NOT NULL DEFAULT 0,
    operator_name TEXT NOT NULL DEFAULT '',
    detail TEXT NOT NULL DEFAULT '{}',
    error_message TEXT NOT NULL DEFAULT '',
    created_at_ns INTEGER NOT NULL
);
INSERT INTO meta (key, value) VALUES ('schema_version', '1'), ('created_at', '2026-01-01T00:00:00Z');
INSERT INTO versions (version_no, dir_name, backup_at_ms, started_at_ns, finished_at_ns, total_files, total_size)
VALUES (1, '1700000000000', 1700000000000, 1, 2, 1, 5);
INSERT INTO files (rel_path, size, file_hash, mtime_ns, mode, content_version, created_at_ns, updated_at_ns)
VALUES ('sub/new.txt', 5, 'hash', 1, 420, 1, 1, 1);
INSERT INTO operation_logs (op_type, version_no, status, operator_id, operator_name, created_at_ns)
VALUES ('backup.create', 1, 'success', 7, 'alice', 2);
`
	if _, err := db.Exec(legacySQL); err != nil {
		t.Fatalf("构造旧数据库失败: %v", err)
	}
	_ = db.Close()

	if err := UpgradeRepo(backupDir); err != nil {
		t.Fatalf("升级失败: %v", err)
	}
	// 幂等
	if err := UpgradeRepo(backupDir); err != nil {
		t.Fatalf("重复升级失败: %v", err)
	}

	repo := openRepo(t, backupDir)
	v, err := repo.VersionByNo(1)
	if err != nil {
		t.Fatalf("读取升级后版本失败: %v", err)
	}
	if v.TriggerType != TriggerManual || v.OperatorID != 7 || v.OperatorName != "alice" {
		t.Fatalf("创建人/类型回填错误: %+v", v)
	}
	if v.PhysicalFileCount != 1 || v.PhysicalFileSize != 5 {
		t.Fatalf("物理统计回填错误（应排除 .archive）: %+v", v)
	}
	files, err := repo.LoadFiles()
	if err != nil || len(files) != 1 || files[0].StoragePath != "sub/new.txt" {
		t.Fatalf("storage_path 回填错误: %+v err=%v", files, err)
	}
	_ = repo.Close()

	raw, err := sql.Open("sqlite", BackupDBPath(backupDir))
	if err != nil {
		t.Fatalf("打开升级后数据库失败: %v", err)
	}
	defer raw.Close()
	var schemaVersion string
	if err := raw.QueryRow(`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&schemaVersion); err != nil {
		t.Fatalf("读取 schema_version 失败: %v", err)
	}
	if schemaVersion != SchemaVersion {
		t.Fatalf("schema_version = %q, want %q", schemaVersion, SchemaVersion)
	}
}
