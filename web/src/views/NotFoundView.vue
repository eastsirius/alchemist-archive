<template>
  <div class="auth-page">
    <div class="auth-card" style="text-align: center">
      <h1 class="auth-title">{{ t('error.notFoundTitle') }}</h1>
      <p class="auth-subtitle" style="margin-bottom: 22px">{{ t('error.notFoundMessage') }}</p>
      <el-button type="primary" @click="router.replace({ name: 'dashboard' })">
        {{ t('nav.dashboard') }}
      </el-button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const router = useRouter()
</script>
