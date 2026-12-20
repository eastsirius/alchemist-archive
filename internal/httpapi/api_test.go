package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/app"
	"gitee.com/eastsirius/alchemist-archive/internal/config"
)

type testServer struct {
	ts         *httptest.Server
	backupRoot string
}

type publicInfoResponse struct {
	Version       string `json:"version"`
	Mode          string `json:"mode"`
	SetupRequired bool   `json:"setup_required"`
	AppName       string `json:"app_name"`
}

type userView struct {
	ID              int64  `json:"id"`
	Username        string `json:"username"`
	DisplayName     string `json:"display_name"`
	AuthSource      string `json:"auth_source"`
	IsPlatformAdmin bool   `json:"is_platform_admin"`
	IsDisabled      bool   `json:"is_disabled"`
}

type meResponse struct {
	User     userView `json:"user"`
	IsAdmin  bool     `json:"is_admin"`
	ReadOnly bool     `json:"read_only"`
	Mode     string   `json:"mode"`
}

type userListResponse struct {
	Items []userView `json:"items"`
	Total int64      `json:"total"`
}

type settingsResponse struct {
	RetentionDays int `json:"retention_days"`
}

type emptyListResponse struct {
	Items []any `json:"items"`
	Total int64 `json:"total"`
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func newTestServer(t *testing.T, mode string) *testServer {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.AppMode = mode
	cfg.DataDir = dir
	cfg.DBPath = filepath.Join(dir, "db", "archive.db")
	cfg.BackupRoot = filepath.Join(dir, "backups")
	cfg.SessionTTL = time.Hour
	cfg.Version = "test"

	application, err := app.New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("创建测试应用失败: %v", err)
	}
	ts := httptest.NewServer(application.Router)
	t.Cleanup(func() {
		ts.Close()
		_ = application.Close()
	})
	return &testServer{ts: ts, backupRoot: cfg.BackupRoot}
}

func newClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("创建 Cookie Jar 失败: %v", err)
	}
	return &http.Client{Jar: jar}
}

func (s *testServer) do(t *testing.T, client *http.Client, method, path string, body any, headers map[string]string, withCSRF bool) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("序列化请求失败: %v", err)
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequest(method, s.ts.URL+path, reader)
	if err != nil {
		t.Fatalf("创建请求失败: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if withCSRF {
		req.Header.Set("X-CSRF-Token", s.csrf(client))
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	data, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("读取响应失败: %v", err)
	}
	return resp, data
}

func (s *testServer) csrf(client *http.Client) string {
	u, err := url.Parse(s.ts.URL + "/")
	if err != nil {
		return ""
	}
	for _, cookie := range client.Jar.Cookies(u) {
		if cookie.Name == "archive_csrf" {
			return cookie.Value
		}
	}
	return ""
}

func decode[T any](t *testing.T, data []byte) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("解析响应失败: %v, body=%s", err, string(data))
	}
	return out
}

func errorCode(t *testing.T, data []byte) string {
	t.Helper()
	return decode[errorResponse](t, data).Error.Code
}

func TestStandaloneFlow(t *testing.T) {
	s := newTestServer(t, config.ModeStandalone)
	admin := newClient(t)

	resp, data := s.do(t, admin, http.MethodGet, "/api/v1/system/public-info", nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("public-info 状态码 = %d, body=%s", resp.StatusCode, data)
	}
	info := decode[publicInfoResponse](t, data)
	if info.Mode != config.ModeStandalone || !info.SetupRequired {
		t.Fatalf("public-info = %+v", info)
	}
	if info.AppName == "" {
		t.Fatal("应用名称不能为空")
	}

	resp, data = s.do(t, admin, http.MethodPost, "/api/v1/setup/admin", map[string]any{
		"password":     "password123",
		"display_name": "管理员",
	}, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("初始化状态码 = %d, body=%s", resp.StatusCode, data)
	}
	adminMe := decode[meResponse](t, data)
	if !adminMe.IsAdmin || adminMe.ReadOnly {
		t.Fatalf("初始化管理员 = %+v", adminMe)
	}
	if s.csrf(admin) == "" {
		t.Fatal("初始化后应设置 CSRF Cookie")
	}

	resp, data = s.do(t, admin, http.MethodPost, "/api/v1/admin/users", map[string]any{
		"username":     "alice",
		"display_name": "Alice",
		"password":     "password123",
		"is_admin":     false,
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建用户状态码 = %d, body=%s", resp.StatusCode, data)
	}
	alice := decode[userView](t, data)
	if alice.Username != "alice" || alice.IsPlatformAdmin {
		t.Fatalf("创建的普通用户 = %+v", alice)
	}

	resp, data = s.do(t, admin, http.MethodGet, "/api/v1/admin/users", nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("用户列表状态码 = %d, body=%s", resp.StatusCode, data)
	}
	userList := decode[userListResponse](t, data)
	if userList.Total != 2 {
		t.Fatalf("用户总数 = %d, want 2", userList.Total)
	}

	resp, data = s.do(t, admin, http.MethodPost, "/api/v1/archives", map[string]any{}, nil, true)
	if resp.StatusCode != http.StatusBadRequest || errorCode(t, data) != "NAME_REQUIRED" {
		t.Fatalf("管理员提交空档案库参数应 400 NAME_REQUIRED，实际 %d %s", resp.StatusCode, data)
	}

	resp, data = s.do(t, admin, http.MethodPost, "/api/v1/backup-tasks/1/run", map[string]any{}, nil, true)
	if resp.StatusCode != http.StatusNotImplemented || errorCode(t, data) != "NOT_IMPLEMENTED" {
		t.Fatalf("管理员调用占位写接口 = %d %s", resp.StatusCode, data)
	}

	resp, data = s.do(t, admin, http.MethodPost, "/api/v1/archives", map[string]any{}, nil, false)
	if resp.StatusCode != http.StatusForbidden || errorCode(t, data) != "CSRF" {
		t.Fatalf("缺少 CSRF 应返回 403 CSRF，实际 %d %s", resp.StatusCode, data)
	}

	resp, data = s.do(t, admin, http.MethodGet, "/api/v1/admin/settings", nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("读取默认设置状态码 = %d, body=%s", resp.StatusCode, data)
	}
	if defaults := decode[settingsResponse](t, data); defaults.RetentionDays != 365 {
		t.Fatalf("默认备份记录保存天数 = %d, want 365", defaults.RetentionDays)
	}
	resp, data = s.do(t, admin, http.MethodPut, "/api/v1/admin/settings", map[string]any{
		"retention_days": 30,
	}, nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("保存设置状态码 = %d, body=%s", resp.StatusCode, data)
	}
	resp, data = s.do(t, admin, http.MethodGet, "/api/v1/admin/settings", nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("读取设置状态码 = %d, body=%s", resp.StatusCode, data)
	}
	saved := decode[settingsResponse](t, data)
	if saved.RetentionDays != 30 {
		t.Fatalf("保存后的设置 = %+v", saved)
	}
	resp, data = s.do(t, admin, http.MethodPut, "/api/v1/admin/settings", map[string]any{
		"retention_days": 0,
	}, nil, true)
	if resp.StatusCode != http.StatusBadRequest || errorCode(t, data) != "INVALID_SETTING" {
		t.Fatalf("非法保存天数应 400 INVALID_SETTING，实际 %d %s", resp.StatusCode, data)
	}

	aliceClient := newClient(t)
	resp, data = s.do(t, aliceClient, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "alice",
		"password": "password123",
	}, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("普通用户登录状态码 = %d, body=%s", resp.StatusCode, data)
	}
	aliceMe := decode[meResponse](t, data)
	if aliceMe.IsAdmin || !aliceMe.ReadOnly || aliceMe.User.Username != "alice" {
		t.Fatalf("普通用户 me = %+v", aliceMe)
	}

	resp, data = s.do(t, aliceClient, http.MethodGet, "/api/v1/archives", nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("普通用户读取档案库状态码 = %d, body=%s", resp.StatusCode, data)
	}
	list := decode[emptyListResponse](t, data)
	if list.Total != 0 || len(list.Items) != 0 {
		t.Fatalf("占位列表 = %+v", list)
	}

	resp, data = s.do(t, aliceClient, http.MethodPost, "/api/v1/archives", map[string]any{}, nil, true)
	if resp.StatusCode != http.StatusForbidden || errorCode(t, data) != "NOT_ADMIN" {
		t.Fatalf("普通用户写操作应 403 NOT_ADMIN，实际 %d %s", resp.StatusCode, data)
	}

	resp, data = s.do(t, aliceClient, http.MethodGet, "/api/v1/admin/users", nil, nil, false)
	if resp.StatusCode != http.StatusForbidden || errorCode(t, data) != "NOT_ADMIN" {
		t.Fatalf("普通用户访问用户管理应 403，实际 %d %s", resp.StatusCode, data)
	}

	resp, data = s.do(t, admin, http.MethodPatch, fmt.Sprintf("/api/v1/admin/users/%d", adminMe.User.ID), map[string]any{
		"is_admin": false,
	}, nil, true)
	if resp.StatusCode != http.StatusBadRequest || errorCode(t, data) != "LAST_ADMIN" {
		t.Fatalf("降级最后一个管理员应 400 LAST_ADMIN，实际 %d %s", resp.StatusCode, data)
	}

	resp, data = s.do(t, admin, http.MethodPatch, fmt.Sprintf("/api/v1/admin/users/%d", adminMe.User.ID), map[string]any{
		"is_disabled": true,
	}, nil, true)
	if resp.StatusCode != http.StatusBadRequest || errorCode(t, data) != "CANNOT_DISABLE_SELF" {
		t.Fatalf("禁用自己应 400 CANNOT_DISABLE_SELF，实际 %d %s", resp.StatusCode, data)
	}

	resp, data = s.do(t, admin, http.MethodPost, "/api/v1/auth/logout", nil, nil, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("登出状态码 = %d, body=%s", resp.StatusCode, data)
	}
	resp, _ = s.do(t, admin, http.MethodGet, "/api/v1/me", nil, nil, false)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("登出后 me 状态码 = %d", resp.StatusCode)
	}
}

func TestFnOSFlow(t *testing.T) {
	s := newTestServer(t, config.ModeFnOS)
	client := newClient(t)

	resp, data := s.do(t, client, http.MethodGet, "/api/v1/system/public-info", nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("public-info 状态码 = %d, body=%s", resp.StatusCode, data)
	}
	info := decode[publicInfoResponse](t, data)
	if info.Mode != config.ModeFnOS || info.SetupRequired {
		t.Fatalf("飞牛模式 public-info = %+v", info)
	}

	resp, data = s.do(t, client, http.MethodGet, "/api/v1/me", nil, nil, false)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("缺少网关头应 401，实际 %d %s", resp.StatusCode, data)
	}

	aliceHeaders := map[string]string{
		"X-Trim-Userid":   "u1",
		"X-Trim-Username": "alice",
		"X-Trim-Isadmin":  "false",
	}
	resp, data = s.do(t, client, http.MethodGet, "/api/v1/me", nil, aliceHeaders, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("飞牛用户首次访问状态码 = %d, body=%s", resp.StatusCode, data)
	}
	aliceMe := decode[meResponse](t, data)
	if aliceMe.IsAdmin || !aliceMe.ReadOnly || aliceMe.User.AuthSource != "fnos" {
		t.Fatalf("飞牛普通用户 = %+v", aliceMe)
	}
	aliceID := aliceMe.User.ID

	adminHeaders := map[string]string{
		"X-Trim-Userid":   "u-admin",
		"X-Trim-Username": "boss",
		"X-Trim-Isadmin":  "true",
	}
	resp, data = s.do(t, client, http.MethodGet, "/api/v1/me", nil, adminHeaders, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("飞牛管理员首次访问状态码 = %d, body=%s", resp.StatusCode, data)
	}
	adminMe := decode[meResponse](t, data)
	if !adminMe.IsAdmin || adminMe.ReadOnly {
		t.Fatalf("飞牛管理员 = %+v", adminMe)
	}
	bossID := adminMe.User.ID

	resp, data = s.do(t, client, http.MethodGet, "/api/v1/admin/users", nil, adminHeaders, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("飞牛管理员访问用户管理状态码 = %d, body=%s", resp.StatusCode, data)
	}
	userList := decode[userListResponse](t, data)
	if userList.Total != 2 {
		t.Fatalf("飞牛用户总数 = %d, want 2", userList.Total)
	}

	resp, data = s.do(t, client, http.MethodGet, "/api/v1/admin/users", nil, aliceHeaders, false)
	if resp.StatusCode != http.StatusForbidden || errorCode(t, data) != "NOT_ADMIN" {
		t.Fatalf("飞牛普通用户访问用户管理应 403，实际 %d %s", resp.StatusCode, data)
	}

	resp, data = s.do(t, client, http.MethodGet, "/api/v1/me", nil, map[string]string{
		"X-Trim-Userid":   "u2",
		"X-Trim-Username": "boss",
		"X-Trim-Isadmin":  "false",
	}, false)
	if resp.StatusCode != http.StatusConflict || errorCode(t, data) != "USERNAME_EXISTS" {
		t.Fatalf("飞牛用户名冲突应 409，实际 %d %s", resp.StatusCode, data)
	}

	resp, data = s.do(t, client, http.MethodPatch, fmt.Sprintf("/api/v1/admin/users/%d", bossID), map[string]any{
		"is_admin": false,
	}, adminHeaders, false)
	if resp.StatusCode != http.StatusBadRequest || errorCode(t, data) != "USER_NOT_EDITABLE" {
		t.Fatalf("修改飞牛管理员角色应 400 USER_NOT_EDITABLE，实际 %d %s", resp.StatusCode, data)
	}

	resp, data = s.do(t, client, http.MethodPatch, fmt.Sprintf("/api/v1/admin/users/%d", bossID), map[string]any{
		"is_disabled": true,
	}, adminHeaders, false)
	if resp.StatusCode != http.StatusBadRequest || errorCode(t, data) != "USER_NOT_EDITABLE" {
		t.Fatalf("禁用飞牛管理员应 400 USER_NOT_EDITABLE，实际 %d %s", resp.StatusCode, data)
	}

	resp, data = s.do(t, client, http.MethodPatch, fmt.Sprintf("/api/v1/admin/users/%d", aliceID), map[string]any{
		"is_disabled": true,
	}, adminHeaders, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("禁用飞牛普通用户状态码 = %d, body=%s", resp.StatusCode, data)
	}

	resp, data = s.do(t, client, http.MethodGet, "/api/v1/me", nil, aliceHeaders, false)
	if resp.StatusCode != http.StatusForbidden || errorCode(t, data) != "DISABLED" {
		t.Fatalf("已禁用飞牛用户应 403 DISABLED，实际 %d %s", resp.StatusCode, data)
	}
}
