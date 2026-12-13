import { writeFileSync } from 'node:fs'
import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const distGitkeep = fileURLToPath(new URL('../internal/webui/dist/.gitkeep', import.meta.url))

export default defineConfig({
  base: './',
  plugins: [
    vue(),
    {
      name: 'archive-dist-gitkeep',
      closeBundle() {
        // emptyOutDir 会清空 dist，保留占位文件以便未构建前端时 go:embed 仍可编译。
        writeFileSync(distGitkeep, '')
      },
    },
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  build: {
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
  },
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true,
      },
    },
  },
})
