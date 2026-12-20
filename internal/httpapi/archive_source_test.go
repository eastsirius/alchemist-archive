package httpapi_test

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitee.com/eastsirius/alchemist-archive/internal/config"
)

type sourceDirListingResponse struct {
	Path       string          `json:"path"`
	ParentPath string          `json:"parent_path"`
	Items      []fileEntryView `json:"items"`
}

func sourceQuery(path string) string {
	if path == "" {
		return ""
	}
	return "?path=" + url.QueryEscape(path)
}

func TestArchiveSourceBrowseDownloadAndHistory(t *testing.T) {
	s := newTestServer(t, config.ModeStandalone)
	admin := setupAdmin(t, s)
	alice := setupNormalUser(t, s, admin)

	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(filepath.Join(dataDir, "sub"), 0o755); err != nil {
		t.Fatalf("创建源目录失败: %v", err)
	}
	for rel, content := range map[string]string{
		"a.txt":     "hello",
		".hidden":   "h",
		"sub/b.txt": "world",
	} {
		if err := os.WriteFile(filepath.Join(dataDir, filepath.FromSlash(rel)), []byte(content), 0o644); err != nil {
			t.Fatalf("写入源文件失败: %v", err)
		}
	}
	if err := os.Symlink(filepath.Join(dataDir, "a.txt"), filepath.Join(dataDir, "link.txt")); err != nil {
		t.Fatalf("创建符号链接失败: %v", err)
	}
	if err := os.Symlink(filepath.Join(dataDir, "sub"), filepath.Join(dataDir, "linkdir")); err != nil {
		t.Fatalf("创建目录符号链接失败: %v", err)
	}

	resp, data := s.do(t, admin, http.MethodPost, "/api/v1/archives", map[string]any{
		"name": "源目录档案", "data_dir": dataDir,
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建档案库失败: %d %s", resp.StatusCode, data)
	}
	arch := decode[archiveView](t, data)

	// 根目录浏览，跳过符号链接
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/source/files", arch.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("浏览源目录失败: %d %s", resp.StatusCode, data)
	}
	listing := decode[sourceDirListingResponse](t, data)
	if listing.Path != "" || listing.ParentPath != "" {
		t.Fatalf("根目录路径信息 = %+v", listing)
	}
	itemMap := make(map[string]fileEntryView)
	for _, item := range listing.Items {
		itemMap[item.Name] = item
	}
	if len(listing.Items) != 3 || itemMap["link.txt"].Name != "" || itemMap["linkdir"].Name != "" {
		t.Fatalf("根目录应跳过符号链接: %+v", listing.Items)
	}
	if itemMap["sub"].Type != "dir" || itemMap["a.txt"].Type != "file" || itemMap[".hidden"].Type != "file" {
		t.Fatalf("根目录条目类型错误: %+v", listing.Items)
	}
	if itemMap["a.txt"].Size == nil || *itemMap["a.txt"].Size != 5 || itemMap["a.txt"].Path != "a.txt" {
		t.Fatalf("文件条目属性错误: %+v", itemMap["a.txt"])
	}

	// 子目录浏览
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/source/files%s", arch.ID, sourceQuery("sub")), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("浏览子目录失败: %d %s", resp.StatusCode, data)
	}
	subListing := decode[sourceDirListingResponse](t, data)
	if subListing.Path != "sub" || len(subListing.Items) != 1 || subListing.Items[0].Path != "sub/b.txt" {
		t.Fatalf("子目录列表 = %+v", subListing)
	}

	// 普通用户只读访问
	resp, _ = s.do(t, alice, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/source/files", arch.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("普通用户读取源目录状态码 = %d", resp.StatusCode)
	}

	// 异常浏览
	for _, tc := range []struct {
		name string
		path string
		code string
	}{
		{"路径穿越", "../outside", "ARCHIVE_PATH_INVALID"},
		{"符号链接", "link.txt", "ARCHIVE_PATH_INVALID"},
		{"符号链接目录", "linkdir", "ARCHIVE_PATH_INVALID"},
		{"普通文件作为目录", "a.txt", "ARCHIVE_PATH_INVALID"},
		{"不存在目录", "missing", "ARCHIVE_FILE_NOT_FOUND"},
	} {
		resp, data := s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/source/files%s", arch.ID, sourceQuery(tc.path)), nil, nil, false)
		if errorCode(t, data) != tc.code {
			t.Fatalf("%s: 期望 %s，实际 %d %s", tc.name, tc.code, resp.StatusCode, data)
		}
	}

	// 下载当前文件
	resp, body := s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/source/download%s", arch.ID, sourceQuery("sub/b.txt")), nil, nil, false)
	if resp.StatusCode != http.StatusOK || string(body) != "world" {
		t.Fatalf("下载源文件失败: %d %q", resp.StatusCode, string(body))
	}
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "b.txt") {
		t.Fatalf("下载响应头缺少文件名: %s", resp.Header.Get("Content-Disposition"))
	}
	for _, tc := range []struct {
		name string
		path string
		code string
	}{
		{"路径穿越", "../outside.txt", "ARCHIVE_PATH_INVALID"},
		{"符号链接", "link.txt", "ARCHIVE_PATH_INVALID"},
		{"目录", "sub", "ARCHIVE_PATH_INVALID"},
		{"不存在", "missing.txt", "ARCHIVE_FILE_NOT_FOUND"},
	} {
		resp, data := s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/source/download%s", arch.ID, sourceQuery(tc.path)), nil, nil, false)
		if errorCode(t, data) != tc.code {
			t.Fatalf("下载 %s: 期望 %s，实际 %d %s", tc.name, tc.code, resp.StatusCode, data)
		}
	}

	// 无备份版本时源文件历史为空
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/source/files/history%s", arch.ID, sourceQuery("a.txt")), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("读取源文件历史失败: %d %s", resp.StatusCode, data)
	}
	if history := decode[fileHistoryResponse](t, data); len(history.Items) != 0 {
		t.Fatalf("无备份版本时历史应为空: %+v", history)
	}

	// 创建两个备份版本并产生修改和重命名
	resp, data = s.do(t, admin, http.MethodPost, fmt.Sprintf("/api/v1/archives/%d/backups", arch.ID), nil, nil, true)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("触发首次备份失败: %d %s", resp.StatusCode, data)
	}
	waitForVersion(t, s, admin, arch.ID, 1)
	if err := os.WriteFile(filepath.Join(dataDir, "a.txt"), []byte("hello-v2"), 0o644); err != nil {
		t.Fatalf("修改源文件失败: %v", err)
	}
	if err := os.Rename(filepath.Join(dataDir, "sub", "b.txt"), filepath.Join(dataDir, "sub", "c.txt")); err != nil {
		t.Fatalf("重命名源文件失败: %v", err)
	}
	resp, data = s.do(t, admin, http.MethodPost, fmt.Sprintf("/api/v1/archives/%d/backups", arch.ID), nil, nil, true)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("触发二次备份失败: %d %s", resp.StatusCode, data)
	}
	waitForVersion(t, s, admin, arch.ID, 2)
	if err := os.WriteFile(filepath.Join(dataDir, "new.txt"), []byte("new"), 0o644); err != nil {
		t.Fatalf("写入新文件失败: %v", err)
	}

	resp, data = s.do(t, alice, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/source/files/history%s", arch.ID, sourceQuery("a.txt")), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("读取源文件历史失败: %d %s", resp.StatusCode, data)
	}
	history := decode[fileHistoryResponse](t, data)
	if len(history.Items) != 2 || history.Items[0].VersionNo != 2 || history.Items[0].ChangeType != "modified" ||
		history.Items[1].VersionNo != 1 || history.Items[1].ChangeType != "added" {
		t.Fatalf("a.txt 源文件历史 = %+v", history.Items)
	}

	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/source/files/history%s", arch.ID, sourceQuery("sub/c.txt")), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("读取重命名文件历史失败: %d %s", resp.StatusCode, data)
	}
	renamedHistory := decode[fileHistoryResponse](t, data)
	if len(renamedHistory.Items) != 2 || renamedHistory.Items[0].ChangeType != "renamed" ||
		renamedHistory.Items[0].OldPath != "sub/b.txt" || renamedHistory.Items[1].ChangeType != "added" {
		t.Fatalf("重命名文件历史 = %+v", renamedHistory.Items)
	}

	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/source/files/history%s", arch.ID, sourceQuery("new.txt")), nil, nil, false)
	if resp.StatusCode != http.StatusOK || len(decode[fileHistoryResponse](t, data).Items) != 0 {
		t.Fatalf("未备份新文件历史应为空: %d %s", resp.StatusCode, data)
	}
}
