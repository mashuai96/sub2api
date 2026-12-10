import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, enableAutoUnmount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { reactive, defineComponent } from 'vue'
import AppLayout from '../AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import WorkspaceGlyph from '@/components/workspace/WorkspaceGlyph.vue'

const fixtures = vi.hoisted(() => ({ auth: { isAdmin: false, isObserver: false, user: { role: 'user' } }, app: { sidebarCollapsed: false, siteName: '日月AI' }, route: { path: '/connect' } }))
vi.mock('@/stores', () => ({ useAppStore: () => fixtures.app }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => fixtures.auth }))
vi.mock('@/stores/onboarding', () => ({ useOnboardingStore: () => ({ setReplayCallback: vi.fn() }) }))
vi.mock('@/composables/useOnboardingTour', () => ({ useOnboardingTour: () => ({ replayTour: vi.fn() }) }))
vi.mock('vue-router', () => ({ useRoute: () => fixtures.route }))
vi.mock('../AppHeader.vue', () => ({ default: { props: ['workspace', 'management'], template: '<header :data-workspace="workspace" :data-management="management" />' } }))
vi.mock('../AppSidebar.vue', () => ({ default: { props: ['workspace', 'management'], template: '<aside :data-workspace="workspace" :data-management="management" />' } }))
enableAutoUnmount(afterEach)
beforeEach(() => { fixtures.auth = reactive({ isAdmin: false, isObserver: false, user: { role: 'user' } }); fixtures.app = reactive({ sidebarCollapsed: false, siteName: '日月AI' }); fixtures.route = reactive({ path: '/connect' }) })
const global = { plugins: [createI18n({ legacy: false, locale: 'zh', messages: {} })], stubs: { RouterLink: { template: '<a><slot /></a>' } } }

describe('role-independent workspace content', () => {
  it.each(['admin', 'observer'])('styles new pages for %s while retaining its native navigation', role => {
    fixtures.auth.isAdmin = role === 'admin'; fixtures.auth.isObserver = role === 'observer'; fixtures.auth.user.role = role
    const wrapper = mount(AppLayout, { props: { workspaceContent: true }, slots: { default: '<section class="panel">Fixture content</section>' }, global })
    expect(wrapper.classes()).toContain('management-console')
    expect(wrapper.classes()).not.toContain('customer-console')
    expect(wrapper.get('aside').attributes('data-management')).toBe('true')
    expect(wrapper.get('aside').attributes('data-workspace')).toBe('false')
    expect(wrapper.get('main > .customer-console').text()).toContain('Fixture content')
    expect(wrapper.findAll('.panel')).toHaveLength(1)
  })
  it('keeps full customer styling and does not nest a second customer shell', () => {
    const wrapper = mount(AppLayout, { props: { workspaceContent: true }, slots: { default: '<div class="panel">Content</div>' }, global })
    expect(wrapper.classes()).toContain('customer-console')
    expect(wrapper.get('aside').attributes('data-workspace')).toBe('true')
    expect(wrapper.find('[data-workspace-content]').exists()).toBe(false)
  })
  it('keeps workspace typography confined to personal pages, including when collapsed', async () => {
    fixtures.auth.isAdmin = true; fixtures.auth.user.role = 'admin'; fixtures.route.path = '/admin/users'
    const wrapper = mount(AppLayout, { slots: { default: '<table><tbody><tr><td>Native table</td></tr></tbody></table>' }, global })
    expect(wrapper.find('main .customer-console').exists()).toBe(false)
    fixtures.app.sidebarCollapsed = true; await wrapper.vm.$nextTick()
    expect(wrapper.classes()).toContain('management-collapsed')
    expect(wrapper.get('table').text()).toBe('Native table')
  })
  it('passes management appearance through teleported dialogs without losing close events', async () => {
    fixtures.auth.isAdmin = true; fixtures.auth.user.role = 'admin'
    const close = vi.fn()
    const Content = defineComponent({ components: { BaseDialog }, setup: () => ({ close }), template: '<BaseDialog :show="true" title="Local dialog" @close="close"><button>Native action</button></BaseDialog>' })
    const wrapper = mount(AppLayout, { slots: { default: Content }, global: { ...global, stubs: { ...global.stubs, Teleport: true } } })
    expect(wrapper.get('[role="dialog"]').classes()).toContain('management-dialog')
    await wrapper.get('[aria-label="Close modal"]').trigger('click')
    expect(close).toHaveBeenCalledOnce()
  })
  it('gives shared glyphs a safe standalone size and stroke without any shell', () => {
    const wrapper = mount(WorkspaceGlyph, { props: { name: 'check' } })
    expect(wrapper.get('svg').attributes()).toMatchObject({ width: '19', height: '19', fill: 'none', stroke: 'currentColor' })
  })
  it('keeps customer dialog styling when teleported without management styling', async () => {
    const close = vi.fn()
    const Content = defineComponent({ components: { BaseDialog }, setup: () => ({ close }), template: '<BaseDialog :show="true" title="Customer dialog" @close="close"><button>Save key</button></BaseDialog>' })
    const wrapper = mount(AppLayout, { slots: { default: Content }, global: { ...global, stubs: { ...global.stubs, Teleport: true } } })
    expect(wrapper.get('[role="dialog"]').classes()).toContain('customer-dialog')
    expect(wrapper.get('[role="dialog"]').classes()).not.toContain('management-dialog')
    await wrapper.get('[aria-label="Close modal"]').trigger('click')
    expect(close).toHaveBeenCalledOnce()
  })
})
