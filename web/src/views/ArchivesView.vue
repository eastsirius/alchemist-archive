<template>
  <PlaceholderPage
    :title="t('nav.archives')"
    :subtitle="t('placeholder.archivesSubtitle')"
    :empty-text="t('placeholder.archivesEmpty')"
    :action-label="t('placeholder.createArchive')"
  />
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import PlaceholderPage from '@/components/PlaceholderPage.vue'

const { t } = useI18n()
</script>
