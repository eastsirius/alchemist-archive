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
