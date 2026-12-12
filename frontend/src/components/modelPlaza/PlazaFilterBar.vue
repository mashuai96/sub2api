<template>
  <div class="plaza-filters space-y-2.5 border-b border-gray-200 pb-4 dark:border-dark-700">
    <div class="filter-row" role="group" :aria-label="t('modelPlaza.filters.platformLabel')" data-filter="platform">
      <span class="filter-label whitespace-nowrap">{{ t('modelPlaza.filters.platformLabel') }}</span>
      <div class="filter-options">
        <button v-for="p in ['all', ...platforms]" :key="p" type="button" class="filter-option"
          :aria-pressed="platform === p" :disabled="p !== 'all' && !platformEnabled(p)" @click="$emit('update:platform', p)">
          <PlatformIcon v-if="p !== 'all'" :platform="p as GroupPlatform" size="xs" class="shrink-0"
            :style="platform === p ? undefined : { color: platformAccentColor(p) }" />
          <span>{{ p === 'all' ? t('modelPlaza.filters.all') : p }}</span>
        </button>
      </div>
    </div>
    <div class="filter-row" role="group" :aria-label="t('modelPlaza.filters.groupLabel')" data-filter="group">
      <span class="filter-label whitespace-nowrap">{{ t('modelPlaza.filters.groupLabel') }}</span>
      <div class="filter-options">
        <button type="button" class="filter-option" :aria-pressed="groupId === 'all'" @click="$emit('update:groupId', 'all')">{{ t('modelPlaza.filters.all') }}</button>
        <button v-for="g in groups" :key="g.id" type="button" class="filter-option" :aria-pressed="groupId === g.id"
          :disabled="!groupEnabled(g)" @click="$emit('update:groupId', g.id)">{{ g.name }}</button>
      </div>
    </div>
    <div class="filter-row" role="group" :aria-label="t('modelPlaza.filters.rateLabel')" data-filter="rate">
      <span class="filter-label whitespace-nowrap">{{ t('modelPlaza.filters.rateLabel') }}</span>
      <div class="filter-options">
        <button type="button" class="filter-option" :aria-pressed="rate === 'all'" @click="$emit('update:rate', 'all')">{{ t('modelPlaza.filters.all') }}</button>
        <button v-for="r in rates" :key="r" type="button" class="filter-option font-mono tabular-nums" :aria-pressed="rate === r"
          :disabled="!rateEnabled(r)" @click="$emit('update:rate', r)">{{ r }}x</button>
      </div>
    </div>
    <div class="filter-row" data-filter="search">
      <span class="filter-label whitespace-nowrap" aria-hidden="true">{{ t('modelPlaza.filters.modelLabel') }}</span>
      <label class="relative w-full min-w-0 max-w-80">
      <span class="sr-only">{{ t('modelPlaza.filters.modelLabel') }}</span>
      <Icon name="search" size="sm" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
      <input :value="search" type="search" :placeholder="t('modelPlaza.filters.searchPlaceholder')"
        class="input h-9 rounded-md py-1.5 pl-9 pr-9"
        @input="$emit('update:search', ($event.target as HTMLInputElement).value)" />
      <button v-if="search" type="button" class="absolute right-0.5 top-0.5 flex h-8 w-8 items-center justify-center rounded text-gray-500 hover:bg-gray-100 dark:hover:bg-dark-700"
        :aria-label="t('common.clear')" :title="t('common.clear')" @click="$emit('update:search', '')">
        <Icon name="x" size="sm" />
      </button>
      </label>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import { platformAccentColor } from '@/utils/platformColors'
import type { GroupPlatform } from '@/types'

const props = defineProps<{
  platforms: string[]
  groups: Array<{ id: number; name: string; platform: string; rate: number }>
  rates: number[]
  platform: string
  groupId: number | 'all'
  rate: number | 'all'
  search: string
}>()
defineEmits<{
  'update:platform': [value: string]
  'update:groupId': [value: number | 'all']
  'update:rate': [value: number | 'all']
  'update:search': [value: string]
}>()
const { t } = useI18n()
function platformEnabled(p: string): boolean {
  return props.groups.some(g => g.platform === p
    && (props.groupId === 'all' || g.id === props.groupId)
    && (props.rate === 'all' || g.rate === props.rate))
}
function groupEnabled(g: { platform: string; rate: number }): boolean {
  return (props.platform === 'all' || g.platform === props.platform)
    && (props.rate === 'all' || g.rate === props.rate)
}
function rateEnabled(r: number): boolean {
  return props.groups.some(g => g.rate === r
    && (props.platform === 'all' || g.platform === props.platform)
    && (props.groupId === 'all' || g.id === props.groupId))
}
</script>

<style scoped>
.filter-row { display: grid; grid-template-columns: 2rem minmax(0, 1fr); gap: 12px; }
.filter-label { @apply pt-2 text-xs font-medium leading-4 text-gray-500 dark:text-dark-400; }
.filter-options { @apply flex min-w-0 flex-wrap items-start gap-2; }
.filter-option {
  @apply inline-flex min-h-8 max-w-full items-center gap-1.5 rounded-md border border-gray-200 bg-white px-2.5 py-1 text-left text-sm font-medium leading-5 text-gray-600 transition-colors;
  @apply enabled:hover:border-primary-300 enabled:hover:bg-primary-50 enabled:hover:text-primary-700 disabled:cursor-not-allowed disabled:opacity-40;
  @apply dark:border-dark-700 dark:bg-dark-900 dark:text-dark-200 dark:enabled:hover:border-primary-600 dark:enabled:hover:bg-dark-800 dark:enabled:hover:text-primary-300;
  overflow-wrap: anywhere;
}
.filter-option[aria-pressed='true'] {
  @apply border-primary-600 bg-primary-600 text-white enabled:hover:border-primary-700 enabled:hover:bg-primary-700 enabled:hover:text-white;
  @apply dark:border-primary-500 dark:bg-primary-600 dark:text-white;
}
input[type='search']::-webkit-search-cancel-button { -webkit-appearance: none; }
</style>
