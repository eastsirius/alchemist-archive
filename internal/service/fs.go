package service

import (
	"os"
	"path/filepath"
	"strings"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
)

// DirectoryEntry 是目录选择器中的一个子目录。
type DirectoryEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// DirectoryListing 是服务端目录浏览结果。
type DirectoryListing struct {
	Path   string           `json:"path"`
	Parent string           `json:"parent"`
	Items  []DirectoryEntry `json:"items"`
}

// ListDirectories 列出指定绝对路径下的子目录，供管理员目录选择弹窗使用。
func (s *Service) ListDirectories(rawPath string) (*DirectoryListing, error) {
	dir := strings.TrimSpace(rawPath)
	if dir == "" {
		dir = "/"
	}
	if !filepath.IsAbs(dir) {
		return nil, apperr.DirectoryUnavailable
	}
	dir = filepath.Clean(dir)
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, apperr.DirectoryUnavailable
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, apperr.DirectoryUnavailable
	}
	items := make([]DirectoryEntry, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		items = append(items, DirectoryEntry{
			Name: entry.Name(),
			Path: filepath.Join(dir, entry.Name()),
		})
	}
	parent := filepath.Dir(dir)
	if parent == dir {
		parent = ""
	}
	return &DirectoryListing{
		Path:   dir,
		Parent: parent,
		Items:  items,
	}, nil
}
