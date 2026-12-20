<template>
  <el-dialog
    :model-value="modelValue"
    :title="task ? t('tasks.editTitle') : t('tasks.createTitle')"
    :width="isMobile ? '94%' : '720px'"
    append-to-body
    @update:model-value="emit('update:modelValue', $event)"
  >
    <el-steps :active="step" finish-status="success" align-center class="task-steps">
      <el-step :title="t('tasks.stepGeneral')" />
      <el-step :title="t('tasks.stepBackup')" />
      <el-step :title="t('tasks.stepManagement')" />
      <el-step :title="t('tasks.stepConfirm')" />
    </el-steps>

    <el-form ref="formRef" :model="form" :rules="rules" label-position="top" class="task-form">
      <template v-if="step === 0">
        <el-form-item :label="t('tasks.name')" prop="name">
          <el-input v-model="form.name" maxlength="64" show-word-limit autocomplete="off" />
        </el-form-item>
        <el-form-item :label="t('tasks.description')" prop="description">
          <el-input v-model="form.description" type="textarea" :rows="2" maxlength="512" />
        </el-form-item>
        <el-form-item :label="t('tasks.enabled')">
          <el-switch v-model="form.enabled" />
        </el-form-item>
        <el-form-item :label="t('tasks.archives')" prop="archive_ids">
          <el-select
            v-model="form.archive_ids"
            multiple
            filterable
            :placeholder="t('tasks.archivesPlaceholder')"
            style="width: 100%"
          >
            <el-option v-for="archive in archives" :key="archive.id" :label="archive.name" :value="archive.id" />
          </el-select>
          <div class="field-hint">{{ t('tasks.archivesHint') }}</div>
        </el-form-item>
      </template>

      <template v-else-if="step === 1">
        <el-form-item :label="t('tasks.triggerType')" prop="trigger_type">
          <el-radio-group v-model="form.trigger_type" @change="onTriggerChange">
            <el-radio-button value="interval">{{ t('tasks.triggerInterval') }}</el-radio-button>
            <el-radio-button value="daily">{{ t('tasks.triggerDaily') }}</el-radio-button>
            <el-radio-button value="weekly">{{ t('tasks.triggerWeekly') }}</el-radio-button>
            <el-radio-button value="monthly">{{ t('tasks.triggerMonthly') }}</el-radio-button>
          </el-radio-group>
        </el-form-item>

        <template v-if="form.trigger_type === 'interval'">
          <el-form-item :label="t('tasks.intervalMinutes')" prop="interval_minutes">
            <el-input-number v-model="form.interval_minutes" :min="1" :max="525600" :step="1" />
          </el-form-item>
          <el-form-item :label="t('tasks.startAt')" prop="start_at">
            <el-date-picker
              v-model="form.start_at"
              type="datetime"
              format="YYYY-MM-DD HH:mm"
              value-format="YYYY-MM-DD HH:mm:ss"
              :placeholder="t('tasks.startAtPlaceholder')"
              clearable
              style="width: 100%"
            />
            <div class="field-hint">{{ t('tasks.startAtHint') }}</div>
          </el-form-item>
        </template>

        <el-form-item v-if="form.trigger_type !== 'interval'" :label="t('tasks.timeOfDay')" prop="time_of_day">
          <el-time-picker
            v-model="form.time_of_day"
            format="HH:mm"
            value-format="HH:mm"
            :clearable="false"
            style="width: 180px"
          />
        </el-form-item>

        <el-form-item v-if="form.trigger_type === 'weekly'" :label="t('tasks.weekdays')" prop="weekdays">
          <el-checkbox-group v-model="form.weekdays" class="weekday-group">
            <el-checkbox-button v-for="day in 7" :key="day" :value="day">
              {{ t(`tasks.weekday${day}`) }}
            </el-checkbox-button>
          </el-checkbox-group>
        </el-form-item>

        <el-form-item v-if="form.trigger_type === 'monthly'" :label="t('tasks.monthDays')" prop="month_days">
          <el-checkbox-group v-model="form.month_days" class="month-day-group">
            <el-checkbox-button v-for="day in 31" :key="day" :value="day">
              {{ day }}
            </el-checkbox-button>
          </el-checkbox-group>
          <div class="field-hint">{{ t('tasks.monthDaysHint') }}</div>
        </el-form-item>
      </template>

      <template v-else-if="step === 2">
        <el-form-item :label="t('tasks.stages')">
          <div class="stages-editor">
            <div v-for="(stage, idx) in form.stages" :key="idx" class="stage-row">
              <div class="stage-header">
                <strong>{{ t('tasks.stageIndex', { index: idx + 1 }) }}</strong>
                <el-tag v-if="idx === 0" size="small" type="info" effect="plain">
                  {{ t('tasks.stageFirstBadge') }}
                </el-tag>
                <el-button v-if="idx > 0" link type="danger" @click="removeStage(idx)">
                  {{ t('tasks.removeStage') }}
                </el-button>
              </div>
              <div class="stage-fields">
                <div class="stage-field">
                  <span class="stage-label">{{ t('tasks.stageDuration') }}</span>
                  <el-input-number v-model="stage.duration_days" :min="1" :max="36500" />
                </div>
                <div class="stage-field">
                  <span class="stage-label">{{ t('tasks.stageInterval') }}</span>
                  <el-input-number v-if="idx > 0" v-model="stage.interval_days" :min="1" :max="36500" />
                  <span v-else class="stage-first-interval">{{ t('tasks.stageFirstInterval') }}</span>
                </div>
              </div>
            </div>
            <el-button size="small" @click="addStage">{{ t('tasks.addStage') }}</el-button>
            <div class="field-hint">{{ t('tasks.stagesHint') }}</div>
          </div>
        </el-form-item>
      </template>

      <template v-else>
        <el-descriptions :column="1" border class="confirm-descriptions">
          <el-descriptions-item :label="t('tasks.name')">{{ form.name || '—' }}</el-descriptions-item>
          <el-descriptions-item :label="t('tasks.description')">
            {{ form.description || t('tasks.noDescription') }}
          </el-descriptions-item>
          <el-descriptions-item :label="t('tasks.enabled')">
            {{ form.enabled ? t('tasks.statusEnabled') : t('tasks.statusDisabled') }}
          </el-descriptions-item>
          <el-descriptions-item :label="t('tasks.archives')">
            {{ selectedArchiveNames || t('tasks.noArchives') }}
          </el-descriptions-item>
          <el-descriptions-item :label="t('tasks.triggerType')">
            {{ confirmTriggerSummary }}
          </el-descriptions-item>
          <el-descriptions-item :label="t('tasks.stages')">
            <div v-for="(stage, index) in form.stages" :key="index">
              {{ stageSummaryFor(stage, index) }}
            </div>
          </el-descriptions-item>
        </el-descriptions>
        <p class="field-hint confirm-hint">{{ t('tasks.confirmHint') }}</p>
      </template>
    </el-form>

    <template #footer>
      <div class="dialog-footer">
        <el-button @click="emit('update:modelValue', false)">{{ t('common.cancel') }}</el-button>
        <div class="dialog-footer-right">
          <el-button v-if="step > 0" @click="prevStep">{{ t('tasks.prev') }}</el-button>
          <el-button v-if="step < 3" type="primary" @click="nextStep">{{ t('tasks.next') }}</el-button>
          <el-button v-else type="primary" :loading="submitting" @click="submit">
            {{ task ? t('common.save') : t('tasks.confirmSubmit') }}
          </el-button>
        </div>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { backupTaskApi } from '@/api'
import { errorMessage } from '@/api/client'
import type { Archive, BackupTask, BackupTaskTriggerType } from '@/types'

interface StageForm {
  duration_days: number
  interval_days: number
}

interface TaskForm {
  name: string
  description: string
  enabled: boolean
  trigger_type: BackupTaskTriggerType
  interval_minutes: number
  start_at: string
  time_of_day: string
  weekdays: number[]
  month_days: number[]
  archive_ids: number[]
  stages: StageForm[]
}

const props = defineProps<{
  modelValue: boolean
  task: BackupTask | null
  archives: Archive[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'saved'): void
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

const step = ref(0)
const formRef = ref<FormInstance>()
const submitting = ref(false)

const form = reactive<TaskForm>({
  name: '',
  description: '',
  enabled: true,
  trigger_type: 'interval',
  interval_minutes: 60,
  start_at: '',
  time_of_day: '02:00',
  weekdays: [1],
  month_days: [1],
  archive_ids: [],
  stages: [{ duration_days: 30, interval_days: 0 }],
})

function pad2(value: number): string {
  return String(value).padStart(2, '0')
}

function formatLocalDateTime(date: Date): string {
  return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())} ${pad2(date.getHours())}:${pad2(date.getMinutes())}:${pad2(date.getSeconds())}`
}

function toLocalInput(iso: string): string {
  const date = new Date(iso)
  return Number.isNaN(date.getTime()) ? '' : formatLocalDateTime(date)
}

function parseLocalDateTime(value: string): Date | null {
  const match = /^(\d{4})-(\d{2})-(\d{2}) (\d{2}):(\d{2}):(\d{2})$/.exec(value.trim())
  if (!match) {
    return null
  }
  const date = new Date(
    Number(match[1]),
    Number(match[2]) - 1,
    Number(match[3]),
    Number(match[4]),
    Number(match[5]),
    Number(match[6]),
  )
  return Number.isNaN(date.getTime()) ? null : date
}

const rules = computed<FormRules>(() => ({
  name: [
    { required: true, message: t('tasks.nameRequired'), trigger: 'blur' },
    { max: 64, message: t('tasks.nameTooLong'), trigger: 'blur' },
  ],
  archive_ids: [
    {
      validator: (_rule, value: number[], callback) => {
        if (!value || value.length === 0) {
          callback(new Error(t('tasks.archiveRequired')))
          return
        }
        callback()
      },
      trigger: 'change',
    },
  ],
  interval_minutes: [
    {
      validator: (_rule, value: number, callback) => {
        if (form.trigger_type === 'interval' && (!value || value < 1)) {
          callback(new Error(t('tasks.intervalRequired')))
          return
        }
        callback()
      },
      trigger: 'change',
    },
  ],
  time_of_day: [
    {
      validator: (_rule, value: string, callback) => {
        if (form.trigger_type !== 'interval' && !value) {
          callback(new Error(t('tasks.timeRequired')))
          return
        }
        callback()
      },
      trigger: 'change',
    },
  ],
  weekdays: [
    {
      validator: (_rule, value: number[], callback) => {
        if (form.trigger_type === 'weekly' && (!value || value.length === 0)) {
          callback(new Error(t('tasks.weekdaysRequired')))
          return
        }
        callback()
      },
      trigger: 'change',
    },
  ],
  month_days: [
    {
      validator: (_rule, value: number[], callback) => {
        if (form.trigger_type === 'monthly' && (!value || value.length === 0)) {
          callback(new Error(t('tasks.monthDaysRequired')))
          return
        }
        callback()
      },
      trigger: 'change',
    },
  ],
}))

function initForm() {
  const task = props.task
  if (task) {
    form.name = task.name
    form.description = task.description
    form.enabled = task.enabled
    form.trigger_type = task.trigger_type
    form.interval_minutes = task.interval_minutes || 60
    form.start_at = task.start_at ? toLocalInput(task.start_at) : ''
    form.time_of_day = task.time_of_day || '02:00'
    form.weekdays = task.weekdays?.length ? [...task.weekdays] : [1]
    form.month_days = task.month_days?.length ? [...task.month_days] : [1]
    form.archive_ids = task.archives.map((archive) => archive.id)
    form.stages = task.stages.length
      ? task.stages.map((stage) => ({
          duration_days: stage.duration_days,
          interval_days: stage.interval_days,
        }))
      : [{ duration_days: 30, interval_days: 0 }]
  } else {
    form.name = ''
    form.description = ''
    form.enabled = true
    form.trigger_type = 'interval'
    form.interval_minutes = 60
    form.start_at = formatLocalDateTime(new Date())
    form.time_of_day = '02:00'
    form.weekdays = [1]
    form.month_days = [1]
    form.archive_ids = []
    form.stages = [{ duration_days: 30, interval_days: 0 }]
  }
  step.value = 0
  nextTick(() => formRef.value?.clearValidate())
}

watch(
  () => props.modelValue,
  (visible) => {
    if (visible) {
      initForm()
    }
  },
)

function onTriggerChange() {
  nextTick(() => formRef.value?.clearValidate())
}

function addStage() {
  form.stages.push({ duration_days: 30, interval_days: 7 })
}

function removeStage(index: number) {
  if (index <= 0) {
    return
  }
  form.stages.splice(index, 1)
}

function validateStages(): boolean {
  for (let i = 0; i < form.stages.length; i += 1) {
    const stage = form.stages[i]
    if (!stage.duration_days || stage.duration_days < 1) {
      ElMessage.error(t('tasks.stageDurationRequired'))
      return false
    }
    if (i > 0 && (!stage.interval_days || stage.interval_days < 1)) {
      ElMessage.error(t('tasks.stageIntervalRequired'))
      return false
    }
  }
  return true
}

async function validateStep(): Promise<boolean> {
  if (!formRef.value) {
    return false
  }
  if (step.value === 0) {
    return formRef.value
      .validateField(['name', 'archive_ids'])
      .then(() => true)
      .catch(() => false)
  }
  if (step.value === 1) {
    const fields: string[] = []
    if (form.trigger_type === 'interval') {
      fields.push('interval_minutes')
    } else {
      fields.push('time_of_day')
    }
    if (form.trigger_type === 'weekly') {
      fields.push('weekdays')
    }
    if (form.trigger_type === 'monthly') {
      fields.push('month_days')
    }
    return formRef.value
      .validateField(fields)
      .then(() => true)
      .catch(() => false)
  }
  if (step.value === 2) {
    return validateStages()
  }
  return true
}

async function nextStep() {
  if (await validateStep()) {
    step.value += 1
  }
}

function prevStep() {
  if (step.value > 0) {
    step.value -= 1
  }
}

function validateAll(): boolean {
  const name = form.name.trim()
  if (!name) {
    ElMessage.error(t('tasks.nameRequired'))
    return false
  }
  if (name.length > 64) {
    ElMessage.error(t('tasks.nameTooLong'))
    return false
  }
  if (!form.archive_ids.length) {
    ElMessage.error(t('tasks.archiveRequired'))
    return false
  }
  if (form.trigger_type === 'interval' && (!form.interval_minutes || form.interval_minutes < 1)) {
    ElMessage.error(t('tasks.intervalRequired'))
    return false
  }
  if (form.trigger_type !== 'interval' && !form.time_of_day) {
    ElMessage.error(t('tasks.timeRequired'))
    return false
  }
  if (form.trigger_type === 'weekly' && !form.weekdays.length) {
    ElMessage.error(t('tasks.weekdaysRequired'))
    return false
  }
  if (form.trigger_type === 'monthly' && !form.month_days.length) {
    ElMessage.error(t('tasks.monthDaysRequired'))
    return false
  }
  return validateStages()
}

function buildPayload() {
  const isInterval = form.trigger_type === 'interval'
  let startAt: string | null = null
  if (isInterval) {
    const date = form.start_at ? parseLocalDateTime(form.start_at) : null
    startAt = date ? date.toISOString() : null
  }
  return {
    name: form.name.trim(),
    description: form.description.trim(),
    enabled: form.enabled,
    trigger_type: form.trigger_type,
    interval_minutes: isInterval ? form.interval_minutes : 0,
    start_at: startAt,
    time_of_day: isInterval ? '' : form.time_of_day,
    weekdays: form.trigger_type === 'weekly' ? [...form.weekdays].sort((a, b) => a - b) : [],
    month_days: form.trigger_type === 'monthly' ? [...form.month_days].sort((a, b) => a - b) : [],
    archive_ids: [...form.archive_ids],
    stages: form.stages.map((stage, index) => ({
      duration_days: stage.duration_days,
      interval_days: index === 0 ? 0 : stage.interval_days,
    })),
  }
}

async function submit() {
  if (!validateAll()) {
    return
  }
  submitting.value = true
  try {
    const payload = buildPayload()
    if (props.task) {
      await backupTaskApi.updateTask(props.task.id, payload)
      ElMessage.success(t('tasks.saved'))
    } else {
      await backupTaskApi.createTask(payload)
      ElMessage.success(t('tasks.created'))
    }
    emit('saved')
    emit('update:modelValue', false)
  } catch (err) {
    ElMessage.error(errorMessage(err))
  } finally {
    submitting.value = false
  }
}

const selectedArchiveNames = computed(() =>
  form.archive_ids
    .map((id) => props.archives.find((archive) => archive.id === id)?.name || `#${id}`)
    .join('、'),
)

const confirmTriggerSummary = computed(() => {
  switch (form.trigger_type) {
    case 'interval':
      return t('tasks.triggerSummaryInterval', { minutes: form.interval_minutes })
    case 'daily':
      return t('tasks.triggerSummaryDaily', { time: form.time_of_day })
    case 'weekly': {
      const days = [...form.weekdays]
        .sort((a, b) => a - b)
        .map((day) => t(`tasks.weekday${day}`))
        .join('、')
      return t('tasks.triggerSummaryWeekly', { days, time: form.time_of_day })
    }
    case 'monthly': {
      const days = [...form.month_days]
        .sort((a, b) => a - b)
        .join('、')
      return t('tasks.triggerSummaryMonthly', { days, time: form.time_of_day })
    }
    default:
      return form.trigger_type
  }
})

function stageSummaryFor(stage: StageForm, index: number): string {
  if (index === 0 || stage.interval_days <= 0) {
    return t('tasks.stageSummary', { duration: stage.duration_days })
  }
  return t('tasks.stageSummaryInterval', {
    duration: stage.duration_days,
    interval: stage.interval_days,
  })
}
</script>

<style scoped>
.task-steps {
  margin-bottom: 22px;
}

.task-form {
  min-height: 300px;
}

.field-hint {
  width: 100%;
  margin-top: 6px;
  color: var(--archive-muted);
  font-size: 12px;
  line-height: 1.6;
}

.weekday-group,
.month-day-group {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.month-day-group :deep(.el-checkbox-button__inner) {
  min-width: 38px;
  padding: 8px 6px;
}

.stages-editor {
  width: 100%;
}

.stage-row {
  padding: 12px;
  margin-bottom: 10px;
  border: 1px solid var(--archive-border);
  border-radius: 10px;
  background: var(--archive-bg);
}

.stage-header {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

.stage-header .el-button {
  margin-left: auto;
}

.stage-fields {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
}

.stage-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.stage-label {
  color: var(--archive-muted);
  font-size: 12px;
}

.stage-first-interval {
  display: inline-flex;
  min-height: 32px;
  align-items: center;
  color: var(--archive-muted);
  font-size: 13px;
}

.confirm-hint {
  margin-top: 14px;
}

.dialog-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.dialog-footer-right {
  display: flex;
  align-items: center;
  gap: 8px;
}

@media (max-width: 900px) {
  .task-steps {
    margin-bottom: 16px;
  }

  .task-steps :deep(.el-step__title) {
    font-size: 12px;
  }

  .task-form {
    min-height: 260px;
  }

  .stage-field {
    width: 100%;
  }

  .month-day-group :deep(.el-checkbox-button__inner) {
    min-width: 34px;
    padding: 7px 4px;
  }
}
</style>
