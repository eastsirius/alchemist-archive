<template>
  <section class="page">
    <div class="page-header">
      <div>
        <h1 class="page-title">{{ t('archives.title') }}</h1>
        <p class="page-subtitle">{{ t('archives.subtitle') }}</p>
      </div>
      <el-button v-if="auth.isAdmin" type="primary" @click="openCreate">{{ t('archives.create') }}</el-button>
    </div>

    <el-card shadow="never" class="placeholder-card">
      <div class="table-toolbar">
        <el-input
          v-model="query"
          :placeholder="t('archives.searchPlaceholder')"
          clearable
          style="max-width: 280px"
          @keyup.enter="search"
          @clear="search"
        />
        <el-button :icon="Search" @click="search">{{ t('common.search') }}</el-button>
        <el-button :icon="Refresh" @click="load()">{{ t('common.refresh') }}</el-button>
      </div>

      <template v-if="!isMobile">
        <el-table v-loading="loading" :data="archives" stripe>
          <el-table-column prop="name" :label="t('archives.name')" min-width="140">
            <template #default="{ row }">
              <div class="archive-name">{{ row.name }}</div>
              <div v-if="row.description" class="archive-desc">{{ row.description }}</div>
            </template>
          </el-table-column>
          <el-table-column prop="data_dir" :label="t('archives.dataDir')" min-width="180" show-overflow-tooltip />
          <el-table-column prop="backup_dir" :label="t('archives.backupDir')" min-width="180" show-overflow-tooltip />
          <el-table-column :label="t('archives.latestVersion')" width="150">
            <template #default="{ row }">
              <template v-if="row.last_version > 0">
                <div>#{{ row.last_version }}</div>
                <div class="sub-text">{{ row.latest_dir_name }}</div>
              </template>
              <span v-else class="sub-text">{{ t('archives.latestVersionNone') }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('archives.fileCount')" width="140">
            <template #default="{ row }">
              <template v-if="row.stats">
                <div>{{ row.stats.total_files }}</div>
                <div class="sub-text">{{ formatSize(row.stats.total_size) }}</div>
              </template>
              <span v-else>—</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('archives.backupStatus')" width="150">
            <template #default="{ row }">
              <el-tag size="small" :type="statusType(row)" effect="plain">{{ statusLabel(row) }}</el-tag>
              <div class="sub-text">{{ formatTime(row.last_backup_at) }}</div>
            </template>
          </el-table-column>
          <el-table-column :label="t('archives.actions')" width="340" fixed="right">
            <template #default="{ row }">
              <el-button link type="primary" @click="openDetail(row)">{{ t('archives.view') }}</el-button>
              <el-button link type="primary" @click="openVersions(row)">{{ t('archiveVersions.viewBackups') }}</el-button>
              <template v-if="auth.isAdmin">
                <el-button link type="primary" :disabled="row.backing_up || row.deleting_versions" @click="triggerBackup(row)">
                  {{ t('archives.backupNow') }}
                </el-button>
                <el-button link type="primary" :disabled="row.backing_up || row.deleting_versions" @click="openEdit(row)">
                  {{ t('archives.editAction') }}
                </el-button>
                <el-button link type="danger" :disabled="row.backing_up || row.deleting_versions" @click="openDelete(row)">
                  {{ t('archives.deleteAction') }}
                </el-button>
              </template>
            </template>
          </el-table-column>
        </el-table>
      </template>

      <template v-else>
        <div v-loading="loading" class="archive-cards">
          <el-empty v-if="!archives.length && !loading" :description="t('archives.noArchives')" />
          <div v-for="row in archives" :key="row.id" class="archive-card">
            <div class="archive-card-header">
              <div>
                <div class="archive-name">{{ row.name }}</div>
                <div v-if="row.description" class="archive-desc">{{ row.description }}</div>
              </div>
              <el-tag size="small" :type="statusType(row)" effect="plain">{{ statusLabel(row) }}</el-tag>
            </div>
            <div class="archive-card-row">
              <span class="archive-card-label">{{ t('archives.dataDir') }}</span>
              <span class="archive-card-value">{{ row.data_dir }}</span>
            </div>
            <div class="archive-card-row">
              <span class="archive-card-label">{{ t('archives.backupDir') }}</span>
              <span class="archive-card-value">{{ row.backup_dir }}</span>
            </div>
            <div class="archive-card-row">
              <span class="archive-card-label">{{ t('archives.latestVersion') }}</span>
              <span class="archive-card-value">
                <template v-if="row.last_version > 0">#{{ row.last_version }} · {{ row.latest_dir_name }}</template>
                <template v-else>{{ t('archives.latestVersionNone') }}</template>
              </span>
            </div>
            <div class="archive-card-row">
              <span class="archive-card-label">{{ t('archives.fileCount') }}</span>
              <span class="archive-card-value">
                {{ row.stats ? `${row.stats.total_files} · ${formatSize(row.stats.total_size)}` : '—' }}
              </span>
            </div>
            <div class="archive-card-row">
              <span class="archive-card-label">{{ t('archives.lastBackupAt') }}</span>
              <span class="archive-card-value">{{ formatTime(row.last_backup_at) }}</span>
            </div>
            <div class="archive-card-actions">
              <el-button size="small" @click="openDetail(row)">{{ t('archives.view') }}</el-button>
              <el-button size="small" type="primary" plain @click="openVersions(row)">
                {{ t('archiveVersions.viewBackups') }}
              </el-button>
              <template v-if="auth.isAdmin">
                <el-button size="small" type="primary" :disabled="row.backing_up || row.deleting_versions" @click="triggerBackup(row)">
                  {{ t('archives.backupNow') }}
                </el-button>
                <el-button size="small" :disabled="row.backing_up || row.deleting_versions" @click="openEdit(row)">
                  {{ t('archives.editAction') }}
                </el-button>
                <el-button size="small" type="danger" plain :disabled="row.backing_up || row.deleting_versions" @click="openDelete(row)">
                  {{ t('archives.deleteAction') }}
                </el-button>
              </template>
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

    <el-dialog v-model="formVisible" :title="editing ? t('archives.editTitle') : t('archives.createTitle')" width="520px">
      <el-form ref="formRef" :model="form" :rules="formRules" label-position="top">
        <el-form-item :label="t('archives.name')" prop="name">
          <el-input v-model="form.name" maxlength="64" autocomplete="off" />
        </el-form-item>
        <el-form-item :label="t('archives.description')" prop="description">
          <el-input v-model="form.description" type="textarea" :rows="2" maxlength="512" />
        </el-form-item>
        <el-form-item :label="t('archives.dataDir')" prop="data_dir">
          <el-input
            v-model="form.data_dir"
            :placeholder="t('archives.dataDirPlaceholder')"
            :disabled="dirLocked"
            readonly
            autocomplete="off"
          >
            <template #append>
              <el-button :disabled="dirLocked" @click="openDirectoryPicker">
                {{ t('archives.selectDirectory') }}
              </el-button>
            </template>
          </el-input>
        </el-form-item>
        <p class="form-hint">{{ backupDirHint }}</p>
        <el-alert
          v-if="dirLocked"
          type="info"
          :closable="false"
          style="margin-top: 10px"
          :title="t('archives.pathImmutableHint')"
        />
      </el-form>
      <template #footer>
        <el-button @click="formVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="formSubmitting" @click="submitForm">
          {{ editing ? t('common.save') : t('common.create') }}
        </el-button>
      </template>
    </el-dialog>

    <DirectoryPickerDialog
      v-model="pickerVisible"
      :initial-path="pickerInitialPath"
      :title="t('archives.selectDirectory')"
      @select="onDirectorySelected"
    />

    <el-dialog v-model="deleteVisible" :title="t('archives.deleteTitle')" width="480px">
      <template v-if="deleteTarget">
        <p class="delete-prompt">{{ t('archives.deletePrompt', { name: deleteTarget.name }) }}</p>
        <el-radio-group v-model="deleteMode" class="delete-options">
          <el-radio value="keep">{{ t('archives.deleteKeep') }}</el-radio>
          <el-radio value="delete">{{ t('archives.deleteDelete') }}</el-radio>
        </el-radio-group>
        <el-alert
          :type="deleteMode === 'delete' ? 'error' : 'info'"
          :closable="false"
          :title="deleteMode === 'delete' ? t('archives.deleteDeleteHint') : t('archives.deleteKeepHint')"
        />
      </template>
      <template #footer>
        <el-button @click="deleteVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="danger" :loading="deleteSubmitting" @click="confirmDelete">
          {{ t('archives.deleteConfirm') }}
        </el-button>
      </template>
    </el-dialog>

    <el-drawer v-model="detailVisible" :title="t('archives.detailTitle')" :size="isMobile ? '92%' : '600px'">
      <template v-if="detail">
        <el-descriptions :column="1" border>
          <el-descriptions-item :label="t('archives.name')">{{ detail.name }}</el-descriptions-item>
          <el-descriptions-item :label="t('archives.description')">
            {{ detail.description || t('archives.noDescription') }}
          </el-descriptions-item>
          <el-descriptions-item :label="t('archives.dataDir')">{{ detail.data_dir }}</el-descriptions-item>
          <el-descriptions-item :label="t('archives.backupDir')">{{ detail.backup_dir }}</el-descriptions-item>
          <el-descriptions-item :label="t('archives.latestVersion')">
            <template v-if="detail.last_version > 0">
              #{{ detail.last_version }} · {{ detail.latest_dir_name }}
            </template>
            <template v-else>{{ t('archives.latestVersionNone') }}</template>
          </el-descriptions-item>
          <el-descriptions-item :label="t('archives.backupStatus')">
            <el-tag size="small" :type="statusType(detail)" effect="plain">{{ statusLabel(detail) }}</el-tag>
            <span v-if="detail.last_backup_status === 'failed' && detail.last_backup_error" class="detail-error">
              {{ detail.last_backup_error }}
            </span>
          </el-descriptions-item>
          <el-descriptions-item :label="t('archives.lastBackupAt')">
            {{ formatTime(detail.last_backup_at) }}
          </el-descriptions-item>
        </el-descriptions>

        <template v-if="detail.stats">
          <h3 class="detail-section-title">{{ t('archives.statsTitle') }}</h3>
          <el-descriptions :column="2" border>
            <el-descriptions-item :label="t('archives.fileCount')">{{ detail.stats.total_files }}</el-descriptions-item>
            <el-descriptions-item :label="t('archives.totalSize')">
              {{ formatSize(detail.stats.total_size) }}
            </el-descriptions-item>
            <el-descriptions-item :label="t('archives.added')">{{ detail.stats.added_count }}</el-descriptions-item>
            <el-descriptions-item :label="t('archives.modified')">{{ detail.stats.modified_count }}</el-descriptions-item>
            <el-descriptions-item :label="t('archives.deleted')">{{ detail.stats.deleted_count }}</el-descriptions-item>
            <el-descriptions-item :label="t('archives.renamed')">{{ detail.stats.renamed_count }}</el-descriptions-item>
            <el-descriptions-item :label="t('archives.permissionChanged')">
              {{ detail.stats.permission_changed_count }}
            </el-descriptions-item>
            <el-descriptions-item :label="t('archives.unchanged')">
              {{ detail.stats.unchanged_count }}
            </el-descriptions-item>
          </el-descriptions>
        </template>

        <el-tabs v-model="detailTab" class="detail-tabs">
          <el-tab-pane :label="t('archiveBackupRecords.recordsTab')" name="backup-records">
            <div class="detail-ops-header">
              <span />
              <el-button size="small" :icon="Refresh" @click="loadBackupRecords()">
                {{ t('archiveBackupRecords.refresh') }}
              </el-button>
            </div>
            <el-table v-loading="recordsLoading" :data="backupRecords" size="small" stripe>
              <el-table-column :label="t('archiveBackupRecords.time')" width="150">
                <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
              </el-table-column>
              <el-table-column :label="t('archiveBackupRecords.action')" width="100">
                <template #default="{ row }">{{ backupRecordActionLabel(row.action) }}</template>
              </el-table-column>
              <el-table-column :label="t('archiveBackupRecords.triggerType')" width="100">
                <template #default="{ row }">{{ backupRecordTriggerLabel(row.trigger_type) }}</template>
              </el-table-column>
              <el-table-column :label="t('archiveBackupRecords.status')" width="80">
                <template #default="{ row }">
                  <el-tag size="small" :type="row.status === 'success' ? 'success' : 'danger'" effect="plain">
                    {{ row.status === 'success' ? t('archives.opSuccess') : t('archives.opFailed') }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column :label="t('archiveBackupRecords.version')" width="90">
                <template #default="{ row }">{{ backupRecordVersion(row) }}</template>
              </el-table-column>
              <el-table-column :label="t('archiveBackupRecords.operator')" width="100">
                <template #default="{ row }">{{ row.operator_name || '—' }}</template>
              </el-table-column>
              <el-table-column :label="t('archiveBackupRecords.result')" min-width="150">
                <template #default="{ row }">
                  <span v-if="row.error_message" class="detail-error">{{ row.error_message }}</span>
                  <span v-else>{{ opSummary(row) }}</span>
                </template>
              </el-table-column>
            </el-table>
            <el-empty v-if="!recordsLoading && !backupRecords.length" :description="t('archiveBackupRecords.noRecords')" />
            <div class="pagination-row">
              <el-pagination
                v-model:current-page="recordsPage"
                :page-size="recordsPageSize"
                :total="recordsTotal"
                layout="total, prev, pager, next"
                small
                @current-change="loadBackupRecords()"
              />
            </div>
          </el-tab-pane>
          <el-tab-pane :label="t('archiveBackupRecords.historyTab')" name="operations">
            <div class="detail-ops-header">
              <h3 class="detail-section-title">{{ t('archives.operations') }}</h3>
              <el-button size="small" :icon="Refresh" @click="refreshDetail()">{{ t('archives.refreshDetail') }}</el-button>
            </div>
            <el-table v-loading="opsLoading" :data="operations" size="small" stripe>
              <el-table-column :label="t('archives.time')" width="150">
                <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
              </el-table-column>
              <el-table-column :label="t('archives.operations')" min-width="110">
                <template #default="{ row }">{{ opLabel(row.op_type) }}</template>
              </el-table-column>
              <el-table-column :label="t('archives.result')" width="90">
                <template #default="{ row }">
                  <el-tag size="small" :type="row.status === 'success' ? 'success' : 'danger'" effect="plain">
                    {{ row.status === 'success' ? t('archives.opSuccess') : t('archives.opFailed') }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column :label="t('archives.version')" width="70">
                <template #default="{ row }">{{ row.version_no ? `#${row.version_no}` : '—' }}</template>
              </el-table-column>
              <el-table-column :label="t('archives.operator')" width="100">
                <template #default="{ row }">{{ row.operator_name || '—' }}</template>
              </el-table-column>
              <el-table-column :label="t('archives.statsTitle')" min-width="160">
                <template #default="{ row }">
                  <span v-if="row.error_message" class="detail-error">{{ row.error_message }}</span>
                  <span v-else>{{ opSummary(row) }}</span>
                </template>
              </el-table-column>
            </el-table>
            <el-empty v-if="!opsLoading && !operations.length" :description="t('archives.noOperations')" />
            <div class="pagination-row">
              <el-pagination
                v-model:current-page="opsPage"
                :page-size="opsPageSize"
                :total="opsTotal"
                layout="total, prev, pager, next"
                small
                @current-change="loadOperations()"
              />
            </div>
          </el-tab-pane>
        </el-tabs>
      </template>
    </el-drawer>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { archiveApi } from '@/api'
import DirectoryPickerDialog from '@/components/DirectoryPickerDialog.vue'
import { errorMessage } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import type { Archive, ArchiveBackupRecord, ArchiveOperation } from '@/types'

const { t } = useI18n()
const router = useRouter()
const auth = useAuthStore()

const loading = ref(false)
const archives = ref<Archive[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const query = ref('')

const isMobile = ref(false)
let mediaQuery: MediaQueryList | null = null
function onMediaChange(event: MediaQueryListEvent) {
  isMobile.value = event.matches
}

const tracking = new Map<number, string>()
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
    const { data } = await archiveApi.listArchives({
      query: query.value,
      page: page.value,
      page_size: pageSize.value,
    })
    for (const item of data.items) {
      if (item.backing_up && !tracking.has(item.id)) {
        tracking.set(item.id, item.name)
      }
    }
    archives.value = data.items
    total.value = data.total
    for (const [id, name] of Array.from(tracking.entries())) {
      const current = data.items.find((item) => item.id === id)
      if (!current) {
        tracking.delete(id)
        continue
      }
      if (!current.backing_up && current.last_backup_status) {
        if (current.last_backup_status === 'success') {
          ElMessage.success(`${name}: ${t('archives.backupSuccess')}`)
        } else {
          ElMessage.error(`${name}: ${t('archives.backupFailed')}${current.last_backup_error ? ` - ${current.last_backup_error}` : ''}`)
        }
        tracking.delete(id)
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
  const anyRunning =
    archives.value.some((item) => item.backing_up || item.deleting_versions) ||
    !!detail.value?.backing_up ||
    !!detail.value?.deleting_versions
  if (anyRunning && !pollTimer) {
    pollTimer = window.setInterval(pollTick, 1000)
  } else if (!anyRunning && pollTimer) {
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
    if (detailVisible.value && detail.value) {
      await refreshDetail(true)
      await loadOperations(true)
      await loadBackupRecords(true)
    }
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

function statusType(row: Archive): 'warning' | 'success' | 'danger' | 'info' {
  if (row.backing_up || row.deleting_versions) {
    return 'warning'
  }
  if (row.last_backup_status === 'success') {
    return 'success'
  }
  if (row.last_backup_status === 'failed') {
    return 'danger'
  }
  return 'info'
}

function statusLabel(row: Archive): string {
  if (row.backing_up) {
    return t('archives.statusRunning')
  }
  if (row.deleting_versions) {
    return t('archives.statusDeletingVersions')
  }
  if (row.last_backup_status === 'success') {
    return t('archives.statusSuccess')
  }
  if (row.last_backup_status === 'failed') {
    return t('archives.statusFailed')
  }
  return t('archives.statusNone')
}

function formatTime(value: string | null): string {
  if (!value) {
    return '—'
  }
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString('zh-CN')
}

function formatSize(bytes: number): string {
  if (!bytes || bytes <= 0) {
    return '0 B'
  }
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = bytes
  let idx = 0
  while (value >= 1024 && idx < units.length - 1) {
    value /= 1024
    idx += 1
  }
  return `${value >= 10 || idx === 0 ? value.toFixed(0) : value.toFixed(1)} ${units[idx]}`
}

const formVisible = ref(false)
const formSubmitting = ref(false)
const formRef = ref<FormInstance>()
const editing = ref<Archive | null>(null)
const pickerVisible = ref(false)

const form = reactive({
  name: '',
  description: '',
  data_dir: '',
})

const pickerInitialPath = computed(() => form.data_dir || '/')
const backupDirHint = computed(() => t('archives.backupDirAutoHint'))

const dirLocked = computed(() => {
  if (!editing.value) {
    return false
  }
  return editing.value.last_version > 0 || editing.value.backing_up
})

function absolutePathValidator(_rule: unknown, value: string, callback: (err?: Error) => void) {
  if (value && !/^(\/|[A-Za-z]:[\\/])/.test(value.trim())) {
    callback(new Error(t('archives.pathAbsolute')))
    return
  }
  callback()
}

const formRules = computed<FormRules>(() => ({
  name: [
    { required: true, message: t('archives.nameRequired'), trigger: 'blur' },
    { max: 64, message: t('archives.nameTooLong'), trigger: 'blur' },
  ],
  data_dir: [
    { required: true, message: t('archives.dataDirRequired'), trigger: 'blur' },
    { validator: absolutePathValidator, trigger: 'blur' },
  ],
}))

function openDirectoryPicker() {
  if (dirLocked.value) {
    return
  }
  pickerVisible.value = true
}

function onDirectorySelected(path: string) {
  form.data_dir = path
  formRef.value?.validateField('data_dir').catch(() => {})
}

async function openCreate() {
  editing.value = null
  form.name = ''
  form.description = ''
  form.data_dir = ''
  formRef.value?.clearValidate()
  formVisible.value = true
}

function openEdit(row: Archive) {
  editing.value = row
  form.name = row.name
  form.description = row.description
  form.data_dir = row.data_dir
  formRef.value?.clearValidate()
  formVisible.value = true
}

async function submitForm() {
  if (!formRef.value) {
    return
  }
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) {
    return
  }
  formSubmitting.value = true
  try {
    if (editing.value) {
      await archiveApi.updateArchive(editing.value.id, {
        name: form.name,
        description: form.description,
        data_dir: form.data_dir,
      })
      ElMessage.success(t('archives.saved'))
    } else {
      await archiveApi.createArchive({
        name: form.name,
        description: form.description,
        data_dir: form.data_dir,
      })
      ElMessage.success(t('archives.created'))
      page.value = 1
    }
    formVisible.value = false
    await load()
    if (detailVisible.value && detail.value) {
      await refreshDetail(true)
    }
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    formSubmitting.value = false
  }
}

async function triggerBackup(row: Archive) {
  try {
    await archiveApi.startBackup(row.id)
    tracking.set(row.id, row.name)
    ElMessage.info(t('archives.backupStarted'))
    await load(true)
  } catch (err) {
    ElMessage.error(errorMessage(err))
  }
}

const deleteVisible = ref(false)
const deleteSubmitting = ref(false)
const deleteTarget = ref<Archive | null>(null)
const deleteMode = ref<'keep' | 'delete'>('keep')

function openDelete(row: Archive) {
  deleteTarget.value = row
  deleteMode.value = 'keep'
  deleteVisible.value = true
}

async function confirmDelete() {
  if (!deleteTarget.value) {
    return
  }
  const target = deleteTarget.value
  if (deleteMode.value === 'delete') {
    try {
      await ElMessageBox.confirm(
        t('archives.deleteSecondConfirm', { name: target.name }),
        t('common.tip'),
        {
          type: 'warning',
          confirmButtonText: t('archives.deleteConfirm'),
          cancelButtonText: t('common.cancel'),
        },
      )
    } catch {
      return
    }
  }
  deleteSubmitting.value = true
  try {
    await archiveApi.deleteArchive(target.id, deleteMode.value === 'delete')
    ElMessage.success(t('archives.deleteSuccess'))
    deleteVisible.value = false
    if (detail.value?.id === target.id) {
      detailVisible.value = false
      detail.value = null
    }
    tracking.delete(target.id)
    await load()
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    deleteSubmitting.value = false
  }
}

const detailVisible = ref(false)
const detail = ref<Archive | null>(null)
const detailTab = ref<'backup-records' | 'operations'>('backup-records')
const operations = ref<ArchiveOperation[]>([])
const opsTotal = ref(0)
const opsPage = ref(1)
const opsPageSize = 10
const opsLoading = ref(false)
const backupRecords = ref<ArchiveBackupRecord[]>([])
const recordsTotal = ref(0)
const recordsPage = ref(1)
const recordsPageSize = 10
const recordsLoading = ref(false)

function openVersions(row: Archive) {
  router.push({ name: 'archive-versions', params: { id: row.id } })
}

async function openDetail(row: Archive) {
  detail.value = row
  detailVisible.value = true
  detailTab.value = 'backup-records'
  opsPage.value = 1
  operations.value = []
  opsTotal.value = 0
  recordsPage.value = 1
  backupRecords.value = []
  recordsTotal.value = 0
  await Promise.all([refreshDetail(), loadOperations(), loadBackupRecords()])
}

async function refreshDetail(silent = false) {
  if (!detail.value) {
    return
  }
  const id = detail.value.id
  try {
    const { data } = await archiveApi.getArchive(id)
    if (detail.value?.id === id) {
      detail.value = data
      if (data.backing_up && !tracking.has(data.id)) {
        tracking.set(data.id, data.name)
      }
      syncPolling()
    }
  } catch (err) {
    if (!silent) {
      ElMessage.error(errorMessage(err))
    }
  }
}

async function loadOperations(silent = false) {
  if (!detail.value) {
    return
  }
  if (!silent) {
    opsLoading.value = true
  }
  try {
    const { data } = await archiveApi.listOperations(detail.value.id, {
      page: opsPage.value,
      page_size: opsPageSize,
    })
    operations.value = data.items
    opsTotal.value = data.total
  } catch (err) {
    if (!silent) {
      ElMessage.error(errorMessage(err))
    }
  } finally {
    if (!silent) {
      opsLoading.value = false
    }
  }
}

async function loadBackupRecords(silent = false) {
  if (!detail.value) {
    return
  }
  if (!silent) {
    recordsLoading.value = true
  }
  try {
    const { data } = await archiveApi.listBackupRecords(detail.value.id, {
      page: recordsPage.value,
      page_size: recordsPageSize,
    })
    backupRecords.value = data.items
    recordsTotal.value = data.total
  } catch (err) {
    if (!silent) {
      ElMessage.error(errorMessage(err))
    }
  } finally {
    if (!silent) {
      recordsLoading.value = false
    }
  }
}

function backupRecordActionLabel(action: string): string {
  if (action === 'backup_create') {
    return t('archiveBackupRecords.actionCreate')
  }
  if (action === 'backup_delete') {
    return t('archiveBackupRecords.actionDelete')
  }
  return action
}

function backupRecordTriggerLabel(trigger: string): string {
  return trigger === 'scheduled' ? t('archiveBackupRecords.triggerScheduled') : t('archiveBackupRecords.triggerManual')
}

function backupRecordVersion(row: ArchiveBackupRecord): string {
  if (row.versions && row.versions.length > 0) {
    return row.versions.map((version) => `#${version}`).join('、')
  }
  if (row.version_no) {
    return `#${row.version_no}`
  }
  return '—'
}

function opLabel(type: string): string {
  switch (type) {
    case 'archive.create':
      return t('archives.opCreate')
    case 'archive.update':
      return t('archives.opUpdate')
    case 'backup.create':
      return t('archives.opBackup')
    case 'backup.delete':
      return t('archives.opDelete')
    default:
      return type
  }
}

function opSummary(row: Pick<ArchiveOperation, 'detail'>): string {
  const deleted = row.detail?.deleted_versions as number[] | undefined
  if (deleted && deleted.length > 0) {
    return deleted.map((v) => `#${v}`).join(', ')
  }
  const stats = row.detail?.stats as Record<string, number> | undefined
  if (!stats) {
    return '—'
  }
  return [
    `${t('archives.added')} ${stats.added_count ?? 0}`,
    `${t('archives.modified')} ${stats.modified_count ?? 0}`,
    `${t('archives.deleted')} ${stats.deleted_count ?? 0}`,
    `${t('archives.renamed')} ${stats.renamed_count ?? 0}`,
    `${t('archives.permissionChanged')} ${stats.permission_changed_count ?? 0}`,
  ].join(' · ')
}
</script>

<style scoped>
.archive-name {
  font-weight: 600;
}

.archive-desc {
  margin-top: 2px;
  color: var(--archive-muted);
  font-size: 12px;
}

.sub-text {
  color: var(--archive-muted);
  font-size: 12px;
}

.archive-cards {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 80px;
}

.archive-card {
  padding: 14px;
  border: 1px solid var(--archive-border);
  border-radius: 12px;
  background: var(--archive-surface);
}

.archive-card-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 10px;
}

.archive-card-row {
  display: flex;
  gap: 8px;
  padding: 4px 0;
  font-size: 13px;
}

.archive-card-label {
  flex: 0 0 84px;
  color: var(--archive-muted);
}

.archive-card-value {
  min-width: 0;
  flex: 1;
  word-break: break-all;
}

.archive-card-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
}

.form-hint {
  margin: 0;
  color: var(--archive-muted);
  font-size: 12px;
  line-height: 1.6;
}

.delete-prompt {
  margin: 0 0 12px;
  line-height: 1.6;
}

.delete-options {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 14px;
}

.detail-section-title {
  margin: 20px 0 10px;
  font-size: 15px;
  font-weight: 600;
}

.detail-ops-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.detail-error {
  margin-left: 8px;
  color: var(--archive-danger);
  font-size: 12px;
  word-break: break-all;
}
</style>
