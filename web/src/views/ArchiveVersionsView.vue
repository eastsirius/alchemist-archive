<template>
  <section class="page">
    <div class="page-header">
      <div>
        <div class="title-row">
          <el-button text :icon="ArrowLeft" @click="goBack">{{ t('archiveVersions.back') }}</el-button>
        </div>
        <h1 class="page-title">
          {{ archive ? archive.name : t('archiveVersions.title') }}
        </h1>
        <p class="page-subtitle">
          {{ archive ? `${t('archiveVersions.title')} · ${archive.name}` : t('archiveVersions.subtitle') }}
        </p>
      </div>
    </div>

    <el-card v-if="loadError" shadow="never" class="placeholder-card">
      <el-empty :description="t('archiveVersions.archiveNotFound')">
        <el-button type="primary" @click="goBack">{{ t('archiveVersions.back') }}</el-button>
      </el-empty>
    </el-card>

    <template v-else>
      <el-card v-if="!loadingVersions && versions.length === 0" shadow="never" class="placeholder-card">
        <el-empty :description="t('archiveVersions.noVersions')">
          <p class="empty-hint">{{ t('archiveVersions.noVersionsHint') }}</p>
          <el-button @click="goBack">{{ t('archiveVersions.back') }}</el-button>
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

        <div class="versions-toolbar">
          <el-select
            v-model="selectedVersionNo"
            :placeholder="t('archiveVersions.selectVersion')"
            :loading="loadingVersions"
            style="min-width: 280px"
            @change="onVersionChange"
          >
            <el-option
              v-for="v in versions"
              :key="v.version_no"
              :label="versionOptionLabel(v)"
              :value="v.version_no"
            />
          </el-select>
          <el-tag v-if="versionDetail" :type="isCurrentVersion ? 'success' : 'info'" effect="plain">
            {{ isCurrentVersion ? t('archiveVersions.currentVersion') : t('archiveVersions.historyVersion') }}
          </el-tag>
          <el-button v-if="hasMoreVersions" :loading="loadingVersions" @click="loadMoreVersions">
            {{ t('archiveVersions.loadMoreVersions') }}
          </el-button>
          <el-button
            v-if="auth.isAdmin"
            type="danger"
            plain
            :disabled="isDeleting || versions.length === 0"
            @click="openBatchDelete"
          >
            {{ t('archiveVersions.deleteVersions') }}
          </el-button>
        </div>

        <el-card v-if="versionDetail" v-loading="loadingVersion" shadow="never" class="section-card">
          <template #header>
            <div class="card-header">
              <span class="card-title">{{ t('archiveVersions.backupDetails') }} · #{{ versionDetail.version_no }}</span>
              <div class="card-header-actions">
                <span class="sub-text">{{ versionDetail.dir_name }}</span>
                <el-button
                  v-if="auth.isAdmin"
                  size="small"
                  type="danger"
                  plain
                  :disabled="isDeleting"
                  @click="confirmDeleteSingle(versionDetail)"
                >
                  {{ t('archiveVersions.deleteVersion') }}
                </el-button>
              </div>
            </div>
          </template>
          <el-descriptions :column="isMobile ? 1 : 2" border>
            <el-descriptions-item :label="t('archiveVersions.triggerType')">
              <el-tag size="small" :type="versionDetail.trigger_type === 'scheduled' ? 'warning' : 'primary'" effect="plain">
                {{ triggerTypeLabel(versionDetail.trigger_type) }}
              </el-tag>
            </el-descriptions-item>
            <el-descriptions-item :label="t('archiveVersions.operator')">
              {{ versionDetail.operator_name || '—' }}
            </el-descriptions-item>
            <el-descriptions-item :label="t('archiveVersions.createdAt')">
              {{ formatTime(versionDetail.created_at) }}
            </el-descriptions-item>
            <el-descriptions-item :label="t('archiveVersions.finishedAt')">
              {{ formatTime(versionDetail.finished_at) }}
            </el-descriptions-item>
            <el-descriptions-item :label="t('archiveVersions.totalFiles')">
              {{ versionDetail.total_files }}
            </el-descriptions-item>
            <el-descriptions-item :label="t('archiveVersions.totalSize')">
              {{ formatSize(versionDetail.total_size) }}
            </el-descriptions-item>
            <el-descriptions-item :label="t('archiveVersions.physicalFileCount')">
              {{ versionDetail.physical_file_count }}
            </el-descriptions-item>
            <el-descriptions-item :label="t('archiveVersions.physicalFileSize')">
              {{ formatSize(versionDetail.physical_file_size) }}
            </el-descriptions-item>
          </el-descriptions>
          <div class="diff-stats">
            <span class="diff-label">{{ t('archiveVersions.diffStats') }}</span>
            <el-tag size="small" type="success" effect="plain">
              {{ t('archiveVersions.added') }} {{ versionDetail.added_count }}
            </el-tag>
            <el-tag size="small" type="warning" effect="plain">
              {{ t('archiveVersions.modified') }} {{ versionDetail.modified_count }}
            </el-tag>
            <el-tag size="small" type="danger" effect="plain">
              {{ t('archiveVersions.deleted') }} {{ versionDetail.deleted_count }}
            </el-tag>
            <el-tag size="small" effect="plain">
              {{ t('archiveVersions.renamed') }} {{ versionDetail.renamed_count }}
            </el-tag>
            <el-tag size="small" type="info" effect="plain">
              {{ t('archiveVersions.permissionChanged') }} {{ versionDetail.permission_changed_count }}
            </el-tag>
            <el-tag size="small" type="info" effect="plain">
              {{ t('archiveVersions.unchanged') }} {{ versionDetail.unchanged_count }}
            </el-tag>
          </div>
        </el-card>

        <el-card shadow="never" class="section-card">
          <template #header>
            <div class="card-header">
              <span class="card-title">{{ t('archiveVersions.explorer') }}</span>
              <el-button size="small" :icon="Refresh" @click="refreshFiles">{{ t('archiveVersions.refresh') }}</el-button>
            </div>
          </template>

          <div class="explorer-toolbar">
            <el-breadcrumb separator="/">
              <el-breadcrumb-item>
                <a class="crumb-link" @click.prevent="navigateTo('')">{{ t('archiveVersions.root') }}</a>
              </el-breadcrumb-item>
              <el-breadcrumb-item v-for="crumb in breadcrumbs" :key="crumb.path">
                <a class="crumb-link" @click.prevent="navigateTo(crumb.path)">{{ crumb.name }}</a>
              </el-breadcrumb-item>
            </el-breadcrumb>
            <el-tag v-if="selectedVersionNo !== null" size="small" :type="isCurrentVersion ? 'success' : 'info'" effect="plain">
              #{{ selectedVersionNo }}
            </el-tag>
          </div>

          <template v-if="!isMobile">
            <el-table
              v-loading="loadingFiles"
              :data="entries"
              stripe
              @row-dblclick="onRowDblClick"
            >
              <el-table-column :label="t('archiveVersions.name')" min-width="260">
                <template #default="{ row }">
                  <span class="entry-name" :class="{ 'entry-dir': row.type === 'dir' }" @click="onEntryClick(row)">
                    <el-icon v-if="row.type === 'dir'" class="entry-icon"><Folder /></el-icon>
                    <el-icon v-else class="entry-icon"><Document /></el-icon>
                    <span>{{ row.name }}</span>
                  </span>
                </template>
              </el-table-column>
              <el-table-column :label="t('archiveVersions.size')" width="140">
                <template #default="{ row }">
                  {{ row.type === 'file' ? formatSize(row.size ?? 0) : '—' }}
                </template>
              </el-table-column>
              <el-table-column :label="t('archiveVersions.mtime')" width="190">
                <template #default="{ row }">
                  {{ row.type === 'file' ? formatTime(row.mtime ?? null) : '—' }}
                </template>
              </el-table-column>
              <el-table-column :label="t('archiveVersions.actions')" width="220" fixed="right">
                <template #default="{ row }">
                  <el-button v-if="row.type === 'dir'" link type="primary" @click="enterDir(row)">
                    {{ t('archiveVersions.enter') }}
                  </el-button>
                  <template v-else>
                    <el-button link type="primary" :icon="Download" @click="downloadEntry(row)">
                      {{ t('archiveVersions.download') }}
                    </el-button>
                    <el-button link type="primary" @click="openHistory(row)">
                      {{ t('archiveVersions.history') }}
                    </el-button>
                  </template>
                </template>
              </el-table-column>
            </el-table>
          </template>

          <template v-else>
            <div v-loading="loadingFiles" class="entry-cards">
              <div v-for="row in entries" :key="row.path" class="entry-card">
                <div class="entry-card-main">
                  <span class="entry-name" :class="{ 'entry-dir': row.type === 'dir' }" @click="onEntryClick(row)">
                    <el-icon v-if="row.type === 'dir'" class="entry-icon"><Folder /></el-icon>
                    <el-icon v-else class="entry-icon"><Document /></el-icon>
                    <span>{{ row.name }}</span>
                  </span>
                  <div v-if="row.type === 'file'" class="entry-card-meta">
                    {{ formatSize(row.size ?? 0) }} · {{ formatTime(row.mtime ?? null) }}
                  </div>
                </div>
                <div class="entry-card-actions">
                  <el-button v-if="row.type === 'dir'" size="small" type="primary" plain @click="enterDir(row)">
                    {{ t('archiveVersions.enter') }}
                  </el-button>
                  <template v-else>
                    <el-button size="small" :icon="Download" @click="downloadEntry(row)">
                      {{ t('archiveVersions.download') }}
                    </el-button>
                    <el-button size="small" @click="openHistory(row)">
                      {{ t('archiveVersions.history') }}
                    </el-button>
                  </template>
                </div>
              </div>
              <el-empty v-if="!loadingFiles && entries.length === 0" :description="t('archiveVersions.emptyDir')" />
            </div>
          </template>

          <el-empty v-if="!isMobile && !loadingFiles && entries.length === 0" :description="t('archiveVersions.emptyDir')" />
        </el-card>
      </template>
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
      <p class="batch-selected">
        {{ t('archiveVersions.selectedCount', { count: batchSelection.length }) }}
      </p>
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

    <el-drawer
      v-model="historyVisible"
      :title="t('archiveVersions.fileHistory')"
      :size="isMobile ? '92%' : '600px'"
    >
      <div v-if="historyPath" class="history-path">{{ historyPath }}</div>
      <div v-loading="historyLoading" class="history-list">
        <el-empty v-if="!historyLoading && historyItems.length === 0" :description="t('archiveVersions.historyEmpty')" />
        <div
          v-for="item in historyItems"
          :key="`${item.version_no}-${item.change_type}-${item.path}`"
          class="history-item"
        >
          <div class="history-item-header">
            <span class="history-version">#{{ item.version_no }} · {{ formatTime(item.version_time) }}</span>
            <el-tag size="small" :type="changeTypeTag(item.change_type)" effect="plain">
              {{ changeTypeLabel(item.change_type) }}
            </el-tag>
          </div>
          <div class="history-row">
            <span class="history-label">{{ t('archiveVersions.pathLabel') }}</span>
            <span class="history-value">
              <template v-if="item.change_type === 'renamed'">
                {{ item.old_path }} → {{ item.path }}
              </template>
              <template v-else>{{ item.path }}</template>
            </span>
          </div>
          <div class="history-row">
            <span class="history-label">{{ t('archiveVersions.sizeLabel') }}</span>
            <span>{{ formatSize(item.size) }}</span>
          </div>
          <div class="history-row">
            <span class="history-label">{{ t('archiveVersions.permission') }}</span>
            <span>{{ modeText(item) }}</span>
          </div>
          <div class="history-actions">
            <el-button
              size="small"
              :icon="Download"
              :disabled="!item.downloadable"
              @click="downloadHistory(item)"
            >
              {{ t('archiveVersions.downloadThisVersion') }}
            </el-button>
            <el-button size="small" :disabled="!item.downloadable" @click="viewHistoryInVersion(item)">
              {{ t('archiveVersions.viewInVersion') }}
            </el-button>
          </div>
        </div>
      </div>
    </el-drawer>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowLeft, Document, Download, Folder, Refresh } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { archiveApi } from '@/api'
import { errorMessage } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import type {
  Archive,
  ArchiveFileEntry,
  ArchiveFileHistoryItem,
  ArchiveVersion,
  BackupTriggerType,
  FileChangeType,
} from '@/types'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()

const archiveId = computed(() => Number(route.params.id))
const archive = ref<Archive | null>(null)
const loadError = ref(false)

const isMobile = ref(false)
let mediaQuery: MediaQueryList | null = null
function onMediaChange(event: MediaQueryListEvent) {
  isMobile.value = event.matches
}

const versionsPageSize = 100
const versions = ref<ArchiveVersion[]>([])
const versionsTotal = ref(0)
const versionsPage = ref(1)
const loadingVersions = ref(false)
const hasMoreVersions = computed(() => versions.value.length < versionsTotal.value)

const selectedVersionNo = ref<number | null>(null)
const versionDetail = ref<ArchiveVersion | null>(null)
const loadingVersion = ref(false)
const isCurrentVersion = computed(
  () => !!versionDetail.value && versions.value.length > 0 && versionDetail.value.version_no === versions.value[0].version_no,
)

const currentPath = ref('')
const entries = ref<ArchiveFileEntry[]>([])
const loadingFiles = ref(false)

const breadcrumbs = computed(() => {
  if (!currentPath.value) {
    return []
  }
  const parts = currentPath.value.split('/')
  const result: { name: string; path: string }[] = []
  let acc = ''
  for (const part of parts) {
    acc = acc ? `${acc}/${part}` : part
    result.push({ name: part, path: acc })
  }
  return result
})

const historyVisible = ref(false)
const historyPath = ref('')
const historyItems = ref<ArchiveFileHistoryItem[]>([])
const historyLoading = ref(false)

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
    await loadVersions()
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

async function loadVersions(reset = true) {
  loadingVersions.value = true
  try {
    const pageToLoad = reset ? 1 : versionsPage.value + 1
    const { data } = await archiveApi.listVersions(archiveId.value, {
      page: pageToLoad,
      page_size: versionsPageSize,
    })
    versions.value = reset ? data.items : [...versions.value, ...data.items]
    versionsTotal.value = data.total
    versionsPage.value = pageToLoad
    if (reset) {
      if (versions.value.length > 0) {
        await selectVersion(versions.value[0].version_no)
      } else {
        selectedVersionNo.value = null
        versionDetail.value = null
        entries.value = []
        currentPath.value = ''
      }
    }
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    loadingVersions.value = false
  }
}

async function loadMoreVersions() {
  if (loadingVersions.value || !hasMoreVersions.value) {
    return
  }
  await loadVersions(false)
}

async function selectVersion(versionNo: number, dirPath = '') {
  selectedVersionNo.value = versionNo
  currentPath.value = dirPath
  entries.value = []
  historyVisible.value = false
  await Promise.all([loadVersionDetail(versionNo), loadFiles(versionNo, dirPath)])
}

function onVersionChange(value: number) {
  selectVersion(value, '')
}

async function loadVersionDetail(versionNo: number) {
  loadingVersion.value = true
  try {
    const { data } = await archiveApi.getVersion(archiveId.value, versionNo)
    if (selectedVersionNo.value === versionNo) {
      versionDetail.value = data
    }
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    loadingVersion.value = false
  }
}

async function loadFiles(versionNo: number, dirPath: string) {
  loadingFiles.value = true
  try {
    const { data } = await archiveApi.listVersionFiles(archiveId.value, versionNo, dirPath)
    if (selectedVersionNo.value !== versionNo) {
      return
    }
    entries.value = data.items
    currentPath.value = data.path
  } catch (err) {
    ElMessage.error(errorMessage(err))
    entries.value = []
    currentPath.value = dirPath
  } finally {
    loadingFiles.value = false
  }
}

function refreshFiles() {
  if (selectedVersionNo.value !== null) {
    loadFiles(selectedVersionNo.value, currentPath.value)
  }
}

function navigateTo(dirPath: string) {
  if (selectedVersionNo.value !== null) {
    loadFiles(selectedVersionNo.value, dirPath)
  }
}

function enterDir(entry: ArchiveFileEntry) {
  if (entry.type !== 'dir') {
    return
  }
  navigateTo(entry.path)
}

function onEntryClick(entry: ArchiveFileEntry) {
  if (entry.type === 'dir') {
    enterDir(entry)
  }
}

function onRowDblClick(row: ArchiveFileEntry) {
  if (row.type === 'dir') {
    enterDir(row)
  } else {
    openHistory(row)
  }
}

function triggerDownload(versionNo: number, filePath: string) {
  const link = document.createElement('a')
  link.href = archiveApi.downloadUrl(archiveId.value, versionNo, filePath)
  link.rel = 'noopener'
  document.body.appendChild(link)
  link.click()
  link.remove()
}

function downloadEntry(entry: ArchiveFileEntry) {
  if (selectedVersionNo.value === null) {
    return
  }
  triggerDownload(selectedVersionNo.value, entry.path)
}

async function openHistory(entry: ArchiveFileEntry) {
  if (selectedVersionNo.value === null) {
    return
  }
  historyPath.value = entry.path
  historyItems.value = []
  historyVisible.value = true
  historyLoading.value = true
  try {
    const { data } = await archiveApi.getFileHistory(archiveId.value, {
      path: entry.path,
      version: selectedVersionNo.value,
    })
    historyItems.value = data.items
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    historyLoading.value = false
  }
}

function downloadHistory(item: ArchiveFileHistoryItem) {
  if (!item.downloadable) {
    return
  }
  triggerDownload(item.version_no, item.path)
}

async function viewHistoryInVersion(item: ArchiveFileHistoryItem) {
  if (!item.downloadable) {
    return
  }
  historyVisible.value = false
  const idx = item.path.lastIndexOf('/')
  const dir = idx >= 0 ? item.path.slice(0, idx) : ''
  await selectVersion(item.version_no, dir)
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
      await refreshAfterDelete()
      await showDeleteResult()
    }
  } catch {
    /* 忽略轮询瞬时错误 */
  } finally {
    deletePolling = false
  }
}

async function refreshAfterDelete() {
  loadingVersions.value = true
  try {
    const { data } = await archiveApi.listVersions(archiveId.value, { page: 1, page_size: versionsPageSize })
    versions.value = data.items
    versionsTotal.value = data.total
    versionsPage.value = 1
    if (data.items.length === 0) {
      selectedVersionNo.value = null
      versionDetail.value = null
      entries.value = []
      currentPath.value = ''
      historyVisible.value = false
      return
    }
    const currentNo = selectedVersionNo.value
    const stillExists = currentNo !== null && data.items.some((v) => v.version_no === currentNo)
    if (stillExists && currentNo !== null) {
      await Promise.all([loadVersionDetail(currentNo), loadFiles(currentNo, currentPath.value)])
    } else {
      await selectVersion(data.items[0].version_no)
    }
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    loadingVersions.value = false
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

function goBack() {
  router.push({ name: 'archives' })
}

function versionOptionLabel(v: ArchiveVersion): string {
  const suffix = versions.value.length > 0 && v.version_no === versions.value[0].version_no
    ? ` (${t('archiveVersions.currentVersion')})`
    : ''
  return `#${v.version_no} · ${formatTime(v.created_at)} · ${triggerTypeLabel(v.trigger_type)}${suffix}`
}

function triggerTypeLabel(type: BackupTriggerType): string {
  return type === 'scheduled' ? t('archiveVersions.triggerScheduled') : t('archiveVersions.triggerManual')
}

function changeTypeLabel(type: FileChangeType): string {
  switch (type) {
    case 'added':
      return t('archiveVersions.changeAdded')
    case 'modified':
      return t('archiveVersions.changeModified')
    case 'deleted':
      return t('archiveVersions.changeDeleted')
    case 'renamed':
      return t('archiveVersions.changeRenamed')
    case 'permission_changed':
      return t('archiveVersions.changePermissionChanged')
    default:
      return type
  }
}

function changeTypeTag(type: FileChangeType): 'success' | 'warning' | 'danger' | 'info' | 'primary' {
  switch (type) {
    case 'added':
      return 'success'
    case 'modified':
      return 'warning'
    case 'deleted':
      return 'danger'
    case 'renamed':
      return 'primary'
    default:
      return 'info'
  }
}

function modeOctal(mode: number): string {
  if (!mode) {
    return '—'
  }
  return `0${mode.toString(8).padStart(3, '0')}`
}

function modeText(item: ArchiveFileHistoryItem): string {
  if (item.old_mode && item.old_mode !== item.mode) {
    return `${modeOctal(item.old_mode)} → ${modeOctal(item.mode)}`
  }
  return modeOctal(item.mode)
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

.versions-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  margin-bottom: 16px;
}

.section-card {
  margin-bottom: 16px;
  border: 1px solid var(--archive-border);
  border-radius: 14px;
}

.card-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.card-title {
  font-weight: 600;
}

.sub-text {
  color: var(--archive-muted);
  font-size: 12px;
}

.diff-stats {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 14px;
}

.diff-label {
  color: var(--archive-muted);
  font-size: 13px;
}

.explorer-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 12px;
}

.crumb-link {
  color: var(--archive-accent);
  cursor: pointer;
}

.entry-name {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  word-break: break-all;
}

.entry-dir {
  color: var(--archive-accent);
  cursor: pointer;
  font-weight: 500;
}

.entry-icon {
  font-size: 16px;
}

.entry-cards {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 60px;
}

.entry-card {
  padding: 12px;
  border: 1px solid var(--archive-border);
  border-radius: 10px;
  background: var(--archive-surface);
}

.entry-card-meta {
  margin-top: 4px;
  color: var(--archive-muted);
  font-size: 12px;
}

.entry-card-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
}

.history-path {
  margin-bottom: 12px;
  padding: 8px 10px;
  border: 1px solid var(--archive-border);
  border-radius: 8px;
  background: var(--archive-bg);
  font-size: 13px;
  word-break: break-all;
}

.history-list {
  min-height: 80px;
}

.history-item {
  padding: 12px;
  margin-bottom: 12px;
  border: 1px solid var(--archive-border);
  border-radius: 10px;
  background: var(--archive-surface);
}

.history-item-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 8px;
}

.history-version {
  font-size: 13px;
  font-weight: 600;
}

.history-row {
  display: flex;
  gap: 8px;
  padding: 3px 0;
  font-size: 13px;
}

.history-label {
  flex: 0 0 70px;
  color: var(--archive-muted);
}

.history-value {
  min-width: 0;
  flex: 1;
  word-break: break-all;
}

.history-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
}

.empty-hint {
  margin: 0 0 12px;
  color: var(--archive-muted);
  font-size: 13px;
}

.deleting-alert {
  margin-bottom: 12px;
}

.card-header-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.batch-hint {
  margin: 0 0 10px;
  color: var(--archive-muted);
  font-size: 13px;
}

.batch-alert {
  margin-bottom: 10px;
}

.batch-selected {
  margin: 10px 0 0;
  color: var(--archive-muted);
  font-size: 13px;
}
</style>
