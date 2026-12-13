import api from './client'
import type { Me, Paginated, PublicInfo, Settings, User } from '@/types'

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
}

export const archiveApi = {
  listArchives() {
    return api.get<Paginated<unknown>>('/archives')
  },
  listTasks() {
    return api.get<Paginated<unknown>>('/backup-tasks')
  },
  listRuns() {
    return api.get<Paginated<unknown>>('/backup-runs')
  },
}
