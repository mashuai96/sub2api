<template>
  <div class="space-y-5" data-testid="video-capability-form">
    <label class="block text-sm">{{ t('videoAdaptation.model') }}
      <input v-model="model.model" class="input mt-1 w-full" required maxlength="256" list="video-adaptation-models" data-testid="adaptation-model" />
      <datalist id="video-adaptation-models"><option v-for="item in suggestions" :key="item" :value="item" /></datalist>
    </label>
    <fieldset class="space-y-2"><legend class="text-sm font-medium">{{ t('videoAdaptation.resolutions') }}</legend>
      <div class="flex flex-wrap gap-x-5 gap-y-2"><label v-for="resolution in videoResolutions" :key="resolution" class="inline-flex items-center gap-2 text-sm"><input v-model="model.resolutions" type="checkbox" :value="resolution" />{{ resolution }}</label></div>
    </fieldset>
    <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
      <label class="text-sm">{{ t('videoAdaptation.default_resolution') }}<select v-model="model.default_resolution" class="input mt-1 w-full"><option value="">{{ t('videoAdaptation.inherit') }}</option><option v-for="resolution in videoResolutions" :key="resolution" :value="resolution">{{ resolution }}</option></select></label>
      <label class="text-sm">{{ t('videoAdaptation.aspect_ratios') }}<input v-model="ratios" class="input mt-1 w-full" :placeholder="t('videoAdaptation.ratiosPlaceholder')" /></label>
    </div>
    <div class="grid grid-cols-1 gap-3 sm:grid-cols-3"><label v-for="key in durationFields" :key="key" class="text-sm">{{ t(`videoAdaptation.${key}`) }}<input v-model.number="model[key]" type="number" min="0" max="3600" step="1" class="input mt-1 w-full" :placeholder="t('videoAdaptation.inherit')" /></label></div>
    <label class="block text-sm">{{ t('videoAdaptation.durations') }}<input v-model="seconds" class="input mt-1 w-full" :placeholder="t('videoAdaptation.durationsPlaceholder')" /></label>
    <fieldset class="space-y-2 border-t border-gray-200 pt-4 dark:border-dark-700"><legend class="text-sm font-medium">{{ t('videoAdaptation.modes') }}</legend>
      <div class="flex flex-wrap gap-x-5 gap-y-2"><label v-for="mode in videoModes" :key="mode" class="inline-flex items-center gap-2 text-sm"><input v-model="model.modes" type="checkbox" :value="mode" />{{ t(`videoAdaptation.modeNames.${mode}`) }}</label></div>
    </fieldset>
    <fieldset class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-700"><legend class="text-sm font-medium">{{ t('videoAdaptation.fields') }}</legend>
      <label class="inline-flex items-center gap-2 text-sm"><input type="checkbox" :checked="model.fields == null" @change="model.fields = ($event.target as HTMLInputElement).checked ? null : []" />{{ t('videoAdaptation.inherit') }}</label>
      <div v-if="model.fields != null" class="grid grid-cols-2 gap-3 sm:grid-cols-3"><label v-for="field in videoFields" :key="field" class="inline-flex min-w-0 items-center gap-2 text-sm"><input v-model="model.fields" type="checkbox" :value="field" />{{ t(`videoAdaptation.fieldNames.${field}`) }}</label></div>
    </fieldset>
    <fieldset class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-700" data-testid="video-boolean-policies"><legend class="text-sm font-medium">{{ t('videoAdaptation.booleanPolicies') }}</legend>
      <div v-for="key in booleanFields" :key="key" class="grid grid-cols-1 gap-2 sm:grid-cols-2">
        <label class="min-w-0 text-sm">{{ t(`videoAdaptation.fieldNames.${key}`) }}
          <select class="input mt-1 w-full" :data-testid="`boolean-policy-${key}`" :value="policyMode(key)" @change="setPolicy(key, ($event.target as HTMLSelectElement).value)">
            <option value="">{{ t('videoAdaptation.policyStrict') }}</option><option value="passthrough">{{ t('videoAdaptation.policyPass') }}</option><option value="false">{{ t('videoAdaptation.policyFalse') }}</option><option value="true">{{ t('videoAdaptation.policyTrue') }}</option>
          </select>
        </label>
        <label v-if="model.boolean_policies?.[key]" class="min-w-0 text-sm">{{ t('videoAdaptation.policyEvidence') }}<input v-model="model.boolean_policies[key]!.reason" class="input mt-1 w-full" maxlength="500" :required="model.boolean_policies[key]?.mode === 'fixed'" :data-testid="`boolean-reason-${key}`" /></label>
      </div>
    </fieldset>
    <fieldset class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-700"><legend class="text-sm font-medium">{{ t('videoAdaptation.limits') }}</legend>
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2"><label v-for="key in mediaFields" :key="key" class="text-sm">{{ t(`videoAdaptation.${key}`) }}<input v-model.number="model[key]" type="number" min="0" :max="key.includes('images') ? 100 : 30" step="1" class="input mt-1 w-full" :placeholder="t('videoAdaptation.inherit')" /></label></div>
    </fieldset>
    <fieldset class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-700"><legend class="text-sm font-medium">{{ t('videoAdaptation.geometry') }}</legend>
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label class="text-sm">{{ t('videoAdaptation.geometry_encoding') }}<select v-model="model.geometry_encoding" class="input mt-1 w-full"><option value="">{{ t('videoAdaptation.inherit') }}</option><option value="size">{{ t('videoAdaptation.size') }}</option><option value="resolution">{{ t('videoAdaptation.resolution') }}</option></select></label>
        <label class="text-sm">{{ t('videoAdaptation.frame_encoding') }}<select v-model="model.frame_encoding" class="input mt-1 w-full"><option value="">{{ t('videoAdaptation.inherit') }}</option><option value="images">{{ t('videoAdaptation.images') }}</option><option value="first_last_frame">{{ t('videoAdaptation.first_last_frame') }}</option></select></label>
      </div>
    </fieldset>
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { VideoCapabilityProfile } from '@/api/admin/videoAdaptations'
import { videoFields, videoModes, videoResolutions } from '@/utils/videoAdaptations'
defineProps<{ suggestions: string[] }>()
const model = defineModel<VideoCapabilityProfile>({ required: true })
const seconds = defineModel<string>('seconds', { required: true })
const ratios = defineModel<string>('ratios', { required: true })
const { t } = useI18n()
const booleanFields = ['generate_audio', 'watermark'] as const
type BooleanField = typeof booleanFields[number]
function policyMode(key: BooleanField) {
  const policy = model.value.boolean_policies?.[key]
  return policy?.mode === 'fixed' ? String(policy.value) : policy?.mode ?? ''
}
function setPolicy(key: BooleanField, value: string) {
  const policies = { ...model.value.boolean_policies }
  if (!value) delete policies[key]
  else policies[key] = { mode: value === 'passthrough' ? 'passthrough' : 'fixed', ...(value === 'passthrough' ? {} : { value: value === 'true' }), reason: policies[key]?.reason ?? '' }
  model.value.boolean_policies = Object.keys(policies).length ? policies : undefined
}
const durationFields = ['min_duration', 'max_duration', 'default_duration'] as const
const mediaFields = ['min_reference_images', 'max_reference_images', 'reference_mode_min_images', 'max_reference_videos', 'max_reference_audio'] as const
</script>
