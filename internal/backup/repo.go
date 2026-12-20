package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/glebarez/go-sqlite"
)

const (
	// BackupDBName 是档案库备份数据库文件名。
	BackupDBName = "archive.db"
	// SnapshotDirName 是版本目录下存放数据库快照的隐藏目录名。
	SnapshotDirName = ".archive"
	// RollbackDBName 是备份过程中保护数据库的回滚副本文件名。
	RollbackDBName = ".rollback.db"
	// SchemaVersion 是当前备份数据库结构版本。
	SchemaVersion = "2"
)

var (
	// ErrRepoNotFound 表示备份数据库文件不存在。
	ErrRepoNotFound = errors.New("backup database not found")
	// ErrVersionNotFound 表示版本不存在。
	ErrVersionNotFound = errors.New("version not found")
	// ErrSnapshotMissing 表示版本快照数据库缺失。
	ErrSnapshotMissing = errors.New("version snapshot missing")
)

const versionColumns = `
	version_no, dir_name, backup_at_ms, started_at_ns, finished_at_ns,
	trigger_type, operator_id, operator_name, physical_file_count, physical_file_size,
	total_files, total_size, added_count, modified_count, deleted_count,
	renamed_count, permission_changed_count, unchanged_count`

// Repo 封装单个档案库的备份数据库访问。
type Repo struct {
	db   *sql.DB
	path string
}

// BackupDBPath 返回备份数据库文件路径。
func BackupDBPath(backupDir string) string {
	return filepath.Join(backupDir, BackupDBName)
}

// RepoExists 判断备份数据库文件是否存在。
func RepoExists(backupDir string) bool {
	st, err := os.Stat(BackupDBPath(backupDir))
	return err == nil && !st.IsDir()
}

func openSQLite(dbPath string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	for _, pragma := range []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = DELETE",
		"PRAGMA synchronous = FULL",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("设置数据库参数失败: %w", err)
		}
	}
	return db, nil
}

func ensureSchema(db *sql.DB) error {
	for _, stmt := range strings.Split(schemaStatements, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("初始化备份数据库表结构失败: %w", err)
		}
	}
	return nil
}

func columnExists(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func ensureColumn(db *sql.DB, table, column, ddl string) error {
	exists, err := columnExists(db, table, column)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	if _, err := db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s", table, ddl)); err != nil {
		return fmt.Errorf("补充字段 %s.%s 失败: %w", table, column, err)
	}
	return nil
}

func readSchemaVersion(db *sql.DB) (string, error) {
	var version string
	err := db.QueryRow(`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return version, nil
}

// upgradeRepoDB 幂等升级备份数据库结构并回填历史数据。
func upgradeRepoDB(db *sql.DB, backupDir string) error {
	// 1. 补齐可能缺失的字段（新建库已包含）。
	for _, col := range []struct {
		table, column, ddl string
	}{
		{"versions", "trigger_type", "trigger_type TEXT NOT NULL DEFAULT 'manual'"},
		{"versions", "operator_id", "operator_id INTEGER NOT NULL DEFAULT 0"},
		{"versions", "operator_name", "operator_name TEXT NOT NULL DEFAULT ''"},
		{"versions", "physical_file_count", "physical_file_count INTEGER NOT NULL DEFAULT 0"},
		{"versions", "physical_file_size", "physical_file_size INTEGER NOT NULL DEFAULT 0"},
		{"files", "storage_path", "storage_path TEXT NOT NULL DEFAULT ''"},
	} {
		if err := ensureColumn(db, col.table, col.column, col.ddl); err != nil {
			return err
		}
	}

	version, err := readSchemaVersion(db)
	if err != nil {
		return err
	}
	if version >= SchemaVersion {
		return nil
	}

	// 2. 旧库回填。
	if _, err := db.Exec(`UPDATE files SET storage_path = rel_path WHERE storage_path IS NULL OR storage_path = ''`); err != nil {
		return fmt.Errorf("回填文件存储路径失败: %w", err)
	}

	type legacyVersion struct {
		versionNo  int64
		dirName    string
		operatorID int64
		operator   string
		physCount  int64
		physSize   int64
	}
	rows, err := db.Query(`
		SELECT version_no, dir_name, operator_id, operator_name, physical_file_count, physical_file_size
		FROM versions ORDER BY version_no ASC`)
	if err != nil {
		return err
	}
	var versions []legacyVersion
	for rows.Next() {
		var lv legacyVersion
		if err := rows.Scan(&lv.versionNo, &lv.dirName, &lv.operatorID, &lv.operator, &lv.physCount, &lv.physSize); err != nil {
			_ = rows.Close()
			return err
		}
		versions = append(versions, lv)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	for _, lv := range versions {
		operatorID := lv.operatorID
		operatorName := lv.operator
		if operatorID == 0 && operatorName == "" {
			_ = db.QueryRow(`
				SELECT operator_id, operator_name FROM operation_logs
				WHERE op_type = ? AND status = ? AND version_no = ?
				ORDER BY id DESC LIMIT 1`,
				OpBackupCreate, StatusSuccess, lv.versionNo,
			).Scan(&operatorID, &operatorName)
		}
		physCount := lv.physCount
		physSize := lv.physSize
		if physCount == 0 && physSize == 0 {
			physCount, physSize = countPhysicalFiles(filepath.Join(backupDir, lv.dirName))
		}
		if _, err := db.Exec(`
			UPDATE versions SET
				trigger_type = CASE WHEN trigger_type = '' THEN 'manual' ELSE trigger_type END,
				operator_id = ?, operator_name = ?,
				physical_file_count = ?, physical_file_size = ?
			WHERE version_no = ?`,
			operatorID, operatorName, physCount, physSize, lv.versionNo,
		); err != nil {
			return fmt.Errorf("回填版本信息失败: %w", err)
		}
	}

	if _, err := db.Exec(`
		INSERT INTO meta (key, value) VALUES ('schema_version', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, SchemaVersion); err != nil {
		return fmt.Errorf("更新备份数据库结构版本失败: %w", err)
	}
	return nil
}

func countPhysicalFiles(versionDir string) (int64, int64) {
	var count, size int64
	_ = filepath.WalkDir(versionDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == versionDir {
			return nil
		}
		rel, relErr := filepath.Rel(versionDir, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if strings.HasPrefix(rel, SnapshotDirName+"/") || rel == SnapshotDirName {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		count++
		size += info.Size()
		return nil
	})
	return count, size
}

// UpgradeRepo 升级已存在的备份数据库结构并回填旧数据；数据库不存在时直接返回。
func UpgradeRepo(backupDir string) error {
	if !RepoExists(backupDir) {
		return nil
	}
	db, err := openSQLite(BackupDBPath(backupDir))
	if err != nil {
		return fmt.Errorf("打开备份数据库失败: %w", err)
	}
	defer db.Close()
	if err := ensureSchema(db); err != nil {
		return err
	}
	return upgradeRepoDB(db, backupDir)
}

// InitRepo 初始化备份数据库目录与表结构，已存在则补齐结构并升级。
func InitRepo(backupDir string) error {
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return fmt.Errorf("创建备份目录失败: %w", err)
	}
	db, err := openSQLite(BackupDBPath(backupDir))
	if err != nil {
		return fmt.Errorf("打开备份数据库失败: %w", err)
	}
	defer db.Close()
	if err := ensureSchema(db); err != nil {
		return err
	}
	now := time.Now().UTC()
	for key, value := range map[string]string{
		"schema_version": SchemaVersion,
		"created_at":     now.Format(time.RFC3339Nano),
	} {
		if _, err := db.Exec(
			`INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO NOTHING`,
			key, value,
		); err != nil {
			return fmt.Errorf("写入备份数据库元信息失败: %w", err)
		}
	}
	return upgradeRepoDB(db, backupDir)
}

// OpenRepo 打开已存在的备份数据库。
func OpenRepo(backupDir string) (*Repo, error) {
	path := BackupDBPath(backupDir)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, ErrRepoNotFound
		}
		return nil, err
	}
	db, err := openSQLite(path)
	if err != nil {
		return nil, fmt.Errorf("打开备份数据库失败: %w", err)
	}
	return &Repo{db: db, path: path}, nil
}

// EnsureUpgraded 确保当前打开的备份数据库结构已升级。
func (r *Repo) EnsureUpgraded() error {
	return upgradeRepoDB(r.db, filepath.Dir(r.path))
}

// Close 关闭数据库连接。
func (r *Repo) Close() error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.Close()
}

// Path 返回数据库文件路径。
func (r *Repo) Path() string {
	return r.path
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanVersion(sc rowScanner) (*Version, error) {
	var v Version
	var startedNS, finishedNS int64
	err := sc.Scan(
		&v.VersionNo, &v.DirName, &v.BackupAtMs, &startedNS, &finishedNS,
		&v.TriggerType, &v.OperatorID, &v.OperatorName, &v.PhysicalFileCount, &v.PhysicalFileSize,
		&v.TotalFiles, &v.TotalSize, &v.AddedCount, &v.ModifiedCount, &v.DeletedCount,
		&v.RenamedCount, &v.PermissionChangedCount, &v.UnchangedCount,
	)
	if err != nil {
		return nil, err
	}
	v.StartedAt = time.Unix(0, startedNS).UTC()
	v.FinishedAt = time.Unix(0, finishedNS).UTC()
	if v.TriggerType == "" {
		v.TriggerType = TriggerManual
	}
	return &v, nil
}

func (r *Repo) queryVersions(suffix string, args ...any) ([]Version, error) {
	rows, err := r.db.Query("SELECT "+versionColumns+" FROM versions "+suffix, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	versions := make([]Version, 0)
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		versions = append(versions, *v)
	}
	return versions, rows.Err()
}

// LatestVersion 返回最新成功版本，无版本时返回 nil。
func (r *Repo) LatestVersion() (*Version, error) {
	row := r.db.QueryRow("SELECT " + versionColumns + " FROM versions ORDER BY version_no DESC LIMIT 1")
	v, err := scanVersion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return v, nil
}

// ListVersions 倒序分页查询版本列表。
func (r *Repo) ListVersions(page, pageSize int) ([]Version, int64, error) {
	var total int64
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM versions`).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	versions, err := r.queryVersions("ORDER BY version_no DESC LIMIT ? OFFSET ?", pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	return versions, total, nil
}

// AllVersions 返回全部版本（升序）。
func (r *Repo) AllVersions() ([]Version, error) {
	return r.queryVersions("ORDER BY version_no ASC")
}

// VersionByNo 返回指定版本，不存在返回 ErrVersionNotFound。
func (r *Repo) VersionByNo(versionNo int64) (*Version, error) {
	row := r.db.QueryRow("SELECT "+versionColumns+" FROM versions WHERE version_no = ?", versionNo)
	v, err := scanVersion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVersionNotFound
	}
	if err != nil {
		return nil, err
	}
	return v, nil
}

// ReadLatestVersion 读取指定备份目录中最新的版本信息，数据库不存在或无版本时返回 nil。
func ReadLatestVersion(backupDir string) (*Version, error) {
	if !RepoExists(backupDir) {
		return nil, nil
	}
	repo, err := OpenRepo(backupDir)
	if err != nil {
		return nil, err
	}
	defer repo.Close()
	return repo.LatestVersion()
}

// LoadFiles 加载当前文件列表。
func (r *Repo) LoadFiles() ([]FileRecord, error) {
	rows, err := r.db.Query(`
		SELECT id, rel_path, size, file_hash, birth_time_ns, mtime_ns, mode,
		       content_version, storage_path, created_at_ns, updated_at_ns
		FROM files ORDER BY rel_path ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []FileRecord
	for rows.Next() {
		var f FileRecord
		var createdNS, updatedNS int64
		if err := rows.Scan(
			&f.ID, &f.RelPath, &f.Size, &f.FileHash, &f.BirthTimeNS, &f.MtimeNS,
			&f.Mode, &f.ContentVersion, &f.StoragePath, &createdNS, &updatedNS,
		); err != nil {
			return nil, err
		}
		if f.StoragePath == "" {
			f.StoragePath = f.RelPath
		}
		f.CreatedAt = time.Unix(0, createdNS).UTC()
		f.UpdatedAt = time.Unix(0, updatedNS).UTC()
		files = append(files, f)
	}
	return files, rows.Err()
}

// ApplyVersion 在单个事务内写入版本、完整文件列表、逐版本变更记录与操作日志。
func (r *Repo) ApplyVersion(v Version, files []FileRecord, changes []FileChange, log LogInput) error {
	tx, err := r.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	triggerType := v.TriggerType
	if triggerType == "" {
		triggerType = TriggerManual
	}
	_, err = tx.Exec(`
		INSERT INTO versions (
			version_no, dir_name, backup_at_ms, started_at_ns, finished_at_ns,
			trigger_type, operator_id, operator_name, physical_file_count, physical_file_size,
			total_files, total_size, added_count, modified_count, deleted_count,
			renamed_count, permission_changed_count, unchanged_count
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.VersionNo, v.DirName, v.BackupAtMs, v.StartedAt.UTC().UnixNano(), v.FinishedAt.UTC().UnixNano(),
		triggerType, v.OperatorID, v.OperatorName, v.PhysicalFileCount, v.PhysicalFileSize,
		v.TotalFiles, v.TotalSize, v.AddedCount, v.ModifiedCount, v.DeletedCount,
		v.RenamedCount, v.PermissionChangedCount, v.UnchangedCount,
	)
	if err != nil {
		return fmt.Errorf("写入版本记录失败: %w", err)
	}

	if _, err := tx.Exec(`DELETE FROM files`); err != nil {
		return fmt.Errorf("清理文件列表失败: %w", err)
	}
	now := time.Now().UTC()
	for _, f := range files {
		created := f.CreatedAt
		if created.IsZero() {
			created = now
		}
		updated := f.UpdatedAt
		if updated.IsZero() {
			updated = now
		}
		storagePath := f.StoragePath
		if storagePath == "" {
			storagePath = f.RelPath
		}
		if _, err := tx.Exec(`
			INSERT INTO files (
				rel_path, size, file_hash, birth_time_ns, mtime_ns, mode,
				content_version, storage_path, created_at_ns, updated_at_ns
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			f.RelPath, f.Size, f.FileHash, f.BirthTimeNS, f.MtimeNS, f.Mode,
			f.ContentVersion, storagePath, created.UTC().UnixNano(), updated.UTC().UnixNano(),
		); err != nil {
			return fmt.Errorf("写入文件记录失败: %w", err)
		}
	}

	for _, c := range changes {
		created := c.CreatedAt
		if created.IsZero() {
			created = now
		}
		if _, err := tx.Exec(`
			INSERT INTO file_changes (
				version_no, change_type, path, old_path, size, file_hash,
				content_version, mode, old_mode, created_at_ns
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.VersionNo, c.ChangeType, c.Path, c.OldPath, c.Size, c.FileHash,
			c.ContentVersion, c.Mode, c.OldMode, created.UTC().UnixNano(),
		); err != nil {
			return fmt.Errorf("写入文件变更记录失败: %w", err)
		}
	}

	detail, err := encodeDetail(log.Detail)
	if err != nil {
		return err
	}
	createdAt := log.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	if _, err := tx.Exec(`
		INSERT INTO operation_logs (
			op_type, version_no, status, operator_id, operator_name,
			detail, error_message, created_at_ns
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		log.OpType, nullableVersion(log.VersionNo), log.Status, log.OperatorID,
		log.OperatorName, detail, log.ErrorMessage, createdAt.UTC().UnixNano(),
	); err != nil {
		return fmt.Errorf("写入操作日志失败: %w", err)
	}

	if _, err := tx.Exec(
		`INSERT INTO meta (key, value) VALUES ('current_version', ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		fmt.Sprintf("%d", v.VersionNo),
	); err != nil {
		return fmt.Errorf("更新备份数据库元信息失败: %w", err)
	}

	return tx.Commit()
}

// AppendOperationLog 追加一条操作日志。
func (r *Repo) AppendOperationLog(log LogInput) error {
	detail, err := encodeDetail(log.Detail)
	if err != nil {
		return err
	}
	createdAt := log.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	_, err = r.db.Exec(`
		INSERT INTO operation_logs (
			op_type, version_no, status, operator_id, operator_name,
			detail, error_message, created_at_ns
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		log.OpType, nullableVersion(log.VersionNo), log.Status, log.OperatorID,
		log.OperatorName, detail, log.ErrorMessage, createdAt.UTC().UnixNano(),
	)
	return err
}

// ListOperations 倒序分页查询操作历史。
func (r *Repo) ListOperations(page, pageSize int) ([]OperationLog, int64, error) {
	var total int64
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM operation_logs`).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := r.db.Query(`
		SELECT id, op_type, version_no, status, operator_id, operator_name,
		       detail, error_message, created_at_ns
		FROM operation_logs ORDER BY id DESC LIMIT ? OFFSET ?`, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	logs := make([]OperationLog, 0)
	for rows.Next() {
		var l OperationLog
		var version sql.NullInt64
		var createdNS int64
		var detail string
		if err := rows.Scan(
			&l.ID, &l.OpType, &version, &l.Status, &l.OperatorID, &l.OperatorName,
			&detail, &l.ErrorMessage, &createdNS,
		); err != nil {
			return nil, 0, err
		}
		if version.Valid {
			v := version.Int64
			l.VersionNo = &v
		}
		if detail == "" {
			detail = "{}"
		}
		l.Detail = json.RawMessage(detail)
		l.CreatedAt = time.Unix(0, createdNS).UTC()
		logs = append(logs, l)
	}
	return logs, total, rows.Err()
}

func scanOperationLogs(rows *sql.Rows) ([]OperationLog, error) {
	defer rows.Close()
	logs := make([]OperationLog, 0)
	for rows.Next() {
		var l OperationLog
		var version sql.NullInt64
		var createdNS int64
		var detail string
		if err := rows.Scan(
			&l.ID, &l.OpType, &version, &l.Status, &l.OperatorID, &l.OperatorName,
			&detail, &l.ErrorMessage, &createdNS,
		); err != nil {
			return nil, err
		}
		if version.Valid {
			v := version.Int64
			l.VersionNo = &v
		}
		if detail == "" {
			detail = "{}"
		}
		l.Detail = json.RawMessage(detail)
		l.CreatedAt = time.Unix(0, createdNS).UTC()
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

// ListBackupOperations 倒序分页查询备份创建与删除操作日志。
func (r *Repo) ListBackupOperations(page, pageSize int) ([]OperationLog, int64, error) {
	var total int64
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM operation_logs WHERE op_type IN (?, ?)`,
		OpBackupCreate, OpBackupDelete).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := r.db.Query(`
		SELECT id, op_type, version_no, status, operator_id, operator_name,
		       detail, error_message, created_at_ns
		FROM operation_logs
		WHERE op_type IN (?, ?)
		ORDER BY id DESC LIMIT ? OFFSET ?`,
		OpBackupCreate, OpBackupDelete, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	logs, err := scanOperationLogs(rows)
	return logs, total, err
}

// MaxOperationLogID 返回当前最大操作日志 ID，无日志时返回 0。
func (r *Repo) MaxOperationLogID() (int64, error) {
	var id int64
	if err := r.db.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM operation_logs`).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

// OperationLogsAfterID 查询指定 ID 之后的操作日志，可按操作类型过滤。
func (r *Repo) OperationLogsAfterID(afterID int64, opTypes ...string) ([]OperationLog, error) {
	query := `SELECT id, op_type, version_no, status, operator_id, operator_name,
	                 detail, error_message, created_at_ns
	          FROM operation_logs WHERE id > ?`
	args := []any{afterID}
	if len(opTypes) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(opTypes)), ",")
		query += ` AND op_type IN (` + placeholders + `)`
		for _, opType := range opTypes {
			args = append(args, opType)
		}
	}
	query += ` ORDER BY id ASC`
	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	return scanOperationLogs(rows)
}

// DeleteBackupOperationLogsBefore 删除截止时间之前的备份创建/删除操作日志。
func (r *Repo) DeleteBackupOperationLogsBefore(cutoff time.Time) (int64, error) {
	res, err := r.db.Exec(`DELETE FROM operation_logs WHERE op_type IN (?, ?) AND created_at_ns < ?`,
		OpBackupCreate, OpBackupDelete, cutoff.UTC().UnixNano())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *Repo) queryChanges(query string, args ...any) ([]FileChange, error) {
	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	changes := make([]FileChange, 0)
	for rows.Next() {
		var c FileChange
		var createdNS int64
		if err := rows.Scan(
			&c.ID, &c.VersionNo, &c.ChangeType, &c.Path, &c.OldPath, &c.Size,
			&c.FileHash, &c.ContentVersion, &c.Mode, &c.OldMode, &createdNS,
		); err != nil {
			return nil, err
		}
		c.CreatedAt = time.Unix(0, createdNS).UTC()
		changes = append(changes, c)
	}
	return changes, rows.Err()
}

// ListChanges 返回指定版本的全部文件变更记录。
func (r *Repo) ListChanges(versionNo int64) ([]FileChange, error) {
	return r.queryChanges(`
		SELECT id, version_no, change_type, path, old_path, size, file_hash,
		       content_version, mode, old_mode, created_at_ns
		FROM file_changes WHERE version_no = ? ORDER BY id ASC`, versionNo)
}

// AllChanges 返回全部文件的变更记录（按版本、ID 升序）。
func (r *Repo) AllChanges() ([]FileChange, error) {
	return r.queryChanges(`
		SELECT id, version_no, change_type, path, old_path, size, file_hash,
		       content_version, mode, old_mode, created_at_ns
		FROM file_changes ORDER BY version_no ASC, id ASC`)
}

// SnapshotTo 使用 VACUUM INTO 生成一致性数据库快照。
func (r *Repo) SnapshotTo(dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("创建快照目录失败: %w", err)
	}
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("快照目标已存在: %s", dst)
	}
	escaped := strings.ReplaceAll(dst, "'", "''")
	if _, err := r.db.Exec(fmt.Sprintf("VACUUM INTO '%s'", escaped)); err != nil {
		return fmt.Errorf("生成数据库快照失败: %w", err)
	}
	return nil
}

func encodeDetail(detail any) (string, error) {
	if detail == nil {
		return "{}", nil
	}
	if raw, ok := detail.(json.RawMessage); ok {
		if len(raw) == 0 {
			return "{}", nil
		}
		return string(raw), nil
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return "", fmt.Errorf("序列化操作详情失败: %w", err)
	}
	return string(raw), nil
}

func nullableVersion(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func insertFilesTx(tx *sql.Tx, files []FileRecord) error {
	now := time.Now().UTC()
	for _, f := range files {
		created := f.CreatedAt
		if created.IsZero() {
			created = now
		}
		updated := f.UpdatedAt
		if updated.IsZero() {
			updated = now
		}
		storagePath := f.StoragePath
		if storagePath == "" {
			storagePath = f.RelPath
		}
		if _, err := tx.Exec(`
			INSERT INTO files (
				rel_path, size, file_hash, birth_time_ns, mtime_ns, mode,
				content_version, storage_path, created_at_ns, updated_at_ns
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			f.RelPath, f.Size, f.FileHash, f.BirthTimeNS, f.MtimeNS, f.Mode,
			f.ContentVersion, storagePath, created.UTC().UnixNano(), updated.UTC().UnixNano(),
		); err != nil {
			return fmt.Errorf("写入文件记录失败: %w", err)
		}
	}
	return nil
}

func insertLogTx(tx *sql.Tx, log LogInput) error {
	detail, err := encodeDetail(log.Detail)
	if err != nil {
		return err
	}
	createdAt := log.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	if _, err := tx.Exec(`
		INSERT INTO operation_logs (
			op_type, version_no, status, operator_id, operator_name,
			detail, error_message, created_at_ns
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		log.OpType, nullableVersion(log.VersionNo), log.Status, log.OperatorID,
		log.OperatorName, detail, log.ErrorMessage, createdAt.UTC().UnixNano(),
	); err != nil {
		return fmt.Errorf("写入操作日志失败: %w", err)
	}
	return nil
}

// DeleteVersionAndUpdate 在主数据库中删除非最新版本记录，重映射文件引用并更新后继版本物理统计。
func (r *Repo) DeleteVersionAndUpdate(deletedVersion int64, storageMap map[string]string, destVersion int64, addCount, addSize int64) error {
	tx, err := r.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM versions WHERE version_no = ?`, deletedVersion); err != nil {
		return fmt.Errorf("删除版本记录失败: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM file_changes WHERE version_no = ?`, deletedVersion); err != nil {
		return fmt.Errorf("删除版本变更记录失败: %w", err)
	}
	for oldPath, newPath := range storageMap {
		if _, err := tx.Exec(`
			UPDATE files SET content_version = ?, storage_path = ?
			WHERE content_version = ? AND storage_path = ?`,
			destVersion, newPath, deletedVersion, oldPath,
		); err != nil {
			return fmt.Errorf("更新文件引用失败: %w", err)
		}
	}
	if destVersion > 0 && (addCount > 0 || addSize > 0) {
		if _, err := tx.Exec(`
			UPDATE versions SET
				physical_file_count = physical_file_count + ?,
				physical_file_size = physical_file_size + ?
			WHERE version_no = ?`, addCount, addSize, destVersion); err != nil {
			return fmt.Errorf("更新物理统计失败: %w", err)
		}
	}
	return tx.Commit()
}

// DeleteLatestVersionAndRestore 删除最新版本记录，并将主数据库文件列表回退到新的最新版本状态。
func (r *Repo) DeleteLatestVersionAndRestore(deletedVersion int64, files []FileRecord, newCurrentVersion int64) error {
	tx, err := r.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM versions WHERE version_no = ?`, deletedVersion); err != nil {
		return fmt.Errorf("删除版本记录失败: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM file_changes WHERE version_no = ?`, deletedVersion); err != nil {
		return fmt.Errorf("删除版本变更记录失败: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM files`); err != nil {
		return fmt.Errorf("清理文件列表失败: %w", err)
	}
	if err := insertFilesTx(tx, files); err != nil {
		return err
	}
	if _, err := tx.Exec(
		`INSERT INTO meta (key, value) VALUES ('current_version', ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		fmt.Sprintf("%d", newCurrentVersion),
	); err != nil {
		return fmt.Errorf("更新备份数据库元信息失败: %w", err)
	}
	return tx.Commit()
}

// ResetAllVersions 删除全部版本：清空版本、文件与变更数据，保留元信息与操作日志。
func (r *Repo) ResetAllVersions(log LogInput) error {
	tx, err := r.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM files`); err != nil {
		return fmt.Errorf("清理文件列表失败: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM versions`); err != nil {
		return fmt.Errorf("清理版本列表失败: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM file_changes`); err != nil {
		return fmt.Errorf("清理变更记录失败: %w", err)
	}
	if _, err := tx.Exec(
		`INSERT INTO meta (key, value) VALUES ('current_version', '0')
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
	); err != nil {
		return fmt.Errorf("更新备份数据库元信息失败: %w", err)
	}
	if err := insertLogTx(tx, log); err != nil {
		return err
	}
	return tx.Commit()
}
