export type AppMode = 'standalone' | 'fnos'

export interface PublicInfo {
  version: string
  mode: AppMode
  auth_source: 'local' | 'fnos'
  setup_required: boolean
  app_name: string
  locales: string[]
  default_locale: string
}

export interface User {
  id: number
  auth_source: 'local' | 'fnos'
  username: string
  display_name: string
  is_platform_admin: boolean
  is_disabled: boolean
  created_at: string
  updated_at: string
  last_login_at: string | null
}

export interface Me {
  user: User
  is_admin: boolean
  read_only: boolean
  mode: AppMode
}

export interface Settings {
  retention_days: number
}

export interface DirectoryEntry {
  name: string
  path: string
}

export interface DirectoryListing {
  path: string
  parent: string
  items: DirectoryEntry[]
}

export interface Paginated<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}

export interface ArchiveStats {
  total_files: number
  total_size: number
  added_count: number
  modified_count: number
  deleted_count: number
  renamed_count: number
  permission_changed_count: number
  unchanged_count: number
}

export type BackupStatus = '' | 'success' | 'failed'

export interface Archive {
  id: number
  name: string
  description: string
  data_dir: string
  backup_dir: string
  last_version: number
  last_backup_at: string | null
  last_backup_status: BackupStatus
  last_backup_error: string
  backing_up: boolean
  deleting_versions: boolean
  latest_dir_name: string
  stats: ArchiveStats | null
  created_by: number
  updated_by: number
  created_at: string
  updated_at: string
}

export interface ArchiveOperation {
  id: number
  op_type: string
  version_no: number | null
  status: 'success' | 'failed'
  operator_id: number
  operator_name: string
  detail: Record<string, unknown>
  error_message: string
  created_at: string
}

export type BackupTriggerType = 'manual' | 'scheduled'

export interface ArchiveVersion {
  version_no: number
  dir_name: string
  trigger_type: BackupTriggerType
  operator_id: number
  operator_name: string
  created_at: string
  finished_at: string
  total_files: number
  total_size: number
  physical_file_count: number
  physical_file_size: number
  added_count: number
  modified_count: number
  deleted_count: number
  renamed_count: number
  permission_changed_count: number
  unchanged_count: number
}

export interface ArchiveFileEntry {
  name: string
  path: string
  type: 'dir' | 'file'
  size?: number
  mtime?: string
  mode?: number
  file_hash?: string
  content_version?: number
}

export interface ArchiveDirListing {
  version_no: number
  path: string
  parent_path: string
  items: ArchiveFileEntry[]
}

export interface ArchiveSourceListing {
  path: string
  parent_path: string
  items: ArchiveFileEntry[]
}

export type FileChangeType = 'added' | 'modified' | 'deleted' | 'renamed' | 'permission_changed'

export interface ArchiveFileHistoryItem {
  version_no: number
  dir_name: string
  version_time: string
  change_type: FileChangeType
  path: string
  old_path: string
  size: number
  file_hash: string
  mode: number
  old_mode: number
  content_version: number
  downloadable: boolean
}

export interface ArchiveFileHistory {
  path: string
  items: ArchiveFileHistoryItem[]
}

export type BackupTaskTriggerType = 'interval' | 'daily' | 'weekly' | 'monthly'

export interface BackupTaskStage {
  position: number
  duration_days: number
  interval_days: number
}

export interface BackupTaskArchiveRef {
  id: number
  name: string
  data_dir: string
}

export interface BackupTask {
  id: number
  name: string
  description: string
  enabled: boolean
  trigger_type: BackupTaskTriggerType
  interval_minutes: number
  start_at: string | null
  time_of_day: string
  weekdays: number[]
  month_days: number[]
  archives: BackupTaskArchiveRef[]
  stages: BackupTaskStage[]
  next_run_at: string | null
  last_run_at: string | null
  created_by: number
  updated_by: number
  created_at: string
  updated_at: string
}

export type BackupRunStatus = 'running' | 'success' | 'partial_failed' | 'failed'

export type BackupRunArchiveStatus = 'pending' | 'success' | 'failed' | 'skipped'

export type BackupRecordAction = 'backup_create' | 'backup_delete'

export interface BackupRun {
  id: number
  task_id: number
  task_name: string
  status: BackupRunStatus
  started_at: string
  finished_at: string | null
  archive_count: number
  record_count: number
  error_message: string
}

export interface BackupRunRecord {
  id: number
  operation_log_id: number
  archive_id: number
  action: BackupRecordAction
  status: 'success' | 'failed'
  trigger_type: 'manual' | 'scheduled'
  version_no: number | null
  versions: number[]
  operator_id: number
  operator_name: string
  detail: Record<string, unknown>
  error_message: string
  created_at: string
}

export interface BackupRunArchive {
  id: number
  archive_id: number
  archive_name: string
  status: BackupRunArchiveStatus
  error_message: string
  records: BackupRunRecord[]
}

export interface BackupRunDetail extends BackupRun {
  archives: BackupRunArchive[]
}

export interface ArchiveBackupRecord {
  id: number
  action: BackupRecordAction
  status: 'success' | 'failed'
  trigger_type: 'manual' | 'scheduled'
  version_no: number | null
  versions: number[]
  task_id?: number
  task_name?: string
  task_run_id?: number
  operator_id: number
  operator_name: string
  detail: Record<string, unknown>
  error_message: string
  created_at: string
}
