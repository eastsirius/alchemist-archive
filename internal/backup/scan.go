package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// ScannedFile 是数据目录中扫描到的普通文件属性。
type ScannedFile struct {
	RelPath     string
	Size        int64
	BirthTimeNS int64
	MtimeNS     int64
	Mode        uint32
	Hash        string
}

// ScanDataDir 递归扫描数据目录，仅返回普通文件，按相对路径排序。
func ScanDataDir(ctx context.Context, dataDir string) ([]ScannedFile, error) {
	var files []ScannedFile
	err := filepath.WalkDir(dataDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == dataDir {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dataDir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		files = append(files, ScannedFile{
			RelPath:     rel,
			Size:        info.Size(),
			BirthTimeNS: fileBirthTimeNS(path, info),
			MtimeNS:     info.ModTime().UnixNano(),
			Mode:        uint32(info.Mode().Perm()),
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("扫描数据目录失败: %w", err)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].RelPath < files[j].RelPath })
	return files, nil
}

// HashFile 流式计算文件 SHA-256。
func HashFile(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	buf := make([]byte, 128*1024)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := f.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
