import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/video'
import PlazaModelPricingTable from '../PlazaModelPricingTable.vue'
import PlazaVideoPricingTable from '../PlazaVideoPricingTable.vue'
import type { PlazaModel } from '@/api/modelPlaza'
import type { VideoPriceRule } from '@/types'
import { videoModelGuide } from '../videoModelGuide'

const global = () => ({ plugins: [createPinia(), createI18n({ legacy: false, locale: 'zh', messages: { zh } })] })
function model(rules: VideoPriceRule[]): PlazaModel {
  return { name: 'video-test', platform: 'openai', official_pricing: null,
    pricing: { billing_mode: 'video', input_price: null, output_price: null, cache_write_price: null, cache_read_price: null,
      image_input_price: null, image_output_price: null, per_request_price: null, intervals: [], video_price_rules: rules } }
}
const pair: VideoPriceRule[] = [
  { mode: 'per_second', unit_price: 0.6, resolution: '720p', min_duration: 4, max_duration: 15, has_reference_video: true, price_multiplier: 1.5 },
  { mode: 'per_second', unit_price: 0.6, resolution: '720p', min_duration: 4, max_duration: 15, has_reference_video: false }
]
function render(rules: VideoPriceRule[], rate = 1) {
  return mount(PlazaVideoPricingTable, { props: { models: [model(rules)], rate }, global: global() })
}
describe('compact video prices in model plaza', () => {
  it('shows public model remarks without changing normal prices or reference surcharges', () => {
    const item = { ...model(pair), name: 'seedance2.5' }
    const wrapper = mount(PlazaVideoPricingTable, { props: { models: [item], rate: 1 }, global: global() })
    const notes = wrapper.get('[data-testid="video-model-remarks"]').text()
    expect(notes).toContain('最多 30 张参考图')
    expect(notes).toContain('最多 10 个参考视频')
    expect(notes).toContain('4–15 秒')
    expect(wrapper.get('[data-testid="video-unit-price"]').text()).toBe('$0.60/秒')
    expect(wrapper.get('[data-testid="video-reference-surcharge"]').text()).toBe('参考视频 ×1.5')
    expect(wrapper.text()).not.toContain('无额外收费')
  })
  it('covers all known models with local restrictions and leaves unknown models unannotated', () => {
    const rows = [...videoModelGuide.map(doc => ({ ...model(pair), name: doc.model })), model(pair)]
    const wrapper = mount(PlazaVideoPricingTable, { props: { models: rows, rate: 1 }, global: global() })
    expect(wrapper.findAll('[data-testid="video-model-remarks"]')).toHaveLength(25)
    const row = (name: string) => wrapper.findAll('[data-testid="video-model-row"]').find(r => r.get('th').text().startsWith(name))!
    expect(row('muse-video').text()).toContain('固定 10 秒')
    expect(row('muse-video').text()).toContain('仅文生视频')
    expect(row('doubao-seedance-2-0-mini-260615').text()).toContain('仅文生视频')
    expect(row('grok-imagine-video-1.5').text()).toContain('需 1 张首帧图')
    expect(row('wan3.0-video-prime-p').text()).toContain('不支持参考视频')
    expect(row('video-test').find('[data-testid="video-model-remarks"]').exists()).toBe(false)
  })
  it('only exposes dated verification badges to administrators and hides them on role change', async () => {
    const annotated = model(pair)
    annotated.admin_video_verification = { status: 'caveat', recorded_at: '2026-11-10T11:45:00Z',
      tested_at: '2026-11-10T11:00:00Z', task_id: 'vidtask_evidence', note: '<b>720p returned for 1080p</b>' }
    const wrapper = mount(PlazaModelPricingTable, { props: { models: [annotated], rateMultiplier: 1 }, global: global() })
    expect(wrapper.find('[data-testid="video-verification"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain(annotated.admin_video_verification.note)
    await wrapper.setProps({ showAdminVerification: true })
    const badge = wrapper.get('[data-testid="video-verification"]')
    expect(badge.attributes('data-status')).toBe('caveat')
    expect(badge.text()).toContain('可用 · 规格差异')
    expect(badge.text()).toContain('19:00:00')
    expect(badge.find('b').exists()).toBe(false)
    expect(badge.get('a').attributes('href')).toBe('/admin/video-tasks?task=vidtask_evidence')
    expect(wrapper.get('[data-testid="video-verification-legend"]').text()).toContain('非实时状态')
    await wrapper.setProps({ showAdminVerification: false })
    expect(wrapper.find('[data-testid="video-verification"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="video-verification-legend"]').exists()).toBe(false)
  })
  it('does not invent tests or task links for an untested model', () => {
    const annotated = model(pair)
    annotated.admin_video_verification = { status: 'untested', recorded_at: '2026-11-10T11:45:00Z', note: 'Budget limited' }
    const wrapper = mount(PlazaVideoPricingTable, { props: { models: [annotated], rate: 1, showAdminVerification: true }, global: global() })
    const badge = wrapper.get('[data-testid="video-verification"]')
    expect(badge.text()).toContain('尚未测试')
    expect(badge.text()).toContain('记录时间')
    expect(badge.find('a').exists()).toBe(false)
    expect(badge.text()).not.toContain('实测可用')
  })
  it('shows normal price once and the reference surcharge as a scoped hint', () => {
    const wrapper = render(pair)
    expect(wrapper.findAll('[data-testid="video-price-spec"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="video-unit-price"]').text()).toBe('$0.60/秒')
    expect(wrapper.text()).not.toContain('$0.90')
    expect(wrapper.get('[data-testid="video-reference-surcharge"]').text()).toBe('参考视频 ×1.5')
    expect(wrapper.get('[data-testid="video-reference-surcharge"]').attributes('title')).toContain('仅含参考视频')
    expect(wrapper.text()).toContain('4–15 秒')
    expect(wrapper.text()).not.toContain('无参考视频')
  })
  it.each([
    { independent: false, own: 3, user: 0.5, price: '$0.30' },
    { independent: true, own: 2, user: 0.5, price: '$1.20' },
    { independent: true, own: 0, user: 0.5, price: '$0.00' },
  ])('applies the effective rate once to normal price: $price', ({ independent, own, user, price }) => {
    const wrapper = mount(PlazaModelPricingTable, { props: { models: [model(pair)], rateMultiplier: 4, userRateMultiplier: user,
      videoRateIndependent: independent, videoRateMultiplier: own }, global: global() })
    expect(wrapper.get('[data-testid="video-unit-price"]').text()).toBe(price + '/秒')
    expect(wrapper.text()).not.toContain('$$')
    expect(wrapper.get('[data-testid="video-reference-surcharge"]').text()).toContain('×1.5')
    expect(wrapper.find('.plaza-pricing-table').exists()).toBe(false)
  })
  it('keeps all resolutions in the same model row with no invented duration', () => {
    const wrapper = render(['480p', '720p', '1080p'].map(resolution => ({ mode: 'per_second', unit_price: 0.096, resolution })))
    expect(wrapper.findAll('[data-testid="video-model-row"]')).toHaveLength(1)
    expect(wrapper.findAll('[data-testid="video-price-spec"]')).toHaveLength(3)
    expect(wrapper.text()).toContain('$0.096')
    expect(wrapper.text()).not.toContain('0–')
    expect(wrapper.find('[data-testid="video-reference-surcharge"]').exists()).toBe(false)
  })
  it('keeps explicit zero and per-request units', () => {
    const wrapper = render([{ mode: 'per_request', unit_price: 0 }])
    expect(wrapper.get('[data-testid="video-unit-price"]').text()).toBe('$0.00/次')
  })
  it('does not invent an ordinary price for a reference-only rule', () => {
    const wrapper = render([pair[0]])
    expect(wrapper.get('[data-testid="video-unit-price"]').text()).toBe('$0.90/秒')
    expect(wrapper.text()).toContain('含参考视频')
    expect(wrapper.text()).toContain('已含 1.5 倍')
    expect(wrapper.find('[data-testid="video-reference-surcharge"]').exists()).toBe(false)
  })
  it.each([
    { price_multiplier: 2, has_reference_video: undefined, price: '$0.40' },
    { price_multiplier: 0, has_reference_video: true, price: '$0.00' },
  ])('retains advanced multiplier semantics: $price', ({ price_multiplier, has_reference_video, price }) => {
    const wrapper = render([{ mode: 'per_request', unit_price: 0.1, price_multiplier, has_reference_video }], 2)
    expect(wrapper.get('[data-testid="video-unit-price"]').text()).toBe(price + '/次')
    expect(wrapper.find('[data-testid="video-reference-surcharge"]').exists()).toBe(false)
  })
  it('does not combine rules with different audio, quality or input conditions', () => {
    const wrapper = render([{ ...pair[0], generate_audio: true, quality: 'pro', input_mode: 'image' }, pair[1]])
    expect(wrapper.findAll('[data-testid="video-price-spec"]')).toHaveLength(2)
    expect(wrapper.text()).toContain('含音频')
    expect(wrapper.text()).toContain('图生视频')
    expect(wrapper.text()).toContain('pro')
    expect(wrapper.text()).toContain('无参考视频')
  })
  it('preserves nonadjacent and overlapping first-match rule order', () => {
    const wrapper = render([pair[0], { mode: 'per_second', unit_price: 0.2 }, pair[1]])
    expect(wrapper.findAll('[data-testid="video-unit-price"]').map(e => e.text())).toEqual(['$0.90/秒', '$0.20/秒', '$0.60/秒'])
    expect(wrapper.find('[data-testid="video-reference-surcharge"]').exists()).toBe(false)
  })
  it('does not mutate the source catalogue', () => {
    const original = JSON.stringify(pair)
    render(pair)
    expect(JSON.stringify(pair)).toBe(original)
  })
})
