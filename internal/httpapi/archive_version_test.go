package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/config"
)

type versionView struct {
	VersionNo         int64  `json:"version_no"`
	DirName           string `json:"dir_name"`
	TriggerType       string `json:"trigger_type"`
	OperatorID        int64  `json:"operator_id"`
	OperatorName      string `json:"operator_name"`
	CreatedAt         string `json:"created_at"`
	FinishedAt        string `json:"finished_at"`
	TotalFiles        int64  `json:"total_files"`
	TotalSize         int64  `json:"total_size"`
	PhysicalFileCount int64  `json:"physical_file_count"`
	PhysicalFileSize  int64  `json:"physical_file_size"`
	AddedCount        int64  `json:"added_count"`
	ModifiedCount     int64  `json:"modified_count"`
	DeletedCount      int64  `json:"deleted_count"`
	RenamedCount      int64  `json:"renamed_count"`
	PermissionChanged int64  `json:"permission_changed_count"`
	UnchangedCount    int64  `json:"unchanged_count"`
}

type versionListResponse struct {
	Items []versionView `json:"items"`
	Total int64         `json:"total"`
}

type fileEntryView struct {
	Name           string  `json:"name"`
	Path           string  `json:"path"`
	Type           string  `json:"type"`
	Size           *int64  `json:"size"`
	Mtime          *string `json:"mtime"`
	Mode           *uint32 `json:"mode"`
	FileHash       string  `json:"file_hash"`
	ContentVersion *int64  `json:"content_version"`
}

type dirListingResponse struct {
	VersionNo  int64           `json:"version_no"`
	Path       string          `json:"path"`
	ParentPath string          `json:"parent_path"`
	Items      []fileEntryView `json:"items"`
}

type fileHistoryItem struct {
	VersionNo      int64  `json:"version_no"`
	DirName        string `json:"dir_name"`
	VersionTime    string `json:"version_time"`
	ChangeType     string `json:"change_type"`
	Path           string `json:"path"`
	OldPath        string `json:"old_path"`
	Size           int64  `json:"size"`
	FileHash       string `json:"file_hash"`
	Mode           uint32 `json:"mode"`
	OldMode        uint32 `json:"old_mode"`
	ContentVersion int64  `json:"content_version"`
	Downloadable   bool   `json:"downloadable"`
}

type fileHistoryResponse struct {
	Path  string            `json:"path"`
	Items []fileHistoryItem `json:"items"`
}

func writeDataFile(t *testing.T, dataDir, rel, content string) {
	t.Helper()
	full := filepath.Join(dataDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("写入文件失败: %v", err)
	}
}

func triggerBackupAndWait(t *testing.T, s *testServer, admin *http.Client, archiveID, wantVersion int64) {
	t.Helper()
	resp, data := s.do(t, admin, http.MethodPost, fmt.Sprintf("/api/v1/archives/%d/backups", archiveID), nil, nil, true)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("触发备份失败: %d %s", resp.StatusCode, data)
	}
	waitForVersion(t, s, admin, archiveID, wantVersion)
}

func TestArchiveVersionViewing(t *testing.T) {
	s := newTestServer(t, config.ModeStandalone)
	admin := setupAdmin(t, s)
	alice := setupNormalUser(t, s, admin)

	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	backupDir := filepath.Join(root, "backup")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("创建数据目录失败: %v", err)
	}

	resp, data := s.do(t, admin, http.MethodPost, "/api/v1/archives", map[string]any{
		"name": "版本查看测试", "data_dir": dataDir, "backup_dir": backupDir,
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建档案库失败: %d %s", resp.StatusCode, data)
	}
	arch := decode[archiveView](t, data)
	archID := arch.ID

	// 无版本时
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions", archID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("空版本列表状态码 = %d", resp.StatusCode)
	}
	if list := decode[versionListResponse](t, data); list.Total != 0 || len(list.Items) != 0 {
		t.Fatalf("空版本列表 = %+v", list)
	}
	noVersionCases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions/1", archID)},
		{http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions/1/files", archID)},
		{http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/files/history?path=docs/a.txt", archID)},
		{http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions/1/download?path=docs/a.txt", archID)},
	}
	for _, tc := range noVersionCases {
		resp, data := s.do(t, admin, tc.method, tc.path, nil, nil, false)
		if resp.StatusCode != http.StatusConflict || errorCode(t, data) != "ARCHIVE_BACKUP_UNAVAILABLE" {
			t.Fatalf("无版本调用 %s 应 409 ARCHIVE_BACKUP_UNAVAILABLE，实际 %d %s", tc.path, resp.StatusCode, data)
		}
	}

	// 准备 v1 数据
	writeDataFile(t, dataDir, "docs/a.txt", "v1")
	writeDataFile(t, dataDir, "docs/old.txt", "move")
	writeDataFile(t, dataDir, "del.txt", "gone")
	writeDataFile(t, dataDir, ".hidden", "h")
	triggerBackupAndWait(t, s, admin, archID, 1)

	// 准备 v2 数据：修改 a、重命名 old->new、删除 del、b 保持
	writeDataFile(t, dataDir, "docs/a.txt", "v1-updated") // 长度 10
	if err := os.Rename(filepath.Join(dataDir, "docs", "old.txt"), filepath.Join(dataDir, "docs", "new.txt")); err != nil {
		t.Fatalf("重命名失败: %v", err)
	}
	if err := os.Remove(filepath.Join(dataDir, "del.txt")); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	triggerBackupAndWait(t, s, admin, archID, 2)

	// 准备 v3：再次重命名 new->latest（无其他变更）
	if err := os.Rename(filepath.Join(dataDir, "docs", "new.txt"), filepath.Join(dataDir, "docs", "latest.txt")); err != nil {
		t.Fatalf("重命名失败: %v", err)
	}
	triggerBackupAndWait(t, s, admin, archID, 3)

	// 版本列表（普通用户可读）
	resp, data = s.do(t, alice, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions", archID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("版本列表状态码 = %d %s", resp.StatusCode, data)
	}
	list := decode[versionListResponse](t, data)
	if list.Total != 3 || len(list.Items) != 3 {
		t.Fatalf("版本列表 = %+v", list)
	}
	if list.Items[0].VersionNo != 3 || list.Items[1].VersionNo != 2 || list.Items[2].VersionNo != 1 {
		t.Fatalf("版本列表应倒序: %+v", list.Items)
	}

	// 版本详情字段校验
	resp, data = s.do(t, alice, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions/1", archID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("版本详情状态码 = %d %s", resp.StatusCode, data)
	}
	v1 := decode[versionView](t, data)
	if v1.TriggerType != "manual" || v1.OperatorName != "管理员" || v1.CreatedAt == "" || v1.FinishedAt == "" {
		t.Fatalf("版本 1 基本信息错误: %+v", v1)
	}
	if v1.TotalFiles != 4 || v1.TotalSize != 2+4+4+1 || v1.PhysicalFileCount != 4 || v1.PhysicalFileSize != 11 {
		t.Fatalf("版本 1 文件统计错误: %+v", v1)
	}
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions/2", archID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("版本 2 详情状态码 = %d %s", resp.StatusCode, data)
	}
	v2 := decode[versionView](t, data)
	if v2.TotalFiles != 3 || v2.TotalSize != 10+4+1 || v2.PhysicalFileCount != 1 || v2.PhysicalFileSize != 10 {
		t.Fatalf("版本 2 文件统计错误: %+v", v2)
	}
	if v2.ModifiedCount != 1 || v2.RenamedCount != 1 || v2.DeletedCount != 1 || v2.UnchangedCount != 1 {
		t.Fatalf("版本 2 差异统计错误: %+v", v2)
	}
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions/3", archID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("版本 3 详情状态码 = %d %s", resp.StatusCode, data)
	}
	v3 := decode[versionView](t, data)
	if v3.PhysicalFileCount != 0 || v3.PhysicalFileSize != 0 || v3.RenamedCount != 1 {
		t.Fatalf("版本 3 统计错误: %+v", v3)
	}

	// 版本不存在
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions/99", archID), nil, nil, false)
	if resp.StatusCode != http.StatusNotFound || errorCode(t, data) != "ARCHIVE_VERSION_NOT_FOUND" {
		t.Fatalf("不存在版本应 404，实际 %d %s", resp.StatusCode, data)
	}

	// 目录浏览
	checkDir := func(version int64, dirPath string, wantNames []string) dirListingResponse {
		t.Helper()
		path := fmt.Sprintf("/api/v1/archives/%d/versions/%d/files", archID, version)
		if dirPath != "" {
			path += "?path=" + url.QueryEscape(dirPath)
		}
		resp, data := s.do(t, alice, http.MethodGet, path, nil, nil, false)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("目录列表 %d %q 失败: %d %s", version, dirPath, resp.StatusCode, data)
		}
		listing := decode[dirListingResponse](t, data)
		names := make([]string, 0, len(listing.Items))
		for _, item := range listing.Items {
			names = append(names, item.Name)
		}
		if strings.Join(names, ",") != strings.Join(wantNames, ",") {
			t.Fatalf("版本 %d 目录 %q 条目 = %v, want %v", version, dirPath, names, wantNames)
		}
		return listing
	}
	rootV1 := checkDir(1, "", []string{"docs", ".hidden", "del.txt"})
	if rootV1.Items[0].Type != "dir" || rootV1.Items[1].Type != "file" || rootV1.Items[1].Size == nil || *rootV1.Items[1].Size != 1 {
		t.Fatalf("v1 根目录条目属性错误: %+v", rootV1.Items)
	}
	checkDir(1, "docs", []string{"a.txt", "old.txt"})
	checkDir(2, "docs", []string{"a.txt", "new.txt"})
	v2a := checkDir(3, "docs", []string{"a.txt", "latest.txt"})
	if v2a.Path != "docs" || v2a.ParentPath != "" || v2a.Items[0].ContentVersion == nil || *v2a.Items[0].ContentVersion != 2 {
		t.Fatalf("v3 docs 目录信息错误: %+v", v2a)
	}
	checkDir(3, "docs", []string{"a.txt", "latest.txt"})
	subListing := checkDir(3, "docs", []string{"a.txt", "latest.txt"})
	if subListing.VersionNo != 3 || subListing.Path != "docs" {
		t.Fatalf("目录响应错误: %+v", subListing)
	}

	// 路径非法/不存在
	invalidPaths := []string{"../secret", "docs\\a.txt", "docs/../a.txt", "docs//a.txt"}
	for _, p := range invalidPaths {
		resp, data := s.do(t, admin, http.MethodGet,
			fmt.Sprintf("/api/v1/archives/%d/versions/1/files?path=%s", archID, url.QueryEscape(p)), nil, nil, false)
		if resp.StatusCode != http.StatusBadRequest || errorCode(t, data) != "ARCHIVE_PATH_INVALID" {
			t.Fatalf("非法路径 %q 应 400 ARCHIVE_PATH_INVALID，实际 %d %s", p, resp.StatusCode, data)
		}
	}
	for _, p := range []string{"nope", "docs/a.txt"} {
		resp, data := s.do(t, admin, http.MethodGet,
			fmt.Sprintf("/api/v1/archives/%d/versions/1/files?path=%s", archID, url.QueryEscape(p)), nil, nil, false)
		if resp.StatusCode != http.StatusNotFound || errorCode(t, data) != "ARCHIVE_FILE_NOT_FOUND" {
			t.Fatalf("不存在目录/文件路径 %q 应 404 ARCHIVE_FILE_NOT_FOUND，实际 %d %s", p, resp.StatusCode, data)
		}
	}

	// 文件历史：修改文件
	resp, data = s.do(t, alice, http.MethodGet,
		fmt.Sprintf("/api/v1/archives/%d/files/history?path=%s", archID, url.QueryEscape("docs/a.txt")), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("文件历史状态码 = %d %s", resp.StatusCode, data)
	}
	hist := decode[fileHistoryResponse](t, data)
	if len(hist.Items) != 2 || hist.Items[0].VersionNo != 2 || hist.Items[0].ChangeType != "modified" ||
		hist.Items[1].VersionNo != 1 || hist.Items[1].ChangeType != "added" {
		t.Fatalf("docs/a.txt 历史错误: %+v", hist)
	}
	if !hist.Items[0].Downloadable || hist.Items[0].Path != "docs/a.txt" {
		t.Fatalf("修改事件应可下载: %+v", hist.Items[0])
	}

	// 文件历史：重命名链路（latest.txt 追溯到 old.txt）
	resp, data = s.do(t, admin, http.MethodGet,
		fmt.Sprintf("/api/v1/archives/%d/files/history?path=%s", archID, url.QueryEscape("docs/latest.txt")), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("重命名链路历史状态码 = %d %s", resp.StatusCode, data)
	}
	renameHist := decode[fileHistoryResponse](t, data)
	if len(renameHist.Items) != 3 {
		t.Fatalf("重命名链路应有 3 条事件: %+v", renameHist.Items)
	}
	if renameHist.Items[0].VersionNo != 3 || renameHist.Items[0].ChangeType != "renamed" || renameHist.Items[0].OldPath != "docs/new.txt" ||
		renameHist.Items[1].VersionNo != 2 || renameHist.Items[1].ChangeType != "renamed" || renameHist.Items[1].OldPath != "docs/old.txt" ||
		renameHist.Items[2].VersionNo != 1 || renameHist.Items[2].ChangeType != "added" || renameHist.Items[2].Path != "docs/old.txt" {
		t.Fatalf("重命名链路历史错误: %+v", renameHist.Items)
	}

	// 已删除文件历史（通过版本 1 查询）
	resp, data = s.do(t, admin, http.MethodGet,
		fmt.Sprintf("/api/v1/archives/%d/files/history?path=%s&version=1", archID, url.QueryEscape("del.txt")), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("已删除文件历史状态码 = %d %s", resp.StatusCode, data)
	}
	delHist := decode[fileHistoryResponse](t, data)
	if len(delHist.Items) != 2 || delHist.Items[0].ChangeType != "deleted" || delHist.Items[0].Downloadable ||
		delHist.Items[1].ChangeType != "added" {
		t.Fatalf("已删除文件历史错误: %+v", delHist.Items)
	}

	// 当前版本不存在的文件查询历史
	resp, data = s.do(t, admin, http.MethodGet,
		fmt.Sprintf("/api/v1/archives/%d/files/history?path=del.txt", archID), nil, nil, false)
	if resp.StatusCode != http.StatusNotFound || errorCode(t, data) != "ARCHIVE_FILE_NOT_FOUND" {
		t.Fatalf("当前版本不存在文件查询历史应 404，实际 %d %s", resp.StatusCode, data)
	}

	// 下载：版本内容正确
	download := func(version int64, filePath string) (*http.Response, []byte) {
		t.Helper()
		u := fmt.Sprintf("/api/v1/archives/%d/versions/%d/download?path=%s", archID, version, url.QueryEscape(filePath))
		return s.do(t, alice, http.MethodGet, u, nil, nil, false)
	}
	dlCases := []struct {
		version int64
		path    string
		want    string
	}{
		{1, "docs/a.txt", "v1"},
		{2, "docs/a.txt", "v1-updated"},
		{1, "docs/old.txt", "move"},
		{2, "docs/new.txt", "move"},
		{3, "docs/latest.txt", "move"},
		{1, "del.txt", "gone"},
	}
	for _, tc := range dlCases {
		resp, body := download(tc.version, tc.path)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("下载版本 %d %s 失败: %d %s", tc.version, tc.path, resp.StatusCode, body)
		}
		if string(body) != tc.want {
			t.Fatalf("下载版本 %d %s 内容 = %q, want %q", tc.version, tc.path, string(body), tc.want)
		}
		disposition := resp.Header.Get("Content-Disposition")
		if !strings.Contains(disposition, "attachment") || !strings.Contains(disposition, "filename") {
			t.Fatalf("下载响应缺少 Content-Disposition: %q", disposition)
		}
		if ct := resp.Header.Get("Content-Type"); ct != "application/octet-stream" {
			t.Fatalf("下载 Content-Type = %q", ct)
		}
	}

	// 下载异常
	if resp, _ := download(2, "del.txt"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("已删除文件下载应 404，实际 %d", resp.StatusCode)
	}
	if resp, _ := download(2, "nope.txt"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("不存在文件下载应 404，实际 %d", resp.StatusCode)
	}
	if resp, _ := download(99, "docs/a.txt"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("不存在版本下载应 404，实际 %d", resp.StatusCode)
	}

	// 历史接口 JSON 字段检查（确保 detail 可解析为对象）
	resp, data = s.do(t, admin, http.MethodGet,
		fmt.Sprintf("/api/v1/archives/%d/files/history?path=%s&version=1", archID, url.QueryEscape("docs/old.txt")), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("按版本查询历史失败: %d %s", resp.StatusCode, data)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("历史响应 JSON 解析失败: %v", err)
	}
}

func waitVersionDeleteDone(t *testing.T, s *testServer, client *http.Client, archiveID int64) archiveView {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, data := s.do(t, client, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d", archiveID), nil, nil, false)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("读取档案库失败: %d %s", resp.StatusCode, data)
		}
		view := decode[archiveView](t, data)
		if !view.DeletingVersions {
			return view
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("等待版本删除完成超时")
	return archiveView{}
}

func requestVersionDelete(t *testing.T, s *testServer, client *http.Client, archiveID int64, versions []int64) *http.Response {
	t.Helper()
	resp, _ := s.do(t, client, http.MethodPost, fmt.Sprintf("/api/v1/archives/%d/versions/delete", archiveID),
		map[string]any{"versions": versions}, nil, true)
	return resp
}

func TestArchiveVersionDeleteFlow(t *testing.T) {
	s := newTestServer(t, config.ModeStandalone)
	admin := setupAdmin(t, s)
	alice := setupNormalUser(t, s, admin)

	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	backupDir := filepath.Join(root, "backup")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("创建数据目录失败: %v", err)
	}
	resp, data := s.do(t, admin, http.MethodPost, "/api/v1/archives", map[string]any{
		"name": "版本删除测试", "data_dir": dataDir, "backup_dir": backupDir,
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建档案库失败: %d %s", resp.StatusCode, data)
	}
	arch := decode[archiveView](t, data)
	archID := arch.ID

	// 无版本时删除返回 409
	resp = requestVersionDelete(t, s, admin, archID, []int64{1})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("无版本删除应 409，实际 %d", resp.StatusCode)
	}

	// v1
	writeDataFile(t, dataDir, "docs/a.txt", "A1")
	writeDataFile(t, dataDir, "docs/old.txt", "MOVE")
	writeDataFile(t, dataDir, "keep.txt", "K")
	triggerBackupAndWait(t, s, admin, archID, 1)
	// v2：修改 a、重命名 old->new
	writeDataFile(t, dataDir, "docs/a.txt", "A2-long")
	if err := os.Rename(filepath.Join(dataDir, "docs", "old.txt"), filepath.Join(dataDir, "docs", "new.txt")); err != nil {
		t.Fatalf("重命名失败: %v", err)
	}
	triggerBackupAndWait(t, s, admin, archID, 2)
	// v3：新增 last.txt
	writeDataFile(t, dataDir, "last.txt", "LAST")
	triggerBackupAndWait(t, s, admin, archID, 3)

	// 普通用户 403
	resp = requestVersionDelete(t, s, alice, archID, []int64{2})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("普通用户删除版本应 403，实际 %d", resp.StatusCode)
	}
	// 校验
	resp = requestVersionDelete(t, s, admin, archID, []int64{})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("空版本列表应 400，实际 %d", resp.StatusCode)
	}
	resp = requestVersionDelete(t, s, admin, archID, []int64{-1})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("非法版本号应 400，实际 %d", resp.StatusCode)
	}
	resp = requestVersionDelete(t, s, admin, archID, []int64{99})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("不存在版本应 404，实际 %d", resp.StatusCode)
	}
	// 确认校验失败无副作用
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions", archID), nil, nil, false)
	if list := decode[versionListResponse](t, data); list.Total != 3 {
		t.Fatalf("校验失败后版本总数应仍为 3: %+v", list)
	}

	// 删除中间版本 2
	resp = requestVersionDelete(t, s, admin, archID, []int64{2})
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("提交删除版本应 202，实际 %d", resp.StatusCode)
	}
	view := waitVersionDeleteDone(t, s, admin, archID)
	if view.LastVersion != 3 || view.DeletingVersions {
		t.Fatalf("删除中间版本后档案库状态错误: %+v", view)
	}

	resp, data = s.do(t, alice, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions", archID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("删除后版本列表状态码 = %d", resp.StatusCode)
	}
	list := decode[versionListResponse](t, data)
	if list.Total != 2 || list.Items[0].VersionNo != 3 || list.Items[1].VersionNo != 1 {
		t.Fatalf("删除中间版本后列表错误: %+v", list)
	}

	// 版本 3 统计包含迁入文件（last.txt 4 + a.txt 7）
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions/3", archID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("版本 3 详情失败: %d %s", resp.StatusCode, data)
	}
	v3 := decode[versionView](t, data)
	if v3.PhysicalFileCount != 2 || v3.PhysicalFileSize != 11 {
		t.Fatalf("版本 3 物理统计应包含迁入文件: %+v", v3)
	}

	// 版本 2 已不可访问
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions/2", archID), nil, nil, false)
	if resp.StatusCode != http.StatusNotFound || errorCode(t, data) != "ARCHIVE_VERSION_NOT_FOUND" {
		t.Fatalf("已删版本详情应 404，实际 %d %s", resp.StatusCode, data)
	}

	// 版本 3 下载依赖迁入内容的文件
	u := fmt.Sprintf("/api/v1/archives/%d/versions/3/download?path=%s", archID, url.QueryEscape("docs/a.txt"))
	resp, body := s.do(t, alice, http.MethodGet, u, nil, nil, false)
	if resp.StatusCode != http.StatusOK || string(body) != "A2-long" {
		t.Fatalf("删除中间版本后下载版本 3 文件失败: %d %q", resp.StatusCode, string(body))
	}
	// 版本 3 目录浏览（逻辑路径不含 .carried）
	u = fmt.Sprintf("/api/v1/archives/%d/versions/3/files?path=docs", archID)
	resp, data = s.do(t, admin, http.MethodGet, u, nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("版本 3 目录浏览失败: %d %s", resp.StatusCode, data)
	}
	dir := decode[dirListingResponse](t, data)
	if len(dir.Items) != 2 || dir.Items[0].Name != "a.txt" || dir.Items[1].Name != "new.txt" {
		t.Fatalf("版本 3 目录条目错误: %+v", dir.Items)
	}

	// 操作历史存在删除成功记录
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/operations?page=1&page_size=5", archID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("操作历史读取失败: %d %s", resp.StatusCode, data)
	}
	ops := decode[operationListResponse](t, data)
	if len(ops.Items) == 0 || ops.Items[0].OpType != "backup.delete" || ops.Items[0].Status != "success" {
		t.Fatalf("应记录删除成功日志: %+v", ops.Items)
	}

	// 删除最新版本 3，档案库 last_version 回退到 1
	resp = requestVersionDelete(t, s, admin, archID, []int64{3})
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("删除最新版本应 202，实际 %d", resp.StatusCode)
	}
	view = waitVersionDeleteDone(t, s, admin, archID)
	if view.LastVersion != 1 {
		t.Fatalf("删除最新版本后 last_version = %d, want 1", view.LastVersion)
	}
	resp, data = s.do(t, alice, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions", archID), nil, nil, false)
	list = decode[versionListResponse](t, data)
	if list.Total != 1 || list.Items[0].VersionNo != 1 {
		t.Fatalf("仅剩版本 1: %+v", list)
	}
	// 版本 1 仍可下载
	u = fmt.Sprintf("/api/v1/archives/%d/versions/1/download?path=%s", archID, url.QueryEscape("docs/old.txt"))
	resp, body = s.do(t, alice, http.MethodGet, u, nil, nil, false)
	if resp.StatusCode != http.StatusOK || string(body) != "MOVE" {
		t.Fatalf("删除最新版本后版本 1 下载失败: %d %q", resp.StatusCode, string(body))
	}

	// 删除全部剩余版本 [1]
	resp = requestVersionDelete(t, s, admin, archID, []int64{1})
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("删除全部版本应 202，实际 %d", resp.StatusCode)
	}
	view = waitVersionDeleteDone(t, s, admin, archID)
	if view.LastVersion != 0 || view.LastBackupAt != nil || view.LastBackupStatus != "" {
		t.Fatalf("全删后档案库状态应重置: %+v", view)
	}
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions", archID), nil, nil, false)
	if list := decode[versionListResponse](t, data); list.Total != 0 {
		t.Fatalf("全删后版本列表应为空: %+v", list)
	}
	// 版本目录与删除数据库备份已清空
	entries, _ := os.ReadDir(backupDir)
	for _, entry := range entries {
		if entry.Name() == ".db-backups" || entry.Name() == ".delete-staging" {
			t.Fatalf("全删后不应保留 %s", entry.Name())
		}
		if entry.IsDir() {
			t.Fatalf("全删后不应保留版本目录: %s", entry.Name())
		}
	}
	// 再删返回 409
	resp = requestVersionDelete(t, s, admin, archID, []int64{1})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("无版本再次删除应 409，实际 %d", resp.StatusCode)
	}
}
