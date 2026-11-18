<template>
  <AppLayout>
    <section class="video-operations space-y-4" data-testid="video-operations">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h1 class="text-xl font-semibold">{{ t('video.tasks.title') }} <span class="text-sm text-gray-500">{{ total }}</span></h1>
        <VideoApiGuide />
        <button class="btn btn-secondary" :disabled="loading" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="load">
          <Icon name="refresh" :class="{ 'animate-spin': loading }" />
        </button>
      </div>
      <form class="grid grid-cols-[1fr_1fr_auto] items-end gap-3 sm:grid-cols-[minmax(180px,1fr)_auto_auto_auto]" @submit.prevent="search">
        <label class="col-span-3 min-w-0 text-sm sm:col-span-1">{{ t('video.tasks.search') }}<input v-model="query" class="input mt-1 w-full" /></label>
        <label class="text-sm">{{ t('video.tasks.phase') }}<select v-model="phase" class="input mt-1" @change="search"><option value="">{{ t('video.ruleAny') }}</option><option v-for="p in phases" :key="p" :value="p">{{ t(`video.tasks.phases.${p}`) }}</option></select></label>
        <label class="text-sm">{{ t('video.tasks.status') }}<select v-model="status" class="input mt-1" @change="search"><option value="">{{ t('video.ruleAny') }}</option><option v-for="s in statuses" :key="s" :value="s">{{ t(`video.tasks.statuses.${s}`) }}</option></select></label>
        <button class="btn btn-secondary" type="submit" :title="t('video.tasks.search')" :aria-label="t('video.tasks.search')"><Icon name="search" /></button>
      </form>
      <p v-if="error" class="text-sm text-red-600" role="alert">{{ error }}</p>
      <div class="overflow-x-auto border-y border-gray-200 dark:border-dark-700" :aria-busy="loading">
        <table class="w-full text-left text-sm">
          <thead class="bg-gray-50 dark:bg-dark-800"><tr><th>{{ t('video.tasks.task') }}</th><th>{{ t('video.tasks.account') }}</th><th>{{ t('video.tasks.phase') }}</th><th>{{ t('video.tasks.money') }}</th><th>{{ t('video.tasks.retry') }}</th><th>{{ t('video.tasks.actions') }}</th></tr></thead>
          <tbody>
            <tr v-for="row in rows" :key="row.id" class="border-t border-gray-100 dark:border-dark-700">
              <td><div class="font-medium break-all">{{ row.model }}</div><div class="font-mono text-xs text-gray-500 break-all">{{ row.id }}</div><div class="text-xs text-gray-500">{{ date(row.created_at * 1000) }}</div></td>
              <td><router-link :to="`/admin/accounts?search=${row.account_id}`">#{{ row.account_id }}</router-link><div class="text-xs text-gray-500">{{ t('video.tasks.user') }} #{{ row.user_id }} / Key #{{ row.api_key_id }}</div><div class="text-xs">{{ row.protocol }}</div></td>
              <td><span :class="row.requires_review ? 'text-red-600 font-semibold' : row.status === 'completed' ? 'text-emerald-600' : ''">{{ phaseLabel(row) }}</span><div class="text-xs text-gray-500">{{ row.progress }}% / {{ t(`video.tasks.statuses.${row.status}`) }}</div><div v-if="row.diagnostic" class="max-w-60 break-all text-xs text-red-600">{{ row.diagnostic }}</div></td>
              <td class="font-mono">{{ money(row.hold_amount) }} / {{ money(row.actual_cost) }}</td>
              <td>{{ row.retry_count }}<div v-if="active(row) && !row.requires_review" class="text-xs text-gray-500">{{ date(row.next_attempt_at) }}</div></td>
              <td class="task-actions bg-white dark:bg-dark-900">
                <div class="flex items-center gap-2">
                  <button class="btn btn-secondary" :disabled="row.preview_status !== 'available'" :title="row.preview_status === 'available' ? t('video.tasks.preview') : t(`video.tasks.previewStates.${row.preview_status || 'unavailable'}`)" :aria-label="t('video.tasks.preview')" data-testid="video-preview" @click="previewTask = row"><Icon name="play" size="sm" /></button>
                  <button class="btn btn-secondary" :title="t('video.tasks.manage')" :aria-label="t('video.tasks.manage')" @click="select(row)"><Icon name="edit" size="sm" /></button>
                </div>
                <div v-if="row.preview_status !== 'available'" class="mt-1 max-w-32 text-xs text-gray-500">{{ t(`video.tasks.previewStates.${row.preview_status || 'unavailable'}`) }}</div>
              </td>
            </tr>
            <tr v-if="!rows.length"><td colspan="6" class="py-10 text-center text-gray-500">{{ loading ? t('video.tasks.loading') : t('video.tasks.empty') }}</td></tr>
          </tbody>
        </table>
      </div>
      <div class="flex items-center justify-end gap-3">
        <button class="btn btn-secondary" :disabled="offset === 0 || loading" :title="t('video.tasks.previous')" :aria-label="t('video.tasks.previous')" @click="page(-1)"><Icon name="arrowLeft" /></button>
        <span class="text-sm">{{ Math.floor(offset / 30) + 1 }} / {{ Math.max(1, Math.ceil(total / 30)) }}</span>
        <button class="btn btn-secondary" :disabled="offset + 30 >= total || loading" :title="t('video.tasks.next')" :aria-label="t('video.tasks.next')" @click="page(1)"><Icon name="arrowRight" /></button>
      </div>
    </section>
    <VideoTaskPreviewDialog v-if="previewTask" :task="previewTask" :tasks="rows" @select="previewTask = $event" @close="previewTask = null" />
    <BaseDialog :show="!!selected" :title="t('video.tasks.manage')" width="wide" :close-on-escape="!saving" :show-close-button="!saving" @close="selected = null">
      <div v-if="selected" class="space-y-4 min-w-0">
        <div class="font-mono text-xs break-all">{{ selected.id }}<br />{{ selected.provider_task_id }}</div>
        <div v-if="selected.error" class="space-y-1 break-words text-sm text-red-600" role="alert">
          <p>{{ selected.error.message }}</p>
          <p class="font-mono text-xs">{{ selected.error.upstream_code || selected.error.code }}<span v-if="selected.error.upstream_status"> / {{ t('video.tasks.upstreamQueryStatus') }} {{ selected.error.upstream_status }}</span></p>
          <p v-if="selected.error.hint" class="text-xs">{{ selected.error.hint }}</p>
        </div>
        <VideoTranslationTable :trace="translation" />
        <form v-if="active(selected)" class="space-y-3" @submit.prevent="submit">
          <label class="block text-sm">{{ t('video.tasks.operation') }}<select v-model="action" class="input mt-1 w-full"><option v-if="selected.provider_task_id" value="retry">{{ t('video.tasks.retryNow') }}</option><option v-if="selected.requires_review && !selected.provider_task_id" value="attach_provider_task">{{ t('video.tasks.attach') }}</option><option v-if="selected.requires_review && !selected.has_pending_settlement" value="resolve_without_charge">{{ t('video.tasks.resolve') }}</option></select></label>
          <label v-if="action === 'attach_provider_task'" class="block text-sm">{{ t('video.tasks.providerId') }}<input v-model="providerId" class="input mt-1 w-full" required maxlength="256" /></label>
          <label class="block text-sm">{{ t('video.tasks.reason') }}<textarea v-model="reason" class="input mt-1 w-full" required minlength="5" maxlength="1000" rows="3" /></label>
          <label v-if="action !== 'retry'" class="flex items-start gap-2 text-sm text-red-600"><input v-model="confirmed" type="checkbox" required class="mt-1" />{{ action === 'attach_provider_task' ? t('video.tasks.attachConfirm') : t('video.tasks.resolveConfirm') }}</label>
          <p v-if="actionError" role="alert" class="text-sm text-red-600 break-words">{{ actionError }}</p>
          <button class="btn btn-primary" :disabled="saving || !action || reason.trim().length < 5 || (action !== 'retry' && !confirmed)" type="submit"><Icon name="check" size="sm" class="mr-1" />{{ t('video.tasks.execute') }}</button>
        </form>
        <h2 class="border-t pt-4 text-sm font-semibold">{{ t('video.tasks.history') }}</h2>
        <p v-if="historyLoading" class="text-sm">{{ t('video.tasks.loading') }}</p>
        <p v-else-if="historyError" role="alert" class="text-sm text-red-600">{{ historyError }}</p>
        <p v-else-if="!history.length" class="text-sm text-gray-500">{{ t('video.tasks.empty') }}</p>
        <ol class="space-y-3 text-sm"><li v-for="item in history" :key="item.id" class="border-b pb-3 break-words"><div>{{ date(item.created_at) }} / #{{ item.actor_id }} / {{ item.action }}</div><div>{{ item.reason }}</div><code class="text-xs break-all">{{ item.provider_task_id }}</code></li></ol>
      </div>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import VideoApiGuide from '@/components/modelPlaza/VideoApiGuide.vue'
import VideoTranslationTable from '@/components/admin/video/VideoTranslationTable.vue'
import type { VideoTranslationTrace } from '@/api/admin/videoAdaptations'
import VideoTaskPreviewDialog from '@/components/admin/video/VideoTaskPreviewDialog.vue'
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { videoTasksAPI, type VideoTaskRow, type VideoAction } from '@/api/admin/videoTasks'
const { t } = useI18n()
const route = useRoute()
const phases = ['poll', 'storage', 'settlement', 'review']
const statuses = ['queued', 'processing', 'succeeded', 'failed', 'expired', 'canceled']
const rows = ref<VideoTaskRow[]>([]), total = ref(0), offset = ref(0)
const query = ref(typeof route.query.task === 'string' ? route.query.task : ''), phase = ref(''), status = ref(''), loading = ref(false), error = ref('')
const selected = ref<VideoTaskRow | null>(null), history = ref<VideoAction[]>([])
const translation = ref<VideoTranslationTrace | null>(null)
const previewTask = ref<VideoTaskRow | null>(null)
const historyLoading = ref(false), historyError = ref(''), actionError = ref('')
const action = ref('retry'), providerId = ref(''), reason = ref(''), confirmed = ref(false), saving = ref(false)
let generation = 0, detailGeneration = 0, timer: ReturnType<typeof setInterval> | undefined
const date = (value: string | number) => new Date(value).toLocaleString()
const money = (value: number | null) => value == null ? '-' : '$' + value.toFixed(4)
const active = (row: VideoTaskRow) => row.status === 'in_progress' || row.status === 'queued'
const phaseLabel = (row: VideoTaskRow) => active(row) ? t(`video.tasks.phases.${row.work_phase}`) : t(`video.tasks.statuses.${row.status}`)
const message = (e: unknown) => (e as { response?: { data?: { error?: { message?: string }; message?: string } } })?.response?.data?.error?.message || (e as { message?: string })?.message || t('video.tasks.loadFailed')
async function load() {
  const seq = ++generation
  loading.value = true
  try {
    const result = await videoTasksAPI.list({ phase: phase.value, status: status.value, q: query.value, limit: 30, offset: offset.value })
    if (seq !== generation) return
    rows.value = result.items; total.value = result.total; error.value = ''
  } catch (e) { if (seq === generation) error.value = message(e) }
  finally { if (seq === generation) loading.value = false }
}
function search() { offset.value = 0; void load() }
function page(delta: number) { offset.value = Math.max(0, offset.value + delta * 30); void load() }
async function select(row: VideoTaskRow) {
  selected.value = row; action.value = row.provider_task_id ? 'retry' : 'attach_provider_task'
  reason.value = ''; providerId.value = ''; confirmed.value = false; actionError.value = ''; history.value = []
  historyLoading.value = true; historyError.value = ''; const seq = ++detailGeneration
  translation.value = null
  try { const items = await videoTasksAPI.actions(row.id); if (seq === detailGeneration) history.value = items; const trace=await videoTasksAPI.translation(row.id); if(seq===detailGeneration) translation.value=trace }
  catch (e) { if (seq === detailGeneration) historyError.value = message(e) }
  finally { if (seq === detailGeneration) historyLoading.value = false }
}
async function submit() {
  if (!selected.value || saving.value) return
  saving.value = true; actionError.value = ''
  try {
    await videoTasksAPI.act(selected.value.id, { action: action.value, reason: reason.value.trim(), provider_task_id: providerId.value.trim() })
    selected.value = null; await load()
  } catch (e) { actionError.value = message(e) }
  finally { saving.value = false }
}
onMounted(() => { void load(); timer = setInterval(() => { if (!document.hidden && !loading.value && !selected.value && !previewTask.value) void load() }, 10000) })
onUnmounted(() => { clearInterval(timer); generation++; detailGeneration++ })
</script>

<style scoped>
th, td { padding: 12px; vertical-align: top; }
th { white-space: nowrap; font-weight: 600; }
table { min-width: 920px; }
td:first-child { max-width: 300px; }
.video-operations { min-width: 0; }
.task-actions { position: sticky; right: 0; min-width: 112px; }
label > select { display: block; max-width: 100%; }
</style>
