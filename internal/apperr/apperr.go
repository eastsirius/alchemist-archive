package apperr

import (
	"errors"
	"net/http"
)

// Error 是带 HTTP 状态码与消息键的业务错误。
type Error struct {
	Status int
	Code   string
	Key    string
}

func (e *Error) Error() string { return e.Code }

// New 创建业务错误。
func New(status int, code, key string) *Error {
	return &Error{Status: status, Code: code, Key: key}
}

// From 提取业务错误，未知错误返回内部错误。
func From(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return Internal
}

var (
	Unauthorized         = New(http.StatusUnauthorized, "UNAUTHORIZED", "errors.unauthorized")
	Forbidden            = New(http.StatusForbidden, "FORBIDDEN", "errors.forbidden")
	NotFound             = New(http.StatusNotFound, "NOT_FOUND", "errors.not_found")
	InvalidRequest       = New(http.StatusBadRequest, "INVALID_REQUEST", "errors.invalid_request")
	Internal             = New(http.StatusInternalServerError, "INTERNAL", "errors.internal")
	InvalidCredentials   = New(http.StatusUnauthorized, "INVALID_CREDENTIALS", "errors.invalid_credentials")
	Disabled             = New(http.StatusForbidden, "DISABLED", "errors.disabled")
	SetupRequired        = New(http.StatusConflict, "SETUP_REQUIRED", "errors.setup_required")
	SetupCompleted       = New(http.StatusConflict, "SETUP_COMPLETED", "errors.setup_completed")
	NotAdmin             = New(http.StatusForbidden, "NOT_ADMIN", "errors.not_admin")
	UsernameExists       = New(http.StatusConflict, "USERNAME_EXISTS", "errors.username_exists")
	UserNotFound         = New(http.StatusNotFound, "USER_NOT_FOUND", "errors.user_not_found")
	UsernameInvalid      = New(http.StatusBadRequest, "USERNAME_INVALID", "errors.username_invalid")
	UsernameRequired     = New(http.StatusBadRequest, "USERNAME_REQUIRED", "errors.username_required")
	PasswordTooShort     = New(http.StatusBadRequest, "PASSWORD_TOO_SHORT", "errors.password_too_short")
	OldPasswordWrong     = New(http.StatusBadRequest, "OLD_PASSWORD_INCORRECT", "errors.old_password_incorrect")
	RateLimited          = New(http.StatusTooManyRequests, "RATE_LIMITED", "errors.rate_limited")
	CSRF                 = New(http.StatusForbidden, "CSRF", "errors.csrf")
	StandaloneOnly       = New(http.StatusBadRequest, "STANDALONE_ONLY", "errors.standalone_only")
	FnOSOnly             = New(http.StatusBadRequest, "FNOS_ONLY", "errors.fnos_only")
	CannotDisableSelf    = New(http.StatusBadRequest, "CANNOT_DISABLE_SELF", "errors.cannot_disable_self")
	LastAdmin            = New(http.StatusBadRequest, "LAST_ADMIN", "errors.last_admin")
	UserNotEditable      = New(http.StatusBadRequest, "USER_NOT_EDITABLE", "errors.user_not_editable")
	NameRequired         = New(http.StatusBadRequest, "NAME_REQUIRED", "errors.name_required")
	NameTooLong          = New(http.StatusBadRequest, "NAME_TOO_LONG", "errors.name_too_long")
	InvalidSetting       = New(http.StatusBadRequest, "INVALID_SETTING", "errors.invalid_setting")
	NotImplemented       = New(http.StatusNotImplemented, "NOT_IMPLEMENTED", "errors.not_implemented")
	DirectoryUnavailable = New(http.StatusBadRequest, "DIRECTORY_UNAVAILABLE", "errors.directory_unavailable")

	ArchiveNotFound      = New(http.StatusNotFound, "ARCHIVE_NOT_FOUND", "errors.archive_not_found")
	ArchiveNameExists    = New(http.StatusConflict, "ARCHIVE_NAME_EXISTS", "errors.archive_name_exists")
	ArchivePathInvalid   = New(http.StatusBadRequest, "ARCHIVE_PATH_INVALID", "errors.archive_path_invalid")
	ArchivePathConflict  = New(http.StatusConflict, "ARCHIVE_PATH_CONFLICT", "errors.archive_path_conflict")
	ArchivePathImmutable = New(http.StatusConflict, "ARCHIVE_PATH_IMMUTABLE", "errors.archive_path_immutable")
	ArchiveBusy          = New(http.StatusConflict, "ARCHIVE_BUSY", "errors.archive_busy")
	BackupInProgress     = New(http.StatusConflict, "BACKUP_IN_PROGRESS", "errors.backup_in_progress")
	BackupFailed         = New(http.StatusInternalServerError, "BACKUP_FAILED", "errors.backup_failed")

	ArchiveVersionNotFound   = New(http.StatusNotFound, "ARCHIVE_VERSION_NOT_FOUND", "errors.archive_version_not_found")
	ArchiveFileNotFound      = New(http.StatusNotFound, "ARCHIVE_FILE_NOT_FOUND", "errors.archive_file_not_found")
	ArchiveBackupUnavailable = New(http.StatusConflict, "ARCHIVE_BACKUP_UNAVAILABLE", "errors.archive_backup_unavailable")

	BackupTaskNotFound        = New(http.StatusNotFound, "BACKUP_TASK_NOT_FOUND", "errors.backup_task_not_found")
	BackupTaskNameExists      = New(http.StatusConflict, "BACKUP_TASK_NAME_EXISTS", "errors.backup_task_name_exists")
	BackupTaskArchiveConflict = New(http.StatusConflict, "BACKUP_TASK_ARCHIVE_CONFLICT", "errors.backup_task_archive_conflict")
	BackupTaskArchiveRequired = New(http.StatusBadRequest, "BACKUP_TASK_ARCHIVE_REQUIRED", "errors.backup_task_archive_required")
	BackupTaskScheduleInvalid = New(http.StatusBadRequest, "BACKUP_TASK_SCHEDULE_INVALID", "errors.backup_task_schedule_invalid")
	BackupTaskStageInvalid    = New(http.StatusBadRequest, "BACKUP_TASK_STAGE_INVALID", "errors.backup_task_stage_invalid")
	BackupRunNotFound         = New(http.StatusNotFound, "BACKUP_RUN_NOT_FOUND", "errors.backup_run_not_found")
)
