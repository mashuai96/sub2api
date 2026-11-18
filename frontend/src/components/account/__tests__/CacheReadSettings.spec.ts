import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import CacheReadSettings from '../CacheReadSettings.vue'
import { cacheReadSettingsFromExtra } from '@/utils/cacheReadSettings'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/api/admin', () => ({ adminAPI: {
  usage: { searchUsers: vi.fn(async () => [{ id: 5, email: 'whitelist@example.invalid' }]) },
  users: { getById: vi.fn(async (id: number) => ({ id, email: `user-${id}@example.invalid` })) },
} }))

describe('CacheReadSettings', () => {
  it('shows saved users, searches and removes users without changing billing modes', async () => {
    vi.useFakeTimers()
    const state = { ...cacheReadSettingsFromExtra(), exemptUserIds: [6] }
    const wrapper = mount(CacheReadSettings, { props: { modelValue: state } })
    try {
      await flushPromises()
      expect(wrapper.get('[data-testid="cache-read-exempt-users"]').text()).toContain('user-6@example.invalid')
      const search = wrapper.get('input[type="text"]')
      await search.setValue('whitelist')
      await vi.advanceTimersByTimeAsync(300)
      await flushPromises()
      await search.trigger('keydown', { key: 'Enter' })
      let updated = wrapper.emitted('update:modelValue')!.at(-1)![0] as typeof state
      expect(updated.exemptUserIds).toEqual([6, 5])
      expect(updated.enabled).toBe(false)
      await wrapper.setProps({ modelValue: updated })
      await wrapper.get('button[aria-label="admin.settings.openaiFastPolicy.removeUser"]').trigger('click')
      updated = wrapper.emitted('update:modelValue')!.at(-1)![0] as typeof state
      expect(updated.exemptUserIds).toEqual([5])
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
    }
  })

  it('limits selections but allows removing a saved user at the limit', async () => {
    const wrapper = mount(CacheReadSettings, { props: { modelValue: {
      ...cacheReadSettingsFromExtra(), exemptUserIds: Array.from({ length: 100 }, (_, i) => i + 1),
    } } })
    expect(wrapper.get('input[type="text"]').attributes('disabled')).toBeDefined()
    await wrapper.get('button[aria-label="admin.settings.openaiFastPolicy.removeUser"]').trigger('click')
    expect((wrapper.emitted('update:modelValue')!.at(-1)![0] as ReturnType<typeof cacheReadSettingsFromExtra>).exemptUserIds).toHaveLength(99)
    wrapper.unmount()
  })
  it('requires an explicit switch and keeps mode drafts when switching', async () => {
    const wrapper = mount(CacheReadSettings, { props: { modelValue: cacheReadSettingsFromExtra() } })
    expect(wrapper.find('[role="radiogroup"]').exists()).toBe(false)
    await wrapper.get('[data-testid="cache-read-enabled"]').trigger('click')
    let state = (wrapper.emitted('update:modelValue')!.at(-1)![0]) as ReturnType<typeof cacheReadSettingsFromExtra>
    expect(state.enabled).toBe(true)
    state = { ...state, multiplierMin: .9, multiplierMax: .98, subtractMin: 10, subtractMax: 30 }
    await wrapper.setProps({ modelValue: state })
    await wrapper.get('input[value="multiplier"]').setValue(true)
    state = wrapper.emitted('update:modelValue')!.at(-1)![0] as typeof state
    await wrapper.setProps({ modelValue: state })
    expect((wrapper.get('[data-testid="cache-read-multiplierMin"]').element as HTMLInputElement).value).toBe('0.9')
    await wrapper.get('input[value="subtract"]').setValue(true)
    state = wrapper.emitted('update:modelValue')!.at(-1)![0] as typeof state
    expect(state.multiplierMax).toBe(.98)
    await wrapper.setProps({ modelValue: state })
    expect((wrapper.get('[data-testid="cache-read-subtractMin"]').element as HTMLInputElement).value).toBe('10')
    wrapper.unmount()
  })

  it('shows active validation errors', () => {
    const wrapper = mount(CacheReadSettings, { props: { modelValue: { ...cacheReadSettingsFromExtra(), enabled: true, mode: 'subtract', subtractMin: 20, subtractMax: 10 } } })
    expect(wrapper.get('[role="alert"]').text()).toBe('cacheBilling.invalidSubtract')
    wrapper.unmount()
  })
})
