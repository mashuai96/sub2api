<template>
  <HelpPageLayout>
    <div class="video-docs" data-testid="video-docs">
      <aside class="docs-directory">
        <h2 class="mb-3 text-base font-semibold">{{ t('channelHelp.docs') }}</h2>
        <input v-model="search" type="search" class="input mb-3" :placeholder="t('channelHelp.searchDocs')" :aria-label="t('channelHelp.searchDocs')" />
        <label class="sr-only" for="docs-group">{{ t('modelPlaza.filters.groupLabel') }}</label>
        <select id="docs-group" class="input mb-4" :value="selectedGroup?.id ?? ''" @change="selectGroup(($event.target as HTMLSelectElement).value)"><option v-for="group in groups" :key="group.id" :value="group.id">{{ group.name }}</option></select>
        <nav :aria-label="t('channelHelp.chooseModel')" class="model-directory">
          <section v-for="[family, rows] in families" :key="family" class="mb-4"><h3 class="mb-1 text-xs font-semibold text-gray-500">{{ family }}</h3><RouterLink v-for="row in rows" :key="row.model" :to="modelLink(row.model)" :aria-current="selected?.model === row.model ? 'page' : undefined" class="model-link" :class="{ selected: selected?.model === row.model }">{{ row.model }}</RouterLink></section>
        </nav>
      </aside>
      <main class="min-w-0 space-y-7">
        <p v-if="error" role="alert" class="text-sm text-red-600">{{ t('channelHelp.loadError') }}</p>
        <p v-else-if="loading" role="status" class="py-12 text-sm text-gray-500">{{ t('common.loading') }}</p>
        <p v-else-if="!selected" class="py-12 text-sm text-gray-500">{{ t(route.query.model ? 'channelHelp.unavailableDoc' : 'channelHelp.noDocs') }}</p>
        <template v-else>
          <header class="border-b border-gray-200 pb-5 dark:border-dark-700">
            <p class="text-xs text-gray-500">{{ familyOf(selected) }} · {{ t('channelHelp.introduction') }}</p>
            <h1 class="mt-2 break-words text-xl font-semibold [overflow-wrap:anywhere]">{{ selected.model }}</h1>
            <p v-if="selected.spec?.description" class="mt-3 text-sm">{{ selected.spec.description }}</p>
            <label v-if="variants.length > 1" class="mt-3 block text-sm">{{ t('videoGateway.capabilityVariant') }}<select v-model.number="variant" class="input mt-1"><option v-for="(spec,index) in variants" :key="index" :value="index">{{ spec.resolutions.join(' / ') }} · {{ spec.min_duration }}–{{ spec.max_duration }}s · {{ spec.modes?.join(' / ') }}</option></select></label>
            <div class="mt-3 flex flex-wrap gap-2"><span v-for="mode in modes" :key="mode" class="rounded bg-primary-50 px-2 py-1 text-xs text-primary-700 dark:bg-primary-900/25 dark:text-primary-300">{{ t(`channelHelp.${mode}`) }}</span></div>
            <div class="mt-4 text-sm"><span class="text-gray-500">{{ t('videoGuide.base') }} </span><code class="break-all">{{ origin }}/v1</code></div>
            <p class="mt-2 text-xs leading-5 text-gray-500">{{ t('videoGuide.key') }} {{ t('channelHelp.notGuarantee') }}</p>
          </header>
          <section>
            <h2 class="section-title">{{ t('channelHelp.capabilities') }}</h2>
            <dl class="capability-grid">
              <dt>{{ t('videoGuide.seconds') }}</dt><dd>{{ selected.seconds }} s</dd>
              <dt>{{ t('videoGuide.resolution') }}</dt><dd>{{ selected.resolutions }}</dd>
              <dt>{{ t('channelHelp.ratios') }}</dt><dd>{{ videoRatios(selected).join(' / ') }}</dd>
              <dt>{{ t('channelHelp.mode') }}</dt><dd class="break-words font-mono text-xs">{{ selected.modes }}</dd>
              <dt>{{ t('channelHelp.images') }}</dt><dd>{{ selected.images === '0-0' ? t('channelHelp.none') : t('channelHelp.imageRange', { range: selected.images }) }}</dd>
              <dt>{{ t('channelHelp.videos') }}</dt><dd>{{ selected.videos ? t('channelHelp.limit', { count: selected.videos }) : t('channelHelp.none') }}</dd>
              <dt>{{ t('channelHelp.audio') }}</dt><dd>{{ selected.audios ? t('channelHelp.limit', { count: selected.audios }) : t('channelHelp.none') }}</dd>
              <dt>{{ t('channelHelp.extra') }}</dt><dd>{{ videoOptions(selected).join(', ') || '—' }}</dd>
            </dl>
            <p v-if="selected.spec?.notes" class="mt-3 whitespace-pre-line text-sm text-gray-500">{{ selected.spec.notes }}</p>
            <p v-if="selected.model.startsWith('veo-3.1') && selected.modes.includes('frames2video')" class="mt-2 text-xs leading-5 text-gray-500">{{ t('channelHelp.veoFrames') }}</p>
          </section>
          <section>
            <h2 class="section-title">{{ t('channelHelp.prices') }}</h2>
            <PlazaVideoPricingTable v-if="plazaModel && selectedGroup" :models="[plazaModel]" :rate="rate" />
            <p v-else class="text-sm text-gray-500">{{ t('videoGateway.pricePending') }}</p>
            <p class="mt-2 text-xs leading-5 text-gray-500">{{ t('channelHelp.priceNote') }}</p>
            <RouterLink :to="{ path: '/model-plaza', query: { embedded: route.query.embedded, group: selectedGroup?.id } }" class="mt-2 inline-block text-xs text-primary-600 hover:underline">{{ t('channelHelp.catalogue') }}</RouterLink>
          </section>
          <section><h2 class="section-title">{{ t('channelHelp.parameters') }}</h2><div class="overflow-x-auto"><table class="docs-table"><thead><tr><th>{{ t('channelHelp.field') }}</th><th>{{ t('channelHelp.type') }}</th><th>{{ t('channelHelp.description') }}</th></tr></thead><tbody><tr v-for="row in parameters" :key="row.field"><td class="font-mono text-xs">{{ row.field }}</td><td class="whitespace-nowrap text-xs">{{ row.type }}<span v-if="row.required" class="ml-1 text-red-600">*</span></td><td>{{ t(`channelHelp.${row.description}`) }}</td></tr></tbody></table></div><p class="mt-2 text-xs leading-5 text-gray-500">{{ t('videoGuide.unsupported') }}</p></section>
          <section>
            <h2 class="section-title">{{ t('channelHelp.examples') }}</h2>
            <div class="mb-3 flex flex-wrap items-center gap-2"><select v-model="mode" class="input !w-auto" :aria-label="t('channelHelp.mode')"><option v-for="item in modes" :key="item" :value="item">{{ t(`channelHelp.${item}`) }}</option></select><select v-model="action" class="input !w-auto" :aria-label="t('channelHelp.examples')"><option v-for="item in actions" :key="item" :value="item">{{ t(`channelHelp.${item}`) }}</option></select></div>
            <div class="overflow-hidden rounded-md border border-gray-200 dark:border-dark-700">
              <div class="flex items-center justify-between gap-1 border-b border-gray-200 bg-gray-50 px-2 dark:border-dark-700 dark:bg-dark-800"><div class="flex" role="tablist" :aria-label="t('channelHelp.examples')"><button v-for="lang in languages" :key="lang.key" role="tab" :aria-selected="language === lang.key" class="border-b-2 px-3 py-2 text-xs" :class="language === lang.key ? 'border-primary-500 font-semibold text-primary-600' : 'border-transparent text-gray-500'" @click="language = lang.key">{{ lang.label }}</button></div><button class="btn-ghost btn-icon" :title="t('videoGuide.copy')" :aria-label="t('videoGuide.copy')" @click="copy"><Icon :name="copied ? 'check' : 'clipboard'" size="sm" /></button></div>
              <pre class="max-h-[640px] overflow-auto bg-gray-50/50 p-4 text-xs leading-6 dark:bg-dark-950" data-testid="video-example"><code>{{ example }}</code></pre>
            </div>
            <p v-if="copyFailed" role="status" class="mt-2 text-xs text-red-600">{{ t('videoGuide.copyFailed') }}</p>
            <p class="mt-2 text-xs leading-5 text-gray-500">{{ t('channelHelp.minNote') }} {{ t('videoGuide.idempotency') }}</p>
          </section>
          <section v-if="selected.videos"><h2 class="section-title">{{ t('videoGuide.reference') }}</h2><p class="text-sm leading-6">{{ t('videoGuide.referenceText') }}</p><pre class="mt-2 overflow-x-auto rounded bg-gray-50 p-3 text-xs dark:bg-dark-900"><code>"reference_videos": ["https://example.com/reference.mp4"]</code></pre><p class="mt-2 text-sm leading-6">{{ t('videoGuide.price') }}</p></section>
          <section><h2 class="section-title">{{ t('channelHelp.generic') }}</h2><dl class="capability-grid"><template v-for="row in aliases" :key="row.fields"><dt class="break-words font-mono text-xs">{{ row.fields }}</dt><dd>{{ t(`videoGuide.${row.text}`) }}</dd></template></dl><p class="mt-3 text-sm leading-6">{{ t('videoGuide.overview') }} {{ t('videoGuide.ownership') }}</p><p class="mt-2 text-sm leading-6">{{ t('videoGuide.downloadExpiry') }}</p></section>
          <section><h2 class="section-title">{{ t('videoGuide.error') }}</h2><p class="text-sm leading-6">{{ t('videoGuide.errorText') }}</p><pre class="mt-3 overflow-x-auto rounded-md bg-gray-50 p-4 text-xs leading-6 dark:bg-dark-900"><code>{{ errorExample }}</code></pre></section>
          <section class="border-t border-gray-200 pt-4 dark:border-dark-700"><h2 class="section-title">{{ t('channelHelp.family') }}</h2><div class="flex flex-wrap gap-x-5 gap-y-3"><RouterLink v-for="row in relatives" :key="row.model" :to="modelLink(row.model)" class="break-all text-sm text-primary-600 hover:underline">{{ row.model }}</RouterLink></div></section>
        </template>
      </main>
    </div>
  </HelpPageLayout>
</template>
<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { getVideoCatalog, type ModelPlazaResponse } from '@/api/modelPlaza'
import HelpPageLayout from '@/components/modelPlaza/HelpPageLayout.vue'
import PlazaVideoPricingTable from '@/components/modelPlaza/PlazaVideoPricingTable.vue'
import Icon from '@/components/icons/Icon.vue'
import { videoFamily, videoOptions, videoRatios, exampleModes, videoExample, type VideoDoc, type VideoExampleMode, type ExampleLanguage, type ExampleAction } from '@/components/modelPlaza/videoDocExamples'
import { useClipboard } from '@/composables/useClipboard'
const { t } = useI18n(), route = useRoute(), router = useRouter(), { copyToClipboard } = useClipboard()
const auth = useAuthStore()
const origin = window.location.origin, response = ref<ModelPlazaResponse | null>(null), loading = ref(true), error = ref(false), search = ref('')
const mode = ref<VideoExampleMode>('text'), language = ref<ExampleLanguage>('curl'), action = ref<ExampleAction>('request'), copied = ref(false), copyFailed = ref(false)
const actions: ExampleAction[] = ['request','poll','download','workflow']
const languages = [{ key: 'curl', label: 'cURL' }, { key: 'python', label: 'Python' }, { key: 'node', label: 'Node.js' }] as const
const groups = computed(() => (response.value?.groups ?? []).filter(g => g.models.some(m => m.video_capabilities?.length)))
const selectedGroup = computed(() => route.query.group ? groups.value.find(g => String(g.id) === route.query.group) : groups.value[0])
const variant=ref(0)
const docs = computed<VideoDoc[]>(() => (selectedGroup.value?.models ?? []).filter(m=>m.video_capabilities?.length).map(m=>toDoc(m.name,m.video_capabilities![0]!)))
const selectedBase = computed(() => route.query.model ? docs.value.find(d => d.model === route.query.model) : docs.value[0])
const variants=computed(()=>selectedGroup.value?.models.find(m=>m.name===selectedBase.value?.model)?.video_capabilities ?? [])
const selected=computed(()=>selectedBase.value ? toDoc(selectedBase.value.model,variants.value[variant.value] ?? variants.value[0]!) : undefined)
function toDoc(model:string,spec:NonNullable<import('@/api/modelPlaza').PlazaModel['video_capabilities']>[number]):VideoDoc {return {model,spec,seconds:spec.durations?.length?spec.durations.join(' / '):`${spec.min_duration}-${spec.max_duration}`,resolutions:spec.resolutions.join(' / '),modes:spec.modes?.join(', ') ?? '',images:`${spec.min_reference_images}-${spec.max_reference_images}`,videos:spec.max_reference_videos,audios:spec.max_reference_audio}}
const familyOf=(doc:VideoDoc)=>doc.spec?.family || videoFamily(doc.model)
const families = computed(() => { const map = new Map<string, VideoDoc[]>(); for (const doc of docs.value) { if (!doc.model.toLowerCase().includes(search.value.trim().toLowerCase())) continue; const family = familyOf(doc); map.set(family, [...(map.get(family) ?? []), doc]) } return map })
const modes = computed(() => selected.value ? exampleModes(selected.value) : [])
const relatives = computed(() => docs.value.filter(d => d.model !== selected.value?.model && videoFamily(d.model) === videoFamily(selected.value?.model ?? '')))
const plazaModel = computed(() => selectedGroup.value?.models.find(m => m.name === selected.value?.model && m.pricing?.video_price_rules?.length))
const rate = computed(() => { const g = selectedGroup.value; return g ? g.video_rate_independent ? g.video_rate_multiplier : g.user_rate_multiplier ?? g.rate_multiplier : 1 })
const example = computed(() => selected.value && modes.value.includes(mode.value) ? videoExample(selected.value, mode.value, language.value, action.value, origin) : '')
watch(()=>selectedBase.value?.model,()=>{variant.value=0})
watch(()=>selected.value?.model+'|'+variant.value+'|'+modes.value.join(','), () => { mode.value = modes.value[0] ?? 'text'; copied.value = false }, { immediate: true })
watch(example, () => { copied.value = false; copyFailed.value = false })
const modelLink = (model: string) => ({ path: '/video-docs', query: { ...route.query, model, group: selectedGroup.value?.id } })
function selectGroup(group: string) { void router.push({ path: '/video-docs', query: { embedded: route.query.embedded, group } }) }
async function copy() { copied.value = await copyToClipboard(example.value); copyFailed.value = !copied.value }
const aliases = [{ fields: 'ratio / aspect_ratio / aspectRatio', text: 'ratioAliases' }, { fields: 'resolution / resolution_name / resolutionName', text: 'resolutionAliases' }, { fields: 'seconds / duration / durationSeconds', text: 'durationAliases' }, { fields: 'mode / mode_type', text: 'modeAliases' }, { fields: 'images / videos / audios', text: 'mediaAliases' }, { fields: 'extra', text: 'extraAliases' }]
const parameters = computed(() => {
  const d = selected.value
  const rows = [{ field: 'model', type: 'string', required: true, description: 'modelField' }, { field: 'prompt', type: 'string', required: true, description: 'prompt' }, { field: 'seconds', type: 'integer / string', required: false, description: 'durationField' }, { field: 'resolution', type: 'string', required: false, description: 'resolutionField' }, { field: 'aspect_ratio / size', type: 'string', required: false, description: 'ratioField' }]
  if (!d) return rows
  for (const [field, count] of [['reference_images', Number(d.images.split('-')[1])], ['reference_videos', d.videos], ['reference_audio', d.audios]] as const) if (count > 0) rows.push({ field, type: 'string[]', required: field === 'reference_images' && Number(d.images.split('-')[0]) > 0, description: 'mediaField' })
  if (d.modes.includes('frames2video')) rows.push({ field: 'first_frame / last_frame', type: 'string', required: false, description: 'framesField' })
  for (const field of videoOptions(d)) rows.push({ field, type: field === 'reasoning_effort' ? 'string' : 'boolean', required: false, description: 'optionField' })
  return rows
})
const errorExample = JSON.stringify({ error: { code: 'INVALID_VIDEO_REQUEST', model: 'veo-3.1', param: 'resolution', received: '1080p', allowed: ['720p'], source: 'configured_model_capabilities', message: 'Unsupported resolution 1080p; supported resolutions: 720p' } }, null, 2)
let controller: AbortController | undefined
async function load() {
  controller?.abort(); const request = new AbortController(); controller = request
  error.value = false; loading.value = !response.value
  try { const result = await getVideoCatalog({ signal: request.signal }); if (!request.signal.aborted) response.value = result }
  catch { if (!request.signal.aborted) {error.value = true;response.value=null} }
  finally { if (!request.signal.aborted) loading.value = false }
}
let refresh:ReturnType<typeof setInterval> | undefined
const refreshVisible=()=>{if(!document.hidden) void load()}
onMounted(()=>{void load();refresh=setInterval(refreshVisible,30000);window.addEventListener('focus',refreshVisible);window.addEventListener('video-navigation-updated',refreshVisible)})
watch(() => auth.user?.id, load)
onBeforeUnmount(() => {controller?.abort();clearInterval(refresh);window.removeEventListener('focus',refreshVisible);window.removeEventListener('video-navigation-updated',refreshVisible)})
</script>
<style scoped>
.video-docs { display: grid; grid-template-columns: 240px minmax(0, 1fr); gap: 28px; align-items: start; }
.docs-directory { @apply sticky top-20 min-w-0 border-r border-gray-200 pr-4 dark:border-dark-700; max-height: calc(100vh - 110px); overflow-y: auto; }
.model-link { @apply block break-words rounded-md px-2 py-2 text-xs leading-5 text-gray-600 hover:bg-gray-100 dark:text-dark-300 dark:hover:bg-dark-800; overflow-wrap: anywhere; }
.model-link.selected { @apply bg-primary-50 font-semibold text-primary-700 dark:bg-primary-900/25 dark:text-primary-300; }
.section-title { @apply mb-3 text-base font-semibold; }
.capability-grid { @apply grid grid-cols-[minmax(100px,1fr)_minmax(0,3fr)] border-t border-gray-200 text-sm dark:border-dark-700; }
.capability-grid dt,.capability-grid dd { @apply border-b border-gray-100 py-2.5 dark:border-dark-800; }
.capability-grid dt { @apply pr-3 text-gray-500; }
.docs-table { @apply w-full min-w-[560px] text-left text-sm; }
.docs-table th { @apply bg-gray-50 px-3 py-2 text-xs font-medium text-gray-500 dark:bg-dark-800; }
.docs-table td { @apply border-b border-gray-100 px-3 py-3 leading-6 dark:border-dark-800; }
@media (max-width: 900px) {
  .video-docs { grid-template-columns: minmax(0,1fr); gap: 20px; }
  .docs-directory { position: static; max-height: none; border-right: 0; padding-right: 0; }
  .model-directory { max-height: 180px; overflow-y: auto; border-bottom: 1px solid #e5e7eb; }
}
</style>
