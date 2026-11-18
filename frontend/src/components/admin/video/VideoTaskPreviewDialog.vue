<template>
  <BaseDialog :show="true" :title="t('video.tasks.preview')" width="wide" @close="emit('close')">
    <div class="min-w-0 space-y-3" data-testid="video-preview-dialog">
      <div class="min-w-0">
        <div class="break-words text-base font-semibold">{{ task.model }}</div>
        <div class="break-all font-mono text-xs text-gray-500">{{ task.id }}</div>
      </div>
      <div class="video-stage" :aria-busy="loading">
        <video v-if="url && !error" :key="url" ref="player" :src="url" controls playsinline preload="metadata" :aria-label="task.model" @loadedmetadata="readMetadata" @error="playbackError" />
        <p v-else class="px-4 text-center text-sm" :role="error ? 'alert' : 'status'">{{ loading ? t('video.tasks.loading') : error || t(`video.tasks.previewStates.${state}`) }}</p>
      </div>
      <div v-if="metadata" class="flex flex-wrap gap-x-3 gap-y-1 text-xs text-gray-500" data-testid="video-metadata">
        <span>{{ t('video.tasks.actualVideo') }}</span><span>{{ metadata.width }} × {{ metadata.height }}</span><span>{{ t('video.tasks.videoSeconds', { seconds: metadata.duration }) }}</span>
      </div>
      <div v-if="specifications" class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-gray-500" data-testid="video-requested-specifications">
        <span>{{ t('video.tasks.requestedSpecification') }}: {{ specifications.requested_size || specifications.requested_resolution || '-' }} / {{ specifications.requested_seconds || '-' }}s</span>
        <span>{{ t('video.tasks.billedSpecification') }}: {{ specifications.billing_resolution || '-' }} / {{ specifications.billing_seconds || '-' }}s</span>
      </div>
      <p v-if="specificationMismatch" class="text-sm text-amber-700 dark:text-amber-400" role="alert" data-testid="video-specification-mismatch">{{ t('video.tasks.specificationMismatch') }}</p>
      <p v-else-if="!metadata && specifications" class="text-xs text-gray-500">{{ t('video.tasks.specificationUnverified') }}</p>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <button class="btn btn-secondary" :disabled="index <= 0" :title="t('video.tasks.previewPrevious')" :aria-label="t('video.tasks.previewPrevious')" @click="move(-1)"><Icon name="arrowLeft" /></button>
          <span class="text-xs text-gray-500">{{ t('video.tasks.previewPosition', { current: index + 1, total: playable.length }) }}</span>
          <button class="btn btn-secondary" :disabled="index < 0 || index >= playable.length - 1" :title="t('video.tasks.previewNext')" :aria-label="t('video.tasks.previewNext')" @click="move(1)"><Icon name="arrowRight" /></button>
        </div>
        <div class="flex items-center gap-2">
          <button class="btn btn-secondary" :disabled="loading" :title="t('video.tasks.previewRefresh')" :aria-label="t('video.tasks.previewRefresh')" @click="load"><Icon name="refresh" :class="{ 'animate-spin': loading }" /></button>
          <a v-if="url" class="btn btn-secondary" :href="url" :download="task.id" :title="t('video.download')" :aria-label="t('video.download')" @click="checkDownload"><Icon name="download" /></a>
        </div>
      </div>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { videoTasksAPI, type VideoTaskRow, type VideoPreviewStatus, type VideoSpecifications } from '@/api/admin/videoTasks'

const props = defineProps<{ task: VideoTaskRow; tasks: VideoTaskRow[] }>()
const emit = defineEmits<{ close: []; select: [task: VideoTaskRow] }>()
const { t } = useI18n()
const player = ref<HTMLVideoElement | null>(null)
const url = ref(''), error = ref(''), loading = ref(false), expiresAt = ref(0)
const state = ref<VideoPreviewStatus>('unavailable')
const metadata = ref<{ width: number; height: number; duration: string } | null>(null)
const specifications = ref<VideoSpecifications | null>(null)
const specificationMismatch = computed(() => {
  if (!metadata.value || !specifications.value) return false
  const expected = specifications.value.requested_size?.match(/^(\d+)x(\d+)$/)
  if (expected) return metadata.value.width !== Number(expected[1]) || metadata.value.height !== Number(expected[2])
  const edge = { '480p': 480, '720p': 720, '1080p': 1080 }[specifications.value.requested_resolution || '']
  return !!edge && Math.min(metadata.value.width, metadata.value.height) < edge
})
const playable = computed(() => props.tasks.filter(row => row.preview_status === 'available'))
const index = computed(() => playable.value.findIndex(row => row.id === props.task.id))
let generation = 0

function stopPlayback() {
  if (player.value) {
    player.value.pause()
    player.value.removeAttribute('src')
    player.value.load()
  }
}

async function load() {
  const seq = ++generation
  const id = props.task.id
  stopPlayback()
  url.value = ''; error.value = ''; metadata.value = null; specifications.value = null; expiresAt.value = 0
  loading.value = true
  try {
    const result = await videoTasksAPI.preview(id)
    if (seq !== generation) return
    specifications.value = result.specifications ?? null
    state.value = result.status
    if (result.status === 'available') {
      // Only accept the signed, same-origin content route for the selected task.
      if (!result.url?.startsWith(`/api/video-content/${encodeURIComponent(id)}?`) || !result.expires_at || result.expires_at * 1000 <= Date.now()) {
        throw new Error('Invalid video link')
      }
      url.value = result.url; expiresAt.value = result.expires_at
    }
  } catch {
    if (seq === generation) error.value = t('video.tasks.previewFailed')
  } finally {
    if (seq === generation) loading.value = false
  }
}

function move(delta: number) {
  const next = playable.value[index.value + delta]
  if (next) emit('select', next)
}

function readMetadata(event: Event) {
  const video = event.target as HTMLVideoElement
  if (video !== player.value || !video.videoWidth || !Number.isFinite(video.duration)) return
  metadata.value = { width: video.videoWidth, height: video.videoHeight, duration: video.duration.toFixed(1) }
}

function playbackError(event: Event) {
  if (event.target === player.value && url.value) error.value = t('video.tasks.previewFailed')
}

function checkDownload(event: MouseEvent) {
  if (expiresAt.value * 1000 <= Date.now()) {
    event.preventDefault()
    error.value = t('video.tasks.previewExpired')
    void load()
  }
}

watch(() => props.task.id, load, { immediate: true, flush: 'sync' })
onBeforeUnmount(() => { generation++; stopPlayback() })
</script>

<style scoped>
.video-stage { display: flex; align-items: center; justify-content: center; width: 100%; aspect-ratio: 16 / 9; max-height: 60dvh; overflow: hidden; border-radius: 6px; background: #101114; color: #e5e7eb; }
.video-stage video { width: 100%; height: 100%; object-fit: contain; }
</style>
