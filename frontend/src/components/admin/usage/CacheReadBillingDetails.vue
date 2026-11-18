<template>
  <div class="space-y-2 border-t border-white/20 pt-3" data-testid="cache-read-billing-audit">
    <h4 class="font-medium text-white">{{ t('cacheBilling.auditTitle') }}</h4>
    <div class="grid grid-cols-3 gap-x-3 gap-y-1 text-xs tabular-nums">
      <span></span><span class="text-right text-gray-300">{{ t('cacheBilling.original') }}</span><span class="text-right text-sky-300">{{ t('cacheBilling.billed') }}</span>
      <span class="text-gray-300">{{ t('cacheBilling.normalInput') }}</span><span class="text-right text-white">{{ audit.original.input_tokens.toLocaleString() }}</span><span class="text-right text-white">{{ audit.billed.input_tokens.toLocaleString() }}</span>
      <span class="text-gray-300">{{ t('cacheBilling.cacheRead') }}</span><span class="text-right text-white">{{ audit.original.cache_read_tokens.toLocaleString() }}</span><span class="text-right text-white">{{ audit.billed.cache_read_tokens.toLocaleString() }}</span>
    </div>
    <p class="text-xs text-gray-300">{{ t(`cacheBilling.${audit.policy.mode}`) }} · {{ t('cacheBilling.applied') }} {{ Number(audit.selected_value.toFixed(6)) }}{{ audit.policy.mode === 'multiplier' ? 'x' : audit.policy.mode === 'subtract' ? t('cacheBilling.percentagePoints') : '%' }}</p>
    <p class="text-xs text-amber-200">{{ t('cacheBilling.auditNote') }}</p>
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { CacheReadBillingAudit } from '@/utils/cacheReadSettings'
defineProps<{ audit: CacheReadBillingAudit }>()
const { t } = useI18n()
</script>
