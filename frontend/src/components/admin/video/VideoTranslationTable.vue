<template>
  <section class="min-w-0 space-y-3" data-testid="video-translation">
    <div class="flex flex-wrap items-center gap-3 text-sm"><h3 class="font-semibold">{{ t('videoGateway.trace') }}</h3><span v-if="trace?.version" class="text-gray-500">v{{ trace.version }}</span><span v-if="trace?.source_id" class="text-gray-500">{{ trace.source_id }}</span></div>
    <p v-if="!trace?.steps?.length" class="text-sm text-gray-500">{{ t('videoGateway.noTrace') }}</p>
    <div v-else class="overflow-x-auto"><table class="w-full min-w-[600px] text-left text-xs"><thead><tr class="border-b text-gray-500"><th>{{ t('videoGateway.stage') }}</th><th>{{ t('videoGateway.from') }}</th><th>{{ t('videoGateway.to') }}</th><th>{{ t('videoGateway.before') }}</th><th>{{ t('videoGateway.after') }}</th><th>{{ t('videoGateway.reason') }}</th></tr></thead><tbody><tr v-for="(step,index) in trace.steps" :key="index" class="border-b border-gray-100 align-top dark:border-dark-700"><td>{{ stage(step.stage) }}</td><td class="font-mono">{{ step.from || '-' }}</td><td class="font-mono">{{ step.action === 'omit' ? t('videoGateway.omit') : step.to }}</td><td class="max-w-48 break-all">{{ value(step.before) }}</td><td class="max-w-48 break-all">{{ value(step.after) }}</td><td class="max-w-64 break-words">{{ step.reason || step.action }}</td></tr></tbody></table></div>
  </section>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { VideoTranslationTrace } from '@/api/admin/videoAdaptations'
defineProps<{trace: VideoTranslationTrace | null}>()
const { t } = useI18n()
const value = (v: unknown) => v == null ? '-' : typeof v === 'string' ? v : JSON.stringify(v)
const stage = (v: string) => t(`videoGateway.stages.${v}`)
</script>
<style scoped>th,td { padding: 9px 8px; } th { font-weight: 500; }</style>
