<template>
  <section class="page">
    <div class="page-header">
      <div>
        <div class="title-row">
          <el-button text :icon="ArrowLeft" @click="goBack">{{ t('archiveDetail.backToList') }}</el-button>
        </div>
        <h1 class="page-title">{{ archive ? archive.name : t('archiveDetail.title') }}</h1>
        <p class="page-subtitle">
          <template v-if="archive">
            {{ archive.description || t('archives.noDescription') }}
          </template>
        </p>
      </div>
      <div v-if="archive" class="header-actions">
        <el-tag size="small" :type="statusType(archive)" effect="plain">{{ statusLabel(archive) }}</el-tag>
        <el-button type="primary" plain @click="goPreview">{{ t('archiveDetail.openPreview') }}</el-button>
      </div>
    </div>

    <el-card v-if="loadError" shadow="never" class="placeholder-card">
      <el-empty :description="t('archiveDetail.loadFailed')">
        <el-button type="primary" @click="goBack">{{ t('archiveDetail.backToList') }}</el-button>
      </el-empty>
    </el-card>

    <template v-else>
      <el-alert
        v-if="isDeleting"
        class="deleting-alert"
        type="info"
        :closable="false"
        :title="t('archiveVersions.deletingHint')"
      />

      <el-card shadow="never" class="placeholder-card">
        <el-tabs v-model="activeTab">
          <el-tab-pane :label="t('archiveDetail.tabAttributes')" name="attributes">
            <div v-if="archive" class="tab-body">
              <el-descriptions :column="isMobile ? 1 : 2" border>
                <el-descriptions-item :label="t('archives.name')">{{ archive.name }}</el-descriptions-item>
                <el-descriptions-item :label="t('archives.description')">
                  {{ archive.description || t('archives.noDescription') }}
                </el-descriptions-item>
                <el-descriptions-item :label="t('archives.dataDir')">{{ archive.data_dir }}</el-descriptions-item>
                <el-descriptions-item :label="t('archives.backupDir')">{{ archive.backup_dir }}</el-descriptions-item>
                <el-descriptions-item :label="t('archives.latestVersion')">
                  <template v-if="archive.last_version > 0">
                    #{{ archive.last_version }} · {{ archive.latest_dir_name }}
                  </template>
                  <template v-else>{{ t('archives.latestVersionNone') }}</template>
                </el-descriptions-item>
                <el-descriptions-item :label="t('archives.backupStatus')">
                  <el-tag size="small" :type="statusType(archive)" effect="plain">{{ statusLabel(archive) }}</el-tag>
                  <span v-if="archive.last_backup_status === 'failed' && archive.last_backup_error" class="detail-error">
                    {{ archive.last_backup_error }}
                  </span>
                </el-descriptions-item>
                <el-descriptions-item :label="t('archives.lastBackupAt')">
                  {{ formatTime(archive.last_backup_at) }}
                </el-descriptions-item>
              </el-descriptions>

              <template v-if="archive.stats">
                <h3 class="detail-section-title">{{ t('archives.statsTitle') }}</h3>
                <el-descriptions :column="isMobile ? 1 : 2" border>
                  <el-descriptions-item :label="t('archives.fileCount')">{{ archive.stats.total_files }}</el-descriptions-item>
                  <el-descriptions-item :label="t('archives.totalSize')">
                    {{ formatSize(archive.stats.total_size) }}
                  </el-descriptions-item>
                  <el-descriptions-item :label="t('archives.added')">{{ archive.stats.added_count }}</el-descriptions-item>
                  <el-descriptions-item :label="t('archives.modified')">{{ archive.stats.modified_count }}</el-descriptions-item>
                  <el-descriptions-item :label="t('archives.deleted')">{{ archive.stats.deleted_count }}</el-descriptions-item>
                  <el-descriptions-item :label="t('archives.renamed')">{{ archive.stats.renamed_count }}</el-descriptions-item>
                  <el-descriptions-item :label="t('archives.permissionChanged')">
                    {{ archive.stats.permission_changed_count }}
                  </el-descriptions-item>
                  <el-descriptions-item :label="t('archives.unchanged')">
                    {{ archive.stats.unchanged_count }}
                  </el-descriptions-item>
                </el-descriptions>
              </template>
            </div>
          </el-tab-pane>

          <el-tab-pane :label="t('archiveDetail.tabVersions')" name="versions">
            <div class="tab-body">
              <div class="table-toolbar">
                <el-button :icon="Refresh" @click="loadVersions()">{{ t('archiveDetail.refresh') }}</el-button>
                <el-button
                  v-if="auth.isAdmin"
                  type="danger"
                  plain
                  :disabled="isDeleting || versionsTotal === 0"
                  @click="openBatchDelete"
                >
                  {{ t('archiveDetail.deleteVersions') }}
                </el-button>
              </div>

              <template v-if="!isMobile">
                <el-table v-loading="loadingVersions" :data="versions" stripe>
                  <el-table-column :label="t('archiveDetail.versionNo')" width="130">
                    <template #default="{ row }">
                      <div class="version-no">#{{ row.version_no }}</div>
                      <div class="sub-text">{{ row.dir_name }}</div>
                    </template>
                  </el-table-column>
                  <el-table-column :label="t('archiveDetail.triggerType')" width="90">
                    <template #default="{ row }">
                      <el-tag size="small" :type="row.trigger_type === 'scheduled' ? 'warning' : 'primary'" effect="plain">
                        {{ triggerTypeLabel(row.trigger_type) }}
                      </el-tag>
                    </template>
                  </el-table-column>
                  <el-table-column prop="operator_name" :label="t('archiveDetail.operator')" width="110">
                    <template #default="{ row }">{{ row.operator_name || '—' }}</template>
                  </el-table-column>
                  <el-table-column :label="t('archiveDetail.createdAt')" width="160">
                    <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
                  </el-table-column>
                  <el-table-column :label="t('archiveDetail.finishedAt')" width="160">
                    <template #default="{ row }">{{ formatTime(row.finished_at) }}</template>
                  </el-table-column>
                  <el-table-column :label="t('archiveDetail.totalFiles')" width="120">
                    <template #default="{ row }">
                      {{ row.total_files }} / {{ formatSize(row.total_size) }}
                    </template>
                  </el-table-column>
                  <el-table-column :label="t('archiveDetail.physicalFiles')" width="130">
                    <template #default="{ row }">
                      {{ row.physical_file_count }} / {{ formatSize(row.physical_file_size) }}
                    </template>
                  </el-table-column>
                  <el-table-column :label="t('archiveDetail.diffStats')" min-width="220">
                    <template #default="{ row }">{{ versionDiffSummary(row) }}</template>
                  </el-table-column>
                  <el-table-column :label="t('archiveDetail.actions')" width="150" fixed="right">
                    <template #default="{ row }">
                      <el-button link type="primary" @click="previewVersion(row)">{{ t('archiveDetail.preview') }}</el-button>
                      <el-button
                        v-if="auth.isAdmin"
                        link
                        type="danger"
                        :disabled="isDeleting"
                        @click="confirmDeleteSingle(row)"
                      >
                        {{ t('archiveDetail.deleteVersion') }}
                      </el-button>
                    </template>
                  </el-table-column>
                </el-table>
              </template>

              <template v-else>
                <div v-loading="loadingVersions" class="version-cards">
                  <el-empty v-if="!loadingVersions && !versions.length" :description="t('archiveDetail.noVersions')" />
                  <div v-for="row in versions" :key="row.version_no" class="version-card">
                    <div class="version-card-header">
                      <div>
                        <div class="version-no">#{{ row.version_no }}</div>
                        <div class="sub-text">{{ row.dir_name }}</div>
                      </div>
                      <el-tag size="small" :type="row.trigger_type === 'scheduled' ? 'warning' : 'primary'" effect="plain">
                        {{ triggerTypeLabel(row.trigger_type) }}
                      </el-tag>
                    </div>
                    <div class="version-card-row">
                      <span class="version-card-label">{{ t('archiveDetail.operator') }}</span>
                      <span class="version-card-value">{{ row.operator_name || '—' }}</span>
                    </div>
                    <div class="version-card-row">
                      <span class="version-card-label">{{ t('archiveDetail.createdAt') }}</span>
                      <span class="version-card-value">{{ formatTime(row.created_at) }}</span>
                    </div>
                    <div class="version-card-row">
                      <span class="version-card-label">{{ t('archiveDetail.totalFiles') }}</span>
                      <span class="version-card-value">{{ row.total_files }} / {{ formatSize(row.total_size) }}</span>
                    </div>
                    <div class="version-card-row">
                      <span class="version-card-label">{{ t('archiveDetail.physicalFiles') }}</span>
                      <span class="version-card-value">{{ row.physical_file_count }} / {{ formatSize(row.physical_file_size) }}</span>
                    </div>
                    <div class="version-card-row">
                      <span class="version-card-label">{{ t('archiveDetail.diffStats') }}</span>
                      <span class="version-card-value">{{ versionDiffSummary(row) }}</span>
                    </div>
                    <div class="version-card-actions">
                      <el-button size="small" type="primary" plain @click="previewVersion(row)">
                        {{ t('archiveDetail.preview') }}
                      </el-button>
                      <el-button
                        v-if="auth.isAdmin"
                        size="small"
                        type="danger"
                        plain
                        :disabled="isDeleting"
                        @click="confirmDeleteSingle(row)"
                      >
                        {{ t('archiveDetail.deleteVersion') }}
                      </el-button>
                    </div>
                  </div>
                </div>
              </template>

              <el-empty
                v-if="!isMobile && !loadingVersions && !versions.length"
                :description="t('archiveDetail.noVersions')"
              >
                <p class="empty-hint">{{ t('archiveDetail.noVersionsHint') }}</p>
              </el-empty>

              <div class="pagination-row">
                <el-pagination
                  v-model:current-page="versionsPage"
                  :page-size="versionsPageSize"
                  :total="versionsTotal"
                  layout="total, prev, pager, next"
                  @current-change="loadVersions()"
                />
              </div>
            </div>
          </el-tab-pane>

          <el-tab-pane :label="t('archiveDetail.tabBackupRecords')" name="backup-records">
            <div class="tab-body">
              <el-tabs v-model="recordTab">
                <el-tab-pane :label="t('archiveBackupRecords.recordsTab')" name="records">
                  <div class="sub-toolbar">
                    <el-button size="small" :icon="Refresh" @click="loadBackupRecords()">
                      {{ t('archiveBackupRecords.refresh') }}
                    </el-button>
                  </div>
                  <el-table v-loading="recordsLoading" :data="backupRecords" size="small" stripe>
                    <el-table-column :label="t('archiveBackupRecords.time')" width="160">
                      <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
                    </el-table-column>
                    <el-table-column :label="t('archiveBackupRecords.action')" width="100">
                      <template #default="{ row }">{{ backupRecordActionLabel(row.action) }}</template>
                    </el-table-column>
                    <el-table-column :label="t('archiveBackupRecords.triggerType')" width="100">
                      <template #default="{ row }">{{ backupRecordTriggerLabel(row.trigger_type) }}</template>
                    </el-table-column>
                    <el-table-column :label="t('archiveBackupRecords.status')" width="85">
                      <template #default="{ row }">
                        <el-tag size="small" :type="row.status === 'success' ? 'success' : 'danger'" effect="plain">
                          {{ row.status === 'success' ? t('archives.opSuccess') : t('archives.opFailed') }}
                        </el-tag>
                      </template>
                    </el-table-column>
                    <el-table-column :label="t('archiveBackupRecords.version')" width="100">
                      <template #default="{ row }">{{ backupRecordVersion(row) }}</template>
                    </el-table-column>
                    <el-table-column :label="t('archiveBackupRecords.operator')" width="110">
                      <template #default="{ row }">{{ row.operator_name || '—' }}</template>
                    </el-table-column>
                    <el-table-column :label="t('archiveBackupRecords.result')" min-width="160">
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
                  <div class="sub-toolbar">
                    <el-button size="small" :icon="Refresh" @click="loadOperations()">
                      {{ t('archives.refreshDetail') }}
                    </el-button>
                  </div>
                  <el-table v-loading="opsLoading" :data="operations" size="small" stripe>
                    <el-table-column :label="t('archives.time')" width="160">
                      <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
                    </el-table-column>
                    <el-table-column :label="t('archives.operations')" min-width="110">
                      <template #default="{ row }">{{ opLabel(row.op_type) }}</template>
                    </el-table-column>
                    <el-table-column :label="t('archives.result')" width="85">
                      <template #default="{ row }">
                        <el-tag size="small" :type="row.status === 'success' ? 'success' : 'danger'" effect="plain">
                          {{ row.status === 'success' ? t('archives.opSuccess') : t('archives.opFailed') }}
                        </el-tag>
                      </template>
                    </el-table-column>
                    <el-table-column :label="t('archives.version')" width="75">
                      <template #default="{ row }">{{ row.version_no ? `#${row.version_no}` : '—' }}</template>
                    </el-table-column>
                    <el-table-column :label="t('archives.operator')" width="110">
                      <template #default="{ row }">{{ row.operator_name || '—' }}</template>
                    </el-table-column>
                    <el-table-column :label="t('archives.statsTitle')" min-width="170">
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
            </div>
          </el-tab-pane>
        </el-tabs>
      </el-card>
    </template>

    <el-dialog
      v-model="batchVisible"
      :title="t('archiveVersions.batchDeleteTitle')"
      :width="isMobile ? '92%' : '680px'"
    >
      <p class="batch-hint">{{ t('archiveVersions.batchSelectHint') }}</p>
      <el-alert
        v-if="allVersionsSelected"
        class="batch-alert"
        type="warning"
        :closable="false"
        :title="t('archiveVersions.deleteAllWarning')"
      />
      <el-table
        v-loading="batchLoading"
        :data="allVersions"
        size="small"
        stripe
        max-height="360"
        @selection-change="onBatchSelectionChange"
      >
        <el-table-column type="selection" width="46" />
        <el-table-column :label="t('archiveVersions.version')" width="80">
          <template #default="{ row }">#{{ row.version_no }}</template>
        </el-table-column>
        <el-table-column :label="t('archiveVersions.triggerType')" width="90">
          <template #default="{ row }">{{ triggerTypeLabel(row.trigger_type) }}</template>
        </el-table-column>
        <el-table-column :label="t('archiveVersions.createdAt')" min-width="160">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column :label="t('archiveVersions.totalFiles')" width="100">
          <template #default="{ row }">{{ row.total_files }}</template>
        </el-table-column>
        <el-table-column :label="t('archiveVersions.physicalFileCount')" width="110">
          <template #default="{ row }">
            {{ row.physical_file_count }} / {{ formatSize(row.physical_file_size) }}
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!batchLoading && allVersions.length === 0" :description="t('archiveVersions.batchEmpty')" />
      <p class="batch-selected">{{ t('archiveVersions.selectedCount', { count: batchSelection.length }) }}</p>
      <template #footer>
        <el-button @click="batchVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button
          type="danger"
          :loading="deleteSubmitting"
          :disabled="batchSelection.length === 0 || isDeleting"
          @click="confirmBatchDelete"
        >
          {{ t('archiveVersions.deleteVersions') }}
        </el-button>
      </template>
    </el-dialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowLeft, Refresh } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { archiveApi } from '@/api'
import { errorMessage } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import type { Archive, ArchiveBackupRecord, ArchiveOperation, ArchiveVersion, BackupTriggerType } from '@/types'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()

const archiveId = computed(() => Number(route.params.id))
const archive = ref<Archive | null>(null)
const loadError = ref(false)
const activeTab = ref<'attributes' | 'versions' | 'backup-records'>('attributes')
const recordTab = ref<'records' | 'operations'>('records')

const isMobile = ref(false)
let mediaQuery: MediaQueryList | null = null
function onMediaChange(event: MediaQueryListEvent) {
  isMobile.value = event.matches
}

const versions = ref<ArchiveVersion[]>([])
const versionsTotal = ref(0)
const versionsPage = ref(1)
const versionsPageSize = 20
const loadingVersions = ref(false)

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

const deleting = ref(false)
const deleteSubmitting = ref(false)
const isDeleting = computed(() => deleting.value || !!archive.value?.deleting_versions)
let deletePollTimer: number | undefined
let deletePolling = false

const batchVisible = ref(false)
const batchLoading = ref(false)
const allVersions = ref<ArchiveVersion[]>([])
const batchSelection = ref<ArchiveVersion[]>([])
const allVersionsSelected = computed(
  () => allVersions.value.length > 0 && batchSelection.value.length === allVersions.value.length,
)

onMounted(async () => {
  mediaQuery = window.matchMedia('(max-width: 900px)')
  isMobile.value = mediaQuery.matches
  mediaQuery.addEventListener('change', onMediaChange)
  await loadArchive()
  if (!loadError.value) {
    await Promise.all([loadVersions(), loadBackupRecords(), loadOperations()])
    if (archive.value?.deleting_versions) {
      deleting.value = true
      startDeletePolling()
    }
  }
})

onBeforeUnmount(() => {
  mediaQuery?.removeEventListener('change', onMediaChange)
  stopDeletePolling()
})

async function loadArchive() {
  if (!Number.isFinite(archiveId.value) || archiveId.value <= 0) {
    loadError.value = true
    return
  }
  try {
    const { data } = await archiveApi.getArchive(archiveId.value)
    archive.value = data
  } catch {
    loadError.value = true
  }
}

async function loadVersions() {
  loadingVersions.value = true
  try {
    const { data } = await archiveApi.listVersions(archiveId.value, {
      page: versionsPage.value,
      page_size: versionsPageSize,
    })
    versions.value = data.items
    versionsTotal.value = data.total
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    loadingVersions.value = false
  }
}

async function loadOperations() {
  if (!archive.value) {
    return
  }
  opsLoading.value = true
  try {
    const { data } = await archiveApi.listOperations(archiveId.value, {
      page: opsPage.value,
      page_size: opsPageSize,
    })
    operations.value = data.items
    opsTotal.value = data.total
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    opsLoading.value = false
  }
}

async function loadBackupRecords() {
  if (!archive.value) {
    return
  }
  recordsLoading.value = true
  try {
    const { data } = await archiveApi.listBackupRecords(archiveId.value, {
      page: recordsPage.value,
      page_size: recordsPageSize,
    })
    backupRecords.value = data.items
    recordsTotal.value = data.total
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    recordsLoading.value = false
  }
}

function goBack() {
  router.push({ name: 'archives' })
}

function goPreview() {
  router.push({ name: 'archive-preview', params: { id: archiveId.value } })
}

function previewVersion(version: ArchiveVersion) {
  router.push({
    name: 'archive-preview',
    params: { id: archiveId.value },
    query: { version: String(version.version_no) },
  })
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

function triggerTypeLabel(type: BackupTriggerType): string {
  return type === 'scheduled' ? t('archiveVersions.triggerScheduled') : t('archiveVersions.triggerManual')
}

function versionDiffSummary(version: ArchiveVersion): string {
  return [
    `${t('archiveVersions.added')} ${version.added_count}`,
    `${t('archiveVersions.modified')} ${version.modified_count}`,
    `${t('archiveVersions.deleted')} ${version.deleted_count}`,
    `${t('archiveVersions.renamed')} ${version.renamed_count}`,
    `${t('archiveVersions.permissionChanged')} ${version.permission_changed_count}`,
    `${t('archiveVersions.unchanged')} ${version.unchanged_count}`,
  ].join(' · ')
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

async function openBatchDelete() {
  batchVisible.value = true
  batchLoading.value = true
  batchSelection.value = []
  allVersions.value = []
  try {
    const collected: ArchiveVersion[] = []
    let pageNo = 1
    for (;;) {
      const { data } = await archiveApi.listVersions(archiveId.value, { page: pageNo, page_size: 100 })
      collected.push(...data.items)
      if (collected.length >= data.total || data.items.length === 0) {
        break
      }
      pageNo += 1
    }
    allVersions.value = collected
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    batchLoading.value = false
  }
}

function onBatchSelectionChange(rows: ArchiveVersion[]) {
  batchSelection.value = rows
}

async function ensureAllDeleteConfirmed(selectedCount: number, totalCount: number): Promise<boolean> {
  if (selectedCount > 0 && selectedCount >= totalCount) {
    try {
      await ElMessageBox.confirm(t('archiveVersions.deleteAllSecondConfirm'), t('common.tip'), {
        type: 'warning',
        confirmButtonText: t('archiveVersions.deleteVersions'),
        cancelButtonText: t('common.cancel'),
      })
    } catch {
      return false
    }
  }
  return true
}

async function confirmDeleteSingle(version: ArchiveVersion) {
  if (isDeleting.value) {
    return
  }
  const deletingAll = versionsTotal.value <= 1
  const message = deletingAll
    ? `${t('archiveVersions.deleteConfirmMessage', { version: version.version_no })} ${t('archiveVersions.deleteAllWarning')}`
    : t('archiveVersions.deleteConfirmMessage', { version: version.version_no })
  try {
    await ElMessageBox.confirm(message, t('archiveVersions.deleteConfirmTitle'), {
      type: 'warning',
      confirmButtonText: t('archiveVersions.deleteVersions'),
      cancelButtonText: t('common.cancel'),
    })
  } catch {
    return
  }
  if (!(await ensureAllDeleteConfirmed(1, versionsTotal.value))) {
    return
  }
  await submitDelete([version.version_no])
}

async function confirmBatchDelete() {
  if (isDeleting.value || batchSelection.value.length === 0) {
    return
  }
  const versionNos = batchSelection.value.map((v) => v.version_no).sort((a, b) => b - a)
  const message = allVersionsSelected.value
    ? `${t('archiveVersions.batchDeleteConfirmMessage', { count: versionNos.length })} ${t('archiveVersions.deleteAllWarning')}`
    : t('archiveVersions.batchDeleteConfirmMessage', { count: versionNos.length })
  try {
    await ElMessageBox.confirm(message, t('archiveVersions.deleteConfirmTitle'), {
      type: 'warning',
      confirmButtonText: t('archiveVersions.deleteVersions'),
      cancelButtonText: t('common.cancel'),
    })
  } catch {
    return
  }
  if (!(await ensureAllDeleteConfirmed(versionNos.length, allVersions.value.length))) {
    return
  }
  await submitDelete(versionNos)
}

async function submitDelete(versionNos: number[]) {
  deleteSubmitting.value = true
  try {
    await archiveApi.deleteVersions(archiveId.value, versionNos)
    batchVisible.value = false
    ElMessage.info(t('archiveVersions.deleteStarted'))
    startDeletePolling()
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    deleteSubmitting.value = false
  }
}

function startDeletePolling() {
  deleting.value = true
  if (deletePollTimer) {
    return
  }
  void pollDeleteStatus()
  deletePollTimer = window.setInterval(() => {
    void pollDeleteStatus()
  }, 1000)
}

function stopDeletePolling() {
  if (deletePollTimer) {
    window.clearInterval(deletePollTimer)
    deletePollTimer = undefined
  }
}

async function pollDeleteStatus() {
  if (deletePolling) {
    return
  }
  deletePolling = true
  try {
    const { data } = await archiveApi.getArchive(archiveId.value)
    archive.value = data
    if (!data.deleting_versions) {
      stopDeletePolling()
      deleting.value = false
      versionsPage.value = 1
      await Promise.all([loadVersions(), loadBackupRecords(), loadOperations()])
      await showDeleteResult()
    }
  } catch {
    /* 忽略轮询瞬时错误 */
  } finally {
    deletePolling = false
  }
}

async function showDeleteResult() {
  try {
    const { data } = await archiveApi.listOperations(archiveId.value, { page: 1, page_size: 5 })
    const op = data.items.find((item) => item.op_type === 'backup.delete')
    if (op) {
      if (op.status === 'success') {
        ElMessage.success(t('archiveVersions.deleteSuccess'))
      } else {
        const suffix = op.error_message ? `：${op.error_message}` : ''
        ElMessage.error(`${t('archiveVersions.deleteFailed')}${suffix}`)
      }
      return
    }
  } catch {
    /* 查询失败时按成功提示 */
  }
  ElMessage.success(t('archiveVersions.deleteSuccess'))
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
</script>

<style scoped>
.title-row {
  margin-bottom: 8px;
}

.header-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.tab-body {
  padding-top: 4px;
}

.sub-toolbar {
  display: flex;
  justify-content: flex-end;
  margin-bottom: 10px;
}

.deleting-alert {
  margin-bottom: 16px;
}

.detail-section-title {
  margin: 20px 0 10px;
  font-size: 15px;
  font-weight: 600;
}

.detail-error {
  margin-left: 8px;
  color: var(--archive-danger);
  font-size: 12px;
  word-break: break-all;
}

.version-no {
  font-weight: 600;
}

.sub-text {
  color: var(--archive-muted);
  font-size: 12px;
}

.empty-hint {
  margin: 0;
  color: var(--archive-muted);
  font-size: 12px;
}

.version-cards {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 80px;
}

.version-card {
  padding: 14px;
  border: 1px solid var(--archive-border);
  border-radius: 12px;
  background: var(--archive-surface);
}

.version-card-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 10px;
}

.version-card-row {
  display: flex;
  gap: 8px;
  padding: 3px 0;
  font-size: 13px;
}

.version-card-label {
  flex: 0 0 84px;
  color: var(--archive-muted);
}

.version-card-value {
  min-width: 0;
  flex: 1;
  word-break: break-all;
}

.version-card-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
}

.batch-hint {
  margin: 0 0 12px;
  line-height: 1.6;
}

.batch-alert {
  margin-bottom: 12px;
}

.batch-selected {
  margin: 12px 0 0;
  color: var(--archive-muted);
  font-size: 13px;
}
</style>
