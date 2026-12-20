package service

import (
	"testing"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

func TestBackupManagerRejectsConcurrentOperationsDuringDelete(t *testing.T) {
	m := newBackupManager(store.New(nil), t.TempDir())
	archive := &model.Archive{ID: 1, LastVersion: 1}
	actor := &model.User{ID: 1, Username: "admin"}

	m.mu.Lock()
	m.deleting[archive.ID] = func() {}
	m.mu.Unlock()

	if err := m.Start(archive, actor); err != apperr.ArchiveBusy {
		t.Fatalf("删除中启动备份应返回 ARCHIVE_BUSY，实际 %v", err)
	}
	validateCalled := false
	err := m.StartDelete(archive, []int64{1}, actor, func() error {
		validateCalled = true
		return nil
	})
	if err != apperr.ArchiveBusy || validateCalled {
		t.Fatalf("删除中再次删除应返回 ARCHIVE_BUSY 且不执行校验: err=%v validateCalled=%v", err, validateCalled)
	}

	m.mu.Lock()
	delete(m.deleting, archive.ID)
	m.running[archive.ID] = func() {}
	m.mu.Unlock()
	if err := m.StartDelete(archive, []int64{1}, actor, func() error { return nil }); err != apperr.ArchiveBusy {
		t.Fatalf("备份中删除版本应返回 ARCHIVE_BUSY，实际 %v", err)
	}
}

func TestBackupManagerDeleteValidationFailureReleasesLock(t *testing.T) {
	m := newBackupManager(store.New(nil), t.TempDir())
	archive := &model.Archive{ID: 2}
	actor := &model.User{ID: 1, Username: "admin"}
	err := m.StartDelete(archive, []int64{99}, actor, func() error {
		return apperr.ArchiveVersionNotFound
	})
	if err != apperr.ArchiveVersionNotFound {
		t.Fatalf("校验失败应返回对应错误，实际 %v", err)
	}
	if m.IsDeleting(archive.ID) {
		t.Fatal("校验失败后应释放删除锁")
	}
}
