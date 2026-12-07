import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { reactive } from 'vue'
import WorkspaceSidebar from '../WorkspaceSidebar.vue'

const state = vi.hoisted(() => ({ app: { siteName: '日月AI', siteLogo: '', mobileOpen: false, sidebarScrollTop: 0, cachedPublicSettings: {}, setMobileOpen: vi.fn() }, auth: { isSimpleMode: false, user: { balance: 12 } } }))
vi.mock('@/stores', () => ({ useAppStore: () => state.app, useAuthStore: () => state.auth }))
vi.mock('@/components/layout/FeatureSearch.vue', () => ({ default: { props: ['items'], template: '<button>搜索</button>' } }))
const originals = [
  ['/dashboard', '仪表盘'], ['/keys', 'API 密钥'], ['/usage', '使用记录'], ['/monitor', '渠道状态'],
  ['/pelican-showcase', '鹈鹕测智'], ['/purchase', '充值'], ['/orders', '我的订单'], ['/redeem', '兑换'],
  ['/lottery', '幸运抽奖'], ['/affiliate', '邀请返利'], ['/support-tickets', '网站工单'], ['/security-records', '安全记录'], ['/profile', '个人资料'], ['/custom/pool', 'CC号池状态'],
].map(([path, label]) => ({ path: path!, label: label! }))
const extras = [{ path: '/connect', label: '接入中心' }, { path: '/model-plaza?embedded=1', label: '模型广场' }, { path: '/playground', label: '网页体验台' }, { path: '/image-mcp', label: '图片 MCP' }]
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.clearAllMocks() })

describe('complete workspace navigation', () => {
  it('shows every original entry directly and keeps its order, icons, badges and navigation', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:pathMatch(.*)*', component: { template: '<div />' } }] })
    await router.push('/dashboard'); await router.isReady()
    const unread = reactive({ count: 2 })
    const items = originals.map(item => item.path === '/support-tickets' ? { ...item, badge: () => unread.count } : item.path.startsWith('/custom/') ? { ...item, iconSvg: '<svg viewBox="0 0 24 24"><rect width="24" height="24" fill="#008577"/><script>alert(1)</script></svg>' } : item)
    const wrapper = mount(WorkspaceSidebar, { props: { items: [items[0]!, ...extras, ...items.slice(1)] }, global: { plugins: [router, createI18n({ legacy: false, locale: 'zh', messages: {} })] } })
    wrappers.push(wrapper); await flushPromises()
    const links = wrapper.findAll('.workspace-navigation a')
    expect(links.map(link => link.attributes('aria-label'))).toEqual([...originals.map(item => item.label), ...extras.map(item => item.label)])
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(wrapper.get('[aria-label="网站工单"]').text()).toContain('2')
    unread.count = 105; await flushPromises()
    expect(wrapper.get('[aria-label="网站工单"]').text()).toContain('99+')
    expect(wrapper.get('[aria-label="CC号池状态"] rect').attributes('fill')).toBe('#008577')
    expect(wrapper.find('script').exists()).toBe(false)
    await wrapper.get('[aria-label="我的订单"]').trigger('click'); await flushPromises()
    expect(router.currentRoute.value.path).toBe('/orders')
    expect(state.app.setMobileOpen).toHaveBeenCalledWith(false)
    await wrapper.setProps({ items: items.filter(item => item.path !== '/lottery') }); await flushPromises()
    expect(wrapper.find('[aria-label="幸运抽奖"]').exists()).toBe(false)
  })
})
