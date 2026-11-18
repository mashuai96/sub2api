import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import PlazaFilterBar from '../PlazaFilterBar.vue'

function render(overrides = {}) {
  return mount(PlazaFilterBar, { props: {
    platforms: ['openai', 'anthropic'], groups: [
      { id: 62, name: 'Video', platform: 'openai', rate: 0 },
      { id: 63, name: 'Text', platform: 'anthropic', rate: 1.5 }
    ], rates: [0, 1.5], platform: 'all', groupId: 'all', rate: 'all', search: '', ...overrides
  }, global: { plugins: [createI18n({ legacy: false, locale: 'en', missingWarn: false, fallbackWarn: false })], stubs: { Icon: true } } })
}
describe('model plaza row filters', () => {
  it('emits numeric group and zero/decimal rates and allows clearing each filter', async () => {
    const wrapper = render(), groups = wrapper.get('[data-filter="group"]').findAll('button'), rates = wrapper.get('[data-filter="rate"]').findAll('button')
    await groups[1].trigger('click')
    await rates[1].trigger('click')
    await rates[2].trigger('click')
    await groups[0].trigger('click')
    expect(wrapper.emitted('update:groupId')).toEqual([[62], ['all']])
    expect(wrapper.emitted('update:rate')).toEqual([[0], [1.5]])
  })
  it('retains faceted disabled choices without blocking All', () => {
    const wrapper = render({ groupId: 62 })
    expect(wrapper.get('[data-filter="platform"]').findAll('button')[2].attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-filter="rate"]').findAll('button')[2].attributes('disabled')).toBeDefined()
    for (const row of wrapper.findAll('[role="group"]')) expect(row.get('button').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-filter="group"]').findAll('button')[1].attributes('aria-pressed')).toBe('true')
  })
  it('emits search changes and clears from its labelled icon button', async () => {
    const wrapper = render({ search: 'seedance' })
    await wrapper.get('input').setValue('veo')
    await wrapper.get('button[aria-label="common.clear"]').trigger('click')
    expect(wrapper.emitted('update:search')).toEqual([['veo'], ['']])
  })
})
