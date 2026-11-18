import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import VideoPriceRulesField from '../VideoPriceRulesField.vue'
import type { VideoPriceRule } from '@/types'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

function editor(initial: VideoPriceRule[] = []) {
  return mount(VideoPriceRulesField, { props: { modelValue: initial } })
}
describe('VideoPriceRulesField', () => {
  it('blocks invalid JSON and cannot silently discard invalid input by switching modes', async () => {
    const wrapper = editor([{ mode: 'per_second', unit_price: 0.2 }])
    await wrapper.findAll('button')[1].trigger('click')
    await wrapper.get('textarea').setValue('{broken')
    expect(wrapper.emitted('validity')?.at(-1)).toEqual([false])
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    await wrapper.findAll('button')[0].trigger('click')
    expect(wrapper.find('textarea').exists()).toBe(true)
  })
  it('restores validity after correction and preserves quality and duration', async () => {
    const wrapper = editor()
    await wrapper.findAll('button')[1].trigger('click')
    await wrapper.get('textarea').setValue('[{"mode":"per_second","unit_price":-1}]')
    expect(wrapper.emitted('validity')?.at(-1)).toEqual([false])
    const rules = [{ model: 'video-model', quality: 'high', resolution: '1080p', min_duration: 5,
      max_duration: 10, mode: 'per_second', unit_price: 0.2 }]
    await wrapper.get('textarea').setValue(JSON.stringify(rules))
    expect(wrapper.emitted('validity')?.at(-1)).toEqual([true])
    expect(wrapper.emitted('update:modelValue')?.at(-1)?.[0]).toEqual(rules)
  })
  it('keeps duplicate matches in original order and handles numeric v-model values', async () => {
    const rules: VideoPriceRule[] = [
      { model: '*', mode: 'per_second', unit_price: 2 },
      { model: 'video', quality: 'high', mode: 'per_second', unit_price: 3 },
      { model: '*', mode: 'per_second', unit_price: 4 },
    ]
    const wrapper = editor(rules)
    const prices = wrapper.findAll('input[type="number"][required]')
    expect(prices).toHaveLength(3)
    await prices[1].setValue('0')
    const updated = wrapper.emitted('update:modelValue')?.at(-1)?.[0] as VideoPriceRule[]
    expect(updated.map(r => r.unit_price)).toEqual([2, 0, 4])
    expect(updated[1].quality).toBe('high')
    await prices[1].setValue('')
    expect(wrapper.emitted('validity')?.at(-1)).toEqual([false])
  })
  it('moves exactly one rule without merging it', async () => {
    const wrapper = editor([{ mode: 'per_request', unit_price: 2 }, { mode: 'per_request', unit_price: 3 }])
    await wrapper.findAll('[aria-label="video.moveDown"]')[0].trigger('click')
    const rules = wrapper.emitted('update:modelValue')?.at(-1)?.[0] as VideoPriceRule[]
    expect(rules.map(r => r.unit_price)).toEqual([3, 2])
  })
  it('stores a reference-video multiplier without requiring audio', async () => {
    const wrapper = editor([{ model: 'video', mode: 'per_second', unit_price: 0.1 }])
    const reference = wrapper.findAll('label').find(label => label.text().startsWith('video.hasReferenceVideo'))!
    await reference.get('select').setValue('true')
    const multiplier = wrapper.findAll('label').find(label => label.text().startsWith('video.priceMultiplier'))!
    await multiplier.get('input').setValue('1.5')
    const rules = wrapper.emitted('update:modelValue')?.at(-1)?.[0] as VideoPriceRule[]
    expect(rules[0]).toMatchObject({ has_reference_video: true, price_multiplier: 1.5, unit_price: 0.1 })
    expect(rules[0].generate_audio).toBeUndefined()
    expect(wrapper.emitted('validity')?.at(-1)).toEqual([true])
  })
  it.each([
    '[{"mode":"per_second","unit_price":1,"model":2}]',
    '[{"mode":"per_second","unit_price":1,"min_duration":1.5}]',
    '[{"mode":"per_second","unit_price":1,"min_duration":10,"max_duration":2}]',
    '[{"mode":"per_second","unit_price":"0"}]',
    '[{"mode":"per_second"}]',
    '[{"mode":"per_second","unit_price":null}]',
    '[{"mode":"per_second","unit_price":1,"resolution":"4k"}]',
  ])('rejects malformed rules %s', async (input) => {
    const wrapper = editor()
    await wrapper.findAll('button')[1].trigger('click')
    await wrapper.get('textarea').setValue(input)
    expect(wrapper.emitted('validity')?.at(-1)).toEqual([false])
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
})
