<template>
  <AppLayout>
    <section class="space-y-4" data-testid="video-adaptations">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <h1 class="text-xl font-semibold">{{ t('videoAdaptation.title') }}</h1>
        <div class="flex flex-wrap gap-2">
          <label class="mr-2 inline-flex items-center gap-2 text-sm text-gray-500"><input v-model="advanced" type="checkbox" :disabled="saving" data-testid="adaptation-maintenance" />{{ t('videoAdaptation.maintenance') }}</label>
          <button v-if="advanced" class="btn btn-secondary" :disabled="loading || saving || !importable.length" @click="openImport"><Icon name="download" size="sm" class="mr-2" />{{ t('videoAdaptation.import') }}</button>
          <button v-if="advanced" class="btn btn-primary" :disabled="loading || saving" @click="editSource()"><Icon name="plus" size="sm" class="mr-2" />{{ t('videoAdaptation.addSource') }}</button>
          <button class="btn btn-secondary" :disabled="loading || saving" :title="t('videoAdaptation.refresh')" :aria-label="t('videoAdaptation.refresh')" @click="load"><Icon name="refresh" :class="{ 'animate-spin': loading }" /></button>
        </div>
      </header>
      <p v-if="error" role="alert" class="break-words text-sm text-red-600">{{ error }}</p>
      <p v-if="notice" role="status" class="text-sm text-emerald-600">{{ notice }}</p>
      <VideoPortalControls />
      <p v-if="loading" class="py-8 text-center text-sm text-gray-500">{{ t('videoAdaptation.loading') }}</p>
      <div v-else class="grid min-w-0 gap-5 lg:grid-cols-[240px_minmax(0,1fr)]">
        <aside class="min-w-0 border-b border-gray-200 pb-4 lg:border-b-0 lg:border-r lg:pr-5 dark:border-dark-700">
          <h2 class="mb-2 text-sm font-semibold">{{ t('videoAdaptation.source') }}</h2>
          <p v-if="!sources.length" class="py-4 text-sm text-gray-500">{{ t('videoAdaptation.empty') }}</p>
          <ul class="space-y-1"><li v-for="source in sources" :key="source.id"><button class="w-full rounded px-3 py-2 text-left" :class="selectedId === source.id ? 'bg-primary-50 text-primary-700 dark:bg-primary-950 dark:text-primary-300' : 'hover:bg-gray-50 dark:hover:bg-dark-800'" :aria-pressed="selectedId === source.id" @click="selectedId = source.id; query = ''"><span class="block break-words text-sm font-medium">{{ source.name }}</span><span class="text-xs text-gray-500">{{ t('videoAdaptation.modelCount', { count: source.profiles.length }) }} · {{ t('videoAdaptation.accountCount', { count: linked(source.id).length }) }}</span></button></li></ul>
        </aside>
        <div v-if="selected" class="min-w-0 space-y-4">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0"><h2 class="break-words text-lg font-semibold">{{ selected.name }}</h2><p class="mt-1 text-sm text-gray-500">{{ t('videoAdaptation.modelCount', { count: selected.profiles.length }) }} · {{ t(selected.profiles.length ? 'videoAdaptation.configured' : 'videoAdaptation.pending') }}</p><p v-if="advanced" class="mt-1 break-all text-xs text-gray-500">{{ selected.base_url }} · {{ t(`videoAdaptation.protocols.${selected.protocol}`) }}</p></div>
            <div v-if="advanced" class="flex gap-2"><button class="btn btn-secondary" :disabled="saving" :title="t('videoAdaptation.editSource')" :aria-label="t('videoAdaptation.editSource')" @click="editSource(selected)"><Icon name="edit" size="sm" /></button><button class="btn btn-secondary" :disabled="saving || linked(selected.id).length > 0" :title="linked(selected.id).length ? t('videoAdaptation.boundDelete') : t('videoAdaptation.deleteSource')" :aria-label="t('videoAdaptation.deleteSource')" @click="removeTarget = { kind: 'source', name: selected.name, sourceId: selected.id }"><Icon name="trash" size="sm" /></button></div>
          </div>
          <div v-if="linked(selected.id).length" class="flex flex-wrap items-center gap-x-3 gap-y-1 border-y border-gray-100 py-2 text-xs dark:border-dark-700"><span class="text-gray-500">{{ t('videoAdaptation.accounts') }}</span><router-link v-for="account in linked(selected.id)" :key="account.id" :to="`/admin/accounts?search=${account.id}`" class="break-words text-primary-600">{{ account.name }} #{{ account.id }}</router-link></div>
          <div class="flex flex-wrap items-center gap-3 text-sm"><span>v{{ selected.version || 1 }}</span><span v-if="selected.disabled" class="text-red-600">{{ t('videoGateway.disabled') }}</span><button class="btn btn-secondary" :disabled="!selected.transport || !selected.profiles.length" @click="previewOpen=true"><Icon name="play" size="sm" class="mr-2" />{{ t('videoGateway.preview') }}</button><button v-if="advanced" class="btn btn-secondary" @click="editSource(selected)">{{ t('videoGateway.rules') }}</button></div>
          <div class="flex flex-wrap items-center justify-between gap-3"><label class="min-w-0 flex-1"><span class="sr-only">{{ t('videoAdaptation.search') }}</span><input v-model="query" class="input w-full sm:max-w-80" :placeholder="t('videoAdaptation.search')" /></label><button v-if="advanced" class="btn btn-primary" :disabled="saving || selected.profiles.length >= 100" @click="editRule()"><Icon name="plus" size="sm" class="mr-2" />{{ t('videoAdaptation.addModel') }}</button></div>
          <div class="relative overflow-x-auto border-y border-gray-200 dark:border-dark-700">
            <table class="w-full min-w-[760px] text-left text-sm"><thead class="bg-gray-50 dark:bg-dark-800"><tr><th>{{ t('videoAdaptation.model') }}</th><th>{{ t('videoAdaptation.resolutions') }}</th><th class="min-w-32">{{ t('videoAdaptation.duration') }}</th><th>{{ t('videoAdaptation.modes') }}</th><th><span class="sr-only">{{ t('video.tasks.actions') }}</span></th></tr></thead>
              <tbody><tr v-for="{ profile, index } in filteredRules" :key="profile.model" class="border-t border-gray-100 dark:border-dark-700"><td class="min-w-40 max-w-80 break-words font-medium">{{ profile.model }}</td><td>{{ profile.resolutions?.join(' / ') || t('videoAdaptation.inherit') }}</td><td>{{ profile.durations?.length ? profile.durations.join(' / ') + 's' : profile.min_duration || profile.max_duration ? `${profile.min_duration || '?'} - ${profile.max_duration || '?'}s` : t('videoAdaptation.inherit') }}</td><td class="min-w-32">{{ profile.modes?.length ? profile.modes.map(m => t(`videoAdaptation.modeNames.${m}`)).join(' / ') : t('videoAdaptation.inherit') }}</td><td><div class="flex items-center justify-end gap-1"><button v-if="!advanced" class="btn btn-secondary" :title="t('videoAdaptation.viewSpecs')" :aria-label="t('videoAdaptation.viewSpecs')" @click="viewProfile = profile"><Icon name="eye" size="sm" /></button><template v-else><button class="btn btn-secondary" :disabled="saving" :title="t('videoAdaptation.editModel')" :aria-label="t('videoAdaptation.editModel')" @click="editRule(index)"><Icon name="edit" size="sm" /></button><button class="p-2 disabled:opacity-30" :disabled="saving || index === 0" :title="t('videoAdaptation.moveUp')" :aria-label="t('videoAdaptation.moveUp')" @click="moveRule(index, -1)"><Icon name="arrowUp" size="sm" /></button><button class="p-2 disabled:opacity-30" :disabled="saving || index === selected.profiles.length - 1" :title="t('videoAdaptation.moveDown')" :aria-label="t('videoAdaptation.moveDown')" @click="moveRule(index, 1)"><Icon name="arrowDown" size="sm" /></button><button class="p-2 text-red-600 disabled:opacity-30" :disabled="saving || (selected.profiles.length === 1 && linked(selected.id).length > 0)" :title="t('videoAdaptation.deleteModel')" :aria-label="t('videoAdaptation.deleteModel')" @click="removeTarget = { kind: 'model', name: profile.model, sourceId: selected.id, index }"><Icon name="trash" size="sm" /></button></template></div></td></tr>
              <tr v-if="!filteredRules.length"><td colspan="5" class="py-10 text-center text-gray-500">{{ t(selected.profiles.length ? 'videoAdaptation.noMatches' : 'videoAdaptation.noModels') }}</td></tr></tbody>
            </table>
          </div>
        </div>
      </div>
    </section>
    <BaseDialog :show="previewOpen" :title="t('videoGateway.preview')" width="wide" @close="previewOpen=false"><VideoConversionPreview v-if="previewOpen && selected" :source="selected" /></BaseDialog>
    <BaseDialog :show="!!viewProfile" :title="t('videoAdaptation.viewSpecs')" @close="viewProfile = null">
      <dl v-if="viewProfile" class="grid grid-cols-[minmax(0,1fr)_minmax(0,2fr)] gap-x-4 gap-y-4 text-sm" data-testid="video-model-specs">
        <dt class="text-gray-500">{{ t('videoAdaptation.model') }}</dt><dd class="break-words font-medium">{{ viewProfile.model }}</dd>
        <dt class="text-gray-500">{{ t('videoAdaptation.default_resolution') }}</dt><dd>{{ viewProfile.default_resolution || t('videoAdaptation.inherit') }}</dd>
        <dt class="text-gray-500">{{ t('videoAdaptation.default_duration') }}</dt><dd>{{ viewProfile.default_duration || t('videoAdaptation.inherit') }}</dd>
        <dt class="text-gray-500">{{ t('videoAdaptation.aspect_ratios') }}</dt><dd class="break-words">{{ viewProfile.aspect_ratios?.join(' / ') || t('videoAdaptation.inherit') }}</dd>
        <dt class="text-gray-500">{{ t('videoAdaptation.fields') }}</dt><dd class="break-words">{{ viewProfile.fields == null ? t('videoAdaptation.inherit') : viewProfile.fields.length ? viewProfile.fields.map(f => t(`videoAdaptation.fieldNames.${f}`)).join(' / ') : t('videoAdaptation.none') }}</dd>
        <template v-for="key in mediaLimits" :key="key"><dt class="text-gray-500">{{ t(`videoAdaptation.${key}`) }}</dt><dd>{{ viewProfile[key] || t('videoAdaptation.inherit') }}</dd></template>
      </dl>
    </BaseDialog>
    <BaseDialog :show="!!sourceDraft" :title="t(sourceExists ? 'videoAdaptation.editSource' : 'videoAdaptation.addSource')" width="wide" :show-close-button="!saving" :close-on-escape="!saving" @close="sourceDraft = null">
      <form v-if="sourceDraft" class="space-y-4" @submit.prevent="saveSource">
        <label v-if="!sourceExists" class="block text-sm">{{ t('videoGateway.template') }}<select class="input mt-1" value="" @change="applyTemplate(($event.target as HTMLSelectElement).value)"><option value="">{{ t('videoGateway.custom') }}</option><option v-for="template in templates" :key="template.id" :value="template.id">{{ template.name }}</option></select></label>
        <label class="block text-sm">{{ t('videoAdaptation.sourceName') }}<input v-model="sourceDraft.name" class="input mt-1 w-full" maxlength="100" required /></label>
        <label class="block text-sm">{{ t('videoAdaptation.baseURL') }}<input v-model="sourceDraft.base_url" type="url" class="input mt-1 w-full" :disabled="sourceBound" required /></label>
        <label class="block text-sm">{{ t('videoAdaptation.protocol') }}<select v-model="sourceDraft.protocol" class="input mt-1 w-full" :disabled="sourceBound"><option v-for="p in videoProtocols" :key="p" :value="p">{{ t(`videoAdaptation.protocols.${p}`) }}</option></select></label>
        <label class="flex items-center gap-2 text-sm"><input v-model="sourceDraft.disabled" type="checkbox" />{{ t('videoGateway.disabled') }}</label>
        <VideoTransportForm v-if="sourceDraft.transport" v-model="sourceDraft.transport" />
        <button v-else-if="['openai_video','json_video'].includes(sourceDraft.protocol)" type="button" class="btn btn-secondary" @click="enableTransport">{{ t('videoGateway.configureTransport') }}</button>
        <p v-if="dialogError" role="alert" class="text-sm text-red-600">{{ dialogError }}</p>
        <div class="flex justify-end gap-2"><button type="button" class="btn btn-secondary" :disabled="saving" @click="sourceDraft = null">{{ t('videoAdaptation.cancel') }}</button><button class="btn btn-primary" :disabled="saving" type="submit">{{ t('videoAdaptation.save') }}</button></div>
      </form>
    </BaseDialog>
    <BaseDialog :show="!!ruleDraft" :title="t('videoAdaptation.editModel')" width="wide" :show-close-button="!saving" :close-on-escape="!saving" @close="ruleDraft = null">
      <form v-if="ruleDraft" class="space-y-4" @submit.prevent="saveRule">
        <label class="block text-sm">{{ t('videoAdaptation.copyFrom') }}<select class="input mt-1 w-full" value="" @change="copyRule(($event.target as HTMLSelectElement).value)"><option value="">{{ t('videoAdaptation.noCopy') }}</option><optgroup v-for="s in sources" :key="s.id" :label="s.name"><option v-for="(p, i) in s.profiles" :key="p.model" :value="`${s.id}:${i}`">{{ p.model }}</option></optgroup></select></label>
        <VideoCapabilityForm v-model="ruleDraft" v-model:seconds="seconds" v-model:ratios="ratios" :suggestions="modelSuggestions" />
        <div class="grid gap-3 sm:grid-cols-2"><label class="text-sm">{{ t('videoGateway.upstreamModel') }}<input v-model="ruleDraft.upstream_model" class="input mt-1" /></label><label class="text-sm">{{ t('videoGateway.family') }}<input v-model="ruleDraft.family" class="input mt-1" /></label><label class="text-sm sm:col-span-2">{{ t('videoGateway.description') }}<textarea v-model="ruleDraft.description" class="input mt-1" rows="2" maxlength="2000" /></label><label class="text-sm sm:col-span-2">{{ t('videoGateway.notes') }}<textarea v-model="ruleDraft.notes" class="input mt-1" rows="2" maxlength="4000" /></label><label class="inline-flex items-center gap-2 text-sm"><input v-model="ruleDraft.disabled" type="checkbox" />{{ t('videoGateway.disabled') }}</label></div>
        <details v-if="selected?.transport"><summary class="cursor-pointer text-sm">{{ t('videoGateway.modelRules') }}</summary><label class="my-3 flex items-center gap-2 text-sm"><input type="checkbox" :checked="ruleDraft.rules!=null" @change="ruleDraft.rules=($event.target as HTMLInputElement).checked ? cloneVideoValue(selected?.transport?.rules??[]) : undefined" />{{ t('videoGateway.overrideRules') }}</label><VideoRuleEditor v-if="ruleDraft.rules" v-model="ruleDraft.rules" /></details>
        <p class="text-xs text-gray-500">{{ t('videoAdaptation.appliedTo', { count: linked(ruleSourceId).length }) }}</p>
        <p v-if="dialogError" role="alert" class="text-sm text-red-600">{{ dialogError }}</p>
        <div class="flex justify-end gap-2 border-t border-gray-200 pt-4 dark:border-dark-700"><button type="button" class="btn btn-secondary" :disabled="saving" @click="ruleDraft = null">{{ t('videoAdaptation.cancel') }}</button><button type="submit" class="btn btn-primary" :disabled="saving">{{ t('videoAdaptation.save') }}</button></div>
      </form>
    </BaseDialog>
    <BaseDialog :show="importOpen" :title="t('videoAdaptation.import')" @close="importOpen = false">
      <form class="space-y-4" @submit.prevent="importRules"><label class="block text-sm">{{ t('videoAdaptation.importSource') }}<select v-model="importIdentity" class="input mt-1 w-full" required><option v-for="item in importable" :key="item.identity" :value="item.identity">{{ item.baseURL }} ({{ item.accounts.length }})</option></select></label><label class="block text-sm">{{ t('videoAdaptation.sourceName') }}<input v-model="importName" class="input mt-1 w-full" required maxlength="100" /></label><p v-if="dialogError" role="alert" class="text-sm text-red-600">{{ dialogError }}</p><button type="submit" class="btn btn-primary" :disabled="saving">{{ t('videoAdaptation.import') }}</button></form>
    </BaseDialog>
    <BaseDialog :show="!!removeTarget" :title="t('videoAdaptation.remove')" :show-close-button="!saving" @close="removeTarget = null"><p v-if="removeTarget" class="break-words text-sm">{{ t(removeTarget.kind === 'source' ? 'videoAdaptation.confirmSourceDelete' : 'videoAdaptation.confirmModelDelete', { name: removeTarget.name }) }}</p><p v-if="dialogError" role="alert" class="mt-3 text-sm text-red-600">{{ dialogError }}</p><div class="mt-5 flex justify-end gap-2"><button class="btn btn-secondary" :disabled="saving" @click="removeTarget = null">{{ t('videoAdaptation.cancel') }}</button><button class="btn btn-danger" :disabled="saving" @click="confirmRemove">{{ t('videoAdaptation.remove') }}</button></div></BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import VideoCapabilityForm from '@/components/admin/video/VideoCapabilityForm.vue'
import VideoPortalControls from '@/components/admin/video/VideoPortalControls.vue'
import VideoTransportForm from '@/components/admin/video/VideoTransportForm.vue'
import VideoRuleEditor from '@/components/admin/video/VideoRuleEditor.vue'
import VideoConversionPreview from '@/components/admin/video/VideoConversionPreview.vue'
import { videoAdaptationsAPI, type VideoAdaptationSource, type VideoAdaptationAccount, type VideoCapabilityProfile } from '@/api/admin/videoAdaptations'
import { cloneVideoValue, mergeVideoProfiles, newVideoSourceID, normalizeVideoCapability, videoProtocols, videoSourceIdentity } from '@/utils/videoAdaptations'
const { t, te } = useI18n()
const advanced = ref(false), viewProfile = ref<VideoCapabilityProfile | null>(null)
const templates=ref<VideoAdaptationSource[]>([]),previewOpen=ref(false)
const mediaLimits = ['min_reference_images', 'max_reference_images', 'reference_mode_min_images', 'max_reference_videos', 'max_reference_audio'] as const
const sources = ref<VideoAdaptationSource[]>([]), accounts = ref<VideoAdaptationAccount[]>([]), revision = ref('')
const loading = ref(true), saving = ref(false), error = ref(''), notice = ref(''), dialogError = ref('')
const selectedId = ref(''), query = ref(''), sourceDraft = ref<VideoAdaptationSource | null>(null)
const ruleDraft = ref<VideoCapabilityProfile | null>(null), ruleIndex = ref(-1), ruleSourceId = ref(''), seconds = ref(''), ratios = ref('')
const importOpen = ref(false), importIdentity = ref(''), importName = ref('')
const removeTarget = ref<{ kind: 'source' | 'model'; sourceId: string; name: string; index?: number } | null>(null)
const selected = computed(() => sources.value.find(s => s.id === selectedId.value))
const linked = (id: string) => accounts.value.filter(a => a.source_id === id)
const sourceExists = computed(() => sources.value.some(s => s.id === sourceDraft.value?.id))
const sourceBound = computed(() => !!sourceDraft.value && linked(sourceDraft.value.id).length > 0)
const filteredRules = computed(() => (selected.value?.profiles ?? []).map((profile, index) => ({ profile, index })).filter(({ profile }) => profile.model.toLowerCase().includes(query.value.toLowerCase())))
const modelSuggestions = computed(() => [...new Set(accounts.value.filter(a => selected.value && a.base_url.replace(/\/+$/, '') === selected.value.base_url.replace(/\/+$/, '') && a.protocol === selected.value.protocol).flatMap(a => a.models))].sort())
const importable = computed(() => {
  const grouped = new Map<string, { identity: string; baseURL: string; protocol: string; accounts: VideoAdaptationAccount[] }>()
  for (const account of accounts.value) {
    if (!account.profiles?.length) continue
    const identity = videoSourceIdentity(account.base_url, account.protocol)
    if (sources.value.some(s => videoSourceIdentity(s.base_url, s.protocol) === identity)) continue
    const item = grouped.get(identity) ?? { identity, baseURL: account.base_url, protocol: account.protocol, accounts: [] }
    item.accounts.push(account); grouped.set(identity, item)
  }
  return [...grouped.values()]
})
const message = (e: unknown) => {
  const v = e as { reason?: string; status?: number; message?: string }
  if (v.status === 409 || v.reason === 'VIDEO_ADAPTATION_CONFLICT') return t('videoAdaptation.conflict')
  if (v.reason === 'VIDEO_SOURCE_IN_USE') return t('videoAdaptation.boundDelete')
  return v.message && te(`videoAdaptation.${v.message}`) ? t(`videoAdaptation.${v.message}`) : v.message || t('videoAdaptation.saveFailed')
}
async function load() {
  loading.value = true; error.value = ''; notice.value = ''
  try { const data = await videoAdaptationsAPI.get(true); sources.value = data.sources; accounts.value = data.accounts ?? []; revision.value = data.revision; if (!selected.value) selectedId.value = sources.value[0]?.id ?? '' }
  catch (e) { error.value = message(e) }
  finally { loading.value = false }
}
async function persist(next: VideoAdaptationSource[]) {
  saving.value = true; dialogError.value = ''; error.value = ''; notice.value = ''
  try { const data = await videoAdaptationsAPI.save({ sources: next, revision: revision.value }); sources.value = data.sources; revision.value = data.revision; notice.value = t('videoAdaptation.saved'); return true }
  catch (e) { dialogError.value = message(e); error.value = message(e); return false }
  finally { saving.value = false }
}
function editSource(source?: VideoAdaptationSource) {
  dialogError.value = ''; sourceDraft.value = source ? cloneVideoValue(source) : { id: newVideoSourceID(), name: '', base_url: '', protocol: 'openai_video', profiles: [] }
}
function applyTemplate(id:string){const template=templates.value.find(v=>v.id===id);if(!template)return;sourceDraft.value={...cloneVideoValue(template),id:newVideoSourceID()}}
function enableTransport(){const template=templates.value[0];if(sourceDraft.value && template?.transport)sourceDraft.value.transport=cloneVideoValue(template.transport)}
async function saveSource() {
  if (!sourceDraft.value) return
  try {
    const draft = cloneVideoValue(sourceDraft.value); draft.name = draft.name.trim(); draft.base_url = draft.base_url.trim().replace(/\/+$/, '')
    if (!draft.name || !draft.base_url) throw new Error('sourceRequired')
    videoSourceIdentity(draft.base_url, draft.protocol)
    const next = sources.value.filter(s => s.id !== draft.id).concat(draft)
    if (await persist(next)) { selectedId.value = draft.id; sourceDraft.value = null }
  } catch (e) { dialogError.value = message(e) }
}
function fillRule(profile: VideoCapabilityProfile) {
  ruleDraft.value = { ...cloneVideoValue(profile), fields: profile.fields ?? null, resolutions: [...(profile.resolutions ?? [])], modes: [...(profile.modes ?? [])], default_resolution: profile.default_resolution ?? '', geometry_encoding: profile.geometry_encoding ?? '', frame_encoding: profile.frame_encoding ?? '' }
  seconds.value = profile.durations?.join(', ') ?? ''; ratios.value = profile.aspect_ratios?.join(', ') ?? ''
}
function editRule(index = -1) {
  if (!selected.value) return
  ruleIndex.value = index; ruleSourceId.value = selected.value.id; dialogError.value = ''
  fillRule(index < 0 ? { model: '', fields: null } : selected.value.profiles[index]!)
}
function copyRule(value: string) {
  const [id, index] = value.split(':'); const profile = sources.value.find(s => s.id === id)?.profiles[Number(index)]
  if (profile && ruleDraft.value) fillRule({ ...profile, model: ruleDraft.value.model })
}
async function saveRule() {
  if (!ruleDraft.value) return
  try {
    const profile = normalizeVideoCapability(ruleDraft.value, seconds.value, ratios.value)
    const next = cloneVideoValue(sources.value), source = next.find(s => s.id === ruleSourceId.value)!
    if (source.profiles.some((p, i) => p.model === profile.model && i !== ruleIndex.value)) throw new Error('duplicateModel')
    if (ruleIndex.value < 0) source.profiles.push(profile); else source.profiles[ruleIndex.value] = profile
    if (await persist(next)) ruleDraft.value = null
  } catch (e) { dialogError.value = message(e) }
}
async function moveRule(index: number, direction: number) {
  const next = cloneVideoValue(sources.value), source = next.find(s => s.id === selectedId.value)!
  const a = source.profiles[index]!, b = source.profiles[index + direction]!
  source.profiles[index] = b; source.profiles[index + direction] = a; await persist(next)
}
function openImport() {
  dialogError.value = ''; importIdentity.value = importable.value[0]?.identity ?? ''; importName.value = ''; importOpen.value = true
}
async function importRules() {
  try {
    const item = importable.value.find(v => v.identity === importIdentity.value)
    if (!item || !importName.value.trim()) throw new Error('sourceRequired')
    const source: VideoAdaptationSource = { id: newVideoSourceID(), name: importName.value.trim(), base_url: item.baseURL, protocol: item.protocol, profiles: mergeVideoProfiles(item.accounts) }
    if (await persist([...sources.value, source])) { selectedId.value = source.id; importOpen.value = false }
  } catch (e) { dialogError.value = message(e) }
}
async function confirmRemove() {
  const target = removeTarget.value
  if (!target) return
  let next = cloneVideoValue(sources.value)
  if (target.kind === 'source') next = next.filter(s => s.id !== target.sourceId)
  else next.find(s => s.id === target.sourceId)!.profiles.splice(target.index!, 1)
  if (await persist(next)) { removeTarget.value = null; if (!selected.value) selectedId.value = next[0]?.id ?? '' }
}
onMounted(load)
onMounted(async()=>{try{templates.value=await videoAdaptationsAPI.templates()}catch(e){error.value=message(e)}})
</script>
<style scoped>
th, td { padding: 0.75rem 0.625rem; vertical-align: top; }
th { font-weight: 500; font-size: 0.75rem; }
</style>
