<template>
  <section class="space-y-3 border-t border-gray-200 pt-4 dark:border-gray-700" data-testid="async-video-group">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="text-sm font-semibold">{{ t('video.groupSettings') }}</h3>
      <a href="/admin/channels/pricing" target="_blank" rel="noopener noreferrer"
        class="inline-flex items-center gap-1 text-sm text-primary-600 hover:underline dark:text-primary-400"
        data-testid="video-channel-pricing-link">
        {{ t('video.channelPricing') }}
        <Icon name="externalLink" size="sm" aria-hidden="true" />
      </a>
    </div>
    <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
      <label class="input-label">{{ t('video.userInflight') }}
        <input type="number" min="0" step="1" required class="input w-full" :value="model.video_max_inflight_per_user"
          @input="numberInput('video_max_inflight_per_user', $event)" />
      </label>
    </div>
    <template v-if="showMultiplier">
      <label class="flex items-center gap-2 text-sm">
        <input type="checkbox" :checked="model.video_rate_independent"
          @change="update('video_rate_independent', ($event.target as HTMLInputElement).checked)" />
        {{ t('video.independentMultiplier') }}
      </label>
      <input v-if="model.video_rate_independent" type="number" min="0" step="any" class="input w-full"
        :aria-label="t('video.multiplier')" :value="model.video_rate_multiplier"
        @input="numberInput('video_rate_multiplier', $event)" />
    </template>
  </section>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

interface VideoGroupConfig {
  video_max_inflight_per_user: number
  video_rate_independent: boolean
  video_rate_multiplier: number
}
defineProps<{ showMultiplier: boolean }>()
const model = defineModel<VideoGroupConfig>({ required: true })
const { t } = useI18n()
function update(key: keyof VideoGroupConfig, value: unknown) {
  model.value = { ...model.value, [key]: value }
}
function numberInput(key: keyof VideoGroupConfig, event: Event) {
  const value = (event.target as HTMLInputElement).value
  update(key, value === '' ? null : Number(value))
}
</script>
