<template>
  <div class="auth-page">
    <div class="auth-card">
      <div class="auth-brand">
        <span class="auth-brand-mark"><el-icon><Files /></el-icon></span>
        <div>
          <h1 class="auth-title">{{ app.appName }}</h1>
          <p class="auth-subtitle">{{ t('app.subtitle') }}</p>
        </div>
      </div>

      <template v-if="app.mode === 'fnos'">
        <div class="gateway-card">
          <div class="gateway-icon"><el-icon><Monitor /></el-icon></div>
          <h2 class="auth-title">{{ t('auth.gatewayTitle') }}</h2>
          <p class="gateway-message">{{ t('auth.gatewayMessage') }}</p>
          <el-button type="primary" @click="retry">{{ t('common.retry') }}</el-button>
        </div>
      </template>

      <template v-else>
        <h2 class="auth-title">{{ t('auth.loginTitle') }}</h2>
        <p class="auth-subtitle" style="margin-bottom: 22px">{{ t('auth.loginSubtitle') }}</p>
        <el-form ref="formRef" :model="form" :rules="rules" label-position="top" @keyup.enter="submit">
          <el-form-item :label="t('auth.username')" prop="username">
            <el-input v-model="form.username" autocomplete="username" />
          </el-form-item>
          <el-form-item :label="t('auth.password')" prop="password">
            <el-input v-model="form.password" type="password" show-password autocomplete="current-password" />
          </el-form-item>
        </el-form>
        <el-button type="primary" style="width: 100%" :loading="submitting" @click="submit">
          {{ submitting ? t('auth.loggingIn') : t('auth.login') }}
        </el-button>
      </template>

      <div class="auth-footer">{{ t('app.version') }} {{ app.version }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { Files, Monitor } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { errorMessage } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const { t } = useI18n()
const router = useRouter()
const app = useAppStore()
const auth = useAuthStore()

const formRef = ref<FormInstance>()
const form = reactive({ username: '', password: '' })
const submitting = ref(false)

const rules = computed<FormRules>(() => ({
  username: [{ required: true, message: t('auth.usernameRequired'), trigger: 'blur' }],
  password: [{ required: true, message: t('auth.passwordRequired'), trigger: 'blur' }],
}))

onMounted(async () => {
  try {
    if (!auth.loaded) {
      await auth.fetchMe()
    }
  } catch {
    return
  }
  if (auth.user) {
    router.replace({ name: 'dashboard' })
  }
})

async function submit() {
  if (!formRef.value) {
    return
  }
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) {
    return
  }

  submitting.value = true
  try {
    await auth.login(form.username, form.password)
    ElMessage.success(t('auth.loginSuccess'))
    router.replace({ name: 'dashboard' })
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    submitting.value = false
  }
}

function retry() {
  window.location.reload()
}
</script>
