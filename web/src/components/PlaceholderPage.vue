<template>
  <section class="page">
    <div class="page-header">
      <div>
        <h1 class="page-title">{{ title }}</h1>
        <p v-if="subtitle" class="page-subtitle">{{ subtitle }}</p>
      </div>
      <el-button v-if="actionLabel && auth.isAdmin" type="primary" @click="notifyDeveloping">
        {{ actionLabel }}
      </el-button>
    </div>

    <el-card shadow="never" class="placeholder-card">
      <el-empty :description="emptyText || t('placeholder.empty')">
        <el-tag :type="auth.isAdmin ? 'success' : 'info'" effect="plain">
          {{ auth.isAdmin ? t('common.adminReadWrite') : t('common.readOnly') }}
        </el-tag>
      </el-empty>
    </el-card>

    <el-alert
      class="readonly-alert"
      :type="auth.isAdmin ? 'warning' : 'info'"
      :closable="false"
      :title="auth.isAdmin ? t('placeholder.developingHint') : t('placeholder.readOnlyHint')"
    />
  </section>
</template>

<script setup lang="ts">
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'

withDefaults(
  defineProps<{
    title: string
    subtitle?: string
    emptyText?: string
    actionLabel?: string
  }>(),
  {
    subtitle: '',
    emptyText: '',
    actionLabel: '',
  },
)

const { t } = useI18n()
const auth = useAuthStore()

function notifyDeveloping() {
  ElMessage.info(t('placeholder.developing'))
}
</script>
