<template>
  <el-dialog
    :model-value="modelValue"
    :title="title || t('picker.title')"
    :width="dialogWidth"
    append-to-body
    @update:model-value="emit('update:modelValue', $event)"
    @open="onOpen"
  >
    <div class="picker">
      <div class="picker-toolbar">
        <el-button :icon="ArrowLeft" :disabled="!parent || loading" @click="load(parent)">
          {{ t('picker.parent') }}
        </el-button>
        <el-input :model-value="currentPath" readonly class="picker-path" />
        <el-button :icon="Refresh" :loading="loading" @click="load(currentPath)" />
      </div>

      <div v-loading="loading" class="picker-list">
        <el-empty v-if="!loading && !items.length" :description="t('picker.empty')" />
        <button
          v-for="item in items"
          :key="item.path"
          type="button"
          class="picker-item"
          @click="load(item.path)"
        >
          <el-icon><Folder /></el-icon>
          <span class="picker-item-name">{{ item.name }}</span>
        </button>
      </div>
    </div>

    <template #footer>
      <el-button @click="close">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :disabled="loading || !currentPath" @click="confirm">
        {{ t('picker.select') }}
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { ArrowLeft, Folder, Refresh } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { adminApi } from '@/api'
import { errorMessage } from '@/api/client'
import type { DirectoryEntry } from '@/types'

const props = defineProps<{
  modelValue: boolean
  initialPath?: string
  title?: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'select', path: string): void
}>()

const { t } = useI18n()

const isMobile = ref(false)
let mediaQuery: MediaQueryList | null = null

function onMediaChange(event: MediaQueryListEvent) {
  isMobile.value = event.matches
}

onMounted(() => {
  mediaQuery = window.matchMedia('(max-width: 900px)')
  isMobile.value = mediaQuery.matches
  mediaQuery.addEventListener('change', onMediaChange)
})

onBeforeUnmount(() => {
  mediaQuery?.removeEventListener('change', onMediaChange)
})

const dialogWidth = computed(() => (isMobile.value ? '92%' : '640px'))

const loading = ref(false)
const currentPath = ref('')
const parent = ref('')
const items = ref<DirectoryEntry[]>([])

async function load(path: string, silent = false): Promise<boolean> {
  loading.value = true
  try {
    const { data } = await adminApi.listDirectories(path)
    currentPath.value = data.path
    parent.value = data.parent
    items.value = data.items
    return true
  } catch (err) {
    if (!silent) {
      ElMessage.error(errorMessage(err))
    }
    return false
  } finally {
    loading.value = false
  }
}

async function onOpen() {
  const start = props.initialPath?.trim() || '/'
  if (!(await load(start, true)) && start !== '/') {
    await load('/', false)
  }
}

function close() {
  emit('update:modelValue', false)
}

function confirm() {
  if (!currentPath.value) {
    return
  }
  emit('select', currentPath.value)
  close()
}
</script>

<style scoped>
.picker-toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}

.picker-path {
  min-width: 0;
  flex: 1;
}

.picker-list {
  display: flex;
  min-height: 220px;
  max-height: 360px;
  flex-direction: column;
  gap: 2px;
  overflow-y: auto;
  padding: 4px;
  border: 1px solid var(--archive-border);
  border-radius: 10px;
  background: var(--archive-surface);
}

.picker-item {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--archive-text);
  cursor: pointer;
  font-size: 14px;
  text-align: left;
  transition: background 0.15s ease;
}

.picker-item:hover {
  background: var(--archive-accent-soft);
}

.picker-item .el-icon {
  color: var(--archive-accent);
  font-size: 18px;
}

.picker-item-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@media (max-width: 900px) {
  .picker-toolbar {
    flex-wrap: wrap;
  }

  .picker-path {
    order: 3;
    flex-basis: 100%;
  }

  .picker-list {
    max-height: 50vh;
  }
}
</style>
