import api, { appBase } from './client'
import type {
  Archive,
  ArchiveDirListing,
  ArchiveFileHistory,
  ArchiveOperation,
  ArchiveBackupRecord,
  ArchiveSourceListing,
  ArchiveVersion,
  BackupRun,
  BackupRunDetail,
  BackupTask,
  BackupTaskTriggerType,
  DirectoryListing,
  Me,
  Paginated,
  PublicInfo,
  Settings,
  User,
} from '@/types'

export interface UserListParams {
  query?: string
  page?: number
  page_size?: number
}

export interface CreateUserPayload {
  username: string
  display_name: string
  password: string
  is_admin: boolean
}

export interface UpdateUserPayload {
  display_name?: string
  is_admin?: boolean
  is_disabled?: boolean
}

export const authApi = {
  publicInfo() {
    return api.get<PublicInfo>('/system/public-info')
  },
  me() {
    return api.get<Me>('/me')
  },
  login(username: string, password: string) {
    return api.post<Me>('/auth/login', { username, password })
  },
  setup(password: string, displayName: string) {
    return api.post<Me>('/setup/admin', { password, display_name: displayName })
  },
  logout() {
    return api.post('/auth/logout')
  },
  changePassword(oldPassword: string, newPassword: string) {
    return api.post('/auth/password', {
      old_password: oldPassword,
      new_password: newPassword,
    })
  },
}

export const adminApi = {
  listUsers(params: UserListParams = {}) {
    return api.get<Paginated<User>>('/admin/users', { params })
  },
  createUser(payload: CreateUserPayload) {
    return api.post<User>('/admin/users', payload)
  },
  updateUser(id: number, payload: UpdateUserPayload) {
    return api.patch<User>(`/admin/users/${id}`, payload)
  },
  resetPassword(id: number, password: string) {
    return api.post(`/admin/users/${id}/password`, { password })
  },
  getSettings() {
    return api.get<Settings>('/admin/settings')
  },
  saveSettings(settings: Settings) {
    return api.put<Settings>('/admin/settings', settings)
  },
  listDirectories(path?: string) {
    return api.get<DirectoryListing>('/admin/fs/dirs', {
      params: path ? { path } : {},
    })
  },
}

export interface ArchiveListParams {
  query?: string
  page?: number
  page_size?: number
}

export interface CreateArchivePayload {
  name: string
  description: string
  data_dir: string
}

export interface UpdateArchivePayload {
  name?: string
  description?: string
  data_dir?: string
}

export interface BackupTaskStagePayload {
  duration_days: number
  interval_days: number
}

export interface SaveBackupTaskPayload {
  name: string
  description: string
  enabled: boolean
  trigger_type: BackupTaskTriggerType
  interval_minutes: number
  start_at: string | null
  time_of_day: string
  weekdays: number[]
  month_days: number[]
  archive_ids: number[]
  stages: BackupTaskStagePayload[]
}

export interface BackupTaskListParams {
  query?: string
  page?: number
  page_size?: number
}

export interface BackupRunListParams {
  query?: string
  status?: string
  page?: number
  page_size?: number
}

export const backupRecordApi = {
  listRuns(params: BackupRunListParams = {}) {
    return api.get<Paginated<BackupRun>>('/backup-runs', { params })
  },
  getRun(id: number) {
    return api.get<BackupRunDetail>(`/backup-runs/${id}`)
  },
}

export const backupTaskApi = {
  listTasks(params: BackupTaskListParams = {}) {
    return api.get<Paginated<BackupTask>>('/backup-tasks', { params })
  },
  getTask(id: number) {
    return api.get<BackupTask>(`/backup-tasks/${id}`)
  },
  createTask(payload: SaveBackupTaskPayload) {
    return api.post<BackupTask>('/backup-tasks', payload)
  },
  updateTask(id: number, payload: SaveBackupTaskPayload) {
    return api.patch<BackupTask>(`/backup-tasks/${id}`, payload)
  },
  deleteTask(id: number) {
    return api.delete(`/backup-tasks/${id}`)
  },
}

export const archiveApi = {
  listArchives(params: ArchiveListParams = {}) {
    return api.get<Paginated<Archive>>('/archives', { params })
  },
  getArchive(id: number) {
    return api.get<Archive>(`/archives/${id}`)
  },
  createArchive(payload: CreateArchivePayload) {
    return api.post<Archive>('/archives', payload)
  },
  updateArchive(id: number, payload: UpdateArchivePayload) {
    return api.patch<Archive>(`/archives/${id}`, payload)
  },
  deleteArchive(id: number, deleteBackupData: boolean) {
    return api.delete(`/archives/${id}`, { params: { delete_backup_data: deleteBackupData } })
  },
  startBackup(id: number) {
    return api.post(`/archives/${id}/backups`)
  },
  listOperations(id: number, params: { page?: number; page_size?: number } = {}) {
    return api.get<Paginated<ArchiveOperation>>(`/archives/${id}/operations`, { params })
  },
  listBackupRecords(id: number, params: { page?: number; page_size?: number } = {}) {
    return api.get<Paginated<ArchiveBackupRecord>>(`/archives/${id}/backup-records`, { params })
  },
  listVersions(id: number, params: { page?: number; page_size?: number } = {}) {
    return api.get<Paginated<ArchiveVersion>>(`/archives/${id}/versions`, { params })
  },
  getVersion(id: number, versionNo: number) {
    return api.get<ArchiveVersion>(`/archives/${id}/versions/${versionNo}`)
  },
  listVersionFiles(id: number, versionNo: number, filePath = '') {
    return api.get<ArchiveDirListing>(`/archives/${id}/versions/${versionNo}/files`, {
      params: filePath ? { path: filePath } : {},
    })
  },
  listSourceFiles(id: number, filePath = '') {
    return api.get<ArchiveSourceListing>(`/archives/${id}/source/files`, {
      params: filePath ? { path: filePath } : {},
    })
  },
  getSourceFileHistory(id: number, filePath: string) {
    return api.get<ArchiveFileHistory>(`/archives/${id}/source/files/history`, {
      params: { path: filePath },
    })
  },
  sourceDownloadUrl(id: number, filePath: string) {
    const base = appBase()
    return `${base}api/v1/archives/${id}/source/download?path=${encodeURIComponent(filePath)}`
  },
  getFileHistory(id: number, params: { path: string; version?: number }) {
    return api.get<ArchiveFileHistory>(`/archives/${id}/files/history`, { params })
  },
  deleteVersions(id: number, versions: number[]) {
    return api.post(`/archives/${id}/versions/delete`, { versions })
  },
  downloadUrl(id: number, versionNo: number, filePath: string) {
    const base = appBase()
    return `${base}api/v1/archives/${id}/versions/${versionNo}/download?path=${encodeURIComponent(filePath)}`
  },
  listTasks() {
    return api.get<Paginated<unknown>>('/backup-tasks')
  },
  listRuns() {
    return api.get<Paginated<unknown>>('/backup-runs')
  },
}
