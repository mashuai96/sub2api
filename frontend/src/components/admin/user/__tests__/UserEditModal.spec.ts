import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import UserEditModal from '../UserEditModal.vue'
import type { UsageViewMode, UsageViewPreferenceMode } from '@/api/usageView'

const preference = (mode: UsageViewPreferenceMode = 'default', defaultMode: UsageViewMode = 'legacy_2_19_4') => ({
  mode, default_mode: defaultMode, effective_mode: mode === 'default' ? defaultMode : mode
})

const { update, getUsageView, reloadUsageView, updateUserAttributeValues, showSuccess, showError, auth } = vi.hoisted(() => ({
  update: vi.fn(),
  getUsageView: vi.fn(),
  reloadUsageView: vi.fn(),
  updateUserAttributeValues: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
  auth: { isSimpleMode: false, isAdmin: false, user: { id: 1 } }
}))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/stores/usageView', () => ({ useUsageViewStore: () => ({ load: reloadUsageView }) }))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    users: { update, getUsageView },
    userAttributes: { updateUserAttributeValues }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess, showError })
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard: vi.fn() })
}))

// useStepUp pulls in the API client, which needs the real i18n instance.
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${JSON.stringify(params)}` : key
  })
}))

const mountModal = (concurrency: number, overrides: Record<string, unknown> = {}) => mount(UserEditModal, {
  props: {
    show: true,
    user: { id: 7, email: 'user@example.test', username: 'user', notes: '', role: 'user', concurrency, rpm_limit: 0, ...overrides } as never
  },
  global: {
    stubs: {
      BaseDialog: {
        props: ['show', 'title'],
        template: '<div v-if="show"><slot /><slot name="footer" /></div>'
      },
      Select: {
        props: ['modelValue', 'options', 'searchable'],
        template: `<select data-test="role-select" :value="modelValue" @change="$emit('update:modelValue', $event.target.value)"><option value="user">user</option><option value="observer">observer</option><option value="admin">admin</option></select>`
      },
      ObserverGroupSelector: true,
      Icon: true,
      UserAttributeForm: true,
      ModerationUserPanel: true,
      TotpStepUpDialog: true
    }
  }
})

describe('UserEditModal concurrency', () => {
  beforeEach(() => {
    auth.isSimpleMode = false
    auth.isAdmin = false
    update.mockReset()
    updateUserAttributeValues.mockReset()
    showSuccess.mockReset()
    showError.mockReset()
    update.mockResolvedValue({})
  })

  // Regression coverage for issue #5977: the gateway treats concurrency <= 0 as
  // unlimited (AcquireUserSlot) and both the batch limits endpoint and the bulk
  // edit modal accept 0, so this dialog must not be the only place that rejects
  // it — doing so blocked every other edit on such a user.
  it('saves an unlimited (0) concurrency instead of blocking the whole form', async () => {
    const wrapper = mountModal(0)

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(showError).not.toHaveBeenCalled()
    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({ concurrency: 0 }))
    expect(wrapper.emitted('success')).toBeTruthy()
  })

  it('still rejects a negative concurrency', async () => {
    const wrapper = mountModal(3)

    await wrapper.get('[data-test="concurrency-input"]').setValue('-1')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(showError).toHaveBeenCalledWith('admin.users.concurrencyNonNegative')
    expect(update).not.toHaveBeenCalled()
  })

  it('shows three unchecked options only for a new observer promotion', async () => {
    const wrapper = mountModal(5)
    expect(wrapper.find('[data-test="observer-setup"]').exists()).toBe(false)
    await wrapper.get('[data-test="role-select"]').setValue('observer')
    const checkboxes = wrapper.findAll('[data-test="observer-setup"] input[type="checkbox"]')
    expect(checkboxes).toHaveLength(3)
    expect(checkboxes.every(input => !(input.element as HTMLInputElement).checked)).toBe(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update.mock.calls[0][1]).not.toHaveProperty('observer_setup')
  })

  it('submits each selected action without directly changing balance or concurrency', async () => {
    const wrapper = mountModal(5)
    await wrapper.get('[data-test="role-select"]').setValue('observer')
    for (const selector of ['observer-create-group', 'observer-revoke-public', 'observer-grant-resources']) {
      await wrapper.get(`[data-test="${selector}"]`).setValue(true)
    }
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({
      role: 'observer', concurrency: 5,
      observer_setup: { create_dedicated_group: true, revoke_public_groups: true, grant_resources: true }
    }))
    expect(update.mock.calls[0][1]).not.toHaveProperty('balance')
  })

  it('allows independent selection of the public-group restriction', async () => {
    const wrapper = mountModal(5)
    await wrapper.get('[data-test="role-select"]').setValue('observer')
    await wrapper.get('[data-test="observer-revoke-public"]').setValue(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update.mock.calls[0][1].observer_setup).toEqual({
      create_dedicated_group: false, revoke_public_groups: true, grant_resources: false
    })
  })

  it('requires a username when creating a dedicated group', async () => {
    const wrapper = mountModal(5, { username: ' ' })
    await wrapper.get('[data-test="role-select"]').setValue('observer')
    await wrapper.get('[data-test="observer-create-group"]').setValue(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledWith('admin.users.observerSetup.usernameRequired')
  })

  it('clears selections when changing role or reopening the dialog', async () => {
    const wrapper = mountModal(5)
    await wrapper.get('[data-test="role-select"]').setValue('observer')
    await wrapper.get('[data-test="observer-grant-resources"]').setValue(true)
    await wrapper.get('[data-test="role-select"]').setValue('user')
    await wrapper.get('[data-test="role-select"]').setValue('observer')
    expect((wrapper.get('[data-test="observer-grant-resources"]').element as HTMLInputElement).checked).toBe(false)
    await wrapper.get('[data-test="observer-grant-resources"]').setValue(true)
    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    expect((wrapper.get('[data-test="observer-grant-resources"]').element as HTMLInputElement).checked).toBe(false)
  })

  it('does not offer setup actions while editing an existing observer', () => {
    const wrapper = mountModal(5, { role: 'observer' })
    expect(wrapper.find('[data-test="observer-setup"]').exists()).toBe(false)
  })

  it('disables exclusive-group creation in simple mode', async () => {
    auth.isSimpleMode = true
    const wrapper = mountModal(5)
    await wrapper.get('[data-test="role-select"]').setValue('observer')
    expect((wrapper.get('[data-test="observer-create-group"]').element as HTMLInputElement).disabled).toBe(true)
    expect(wrapper.text()).toContain('admin.users.observerSetup.simpleModeHint')
  })

  it('preserves committed grants on retry after an attribute update fails', async () => {
    update.mockResolvedValue({ role: 'observer', concurrency: 1005, observer_group_ids: [41] })
    updateUserAttributeValues.mockRejectedValueOnce(new Error('attributes failed')).mockResolvedValueOnce({})
    const wrapper = mountModal(5)
    await wrapper.get('[data-test="role-select"]').setValue('observer')
    await wrapper.get('[data-test="observer-create-group"]').setValue(true)
    await wrapper.get('[data-test="observer-grant-resources"]').setValue(true)
    wrapper.findComponent({ name: 'UserAttributeForm' }).vm.$emit('update:modelValue', { 1: 'value' })
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('close')).toBeFalsy()
    expect(wrapper.find('[data-test="observer-setup"]').exists()).toBe(false)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update).toHaveBeenCalledTimes(2)
    expect(update.mock.calls[1][1]).toEqual(expect.objectContaining({ concurrency: 1005, observer_group_ids: [41] }))
    expect(update.mock.calls[1][1]).not.toHaveProperty('observer_setup')
    expect(wrapper.emitted('success')).toBeTruthy()
  })
})


describe('UserEditModal content moderation controls', () => {
  it('exposes the persisted controls for the selected user only to administrators', async () => {
    auth.isAdmin = true
    const wrapper = mountModal(1)
    await flushPromises()
    expect(wrapper.findComponent({ name: 'ModerationUserPanel' }).props('userId')).toBe(7)
    wrapper.unmount()
    auth.isAdmin = false
    const observer = mountModal(1)
    await flushPromises()
    expect(observer.findComponent({ name: 'ModerationUserPanel' }).exists()).toBe(false)
  })
})

describe('UserEditModal usage display version', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    auth.isAdmin = true
    auth.user = { id: 1 }
    getUsageView.mockReset().mockResolvedValue(preference())
    update.mockReset().mockResolvedValue({})
    updateUserAttributeValues.mockReset().mockResolvedValue({})
    reloadUsageView.mockResolvedValue(undefined)
  })

  it('reads the edited user and saves the chosen version only when the form is submitted', async () => {
    const wrapper = mountModal(2)
    await flushPromises()
    expect(getUsageView).toHaveBeenCalledWith(7)
    await wrapper.get('input[value="latest"]').setValue(true)
    expect(update).not.toHaveBeenCalled()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({ usage_view: 'latest' }))
    expect(reloadUsageView).not.toHaveBeenCalled()
    expect(wrapper.emitted('success')).toBeTruthy()
  })

  it('reloads the viewer only when editing that same user', async () => {
    const wrapper = mountModal(2, { id: 1, role: 'admin' })
    await flushPromises()
    await wrapper.get('input[value="latest"]').setValue(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(reloadUsageView).toHaveBeenCalledTimes(1)
  })

  it('reopens with the server value after a cancelled edit', async () => {
    const wrapper = mountModal(2)
    await flushPromises()
    await wrapper.get('input[value="latest"]').setValue(true)
    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    await flushPromises()
    expect((wrapper.get('input[value="default"]').element as HTMLInputElement).checked).toBe(true)
    expect(update).not.toHaveBeenCalled()
  })

  it('blocks save on a read failure and provides retry', async () => {
    getUsageView.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mountModal(2)
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('usageView.loadError')
    await wrapper.get('form').trigger('submit')
    expect(update).not.toHaveBeenCalled()
    await wrapper.get('[aria-label="usageView.retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update).toHaveBeenCalledTimes(1)
    expect(update.mock.calls[0][1]).not.toHaveProperty('usage_view')
  })

  it('keeps the modal open without changing the viewer when saving fails', async () => {
    update.mockRejectedValueOnce(new Error('save failed'))
    const wrapper = mountModal(2)
    await flushPromises()
    await wrapper.get('input[value="latest"]').setValue(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('success')).toBeFalsy()
    expect(wrapper.emitted('close')).toBeFalsy()
    expect(reloadUsageView).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledWith('save failed')
  })

  it('ignores a response for a previously edited user', async () => {
    let finish!: (value: { mode: string }) => void
    getUsageView.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = mountModal(2)
    const first = wrapper.props('user')!
    await wrapper.setProps({ user: { ...first, id: 8 } })
    await flushPromises()
    finish(preference('latest'))
    await flushPromises()
    expect((wrapper.get('input[value="default"]').element as HTMLInputElement).checked).toBe(true)
    expect(getUsageView).toHaveBeenLastCalledWith(8)
  })

  it('does not expose or submit the setting for observer editors', async () => {
    auth.isAdmin = false
    const wrapper = mountModal(2)
    await flushPromises()
    expect(wrapper.find('[data-testid="user-usage-view"]').exists()).toBe(false)
    expect(getUsageView).not.toHaveBeenCalled()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update.mock.calls[0][1]).not.toHaveProperty('usage_view')
  })

  it('shows default as selected even when the resolved system version is latest', async () => {
    getUsageView.mockResolvedValueOnce(preference('default', 'latest'))
    const wrapper = mountModal(2)
    await flushPromises()
    expect(wrapper.findAll('input[name="user-usage-view"]')).toHaveLength(3)
    expect((wrapper.get('input[value="default"]').element as HTMLInputElement).checked).toBe(true)
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(update.mock.calls[0][1]).not.toHaveProperty('usage_view')
  })

  it.each(['legacy_2_19_4', 'latest'] as const)('can clear an explicit %s override back to default', async mode => {
    getUsageView.mockResolvedValueOnce(preference(mode))
    const wrapper = mountModal(2)
    await flushPromises()
    expect((wrapper.get(`input[value="${mode}"]`).element as HTMLInputElement).checked).toBe(true)
    await wrapper.get('input[value="default"]').setValue(true)
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({ usage_view: 'default' }))
  })

  it('allows pinning classic even while the system default is already classic', async () => {
    const wrapper = mountModal(2)
    await flushPromises()
    await wrapper.get('input[value="legacy_2_19_4"]').setValue(true)
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({ usage_view: 'legacy_2_19_4' }))
  })

  it('does not close or submit attributes from a reopened edit while a self refresh is pending', async () => {
    let finish!: () => void
    reloadUsageView.mockReturnValueOnce(new Promise<void>(resolve => { finish = resolve }))
    const wrapper = mountModal(2, { id: 1, role: 'admin' })
    await flushPromises()
    await wrapper.get('input[value="latest"]').setValue(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(reloadUsageView).toHaveBeenCalledTimes(1)
    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    await flushPromises()
    wrapper.findComponent({ name: 'UserAttributeForm' }).vm.$emit('update:modelValue', { 1: 'new unsaved edit' })
    finish()
    await flushPromises()
    expect(updateUserAttributeValues).not.toHaveBeenCalled()
    expect(wrapper.emitted('close')).toBeFalsy()
    expect(wrapper.emitted('success')).toBeFalsy()
  })

  it('waits for a previous save before reading a reopened preference', async () => {
    let finish!: (value: Record<string, unknown>) => void
    update.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = mountModal(2)
    await flushPromises()
    await wrapper.get('input[value="latest"]').setValue(true)
    await wrapper.get('form').trigger('submit'); await flushPromises()
    await wrapper.setProps({ show: false }); await wrapper.setProps({ show: true })
    await flushPromises()
    expect(getUsageView).toHaveBeenCalledTimes(1)
    expect(wrapper.get('fieldset').attributes('disabled')).toBeDefined()
    getUsageView.mockResolvedValueOnce(preference('latest'))
    finish({}); await flushPromises()
    expect(getUsageView).toHaveBeenCalledTimes(2)
    expect((wrapper.get('input[value="latest"]').element as HTMLInputElement).checked).toBe(true)
    expect(wrapper.emitted('close')).toBeFalsy()
    await wrapper.get('input[value="default"]').setValue(true)
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(update).toHaveBeenLastCalledWith(7, expect.objectContaining({ usage_view: 'default' }))
  })

  it('rereads the committed preference after a pending save fails while reopened', async () => {
    let fail!: (reason: Error) => void
    update.mockReturnValueOnce(new Promise((_, reject) => { fail = reject }))
    const wrapper = mountModal(2)
    await flushPromises()
    await wrapper.get('input[value="latest"]').setValue(true)
    await wrapper.get('form').trigger('submit'); await flushPromises()
    await wrapper.setProps({ show: false }); await wrapper.setProps({ show: true })
    fail(new Error('offline')); await flushPromises()
    expect(getUsageView).toHaveBeenCalledTimes(2)
    expect((wrapper.get('input[value="default"]').element as HTMLInputElement).checked).toBe(true)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.emitted('close')).toBeFalsy()
  })
})
