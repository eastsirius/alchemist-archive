<template>
  <section class="page">
    <div class="page-header">
      <div>
        <h1 class="page-title">{{ t('tasks.title') }}</h1>
        <p class="page-subtitle">{{ t('tasks.subtitle') }}</p>
      </div>
      <el-button v-if="auth.isAdmin" type="primary" @click="openCreate">{{ t('tasks.create') }}</el-button>
    </div>

    <el-card shadow="never" class="placeholder-card">
      <div class="table-toolbar">
        <el-input
          v-model="query"
          :placeholder="t('tasks.searchPlaceholder')"
          clearable
          style="max-width: 280px"
          @keyup.enter="search"
          @clear="search"
        />
        <el-button :icon="Search" @click="search">{{ t('common.search') }}</el-button>
        <el-button :icon="Refresh" @click="load()">{{ t('common.refresh') }}</el-button>
      </div>

      <template v-if="!isMobile">
        <el-table v-loading="loading" :data="tasks" stripe>
          <el-table-column :label="t('tasks.name')" min-width="160">
            <template #default="{ row }">
              <div class="task-name">{{ row.name }}</div>
              <div v-if="row.description" class="task-desc">{{ row.description }}</div>
            </template>
          </el-table-column>
          <el-table-column :label="t('tasks.triggerType')" min-width="150">
            <template #default="{ row }">{{ triggerSummary(row) }}</template>
          </el-table-column>
          <el-table-column :label="t('tasks.archives')" min-width="150">
            <template #default="{ row }">
              <span v-if="row.archives.length">{{ archiveNames(row) }}</span>
              <span v-else class="sub-text">{{ t('tasks.noArchives') }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('tasks.stages')" min-width="200">
            <template #default="{ row }">
              <div v-for="(stage, index) in row.stages" :key="index" class="sub-text stage-line">
                {{ stageSummary(stage, index) }}
              </div>
            </template>
          </el-table-column>
          <el-table-column :label="t('common.status')" width="90">
            <template #default="{ row }">
              <el-tag size="small" :type="row.enabled ? 'success' : 'info'" effect="plain">
                {{ row.enabled ? t('tasks.statusEnabled') : t('tasks.statusDisabled') }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('tasks.nextRunAt')" width="180">
            <template #default="{ row }">
              <div>{{ row.enabled ? formatTime(row.next_run_at) : t('tasks.nextRunNone') }}</div>
              <div class="sub-text">{{ t('tasks.lastRunAt') }}：{{ formatTimeOrNone(row.last_run_at) }}</div>
            </template>
          </el-table-column>
          <el-table-column v-if="auth.isAdmin" :label="t('common.actions')" width="150" fixed="right">
            <template #default="{ row }">
              <el-button link type="primary" @click="openEdit(row)">{{ t('tasks.editAction') }}</el-button>
              <el-button link type="danger" @click="confirmDelete(row)">{{ t('tasks.deleteAction') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
      </template>

      <template v-else>
        <div v-loading="loading" class="task-cards">
          <el-empty v-if="!tasks.length && !loading" :description="t('tasks.empty')" />
          <div v-for="row in tasks" :key="row.id" class="task-card">
            <div class="task-card-header">
              <div>
                <div class="task-name">{{ row.name }}</div>
                <div v-if="row.description" class="task-desc">{{ row.description }}</div>
              </div>
              <el-tag size="small" :type="row.enabled ? 'success' : 'info'" effect="plain">
                {{ row.enabled ? t('tasks.statusEnabled') : t('tasks.statusDisabled') }}
              </el-tag>
            </div>
            <div class="task-card-row">
              <span class="task-card-label">{{ t('tasks.triggerType') }}</span>
              <span class="task-card-value">{{ triggerSummary(row) }}</span>
            </div>
            <div class="task-card-row">
              <span class="task-card-label">{{ t('tasks.archives') }}</span>
              <span class="task-card-value">{{ row.archives.length ? archiveNames(row) : t('tasks.noArchives') }}</span>
            </div>
            <div class="task-card-row">
              <span class="task-card-label">{{ t('tasks.stages') }}</span>
              <span class="task-card-value">
                <span v-for="(stage, index) in row.stages" :key="index" class="stage-line">
                  {{ stageSummary(stage, index) }}
                </span>
              </span>
            </div>
            <div class="task-card-row">
              <span class="task-card-label">{{ t('tasks.nextRunAt') }}</span>
              <span class="task-card-value">
                {{ row.enabled ? formatTime(row.next_run_at) : t('tasks.nextRunNone') }}
              </span>
            </div>
            <div class="task-card-row">
              <span class="task-card-label">{{ t('tasks.lastRunAt') }}</span>
              <span class="task-card-value">{{ formatTimeOrNone(row.last_run_at) }}</span>
            </div>
            <div v-if="auth.isAdmin" class="task-card-actions">
              <el-button size="small" @click="openEdit(row)">{{ t('tasks.editAction') }}</el-button>
              <el-button size="small" type="danger" plain @click="confirmDelete(row)">
                {{ t('tasks.deleteAction') }}
              </el-button>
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

    <BackupTaskEditorDialog
      v-model="editorVisible"
      :task="editingTask"
      :archives="archives"
      @saved="onSaved"
    />
  </section>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { archiveApi, backupTaskApi } from '@/api'
import { errorMessage } from '@/api/client'
import BackupTaskEditorDialog from '@/components/BackupTaskEditorDialog.vue'
import { useAuthStore } from '@/stores/auth'
import type { Archive, BackupTask, BackupTaskStage } from '@/types'

const { t } = useI18n()
const auth = useAuthStore()

const loading = ref(false)
const tasks = ref<BackupTask[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const query = ref('')
const archives = ref<Archive[]>([])

const editorVisible = ref(false)
const editingTask = ref<BackupTask | null>(null)

const isMobile = ref(false)
let mediaQuery: MediaQueryList | null = null
function onMediaChange(event: MediaQueryListEvent) {
  isMobile.value = event.matches
}

onMounted(async () => {
  mediaQuery = window.matchMedia('(max-width: 900px)')
  isMobile.value = mediaQuery.matches
  mediaQuery.addEventListener('change', onMediaChange)
  await load()
  if (auth.isAdmin) {
    loadArchives()
  }
})

onBeforeUnmount(() => {
  mediaQuery?.removeEventListener('change', onMediaChange)
})

async function load(silent = false) {
  if (!silent) {
    loading.value = true
  }
  try {
    const { data } = await backupTaskApi.listTasks({
      query: query.value,
      page: page.value,
      page_size: pageSize.value,
    })
    tasks.value = data.items
    total.value = data.total
  } catch (err) {
    if (!silent) {
      ElMessage.error(errorMessage(err))
    }
  } finally {
    if (!silent) {
      loading.value = false
    }
  }
}

async function loadArchives() {
  try {
    const { data } = await archiveApi.listArchives({ page: 1, page_size: 100 })
    archives.value = data.items
  } catch (err) {
    ElMessage.error(errorMessage(err))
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

function triggerSummary(task: BackupTask): string {
  switch (task.trigger_type) {
    case 'interval':
      return t('tasks.triggerSummaryInterval', { minutes: task.interval_minutes })
    case 'daily':
      return t('tasks.triggerSummaryDaily', { time: task.time_of_day })
    case 'weekly': {
      const days = [...task.weekdays].sort((a, b) => a - b).map((day) => t(`tasks.weekday${day}`)).join('、')
      return t('tasks.triggerSummaryWeekly', { days, time: task.time_of_day })
    }
    case 'monthly': {
      const days = [...task.month_days].sort((a, b) => a - b).join('、')
      return t('tasks.triggerSummaryMonthly', { days, time: task.time_of_day })
    }
    default:
      return task.trigger_type
  }
}

function stageSummary(stage: BackupTaskStage, index: number): string {
  if (index === 0 || stage.interval_days <= 0) {
    return t('tasks.stageSummary', { duration: stage.duration_days })
  }
  return t('tasks.stageSummaryInterval', {
    duration: stage.duration_days,
    interval: stage.interval_days,
  })
}

function archiveNames(task: BackupTask): string {
  return task.archives.map((archive) => archive.name).join('、')
}

function formatTime(value: string | null): string {
  if (!value) {
    return '—'
  }
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString('zh-CN')
}

function formatTimeOrNone(value: string | null): string {
  if (!value) {
    return t('tasks.lastRunNone')
  }
  return formatTime(value)
}

async function openCreate() {
  await loadArchives()
  editingTask.value = null
  editorVisible.value = true
}

async function openEdit(task: BackupTask) {
  await loadArchives()
  editingTask.value = task
  editorVisible.value = true
}

function onSaved() {
  load()
}

async function confirmDelete(task: BackupTask) {
  try {
    await ElMessageBox.confirm(t('tasks.deleteConfirm', { name: task.name }), t('tasks.deleteTitle'), {
      type: 'warning',
      confirmButtonText: t('tasks.deleteAction'),
      cancelButtonText: t('common.cancel'),
    })
  } catch {
    return
  }
  try {
    await backupTaskApi.deleteTask(task.id)
    ElMessage.success(t('tasks.deleted'))
    await load()
  } catch (err) {
    ElMessage.error(errorMessage(err))
  }
}
</script>

<style scoped>
.task-name {
  font-weight: 600;
}

.task-desc {
  margin-top: 2px;
  color: var(--archive-muted);
  font-size: 12px;
}

.sub-text {
  color: var(--archive-muted);
  font-size: 12px;
}

.stage-line {
  display: block;
}

.task-cards {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 80px;
}

.task-card {
  padding: 14px;
  border: 1px solid var(--archive-border);
  border-radius: 12px;
  background: var(--archive-surface);
}

.task-card-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 10px;
}

.task-card-row {
  display: flex;
  gap: 8px;
  padding: 4px 0;
  font-size: 13px;
}

.task-card-label {
  flex: 0 0 84px;
  color: var(--archive-muted);
}

.task-card-value {
  min-width: 0;
  flex: 1;
  word-break: break-all;
}

.task-card-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
}
</style>
