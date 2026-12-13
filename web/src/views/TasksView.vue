<template>
  <PlaceholderPage
    :title="t('nav.tasks')"
    :subtitle="t('placeholder.tasksSubtitle')"
    :empty-text="t('placeholder.tasksEmpty')"
    :action-label="t('placeholder.createTask')"
  />
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import PlaceholderPage from '@/components/PlaceholderPage.vue'

const { t } = useI18n()
</script>
