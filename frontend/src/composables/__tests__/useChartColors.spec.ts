import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { useChartColors } from '../useChartColors'

afterEach(() => document.documentElement.classList.remove('dark'))

describe('chart theme switching', () => {
  it('updates mounted charts when the existing theme control changes the root class', async () => {
    const wrapper = mount(defineComponent({
      setup() {
        const colors = useChartColors()
        return () => h('output', { 'data-text': colors.value.text, 'data-grid': colors.value.grid })
      }
    }))
    expect(wrapper.attributes('data-text')).toBe('#4d5e74')
    document.documentElement.classList.add('dark')
    await flushPromises()
    await nextTick()
    expect(wrapper.attributes('data-text')).toBe('#cbd5e1')
    expect(wrapper.attributes('data-grid')).toBe('#2b3c55')
    document.documentElement.classList.remove('dark')
    await flushPromises()
    await nextTick()
    expect(wrapper.attributes('data-text')).toBe('#4d5e74')
    wrapper.unmount()
  })

  it('uses the saved dark theme on first render and stops observing after unmount', async () => {
    document.documentElement.classList.add('dark')
    let colors: ReturnType<typeof useChartColors> | undefined
    const wrapper = mount(defineComponent({
      setup() { colors = useChartColors(); return () => h('div') }
    }))
    expect(colors?.value.text).toBe('#cbd5e1')
    wrapper.unmount()
    document.documentElement.classList.remove('dark')
    await flushPromises()
    expect(colors?.value.text).toBe('#cbd5e1')
  })
})
