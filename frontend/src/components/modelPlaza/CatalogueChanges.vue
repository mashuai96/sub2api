<template>
  <div ref="root" class="relative" @keydown.esc="open = false">
    <button ref="trigger" class="relative flex items-center gap-1.5 rounded-lg px-2 py-1.5 text-sm text-gray-600 hover:bg-gray-100 dark:text-dark-300 dark:hover:bg-dark-800" :aria-label="t('catalogueChanges.title')" :title="t('catalogueChanges.title')" :aria-expanded="open" @click="toggle">
      <Icon name="sparkles" size="sm" /><span class="hidden sm:inline">{{ t('catalogueChanges.entry') }}</span>
      <span v-if="unreadTotal" class="absolute right-1 top-0.5 h-1.5 w-1.5 rounded-full bg-amber-500"></span>
    </button>
    <div v-if="open" class="fixed left-3 right-3 top-[68px] z-50 overflow-hidden rounded-lg border border-gray-200 bg-white shadow-xl sm:absolute sm:left-auto sm:right-0 sm:top-full sm:mt-2 sm:w-[420px] dark:border-dark-700 dark:bg-dark-900" role="region" :aria-label="t('catalogueChanges.title')">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-100 px-4 py-3 dark:border-dark-700">
        <div><strong class="text-sm">{{ t('catalogueChanges.title') }}</strong><span v-if="feed?.checked_at" class="ml-2 text-[11px] text-gray-500">{{ t('catalogueChanges.updated', { time: new Date(feed.checked_at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) }) }}</span></div>
        <button class="text-xs text-primary-600 disabled:opacity-40" :disabled="saving || !unreadTotal" @click="markRead">{{ t('catalogueChanges.readAll') }}</button>
      </div>
      <div class="flex border-b border-gray-200 dark:border-dark-700" role="tablist">
        <button v-for="kind in kinds" :key="kind" class="flex flex-1 items-center justify-center gap-1.5 border-b-2 px-2 py-3 text-xs" :class="tab === kind ? 'border-primary-500 font-semibold text-primary-700 dark:text-primary-300' : 'border-transparent text-gray-500'" role="tab" :aria-selected="tab === kind" @click="select(kind)">{{ t(`catalogueChanges.${kind}`) }} <span class="rounded bg-gray-100 px-1.5 dark:bg-dark-700">{{ feed?.counts[kind] ?? 0 }}</span><span v-if="feed?.unread[kind]" class="h-1.5 w-1.5 rounded-full bg-amber-500"></span></button>
      </div>
      <p class="px-4 py-1.5 text-[11px] text-gray-400">{{ t('catalogueChanges.configured') }}</p>
      <div class="max-h-[min(480px,65vh)] overflow-y-auto" :aria-busy="loading">
        <p v-if="error" class="px-4 py-6 text-sm text-red-600">{{ error }} <button class="underline" @click="load()">{{ t('catalogueChanges.retry') }}</button></p>
        <CatalogueChangeList v-else :items="feed?.items ?? []" :read-through="feed?.read_through ?? 0" />
        <p v-if="!loading && !error && !feed?.items.length" class="px-4 py-10 text-center text-sm text-gray-500">{{ t('catalogueChanges.empty') }}</p>
      </div>
      <button class="w-full border-t border-gray-100 py-3 text-xs font-medium text-primary-600 dark:border-dark-700" @click="showHistory">{{ t('catalogueChanges.all') }}</button>
    </div>
    <BaseDialog :show="history" :title="t('catalogueChanges.title')" width="wide" @close="history = false">
      <div class="mb-3 flex items-center justify-between gap-2">
        <select v-model="tab" class="input max-w-48" :aria-label="t('catalogueChanges.title')" @change="load()"><option v-for="kind in kinds" :key="kind" :value="kind">{{ t(`catalogueChanges.${kind}`) }} ({{ feed?.counts[kind] ?? 0 }})</option></select>
        <button class="text-sm text-primary-600 disabled:opacity-40" :disabled="saving || !unreadTotal" @click="markRead">{{ t('catalogueChanges.readAll') }}</button>
      </div>
      <p v-if="error" role="alert" class="mb-3 text-sm text-red-600">{{ error }} <button @click="load()">{{ t('catalogueChanges.retry') }}</button></p>
      <CatalogueChangeList :items="feed?.items ?? []" :read-through="feed?.read_through ?? 0" expanded />
      <p v-if="!loading && !feed?.items.length" class="py-8 text-center text-gray-500">{{ t('catalogueChanges.empty') }}</p>
      <button v-if="feed?.next_cursor" class="btn btn-secondary mx-auto mt-4 block" :disabled="loading" @click="load(true)">{{ t('catalogueChanges.more') }}</button>
    </BaseDialog>
  </div>
</template>
<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { onClickOutside } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import CatalogueChangeList from './CatalogueChangeList.vue'
import { getCatalogueChanges, readCatalogueChanges, type ChangeKind, type CatalogueFeed } from '@/api/catalogueChanges'
import { useAuthStore } from '@/stores/auth'
const { t } = useI18n(), auth = useAuthStore()
const root = ref<HTMLElement>(), trigger = ref<HTMLButtonElement>()
const open = ref(false), history = ref(false), loading = ref(false), saving = ref(false), error = ref('')
const tab = ref<ChangeKind>('added'), kinds: ChangeKind[] = ['added', 'removed', 'price']
const feed = ref<CatalogueFeed | null>(null)
let controller: AbortController | undefined, interval: ReturnType<typeof setInterval> | undefined, generation = 0
const unreadTotal = computed(() => Object.values(feed.value?.unread ?? {}).reduce((sum, n) => sum + n, 0))
onClickOutside(root, () => { open.value = false })
function anonymousRead() { try { return Math.max(0, Number(localStorage.getItem('catalogue-read')) || 0) } catch { return 0 } }
async function load(append = false) {
  const epoch = ++generation
  controller?.abort(); controller = new AbortController(); loading.value = true; error.value = ''
  try {
    const data = await getCatalogueChanges({ kind: tab.value, limit: history.value ? 30 : 8, before: append ? feed.value?.next_cursor : 0, read_through: auth.isAuthenticated ? 0 : anonymousRead() }, controller.signal)
    if (epoch !== generation) return
    feed.value = append && feed.value ? { ...data, items: [...feed.value.items, ...data.items] } : data
  } catch { if (epoch === generation && !controller.signal.aborted) error.value = t('catalogueChanges.failed') }
  finally { if (epoch === generation) loading.value = false }
}
function toggle() { open.value = !open.value; if (open.value) void load() }
function select(kind: ChangeKind) { tab.value = kind; void load() }
function showHistory() { open.value = false; history.value = true; void load() }
async function markRead() {
  if (!feed.value || saving.value) return
  saving.value = true
  const through = feed.value.latest_id, user = auth.user?.id
  try {
    if (auth.isAuthenticated) await readCatalogueChanges(through)
    else localStorage.setItem('catalogue-read', String(through))
    if (user === auth.user?.id) await load()
  } catch { error.value = t('catalogueChanges.readFailed') }
  finally { saving.value = false }
}
watch(() => auth.user?.id, () => { generation++; controller?.abort(); feed.value = null; open.value = false; history.value = false; void load() })
onMounted(() => { void load(); interval = setInterval(() => { if (!document.hidden && !loading.value && !history.value) void load() }, 60000) })
onBeforeUnmount(() => { generation++; controller?.abort(); clearInterval(interval) })
</script>
