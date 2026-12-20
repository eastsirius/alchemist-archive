package httpapi_test

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"gitee.com/eastsirius/alchemist-archive/internal/config"
)

type directoryListingResponse struct {
	Path   string `json:"path"`
	Parent string `json:"parent"`
	Items  []struct {
		Name string `json:"name"`
		Path string `json:"path"`
	} `json:"items"`
}

func TestAdminDirectoryListing(t *testing.T) {
	s := newTestServer(t, config.ModeStandalone)
	admin := setupAdmin(t, s)
	alice := setupNormalUser(t, s, admin)

	root := t.TempDir()
	for _, name := range []string{"alpha", "beta"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatalf("创建测试目录失败: %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("创建测试文件失败: %v", err)
	}

	resp, data := s.do(t, admin, http.MethodGet, "/api/v1/admin/fs/dirs?path="+url.QueryEscape(root), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("管理员列出目录状态码 = %d, body=%s", resp.StatusCode, data)
	}
	listing := decode[directoryListingResponse](t, data)
	if listing.Path != root || listing.Parent != filepath.Dir(root) {
		t.Fatalf("目录列表路径信息 = %+v", listing)
	}
	if len(listing.Items) != 2 || listing.Items[0].Name != "alpha" || listing.Items[1].Name != "beta" {
		t.Fatalf("目录列表条目 = %+v", listing.Items)
	}
	if listing.Items[0].Path != filepath.Join(root, "alpha") {
		t.Fatalf("子目录绝对路径 = %q", listing.Items[0].Path)
	}

	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "相对路径", path: "relative/dir"},
		{name: "目录不存在", path: filepath.Join(root, "missing")},
		{name: "非目录", path: filepath.Join(root, "file.txt")},
	} {
		resp, data := s.do(t, admin, http.MethodGet, "/api/v1/admin/fs/dirs?path="+url.QueryEscape(tc.path), nil, nil, false)
		if resp.StatusCode != http.StatusBadRequest || errorCode(t, data) != "DIRECTORY_UNAVAILABLE" {
			t.Fatalf("%s: 期望 400 DIRECTORY_UNAVAILABLE，实际 %d %s", tc.name, resp.StatusCode, data)
		}
	}

	resp, data = s.do(t, alice, http.MethodGet, "/api/v1/admin/fs/dirs?path="+url.QueryEscape(root), nil, nil, false)
	if resp.StatusCode != http.StatusForbidden || errorCode(t, data) != "NOT_ADMIN" {
		t.Fatalf("普通用户浏览目录应 403 NOT_ADMIN，实际 %d %s", resp.StatusCode, data)
	}
}
