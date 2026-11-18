<template>
  <div class="space-y-3" data-testid="channel-video-specs">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="input-label">{{ t('video.specPricing') }}</span>
      <div class="flex items-center gap-2">
        <div class="inline-flex overflow-hidden rounded border border-gray-300 text-xs dark:border-gray-600">
          <button type="button" class="px-2 py-1" :aria-pressed="!advanced"
            :disabled="advanced && !simpleAvailable" :class="!advanced ? 'bg-primary-600 text-white' : ''"
            @click="switchView(false)">{{ t('video.specMode') }}</button>
          <button type="button" class="px-2 py-1" :aria-pressed="advanced"
            :class="advanced ? 'bg-primary-600 text-white' : ''"
            @click="switchView(true)">{{ t('video.advancedRules') }}</button>
        </div>
        <button v-if="!advanced" type="button" class="btn btn-secondary p-1" :disabled="ruleCount >= 100"
          :aria-label="t('video.addSpec')" :title="t('video.addSpec')" @click="addSpec"><Icon name="plus" size="sm" /></button>
      </div>
    </div>
    <VideoPriceRulesField v-if="advanced" :model-value="modelValue" @update:model-value="emit('update:modelValue', $event)"
      @validity="updateValidity" />
    <template v-else>
      <label class="flex flex-wrap items-center gap-2 text-xs">
        {{ t('video.ruleMode') }}
        <select v-model="mode" class="input w-36" @change="updateForm">
          <option value="per_second">{{ t('video.ruleModePerSecond') }}</option>
          <option value="per_request">{{ t('video.ruleModePerRequest') }}</option>
        </select>
      </label>
      <div v-for="(row, index) in rows" :key="index" class="border-b border-gray-200 pb-3 dark:border-gray-700" data-testid="video-spec">
        <div class="mb-2 flex items-center justify-between">
          <span class="text-xs text-gray-500">#{{ index + 1 }}</span>
          <div class="flex gap-1">
            <button type="button" class="p-1 disabled:opacity-40" :disabled="index === 0" :aria-label="t('video.moveUp')" :title="t('video.moveUp')" @click="move(index, -1)"><Icon name="arrowUp" size="sm" /></button>
            <button type="button" class="p-1 disabled:opacity-40" :disabled="index === rows.length - 1" :aria-label="t('video.moveDown')" :title="t('video.moveDown')" @click="move(index, 1)"><Icon name="arrowDown" size="sm" /></button>
            <button type="button" class="p-1 text-red-600" :aria-label="t('video.rulesDelete')" :title="t('video.rulesDelete')" @click="remove(index)"><Icon name="trash" size="sm" /></button>
          </div>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <label class="min-w-0 text-xs">{{ t('video.ruleResolution') }}
            <select v-model="row.resolution" class="input mt-1 w-full" @change="updateForm">
              <option value="">{{ t('video.ruleAny') }}</option>
              <option v-for="resolution in ['480p', '720p', '1080p']" :key="resolution" :value="resolution">{{ resolution }}</option>
            </select>
          </label>
          <label class="min-w-0 text-xs">{{ t('video.ruleUnitPrice') }} ({{ t(mode === 'per_second' ? 'video.ruleUnitSecond' : 'video.ruleUnitRequest') }})
            <input v-model="row.unit_price" type="number" min="0" step="any" required class="input mt-1 w-full" @input="updateForm" />
          </label>
          <label class="min-w-0 text-xs">{{ t('video.ruleMinDuration') }}
            <input v-model="row.min_duration" type="number" min="0" step="1" class="input mt-1 w-full" @input="updateForm" />
          </label>
          <label class="min-w-0 text-xs">{{ t('video.specMaxDuration') }}
            <input v-model="row.max_duration" type="number" min="0" step="1" class="input mt-1 w-full" @input="updateForm" />
          </label>
        </div>
        <div class="mt-3 flex flex-wrap items-center gap-x-6 gap-y-3">
          <label class="flex items-center gap-2 text-sm">
            <input v-model="row.reference_surcharge" type="checkbox" class="h-4 w-4 shrink-0 accent-primary-600" @change="updateForm" />
            {{ t('video.referenceSurcharge') }}
          </label>
          <label v-if="row.reference_surcharge" class="flex min-w-0 flex-wrap items-center gap-2 text-xs">
            {{ t('video.referenceMultiplier') }}
            <input v-model="row.reference_multiplier" type="number" min="1" step="any" required class="input w-28" @input="updateForm" />
          </label>
        </div>
      </div>
      <p v-if="!valid" role="alert" class="text-xs text-red-600">{{ t('video.specValidationError') }}</p>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import VideoPriceRulesField from '@/components/admin/group/VideoPriceRulesField.vue'
import { channelVideoRules, channelVideoSpecs, type ChannelVideoSpec } from '@/utils/channelVideoPricing'
import type { VideoPriceRule } from '@/types'

const props = defineProps<{ modelValue: VideoPriceRule[]; models: string[] }>()
const emit = defineEmits<{ 'update:modelValue': [rules: VideoPriceRule[]]; validity: [valid: boolean] }>()
const { t } = useI18n()
type Row = Omit<ChannelVideoSpec, 'unit_price' | 'min_duration' | 'max_duration' | 'reference_multiplier'> & {
  unit_price: string | number; min_duration: string | number; max_duration: string | number; reference_multiplier: string | number
}
const rows = ref<Row[]>([]), advanced = ref(false), valid = ref(true)
const mode = ref<VideoPriceRule['mode']>('per_second')
const parsed = computed(() => channelVideoSpecs(props.modelValue, props.models))
const simpleAvailable = computed(() => parsed.value !== null)
const ruleCount = computed(() => rows.value.reduce((total, row) => total + (row.reference_surcharge ? 2 : 1), 0))
let lastEmitted = ''
let lastModels = ''
function updateValidity(value: boolean) { valid.value = value; emit('validity', value) }
function loadRows(specs: ChannelVideoSpec[]) {
  rows.value = specs.map(s => ({ ...s, min_duration: s.min_duration || '', max_duration: s.max_duration || '' }))
  mode.value = specs[0]?.mode ?? 'per_second'
}
watch(() => [props.modelValue, props.models], () => {
  const models = JSON.stringify(props.models)
  const echo = JSON.stringify(props.modelValue) === lastEmitted && models === lastModels
  lastModels = models
  if (echo) return
  if (parsed.value === null) { advanced.value = true; return }
  loadRows(parsed.value)
  if (!advanced.value) updateValidity(true)
}, { immediate: true, deep: true })
function updateForm() {
  const rules = channelVideoRules(rows.value.map(row => ({ ...row, mode: mode.value,
    unit_price: String(row.unit_price).trim() === '' ? NaN : Number(row.unit_price),
    min_duration: Number(row.min_duration || 0), max_duration: Number(row.max_duration || 0),
    reference_multiplier: String(row.reference_multiplier).trim() === '' ? NaN : Number(row.reference_multiplier),
  })))
  updateValidity(rules !== null)
  if (rules === null) return
  lastEmitted = JSON.stringify(rules)
  emit('update:modelValue', rules)
}
function switchView(value: boolean) {
  if (!valid.value || (!value && !simpleAvailable.value)) return
  if (!value) loadRows(parsed.value!)
  advanced.value = value
}
function addSpec() {
  if (ruleCount.value >= 100) return
  rows.value.push({ resolution: '', mode: mode.value, min_duration: '', max_duration: '', unit_price: '',
    reference_surcharge: false, reference_multiplier: 1.5 })
  updateForm()
}
function move(index: number, delta: number) { const [row] = rows.value.splice(index, 1); rows.value.splice(index + delta, 0, row); updateForm() }
function remove(index: number) { rows.value.splice(index, 1); updateForm() }
</script>
