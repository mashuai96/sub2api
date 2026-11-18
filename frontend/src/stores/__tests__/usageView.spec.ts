import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive, nextTick } from 'vue'
import { createPinia, disposePinia, getActivePinia, setActivePinia } from 'pinia'
import { flushPromises } from '@vue/test-utils'
import { useUsageViewStore } from '../usageView'
import type { UsageViewMode, UsageViewPreferenceMode } from '@/api/usageView'
const preference = (mode: UsageViewPreferenceMode = 'default', defaultMode: UsageViewMode = 'legacy_2_19_4') => ({
  mode, default_mode: defaultMode, effective_mode: mode === 'default' ? defaultMode : mode
})
const mocks = vi.hoisted(() => ({ get: vi.fn() }))
const auth = reactive<{ user: { id: number } | null }>({ user: { id: 1 } })
vi.mock('../auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/api/usageView', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/api/usageView')>()), getUsageView: mocks.get
}))
beforeEach(() => { vi.clearAllMocks(); setActivePinia(createPinia()); auth.user = { id: 1 }; mocks.get.mockResolvedValue(preference()) })
afterEach(() => { disposePinia(getActivePinia()!) })

describe('administrator-assigned usage view', () => {
  it('loads the viewer preference without offering self-service saving', async () => {
    mocks.get.mockResolvedValueOnce(preference('latest'))
    const store=useUsageViewStore(); await flushPromises(); expect(store.mode).toBe('latest')
    expect(store.isLegacy).toBe(false); expect(store).not.toHaveProperty('save')
  })
  it('reloads the assigned mode after an administrator changes it', async () => {
    const store=useUsageViewStore(); await flushPromises(); mocks.get.mockResolvedValueOnce(preference('latest'))
    await store.load(); expect(store.mode).toBe('latest')
  })
  it('retains the previous mode after a failed read and supports retry', async () => {
    mocks.get.mockResolvedValueOnce(preference('latest')); const store=useUsageViewStore(); await flushPromises()
    mocks.get.mockRejectedValueOnce(Error('offline')); await store.load()
    expect(store.mode).toBe('latest'); expect(store.error).toBe('load')
    await store.load(); expect(store.error).toBeNull(); expect(store.isLegacy).toBe(true)
  })
  it('ignores a late read from the previous signed-in user', async () => {
    let finish!: (value: {mode:string}) => void
    mocks.get.mockReturnValueOnce(new Promise(resolve=>{finish=resolve}))
    const store=useUsageViewStore(); auth.user={id:2}; await flushPromises()
    finish(preference('latest')); await flushPromises(); expect(store.mode).toBe('legacy_2_19_4'); expect(store.ready).toBe(true)
    expect(store.preference).toBe('default')
  })
  it('ignores a late read after logout and resets to the default', async () => {
    let finish!: (value: {mode:string}) => void
    mocks.get.mockReturnValueOnce(new Promise(resolve=>{finish=resolve})); const store=useUsageViewStore()
    auth.user=null; await nextTick(); finish(preference('latest')); await flushPromises()
    expect(store.mode).toBe('legacy_2_19_4'); expect(store.loading).toBe(false)
  })
  it('keeps the latest read when responses race and rejects invalid modes', async () => {
    let finish!: (value: {mode:string}) => void
    mocks.get.mockReturnValueOnce(new Promise(resolve=>{finish=resolve})); const store=useUsageViewStore()
    mocks.get.mockResolvedValueOnce(preference('latest')); await store.load()
    finish(preference('legacy_2_19_4')); await flushPromises(); expect(store.mode).toBe('latest')
    mocks.get.mockResolvedValueOnce({mode:'invalid'}); await store.load()
    expect(store.mode).toBe('latest'); expect(store.error).toBe('load')
  })
  it('follows a changed system default without creating a personal override', async () => {
    const store = useUsageViewStore(); await flushPromises()
    expect(store.preference).toBe('default'); expect(store.mode).toBe('legacy_2_19_4')
    mocks.get.mockResolvedValueOnce(preference('default', 'latest')); await store.load()
    expect(store.mode).toBe('latest'); expect(store.defaultMode).toBe('latest')
    expect(store.preference).toBe('default'); expect(store.isLegacy).toBe(false)
  })
  it.each(['legacy_2_19_4', 'latest'] as const)('keeps explicit %s above the system default', async mode => {
    const other = mode === 'latest' ? 'legacy_2_19_4' : 'latest'
    mocks.get.mockResolvedValueOnce(preference(mode, other))
    const store = useUsageViewStore(); await flushPromises()
    expect(store.mode).toBe(mode); expect(store.preference).toBe(mode)
    expect(store.defaultMode).toBe(other)
    mocks.get.mockResolvedValueOnce(preference(mode, mode)); await store.load()
    expect(store.mode).toBe(mode); expect(store.preference).toBe(mode)
  })
  it.each([
    { mode: 'default' },
    { mode: 'default', default_mode: 'latest', effective_mode: 'default' },
    { mode: 'latest', default_mode: 'legacy_2_19_4', effective_mode: 'legacy_2_19_4' },
    { mode: 'default', default_mode: 'latest', effective_mode: 'legacy_2_19_4' },
    { mode: 'latest', default_mode: 'invalid', effective_mode: 'latest' }
  ])('does not use a malformed or inconsistent resolved preference %#', async invalid => {
    mocks.get.mockResolvedValueOnce(preference('latest'))
    const store = useUsageViewStore(); await flushPromises()
    mocks.get.mockResolvedValueOnce(invalid); await store.load()
    expect(store.mode).toBe('latest'); expect(store.preference).toBe('latest'); expect(store.error).toBe('load')
  })
})
