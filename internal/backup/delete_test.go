package backup

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func runDelete(t *testing.T, backupDir string, versions []int64) (*DeleteResult, error) {
	t.Helper()
	return DeleteVersions(context.Background(), DeleteInput{
		BackupDir:    backupDir,
		Versions:     versions,
		OperatorID:   1,
		OperatorName: "admin",
	})
}

func mustDelete(t *testing.T, backupDir string, versions []int64) *DeleteResult {
	t.Helper()
	res, err := runDelete(t, backupDir, versions)
	if err != nil {
		t.Fatalf("删除版本失败: %v", err)
	}
	return res
}

func assertFileContent(t *testing.T, fullPath, want string) {
	t.Helper()
	data, err := os.ReadFile(fullPath)
	if err != nil {
		t.Fatalf("读取文件失败 %s: %v", fullPath, err)
	}
	if string(data) != want {
		t.Fatalf("文件 %s 内容 = %q, want %q", fullPath, string(data), want)
	}
}

func TestDeleteMiddleVersionMigratesCarriedContent(t *testing.T) {
	env := newTestEnv(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	writeTestFile(t, filepath.Join(env.dataDir, "docs", "a.txt"), "A1", base)
	writeTestFile(t, filepath.Join(env.dataDir, "docs", "move.txt"), "MOVE", base)
	writeTestFile(t, filepath.Join(env.dataDir, "docs", "keep.txt"), "KEEP", base)
	env.runBackup(t)

	// v2: 修改 a，重命名 move -> moved，keep 不变
	writeTestFile(t, filepath.Join(env.dataDir, "docs", "a.txt"), "A2-long", base.Add(time.Second))
	if err := os.Rename(
		filepath.Join(env.dataDir, "docs", "move.txt"),
		filepath.Join(env.dataDir, "docs", "moved.txt"),
	); err != nil {
		t.Fatalf("重命名失败: %v", err)
	}
	env.runBackup(t)

	// v3: 新增 extra，a 沿用 v2 内容
	writeTestFile(t, filepath.Join(env.dataDir, "docs", "extra.txt"), "EXTRA", base.Add(2*time.Second))
	env.runBackup(t)

	repo := openRepo(t, env.backupDir)
	v1, _ := repo.VersionByNo(1)
	v2, _ := repo.VersionByNo(2)
	v3, _ := repo.VersionByNo(3)

	res := mustDelete(t, env.backupDir, []int64{2})
	if len(res.DeletedVersions) != 1 || res.DeletedVersions[0] != 2 {
		t.Fatalf("删除结果版本错误: %+v", res)
	}
	if len(res.RemainingVersions) != 2 || res.RemainingVersions[0] != 1 || res.RemainingVersions[1] != 3 {
		t.Fatalf("剩余版本错误: %+v", res.RemainingVersions)
	}
	if res.AllDeleted || res.LatestRemaining == nil || res.LatestRemaining.VersionNo != 3 {
		t.Fatalf("最新剩余版本错误: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, v2.DirName)); !os.IsNotExist(err) {
		t.Fatal("被删版本目录应被移除")
	}
	if _, err := repo.VersionByNo(2); err != ErrVersionNotFound {
		t.Fatalf("版本 2 应不存在，实际 %v", err)
	}

	// 主数据库文件引用
	files, err := repo.LoadFiles()
	if err != nil {
		t.Fatalf("读取文件列表失败: %v", err)
	}
	byPath := map[string]FileRecord{}
	for _, f := range files {
		byPath[f.RelPath] = f
	}
	if len(files) != 4 {
		t.Fatalf("主文件列表数量 = %d, want 4", len(files))
	}
	if f := byPath["docs/a.txt"]; f.ContentVersion != 3 || f.StoragePath != ".carried/docs/a.txt" {
		t.Fatalf("a.txt 引用应迁移到版本 3: %+v", f)
	}
	if f := byPath["docs/moved.txt"]; f.ContentVersion != 1 || f.StoragePath != "docs/move.txt" {
		t.Fatalf("moved.txt 引用不应变化: %+v", f)
	}
	assertFileContent(t, filepath.Join(env.backupDir, v3.DirName, ".carried", "docs", "a.txt"), "A2-long")

	// 后继版本物理统计增加迁入文件
	v3After, _ := repo.VersionByNo(3)
	if v3After.PhysicalFileCount != 2 || v3After.PhysicalFileSize != 5+7 {
		t.Fatalf("版本 3 物理统计应包含迁入文件: %+v", v3After)
	}

	// 快照 3：版本 2 记录与变更已删除、引用已更新、物理统计已更新
	snap3, err := OpenSnapshot(env.backupDir, 3)
	if err != nil {
		t.Fatalf("打开快照 3 失败: %v", err)
	}
	sf, err := snap3.GetFile("docs/a.txt")
	if err != nil || sf.ContentVersion != 3 || sf.StoragePath != ".carried/docs/a.txt" {
		t.Fatalf("快照 3 文件引用错误: %+v err=%v", sf, err)
	}
	entries, err := snap3.ListDir("docs")
	_ = snap3.Close()
	if err != nil {
		t.Fatalf("快照 3 目录读取失败: %v", err)
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name] = true
	}
	if names[".carried"] {
		t.Fatalf("快照目录不应暴露物理存储的隐藏迁移目录: %+v", names)
	}
	for _, want := range []string{"a.txt", "moved.txt", "keep.txt", "extra.txt"} {
		if !names[want] {
			t.Fatalf("快照 3 缺少逻辑文件 %s: %+v", want, names)
		}
	}

	snap3DB, err := sql.Open("sqlite", filepath.Join(env.backupDir, v3.DirName, SnapshotDirName, BackupDBName))
	if err != nil {
		t.Fatalf("打开快照 3 数据库失败: %v", err)
	}
	var versionCount int
	var v3Count, v3Size int64
	if err := snap3DB.QueryRow(`SELECT COUNT(*) FROM versions WHERE version_no = 2`).Scan(&versionCount); err != nil || versionCount != 0 {
		t.Fatalf("快照 3 应移除版本 2 记录: count=%d err=%v", versionCount, err)
	}
	if err := snap3DB.QueryRow(`SELECT physical_file_count, physical_file_size FROM versions WHERE version_no = 3`).Scan(&v3Count, &v3Size); err != nil {
		t.Fatalf("查询快照 3 物理统计失败: %v", err)
	}
	if v3Count != 2 || v3Size != 12 {
		t.Fatalf("快照 3 物理统计 = %d/%d, want 2/12", v3Count, v3Size)
	}
	var changeCount int
	if err := snap3DB.QueryRow(`SELECT COUNT(*) FROM file_changes WHERE version_no = 2`).Scan(&changeCount); err != nil || changeCount != 0 {
		t.Fatalf("快照 3 应移除版本 2 变更记录: count=%d err=%v", changeCount, err)
	}
	_ = snap3DB.Close()

	// 更早快照 1 保持原样，快照内仍可读取内容
	snap1, err := OpenSnapshot(env.backupDir, 1)
	if err != nil {
		t.Fatalf("打开快照 1 失败: %v", err)
	}
	f1, err := snap1.GetFile("docs/a.txt")
	_ = snap1.Close()
	if err != nil || f1.ContentVersion != 1 || f1.StoragePath != "docs/a.txt" || f1.Size != 2 {
		t.Fatalf("快照 1 不应被修改: %+v err=%v", f1, err)
	}
	assertFileContent(t, filepath.Join(env.backupDir, v1.DirName, "docs", "a.txt"), "A1")

	// 删除前数据库备份：包含主库与版本 >= 2 的快照（v2、v3），不包含 v1
	backupDirs, _ := os.ReadDir(filepath.Join(env.backupDir, DeleteBackupDirName))
	if len(backupDirs) != 1 {
		t.Fatalf("应生成一个删除前数据库备份目录: %+v", backupDirs)
	}
	opDir := filepath.Join(env.backupDir, DeleteBackupDirName, backupDirs[0].Name())
	if _, err := os.Stat(filepath.Join(opDir, BackupDBName)); err != nil {
		t.Fatalf("缺少主数据库备份: %v", err)
	}
	for _, dirName := range []string{v2.DirName, v3.DirName} {
		if _, err := os.Stat(filepath.Join(opDir, dirName, SnapshotDirName, BackupDBName)); err != nil {
			t.Fatalf("缺少快照备份 %s: %v", dirName, err)
		}
	}
	if _, err := os.Stat(filepath.Join(opDir, v1.DirName)); !os.IsNotExist(err) {
		t.Fatal("未受影响的快照不应备份")
	}
	if _, err := os.Stat(filepath.Join(opDir, "manifest.json")); err != nil {
		t.Fatalf("缺少删除清单: %v", err)
	}

	// 操作日志
	logs, total, _ := repo.ListOperations(1, 10)
	if total < 4 || logs[0].OpType != OpBackupDelete || logs[0].Status != StatusSuccess || logs[0].ErrorMessage != "" {
		t.Fatalf("应记录删除成功日志: total=%d logs=%+v", total, logs)
	}
}

func TestDeleteLatestVersionRestoresPreviousState(t *testing.T) {
	env := newTestEnv(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "one", base)
	env.runBackup(t)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "two", base.Add(time.Second))
	writeTestFile(t, filepath.Join(env.dataDir, "b.txt"), "new", base.Add(time.Second))
	env.runBackup(t)

	repo := openRepo(t, env.backupDir)
	v2, _ := repo.VersionByNo(2)

	res := mustDelete(t, env.backupDir, []int64{2})
	if res.AllDeleted || len(res.RemainingVersions) != 1 || res.RemainingVersions[0] != 1 {
		t.Fatalf("删除最新版本结果错误: %+v", res)
	}
	if res.LatestRemaining == nil || res.LatestRemaining.VersionNo != 1 {
		t.Fatalf("最新剩余版本应为 1: %+v", res.LatestRemaining)
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, v2.DirName)); !os.IsNotExist(err) {
		t.Fatal("版本 2 目录应被移除")
	}
	files, _ := repo.LoadFiles()
	if len(files) != 1 || files[0].RelPath != "a.txt" || files[0].ContentVersion != 1 || files[0].StoragePath != "a.txt" || files[0].Size != 3 {
		t.Fatalf("主文件列表应回退到版本 1: %+v", files)
	}
	changes, _ := repo.ListChanges(2)
	if len(changes) != 0 {
		t.Fatalf("版本 2 变更记录应删除: %+v", changes)
	}
	raw, _ := sql.Open("sqlite", BackupDBPath(env.backupDir))
	var current string
	if err := raw.QueryRow(`SELECT value FROM meta WHERE key = 'current_version'`).Scan(&current); err != nil || current != "1" {
		t.Fatalf("current_version = %q, want 1 (err=%v)", current, err)
	}
	_ = raw.Close()

	// 删除后仍可继续备份，版本号从剩余最大版本 +1 恢复
	writeTestFile(t, filepath.Join(env.dataDir, "c.txt"), "third", base.Add(2*time.Second))
	resNext := env.runBackup(t)
	if resNext.VersionNo != 2 {
		t.Fatalf("下一次备份版本号 = %d, want 2", resNext.VersionNo)
	}
	snap2, err := OpenSnapshot(env.backupDir, 2)
	if err != nil {
		t.Fatalf("新版本快照不可用: %v", err)
	}
	_ = snap2.Close()
}

func TestDeleteMultipleVersionsSequential(t *testing.T) {
	env := newTestEnv(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "1", base)
	writeTestFile(t, filepath.Join(env.dataDir, "b.txt"), "1", base)
	env.runBackup(t)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "2", base.Add(time.Second))
	env.runBackup(t)
	writeTestFile(t, filepath.Join(env.dataDir, "b.txt"), "3", base.Add(2*time.Second))
	env.runBackup(t)
	writeTestFile(t, filepath.Join(env.dataDir, "c.txt"), "4", base.Add(3*time.Second))
	env.runBackup(t)

	repo := openRepo(t, env.backupDir)
	v2, _ := repo.VersionByNo(2)
	v3, _ := repo.VersionByNo(3)
	v4, _ := repo.VersionByNo(4)

	res := mustDelete(t, env.backupDir, []int64{2, 4})
	if len(res.DeletedVersions) != 2 || res.DeletedVersions[0] != 4 || res.DeletedVersions[1] != 2 {
		t.Fatalf("删除版本应按降序处理: %+v", res.DeletedVersions)
	}
	if len(res.RemainingVersions) != 2 || res.RemainingVersions[0] != 1 || res.RemainingVersions[1] != 3 {
		t.Fatalf("剩余版本错误: %+v", res.RemainingVersions)
	}
	remaining, _ := repo.AllVersions()
	if len(remaining) != 2 || remaining[0].VersionNo != 1 || remaining[1].VersionNo != 3 {
		t.Fatalf("剩余版本列表错误: %+v", remaining)
	}
	files, _ := repo.LoadFiles()
	byPath := map[string]FileRecord{}
	for _, f := range files {
		byPath[f.RelPath] = f
	}
	if len(files) != 2 {
		t.Fatalf("剩余文件列表应为 a,b: %+v", files)
	}
	if f := byPath["a.txt"]; f.ContentVersion != 3 || f.StoragePath != ".carried/a.txt" {
		t.Fatalf("a.txt 应迁移到版本 3: %+v", f)
	}
	if f := byPath["b.txt"]; f.ContentVersion != 3 || f.StoragePath != "b.txt" {
		t.Fatalf("b.txt 应指向版本 3: %+v", f)
	}
	assertFileContent(t, filepath.Join(env.backupDir, v3.DirName, ".carried", "a.txt"), "2")
	assertFileContent(t, filepath.Join(env.backupDir, v3.DirName, "b.txt"), "3")

	// 快照 3 版本记录仅剩 1、3，文件引用正确
	snap3, err := OpenSnapshot(env.backupDir, 3)
	if err != nil {
		t.Fatalf("打开快照 3 失败: %v", err)
	}
	sf, err := snap3.GetFile("a.txt")
	_ = snap3.Close()
	if err != nil || sf.ContentVersion != 3 || sf.StoragePath != ".carried/a.txt" {
		t.Fatalf("快照 3 a.txt 错误: %+v err=%v", sf, err)
	}
	snap3DB, _ := sql.Open("sqlite", filepath.Join(env.backupDir, v3.DirName, SnapshotDirName, BackupDBName))
	var count int
	_ = snap3DB.QueryRow(`SELECT COUNT(*) FROM versions`).Scan(&count)
	_ = snap3DB.Close()
	if count != 2 {
		t.Fatalf("快照 3 版本数 = %d, want 2", count)
	}

	if _, err := os.Stat(filepath.Join(env.backupDir, v2.DirName)); !os.IsNotExist(err) {
		t.Fatal("版本 2 目录应移除")
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, v4.DirName)); !os.IsNotExist(err) {
		t.Fatal("版本 4 目录应移除")
	}

	// 删除前备份应包含版本 >= 2 的快照（2、3、4）
	backupDirs, _ := os.ReadDir(filepath.Join(env.backupDir, DeleteBackupDirName))
	if len(backupDirs) != 1 {
		t.Fatalf("批量删除应只生成一个备份目录: %+v", backupDirs)
	}
	opDir := filepath.Join(env.backupDir, DeleteBackupDirName, backupDirs[0].Name())
	for _, dirName := range []string{v2.DirName, v3.DirName, v4.DirName} {
		if _, err := os.Stat(filepath.Join(opDir, dirName, SnapshotDirName, BackupDBName)); err != nil {
			t.Fatalf("缺少快照备份 %s: %v", dirName, err)
		}
	}
}

func TestDeleteAllVersions(t *testing.T) {
	env := newTestEnv(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "one", base)
	env.runBackup(t)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "two", base.Add(time.Second))
	env.runBackup(t)

	repo := openRepo(t, env.backupDir)
	v1, _ := repo.VersionByNo(1)
	v2, _ := repo.VersionByNo(2)
	_ = repo.Close()
	// 先生成一次普通删除备份历史，验证全删时会被清空
	if err := os.MkdirAll(filepath.Join(env.backupDir, DeleteBackupDirName, "old"), 0o755); err != nil {
		t.Fatalf("构造历史备份目录失败: %v", err)
	}

	res := mustDelete(t, env.backupDir, []int64{1, 2})
	repo = openRepo(t, env.backupDir)
	if !res.AllDeleted || len(res.RemainingVersions) != 0 {
		t.Fatalf("全删结果错误: %+v", res)
	}
	for _, dirName := range []string{v1.DirName, v2.DirName} {
		if _, err := os.Stat(filepath.Join(env.backupDir, dirName)); !os.IsNotExist(err) {
			t.Fatalf("版本目录 %s 应移除", dirName)
		}
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, DeleteBackupDirName)); !os.IsNotExist(err) {
		t.Fatal("删除全部版本后应清空 .db-backups")
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, DeleteStagingDirName)); !os.IsNotExist(err) {
		t.Fatal("删除全部版本后应清理暂存目录")
	}

	latest, err := repo.LatestVersion()
	if err != nil || latest != nil {
		t.Fatalf("清空后不应有版本: %+v err=%v", latest, err)
	}
	files, _ := repo.LoadFiles()
	if len(files) != 0 {
		t.Fatalf("清空后文件列表应为空: %+v", files)
	}
	changes, _ := repo.AllChanges()
	if len(changes) != 0 {
		t.Fatalf("清空后变更记录应为空: %+v", changes)
	}
	logs, total, _ := repo.ListOperations(1, 20)
	if total == 0 || logs[0].OpType != OpBackupDelete || logs[0].Status != StatusSuccess {
		t.Fatalf("应保留操作日志并记录删除成功: total=%d logs=%+v", total, logs)
	}
	raw, _ := sql.Open("sqlite", BackupDBPath(env.backupDir))
	var current string
	if err := raw.QueryRow(`SELECT value FROM meta WHERE key = 'current_version'`).Scan(&current); err != nil || current != "0" {
		t.Fatalf("current_version = %q, want 0 (err=%v)", current, err)
	}
	_ = raw.Close()

	// 全删后可重新备份并从版本 1 开始
	writeTestFile(t, filepath.Join(env.dataDir, "fresh.txt"), "fresh", base.Add(2*time.Second))
	resNext := env.runBackup(t)
	if resNext.VersionNo != 1 || resNext.Stats.AddedCount != 2 || resNext.Stats.TotalFiles != 2 {
		t.Fatalf("全删后重新备份结果错误: %+v", resNext)
	}
}

func TestDeleteFailureRollback(t *testing.T) {
	stages := []string{"after_backup", "after_move", "after_snapshot", "before_trash", "after_commit"}
	for _, stage := range stages {
		t.Run(stage, func(t *testing.T) {
			env := newTestEnv(t)
			base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "one", base)
			env.runBackup(t)
			writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "two", base.Add(time.Second))
			env.runBackup(t)

			repo := openRepo(t, env.backupDir)
			v1, _ := repo.VersionByNo(1)
			v2, _ := repo.VersionByNo(2)
			_ = repo.Close()

			deleteTestHook = func(s string) error {
				if s == stage {
					return fmt.Errorf("模拟失败: %s", s)
				}
				return nil
			}
			defer func() { deleteTestHook = nil }()

			if _, err := runDelete(t, env.backupDir, []int64{1}); err == nil {
				t.Fatalf("阶段 %s 应返回失败", stage)
			}
			deleteTestHook = nil
			repo = openRepo(t, env.backupDir)

			// 版本与文件目录恢复
			if _, err := os.Stat(filepath.Join(env.backupDir, v1.DirName)); err != nil {
				t.Fatalf("版本 1 目录应恢复: %v", err)
			}
			if _, err := os.Stat(filepath.Join(env.backupDir, v2.DirName)); err != nil {
				t.Fatalf("版本 2 目录应保留: %v", err)
			}
			assertFileContent(t, filepath.Join(env.backupDir, v1.DirName, "a.txt"), "one")
			if _, err := os.Stat(filepath.Join(env.backupDir, v2.DirName, ".carried")); !os.IsNotExist(err) {
				t.Fatal("回滚后不应残留 .carried 目录")
			}

			// 主数据库恢复
			versions, err := repo.AllVersions()
			if err != nil || len(versions) != 2 || versions[0].VersionNo != 1 || versions[1].VersionNo != 2 {
				t.Fatalf("回滚后主数据库版本错误: %+v err=%v", versions, err)
			}
			files, _ := repo.LoadFiles()
			byPath := map[string]FileRecord{}
			for _, f := range files {
				byPath[f.RelPath] = f
			}
			// 当前最新为版本 2 的修改内容 "two"，引用版本 2
			if f := byPath["a.txt"]; f.ContentVersion != 2 || f.StoragePath != "a.txt" || f.Size != 3 {
				t.Fatalf("回滚后主文件记录错误: %+v", f)
			}

			// 快照 2 恢复：版本 1 记录与引用仍在
			snap2, err := OpenSnapshot(env.backupDir, 2)
			if err != nil {
				t.Fatalf("回滚后快照 2 不可用: %v", err)
			}
			f2, err := snap2.GetFile("a.txt")
			_ = snap2.Close()
			if err != nil || f2.ContentVersion != 2 || f2.StoragePath != "a.txt" {
				t.Fatalf("回滚后快照 2 引用错误: %+v err=%v", f2, err)
			}
			snap2DB, _ := sql.Open("sqlite", filepath.Join(env.backupDir, v2.DirName, SnapshotDirName, BackupDBName))
			var v1Count int
			_ = snap2DB.QueryRow(`SELECT COUNT(*) FROM versions WHERE version_no = 1`).Scan(&v1Count)
			_ = snap2DB.Close()
			if v1Count != 1 {
				t.Fatalf("回滚后快照 2 应保留版本 1 记录: count=%d", v1Count)
			}

			// 失败日志
			logs, _, _ := repo.ListOperations(1, 5)
			if len(logs) == 0 || logs[0].OpType != OpBackupDelete || logs[0].Status != StatusFailed || logs[0].ErrorMessage == "" {
				t.Fatalf("应记录失败日志: %+v", logs)
			}

			// 暂存目录清理；备份目录保留
			if _, err := os.Stat(filepath.Join(env.backupDir, DeleteStagingDirName)); !os.IsNotExist(err) {
				t.Fatal("回滚后应清理暂存目录")
			}
			backupDirs, _ := os.ReadDir(filepath.Join(env.backupDir, DeleteBackupDirName))
			if len(backupDirs) == 0 {
				t.Fatal("失败后应保留删除前数据库备份")
			}
		})
	}
}

func TestRecoverDeleteStaging(t *testing.T) {
	env := newTestEnv(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "one", base)
	env.runBackup(t)
	writeTestFile(t, filepath.Join(env.dataDir, "a.txt"), "two", base.Add(time.Second))
	env.runBackup(t)

	repo := openRepo(t, env.backupDir)
	versions, _ := repo.AllVersions()
	v1, _ := repo.VersionByNo(1)

	opID := "1700000000000"
	opBackupDir := filepath.Join(env.backupDir, DeleteBackupDirName, opID)
	backed, err := backupDeleteDBs(repo, env.backupDir, opBackupDir, versions)
	if err != nil {
		t.Fatalf("构造数据库备份失败: %v", err)
	}
	stagingDir := filepath.Join(env.backupDir, DeleteStagingDirName, opID)
	trashDir := filepath.Join(stagingDir, "trash")
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		t.Fatalf("创建暂存目录失败: %v", err)
	}
	// 模拟已移动版本目录并修改主数据库
	if err := os.Rename(
		filepath.Join(env.backupDir, v1.DirName),
		filepath.Join(trashDir, v1.DirName),
	); err != nil {
		t.Fatalf("模拟移动版本目录失败: %v", err)
	}
	if _, err := repo.db.Exec(`DELETE FROM versions WHERE version_no = 1`); err != nil {
		t.Fatalf("模拟删除版本记录失败: %v", err)
	}
	journal := &deleteJournal{
		OpID:              opID,
		BackupDir:         env.backupDir,
		OperatorID:        1,
		OperatorName:      "admin",
		DeletedVersions:   []int64{1},
		BackedUpSnapshots: backed,
		Status:            "running",
		CreatedAt:         time.Now().UTC(),
	}
	if err := writeJSONFile(filepath.Join(stagingDir, "journal.json"), journal); err != nil {
		t.Fatalf("写入日志失败: %v", err)
	}
	_ = repo.Close()

	if err := RecoverDeleteStaging(env.backupDir); err != nil {
		t.Fatalf("恢复删除暂存失败: %v", err)
	}
	repo2 := openRepo(t, env.backupDir)
	versionsAfter, err := repo2.AllVersions()
	if err != nil || len(versionsAfter) != 2 {
		t.Fatalf("恢复后版本应为 2 个: %+v err=%v", versionsAfter, err)
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, v1.DirName, "a.txt")); err != nil {
		t.Fatalf("恢复后版本目录应还原: %v", err)
	}
	if _, err := os.Stat(filepath.Join(env.backupDir, DeleteStagingDirName)); !os.IsNotExist(err) {
		t.Fatal("恢复后暂存目录应清理")
	}
	logs, _, _ := repo2.ListOperations(1, 5)
	if len(logs) == 0 || logs[0].OpType != OpBackupDelete || logs[0].Status != StatusFailed {
		t.Fatalf("恢复后应写入失败日志: %+v", logs)
	}
}
