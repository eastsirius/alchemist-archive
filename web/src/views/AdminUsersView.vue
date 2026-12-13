<template>
  <section class="page">
    <div class="page-header">
      <div>
        <h1 class="page-title">{{ t('users.title') }}</h1>
        <p class="page-subtitle">{{ t('users.subtitle') }}</p>
      </div>
      <el-button v-if="!isFnos" type="primary" @click="openCreate">{{ t('users.create') }}</el-button>
    </div>

    <el-alert v-if="isFnos" :title="t('users.fnosHint')" type="info" :closable="false" style="margin-bottom: 16px" />

    <el-card shadow="never" class="placeholder-card">
      <div class="table-toolbar">
        <el-input
          v-model="query"
          :placeholder="t('users.searchPlaceholder')"
          clearable
          style="max-width: 280px"
          @keyup.enter="search"
          @clear="search"
        />
        <el-button :icon="Search" @click="search">{{ t('common.search') }}</el-button>
        <el-button :icon="Refresh" @click="load">{{ t('common.refresh') }}</el-button>
      </div>

      <el-table v-loading="loading" :data="users" stripe>
        <el-table-column prop="username" :label="t('users.username')" min-width="140" />
        <el-table-column prop="display_name" :label="t('users.displayName')" min-width="140" />
        <el-table-column :label="t('users.authSource')" width="110">
          <template #default="{ row }">
            <el-tag size="small" effect="plain" :type="row.auth_source === 'fnos' ? 'warning' : 'info'">
              {{ row.auth_source === 'fnos' ? t('users.fnosSource') : t('users.localSource') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('users.role')" width="110">
          <template #default="{ row }">
            <el-tag size="small" :type="row.is_platform_admin ? 'danger' : 'info'" effect="plain">
              {{ row.is_platform_admin ? t('users.roleAdmin') : t('users.roleUser') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('common.status')" width="100">
          <template #default="{ row }">
            <el-tag size="small" :type="row.is_disabled ? 'info' : 'success'" effect="plain">
              {{ row.is_disabled ? t('common.disabled') : t('common.enabled') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('users.lastLogin')" min-width="170">
          <template #default="{ row }">{{ formatTime(row.last_login_at) }}</template>
        </el-table-column>
        <el-table-column :label="t('common.actions')" width="240" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openEdit(row)">{{ t('common.edit') }}</el-button>
            <el-button v-if="!isFnos" link type="primary" @click="openPassword(row)">
              {{ t('users.resetPassword') }}
            </el-button>
            <el-button
              link
              :type="row.is_disabled ? 'success' : 'danger'"
              :disabled="row.id === auth.user?.id"
              @click="toggleDisabled(row)"
            >
              {{ row.is_disabled ? t('users.enable') : t('users.disable') }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-row">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[10, 20, 50]"
          layout="total, sizes, prev, pager, next"
          @current-change="load"
          @size-change="onSizeChange"
        />
      </div>
    </el-card>

    <el-dialog v-model="createVisible" :title="t('users.createTitle')" width="460px">
      <el-form ref="createFormRef" :model="createForm" :rules="createRules" label-position="top">
        <el-form-item :label="t('users.username')" prop="username">
          <el-input v-model="createForm.username" autocomplete="off" />
        </el-form-item>
        <el-form-item :label="t('users.displayName')" prop="display_name">
          <el-input v-model="createForm.display_name" />
        </el-form-item>
        <el-form-item :label="t('auth.password')" prop="password">
          <el-input v-model="createForm.password" type="password" show-password autocomplete="new-password" />
        </el-form-item>
        <el-form-item :label="t('users.role')">
          <el-switch
            v-model="createForm.is_admin"
            :active-text="t('users.roleAdmin')"
            :inactive-text="t('users.roleUser')"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="createSubmitting" @click="submitCreate">
          {{ t('common.create') }}
        </el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="editVisible" :title="t('users.editTitle')" width="460px">
      <el-form ref="editFormRef" :model="editForm" :rules="editRules" label-position="top">
        <el-form-item :label="t('users.displayName')" prop="display_name">
          <el-input v-model="editForm.display_name" :disabled="isFnos" />
        </el-form-item>
        <el-form-item :label="t('users.role')">
          <el-switch
            v-model="editForm.is_admin"
            :disabled="isFnos"
            :active-text="t('users.roleAdmin')"
            :inactive-text="t('users.roleUser')"
          />
        </el-form-item>
        <el-form-item :label="t('common.status')">
          <el-switch
            v-model="editForm.is_disabled"
            :disabled="isFnos && !!editing?.is_platform_admin"
            :active-text="t('common.disabled')"
            :inactive-text="t('common.enabled')"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="editSubmitting" @click="submitEdit">
          {{ t('common.save') }}
        </el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="passwordVisible" :title="t('users.passwordTitle')" width="420px">
      <el-form ref="passwordFormRef" :model="passwordForm" :rules="passwordRules" label-position="top">
        <el-form-item :label="t('users.newPassword')" prop="password">
          <el-input v-model="passwordForm.password" type="password" show-password autocomplete="new-password" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="passwordVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="passwordSubmitting" @click="submitPassword">
          {{ t('common.confirm') }}
        </el-button>
      </template>
    </el-dialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { adminApi } from '@/api'
import type { UpdateUserPayload } from '@/api'
import { errorMessage } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type { User } from '@/types'

const { t } = useI18n()
const app = useAppStore()
const auth = useAuthStore()
const isFnos = computed(() => app.mode === 'fnos')

const loading = ref(false)
const users = ref<User[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const query = ref('')

onMounted(load)

async function load() {
  loading.value = true
  try {
    const { data } = await adminApi.listUsers({
      query: query.value,
      page: page.value,
      page_size: pageSize.value,
    })
    users.value = data.items
    total.value = data.total
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    loading.value = false
  }
}

function search() {
  page.value = 1
  load()
}

function onSizeChange() {
  page.value = 1
  load()
}

const createVisible = ref(false)
const createSubmitting = ref(false)
const createFormRef = ref<FormInstance>()
const createForm = reactive({
  username: '',
  display_name: '',
  password: '',
  is_admin: false,
})

const createRules = computed<FormRules>(() => ({
  username: [{ required: true, message: t('auth.usernameRequired'), trigger: 'blur' }],
  display_name: [{ required: true, message: t('users.displayNameRequired'), trigger: 'blur' }],
  password: [{ required: true, min: 8, message: t('auth.passwordRule'), trigger: 'blur' }],
}))

function openCreate() {
  createForm.username = ''
  createForm.display_name = ''
  createForm.password = ''
  createForm.is_admin = false
  createFormRef.value?.clearValidate()
  createVisible.value = true
}

async function submitCreate() {
  if (!createFormRef.value) {
    return
  }
  const valid = await createFormRef.value.validate().catch(() => false)
  if (!valid) {
    return
  }

  createSubmitting.value = true
  try {
    await adminApi.createUser({ ...createForm })
    ElMessage.success(t('common.created'))
    createVisible.value = false
    page.value = 1
    await load()
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    createSubmitting.value = false
  }
}

const editVisible = ref(false)
const editSubmitting = ref(false)
const editFormRef = ref<FormInstance>()
const editing = ref<User | null>(null)
const editForm = reactive({
  display_name: '',
  is_admin: false,
  is_disabled: false,
})

const editRules = computed<FormRules>(() => ({
  display_name: [{ required: !isFnos.value, message: t('users.displayNameRequired'), trigger: 'blur' }],
}))

function openEdit(user: User) {
  editing.value = user
  editForm.display_name = user.display_name
  editForm.is_admin = user.is_platform_admin
  editForm.is_disabled = user.is_disabled
  editFormRef.value?.clearValidate()
  editVisible.value = true
}

async function submitEdit() {
  if (!editing.value) {
    return
  }

  if (!isFnos.value) {
    if (!editFormRef.value) {
      return
    }
    const valid = await editFormRef.value.validate().catch(() => false)
    if (!valid) {
      return
    }
  }

  const payload: UpdateUserPayload = isFnos.value
    ? { is_disabled: editForm.is_disabled }
    : {
        display_name: editForm.display_name,
        is_admin: editForm.is_admin,
        is_disabled: editForm.is_disabled,
      }

  editSubmitting.value = true
  try {
    await adminApi.updateUser(editing.value.id, payload)
    ElMessage.success(t('common.saved'))
    editVisible.value = false
    await load()
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    editSubmitting.value = false
  }
}

const passwordVisible = ref(false)
const passwordSubmitting = ref(false)
const passwordTarget = ref<User | null>(null)
const passwordFormRef = ref<FormInstance>()
const passwordForm = reactive({ password: '' })

const passwordRules = computed<FormRules>(() => ({
  password: [{ required: true, min: 8, message: t('auth.passwordRule'), trigger: 'blur' }],
}))

function openPassword(user: User) {
  passwordTarget.value = user
  passwordForm.password = ''
  passwordFormRef.value?.clearValidate()
  passwordVisible.value = true
}

async function submitPassword() {
  if (!passwordFormRef.value || !passwordTarget.value) {
    return
  }
  const valid = await passwordFormRef.value.validate().catch(() => false)
  if (!valid) {
    return
  }

  passwordSubmitting.value = true
  try {
    await adminApi.resetPassword(passwordTarget.value.id, passwordForm.password)
    ElMessage.success(t('common.saved'))
    passwordVisible.value = false
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    passwordSubmitting.value = false
  }
}

async function toggleDisabled(user: User) {
  const next = !user.is_disabled
  const message = next
    ? t('users.confirmDisable', { name: user.username })
    : t('users.confirmEnable', { name: user.username })

  try {
    await ElMessageBox.confirm(message, t('common.tip'), { type: 'warning' })
  } catch {
    return
  }

  try {
    await adminApi.updateUser(user.id, { is_disabled: next })
    ElMessage.success(t('common.saved'))
    await load()
  } catch (err) {
    ElMessage.error(errorMessage(err))
  }
}

function formatTime(value: string | null): string {
  if (!value) {
    return '—'
  }
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString('zh-CN')
}
</script>
