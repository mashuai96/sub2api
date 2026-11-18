<template>
  <section class="space-y-3 border-t border-gray-200 py-4 dark:border-dark-600" data-testid="small-input-settings">
    <div class="flex items-center justify-between gap-3">
      <label :for="toggleId" class="text-sm font-medium text-gray-900 dark:text-gray-100" :title="t('admin.accounts.smallInput.hint')">
        {{ t('admin.accounts.smallInput.title') }}
      </label>
      <Toggle :id="toggleId" :model-value="modelValue.enabled" :aria-label="t('admin.accounts.smallInput.title')"
        data-testid="small-input-enabled" @update:model-value="update('enabled', $event)" />
    </div>
    <label v-if="modelValue.enabled" class="block min-w-0">
      <span class="input-label">{{ t('admin.accounts.smallInput.threshold') }}</span>
      <input type="number" class="input w-full" min="1" :max="SMALL_INPUT_MAX_THRESHOLD" step="1"
        :value="modelValue.threshold" :aria-invalid="Boolean(error)" data-testid="small-input-threshold"
        @input="update('threshold', ($event.target as HTMLInputElement).valueAsNumber)" />
    </label>
    <p v-if="error" class="text-sm text-red-600 dark:text-red-400" role="alert">{{ t(error) }}</p>
  </section>
</template>

<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import { SMALL_INPUT_MAX_THRESHOLD, smallInputSettingsError, type AccountSmallInputSettings } from './accountSmallInput'

const props = defineProps<{ modelValue: AccountSmallInputSettings }>()
const emit = defineEmits<{ 'update:modelValue': [value: AccountSmallInputSettings] }>()
const { t } = useI18n()
const toggleId = useId()
const error = computed(() => smallInputSettingsError(props.modelValue))
function update<K extends keyof AccountSmallInputSettings>(key: K, value: AccountSmallInputSettings[K]) {
  emit('update:modelValue', { ...props.modelValue, [key]: value })
}
</script>
