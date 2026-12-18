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
  app_name: string
  archive_root: string
  retention_days: number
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
