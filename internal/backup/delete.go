package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// DeleteBackupDirName 是删除前数据库文件备份的隐藏目录名。
	DeleteBackupDirName = ".db-backups"
	// DeleteStagingDirName 是版本删除暂存目录名。
	DeleteStagingDirName = ".delete-staging"
)

// DeleteInput 是删除备份版本所需的参数。
type DeleteInput struct {
	BackupDir    string
	Versions     []int64
	OperatorID   int64
	OperatorName string
	TriggerType  string
	TaskID       int64
	TaskName     string
	TaskRunID    int64
}

// DeleteResult 是版本删除的结果。
type DeleteResult struct {
	DeletedVersions   []int64  `json:"deleted_versions"`
	RemainingVersions []int64  `json:"remaining_versions"`
	AllDeleted        bool     `json:"all_deleted"`
	DBBackupPath      string   `json:"db_backup_path"`
	LatestRemaining   *Version `json:"-"`
}

type deleteFileMove struct {
	SourceDirName     string `json:"source_dir_name"`
	SourceStoragePath string `json:"source_storage_path"`
	DestDirName       string `json:"dest_dir_name"`
	DestStoragePath   string `json:"dest_storage_path"`
	Size              int64  `json:"size"`
}

type deleteJournal struct {
	OpID              string           `json:"op_id"`
	BackupDir         string           `json:"backup_dir"`
	OperatorID        int64            `json:"operator_id"`
	OperatorName      string           `json:"operator_name"`
	TriggerType       string           `json:"trigger_type"`
	TaskID            int64            `json:"task_id"`
	TaskName          string           `json:"task_name"`
	TaskRunID         int64            `json:"task_run_id"`
	DeletedVersions   []int64          `json:"deleted_versions"`
	AllDeleted        bool             `json:"all_deleted"`
	BackedUpSnapshots []string         `json:"backed_up_snapshots"`
	FileMoves         []deleteFileMove `json:"file_moves"`
	Status            string           `json:"status"`
	CreatedAt         time.Time        `json:"created_at"`
}

type deleteManifest struct {
	OpID              string    `json:"op_id"`
	DeletedVersions   []int64   `json:"deleted_versions"`
	AllDeleted        bool      `json:"all_deleted"`
	BackedUpSnapshots []string  `json:"backed_up_snapshots"`
	OperatorID        int64     `json:"operator_id"`
	OperatorName      string    `json:"operator_name"`
	CreatedAt         time.Time `json:"created_at"`
	Status            string    `json:"status"`
}

// deleteTestHook 仅用于测试注入失败场景。
var deleteTestHook func(stage string) error

func callDeleteHook(stage string) error {
	if deleteTestHook != nil {
		return deleteTestHook(stage)
	}
	return nil
}

func writeJSONFile(filePath string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp := filePath + ".writing"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, filePath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func cleanupDeleteStaging(backupDir, stagingDir string) {
	_ = os.RemoveAll(stagingDir)
	_ = os.Remove(filepath.Join(backupDir, DeleteStagingDirName))
}

func writeJournal(stagingDir string, journal *deleteJournal) {
	_ = writeJSONFile(filepath.Join(stagingDir, "journal.json"), journal)
}

func writeManifest(opBackupDir string, manifest deleteManifest) {
	_ = writeJSONFile(filepath.Join(opBackupDir, "manifest.json"), manifest)
}

func uniqueOpID(backupDir string) string {
	ts := time.Now().UnixMilli()
	for {
		id := strconv.FormatInt(ts, 10)
		_, err1 := os.Stat(filepath.Join(backupDir, DeleteBackupDirName, id))
		_, err2 := os.Stat(filepath.Join(backupDir, DeleteStagingDirName, id))
		if os.IsNotExist(err1) && os.IsNotExist(err2) {
			return id
		}
		ts++
	}
}

// DeleteVersions 删除一个或多个备份版本。内部逐个版本删除，全部删除时执行特殊处理。
// 失败时自动回滚数据库、物理文件与版本目录。
func DeleteVersions(ctx context.Context, in DeleteInput) (*DeleteResult, error) {
	if len(in.Versions) == 0 {
		return nil, errors.New("未指定要删除的版本")
	}

	repo, err := OpenRepo(in.BackupDir)
	if err != nil {
		return nil, err
	}
	repoClosed := false
	closeRepo := func() {
		if !repoClosed && repo != nil {
			_ = repo.Close()
			repoClosed = true
		}
	}
	defer closeRepo()

	if err := repo.EnsureUpgraded(); err != nil {
		return nil, err
	}
	allVersions, err := repo.AllVersions()
	if err != nil {
		return nil, err
	}
	if len(allVersions) == 0 {
		return nil, ErrVersionNotFound
	}

	existing := make(map[int64]bool, len(allVersions))
	for _, v := range allVersions {
		existing[v.VersionNo] = true
	}
	requestedSet := make(map[int64]bool, len(in.Versions))
	for _, v := range in.Versions {
		if v <= 0 || !existing[v] {
			return nil, ErrVersionNotFound
		}
		requestedSet[v] = true
	}
	requested := make([]int64, 0, len(requestedSet))
	for v := range requestedSet {
		requested = append(requested, v)
	}
	sort.Slice(requested, func(i, j int) bool { return requested[i] > requested[j] })
	allDeleted := len(requested) == len(allVersions)

	minDeleted := requested[len(requested)-1]
	affected := make([]Version, 0)
	for _, v := range allVersions {
		if v.VersionNo >= minDeleted {
			affected = append(affected, v)
		}
	}

	opID := uniqueOpID(in.BackupDir)
	opBackupDir := filepath.Join(in.BackupDir, DeleteBackupDirName, opID)
	stagingDir := filepath.Join(in.BackupDir, DeleteStagingDirName, opID)
	trashDir := filepath.Join(stagingDir, "trash")

	backedSnapshots, err := backupDeleteDBs(repo, in.BackupDir, opBackupDir, affected)
	if err != nil {
		_ = os.RemoveAll(opBackupDir)
		return nil, err
	}
	now := time.Now().UTC()
	manifest := deleteManifest{
		OpID:              opID,
		DeletedVersions:   requested,
		AllDeleted:        allDeleted,
		BackedUpSnapshots: backedSnapshots,
		OperatorID:        in.OperatorID,
		OperatorName:      in.OperatorName,
		CreatedAt:         now,
		Status:            "running",
	}
	writeManifest(opBackupDir, manifest)

	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		_ = os.RemoveAll(opBackupDir)
		return nil, fmt.Errorf("创建删除暂存目录失败: %w", err)
	}
	journal := &deleteJournal{
		OpID:              opID,
		BackupDir:         in.BackupDir,
		OperatorID:        in.OperatorID,
		OperatorName:      in.OperatorName,
		TriggerType:       in.TriggerType,
		TaskID:            in.TaskID,
		TaskName:          in.TaskName,
		TaskRunID:         in.TaskRunID,
		DeletedVersions:   requested,
		AllDeleted:        allDeleted,
		BackedUpSnapshots: backedSnapshots,
		Status:            "running",
		CreatedAt:         now,
	}
	writeJournal(stagingDir, journal)

	fail := func(cause error) (*DeleteResult, error) {
		closeRepo()
		_ = rollbackDelete(in.BackupDir, stagingDir, opBackupDir, journal, cause)
		cleanupDeleteStaging(in.BackupDir, stagingDir)
		return nil, cause
	}

	if err := callDeleteHook("after_backup"); err != nil {
		return fail(err)
	}

	if allDeleted {
		if err := deleteAll(ctx, repo, in.BackupDir, journal, stagingDir, trashDir); err != nil {
			return fail(err)
		}
		if err := callDeleteHook("after_commit"); err != nil {
			return fail(err)
		}
		journal.Status = "completed"
		writeJournal(stagingDir, journal)
		cleanupDeleteStaging(in.BackupDir, stagingDir)
		// 全部版本删除成功后清空所有删除数据库备份。
		_ = os.RemoveAll(filepath.Join(in.BackupDir, DeleteBackupDirName))
		closeRepo()
		return &DeleteResult{
			DeletedVersions:   requested,
			RemainingVersions: []int64{},
			AllDeleted:        true,
			DBBackupPath:      opBackupDir,
		}, nil
	}

	for _, versionNo := range requested {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		if err := deleteSingle(ctx, repo, in.BackupDir, versionNo, journal, stagingDir, trashDir); err != nil {
			return fail(err)
		}
	}

	remainingVersions, err := repo.AllVersions()
	if err != nil {
		return fail(err)
	}
	remainingNos := make([]int64, 0, len(remainingVersions))
	for _, v := range remainingVersions {
		remainingNos = append(remainingNos, v.VersionNo)
	}
	detail := addOperationMeta(map[string]any{
		"deleted_versions":   requested,
		"remaining_versions": remainingNos,
		"all_deleted":        false,
		"db_backup_path":     opBackupDir,
	}, in.TriggerType, in.TaskID, in.TaskName, in.TaskRunID)
	opLog := LogInput{
		OpType:       OpBackupDelete,
		Status:       StatusSuccess,
		OperatorID:   in.OperatorID,
		OperatorName: in.OperatorName,
		Detail:       detail,
		CreatedAt:    time.Now().UTC(),
	}
	if len(requested) == 1 {
		v := requested[0]
		opLog.VersionNo = &v
	}
	if err := repo.AppendOperationLog(opLog); err != nil {
		return fail(err)
	}
	if err := callDeleteHook("after_commit"); err != nil {
		return fail(err)
	}

	var latest *Version
	if len(remainingVersions) > 0 {
		v := remainingVersions[len(remainingVersions)-1]
		latest = &v
	}

	journal.Status = "completed"
	writeJournal(stagingDir, journal)
	manifest.Status = "success"
	writeManifest(opBackupDir, manifest)
	cleanupDeleteStaging(in.BackupDir, stagingDir)
	closeRepo()
	return &DeleteResult{
		DeletedVersions:   requested,
		RemainingVersions: remainingNos,
		AllDeleted:        false,
		DBBackupPath:      opBackupDir,
		LatestRemaining:   latest,
	}, nil
}

func backupDeleteDBs(repo *Repo, backupDir, opBackupDir string, affected []Version) ([]string, error) {
	if err := os.MkdirAll(opBackupDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建删除前数据库备份目录失败: %w", err)
	}
	if err := repo.SnapshotTo(filepath.Join(opBackupDir, BackupDBName)); err != nil {
		return nil, fmt.Errorf("备份主备份数据库失败: %w", err)
	}
	names := make([]string, 0, len(affected))
	for _, v := range affected {
		src := filepath.Join(backupDir, v.DirName, SnapshotDirName, BackupDBName)
		dst := filepath.Join(opBackupDir, v.DirName, SnapshotDirName, BackupDBName)
		if _, err := os.Stat(src); err != nil {
			return nil, fmt.Errorf("版本快照数据库缺失 %s: %w", v.DirName, err)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err := copyRawFile(src, dst); err != nil {
			return nil, fmt.Errorf("备份版本快照数据库失败 %s: %w", v.DirName, err)
		}
		names = append(names, v.DirName)
	}
	return names, nil
}

func deleteAll(ctx context.Context, repo *Repo, backupDir string, journal *deleteJournal, stagingDir, trashDir string) error {
	versions, err := repo.AllVersions()
	if err != nil {
		return err
	}
	for _, v := range versions {
		if err := ctx.Err(); err != nil {
			return err
		}
		src := filepath.Join(backupDir, v.DirName)
		dst := filepath.Join(trashDir, v.DirName)
		if err := os.Rename(src, dst); err != nil {
			return fmt.Errorf("暂存版本目录失败 %s: %w", v.DirName, err)
		}
	}
	if err := callDeleteHook("after_move"); err != nil {
		return err
	}
	detail := addOperationMeta(map[string]any{
		"deleted_versions":   journal.DeletedVersions,
		"remaining_versions": []int64{},
		"all_deleted":        true,
		"db_backup_path":     filepath.Join(backupDir, DeleteBackupDirName, journal.OpID),
	}, journal.TriggerType, journal.TaskID, journal.TaskName, journal.TaskRunID)
	return repo.ResetAllVersions(LogInput{
		OpType:       OpBackupDelete,
		Status:       StatusSuccess,
		OperatorID:   journal.OperatorID,
		OperatorName: journal.OperatorName,
		Detail:       detail,
		CreatedAt:    time.Now().UTC(),
	})
}

func deleteSingle(ctx context.Context, repo *Repo, backupDir string, versionNo int64, journal *deleteJournal, stagingDir, trashDir string) error {
	versions, err := repo.AllVersions()
	if err != nil {
		return err
	}
	var target *Version
	remaining := make([]Version, 0, len(versions))
	for i := range versions {
		if versions[i].VersionNo == versionNo {
			v := versions[i]
			target = &v
		} else {
			remaining = append(remaining, versions[i])
		}
	}
	if target == nil {
		return ErrVersionNotFound
	}
	if len(remaining) == 0 {
		return deleteAll(ctx, repo, backupDir, journal, stagingDir, trashDir)
	}

	// 查找最近的更晚剩余版本作为迁入目标。
	var dest *Version
	for i := range remaining {
		if remaining[i].VersionNo > versionNo {
			if dest == nil || remaining[i].VersionNo < dest.VersionNo {
				v := remaining[i]
				dest = &v
			}
		}
	}

	if dest != nil {
		refs := make(map[string]int64)
		mainFiles, err := repo.LoadFiles()
		if err != nil {
			return err
		}
		for _, f := range mainFiles {
			if f.ContentVersion != versionNo {
				continue
			}
			sp := f.StoragePath
			if sp == "" {
				sp = f.RelPath
			}
			if err := addCarryRef(refs, backupDir, target.DirName, sp); err != nil {
				return err
			}
		}
		for _, v := range remaining {
			if v.VersionNo <= versionNo {
				continue
			}
			snap, err := OpenSnapshot(backupDir, v.VersionNo)
			if err != nil {
				return err
			}
			files, err := snap.FilesByContentVersion(versionNo)
			_ = snap.Close()
			if err != nil {
				return err
			}
			for _, f := range files {
				sp := f.StoragePath
				if sp == "" {
					sp = f.RelPath
				}
				if err := addCarryRef(refs, backupDir, target.DirName, sp); err != nil {
					return err
				}
			}
		}

		destDir := filepath.Join(backupDir, dest.DirName)
		storageMap := make(map[string]string, len(refs))
		used := make(map[string]bool, len(refs))
		oldPaths := make([]string, 0, len(refs))
		for sp := range refs {
			oldPaths = append(oldPaths, sp)
		}
		sort.Strings(oldPaths)

		var carriedCount, carriedSize int64
		for _, oldPath := range oldPaths {
			if err := ctx.Err(); err != nil {
				return err
			}
			newPath, err := uniqueCarriedPath(destDir, oldPath, used)
			if err != nil {
				return err
			}
			srcFull, err := safeVersionFile(backupDir, target.DirName, oldPath)
			if err != nil {
				return err
			}
			dstFull := filepath.Join(destDir, filepath.FromSlash(newPath))
			if err := os.MkdirAll(filepath.Dir(dstFull), 0o755); err != nil {
				return fmt.Errorf("创建迁移目录失败: %w", err)
			}
			if err := os.Rename(srcFull, dstFull); err != nil {
				return fmt.Errorf("迁移物理文件失败 %s: %w", oldPath, err)
			}
			used[newPath] = true
			storageMap[oldPath] = newPath
			size := refs[oldPath]
			journal.FileMoves = append(journal.FileMoves, deleteFileMove{
				SourceDirName:     target.DirName,
				SourceStoragePath: oldPath,
				DestDirName:       dest.DirName,
				DestStoragePath:   newPath,
				Size:              size,
			})
			writeJournal(stagingDir, journal)
			carriedCount++
			carriedSize += size
		}
		if err := callDeleteHook("after_move"); err != nil {
			return err
		}

		for _, v := range remaining {
			if v.VersionNo <= versionNo {
				continue
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			snap, err := openSnapshotForUpdate(backupDir, v.VersionNo)
			if err != nil {
				return err
			}
			applyErr := snap.ApplyDeletion(versionNo, storageMap, dest.VersionNo, carriedCount, carriedSize)
			closeErr := snap.Close()
			if applyErr != nil {
				return applyErr
			}
			if closeErr != nil {
				return closeErr
			}
			if err := callDeleteHook("after_snapshot"); err != nil {
				return err
			}
		}

		if err := repo.DeleteVersionAndUpdate(versionNo, storageMap, dest.VersionNo, carriedCount, carriedSize); err != nil {
			return err
		}
	} else {
		// 删除最新版本：主数据库文件列表回退到新的最新版本。
		newLatest := remaining[len(remaining)-1]
		snap, err := OpenSnapshot(backupDir, newLatest.VersionNo)
		if err != nil {
			return err
		}
		files, err := snap.ListFiles()
		_ = snap.Close()
		if err != nil {
			return err
		}
		if err := repo.DeleteLatestVersionAndRestore(versionNo, files, newLatest.VersionNo); err != nil {
			return err
		}
	}

	if err := callDeleteHook("before_trash"); err != nil {
		return err
	}
	srcDir := filepath.Join(backupDir, target.DirName)
	dstTrash := filepath.Join(trashDir, target.DirName)
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		return err
	}
	if err := os.Rename(srcDir, dstTrash); err != nil {
		return fmt.Errorf("暂存待删版本目录失败 %s: %w", target.DirName, err)
	}
	return nil
}

func addCarryRef(refs map[string]int64, backupDir, dirName, storagePath string) error {
	full, err := safeVersionFile(backupDir, dirName, storagePath)
	if err != nil {
		return err
	}
	info, err := os.Lstat(full)
	if err != nil {
		return fmt.Errorf("物理文件缺失 %s: %w", storagePath, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("物理存储路径不是普通文件: %s", storagePath)
	}
	if existing, ok := refs[storagePath]; ok && existing != info.Size() {
		return fmt.Errorf("物理文件引用大小不一致: %s", storagePath)
	}
	refs[storagePath] = info.Size()
	return nil
}

func safeVersionFile(backupDir, dirName, relPath string) (string, error) {
	if relPath == "" || strings.Contains(relPath, `\`) || strings.ContainsRune(relPath, 0) {
		return "", fmt.Errorf("非法的物理存储路径: %q", relPath)
	}
	trimmed := strings.Trim(relPath, "/")
	if trimmed == "" {
		return "", fmt.Errorf("非法的物理存储路径: %q", relPath)
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("非法的物理存储路径: %q", relPath)
		}
	}
	versionDir := filepath.Join(backupDir, dirName)
	full := filepath.Join(versionDir, filepath.FromSlash(trimmed))
	rel, err := filepath.Rel(versionDir, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("物理存储路径越界: %q", relPath)
	}
	return full, nil
}

func uniqueCarriedPath(destDir, oldStorage string, used map[string]bool) (string, error) {
	base := path.Join(".carried", oldStorage)
	if strings.HasPrefix(oldStorage, ".carried/") {
		base = oldStorage
	}
	candidate := base
	for n := 1; ; n++ {
		if !used[candidate] {
			full := filepath.Join(destDir, filepath.FromSlash(candidate))
			if _, err := os.Lstat(full); os.IsNotExist(err) {
				return candidate, nil
			} else if err != nil && !os.IsNotExist(err) {
				return "", err
			}
		}
		if n > 10000 {
			return "", fmt.Errorf("无法生成不冲突的迁入路径: %s", oldStorage)
		}
		ext := path.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		candidate = fmt.Sprintf("%s.%d%s", stem, n, ext)
	}
}

// rollbackDelete 使用删除前数据库备份与暂存日志恢复全部变更。
func rollbackDelete(backupDir, stagingDir, opBackupDir string, journal *deleteJournal, cause error) error {
	var firstErr error
	recordErr := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	// 1. 恢复被移到暂存区的版本目录。
	trashDir := filepath.Join(stagingDir, "trash")
	if entries, err := os.ReadDir(trashDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			src := filepath.Join(trashDir, entry.Name())
			dst := filepath.Join(backupDir, entry.Name())
			if _, statErr := os.Stat(dst); statErr == nil {
				continue
			}
			recordErr(os.Rename(src, dst))
		}
	}

	// 2. 将迁出的物理文件移回原版本目录。
	for i := len(journal.FileMoves) - 1; i >= 0; i-- {
		move := journal.FileMoves[i]
		src := filepath.Join(backupDir, move.DestDirName, filepath.FromSlash(move.DestStoragePath))
		dst := filepath.Join(backupDir, move.SourceDirName, filepath.FromSlash(move.SourceStoragePath))
		recordErr(os.MkdirAll(filepath.Dir(dst), 0o755))
		if err := os.Rename(src, dst); err != nil {
			recordErr(err)
		}
		removeEmptyCarriedDirs(filepath.Join(backupDir, move.DestDirName), filepath.Dir(src))
	}

	// 3. 恢复主数据库与受影响快照数据库。
	if err := restoreFile(filepath.Join(opBackupDir, BackupDBName), BackupDBPath(backupDir)); err != nil {
		recordErr(fmt.Errorf("恢复主备份数据库失败: %w", err))
	}
	for _, dirName := range journal.BackedUpSnapshots {
		src := filepath.Join(opBackupDir, dirName, SnapshotDirName, BackupDBName)
		dst := filepath.Join(backupDir, dirName, SnapshotDirName, BackupDBName)
		recordErr(os.MkdirAll(filepath.Dir(dst), 0o755))
		if err := restoreFile(src, dst); err != nil {
			recordErr(fmt.Errorf("恢复版本快照数据库失败 %s: %w", dirName, err))
		}
	}

	// 4. 在恢复后的主数据库写入失败操作日志。
	if repo, err := OpenRepo(backupDir); err == nil {
		errMsg := "删除版本失败"
		if cause != nil {
			errMsg = cause.Error()
		}
		if len(errMsg) > 1000 {
			errMsg = errMsg[:1000]
		}
		detail := addOperationMeta(map[string]any{
			"deleted_versions": journal.DeletedVersions,
			"all_deleted":      journal.AllDeleted,
			"db_backup_path":   opBackupDir,
		}, journal.TriggerType, journal.TaskID, journal.TaskName, journal.TaskRunID)
		failLog := LogInput{
			OpType:       OpBackupDelete,
			Status:       StatusFailed,
			OperatorID:   journal.OperatorID,
			OperatorName: journal.OperatorName,
			Detail:       detail,
			ErrorMessage: errMsg,
			CreatedAt:    time.Now().UTC(),
		}
		if len(journal.DeletedVersions) == 1 {
			v := journal.DeletedVersions[0]
			failLog.VersionNo = &v
		}
		recordErr(repo.AppendOperationLog(failLog))
		_ = repo.Close()
	} else {
		recordErr(err)
	}

	// 5. 清理暂存区中剩余内容。
	cleanupDeleteStaging(backupDir, stagingDir)
	return firstErr
}

func removeEmptyCarriedDirs(destDir, startDir string) {
	carriedRoot := filepath.Join(destDir, ".carried")
	dir := startDir
	for {
		rel, err := filepath.Rel(carriedRoot, dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || rel == "." {
			break
		}
		if err := os.Remove(dir); err != nil {
			break
		}
		dir = filepath.Dir(dir)
	}
}

// RecoverDeleteStaging 在应用启动时恢复异常中断的版本删除操作。
func RecoverDeleteStaging(backupDir string) error {
	stagingRoot := filepath.Join(backupDir, DeleteStagingDirName)
	entries, err := os.ReadDir(stagingRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		stagingDir := filepath.Join(stagingRoot, entry.Name())
		journalPath := filepath.Join(stagingDir, "journal.json")
		raw, readErr := os.ReadFile(journalPath)
		if readErr != nil {
			// 尚未写入日志的残留目录直接清理。
			_ = os.RemoveAll(stagingDir)
			continue
		}
		var journal deleteJournal
		if err := json.Unmarshal(raw, &journal); err != nil {
			return fmt.Errorf("解析删除暂存日志失败 %s: %w", journalPath, err)
		}
		if journal.Status == "running" {
			opBackupDir := filepath.Join(backupDir, DeleteBackupDirName, journal.OpID)
			cause := errors.New("应用异常中断，已回滚未完成的版本删除操作")
			if err := rollbackDelete(backupDir, stagingDir, opBackupDir, &journal, cause); err != nil {
				return fmt.Errorf("恢复未完成版本删除失败 %s: %w", journal.OpID, err)
			}
			continue
		}
		_ = os.RemoveAll(stagingDir)
	}
	_ = os.Remove(stagingRoot)
	return nil
}
