import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import KeyActionsMenu from '../KeyActionsMenu.vue'

enableAutoUnmount(afterEach)
afterEach(() => { document.body.innerHTML = '' })

function createMenu() {
  return mount(KeyActionsMenu, {
    attachTo: document.body,
    props: { id: 7, label: 'Demo key actions', text: 'More' },
    slots: { default: '<button role="menuitem">Configure</button><button role="menuitem" disabled>Import</button><button role="menuitem">Disable</button><button role="menuitem">Delete</button>' },
  })
}
describe('key action menu', () => {
  it('opens with the keyboard, skips disabled actions, and returns focus on Escape', async () => {
    const wrapper = createMenu()
    const trigger = wrapper.get('button')
    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await flushPromises()
    const menu = document.querySelector<HTMLElement>('[role="menu"]')!
    const buttons = menu.querySelectorAll('button')
    expect(trigger.attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(buttons[0])
    menu.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    expect(document.activeElement).toBe(buttons[2])
    menu.dispatchEvent(new KeyboardEvent('keydown', { key: 'End', bubbles: true }))
    expect(document.activeElement).toBe(buttons[3])
    menu.dispatchEvent(new KeyboardEvent('keydown', { key: 'Home', bubbles: true }))
    expect(document.activeElement).toBe(buttons[0])
    menu.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(trigger.element)
  })
  it('dispatches the selected action once and closes; viewport changes dismiss the menu', async () => {
    const wrapper = createMenu()
    const trigger = wrapper.get('button')
    await trigger.trigger('click'); await flushPromises()
    const button = document.querySelector<HTMLButtonElement>('[role="menu"] button')!
    const action = vi.fn(); button.addEventListener('click', action)
    button.click(); await flushPromises()
    expect(action).toHaveBeenCalledOnce()
    expect(trigger.attributes('aria-expanded')).toBe('false')
    await trigger.trigger('click'); await flushPromises()
    window.dispatchEvent(new Event('resize')); await flushPromises()
    expect(trigger.attributes('aria-expanded')).toBe('false')
    await trigger.trigger('click'); await flushPromises()
    window.dispatchEvent(new Event('scroll')); await flushPromises()
    expect(trigger.attributes('aria-expanded')).toBe('true')
    window.dispatchEvent(new WheelEvent('wheel')); await flushPromises()
    expect(trigger.attributes('aria-expanded')).toBe('false')
  })
})
