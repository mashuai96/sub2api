import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/video'
import ChannelVideoPriceRulesField from '../ChannelVideoPriceRulesField.vue'
import type { VideoPriceRule } from '@/types'

const base: VideoPriceRule = { model: 'seedance2.5', mode: 'per_second', resolution: '720p', unit_price: 0.6 }
function editor(rules: VideoPriceRule[] = [base]) {
  return mount(ChannelVideoPriceRulesField, { props: { modelValue: rules, models: ['seedance2.5'] },
    global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })] } })
}
function field(wrapper: ReturnType<typeof editor>, text: string) {
  return wrapper.findAll('label').find(l => l.text().startsWith(text))!
}
function lastRules(wrapper: ReturnType<typeof editor>) {
  return wrapper.emitted('update:modelValue')?.at(-1)?.[0] as VideoPriceRule[]
}

describe('channel video spec editor', () => {
  it('shows only specification fields without repeated models and never writes on mount', () => {
    const wrapper = editor()
    expect(wrapper.findAll('[data-testid="video-spec"]')).toHaveLength(1)
    expect(wrapper.findAll('input[type="text"]')).toHaveLength(0)
    expect(wrapper.text()).not.toContain('画质')
    expect(wrapper.text()).not.toContain('生成音频')
    expect(wrapper.text()).not.toContain('输入模式')
    expect(wrapper.text()).toContain('分辨率')
    expect(wrapper.text()).toContain('最长时长')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
  it('checking adds a 1.5x reference-only rule; unchecking restores the base price', async () => {
    const wrapper = editor()
    await wrapper.get('input[type="checkbox"]').setValue(true)
    expect(lastRules(wrapper)).toEqual([
      { mode: 'per_second', resolution: '720p', unit_price: 0.6, has_reference_video: true, price_multiplier: 1.5 },
      { mode: 'per_second', resolution: '720p', unit_price: 0.6, has_reference_video: false },
    ])
    await wrapper.setProps({ modelValue: lastRules(wrapper) })
    expect(field(wrapper, '含参考视频收费倍率').get('input').element.value).toBe('1.5')
    await wrapper.get('input[type="checkbox"]').setValue(false)
    expect(lastRules(wrapper)).toEqual([{ mode: 'per_second', resolution: '720p', unit_price: 0.6 }])
  })
  it('loads paired rules as one spec and preserves the original until edited', () => {
    const wrapper = editor([{ ...base, has_reference_video: true, price_multiplier: 2 }, { ...base, has_reference_video: false }])
    expect(wrapper.findAll('[data-testid="video-spec"]')).toHaveLength(1)
    expect(wrapper.get('input[type="checkbox"]').element.checked).toBe(true)
    expect(field(wrapper, '含参考视频收费倍率').get('input').element.value).toBe('2')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
  it('rejects blank prices and invalid duration without switching away from the invalid draft', async () => {
    const wrapper = editor()
    await field(wrapper, '单价').get('input').setValue('')
    expect(wrapper.emitted('validity')?.at(-1)).toEqual([false])
    await wrapper.findAll('button')[1].trigger('click')
    expect(wrapper.find('[data-testid="video-price-rules"]').exists()).toBe(false)
    await field(wrapper, '单价').get('input').setValue('0')
    expect(lastRules(wrapper)[0].unit_price).toBe(0)
    await field(wrapper, '最短时长').get('input').setValue('10')
    await field(wrapper, '最长时长').get('input').setValue('4')
    expect(wrapper.emitted('validity')?.at(-1)).toEqual([false])
    await field(wrapper, '最长时长').get('input').setValue('15')
    expect(wrapper.emitted('validity')?.at(-1)).toEqual([true])
    expect(lastRules(wrapper)[0]).toMatchObject({ min_duration: 10, max_duration: 15 })
  })
  it('requires a multiplier above one only when surcharge is checked', async () => {
    const wrapper = editor()
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await field(wrapper, '含参考视频收费倍率').get('input').setValue('1')
    expect(wrapper.emitted('validity')?.at(-1)).toEqual([false])
    await wrapper.get('input[type="checkbox"]').setValue(false)
    expect(wrapper.emitted('validity')?.at(-1)).toEqual([true])
    expect(lastRules(wrapper)[0].price_multiplier).toBeUndefined()
  })
  it('preserves unconditional multipliers and complex conditions in advanced mode', async () => {
    const rules = [{ ...base, price_multiplier: 1.5, generate_audio: true }]
    const wrapper = editor(rules)
    expect(wrapper.find('[data-testid="video-price-rules"]').exists()).toBe(true)
    expect(wrapper.findAll('button')[0].attributes('disabled')).toBeDefined()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    await field(wrapper, '单价').get('input').setValue('0.7')
    expect(lastRules(wrapper)[0]).toMatchObject({ unit_price: 0.7, price_multiplier: 1.5, generate_audio: true })
  })
  it('changes common units and moves/deletes entire specifications including their pair', async () => {
    const wrapper = editor([base, { ...base, resolution: '480p', unit_price: 0.3 }])
    await field(wrapper, '计费方式').get('select').setValue('per_request')
    expect(lastRules(wrapper).every(r => r.mode === 'per_request')).toBe(true)
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await wrapper.findAll('[aria-label="规则下移"]')[0].trigger('click')
    expect(lastRules(wrapper).map(r => r.unit_price)).toEqual([0.3, 0.6, 0.6])
    await wrapper.findAll('[aria-label="删除"]')[1].trigger('click')
    expect(lastRules(wrapper)).toEqual([{ mode: 'per_request', resolution: '480p', unit_price: 0.3 }])
  })
  it('rechecks model restrictions when the parent model list changes', async () => {
    const wrapper = editor()
    await wrapper.setProps({ models: ['seedance2.5', 'other'] })
    expect(wrapper.find('[data-testid="video-price-rules"]').exists()).toBe(true)
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
  it('blocks adding more specifications when all backend rule slots are taken', async () => {
    const rules = Array.from({ length: 50 }, () => [
      { ...base, has_reference_video: true, price_multiplier: 1.5 }, { ...base, has_reference_video: false },
    ]).flat()
    const wrapper = editor(rules)
    expect(wrapper.get('[aria-label="添加规格"]').attributes('disabled')).toBeDefined()
    expect(wrapper.findAll('[data-testid="video-spec"]')).toHaveLength(50)
  })
})
