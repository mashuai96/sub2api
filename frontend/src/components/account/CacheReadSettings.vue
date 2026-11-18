<template>
  <section class="space-y-3 border-t border-gray-200 py-4 dark:border-dark-600" data-testid="cache-read-settings">
    <div class="flex items-center justify-between gap-3">
      <h3 class="text-sm font-medium text-gray-900 dark:text-gray-100">{{ t('cacheBilling.title') }}</h3>
      <Toggle :model-value="modelValue.enabled" :aria-label="t('cacheBilling.enable')" data-testid="cache-read-enabled" @update:model-value="update('enabled', $event)" />
    </div>
    <p class="input-hint">{{ t('cacheBilling.disclosure') }}</p>
    <template v-if="modelValue.enabled">
      <div class="grid grid-cols-3 overflow-hidden rounded-md border border-gray-200 dark:border-dark-600" role="radiogroup" :aria-label="t('cacheBilling.mode')">
        <label v-for="mode in modes" :key="mode" class="flex min-w-0 cursor-pointer items-center justify-center px-2 py-2 text-center text-sm"
          :class="modelValue.mode === mode ? 'bg-primary-50 font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300' : 'text-gray-600 dark:text-gray-400'">
          <input class="sr-only" type="radio" :name="radioName" :value="mode" :checked="modelValue.mode === mode" @change="update('mode', mode)" />
          {{ t(`cacheBilling.${mode}`) }}
        </label>
      </div>
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label v-for="field in fields" :key="field.key" class="block min-w-0">
          <span class="input-label">{{ t(`cacheBilling.${field.key}`) }}</span>
          <input class="input w-full" type="number" :value="modelValue[field.key]" :min="0" :max="field.max" :step="field.step"
            :data-testid="`cache-read-${field.key}`" @input="updateNumber(field.key, $event)" />
        </label>
      </div>
      <p v-if="error" class="text-sm text-red-600 dark:text-red-400" role="alert">{{ t(error) }}</p>
    </template>
    <div class="space-y-2" data-testid="cache-read-exempt-users">
      <div class="flex items-center justify-between gap-2 text-sm">
        <span class="font-medium text-gray-900 dark:text-gray-100">{{ t('cacheBilling.exemptUsers') }}</span>
        <span class="text-gray-500">{{ modelValue.exemptUserIds.length }} / {{ MAX_CACHE_READ_EXEMPT_USERS }}</span>
      </div>
      <UserSelector :model-value="modelValue.exemptUserIds" :max-users="MAX_CACHE_READ_EXEMPT_USERS" :label="t('cacheBilling.exemptUsers')"
        @update:model-value="update('exemptUserIds', $event)" />
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import { cacheReadSettingsError, MAX_CACHE_READ_EXEMPT_USERS, type CacheReadSettings, type CacheReadMode } from '@/utils/cacheReadSettings'
import UserSelector from '@/views/admin/settings/OpenAIFastPolicyUserSelector.vue'

const props = defineProps<{ modelValue: CacheReadSettings }>()
const emit = defineEmits<{ 'update:modelValue': [value: CacheReadSettings] }>()
const { t } = useI18n()
const radioName = useId()
const modes: CacheReadMode[] = ['cap', 'multiplier', 'subtract']
type NumericKey = Exclude<keyof CacheReadSettings, 'enabled' | 'mode' | 'exemptUserIds'>
const fields = computed<Array<{ key: NumericKey; max: number; step: string }>>(() => {
  if (props.modelValue.mode === 'multiplier') return [{ key: 'multiplierMin', max: 1, step: '0.01' }, { key: 'multiplierMax', max: 1, step: '0.01' }]
  if (props.modelValue.mode === 'subtract') return [{ key: 'subtractMin', max: 100, step: '1' }, { key: 'subtractMax', max: 100, step: '1' }]
  return [{ key: 'cap', max: 100, step: 'any' }, { key: 'jitter', max: 100, step: 'any' }]
})
const error = computed(() => cacheReadSettingsError(props.modelValue))
function update<K extends keyof CacheReadSettings>(key: K, value: CacheReadSettings[K]) {
  emit('update:modelValue', { ...props.modelValue, [key]: value })
}
function updateNumber(key: NumericKey, event: Event) {
  update(key, (event.target as HTMLInputElement).valueAsNumber)
}
</script>
