import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import UsageTable from '../UsageTable.vue'
import { observerUsageContext } from '../observerUsageContext'

vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: {
  usage_show_cache_rate: true, usage_show_cache_rate_to_users: true,
} }) }))
vi.mock('vue-i18n', async original => ({ ...await original<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key }) }))

const row = {
  id: 1, model: 'fixture', input_tokens: 360, output_tokens: 30,
  cache_read_tokens: 2640, cache_creation_tokens: 0, actual_cost: 0.0002568,
  total_cost: 0.001284, account_stats_cost: 0.00117, account_rate_multiplier: 0.1,
  cache_read_billing: {
    version: 1, event_id: 'cache-fixture', sample: 0, selected_value: 2,
    policy: { enabled: true, mode: 'subtract', cap_percent: 100, jitter_percent: 0,
      multiplier_min: 1, multiplier_max: 1, subtract_min_percent: 2, subtract_max_percent: 2 },
    original_usage: {},
    original: { input_tokens: 300, cache_read_tokens: 2700, cache_write_tokens: 0, output_tokens: 30, image_input_tokens: 0, image_cache_read_tokens: 0 },
    before: { input_tokens: 300, cache_read_tokens: 2700, cache_write_tokens: 0, output_tokens: 30, image_input_tokens: 0, image_cache_read_tokens: 0 },
    billed: { input_tokens: 360, cache_read_tokens: 2640, cache_write_tokens: 0, output_tokens: 30, image_input_tokens: 0, image_cache_read_tokens: 0 },
  },
}
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => { wrappers.splice(0).forEach(w => w.unmount()); document.body.innerHTML = '' })

describe('settled customer usage and admin audit', () => {
  it.each(['admin', 'user', 'observer'] as const)('shows adjusted counters and limits original audit for %s', async audience => {
    const wrapper = mount(UsageTable, {
      attachTo: document.body,
      props: { data: [row], columns: [], cacheRateAudience: audience === 'user' ? 'user' : 'admin', showAccountBilling: audience === 'admin' },
      global: {
        provide: { [observerUsageContext as symbol]: audience === 'observer' },
        stubs: { DataTable: { props: ['data'], template: '<div><slot name="cell-tokens" :row="data[0]"/><slot name="cell-performance" :row="data[0]"/></div>' }, Icon: true, Teleport: true },
      },
    })
    wrappers.push(wrapper)
    expect(wrapper.get('[data-testid="latency-cache-rate"]').text()).toBe('88.0%')
    await wrapper.get('button[aria-label="usage.tokenDetails"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('360')
    expect(wrapper.text()).toContain('2,640')
    const audit = wrapper.find('[data-testid="cache-read-billing-audit"]')
    expect(audit.exists()).toBe(audience === 'admin')
    if (audience === 'admin') {
      expect(audit.text()).toContain('300')
      expect(audit.text()).toContain('2,700')
    } else {
      expect(wrapper.text()).not.toContain('cacheBilling.auditTitle')
      expect(wrapper.text()).not.toContain('2,700')
    }
  })
})
