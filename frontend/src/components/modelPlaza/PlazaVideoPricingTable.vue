<template>
  <div data-testid="plaza-video-pricing">
    <p v-if="showAdminVerification && models.some(model => model.admin_video_verification)" class="flex items-center gap-1.5 border-t border-gray-200 px-3 py-2 text-xs text-gray-500 dark:border-dark-700 sm:px-4" data-testid="video-verification-legend"><Icon name="shield" size="xs" />{{ t('video.verification.adminOnly') }}</p>
    <table class="video-price-list w-full table-fixed border-collapse text-left text-sm tabular-nums" :aria-label="t('video.specificationPrices')">
      <colgroup><col class="w-[28%]" /><col class="w-[72%]" /></colgroup>
      <thead class="border-y border-gray-200 bg-gray-50 text-xs text-gray-500 dark:border-dark-700 dark:bg-dark-900">
        <tr class="video-model-row"><th scope="col" class="px-3 py-2 font-medium sm:px-4">{{ t('video.ruleModel') }}</th><th scope="col" class="px-3 py-2 font-medium sm:px-4">{{ t('video.specificationPrices') }}</th></tr>
      </thead>
      <tbody>
        <tr v-for="model in displayModels" :key="model.platform + model.name" class="video-model-row border-b border-gray-100 transition-colors last:border-0 hover:bg-gray-50/70 dark:border-dark-800 dark:hover:bg-dark-800/40" data-testid="video-model-row">
          <th scope="row" class="min-w-0 break-words px-3 py-3 font-medium leading-5 text-gray-900 [overflow-wrap:anywhere] dark:text-gray-100 sm:px-4">
            {{ model.name }}
            <p v-if="model.description" class="mt-1.5 break-words text-xs font-normal leading-5 text-gray-500 dark:text-dark-300" data-testid="video-dynamic-description">{{ model.description }}</p>
            <p v-if="model.remarks.length" class="mt-1.5 break-words text-xs font-normal leading-5 text-gray-500 dark:text-dark-300" :title="t('video.modelRemarks.scope')" data-testid="video-model-remarks">{{ model.remarks.map(remark => t('video.modelRemarks.' + remark.key, remark.values ?? {})).join(' · ') }}</p>
            <VideoVerificationBadge v-if="showAdminVerification && model.verification" :verification="model.verification" />
          </th>
          <td class="min-w-0 px-3 py-3 sm:px-4">
            <p v-if="!model.entries.length" class="text-sm text-gray-500">{{ t('videoGateway.pricePending') }}</p>
            <ul class="video-specs">
              <li v-for="(entry, i) in model.entries" :key="i" class="min-w-0" data-testid="video-price-spec">
                <div class="text-xs leading-5 text-gray-500 dark:text-dark-300">{{ entry.rule.resolution?.toUpperCase() || t('video.standardPrice') }}</div>
                <div class="flex flex-wrap items-baseline gap-x-1 leading-6 text-gray-900 dark:text-gray-100" data-testid="video-unit-price">
                  <span class="break-all font-semibold">{{ price(entry.rule) }}</span><span class="text-xs text-gray-500">{{ t(entry.rule.mode === 'per_second' ? 'video.perSecondSuffix' : 'video.perRequestSuffix') }}</span>
                </div>
                <div v-if="conditions(entry.rule).length" class="break-words text-xs leading-5 text-gray-500 dark:text-dark-300">{{ conditions(entry.rule).join(' · ') }}</div>
                <span v-if="entry.referenceMultiplier" class="reference-price-note" :title="t('video.referenceSurchargeHint', { value: entry.referenceMultiplier })" data-testid="video-reference-surcharge">{{ t('video.referenceSurchargeBadge', { value: entry.referenceMultiplier }) }}</span>
                <span v-else-if="entry.advanced && entry.rule.price_multiplier != null && entry.rule.price_multiplier !== 1" class="text-xs leading-5 text-gray-500">{{ t('video.priceIncludesMultiplier', { value: entry.rule.price_multiplier }) }}</span>
              </li>
            </ul>
          </td>
        </tr>
      </tbody>
    </table>
    <p class="border-t border-gray-200 px-3 py-2 text-xs leading-5 text-gray-500 dark:border-dark-700 sm:px-4">{{ t('video.catalogPriceNote') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PlazaModel } from '@/api/modelPlaza'
import type { VideoPriceRule } from '@/types'
import { formatScaled } from '@/utils/pricing'
import { channelVideoSpecs } from '@/utils/channelVideoPricing'
import Icon from '@/components/icons/Icon.vue'
import VideoVerificationBadge from './VideoVerificationBadge.vue'
import { videoModelRemarks, videoCapabilityRemarks } from './videoModelRemarks'

const props = defineProps<{ models: PlazaModel[]; rate: number; showAdminVerification?: boolean }>()
const { t } = useI18n()
interface PriceEntry { rule: VideoPriceRule; referenceMultiplier?: number; advanced?: boolean }
const displayModels = computed(() => props.models.map(model => {
  const rules = model.pricing?.video_price_rules ?? []
  const specs = channelVideoSpecs(rules, [model.name])
  // Reuse the editor's conservative pairing. Reference-only/advanced rules
  // retain their conditions and actual price; never invent an ordinary price.
  const entries: PriceEntry[] = specs ? specs.map(spec => ({
    rule: { mode: spec.mode, unit_price: spec.unit_price, resolution: spec.resolution,
      min_duration: spec.min_duration, max_duration: spec.max_duration },
    referenceMultiplier: spec.reference_surcharge ? spec.reference_multiplier : undefined
  })) : rules.map(rule => ({ rule, advanced: true }))
  const capability = model.video_capabilities?.[0]
  return { name: model.name, platform: model.platform, entries,
    description: capability?.description ?? '',
    remarks: capability ? videoCapabilityRemarks(capability) : videoModelRemarks(model.name),
    verification: model.admin_video_verification }
}))
function price(rule: VideoPriceRule) {
  return formatScaled(rule.unit_price * (rule.price_multiplier ?? 1) * props.rate, 1, 2)
}
function conditions(rule: VideoPriceRule): string[] {
  const parts: string[] = []
  if (rule.quality) parts.push(rule.quality)
  if (rule.input_mode) parts.push(t('video.inputModes.' + rule.input_mode))
  if (rule.min_duration || rule.max_duration) parts.push(t('video.durationRange', { min: rule.min_duration || 0, max: rule.max_duration || t('video.unlimited') }))
  if (rule.generate_audio != null) parts.push(t(rule.generate_audio ? 'video.withAudio' : 'video.withoutAudio'))
  if (rule.has_reference_video === false) parts.push(t('video.withoutReference'))
  if (rule.has_reference_video === true) parts.push(t('video.withReference'))
  return parts
}
</script>

<style scoped>
.video-model-row {
  vertical-align: top;
}
.video-specs {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px 20px;
}
.reference-price-note {
  @apply inline-block max-w-full break-words text-xs leading-5 text-amber-700 dark:text-amber-300;
}
@media (max-width: 639px) {
  .video-price-list,
  .video-price-list tbody,
  .video-model-row,
  .video-model-row th,
  .video-model-row td { display: block; }
  .video-price-list thead,
  .video-price-list colgroup { display: none; }
  .video-model-row th { padding-bottom: 0; }
  .video-model-row td { padding-top: 6px; }
  .video-specs {
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 120px), 1fr));
    column-gap: 12px;
  }
}
</style>
