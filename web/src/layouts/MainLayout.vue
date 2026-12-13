<template>
  <div class="app-shell">
    <aside v-if="!isMobile" class="sidebar">
      <div class="brand">
        <span class="brand-mark"><el-icon><Files /></el-icon></span>
        <div class="brand-text">
          <strong>{{ app.appName }}</strong>
          <small>{{ t('app.subtitle') }}</small>
        </div>
      </div>

      <nav class="sidebar-nav">
        <router-link v-for="item in mainNav" :key="item.name" :to="{ name: item.name }" class="nav-item">
          <el-icon><component :is="item.icon" /></el-icon>
          <span>{{ item.label }}</span>
        </router-link>

        <template v-if="adminNav.length">
          <div class="nav-group-title">{{ t('nav.admin') }}</div>
          <router-link v-for="item in adminNav" :key="item.name" :to="{ name: item.name }" class="nav-item">
            <el-icon><component :is="item.icon" /></el-icon>
            <span>{{ item.label }}</span>
          </router-link>
        </template>
      </nav>

      <div class="sidebar-footer">{{ t('app.version') }} {{ app.version }}</div>
    </aside>

    <div class="main-column">
      <header class="topbar">
        <el-button v-if="isMobile" text class="menu-button mobile-only" @click="drawerVisible = true">
          <el-icon><Menu /></el-icon>
        </el-button>
        <div class="topbar-title">{{ currentTitle }}</div>
        <div class="topbar-spacer" />
        <el-tag size="small" effect="plain">
          {{ app.mode === 'fnos' ? t('common.fnosMode') : t('common.standaloneMode') }}
        </el-tag>
        <el-dropdown trigger="click" @command="onCommand">
          <span class="user-chip">
            <el-avatar :size="28">{{ initial }}</el-avatar>
            <span class="user-name">{{ auth.user?.display_name || auth.user?.username }}</span>
            <el-tag size="small" :type="auth.isAdmin ? 'danger' : 'info'" effect="plain">
              {{ roleLabel }}
            </el-tag>
            <el-icon><ArrowDown /></el-icon>
          </span>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item disabled>{{ auth.user?.username }}</el-dropdown-item>
              <el-dropdown-item
                v-if="app.mode === 'standalone' && auth.user?.auth_source === 'local'"
                command="password"
              >
                {{ t('nav.changePassword') }}
              </el-dropdown-item>
              <el-dropdown-item v-if="app.mode === 'standalone'" divided command="logout">
                <el-icon><SwitchButton /></el-icon>
                {{ t('nav.logout') }}
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </header>

      <main class="content">
        <router-view />
      </main>
    </div>

    <el-drawer v-model="drawerVisible" class="mobile-nav-drawer" direction="ltr" size="78%" :with-header="false">
      <div class="brand drawer-brand">
        <span class="brand-mark"><el-icon><Files /></el-icon></span>
        <div class="brand-text">
          <strong>{{ app.appName }}</strong>
          <small>{{ t('app.subtitle') }}</small>
        </div>
      </div>
      <nav class="sidebar-nav">
        <router-link
          v-for="item in mainNav"
          :key="item.name"
          :to="{ name: item.name }"
          class="nav-item"
          @click="drawerVisible = false"
        >
          <el-icon><component :is="item.icon" /></el-icon>
          <span>{{ item.label }}</span>
        </router-link>
        <template v-if="adminNav.length">
          <div class="nav-group-title">{{ t('nav.admin') }}</div>
          <router-link
            v-for="item in adminNav"
            :key="item.name"
            :to="{ name: item.name }"
            class="nav-item"
            @click="drawerVisible = false"
          >
            <el-icon><component :is="item.icon" /></el-icon>
            <span>{{ item.label }}</span>
          </router-link>
        </template>
      </nav>
      <div class="sidebar-footer">{{ t('app.version') }} {{ app.version }}</div>
    </el-drawer>

    <el-dialog v-model="passwordVisible" :title="t('nav.changePassword')" width="420px">
      <el-form ref="passwordFormRef" :model="passwordForm" :rules="passwordRules" label-position="top">
        <el-form-item :label="t('auth.oldPassword')" prop="oldPassword">
          <el-input v-model="passwordForm.oldPassword" type="password" show-password autocomplete="current-password" />
        </el-form-item>
        <el-form-item :label="t('auth.newPassword')" prop="newPassword">
          <el-input v-model="passwordForm.newPassword" type="password" show-password autocomplete="new-password" />
        </el-form-item>
        <el-form-item :label="t('auth.confirmPassword')" prop="confirmPassword">
          <el-input v-model="passwordForm.confirmPassword" type="password" show-password autocomplete="new-password" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="passwordVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="passwordSubmitting" @click="submitPassword">
          {{ t('common.confirm') }}
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import type { Component } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import {
  ArrowDown,
  Clock,
  Files,
  List,
  Menu,
  Odometer,
  Setting,
  SwitchButton,
  User,
} from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { errorMessage } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

interface NavItem {
  name: string
  label: string
  icon: Component
}

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const app = useAppStore()
const auth = useAuthStore()

const drawerVisible = ref(false)
const isMobile = ref(false)
let mediaQuery: MediaQueryList | null = null

function onMediaChange(event: MediaQueryListEvent) {
  isMobile.value = event.matches
  if (!event.matches) {
    drawerVisible.value = false
  }
}

onMounted(() => {
  mediaQuery = window.matchMedia('(max-width: 900px)')
  isMobile.value = mediaQuery.matches
  mediaQuery.addEventListener('change', onMediaChange)
})

onBeforeUnmount(() => {
  mediaQuery?.removeEventListener('change', onMediaChange)
})

const mainNav = computed<NavItem[]>(() => [
  { name: 'dashboard', label: t('nav.dashboard'), icon: Odometer },
  { name: 'archives', label: t('nav.archives'), icon: Files },
  { name: 'tasks', label: t('nav.tasks'), icon: List },
  { name: 'runs', label: t('nav.runs'), icon: Clock },
])

const adminNav = computed<NavItem[]>(() =>
  auth.isAdmin
    ? [
        { name: 'admin-settings', label: t('nav.settings'), icon: Setting },
        { name: 'admin-users', label: t('nav.users'), icon: User },
      ]
    : [],
)

const currentTitle = computed(() => {
  const name = String(route.name || '')
  const all = [...mainNav.value, ...adminNav.value]
  return all.find((item) => item.name === name)?.label ?? t('app.title')
})

const initial = computed(() => (auth.user?.display_name || auth.user?.username || '?').slice(0, 1).toUpperCase())
const roleLabel = computed(() => (auth.isAdmin ? t('common.admin') : t('common.user')))

const passwordVisible = ref(false)
const passwordSubmitting = ref(false)
const passwordFormRef = ref<FormInstance>()
const passwordForm = reactive({
  oldPassword: '',
  newPassword: '',
  confirmPassword: '',
})

const passwordRules = computed<FormRules>(() => ({
  oldPassword: [{ required: true, message: t('auth.oldPasswordRequired'), trigger: 'blur' }],
  newPassword: [{ required: true, min: 8, message: t('auth.passwordRule'), trigger: 'blur' }],
  confirmPassword: [{ required: true, message: t('auth.confirmRequired'), trigger: 'blur' }],
}))

function openPasswordDialog() {
  passwordForm.oldPassword = ''
  passwordForm.newPassword = ''
  passwordForm.confirmPassword = ''
  passwordFormRef.value?.clearValidate()
  passwordVisible.value = true
}

async function submitPassword() {
  if (!passwordFormRef.value) {
    return
  }
  const valid = await passwordFormRef.value.validate().catch(() => false)
  if (!valid) {
    return
  }
  if (passwordForm.newPassword !== passwordForm.confirmPassword) {
    ElMessage.error(t('auth.passwordMismatch'))
    return
  }

  passwordSubmitting.value = true
  try {
    await auth.changePassword(passwordForm.oldPassword, passwordForm.newPassword)
    ElMessage.success(t('auth.passwordChanged'))
    passwordVisible.value = false
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    passwordSubmitting.value = false
  }
}

async function onCommand(command: string | number | object) {
  const cmd = String(command)
  if (cmd === 'password') {
    openPasswordDialog()
    return
  }
  if (cmd === 'logout') {
    await auth.logout()
    ElMessage.success(t('auth.loggedOut'))
    router.replace({ name: 'login' })
  }
}
</script>
