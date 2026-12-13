<template>
  <PlaceholderPage
    :title="t('nav.runs')"
    :subtitle="t('placeholder.runsSubtitle')"
    :empty-text="t('placeholder.runsEmpty')"
  />
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import PlaceholderPage from '@/components/PlaceholderPage.vue'

const { t } = useI18n()
</script>
