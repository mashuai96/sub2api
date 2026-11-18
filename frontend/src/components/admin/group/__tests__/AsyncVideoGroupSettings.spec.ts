import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import AsyncVideoGroupSettings from '../AsyncVideoGroupSettings.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const saved = {
  video_pricing_mode: 'per_request', video_price_480p: 0.3,
  video_per_request_price_480p: 1.2,
  video_price_rules: [{ mode: 'per_second', unit_price: 0.7 }],
  video_max_inflight_per_user: 2, video_rate_independent: true, video_rate_multiplier: 1.1,
}

describe('asynchronous video group settings', () => {
  it('has one channel pricing entry and no legacy price inputs or rule editor', () => {
    const wrapper = mount(AsyncVideoGroupSettings, { props: { modelValue: saved, showMultiplier: true } })
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.find('textarea').exists()).toBe(false)
    expect(wrapper.findAll('input[type="number"]')).toHaveLength(2)
    expect(wrapper.text()).not.toContain('video.priceRules')
    const link = wrapper.get('[data-testid="video-channel-pricing-link"]')
    expect(link.attributes('href')).toBe('/admin/channels/pricing')
    expect(link.attributes('target')).toBe('_blank')
    expect(link.attributes('rel')).toContain('noopener')
    wrapper.unmount()
  })

  it('changes concurrency without modifying the saved legacy configuration', async () => {
    const wrapper = mount(AsyncVideoGroupSettings, { props: { modelValue: saved, showMultiplier: true } })
    await wrapper.get('input[type="number"]').setValue('3')
    expect(wrapper.emitted('update:modelValue')?.[0]?.[0]).toEqual({ ...saved, video_max_inflight_per_user: 3 })
    expect(saved.video_max_inflight_per_user).toBe(2)
    wrapper.unmount()
  })

  it('retains the multiplier controls and avoids a second native Grok multiplier', async () => {
    const wrapper = mount(AsyncVideoGroupSettings, { props: { modelValue: saved, showMultiplier: true } })
    await wrapper.get('input[type="checkbox"]').setValue(false)
    expect(wrapper.emitted('update:modelValue')?.[0]?.[0]).toEqual({ ...saved, video_rate_independent: false })
    await wrapper.setProps({ showMultiplier: false })
    expect(wrapper.findAll('input[type="number"]')).toHaveLength(1)
    expect(wrapper.find('input[type="checkbox"]').exists()).toBe(false)
    wrapper.unmount()
  })
})
