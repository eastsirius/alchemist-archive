import axios, { type AxiosError } from 'axios'

export function appBase(): string {
  const injected = window.__ARCHIVE_BASE__
  if (injected) {
    return injected.endsWith('/') ? injected : `${injected}/`
  }
  const base = document.querySelector('base')?.getAttribute('href') || '/'
  return base.endsWith('/') ? base : `${base}/`
}

export const api = axios.create({
  baseURL: `${appBase()}api/v1`,
  withCredentials: true,
  timeout: 20000,
})

function readCookie(name: string): string | null {
  const match = document.cookie.match(new RegExp(`(?:^|; )${name}=([^;]*)`))
  return match ? decodeURIComponent(match[1]) : null
}

api.interceptors.request.use((config) => {
  const method = (config.method || 'get').toLowerCase()
  if (!['get', 'head', 'options'].includes(method)) {
    const csrf = readCookie('archive_csrf')
    if (csrf) {
      config.headers = config.headers || {}
      config.headers['X-CSRF-Token'] = csrf
    }
  }
  return config
})

export interface ApiErrorBody {
  error?: {
    code?: string
    message?: string
    message_key?: string
  }
}

export function errorMessage(err: unknown): string {
  const axiosErr = err as AxiosError<ApiErrorBody>
  if (axiosErr?.response?.data?.error?.message) {
    return axiosErr.response.data.error.message
  }
  if (axiosErr?.message) {
    return axiosErr.message
  }
  return '操作失败'
}

export function errorCode(err: unknown): string {
  const axiosErr = err as AxiosError<ApiErrorBody>
  return axiosErr?.response?.data?.error?.code || ''
}

export function errorStatus(err: unknown): number {
  const axiosErr = err as AxiosError
  return axiosErr?.response?.status || 0
}

export default api
