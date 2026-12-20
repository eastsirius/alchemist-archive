<template>
  <section class="page">
    <div class="page-header">
      <div>
        <h1 class="page-title">{{ t('runs.title') }}</h1>
        <p class="page-subtitle">{{ t('runs.subtitle') }}</p>
      </div>
    </div>

    <el-card shadow="never" class="placeholder-card">
      <div class="table-toolbar">
        <el-input
          v-model="query"
          :placeholder="t('runs.searchPlaceholder')"
          clearable
          style="max-width: 260px"
          @keyup.enter="search"
          @clear="search"
        />
        <el-select v-model="statusFilter" style="width: 160px" @change="search">
          <el-option :label="t('runs.allStatuses')" value="" />
          <el-option :label="t('runs.statusRunning')" value="running" />
          <el-option :label="t('runs.statusSuccess')" value="success" />
          <el-option :label="t('runs.statusPartialFailed')" value="partial_failed" />
          <el-option :label="t('runs.statusFailed')" value="failed" />
        </el-select>
        <el-button :icon="Search" @click="search">{{ t('common.search') }}</el-button>
        <el-button :icon="Refresh" @click="load()">{{ t('common.refresh') }}</el-button>
      </div>

      <template v-if="!isMobile">
        <el-table v-loading="loading" :data="runs" stripe>
          <el-table-column prop="task_name" :label="t('runs.taskName')" min-width="150" show-overflow-tooltip />
          <el-table-column :label="t('runs.status')" width="110">
            <template #default="{ row }">
              <el-tag size="small" :type="runStatusType(row.status)" effect="plain">
                {{ runStatusLabel(row.status) }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('runs.startedAt')" width="165">
            <template #default="{ row }">{{ formatTime(row.started_at) }}</template>
          </el-table-column>
          <el-table-column :label="t('runs.finishedAt')" width="165">
            <template #default="{ row }">{{ formatTime(row.finished_at) }}</template>
          </el-table-column>
          <el-table-column :label="t('runs.duration')" width="120">
            <template #default="{ row }">{{ durationText(row.started_at, row.finished_at) }}</template>
          </el-table-column>
          <el-table-column prop="archive_count" :label="t('runs.archiveCount')" width="100" />
          <el-table-column prop="record_count" :label="t('runs.recordCount')" width="110" />
          <el-table-column :label="t('runs.actions')" width="90" fixed="right">
            <template #default="{ row }">
              <el-button link type="primary" @click="openDetail(row)">{{ t('runs.view') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
      </template>

      <template v-else>
        <div v-loading="loading" class="run-cards">
          <el-empty v-if="!runs.length && !loading" :description="t('runs.empty')" />
          <div v-for="row in runs" :key="row.id" class="run-card">
            <div class="run-card-header">
              <div class="task-name">{{ row.task_name || '—' }}</div>
              <el-tag size="small" :type="runStatusType(row.status)" effect="plain">
                {{ runStatusLabel(row.status) }}
              </el-tag>
            </div>
            <div class="run-card-row">
              <span class="run-card-label">{{ t('runs.startedAt') }}</span>
              <span class="run-card-value">{{ formatTime(row.started_at) }}</span>
            </div>
            <div class="run-card-row">
              <span class="run-card-label">{{ t('runs.finishedAt') }}</span>
              <span class="run-card-value">{{ formatTime(row.finished_at) }}</span>
            </div>
            <div class="run-card-row">
              <span class="run-card-label">{{ t('runs.duration') }}</span>
              <span class="run-card-value">{{ durationText(row.started_at, row.finished_at) }}</span>
            </div>
            <div class="run-card-row">
              <span class="run-card-label">{{ t('runs.archiveCount') }}</span>
              <span class="run-card-value">{{ row.archive_count }}</span>
            </div>
            <div class="run-card-row">
              <span class="run-card-label">{{ t('runs.recordCount') }}</span>
              <span class="run-card-value">{{ row.record_count }}</span>
            </div>
            <div v-if="row.error_message" class="run-card-row">
              <span class="run-card-label">{{ t('runs.errorMessage') }}</span>
              <span class="run-card-value error-text">{{ row.error_message }}</span>
            </div>
            <div class="run-card-actions">
              <el-button size="small" type="primary" plain @click="openDetail(row)">{{ t('runs.view') }}</el-button>
            </div>
          </div>
        </div>
      </template>

      <div class="pagination-row">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[10, 20, 50]"
          layout="total, sizes, prev, pager, next"
          @current-change="load()"
          @size-change="onSizeChange"
        />
      </div>
    </el-card>

    <el-drawer
      v-model="detailVisible"
      :title="t('runs.detailTitle')"
      :size="isMobile ? '94%' : '760px'"
    >
      <div v-loading="detailLoading" class="run-detail">
        <template v-if="detail">
          <el-descriptions :column="1" border>
            <el-descriptions-item :label="t('runs.taskName')">{{ detail.task_name || '—' }}</el-descriptions-item>
            <el-descriptions-item :label="t('runs.status')">
              <el-tag size="small" :type="runStatusType(detail.status)" effect="plain">
                {{ runStatusLabel(detail.status) }}
              </el-tag>
            </el-descriptions-item>
            <el-descriptions-item :label="t('runs.startedAt')">{{ formatTime(detail.started_at) }}</el-descriptions-item>
            <el-descriptions-item :label="t('runs.finishedAt')">{{ formatTime(detail.finished_at) }}</el-descriptions-item>
            <el-descriptions-item :label="t('runs.duration')">
              {{ durationText(detail.started_at, detail.finished_at) }}
            </el-descriptions-item>
            <el-descriptions-item v-if="detail.error_message" :label="t('runs.errorMessage')">
              <span class="error-text">{{ detail.error_message }}</span>
            </el-descriptions-item>
          </el-descriptions>

          <h3 class="detail-section-title">{{ t('runs.archivesTitle') }}</h3>
          <el-empty v-if="!detail.archives.length" :description="t('runs.noArchives')" />
          <div v-for="archive in detail.archives" :key="archive.id" class="archive-result">
            <div class="archive-result-header">
              <div>
                <span class="archive-result-name">{{ archive.archive_name || `#${archive.archive_id}` }}</span>
                <span class="sub-text"> #{{ archive.archive_id }}</span>
              </div>
              <el-tag size="small" :type="archiveStatusType(archive.status)" effect="plain">
                {{ archiveStatusLabel(archive.status) }}
              </el-tag>
            </div>
            <div v-if="archive.error_message" class="archive-result-error error-text">
              {{ archive.error_message }}
            </div>
            <div v-if="archive.records.length" class="record-list">
              <div v-for="record in archive.records" :key="record.id" class="record-item">
                <div class="record-head">
                  <el-tag size="small" :type="record.action === 'backup_create' ? 'primary' : 'danger'" effect="plain">
                    {{ actionLabel(record.action) }}
                  </el-tag>
                  <el-tag size="small" :type="record.status === 'success' ? 'success' : 'danger'" effect="plain">
                    {{ recordStatusLabel(record.status) }}
                  </el-tag>
                  <span class="sub-text">{{ formatTime(record.created_at) }}</span>
                </div>
                <div class="record-meta">
                  <span>{{ t('runs.triggerType') }}：{{ triggerLabel(record.trigger_type) }}</span>
                  <span>{{ t('runs.version') }}：{{ versionText(record) }}</span>
                  <span>{{ t('runs.operator') }}：{{ record.operator_name || '—' }}</span>
                </div>
                <div v-if="record.error_message" class="error-text">{{ record.error_message }}</div>
              </div>
            </div>
            <div v-else class="sub-text archive-no-records">{{ t('runs.noRecords') }}</div>
          </div>
        </template>
      </div>
    </el-drawer>
  </section>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { backupRecordApi } from '@/api'
import { errorMessage } from '@/api/client'
import type {
  BackupRecordAction,
  BackupRun,
  BackupRunArchiveStatus,
  BackupRunDetail,
  BackupRunRecord,
  BackupRunStatus,
} from '@/types'

const { t } = useI18n()

const loading = ref(false)
const runs = ref<BackupRun[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const query = ref('')
const statusFilter = ref('')

const detailVisible = ref(false)
const detailLoading = ref(false)
const detail = ref<BackupRunDetail | null>(null)

const isMobile = ref(false)
let mediaQuery: MediaQueryList | null = null
function onMediaChange(event: MediaQueryListEvent) {
  isMobile.value = event.matches
}

let pollTimer: number | undefined
let polling = false

onMounted(async () => {
  mediaQuery = window.matchMedia('(max-width: 900px)')
  isMobile.value = mediaQuery.matches
  mediaQuery.addEventListener('change', onMediaChange)
  await load()
})

onBeforeUnmount(() => {
  mediaQuery?.removeEventListener('change', onMediaChange)
  if (pollTimer) {
    window.clearInterval(pollTimer)
    pollTimer = undefined
  }
})

async function load(silent = false) {
  if (!silent) {
    loading.value = true
  }
  try {
    const { data } = await backupRecordApi.listRuns({
      query: query.value,
      status: statusFilter.value || undefined,
      page: page.value,
      page_size: pageSize.value,
    })
    runs.value = data.items
    total.value = data.total
    if (detailVisible.value && detail.value) {
      const current = data.items.find((item) => item.id === detail.value?.id)
      if (current) {
        detail.value = { ...detail.value, ...current }
      }
    }
  } catch (err) {
    if (!silent) {
      ElMessage.error(errorMessage(err))
    }
  } finally {
    if (!silent) {
      loading.value = false
    }
    syncPolling()
  }
}

function syncPolling() {
  const hasRunning = runs.value.some((item) => item.status === 'running')
  if (hasRunning && !pollTimer) {
    pollTimer = window.setInterval(pollTick, 2000)
  } else if (!hasRunning && pollTimer) {
    window.clearInterval(pollTimer)
    pollTimer = undefined
  }
}

async function pollTick() {
  if (polling) {
    return
  }
  polling = true
  try {
    await load(true)
  } finally {
    polling = false
  }
}

function search() {
  page.value = 1
  load()
}

function onSizeChange() {
  page.value = 1
  load()
}

async function openDetail(row: BackupRun) {
  detailVisible.value = true
  detail.value = null
  detailLoading.value = true
  try {
    const { data } = await backupRecordApi.getRun(row.id)
    detail.value = data
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    detailLoading.value = false
  }
}

function runStatusType(status: BackupRunStatus): 'warning' | 'success' | 'danger' | 'info' {
  switch (status) {
    case 'running':
    case 'partial_failed':
      return 'warning'
    case 'success':
      return 'success'
    case 'failed':
      return 'danger'
    default:
      return 'info'
  }
}

function runStatusLabel(status: BackupRunStatus): string {
  switch (status) {
    case 'running':
      return t('runs.statusRunning')
    case 'success':
      return t('runs.statusSuccess')
    case 'partial_failed':
      return t('runs.statusPartialFailed')
    case 'failed':
      return t('runs.statusFailed')
    default:
      return status
  }
}

function archiveStatusType(status: BackupRunArchiveStatus): 'warning' | 'success' | 'danger' | 'info' {
  switch (status) {
    case 'success':
      return 'success'
    case 'failed':
      return 'danger'
    case 'skipped':
    case 'pending':
    default:
      return 'info'
  }
}

function archiveStatusLabel(status: BackupRunArchiveStatus): string {
  switch (status) {
    case 'pending':
      return t('runs.archiveStatusPending')
    case 'success':
      return t('runs.archiveStatusSuccess')
    case 'failed':
      return t('runs.archiveStatusFailed')
    case 'skipped':
      return t('runs.archiveStatusSkipped')
    default:
      return status
  }
}

function actionLabel(action: BackupRecordAction): string {
  if (action === 'backup_create') {
    return t('runs.actionCreate')
  }
  if (action === 'backup_delete') {
    return t('runs.actionDelete')
  }
  return action
}

function triggerLabel(trigger: string): string {
  return trigger === 'scheduled' ? t('runs.triggerScheduled') : t('runs.triggerManual')
}

function recordStatusLabel(status: string): string {
  return status === 'success' ? t('runs.statusSuccess') : t('runs.statusFailed')
}

function versionText(record: Pick<BackupRunRecord, 'version_no' | 'versions'>): string {
  if (record.versions && record.versions.length > 0) {
    return record.versions.map((v) => `#${v}`).join('、')
  }
  if (record.version_no) {
    return `#${record.version_no}`
  }
  return '—'
}

function formatTime(value: string | null): string {
  if (!value) {
    return '—'
  }
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString('zh-CN')
}

function durationText(start: string, end: string | null): string {
  if (!end) {
    return '—'
  }
  const ms = new Date(end).getTime() - new Date(start).getTime()
  if (!Number.isFinite(ms) || ms < 0) {
    return '—'
  }
  const seconds = Math.round(ms / 1000)
  if (seconds < 60) {
    return `${seconds} 秒`
  }
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) {
    return `${minutes} 分 ${seconds % 60} 秒`
  }
  const hours = Math.floor(minutes / 60)
  return `${hours} 小时 ${minutes % 60} 分`
}
</script>

<style scoped>
.task-name {
  font-weight: 600;
}

.sub-text {
  color: var(--archive-muted);
  font-size: 12px;
}

.error-text {
  color: var(--archive-danger);
  font-size: 12px;
  word-break: break-all;
}

.run-cards {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 80px;
}

.run-card {
  padding: 14px;
  border: 1px solid var(--archive-border);
  border-radius: 12px;
  background: var(--archive-surface);
}

.run-card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 10px;
}

.run-card-row {
  display: flex;
  gap: 8px;
  padding: 3px 0;
  font-size: 13px;
}

.run-card-label {
  flex: 0 0 84px;
  color: var(--archive-muted);
}

.run-card-value {
  min-width: 0;
  flex: 1;
  word-break: break-all;
}

.run-card-actions {
  margin-top: 10px;
}

.run-detail {
  min-height: 160px;
}

.detail-section-title {
  margin: 20px 0 10px;
  font-size: 15px;
  font-weight: 600;
}

.archive-result {
  padding: 12px;
  margin-bottom: 12px;
  border: 1px solid var(--archive-border);
  border-radius: 12px;
  background: var(--archive-surface);
}

.archive-result-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 8px;
}

.archive-result-name {
  font-weight: 600;
}

.archive-result-error {
  margin-bottom: 8px;
}

.archive-no-records {
  padding: 6px 0;
}

.record-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 8px;
}

.record-item {
  padding: 10px;
  border-radius: 8px;
  background: var(--archive-bg);
}

.record-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}

.record-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  color: var(--archive-muted);
  font-size: 12px;
  line-height: 1.6;
}
</style>
