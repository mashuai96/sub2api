import { computed, ref, watch } from 'vue'
import { defineStore } from 'pinia'
import { getUsageView, isUsageViewPreference, type UsageViewMode, type UsageViewPreferenceMode } from '@/api/usageView'
import { useAuthStore } from './auth'

export const useUsageViewStore = defineStore('usageView', () => {
  const auth = useAuthStore()
  const mode = ref<UsageViewMode>('legacy_2_19_4')
  const preference = ref<UsageViewPreferenceMode>('default')
  const defaultMode = ref<UsageViewMode>('legacy_2_19_4')
  const loading = ref(false), ready = ref(false)
  const error = ref<'load' | null>(null)
  let revision = 0

  async function load() {
    if (!auth.user?.id) return
    const current = ++revision, userId = auth.user.id
    loading.value = true
    error.value = null
    try {
      const result = await getUsageView()
      if (!isUsageViewPreference(result)) throw new Error('Invalid usage view')
      if (revision === current && auth.user?.id === userId) {
        mode.value = result.effective_mode
        preference.value = result.mode
        defaultMode.value = result.default_mode
      }
    } catch {
      if (revision === current && auth.user?.id === userId) error.value = 'load'
    } finally {
      if (revision === current && auth.user?.id === userId) { loading.value = false; ready.value = true }
    }
  }

  watch(() => auth.user?.id, () => {
    revision++
    mode.value = 'legacy_2_19_4'
    preference.value = 'default'
    defaultMode.value = 'legacy_2_19_4'
    loading.value = false; error.value = null
    ready.value = !auth.user?.id
    void load()
  }, { immediate: true })

  return { mode, preference, defaultMode, loading, ready, error, isLegacy: computed(() => mode.value === 'legacy_2_19_4'), load }
})
