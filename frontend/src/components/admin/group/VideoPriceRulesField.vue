<template>
  <div class="space-y-2" data-testid="video-price-rules">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <label class="input-label">{{ t('video.priceRules') }}</label>
      <div class="flex items-center gap-2">
        <div class="inline-flex overflow-hidden rounded border border-gray-300 text-xs dark:border-gray-600">
          <button v-for="item in modes" :key="item" type="button" class="px-2 py-1"
            :class="mode === item ? 'bg-primary-600 text-white' : ''"
            :aria-pressed="mode === item" @click="switchMode(item)">
            {{ t(item === 'form' ? 'video.rulesFormMode' : 'video.rulesJsonMode') }}
          </button>
        </div>
        <button v-if="mode === 'form'" type="button" class="btn btn-secondary p-1"
          :disabled="rows.length >= 100" :aria-label="t('video.rulesAdd')" :title="t('video.rulesAdd')" @click="addRule">
          <Icon name="plus" size="sm" />
        </button>
      </div>
    </div>
    <template v-if="mode === 'form'">
      <div v-for="(row, index) in rows" :key="index" class="border-b border-gray-200 pb-3 dark:border-gray-700">
        <div class="mb-2 flex items-center justify-between">
          <span class="text-xs text-gray-500">#{{ index + 1 }}</span>
          <div class="flex items-center gap-1">
            <button type="button" class="p-1 disabled:opacity-40" :disabled="index === 0"
              :aria-label="t('video.moveUp')" :title="t('video.moveUp')" @click="move(index, -1)"><Icon name="arrowUp" size="sm" /></button>
            <button type="button" class="p-1 disabled:opacity-40" :disabled="index === rows.length - 1"
              :aria-label="t('video.moveDown')" :title="t('video.moveDown')" @click="move(index, 1)"><Icon name="arrowDown" size="sm" /></button>
            <button type="button" class="p-1 text-red-600" :aria-label="t('video.rulesDelete')"
              :title="t('video.rulesDelete')" @click="remove(index)"><Icon name="trash" size="sm" /></button>
          </div>
        </div>
        <div class="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-4">
          <label class="min-w-0 text-xs">{{ t('video.ruleModel') }}
            <input v-model="row.model" class="input w-full" :placeholder="t('video.ruleAny')" @input="updateForm" />
          </label>
          <label class="min-w-0 text-xs">{{ t('video.ruleQuality') }}
            <input v-model="row.quality" class="input w-full" :placeholder="t('video.ruleAny')" @input="updateForm" />
          </label>
          <label class="min-w-0 text-xs">{{ t('video.ruleResolution') }}
            <select v-model="row.resolution" class="input w-full" @change="updateForm">
              <option value="">{{ t('video.ruleAny') }}</option>
              <option v-for="res in ['480p', '720p', '1080p']" :key="res" :value="res">{{ res }}</option>
            </select>
          </label>
          <label class="min-w-0 text-xs">{{ t('video.ruleMode') }}
            <select v-model="row.mode" class="input w-full" @change="updateForm">
              <option value="per_second">{{ t('video.ruleModePerSecond') }}</option>
              <option value="per_request">{{ t('video.ruleModePerRequest') }}</option>
            </select>
          </label>
          <label class="min-w-0 text-xs">{{ t('video.ruleMinDuration') }}
            <input v-model="row.min_duration" type="number" min="0" step="1" class="input w-full" @input="updateForm" />
          </label>
          <label class="min-w-0 text-xs">{{ t('video.ruleMaxDuration') }}
            <input v-model="row.max_duration" type="number" min="0" step="1" class="input w-full" @input="updateForm" />
          </label>
          <label class="min-w-0 text-xs">{{ t('video.ruleUnitPrice') }} ({{ t(row.mode === 'per_request' ? 'video.ruleUnitRequest' : 'video.ruleUnitSecond') }})
            <input v-model="row.unit_price" type="number" min="0" step="any" required class="input w-full" @input="updateForm" />
          </label>
          <label class="min-w-0 text-xs">{{ t('video.inputMode') }}
            <select v-model="row.input_mode" class="input w-full" @change="updateForm">
              <option value="">{{ t('video.ruleAny') }}</option>
              <option v-for="item in ['text','image','first_last_frame','reference','reference_video']" :key="item" :value="item">{{ t('video.inputModes.' + item) }}</option>
            </select>
          </label>
          <label class="min-w-0 text-xs">{{ t('video.generateAudio') }}
            <select v-model="row.generate_audio" class="input w-full" @change="updateForm">
              <option :value="undefined">{{ t('video.ruleAny') }}</option><option :value="true">{{ t('video.yes') }}</option><option :value="false">{{ t('video.no') }}</option>
            </select>
          </label>
          <label class="min-w-0 text-xs">{{ t('video.hasReferenceVideo') }}
            <select v-model="row.has_reference_video" class="input w-full" @change="updateForm">
              <option :value="undefined">{{ t('video.ruleAny') }}</option><option :value="true">{{ t('video.yes') }}</option><option :value="false">{{ t('video.no') }}</option>
            </select>
          </label>
          <label class="min-w-0 text-xs">{{ t('video.priceMultiplier') }}
            <input v-model.number="row.price_multiplier" type="number" min="0" step="any" class="input w-full" placeholder="1" @input="updateForm" />
          </label>
        </div>
      </div>
    </template>
    <textarea v-else :value="text" rows="8" class="input w-full font-mono text-xs" spellcheck="false"
      :aria-label="t('video.priceRules')" @input="updateJSON" />
    <p v-if="error" role="alert" class="text-xs text-red-600">{{ error }}</p>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { VideoPriceRule } from '@/types'
import { validVideoPriceRules as valid } from '@/utils/videoPricing'

const { t } = useI18n()
const model = defineModel<VideoPriceRule[]>({ required: true })
const emit = defineEmits<{ validity: [valid: boolean] }>()
const modes = ['form', 'json'] as const
const mode = ref<'form' | 'json'>('form')
type Row = Omit<VideoPriceRule, 'unit_price' | 'min_duration' | 'max_duration'> & {
  unit_price: number | string; min_duration?: number | string; max_duration?: number | string
}
const rows = ref<Row[]>([])
const text = ref('[]')
const error = ref('')
let lastEmitted = ''

function setError(value: string) {
  error.value = value
  emit('validity', !value)
}
function accept(rules: unknown) {
  if (!valid(rules)) { setError(t('video.rulesValueError')); return }
  setError('')
  lastEmitted = JSON.stringify(rules)
  model.value = rules
}
watch(model, value => {
  const serialized = JSON.stringify(value ?? [])
  if (serialized === lastEmitted) return
  rows.value = (value ?? []).map(r => ({ ...r, resolution: r.resolution ?? '' }))
  text.value = JSON.stringify(value ?? [], null, 2)
  setError(valid(value ?? []) ? '' : t('video.rulesValueError'))
}, { immediate: true, deep: true })
function updateForm() {
  const rules = rows.value.map(r => ({
    ...r,
    price_multiplier: r.price_multiplier === undefined || String(r.price_multiplier).trim() === '' ? undefined : Number(r.price_multiplier),
    unit_price: String(r.unit_price).trim() === '' ? NaN : Number(r.unit_price),
    min_duration: Number(r.min_duration || 0),
    max_duration: Number(r.max_duration || 0),
  }))
  accept(rules)
}
function updateJSON(event: Event) {
  text.value = (event.target as HTMLTextAreaElement).value
  try { accept(JSON.parse(text.value)) } catch { setError(t('video.invalidJSON')) }
}
function switchMode(target: 'form' | 'json') {
  if (error.value || target === mode.value) return
  if (target === 'json') text.value = JSON.stringify(model.value, null, 2)
  else rows.value = model.value.map(r => ({ ...r, resolution: r.resolution ?? '' }))
  mode.value = target
}
function addRule() {
  rows.value.push({ model: '', quality: '', resolution: '', mode: 'per_second', unit_price: '' })
  updateForm()
}
function remove(index: number) { rows.value.splice(index, 1); updateForm() }
function move(index: number, delta: number) {
  const [row] = rows.value.splice(index, 1)
  rows.value.splice(index + delta, 0, row)
  updateForm()
}
</script>
