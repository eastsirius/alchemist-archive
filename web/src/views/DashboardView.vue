<template>
  <section class="page">
    <div class="page-header">
      <div>
        <h1 class="page-title">{{ t('dashboard.title') }}</h1>
        <p class="page-subtitle">{{ t('dashboard.subtitle') }}</p>
      </div>
      <el-tag :type="auth.isAdmin ? 'success' : 'info'" effect="plain">
        {{ auth.isAdmin ? t('common.adminReadWrite') : t('common.readOnly') }}
      </el-tag>
    </div>

    <el-row :gutter="16">
      <el-col :xs="24" :sm="12" :md="6" class="stat-col">
        <el-card shadow="never" class="stat-card">
          <div class="stat-label">{{ t('dashboard.archives') }}</div>
          <div class="stat-value">{{ counts.archives }}</div>
        </el-card>
      </el-col>
      <el-col :xs="24" :sm="12" :md="6" class="stat-col">
        <el-card shadow="never" class="stat-card">
          <div class="stat-label">{{ t('dashboard.tasks') }}</div>
          <div class="stat-value">{{ counts.tasks }}</div>
        </el-card>
      </el-col>
      <el-col :xs="24" :sm="12" :md="6" class="stat-col">
        <el-card shadow="never" class="stat-card">
          <div class="stat-label">{{ t('dashboard.runs') }}</div>
          <div class="stat-value">{{ counts.runs }}</div>
        </el-card>
      </el-col>
      <el-col :xs="24" :sm="12" :md="6" class="stat-col">
        <el-card shadow="never" class="stat-card">
          <div class="stat-label">{{ t('dashboard.lastBackup') }}</div>
          <div class="stat-value">{{ t('dashboard.noData') }}</div>
        </el-card>
      </el-col>
    </el-row>

    <el-row :gutter="16">
      <el-col :xs="24" :md="12" class="stat-col">
        <el-card shadow="never" class="stat-card">
          <template #header>{{ t('dashboard.currentUser') }}</template>
          <el-descriptions :column="1" border>
            <el-descriptions-item :label="t('users.username')">
              {{ auth.user?.username }}
            </el-descriptions-item>
            <el-descriptions-item :label="t('users.displayName')">
              {{ auth.user?.display_name }}
            </el-descriptions-item>
            <el-descriptions-item :label="t('dashboard.role')">
              {{ auth.isAdmin ? t('common.admin') : t('common.user') }}
            </el-descriptions-item>
            <el-descriptions-item :label="t('dashboard.mode')">
              {{ app.mode === 'fnos' ? t('common.fnosMode') : t('common.standaloneMode') }}
            </el-descriptions-item>
          </el-descriptions>
        </el-card>
      </el-col>
      <el-col :xs="24" :md="12" class="stat-col">
        <el-card shadow="never" class="stat-card">
          <template #header>{{ t('dashboard.frameworkReady') }}</template>
          <p class="page-subtitle">{{ t('dashboard.frameworkHint') }}</p>
          <el-tag effect="plain">{{ t('app.version') }} {{ app.version }}</el-tag>
        </el-card>
      </el-col>
    </el-row>
  </section>
</template>

<script setup lang="ts">
import { onMounted, reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { archiveApi } from '@/api'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const { t } = useI18n()
const app = useAppStore()
const auth = useAuthStore()

const counts = reactive({
  archives: 0,
  tasks: 0,
  runs: 0,
})

onMounted(async () => {
  try {
    const [archives, tasks, runs] = await Promise.all([
      archiveApi.listArchives(),
      archiveApi.listTasks(),
      archiveApi.listRuns(),
    ])
    counts.archives = archives.data.total
    counts.tasks = tasks.data.total
    counts.runs = runs.data.total
  } catch {
    /* 占位数据加载失败不阻断页面 */
  }
})
</script>
