<template>
  <div class="key-actions-menu">
    <button ref="trigger" type="button" class="key-more-trigger" :aria-label="label"
      aria-haspopup="menu" :aria-expanded="open" :aria-controls="menuId" @click.stop="toggle"
      @keydown.down.prevent="showMenu">
      <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="1.6" /><circle cx="12" cy="12" r="1.6" /><circle cx="19" cy="12" r="1.6" /></svg><span>{{ text }}</span>
    </button>
    <Teleport to="body">
      <div v-show="open" :id="menuId" ref="panel" class="key-actions-popover" role="menu"
        :aria-label="label" :style="position" @keydown="onMenuKeydown" @click="onSelect">
        <slot />
      </div>
    </Teleport>
  </div>
</template>
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref } from 'vue'
import { onClickOutside, useEventListener } from '@vueuse/core'

const props = defineProps<{ id: number; label: string; text: string }>()
const menuId = computed(() => `key-actions-${props.id}`)
const trigger = ref<HTMLButtonElement>()
const panel = ref<HTMLDivElement>()
const open = ref(false)
const position = ref({ top: '0px', left: '0px' })
const items = () => Array.from(panel.value?.querySelectorAll<HTMLButtonElement>('button:not(:disabled)') ?? [])
function dismiss(restore = false) {
  if (!open.value) return
  open.value = false
  if (restore) trigger.value?.focus({ preventScroll: true })
}
function placeMenu() {
  if (!panel.value || !trigger.value) return
  const rect = trigger.value.getBoundingClientRect()
  const height = panel.value.offsetHeight
  if (rect.bottom < 0 || rect.top > innerHeight) { dismiss(); return }
  position.value = {
    left: `${Math.max(8, Math.min(rect.right - panel.value.offsetWidth, innerWidth - panel.value.offsetWidth - 8))}px`,
    top: `${Math.max(8, Math.min(innerHeight - height - 8, rect.bottom + height + 12 > innerHeight ? rect.top - height - 6 : rect.bottom + 6))}px`,
  }
}
async function showMenu() {
  if (!trigger.value) return
  open.value = true
  await nextTick()
  placeMenu()
  if (open.value) items()[0]?.focus({ preventScroll: true })
}
function toggle() { if (open.value) dismiss(true); else void showMenu() }
function onSelect(event: MouseEvent) {
  if ((event.target as HTMLElement).closest('button:not(:disabled)')) dismiss(true)
}
function onMenuKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); dismiss(true); return }
  if (event.key === 'Tab') { dismiss(true); return }
  const buttons = items()
  const index = buttons.indexOf(document.activeElement as HTMLButtonElement)
  if (!buttons.length || !['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const next = event.key === 'Home' ? 0 : event.key === 'End' ? buttons.length - 1
    : (index + (event.key === 'ArrowDown' ? 1 : -1) + buttons.length) % buttons.length
  buttons[next]?.focus({ preventScroll: true })
}
onClickOutside(panel, () => dismiss(), { ignore: [trigger] })
useEventListener(window, 'resize', () => dismiss())
useEventListener(window, 'scroll', (event) => {
  if (open.value && (!(event.target instanceof Node) || !panel.value?.contains(event.target))) placeMenu()
}, { capture: true })
useEventListener(window, 'wheel', (event) => {
  if (open.value && (!(event.target instanceof Node) || !panel.value?.contains(event.target))) dismiss()
}, { capture: true })
onBeforeUnmount(() => dismiss())
</script>
