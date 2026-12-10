<template>
  <AppLayout>
    <div class="min-w-0 space-y-6 text-base">
      <header class="flex flex-wrap items-start justify-between gap-4">
        <div><h1 class="text-2xl font-semibold">{{ t('upstreamContract.title') }}</h1><p class="mt-2 text-gray-500">{{ t('upstreamContract.description') }}</p></div>
        <div class="rounded-xl border border-gray-200 px-4 py-2 dark:border-dark-700"><span class="text-sm text-gray-500">{{ t('upstreamContract.appliedScope') }}</span><p class="mt-1 font-medium" data-testid="active-scope">{{ scopeLabel }}</p></div>
      </header>
      <SmartOpsNav />
      <nav class="flex gap-2 border-b border-gray-200 pb-3 dark:border-dark-700" :aria-label="t('upstreamContract.title')">
        <button v-for="name in ['monitor', 'settings'] as const" :key="name" class="btn" :class="tab === name ? 'btn-primary' : 'btn-secondary'" :aria-pressed="tab === name" @click="tab = name">{{ t(`upstreamContract.${name}`) }}</button>
      </nav>
      <div v-if="configError" role="alert" class="rounded-xl bg-red-50 p-4 text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ t('upstreamContract.loadFailed') }} <button class="underline" @click="loadSettings">{{ t('upstreamContract.retry') }}</button></div>
      <p v-if="notice" role="status" class="rounded-xl bg-emerald-50 p-4 text-emerald-800 dark:bg-emerald-950/30 dark:text-emerald-300">{{ notice }}</p>
      <section v-show="tab === 'settings'" class="card space-y-6 p-5 sm:p-6">
        <div class="rounded-xl bg-gray-50 p-4 leading-relaxed text-gray-600 dark:bg-dark-800 dark:text-gray-300">{{ t('upstreamContract.boundary') }}</div>
        <form @submit.prevent="save">
          <fieldset :disabled="!ready || saving" class="space-y-6 disabled:opacity-60">
            <label class="flex items-center gap-3 font-medium"><input v-model="draft.enabled" data-testid="enabled" type="checkbox" class="h-5 w-5" />{{ t('upstreamContract.enabled') }}</label>
            <div class="grid gap-6 lg:grid-cols-[minmax(0,1.35fr)_minmax(260px,1fr)]">
              <div class="min-w-0 space-y-4">
                <label class="block font-medium">{{ t('upstreamContract.scope') }}<select v-model="draft.scope" data-testid="scope" class="input mt-2 w-full"><option value="all">{{ t('upstreamContract.all') }}</option><option value="selected">{{ t('upstreamContract.selected') }}</option></select></label>
                <p class="text-sm leading-relaxed text-gray-500">{{ t('upstreamContract.scopeHelp') }}</p>
                <div v-if="draft.scope === 'selected'" class="space-y-3">
                  <input v-model="search" data-testid="group-search" class="input w-full" :placeholder="t('upstreamContract.search')" :aria-label="t('upstreamContract.search')" />
                  <div class="flex flex-wrap items-center gap-3 text-sm"><button type="button" class="text-primary-600 hover:underline" @click="selectFiltered(true)">{{ t('upstreamContract.selectFiltered') }}</button><button type="button" class="text-gray-500 hover:underline" @click="selectFiltered(false)">{{ t('upstreamContract.clearFiltered') }}</button><span class="ml-auto">{{ t('upstreamContract.chosen', { count: draft.group_ids.length }) }}</span></div>
                  <div class="max-h-80 space-y-1 overflow-y-auto rounded-xl border border-gray-200 p-2 dark:border-dark-700">
                    <label v-for="group in filteredGroups" :key="group.id" class="flex cursor-pointer items-center gap-3 rounded-lg p-3 hover:bg-gray-50 dark:hover:bg-dark-800"><input v-model="draft.group_ids" :value="group.id" type="checkbox" class="h-4 w-4 shrink-0" :data-group-id="group.id" /><span class="min-w-0 break-words">{{ group.name }} <span class="text-sm text-gray-400">#{{ group.id }} · {{ group.platform }}</span><span v-if="group.status !== 'active'" class="ml-2 text-sm text-amber-600">{{ t('upstreamContract.inactive') }}</span></span></label>
                    <p v-if="!filteredGroups.length" class="p-4 text-gray-500">{{ t('upstreamContract.noGroups') }}</p>
                  </div>
                  <label v-for="id in missingGroups" :key="id" class="flex items-center gap-2 text-amber-700"><input v-model="draft.group_ids" :value="id" type="checkbox" />#{{ id }} · {{ t('upstreamContract.missing') }}</label>
                </div>
              </div>
              <div class="space-y-4">
                <label class="block rounded-xl border border-gray-200 p-4 dark:border-dark-700"><span class="flex items-center gap-3 font-medium"><input v-model="draft.guidance" type="checkbox" class="h-5 w-5" />{{ t('upstreamContract.guidance') }}</span><span class="mt-3 block text-sm leading-relaxed text-gray-500">{{ t('upstreamContract.guidanceHelp') }}</span></label>
                <label class="block rounded-xl border border-gray-200 p-4 dark:border-dark-700"><span class="flex items-center gap-3 font-medium"><input v-model="draft.monitor" type="checkbox" class="h-5 w-5" />{{ t('upstreamContract.collection') }}</span><span class="mt-3 block text-sm leading-relaxed text-gray-500">{{ t('upstreamContract.collectionHelp') }}</span></label>
              </div>
            </div>
            <p v-if="saveError" role="alert" class="text-red-600">{{ saveError }}</p>
            <div class="flex flex-wrap items-center gap-4 border-t border-gray-200 pt-5 dark:border-dark-700"><button class="btn btn-primary" data-testid="save" :disabled="!dirty || !ready || saving">{{ t(saving ? 'upstreamContract.saving' : 'upstreamContract.save') }}</button><span v-if="dirty" class="text-sm text-amber-600">{{ t('upstreamContract.unsaved') }}</span></div>
          </fieldset>
        </form>
      </section>
      <section v-show="tab === 'monitor'" class="min-w-0 space-y-5">
        <div class="card flex flex-wrap items-end gap-3 p-4">
          <select v-model.number="hours" class="input max-w-full sm:max-w-48" :aria-label="t('upstreamContract.time')" @change="restart"><option :value="1">{{ t('upstreamContract.hours1') }}</option><option :value="24">{{ t('upstreamContract.hours24') }}</option><option :value="168">{{ t('upstreamContract.days7') }}</option></select>
          <select v-model.number="groupFilter" class="input max-w-full sm:max-w-80" :aria-label="t('upstreamContract.group')" @change="restart"><option :value="0">{{ t('upstreamContract.allGroups') }}</option><option v-for="group in groups" :key="group.id" :value="group.id">{{ group.name }} #{{ group.id }}</option></select>
          <select v-model="kind" class="input max-w-full sm:max-w-48" :aria-label="t('upstreamContract.kind')" @change="restart"><option value="">{{ t('upstreamContract.allEvents') }}</option><option v-for="value in kinds" :key="value" :value="value">{{ t(`upstreamContract.${value}`) }}</option></select>
          <button class="btn btn-secondary" :disabled="loading" @click="restart">{{ t(loading ? 'upstreamContract.refreshing' : 'upstreamContract.refresh') }}</button><label class="flex items-center gap-2 py-2 text-sm"><input v-model="autoRefresh" type="checkbox" />{{ t('upstreamContract.autoRefresh') }}</label>
        </div>
        <div class="grid grid-cols-2 gap-4 xl:grid-cols-4"><div v-for="key in ['total', ...kinds]" :key="key" class="card p-5"><p class="text-sm text-gray-500">{{ t(`upstreamContract.${key}`) }}</p><p class="mt-3 text-3xl font-semibold tabular-nums">{{ metric(key) }}</p></div></div>
        <p class="text-sm leading-relaxed text-gray-500">{{ t('upstreamContract.historyNote') }} {{ t('upstreamContract.scopeNote') }}</p>
        <div v-if="events && collectionIssues" role="alert" class="rounded-xl bg-amber-50 p-4 text-amber-800 dark:bg-amber-950/30 dark:text-amber-300">{{ t('upstreamContract.collectionWarning', { failed: events.health.write_failures, dropped: events.health.dropped, oversized: events.health.oversized_payloads }) }}</div>
        <div v-if="events && !events.health.settings_available" role="alert" class="text-amber-700">{{ t('upstreamContract.settingsWarning') }}</div>
        <div v-if="eventsError" role="alert" class="card p-6 text-red-600">{{ t('upstreamContract.loadFailed') }} <button class="underline" @click="loadEvents">{{ t('upstreamContract.retry') }}</button></div>
        <div v-if="events?.reasons.length" class="flex flex-wrap items-center gap-2"><span class="mr-2 text-sm text-gray-500">{{ t('upstreamContract.reasons') }}</span><span v-for="reason in events.reasons" :key="reason.key" class="rounded-full border border-gray-200 px-3 py-1 text-sm dark:border-dark-700">{{ reason.key }} <strong class="ml-2">{{ reason.count }}</strong></span></div>
        <div class="card min-w-0 overflow-hidden">
          <div class="overflow-x-auto"><table class="w-full min-w-[1100px] text-left text-sm"><thead class="bg-gray-50 text-gray-500 dark:bg-dark-800"><tr><th v-for="key in ['time', 'group', 'account', 'model', 'kind', 'reason', 'status', 'request']" :key="key" class="whitespace-nowrap px-4 py-3 font-medium">{{ t(`upstreamContract.${key}`) }}</th></tr></thead><tbody class="divide-y divide-gray-100 dark:divide-dark-700">
            <tr v-for="event in events?.items || []" :key="event.id"><td class="whitespace-nowrap px-4 py-4">{{ new Date(event.created_at).toLocaleString() }}</td><td class="max-w-48 px-4 py-4"><div class="break-words font-medium">{{ event.group_name || `#${event.group_id}` }}</div><span class="text-xs text-gray-400">#{{ event.group_id }}</span></td><td class="px-4 py-4">{{ event.account_id ? `#${event.account_id}` : '—' }}</td><td class="max-w-52 break-all px-4 py-4"><div>{{ event.model || '—' }}</div><div class="mt-1 text-xs text-gray-500">{{ event.protocol }}{{ event.streaming ? ` · ${t('upstreamContract.stream')}` : '' }}</div></td><td class="whitespace-nowrap px-4 py-4"><span class="rounded-full px-2.5 py-1" :class="event.kind === 'probe' ? 'bg-sky-50 text-sky-700 dark:bg-sky-950 dark:text-sky-300' : 'bg-amber-50 text-amber-700 dark:bg-amber-950 dark:text-amber-300'">{{ t(`upstreamContract.${event.kind}`) }}</span></td><td class="px-4 py-4"><code class="break-all">{{ event.reason }}</code><p class="mt-1 min-w-36 text-xs text-gray-500">{{ t(`upstreamContract.actions.${action(event.reason)}`) }}</p></td><td class="px-4 py-4 tabular-nums">{{ event.http_status }}</td><td class="max-w-64 px-4 py-4"><code class="block break-all text-xs">{{ event.request_id }}</code><button class="mt-1 text-primary-600" @click="copy(event.request_id)">{{ t('upstreamContract.copy') }}</button></td></tr>
          </tbody></table></div>
          <div v-if="!loading && !eventsError && events?.items.length === 0" class="p-12 text-center"><p class="font-medium">{{ t('upstreamContract.noEvents') }}</p><p class="mt-2 text-sm text-gray-500">{{ t('upstreamContract.noEventsHint') }}</p></div>
          <div class="flex flex-wrap items-center justify-between gap-3 border-t border-gray-200 p-4 text-sm dark:border-dark-700"><span>{{ t('upstreamContract.pagination', { page, total: events?.total ?? '—' }) }}</span><div class="flex gap-2"><button class="btn btn-secondary" :disabled="loading || page <= 1" @click="changePage(-1)">{{ t('upstreamContract.previous') }}</button><button class="btn btn-secondary" :disabled="loading || !events || page * 20 >= events.total" @click="changePage(1)">{{ t('upstreamContract.next') }}</button></div></div>
        </div>
        <p class="text-sm text-gray-500">{{ t('upstreamContract.streamNote') }}</p>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import SmartOpsNav from '@/components/admin/operations/SmartOpsNav.vue'
import { getAllIncludingInactive } from '@/api/admin/groups'
import { upstreamContractAPI, type UpstreamResponsePolicy, type ContractEvents } from '@/api/admin/upstreamContract'
import type { AdminGroup } from '@/types'

const { t } = useI18n()
const tab = ref<'monitor' | 'settings'>('monitor'), groups = ref<AdminGroup[]>([]), search = ref('')
const initial: UpstreamResponsePolicy = { enabled: true, scope: 'all', group_ids: [], guidance: true, monitor: true }
const draft = ref<UpstreamResponsePolicy>({ ...initial }), saved = ref<UpstreamResponsePolicy | null>(null)
const ready = ref(false), configError = ref(false), saving = ref(false), saveError = ref(''), notice = ref('')
const kinds = ['rejection', 'refusal', 'probe']
const events = ref<ContractEvents | null>(null), eventsError = ref(false), loading = ref(false)
const hours = ref(24), groupFilter = ref(0), kind = ref(''), page = ref(1), autoRefresh = ref(false)
let controller: AbortController | null = null, generation = 0, timer: ReturnType<typeof setInterval> | undefined
let windowEnd = new Date()
const dirty = computed(() => saved.value !== null && JSON.stringify(draft.value) !== JSON.stringify(saved.value))
const filteredGroups = computed(() => groups.value.filter(group => `${group.name} ${group.id}`.toLowerCase().includes(search.value.trim().toLowerCase())))
const missingGroups = computed(() => draft.value.group_ids.filter(id => !groups.value.some(group => group.id === id)))
const scopeLabel = computed(() => !saved.value ? '—' : !saved.value.enabled ? t('upstreamContract.disabled') : saved.value.scope === 'all' ? t('upstreamContract.all') : saved.value.group_ids.map(id => groups.value.find(g => g.id === id)?.name || `#${id}`).join('、'))
const collectionIssues = computed(() => !!events.value && (events.value.health.write_failures + events.value.health.dropped + events.value.health.oversized_payloads > 0))
function selectFiltered(select: boolean) { const ids = new Set(filteredGroups.value.map(g => g.id)); draft.value.group_ids = select ? [...new Set([...draft.value.group_ids, ...ids])].sort((a, b) => a - b) : draft.value.group_ids.filter(id => !ids.has(id)) }
async function loadSettings() {
  ready.value = false; configError.value = false
  try { const [config, list] = await Promise.all([upstreamContractAPI.settings(), getAllIncludingInactive()]); groups.value = list; saved.value = structuredClone(config); draft.value = structuredClone(config); ready.value = true } catch { configError.value = true }
}
async function save() {
  if (!ready.value || saving.value) return
  saveError.value = ''; notice.value = ''
  if (draft.value.enabled && draft.value.scope === 'selected' && !draft.value.group_ids.length) { saveError.value = t('upstreamContract.emptySelection'); return }
  saving.value = true
  try { const config = await upstreamContractAPI.save(JSON.parse(JSON.stringify(draft.value))); saved.value = structuredClone(config); draft.value = structuredClone(config); notice.value = t('upstreamContract.saved') } catch { saveError.value = t('upstreamContract.saveFailed') } finally { saving.value = false }
}
async function loadEvents() {
  controller?.abort(); controller = new AbortController(); const ticket = ++generation; loading.value = true; eventsError.value = false
  try {
    const data = await upstreamContractAPI.events({ start: new Date(windowEnd.getTime() - hours.value * 3600000).toISOString(), end: windowEnd.toISOString(), ...(groupFilter.value ? { group_id: groupFilter.value } : {}), ...(kind.value ? { kind: kind.value } : {}), page: page.value, page_size: 20 }, controller.signal)
    if (ticket === generation) events.value = data
  } catch { if (ticket === generation) { events.value = null; eventsError.value = true } } finally { if (ticket === generation) loading.value = false }
}
function restart() { page.value = 1; windowEnd = new Date(); events.value = null; void loadEvents() }
function changePage(delta: number) { page.value += delta; void loadEvents() }
function metric(key: string) { return !events.value ? '—' : (key === 'total' ? events.value.total : events.value.summary.find(item => item.key === key)?.count || 0).toLocaleString() }
function action(reason: string) { return ({ content_blocked: 'revise_input', content_blacklisted: 'revise_input', conversation_blocked: 'repair_conversation', conversation_context_error: 'repair_conversation', cc_attribution_missing: 'check_forwarding', cc_request_modified: 'check_forwarding', cc_not_claude_code: 'use_claude_code', cc_only_endpoint: 'use_messages_endpoint', audit_unavailable: 'wait_then_retry', probe_blocked: 'send_business_request', probe_guard: 'send_business_request', refusal: 'revise_input', content_filter: 'revise_input' } as Record<string, string>)[reason] || 'review_upstream_reason' }
async function copy(value: string) { try { await navigator.clipboard.writeText(value); notice.value = t('upstreamContract.copied') } catch { notice.value = t('upstreamContract.copyFailed') } }
onMounted(() => { void loadSettings(); void loadEvents(); timer = setInterval(() => { if (autoRefresh.value && tab.value === 'monitor' && !document.hidden && !loading.value) restart() }, 30000) })
onUnmounted(() => { generation++; controller?.abort(); if (timer) clearInterval(timer) })
</script>
