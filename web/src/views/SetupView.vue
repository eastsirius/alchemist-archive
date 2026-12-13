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

      <h2 class="auth-title">{{ t('setup.title') }}</h2>
      <p class="auth-subtitle" style="margin-bottom: 22px">{{ t('setup.subtitle') }}</p>

      <el-form ref="formRef" :model="form" :rules="rules" label-position="top" @keyup.enter="submit">
        <el-form-item :label="t('setup.displayName')" prop="displayName">
          <el-input
            v-model="form.displayName"
            :placeholder="t('setup.displayNamePlaceholder')"
            maxlength="128"
            autocomplete="name"
          />
        </el-form-item>
        <el-form-item :label="t('setup.password')" prop="password">
          <el-input v-model="form.password" type="password" show-password autocomplete="new-password" />
        </el-form-item>
        <el-form-item :label="t('setup.confirmPassword')" prop="confirmPassword">
          <el-input v-model="form.confirmPassword" type="password" show-password autocomplete="new-password" />
        </el-form-item>
      </el-form>

      <el-button type="primary" style="width: 100%" :loading="submitting" @click="submit">
        {{ submitting ? t('setup.submitting') : t('setup.submit') }}
      </el-button>

      <p class="auth-footer">{{ t('setup.note') }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { Files } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { errorMessage } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const { t } = useI18n()
const router = useRouter()
const app = useAppStore()
const auth = useAuthStore()

const formRef = ref<FormInstance>()
const form = reactive({
  displayName: '',
  password: '',
  confirmPassword: '',
})
const submitting = ref(false)

const rules = computed<FormRules>(() => ({
  password: [{ required: true, min: 8, message: t('auth.passwordRule'), trigger: 'blur' }],
  confirmPassword: [{ required: true, message: t('auth.confirmRequired'), trigger: 'blur' }],
}))

onMounted(() => {
  if (app.mode === 'fnos') {
    router.replace({ name: 'dashboard' })
    return
  }
  if (app.loaded && !app.setupRequired) {
    router.replace({ name: 'login' })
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
  if (form.password !== form.confirmPassword) {
    ElMessage.error(t('auth.passwordMismatch'))
    return
  }

  submitting.value = true
  try {
    await auth.setup(form.password, form.displayName)
    ElMessage.success(t('setup.success'))
    router.replace({ name: 'dashboard' })
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    submitting.value = false
  }
}
</script>
