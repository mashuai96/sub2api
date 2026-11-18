import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import CacheReadBillingDetails from '../CacheReadBillingDetails.vue'
import type { CacheReadBillingAudit, CacheReadMode } from '@/utils/cacheReadSettings'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key === 'cacheBilling.percentagePoints' ? ' percentage points' : key }) }))

describe('CacheReadBillingDetails', () => {
  it.each<[CacheReadMode, number, string]>([
    ['cap', 70, '70%'], ['multiplier', .75, '0.75x'], ['subtract', 15, '15 percentage points'],
  ])('distinguishes the unit for %s', (mode, selected, unit) => {
    const tokens = { input_tokens: 2000, cache_read_tokens: 8000, cache_write_tokens: 0, output_tokens: 10, image_input_tokens: 0, image_cache_read_tokens: 0 }
    const audit: CacheReadBillingAudit = {
      version: 1, event_id: 'synthetic', sample: .5, selected_value: selected,
      policy: { enabled: true, mode, cap_percent: 70, jitter_percent: 0, multiplier_min: .75, multiplier_max: .75, subtract_min_percent: 15, subtract_max_percent: 15 },
      original_usage: {}, original: tokens, before: tokens, billed: { ...tokens, input_tokens: 3500, cache_read_tokens: 6500 },
    }
    const wrapper = mount(CacheReadBillingDetails, { props: { audit } })
    expect(wrapper.text()).toContain(unit)
    expect(wrapper.text()).toContain('cacheBilling.original')
    expect(wrapper.text()).toContain('cacheBilling.billed')
    wrapper.unmount()
  })
})
