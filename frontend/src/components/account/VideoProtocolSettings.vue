<template>
  <fieldset class="min-w-0 space-y-3 border-t border-gray-200 pt-4 dark:border-gray-700" data-testid="video-protocol-settings">
    <legend class="px-2 font-medium">{{ t('video.upstream') }}</legend>
    <label class="input-label">{{ t('videoAdaptation.source') }}
      <select :value="selection" class="input" data-testid="video-adaptation-source" @change="chooseSource(($event.target as HTMLSelectElement).value)" @focus="loadSources">
        <option value="">{{ t('video.disabled') }}</option>
        <option v-for="source in readySources" :key="source.id" :value="source.id">{{ source.name }} · {{ t('videoAdaptation.modelCount', { count: source.profiles.length }) }}</option>
        <option v-if="selectedSource && !readySources.includes(selectedSource)" :value="selectedSource.id" disabled>{{ selectedSource.name }} · {{ t('videoAdaptation.advanced') }}</option>
        <option v-if="missingSource" :value="model.sourceID" disabled>{{ t('videoAdaptation.sourceMissing') }}</option>
        <option value="__manual">{{ t(model.protocol && !selectedSource && !missingSource ? 'videoAdaptation.existingManual' : 'videoAdaptation.manual') }}</option>
      </select>
    </label>
    <p v-if="loadError" role="alert" class="text-xs text-red-600">{{ loadError }}</p>
    <p v-if="sourceMismatch" role="alert" class="text-xs text-red-600">{{ t('videoAdaptation.sourceMismatch') }}</p>
    <template v-if="selectedSource">
      <p class="break-all text-xs text-gray-500" data-testid="video-source-url">{{ selectedSource.base_url }}</p>
      <details class="text-sm" data-testid="video-source-models">
        <summary class="cursor-pointer text-primary-600">{{ t('videoAdaptation.configuredModels', { count: selectedSource.profiles.length }) }}</summary>
        <ul class="mt-2 grid max-h-48 grid-cols-1 gap-1 overflow-y-auto text-xs text-gray-600 sm:grid-cols-2 dark:text-gray-300"><li v-for="profile in selectedSource.profiles" :key="profile.model" class="min-w-0 break-words py-1">{{ profile.model }}</li></ul>
      </details>
    </template>
    <div class="flex flex-wrap items-center justify-between gap-3">
      <router-link to="/admin/video-adaptations" target="_blank" class="inline-flex items-center gap-1 text-sm text-primary-600">{{ t('videoAdaptation.manage') }}<Icon name="externalLink" size="sm" /></router-link>
      <label class="inline-flex items-center gap-2 text-xs text-gray-500"><input v-model="advanced" type="checkbox" data-testid="video-advanced" />{{ t('videoAdaptation.advanced') }}</label>
    </div>
    <div v-if="advanced" class="space-y-3 border-t border-gray-200 pt-3 dark:border-gray-700" data-testid="video-advanced-settings">
      <VideoApiGuide />
      <label class="input-label">{{ t('video.protocol') }}
        <select v-model="model.protocol" class="input" data-testid="video-protocol" @change="changeProtocol">
          <option value="">{{ t('video.disabled') }}</option>
          <option v-for="protocol in videoProtocols" :key="protocol" :value="protocol">{{ t(`videoAdaptation.protocols.${protocol}`) }}</option>
        </select>
      </label>
      <template v-if="model.protocol">
        <label class="input-label">{{ t('video.concurrency') }}
          <input v-model.number="model.concurrency" class="input" type="number" min="0" step="1" />
        </label>
        <label v-if="model.protocol === 'json_video'" class="input-label">{{ t('video.protocolConfig') }}
          <textarea v-model="model.config" class="input font-mono text-xs" rows="12" spellcheck="false" />
        </label>
        <label class="input-label">{{ t('videoAdaptation.source') }}
          <select v-model="model.sourceID" class="input" data-testid="video-advanced-source" @change="changeAdvancedSource">
            <option value="">{{ t('videoAdaptation.builtin') }}</option>
            <option v-if="model.sourceID === '__legacy'" value="__legacy">{{ t('videoAdaptation.legacy') }}</option>
            <option v-for="source in protocolSources" :key="source.id" :value="source.id">{{ source.name }}</option>
            <option v-if="model.sourceID && model.sourceID !== '__legacy' && !protocolSources.some(s => s.id === model.sourceID)" :value="model.sourceID" disabled>{{ t('videoAdaptation.sourceMissing') }}</option>
          </select>
        </label>
      </template>
    </div>
  </fieldset>
</template>

<script setup lang="ts">
import VideoApiGuide from '@/components/modelPlaza/VideoApiGuide.vue'
import type { VideoSettingsForm } from '@/utils/videoSettings'
import { videoProtocols, videoSourceIdentity } from '@/utils/videoAdaptations'
import Icon from '@/components/icons/Icon.vue'
import { computed, onMounted, ref } from 'vue'
import { videoAdaptationsAPI, type VideoAdaptationSource } from '@/api/admin/videoAdaptations'
import { useI18n } from 'vue-i18n'
const { t } = useI18n()
const props = defineProps<{ baseUrl?: string }>()
const emit = defineEmits<{ selectSource: [source: VideoAdaptationSource] }>()
const model = defineModel<VideoSettingsForm>({ required: true })
const advanced = ref(false), sources = ref<VideoAdaptationSource[]>([]), loadError = ref('')
const readySources = computed(() => sources.value.filter(s => !s.disabled && videoProtocols.includes(s.protocol) && (s.protocol !== 'json_video' || s.transport) && s.profiles.length))
const protocolSources = computed(() => sources.value.filter(s => s.protocol === model.value.protocol && s.profiles.length))
const selectedSource = computed(() => sources.value.find(s => s.id === model.value.sourceID))
const missingSource = computed(() => !!model.value.sourceID && model.value.sourceID !== '__legacy' && !selectedSource.value)
const selection = computed(() => !model.value.protocol ? '' : model.value.sourceID && model.value.sourceID !== '__legacy' ? model.value.sourceID : '__manual')
const sourceMismatch = computed(() => {
  if (!model.value.protocol || !selectedSource.value || props.baseUrl === undefined) return false
  try { return videoSourceIdentity(props.baseUrl, model.value.protocol) !== videoSourceIdentity(selectedSource.value.base_url, selectedSource.value.protocol) }
  catch { return true }
})
let loading = false
async function loadSources() {
  if (loading) return
  loading = true
  try {
    const catalog = await videoAdaptationsAPI.get()
    if (!Array.isArray(catalog.sources)) throw new Error('Invalid video adapter catalog')
    sources.value = catalog.sources
    loadError.value = ''
  }
  catch { loadError.value = t('videoAdaptation.loadFailed') }
  finally { loading = false }
}
function applySource(source: VideoAdaptationSource) {
  // Selection is explicit; loading the library must never rewrite an account.
  model.value = { ...model.value, protocol: source.protocol, sourceID: source.id, capabilities: JSON.stringify(source.profiles), ...(source.transport ? {config:JSON.stringify(source.transport)} : {}) }
  emit('selectSource', source)
}
function chooseSource(id: string) {
  if (id === '__manual') { advanced.value = true; return }
  if (!id) { model.value = { ...model.value, protocol: '', sourceID: '', capabilities: '[]' }; return }
  const source = readySources.value.find(s => s.id === id)
  if (source) applySource(source)
}
function changeProtocol() { model.value.sourceID = ''; model.value.capabilities = '[]' }
function changeAdvancedSource() {
  const source = protocolSources.value.find(s => s.id === model.value.sourceID)
  if (source) applySource(source)
  else if (!model.value.sourceID) model.value.capabilities = '[]'
}
onMounted(loadSources)
</script>
