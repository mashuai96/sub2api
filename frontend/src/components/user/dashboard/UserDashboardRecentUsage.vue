<template>
  <div class="dashboard-panel p-0 sm:p-0">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-100 px-4 py-4 dark:border-dark-700">
      <h2 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('dashboard.recentUsage') }}</h2>
      <span v-if="startDate && endDate" class="badge badge-gray">{{ startDate }} – {{ endDate }}</span>
    </div>
    <div class="p-4">
      <div v-if="loading" class="flex items-center justify-center py-12">
        <LoadingSpinner size="lg" />
      </div>
      <div v-else-if="data.length === 0" class="signal-recent-empty py-8">
        <EmptyState :title="t('dashboard.noUsageRecords')" :description="t('dashboard.startUsingApi')" />
        <RouterLink to="/keys" class="btn btn-primary mt-3">{{ t('nav.apiKeys') }}</RouterLink>
      </div>
      <div v-else class="space-y-3">
        <div v-for="log in data" :key="log.id" class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 py-3 last:border-0 dark:border-dark-700">
          <div class="flex min-w-0 items-center gap-3">
            <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-primary-100 dark:bg-primary-900/30">
              <Icon name="beaker" size="md" class="text-primary-600 dark:text-primary-400" />
            </div>
            <div class="min-w-0 break-words">
              <p class="text-sm font-medium text-gray-900 [overflow-wrap:anywhere] dark:text-white">{{ log.model }}</p>
              <p v-if="visibleResponseModel(log)" class="text-xs text-gray-500 dark:text-dark-400">
                {{ t('usage.upstreamResponseModel') }}: {{ visibleResponseModel(log) }}
              </p>
              <time :datetime="log.created_at" class="text-xs text-gray-500 dark:text-dark-400">{{ formatDateTime(log.created_at) }}</time>
            </div>
          </div>
          <div class="text-right">
            <p class="text-sm font-semibold">
              <span class="text-green-600 dark:text-green-400" :title="t('dashboard.actual')">${{ formatCost(log.actual_cost) }}</span>
              <span class="font-normal text-gray-400 dark:text-gray-500" :title="t('dashboard.standard')"> / ${{ formatCost(log.total_cost) }}</span>
            </p>
            <p class="text-xs text-gray-500 dark:text-dark-400">{{ (log.input_tokens + log.output_tokens).toLocaleString() }} tokens</p>
          </div>
        </div>

        <router-link to="/usage" class="flex items-center justify-center gap-2 py-3 text-sm font-medium text-primary-600 transition-colors hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300">
          {{ t('dashboard.viewAllUsage') }}
          <Icon name="arrowRight" size="sm" />
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { formatDateTime } from '@/utils/format'
import { userVisibleUpstreamResponseModel } from '@/utils/upstreamResponseModel'
import type { UsageLog } from '@/types'

defineProps<{
  data: UsageLog[]
  loading: boolean
  startDate?: string
  endDate?: string
}>()
const { t } = useI18n()
const appStore = useAppStore()
const visibleResponseModel = (log: UsageLog) => userVisibleUpstreamResponseModel(appStore.cachedPublicSettings, log)
const formatCost = (c: number) => c.toFixed(4)
</script>
