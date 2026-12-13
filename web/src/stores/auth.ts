import { defineStore } from 'pinia'
import { authApi } from '@/api'
import type { Me } from '@/types'

export const useAuthStore = defineStore('auth', {
  state: () => ({
    me: null as Me | null,
    loaded: false,
  }),
  getters: {
    user: (state) => state.me?.user ?? null,
    isAdmin: (state) => state.me?.is_admin ?? false,
    readOnly: (state) => state.me?.read_only ?? true,
  },
  actions: {
    async fetchMe() {
      const { data } = await authApi.me()
      this.me = data
      this.loaded = true
      return data
    },
    async login(username: string, password: string) {
      const { data } = await authApi.login(username, password)
      this.me = data
      this.loaded = true
      return data
    },
    async setup(password: string, displayName: string) {
      const { data } = await authApi.setup(password, displayName)
      this.me = data
      this.loaded = true
      return data
    },
    async logout() {
      try {
        await authApi.logout()
      } finally {
        this.me = null
        this.loaded = false
      }
    },
    async changePassword(oldPassword: string, newPassword: string) {
      await authApi.changePassword(oldPassword, newPassword)
    },
  },
})
