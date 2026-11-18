import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import AccountSmallInputSettings from '../AccountSmallInputSettings.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('AccountSmallInputSettings', () => {
  it('does not show an active threshold when disabled', () => {
    const wrapper = mount(AccountSmallInputSettings, { props: { modelValue: { enabled: false, threshold: 500 } } })
    expect(wrapper.find('[data-testid="small-input-threshold"]').exists()).toBe(false)
  })
  it('emits numeric edits and displays validation', async () => {
    const wrapper = mount(AccountSmallInputSettings, { props: { modelValue: { enabled: true, threshold: 500 } } })
    await wrapper.get('input[type="number"]').setValue('750')
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([{ enabled: true, threshold: 750 }])
    await wrapper.setProps({ modelValue: { enabled: true, threshold: 0 } })
    expect(wrapper.get('[role="alert"]').text()).toContain('invalidThreshold')
    expect(wrapper.get('input[type="number"]').attributes('aria-invalid')).toBe('true')
  })
  it('retains the threshold when toggled off', async () => {
    const wrapper = mount(AccountSmallInputSettings, { props: { modelValue: { enabled: true, threshold: 1200 } } })
    await wrapper.getComponent({ name: 'Toggle' }).vm.$emit('update:modelValue', false)
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([{ enabled: false, threshold: 1200 }])
  })
})
