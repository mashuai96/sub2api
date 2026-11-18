import { computed, onMounted, onUnmounted, ref } from 'vue'

// Theme controls share the root class; canvas charts need a reactive bridge.
export function useChartColors() {
  const dark = ref(document.documentElement.classList.contains('dark'))
  let observer: MutationObserver | undefined

  onMounted(() => {
    const sync = () => { dark.value = document.documentElement.classList.contains('dark') }
    sync()
    observer = new MutationObserver(sync)
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
  })
  onUnmounted(() => observer?.disconnect())

  return computed(() => ({
    text: dark.value ? '#cbd5e1' : '#4d5e74',
    grid: dark.value ? '#2b3c55' : '#edf1f6'
  }))
}
