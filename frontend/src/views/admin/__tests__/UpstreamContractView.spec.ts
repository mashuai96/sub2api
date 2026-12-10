import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import UpstreamContractView from '../UpstreamContractView.vue'
const mocks = vi.hoisted(() => ({ settings: vi.fn(), save: vi.fn(), events: vi.fn(), groups: vi.fn() }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('@/components/admin/operations/SmartOpsNav.vue', () => ({ default: { template: '<nav />' } }))
vi.mock('@/api/admin/upstreamContract', () => ({ upstreamContractAPI: mocks }))
vi.mock('@/api/admin/groups', () => ({ getAllIncludingInactive: mocks.groups }))
const config = { enabled: true, scope: 'selected', group_ids: [2], guidance: true, monitor: true }
const events = { items: [], total: 41, summary: [{ key: 'rejection', count: 40 }, { key: 'refusal', count: 1 }], reasons: [], health: { dropped: 0, write_failures: 0, oversized_payloads: 0, settings_available: true }, page: 1, page_size: 20 }
beforeEach(() => {
  vi.clearAllMocks()
  mocks.settings.mockResolvedValue(structuredClone(config))
  mocks.save.mockImplementation(async value => value)
  mocks.groups.mockResolvedValue([{ id: 1, name: 'CCmax', platform: 'anthropic', status: 'active' }, { id: 2, name: 'Other', platform: 'openai', status: 'inactive' }, { id: 3, name: 'CCmax backup', platform: 'anthropic', status: 'active' }])
  mocks.events.mockResolvedValue(structuredClone(events))
})
function button(w: ReturnType<typeof mount>, key: string) { return w.findAll('button').find(b => b.text() === key)! }
describe('upstream contract settings and events', () => {
  it('selects every filtered group while preserving hidden selections and saves exact IDs', async () => {
    const w = mount(UpstreamContractView); await flushPromises()
    await button(w, 'upstreamContract.settings').trigger('click')
    await w.get('[data-testid="group-search"]').setValue('ccmax')
    await button(w, 'upstreamContract.selectFiltered').trigger('click')
    await w.get('form').trigger('submit'); await flushPromises()
    expect(mocks.save).toHaveBeenCalledWith({ ...config, group_ids: [1, 2, 3] })
    await button(w, 'upstreamContract.clearFiltered').trigger('click')
    await w.get('form').trigger('submit'); await flushPromises()
    expect(mocks.save).toHaveBeenLastCalledWith(config)
    w.unmount()
  })
  it('blocks empty selected scope and keeps unsaved changes after a failed save', async () => {
    const w = mount(UpstreamContractView); await flushPromises()
    await button(w, 'upstreamContract.settings').trigger('click')
    await w.get('[data-group-id="2"]').setValue(false)
    await w.get('form').trigger('submit'); await flushPromises()
    expect(mocks.save).not.toHaveBeenCalled(); expect(w.text()).toContain('upstreamContract.emptySelection')
    await w.get('[data-group-id="1"]').setValue(true)
    mocks.save.mockRejectedValueOnce(new Error('offline'))
    await w.get('form').trigger('submit'); await flushPromises()
    expect(w.text()).toContain('upstreamContract.saveFailed')
    expect((w.get('[data-group-id="1"]').element as HTMLInputElement).checked).toBe(true)
    expect(w.get('[data-testid="active-scope"]').text()).toBe('Other')
    w.unmount()
  })
  it('disables saving after configuration load failure and shows monitoring failure instead of zero', async () => {
    mocks.settings.mockRejectedValue(new Error('offline')); mocks.events.mockRejectedValue(new Error('offline'))
    const w = mount(UpstreamContractView); await flushPromises()
    expect(w.get('[data-testid="save"]').attributes('disabled')).toBeDefined()
    expect(w.findAll('[role="alert"]').length).toBe(2)
    expect(w.text()).not.toContain('upstreamContract.noEventsHint')
    w.unmount()
  })
  it('keeps full-window totals while paging and resets pagination after a filter change', async () => {
    const w = mount(UpstreamContractView); await flushPromises()
    expect(w.text()).toContain('41'); expect(w.text()).toContain('40')
    const first = mocks.events.mock.calls[0][0]
    await button(w, 'upstreamContract.next').trigger('click'); await flushPromises()
    expect(mocks.events.mock.lastCall?.[0]).toMatchObject({ page: 2, start: first.start, end: first.end })
    await w.get('select[aria-label="upstreamContract.group"]').setValue(1); await flushPromises()
    expect(mocks.events.mock.lastCall?.[0]).toMatchObject({ page: 1, group_id: 1 })
    w.unmount()
  })
})
