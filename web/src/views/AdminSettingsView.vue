<template>
  <section class="page">
    <div class="page-header">
      <div>
        <h1 class="page-title">{{ t('settings.title') }}</h1>
        <p class="page-subtitle">{{ t('settings.subtitle') }}</p>
      </div>
      <el-button type="primary" :loading="saving" @click="save">{{ t('common.save') }}</el-button>
    </div>

    <el-alert :title="t('settings.hint')" type="warning" :closable="false" style="margin-bottom: 16px" />

    <el-card v-loading="loading" shadow="never" class="placeholder-card">
      <el-form ref="formRef" :model="form" :rules="rules" label-position="top" style="max-width: 560px">
        <el-form-item :label="t('settings.appName')" prop="app_name">
          <el-input v-model="form.app_name" maxlength="64" show-word-limit />
        </el-form-item>
        <el-form-item :label="t('settings.backupRoot')">
          <el-input :model-value="form.backup_root" readonly />
          <div class="field-hint">{{ backupRootHint }}</div>
        </el-form-item>
        <el-form-item :label="t('settings.retentionDays')" prop="retention_days">
          <el-input-number v-model="form.retention_days" :min="1" :max="3650" />
        </el-form-item>
      </el-form>
    </el-card>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { adminApi } from '@/api'
import { errorMessage } from '@/api/client'
import { useAppStore } from '@/stores/app'
import type { Settings } from '@/types'

const { t } = useI18n()
const app = useAppStore()

const formRef = ref<FormInstance>()
const loading = ref(false)
const saving = ref(false)
const form = reactive<Settings>({
  app_name: '',
  retention_days: 90,
  backup_root: '',
})

const backupRootHint = computed(() =>
  app.mode === 'fnos' ? t('settings.backupRootFnosHint') : t('settings.backupRootStandaloneHint'),
)

const rules = computed<FormRules>(() => ({
  app_name: [{ required: true, message: t('settings.appNameRequired'), trigger: 'blur' }],
  retention_days: [{ required: true, message: t('settings.retentionRequired'), trigger: 'change' }],
}))

onMounted(load)

async function load() {
  loading.value = true
  try {
    const { data } = await adminApi.getSettings()
    Object.assign(form, data)
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!formRef.value) {
    return
  }
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) {
    return
  }

  saving.value = true
  try {
    const { data } = await adminApi.saveSettings({
      app_name: form.app_name,
      retention_days: form.retention_days,
    })
    Object.assign(form, data)
    if (app.info) {
      app.info.app_name = data.app_name
    }
    ElMessage.success(t('settings.saved'))
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.field-hint {
  margin-top: 6px;
  color: var(--archive-muted);
  font-size: 12px;
  line-height: 1.6;
}
</style>
