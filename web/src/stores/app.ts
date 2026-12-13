import { defineStore } from 'pinia'
import { authApi } from '@/api'
import type { PublicInfo } from '@/types'

export const useAppStore = defineStore('app', {
  state: () => ({
    info: null as PublicInfo | null,
    loaded: false,
  }),
  getters: {
    mode: (state): 'standalone' | 'fnos' => state.info?.mode ?? 'standalone',
    version: (state) => state.info?.version ?? '',
    setupRequired: (state) => state.info?.setup_required ?? false,
    appName: (state) => state.info?.app_name || '炼金术师的档案室',
  },
  actions: {
    async loadPublicInfo(force = false) {
      if (this.loaded && !force) {
        return this.info
      }
      const { data } = await authApi.publicInfo()
      this.info = data
      this.loaded = true
      return data
    },
  },
})
