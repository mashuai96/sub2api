<template>
  <details class="verification mt-1.5 text-xs font-normal" :data-status="verification.status" data-testid="video-verification">
    <summary class="inline-flex max-w-full cursor-pointer items-center gap-1.5 rounded px-1.5 py-0.5 leading-5" :class="colors[verification.status]" :title="t('video.verification.details')">
      <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-current" aria-hidden="true"></span>
      <span>{{ t(`video.verification.states.${verification.status}`) }}</span>
      <Icon name="chevronDown" size="xs" class="shrink-0" />
    </summary>
    <div class="mt-1.5 space-y-1 break-words text-xs leading-5 text-gray-500 dark:text-dark-300">
      <p>{{ t(verification.tested_at ? 'video.verification.testedAt' : 'video.verification.recordedAt') }} <time>{{ date(verification.tested_at || verification.recorded_at) }}</time></p>
      <p>{{ verification.note }}</p>
      <a v-if="verification.task_id" :href="`/admin/video-tasks?task=${encodeURIComponent(verification.task_id)}`" class="text-primary-600 underline underline-offset-2 dark:text-primary-400">{{ t('video.verification.task') }}</a>
    </div>
  </details>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { PlazaVideoVerification } from '@/api/modelPlaza'

defineProps<{ verification: PlazaVideoVerification }>()
const { t } = useI18n()
const date = (value: string) => new Date(value).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai', hour12: false })
const colors = {
  passed: 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300',
  caveat: 'bg-amber-50 text-amber-800 dark:bg-amber-950 dark:text-amber-300',
  failed: 'bg-red-50 text-red-700 dark:bg-red-950 dark:text-red-300',
  untested: 'bg-gray-100 text-gray-600 dark:bg-dark-800 dark:text-dark-300'
}
</script>

<style scoped>
summary { list-style: none; }
summary::-webkit-details-marker { display: none; }
.verification[open] summary svg { transform: rotate(180deg); }
</style>
