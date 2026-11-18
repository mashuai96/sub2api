<template>
  <HelpPageLayout>
    <div class="space-y-5" data-testid="channel-overview">
      <div class="flex flex-wrap items-end justify-between gap-3 border-b border-gray-200 pb-4 dark:border-dark-700">
        <div><h2 class="text-xl font-semibold">{{ t('nav.channelStatus') }}</h2><p class="mt-1 text-sm text-gray-500">{{ t('channelHelp.statusIntro') }}</p></div>
        <div class="flex items-center gap-2">
          <div class="flex rounded-md border border-gray-200 p-0.5 dark:border-dark-600" :aria-label="t('channelHelp.window')"><button v-for="period in ['1h','24h'] as const" :key="period" :aria-pressed="window === period" class="rounded px-3 py-1 text-sm" :class="window === period ? 'bg-primary-50 font-medium text-primary-700 dark:bg-primary-900/40 dark:text-primary-300' : 'text-gray-500'" @click="window = period">{{ t(`channelHelp.${period}`) }}</button></div>
          <button class="btn-ghost btn-icon" :disabled="loading" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="load"><Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" /></button>
        </div>
      </div>
      <div class="flex flex-wrap items-center justify-between gap-3"><input v-model="search" type="search" class="input max-w-sm" :placeholder="t('channelHelp.searchStatus')" :aria-label="t('channelHelp.searchStatus')" /><span v-if="data" class="text-xs text-gray-500">{{ t('channelHelp.updated') }} {{ date(data.generated_at) }} · {{ t('channelHelp.refreshNote') }}</span></div>
      <p v-if="error" role="alert" class="rounded-md border border-red-200 bg-red-50 p-3 text-sm text-red-700 dark:border-red-900 dark:bg-red-900/10 dark:text-red-300">{{ t('channelHelp.loadError') }}</p>
      <p v-else-if="loading && !data" role="status" class="py-12 text-center text-sm text-gray-500">{{ t('common.loading') }}</p>
      <p v-else-if="!groups.length" class="py-12 text-center text-sm text-gray-500">{{ t('channelHelp.empty') }}</p>
      <div v-else class="space-y-4">
        <section v-for="group in groups" :key="group.id" class="overflow-hidden rounded-lg border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-900" data-testid="status-group">
          <div class="flex flex-wrap items-start justify-between gap-3 px-4 pt-4"><h3 class="min-w-0 break-words text-base font-semibold">{{ group.name }}</h3><span class="status-label" :class="group.state"><span class="status-dot" />{{ t(`channelHelp.states.${group.state}`) }}</span></div>
          <dl class="grid grid-cols-2 gap-4 px-4 py-4 sm:grid-cols-5"><div v-for="metric in ['success','duration','completed','failed','pending'] as const" :key="metric"><dt class="text-xs text-gray-500">{{ t(`channelHelp.${metric}`) }}</dt><dd class="mt-1 text-lg font-semibold tabular-nums">{{ metric === 'success' ? percent(group.success_rate) : metric === 'duration' ? seconds(group.average_seconds) : group[metric] }}</dd></div></dl>
          <div class="px-4 pb-4"><div class="grid grid-cols-12 gap-1" :aria-label="t('channelHelp.timeline')"><span v-for="(cell, i) in group.timeline" :key="i" class="status-cell h-5 rounded-sm" :class="cell.state" tabindex="0" :title="cellTitle(cell, i)" :aria-label="cellTitle(cell, i)" /></div><div class="mt-1 flex justify-between text-xs text-gray-500"><span>{{ date(data!.window_start) }}</span><span>{{ t('channelHelp.slot', { minutes: data!.slot_minutes }) }}</span><span>{{ t('channelHelp.now') }}</span></div></div>
          <details :open="groups.length === 1" class="border-t border-gray-100 dark:border-dark-700"><summary class="cursor-pointer px-4 py-3 text-sm font-medium">{{ t('channelHelp.modelDetails', { count: group.models.length }) }}</summary><div class="overflow-x-auto"><table class="w-full min-w-[540px] text-left text-sm"><thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-800"><tr><th class="px-4 py-2">{{ t('videoGuide.model') }}</th><th>{{ t('channelHelp.state') }}</th><th>{{ t('channelHelp.success') }}</th><th class="pr-4">{{ t('channelHelp.duration') }}</th></tr></thead><tbody><tr v-for="model in group.models" :key="model.name" class="border-t border-gray-100 dark:border-dark-800"><td class="max-w-72 break-words px-4 py-3"><RouterLink :to="{ path: '/video-docs', query: { ...route.query, model: model.name, group: group.id } }" class="text-primary-700 hover:underline dark:text-primary-300">{{ model.name }}</RouterLink></td><td><span class="status-label" :class="model.state"><span class="status-dot" />{{ t(`channelHelp.states.${model.state}`) }}</span></td><td class="tabular-nums">{{ percent(model.success_rate) }}</td><td class="pr-4 tabular-nums">{{ seconds(model.average_seconds) }}</td></tr></tbody></table></div></details>
        </section>
      </div>
      <div class="flex flex-wrap gap-x-4 gap-y-2 text-xs text-gray-500"><span v-for="state in states" :key="state" class="status-label" :class="state"><span class="status-dot" />{{ t(`channelHelp.states.${state}`) }}</span></div>
      <p class="border-t border-gray-200 pt-4 text-xs leading-6 text-gray-500 dark:border-dark-700">{{ t('channelHelp.method') }}</p>
    </div>
  </HelpPageLayout>
</template>
<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import Icon from '@/components/icons/Icon.vue'
import HelpPageLayout from '@/components/modelPlaza/HelpPageLayout.vue'
import { getPlazaStatus, type PlazaStatus, type StatusMetrics, type ChannelState } from '@/api/plazaStatus'
const { t, locale } = useI18n(), route = useRoute(), auth = useAuthStore()
const window = ref<'1h' | '24h'>('1h'), search = ref(''), data = ref<PlazaStatus | null>(null), error = ref(false), loading = ref(false)
const states: ChannelState[] = ['operational','degraded','failures','insufficient','unknown']
const groups = computed(() => { const q = search.value.trim().toLowerCase(); return (data.value?.groups ?? []).map(g => ({ ...g, models: g.name.toLowerCase().includes(q) ? g.models : g.models.filter(m => m.name.toLowerCase().includes(q)) })).filter(g => g.models.length) })
const percent = (n: number | null) => n == null ? '—' : n.toFixed(1) + '%'
const seconds = (n: number | null) => n == null ? '—' : n.toFixed(1) + 's'
const date = (v: string) => new Date(v).toLocaleString(locale.value, { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
function cellTitle(cell: StatusMetrics, i: number) { const start = new Date(Date.parse(data.value!.window_start) + i * data.value!.slot_minutes * 60000).toISOString(); return `${date(start)} · ${t(`channelHelp.states.${cell.state}`)} · ${t('channelHelp.completed')}: ${cell.completed} · ${t('channelHelp.failed')}: ${cell.failed} · ${t('channelHelp.pending')}: ${cell.pending}` }
let controller: AbortController | undefined, timer: ReturnType<typeof setInterval> | undefined
async function load() { controller?.abort(); const request = new AbortController(); controller = request; loading.value = true; error.value = false; try { const result = await getPlazaStatus(window.value, request.signal); if (!request.signal.aborted) data.value = result } catch { if (!request.signal.aborted) { data.value = null; error.value = true } } finally { if (!request.signal.aborted) loading.value = false } }
function visibleRefresh() { if (!document.hidden) void load() }
watch(window, () => { data.value = null; void load() })
watch(() => auth.user?.id, () => { data.value = null; controller?.abort(); void load() })
onMounted(() => { void load(); timer = setInterval(visibleRefresh, 60000); document.addEventListener('visibilitychange', visibleRefresh) })
onBeforeUnmount(() => { controller?.abort(); clearInterval(timer); document.removeEventListener('visibilitychange', visibleRefresh) })
</script>
<style scoped>
.status-label { @apply inline-flex items-center gap-1.5 whitespace-nowrap text-xs; }
.status-dot { @apply inline-block h-2 w-2 shrink-0 rounded-full bg-current; }
.operational { @apply text-emerald-700 dark:text-emerald-400; }
.degraded { @apply text-amber-700 dark:text-amber-400; }
.failures { @apply text-red-600 dark:text-red-400; }
.unknown,.insufficient { @apply text-gray-500 dark:text-dark-400; }
.status-cell.operational { @apply bg-emerald-500; }
.status-cell.degraded { @apply bg-amber-400; }
.status-cell.failures { @apply bg-red-500; }
.status-cell.unknown { @apply bg-gray-200 dark:bg-dark-700; }
.status-cell.insufficient { @apply bg-gray-400 dark:bg-dark-500; }
</style>
