<template>
  <nav class="flex shrink-0 items-center gap-0.5" :aria-label="t('channelHelp.navigation')">
    <RouterLink v-if="!embedded" to="/model-plaza" class="help-link" active-class="help-link-active"><Icon name="grid" size="sm" /><span class="hidden xl:inline">{{ t('nav.modelPlaza') }}</span></RouterLink>
    <a href="/docs/" target="_blank" rel="noopener noreferrer" class="help-link"><Icon name="book" size="sm" /><span class="hidden xl:inline">{{ t('channelHelp.docs') }}</span></a>
  </nav>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
defineProps<{ embedded?: boolean }>()
const { t } = useI18n()
</script>
<style scoped>
.help-link { @apply inline-flex min-h-9 items-center gap-1.5 rounded-md px-2 py-1.5 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-100 dark:text-dark-300 dark:hover:bg-dark-800; }
.help-link-active { @apply bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300; }
</style>
