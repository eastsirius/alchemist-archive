<template>
  <section class="page">
    <div class="page-header">
      <div>
        <div class="title-row">
          <el-button text :icon="ArrowLeft" @click="goBack">{{ t('archiveVersions.back') }}</el-button>
          <el-button text @click="goDetail">{{ t('archiveVersions.backToDetail') }}</el-button>
        </div>
        <h1 class="page-title">{{ archive ? archive.name : t('archiveVersions.previewTitle') }}</h1>
        <p class="page-subtitle">
          {{ archive ? `${t('archiveVersions.previewTitle')} · ${archive.name}` : t('archiveVersions.subtitle') }}
        </p>
      </div>
    </div>

    <el-card v-if="loadError" shadow="never" class="placeholder-card">
      <el-empty :description="t('archiveVersions.archiveNotFound')">
        <el-button type="primary" @click="goBack">{{ t('archiveVersions.back') }}</el-button>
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
          v-model="versionSelection"
          :placeholder="t('archiveVersions.selectVersion')"
          :loading="loadingVersions"
          style="min-width: 280px"
          @change="onVersionChange"
        >
          <el-option :label="t('archiveVersions.currentSourceVersion')" value="current" />
          <el-option
            v-for="v in versions"
            :key="v.version_no"
            :label="versionOptionLabel(v)"
            :value="v.version_no"
          />
        </el-select>
        <el-tag v-if="isSourceVersion" type="primary" effect="plain">
          {{ t('archiveVersions.sourceVersionTag') }}
        </el-tag>
        <el-tag v-else-if="isCurrentVersion" type="success" effect="plain">
          {{ t('archiveVersions.currentVersion') }}
        </el-tag>
        <el-tag v-else type="info" effect="plain">
          {{ t('archiveVersions.historyVersion') }}
        </el-tag>
        <el-button v-if="hasMoreVersions" :loading="loadingVersions" @click="loadMoreVersions">
          {{ t('archiveVersions.loadMoreVersions') }}
        </el-button>
      </div>

      <el-alert
        v-if="isSourceVersion && archive"
        class="source-alert"
        type="info"
        :closable="false"
        :title="t('archiveVersions.sourceHint')"
        :description="archive.data_dir"
      />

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
          <el-tag v-if="isSourceVersion" size="small" type="primary" effect="plain">
            {{ t('archiveVersions.sourceVersionTag') }}
          </el-tag>
          <el-tag v-else-if="selectedVersionNo !== null" size="small" :type="isCurrentVersion ? 'success' : 'info'" effect="plain">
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
import { ElMessage } from 'element-plus'
import { ArrowLeft, Document, Download, Folder, Refresh } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { archiveApi } from '@/api'
import { errorMessage } from '@/api/client'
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

const versionSelection = ref<'current' | number>('current')
const isSourceVersion = computed(() => versionSelection.value === 'current')
const selectedVersionNo = computed(() => (typeof versionSelection.value === 'number' ? versionSelection.value : null))
const isCurrentVersion = computed(
  () =>
    typeof versionSelection.value === 'number' &&
    versions.value.length > 0 &&
    versionSelection.value === versions.value[0].version_no,
)
const isDeleting = computed(() => !!archive.value?.deleting_versions)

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

onMounted(async () => {
  mediaQuery = window.matchMedia('(max-width: 900px)')
  isMobile.value = mediaQuery.matches
  mediaQuery.addEventListener('change', onMediaChange)
  await loadArchive()
  if (!loadError.value) {
    await loadVersions()
    let initial: 'current' | number = 'current'
    const raw = route.query.version
    if (typeof raw === 'string' && raw !== '' && raw !== 'current') {
      const parsed = Number(raw)
      if (Number.isInteger(parsed) && parsed > 0) {
        initial = parsed
        await ensureVersionOption(parsed)
      }
    }
    versionSelection.value = initial
    await loadFiles('')
  }
})

onBeforeUnmount(() => {
  mediaQuery?.removeEventListener('change', onMediaChange)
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

async function ensureVersionOption(versionNo: number) {
  if (versions.value.some((v) => v.version_no === versionNo)) {
    return
  }
  try {
    const { data } = await archiveApi.getVersion(archiveId.value, versionNo)
    versions.value = [...versions.value, data].sort((a, b) => b.version_no - a.version_no)
  } catch {
    /* 版本不存在时由文件加载接口给出错误 */
  }
}

async function selectVersion(value: 'current' | number, dirPath = '', updateQuery = true) {
  versionSelection.value = value
  currentPath.value = dirPath
  entries.value = []
  historyVisible.value = false
  if (updateQuery) {
    const query = { ...route.query }
    if (value === 'current') {
      delete query.version
    } else {
      query.version = String(value)
    }
    await router.replace({ name: 'archive-preview', params: route.params, query }).catch(() => undefined)
  }
  await loadFiles(dirPath)
}

function onVersionChange(value: 'current' | number) {
  void selectVersion(value, '')
}

async function loadFiles(dirPath: string) {
  if (isSourceVersion.value) {
    loadingFiles.value = true
    try {
      const { data } = await archiveApi.listSourceFiles(archiveId.value, dirPath)
      if (!isSourceVersion.value) {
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
    return
  }
  const versionNo = typeof versionSelection.value === 'number' ? versionSelection.value : null
  if (versionNo === null) {
    return
  }
  loadingFiles.value = true
  try {
    const { data } = await archiveApi.listVersionFiles(archiveId.value, versionNo, dirPath)
    if (versionSelection.value !== versionNo) {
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
  void loadFiles(currentPath.value)
}

function navigateTo(dirPath: string) {
  void loadFiles(dirPath)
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
    void openHistory(row)
  }
}

function triggerLinkDownload(href: string) {
  const link = document.createElement('a')
  link.href = href
  link.rel = 'noopener'
  document.body.appendChild(link)
  link.click()
  link.remove()
}

function triggerDownload(versionNo: number, filePath: string) {
  triggerLinkDownload(archiveApi.downloadUrl(archiveId.value, versionNo, filePath))
}

function downloadEntry(entry: ArchiveFileEntry) {
  if (isSourceVersion.value) {
    triggerLinkDownload(archiveApi.sourceDownloadUrl(archiveId.value, entry.path))
    return
  }
  if (selectedVersionNo.value !== null) {
    triggerDownload(selectedVersionNo.value, entry.path)
  }
}

async function openHistory(entry: ArchiveFileEntry) {
  historyPath.value = entry.path
  historyItems.value = []
  historyVisible.value = true
  historyLoading.value = true
  try {
    if (isSourceVersion.value) {
      const { data } = await archiveApi.getSourceFileHistory(archiveId.value, entry.path)
      historyItems.value = data.items
    } else if (selectedVersionNo.value !== null) {
      const { data } = await archiveApi.getFileHistory(archiveId.value, {
        path: entry.path,
        version: selectedVersionNo.value,
      })
      historyItems.value = data.items
    }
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

function goBack() {
  router.push({ name: 'archives' })
}

function goDetail() {
  router.push({ name: 'archive-detail', params: { id: archiveId.value } })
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

.source-alert {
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

.deleting-alert {
  margin-bottom: 16px;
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
  flex: 0 0 76px;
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
</style>
