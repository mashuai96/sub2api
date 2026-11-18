import { mount, flushPromises } from '@vue/test-utils'
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { reactive } from 'vue'
import { createI18n } from 'vue-i18n'
import ChannelOverviewView from '../ChannelOverviewView.vue'
import help from '@/i18n/locales/zh/channelHelp'
const mocks = vi.hoisted(() => ({ get: vi.fn(), auth: { user: { id: 1 } } }))
vi.mock('@/api/plazaStatus', () => ({ getPlazaStatus: mocks.get }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => mocks.auth }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }) }))
const metrics = { completed: 0, failed: 0, pending: 0, success_rate: null, average_seconds: null, last_at: null, state: 'unknown' }
const fixture = () => ({ generated_at: '2026-11-11T01:00:00Z', window_start: '2026-11-11T00:00:00Z', slot_minutes: 5, groups: [{ ...metrics, id: 1, name: 'Visible group', models: [{ ...metrics, name: 'wan3.0-video', platform: 'openai' }], timeline: Array(12).fill(metrics) }] })
function render() { return mount(ChannelOverviewView, { global: { plugins: [createI18n({ legacy: false, locale: 'zh', missingWarn: false, messages: { zh: help } })], stubs: { HelpPageLayout: { template: '<div><slot /></div>' }, Icon: true, RouterLink: { template: '<a><slot /></a>' } } } }) }
beforeEach(() => { vi.useFakeTimers(); vi.clearAllMocks(); mocks.get.mockResolvedValue(fixture()); mocks.auth = reactive({ user: { id: 1 } }) })
afterEach(() => { vi.useRealTimers() })
describe('public video channel status', () => {
  it('keeps no data distinct from 100% healthy and changes window', async () => {
    const w = render(); await flushPromises()
    expect(w.text()).toContain('暂无数据'); expect(w.text()).not.toContain('100.0%')
    await w.findAll('button').find(b => b.text() === '最近 24 小时')!.trigger('click'); await flushPromises()
    expect(mocks.get.mock.lastCall?.[0]).toBe('24h')
    await w.get('input').setValue('does-not-exist'); expect(w.findAll('[data-testid="status-group"]')).toHaveLength(0)
    w.unmount(); expect(mocks.get.mock.lastCall?.[1].aborted).toBe(true)
  })
  it('discards previous data on refresh failure and account change', async () => {
    const w = render(); await flushPromises(); expect(w.text()).toContain('Visible group')
    mocks.get.mockRejectedValue(new Error('offline')); await vi.advanceTimersByTimeAsync(60000); await flushPromises()
    expect(w.find('[role="alert"]').exists()).toBe(true); expect(w.text()).not.toContain('Visible group')
    mocks.get.mockResolvedValue(fixture()); await vi.advanceTimersByTimeAsync(60000); await flushPromises()
    mocks.get.mockImplementation(() => new Promise(() => {})); mocks.auth.user.id = 2; await flushPromises()
    expect(w.text()).not.toContain('Visible group'); w.unmount()
  })
})
