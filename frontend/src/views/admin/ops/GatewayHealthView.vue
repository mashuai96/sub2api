<template>
  <AppLayout>
    <div class="space-y-5 pb-10 text-gray-900 dark:text-dark-100">
      <header class="flex flex-wrap items-end justify-between gap-4">
        <div>
          <RouterLink to="/admin/ops" class="text-sm text-teal-700 hover:underline dark:text-teal-300">← {{ label('back') }}</RouterLink>
          <h1 class="mt-2 text-2xl font-semibold tracking-tight">{{ label('title') }}</h1>
        </div>
        <div class="flex items-center gap-3">
          <div class="inline-flex rounded-xl bg-gray-100 p-1 dark:bg-dark-800">
            <button v-for="h in [1,6,24]" :key="h" type="button" :aria-pressed="hours === h"
              class="rounded-lg px-3 py-2 text-sm font-medium"
              :class="hours === h ? 'bg-white text-teal-700 shadow-sm dark:bg-dark-700 dark:text-teal-300' : ''"
              @click="load(h)">{{ h }} {{ label('hours') }}</button>
          </div>
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="load(hours)">{{ label(busy ? 'wait' : 'refresh') }}</button>
        </div>
      </header>

      <p v-if="failed" role="alert" class="card p-5 text-amber-700 dark:text-amber-300">{{ label('loadError') }}</p>
      <div v-else-if="!data" class="card p-8 text-center" aria-live="polite">{{ label('wait') }}</div>
      <template v-else>
        <section class="card overflow-hidden">
          <div class="flex flex-wrap justify-between gap-2 border-b border-gray-100 px-5 py-4 text-sm text-gray-500 dark:border-dark-700 dark:text-dark-300">
            <span>{{ label('sample') }}</span>
            <span>{{ when(data.from) }} – {{ when(data.to) }}</span>
            <strong v-if="data.history.truncated" class="text-amber-600">{{ label('cut') }}</strong>
          </div>
          <div class="grid grid-cols-2 gap-px bg-gray-100 md:grid-cols-4 xl:grid-cols-5 dark:bg-dark-700">
            <div v-for="metric in metrics" :key="metric.key" class="bg-white px-5 py-4 dark:bg-dark-800">
              <div class="text-sm text-gray-500 dark:text-dark-300">{{ label(metric.key) }}</div>
              <strong class="mt-1 block text-2xl tabular-nums" :class="metric.color">{{ format(metric.value) }}</strong>
            </div>
          </div>
        </section>
        <section class="card overflow-hidden">
          <div class="flex flex-wrap items-center justify-between gap-3 p-5">
            <h2 class="text-lg font-semibold">{{ label('routes') }}</h2>
            <input v-model.trim="filter" class="input w-full sm:max-w-sm" type="search" :aria-label="label('search')" :placeholder="label('search')" />
          </div>
          <div class="overflow-x-auto">
            <table class="health-table">
              <thead><tr>
                <th v-for="key in routeColumns" :key="key">{{ key === 'key_id' ? 'Key ID' : label(key) }}</th>
              </tr></thead>
              <tbody>
                <tr v-for="r in rows" :key="[r.group_id,r.account_id,r.key_id,r.model,r.outcome,r.reason].join('|')">
                  <td>{{ r.group_id || '—' }}</td><td>{{ r.account_id || '—' }}</td><td>{{ r.key_id || '—' }}</td>
                  <td class="font-medium">{{ r.model }}</td><td><span :class="tone(r.outcome)">{{ label(r.outcome) }}</span></td>
                  <td>{{ label(r.reason) }}</td><td class="font-semibold">{{ format(r.events) }}</td>
                  <td>{{ format(r.monitor) }}</td><td>{{ when(r.last_at) }}</td>
                </tr>
                <tr v-if="!rows.length"><td :colspan="routeColumns.length">{{ label('empty') }}</td></tr>
              </tbody>
            </table>
          </div>
        </section>
        <section class="card overflow-hidden">
          <div class="space-y-1 p-5">
            <h2 class="text-lg font-semibold">{{ label('pending') }} · {{ data.history.pending.length }}</h2>
            <p class="text-sm text-gray-500 dark:text-dark-300">{{ label('note') }}</p>
            <strong v-if="data.history.pending_truncated">{{ label('pendingCut') }}</strong>
          </div>
          <div v-if="data.history.pending.length" class="overflow-x-auto">
            <table class="health-table">
              <thead><tr>
                <th>{{ label('last') }}</th><th>{{ label('group') }}</th><th>{{ label('account') }}</th>
                <th>Key ID</th><th>HTTP</th><th>{{ label('fingerprint') }}</th>
              </tr></thead>
              <tbody>
                <tr v-for="(row,index) in data.history.pending" :key="index">
                  <td>{{ when(row.created_at) }}</td><td>{{ row.group_id || '—' }}</td><td>{{ row.account_id || '—' }}</td>
                  <td>{{ row.key_id || '—' }}</td><td>{{ row.status }}</td><td class="font-mono">{{ row.fingerprint || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
        <section class="card p-5">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 class="text-lg font-semibold">{{ label('runtime') }}</h2>
              <p class="mt-1 text-sm text-gray-500 dark:text-dark-300">{{ label('since') }} · {{ when(data.since) }}</p>
            </div>
            <span class="rounded-lg px-3 py-2 text-sm font-medium" :class="data.audit === 'missing'
              ? 'bg-amber-50 text-amber-800 dark:bg-amber-900/30 dark:text-amber-300'
              : 'bg-gray-100 dark:bg-dark-700'">{{ label(data.audit) }}</span>
          </div>
          <dl class="mt-4 grid gap-x-8 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
            <div v-for="(value,key) in data.runtime" :key="key" class="flex justify-between gap-4 border-t border-gray-100 py-3 dark:border-dark-700">
              <dt class="text-sm text-gray-500 dark:text-dark-300">{{ label(String(key)) }}</dt>
              <dd class="font-semibold tabular-nums">{{ format(value) }}</dd>
            </div>
          </dl>
        </section>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import { getGatewayHealth, type GatewayHealth } from '@/api/admin/ops'

const { t, te, locale } = useI18n()
const hours = ref(1)
const busy = ref(false)
const failed = ref(false)
const filter = ref('')
const data = ref<GatewayHealth | null>(null)
const routeColumns = ['group','account','key_id','model','outcome','reason','events','monitor','last']
const outcomes = ['http_5xx','stream_5xx','delivery_failed','conflict','clarification','limited','access','policy','recovered','unconfirmed','cancelled','other_5xx','other']
const label = (key: string) => te('admin.ops.gatewayHealth.' + key) ? t('admin.ops.gatewayHealth.' + key) : key
const format = (n: number) => n.toLocaleString(locale.value)
const when = (iso: string) => new Date(iso).toLocaleString(locale.value, { hour12: false })
function tone(key: string) {
  if (['stream_5xx','http_5xx','delivery_failed'].includes(key)) return 'text-rose-600 dark:text-rose-300'
  if (['limited','clarification','conflict'].includes(key)) return 'text-amber-700 dark:text-amber-300'
  if (key === 'recovered') return 'text-teal-700 dark:text-teal-300'
  return ''
}
const metrics = computed(() => {
  const h = data.value?.history
  if (!h) return []
  return ['events','monitor',...outcomes].map(key => ({
    key, value: key === 'events' ? h.events : key === 'monitor' ? h.monitor : h.counts[key] ?? 0, color: tone(key)
  }))
})
const rows = computed(() => (data.value?.history.routes ?? []).filter(r =>
  !filter.value || [r.model,r.group_id,r.account_id,r.key_id].some(v => String(v).toLowerCase().includes(filter.value.toLowerCase()))
))
let current: AbortController | undefined
async function load(windowHours: number) {
  current?.abort()
  const ctl = new AbortController()
  current = ctl
  hours.value = windowHours
  failed.value = false
  busy.value = true
  if (data.value) data.value = null
  try {
    const result = await getGatewayHealth(windowHours, ctl.signal)
    if (!ctl.signal.aborted) data.value = result
  } catch {
    if (!ctl.signal.aborted) failed.value = true
  } finally {
    if (!ctl.signal.aborted) busy.value = false
  }
}
onMounted(() => load(hours.value))
onBeforeUnmount(() => current?.abort())
</script>

<style scoped>
.health-table { @apply w-full whitespace-nowrap text-left text-sm tabular-nums; }
.health-table th { @apply bg-gray-50 px-5 py-3 font-medium text-gray-500 dark:bg-dark-900 dark:text-dark-300; }
.health-table td { @apply border-t border-gray-100 px-5 py-3.5 dark:border-dark-700; }
.health-table tbody tr:hover { @apply bg-gray-50 dark:bg-dark-700; }
</style>
