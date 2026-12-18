package backup

import "testing"

func TestBuildDiffUnchangedWhenAttrsMatch(t *testing.T) {
	prev := []FileRecord{{
		RelPath: "a.txt", Size: 3, FileHash: "hash-old", BirthTimeNS: 100, MtimeNS: 200, Mode: 0o644, ContentVersion: 1,
	}}
	scanned := []ScannedFile{{
		RelPath: "a.txt", Size: 3, BirthTimeNS: 100, MtimeNS: 200, Mode: 0o644,
	}}
	plan := BuildDiff(prev, scanned)
	if len(plan.Unchanged) != 1 || len(plan.Modified) != 0 || len(plan.PermissionChanged) != 0 {
		t.Fatalf("属性完全一致应判为未变更: %+v", plan)
	}
	if plan.Unchanged[0].ContentVersion != 1 || plan.Unchanged[0].Hash != "hash-old" {
		t.Fatalf("未变更记录应沿用旧版本: %+v", plan.Unchanged[0])
	}
}

func TestBuildDiffHashCompareWhenTimeDiffers(t *testing.T) {
	prev := []FileRecord{{
		RelPath: "same.txt", Size: 3, FileHash: "hash-1", BirthTimeNS: 100, MtimeNS: 200, Mode: 0o644, ContentVersion: 1,
	}, {
		RelPath: "changed.txt", Size: 3, FileHash: "hash-1", BirthTimeNS: 100, MtimeNS: 200, Mode: 0o644, ContentVersion: 1,
	}}
	scanned := []ScannedFile{{
		RelPath: "same.txt", Size: 3, BirthTimeNS: 100, MtimeNS: 300, Mode: 0o644, Hash: "hash-1",
	}, {
		RelPath: "changed.txt", Size: 3, BirthTimeNS: 100, MtimeNS: 300, Mode: 0o644, Hash: "hash-2",
	}}
	plan := BuildDiff(prev, scanned)
	if len(plan.Unchanged) != 1 || plan.Unchanged[0].Path != "same.txt" {
		t.Fatalf("hash 一致应判为未变更: %+v", plan.Unchanged)
	}
	if len(plan.Modified) != 1 || plan.Modified[0].Path != "changed.txt" {
		t.Fatalf("hash 不一致应判为修改: %+v", plan.Modified)
	}
	if plan.Modified[0].Hash != "hash-2" {
		t.Fatalf("修改记录应使用新 hash: %+v", plan.Modified[0])
	}
}

func TestBuildDiffSizeDiffModified(t *testing.T) {
	prev := []FileRecord{{RelPath: "a.txt", Size: 3, FileHash: "h", MtimeNS: 1, Mode: 0o644, ContentVersion: 1}}
	scanned := []ScannedFile{{RelPath: "a.txt", Size: 4, MtimeNS: 1, Mode: 0o644}}
	plan := BuildDiff(prev, scanned)
	if len(plan.Modified) != 1 {
		t.Fatalf("大小变化应判为修改: %+v", plan)
	}
	if plan.Modified[0].Hash != "" {
		t.Fatalf("大小变化的修改文件 hash 应在复制时计算: %+v", plan.Modified[0])
	}
}

func TestBuildDiffPermissionChange(t *testing.T) {
	prev := []FileRecord{{RelPath: "a.txt", Size: 3, FileHash: "h", MtimeNS: 1, Mode: 0o644, ContentVersion: 1}}
	scanned := []ScannedFile{{RelPath: "a.txt", Size: 3, MtimeNS: 1, Mode: 0o600}}
	plan := BuildDiff(prev, scanned)
	if len(plan.PermissionChanged) != 1 || len(plan.Unchanged) != 0 {
		t.Fatalf("仅权限变化应记录为权限变更: %+v", plan)
	}
	item := plan.PermissionChanged[0]
	if item.OldMode != 0o644 || item.Mode != 0o600 || item.ContentVersion != 1 {
		t.Fatalf("权限变更记录错误: %+v", item)
	}
}

func TestBuildDiffModifiedWithPermissionChange(t *testing.T) {
	prev := []FileRecord{{RelPath: "a.txt", Size: 3, FileHash: "h1", MtimeNS: 1, Mode: 0o644, ContentVersion: 1}}
	scanned := []ScannedFile{{RelPath: "a.txt", Size: 3, MtimeNS: 2, Mode: 0o600, Hash: "h2"}}
	plan := BuildDiff(prev, scanned)
	if len(plan.Modified) != 1 || len(plan.PermissionChanged) != 0 {
		t.Fatalf("内容与权限同时变化应归入修改: %+v", plan)
	}
	if plan.Modified[0].OldMode != 0o644 || plan.Modified[0].Mode != 0o600 {
		t.Fatalf("修改记录应保存新旧权限: %+v", plan.Modified[0])
	}
}

func TestBuildDiffRenameMatching(t *testing.T) {
	prev := []FileRecord{
		{RelPath: "old.txt", Size: 5, FileHash: "h1", MtimeNS: 1, Mode: 0o644, ContentVersion: 1},
		{RelPath: "del.txt", Size: 2, FileHash: "h2", MtimeNS: 1, Mode: 0o644, ContentVersion: 1},
	}
	scanned := []ScannedFile{
		{RelPath: "new.txt", Size: 5, MtimeNS: 3, Mode: 0o644, Hash: "h1"},
		{RelPath: "add.txt", Size: 4, MtimeNS: 3, Mode: 0o644, Hash: "h3"},
	}
	plan := BuildDiff(prev, scanned)
	if len(plan.Renamed) != 1 {
		t.Fatalf("应匹配出一条重命名: %+v", plan)
	}
	r := plan.Renamed[0]
	if r.OldPath != "old.txt" || r.Path != "new.txt" || r.ContentVersion != 1 {
		t.Fatalf("重命名记录错误: %+v", r)
	}
	if len(plan.Added) != 1 || plan.Added[0].Path != "add.txt" {
		t.Fatalf("新增记录错误: %+v", plan.Added)
	}
	if len(plan.Deleted) != 1 || plan.Deleted[0].Path != "del.txt" {
		t.Fatalf("删除记录错误: %+v", plan.Deleted)
	}
}

func TestBuildDiffRenameDuplicateOneToOne(t *testing.T) {
	prev := []FileRecord{
		{RelPath: "a/old1.txt", Size: 5, FileHash: "h1", MtimeNS: 1, Mode: 0o644, ContentVersion: 1},
		{RelPath: "a/old2.txt", Size: 5, FileHash: "h1", MtimeNS: 1, Mode: 0o644, ContentVersion: 1},
	}
	scanned := []ScannedFile{
		{RelPath: "b/new1.txt", Size: 5, MtimeNS: 2, Mode: 0o644, Hash: "h1"},
		{RelPath: "b/new2.txt", Size: 5, MtimeNS: 2, Mode: 0o644, Hash: "h1"},
		{RelPath: "b/new3.txt", Size: 5, MtimeNS: 2, Mode: 0o644, Hash: "h1"},
	}
	plan := BuildDiff(prev, scanned)
	if len(plan.Renamed) != 2 {
		t.Fatalf("相同内容文件应一一配对 2 条重命名，实际 %d", len(plan.Renamed))
	}
	if len(plan.Added) != 1 || len(plan.Deleted) != 0 {
		t.Fatalf("多出的新增应保留为新增: added=%d deleted=%d", len(plan.Added), len(plan.Deleted))
	}
	if plan.Renamed[0].OldPath != "a/old1.txt" || plan.Renamed[1].OldPath != "a/old2.txt" {
		t.Fatalf("配对顺序应确定: %+v", plan.Renamed)
	}
}
