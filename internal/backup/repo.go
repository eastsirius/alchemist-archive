package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
)

var (
	// ErrRepoNotFound 表示备份数据库文件不存在。
	ErrRepoNotFound = errors.New("backup database not found")
)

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

// InitRepo 初始化备份数据库目录与表结构，已存在则不覆盖数据。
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
		"schema_version": "1",
		"created_at":     now.Format(time.RFC3339Nano),
	} {
		if _, err := db.Exec(
			`INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO NOTHING`,
			key, value,
		); err != nil {
			return fmt.Errorf("写入备份数据库元信息失败: %w", err)
		}
	}
	return nil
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

// LatestVersion 返回最新成功版本，无版本时返回 nil。
func (r *Repo) LatestVersion() (*Version, error) {
	row := r.db.QueryRow(`
		SELECT version_no, dir_name, backup_at_ms, started_at_ns, finished_at_ns,
		       total_files, total_size, added_count, modified_count, deleted_count,
		       renamed_count, permission_changed_count, unchanged_count
		FROM versions ORDER BY version_no DESC LIMIT 1`)
	var v Version
	var startedNS, finishedNS int64
	err := row.Scan(
		&v.VersionNo, &v.DirName, &v.BackupAtMs, &startedNS, &finishedNS,
		&v.TotalFiles, &v.TotalSize, &v.AddedCount, &v.ModifiedCount, &v.DeletedCount,
		&v.RenamedCount, &v.PermissionChangedCount, &v.UnchangedCount,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v.StartedAt = time.Unix(0, startedNS).UTC()
	v.FinishedAt = time.Unix(0, finishedNS).UTC()
	return &v, nil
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
		       content_version, created_at_ns, updated_at_ns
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
			&f.Mode, &f.ContentVersion, &createdNS, &updatedNS,
		); err != nil {
			return nil, err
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

	_, err = tx.Exec(`
		INSERT INTO versions (
			version_no, dir_name, backup_at_ms, started_at_ns, finished_at_ns,
			total_files, total_size, added_count, modified_count, deleted_count,
			renamed_count, permission_changed_count, unchanged_count
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.VersionNo, v.DirName, v.BackupAtMs, v.StartedAt.UTC().UnixNano(), v.FinishedAt.UTC().UnixNano(),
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
		if _, err := tx.Exec(`
			INSERT INTO files (
				rel_path, size, file_hash, birth_time_ns, mtime_ns, mode,
				content_version, created_at_ns, updated_at_ns
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			f.RelPath, f.Size, f.FileHash, f.BirthTimeNS, f.MtimeNS, f.Mode,
			f.ContentVersion, created.UTC().UnixNano(), updated.UTC().UnixNano(),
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

// ListChanges 返回指定版本的全部文件变更记录。
func (r *Repo) ListChanges(versionNo int64) ([]FileChange, error) {
	rows, err := r.db.Query(`
		SELECT id, version_no, change_type, path, old_path, size, file_hash,
		       content_version, mode, old_mode, created_at_ns
		FROM file_changes WHERE version_no = ? ORDER BY id ASC`, versionNo)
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
