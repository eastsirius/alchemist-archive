package backup

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var (
	// ErrFileNotFound 表示版本中不存在指定文件或目录。
	ErrFileNotFound = errors.New("backup file not found")
)

// Snapshot 封装某个版本快照数据库的只读访问。
type Snapshot struct {
	db             *sql.DB
	versionNo      int64
	dirName        string
	hasStoragePath bool
}

// OpenSnapshot 打开指定版本的快照数据库（只读）。
func OpenSnapshot(backupDir string, versionNo int64) (*Snapshot, error) {
	return openSnapshot(backupDir, versionNo, true)
}

func openSnapshot(backupDir string, versionNo int64, readOnly bool) (*Snapshot, error) {
	repo, err := OpenRepo(backupDir)
	if err != nil {
		return nil, err
	}
	version, err := repo.VersionByNo(versionNo)
	_ = repo.Close()
	if err != nil {
		return nil, err
	}

	snapshotPath := filepath.Join(backupDir, version.DirName, SnapshotDirName, BackupDBName)
	st, err := os.Stat(snapshotPath)
	if err != nil || st.IsDir() {
		return nil, ErrSnapshotMissing
	}

	db, err := sql.Open("sqlite", snapshotPath)
	if err != nil {
		return nil, fmt.Errorf("打开版本快照失败: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	pragmas := []string{"PRAGMA busy_timeout = 5000"}
	if readOnly {
		pragmas = append(pragmas, "PRAGMA query_only = ON")
	} else {
		pragmas = append(pragmas, "PRAGMA journal_mode = DELETE", "PRAGMA synchronous = FULL")
	}
	for _, pragma := range pragmas {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("打开版本快照失败: %w", err)
		}
	}

	hasStoragePath, err := snapshotHasColumn(db, "files", "storage_path")
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Snapshot{
		db:             db,
		versionNo:      versionNo,
		dirName:        version.DirName,
		hasStoragePath: hasStoragePath,
	}, nil
}

// openSnapshotForUpdate 以可写方式打开指定版本快照数据库。
func openSnapshotForUpdate(backupDir string, versionNo int64) (*Snapshot, error) {
	return openSnapshot(backupDir, versionNo, false)
}

func snapshotHasColumn(db *sql.DB, table, column string) (bool, error) {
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

// Close 关闭快照数据库连接。
func (s *Snapshot) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// VersionNo 返回快照对应的版本号。
func (s *Snapshot) VersionNo() int64 { return s.versionNo }

// DirName 返回快照对应的版本目录名。
func (s *Snapshot) DirName() string { return s.dirName }

func (s *Snapshot) fileSelectColumns() string {
	if s.hasStoragePath {
		return `id, rel_path, size, file_hash, birth_time_ns, mtime_ns, mode,
		        content_version, storage_path, created_at_ns, updated_at_ns`
	}
	return `id, rel_path, size, file_hash, birth_time_ns, mtime_ns, mode,
	        content_version, '' AS storage_path, created_at_ns, updated_at_ns`
}

func scanSnapshotFile(sc rowScanner) (*FileRecord, error) {
	var f FileRecord
	var createdNS, updatedNS int64
	if err := sc.Scan(
		&f.ID, &f.RelPath, &f.Size, &f.FileHash, &f.BirthTimeNS, &f.MtimeNS, &f.Mode,
		&f.ContentVersion, &f.StoragePath, &createdNS, &updatedNS,
	); err != nil {
		return nil, err
	}
	if f.StoragePath == "" {
		f.StoragePath = f.RelPath
	}
	if createdNS > 0 {
		f.CreatedAt = time.Unix(0, createdNS).UTC()
	}
	if updatedNS > 0 {
		f.UpdatedAt = time.Unix(0, updatedNS).UTC()
	}
	return &f, nil
}

// GetFile 查询版本中的指定文件，不存在返回 ErrFileNotFound。
func (s *Snapshot) GetFile(relPath string) (*FileRecord, error) {
	row := s.db.QueryRow("SELECT "+s.fileSelectColumns()+" FROM files WHERE rel_path = ?", relPath)
	f, err := scanSnapshotFile(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrFileNotFound
	}
	if err != nil {
		return nil, err
	}
	return f, nil
}

// ListFiles 返回版本中的全部文件（按路径升序）。
func (s *Snapshot) ListFiles() ([]FileRecord, error) {
	rows, err := s.db.Query("SELECT " + s.fileSelectColumns() + " FROM files ORDER BY rel_path ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := make([]FileRecord, 0)
	for rows.Next() {
		f, err := scanSnapshotFile(rows)
		if err != nil {
			return nil, err
		}
		files = append(files, *f)
	}
	return files, rows.Err()
}

func escapeLikePattern(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// ListDir 返回指定目录下的直接子目录与文件，目录优先并按名称排序。
func (s *Snapshot) ListDir(relPath string) ([]DirEntry, error) {
	var rows *sql.Rows
	var err error
	if relPath == "" {
		rows, err = s.db.Query("SELECT " + s.fileSelectColumns() + " FROM files ORDER BY rel_path ASC")
	} else {
		prefix := relPath + "/"
		pattern := escapeLikePattern(prefix) + "%"
		rows, err = s.db.Query(
			"SELECT "+s.fileSelectColumns()+` FROM files WHERE rel_path LIKE ? ESCAPE '\' ORDER BY rel_path ASC`,
			pattern,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	prefix := ""
	if relPath != "" {
		prefix = relPath + "/"
	}
	dirs := make(map[string]DirEntry)
	files := make([]DirEntry, 0)

	for rows.Next() {
		f, err := scanSnapshotFile(rows)
		if err != nil {
			return nil, err
		}
		remainder := strings.TrimPrefix(f.RelPath, prefix)
		if idx := strings.Index(remainder, "/"); idx >= 0 {
			name := remainder[:idx]
			fullPath := name
			if relPath != "" {
				fullPath = relPath + "/" + name
			}
			if _, ok := dirs[fullPath]; !ok {
				dirs[fullPath] = DirEntry{Name: name, Path: fullPath, Type: "dir"}
			}
			continue
		}
		files = append(files, DirEntry{
			Name:           remainder,
			Path:           f.RelPath,
			Type:           "file",
			Size:           f.Size,
			MtimeNS:        f.MtimeNS,
			Mode:           f.Mode,
			FileHash:       f.FileHash,
			ContentVersion: f.ContentVersion,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	dirList := make([]DirEntry, 0, len(dirs))
	for _, dir := range dirs {
		dirList = append(dirList, dir)
	}
	sort.Slice(dirList, func(i, j int) bool { return dirList[i].Name < dirList[j].Name })
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return append(dirList, files...), nil
}

// FilesByContentVersion 返回快照中内容存储于指定版本的文件记录。
func (s *Snapshot) FilesByContentVersion(versionNo int64) ([]FileRecord, error) {
	rows, err := s.db.Query("SELECT "+s.fileSelectColumns()+" FROM files WHERE content_version = ? ORDER BY rel_path ASC", versionNo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := make([]FileRecord, 0)
	for rows.Next() {
		f, err := scanSnapshotFile(rows)
		if err != nil {
			return nil, err
		}
		files = append(files, *f)
	}
	return files, rows.Err()
}

// ApplyDeletion 在单个事务内从快照中移除被删版本记录、重映射文件引用并更新后继版本物理统计。
func (s *Snapshot) ApplyDeletion(deletedVersion int64, storageMap map[string]string, destVersion int64, addCount, addSize int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM versions WHERE version_no = ?`, deletedVersion); err != nil {
		return fmt.Errorf("删除快照版本记录失败: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM file_changes WHERE version_no = ?`, deletedVersion); err != nil {
		return fmt.Errorf("删除快照变更记录失败: %w", err)
	}
	for oldPath, newPath := range storageMap {
		if _, err := tx.Exec(`
			UPDATE files SET content_version = ?, storage_path = ?
			WHERE content_version = ? AND storage_path = ?`,
			destVersion, newPath, deletedVersion, oldPath,
		); err != nil {
			return fmt.Errorf("更新快照文件引用失败: %w", err)
		}
	}
	if destVersion > 0 && (addCount > 0 || addSize > 0) {
		if _, err := tx.Exec(`
			UPDATE versions SET
				physical_file_count = physical_file_count + ?,
				physical_file_size = physical_file_size + ?
			WHERE version_no = ?`, addCount, addSize, destVersion); err != nil {
			return fmt.Errorf("更新快照物理统计失败: %w", err)
		}
	}
	return tx.Commit()
}
