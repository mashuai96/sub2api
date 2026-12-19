import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import GatewayHealth from '../GatewayHealthView.vue'

const get = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin/ops', () => ({ getGatewayHealth: get }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot/></main>' } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (s: string) => s, te: () => false, locale: { value: 'en' } }) }))

const show = () => mount(GatewayHealth, { global: { stubs: { RouterLink: true } } })
const fixture = (model: string) => ({
  audit: 'missing', runtime: { audit_skipped: 20 },
  history: { events: 5, monitor: 2, counts: { clarification: 4, stream_5xx: 1 },
    routes: [{ model, events: 5, monitor: 2, key_id: 211, account_id: 44, group_id: 19, reason: 'history', outcome: 'clarification' }],
    pending: [{ fingerprint: 'sample-trace', status: '200' }] }
})
beforeEach(() => get.mockReset())
it('keeps the selected time window and shows reviews independently of the route filter', async () => {
  let finish!: (data: unknown) => void
  get.mockReturnValueOnce(new Promise(resolve => { finish = resolve })).mockResolvedValueOnce(fixture('chosen'))
  const view = show()
  await view.findAll('button')[1].trigger('click')
  await flushPromises()
  expect(get.mock.calls[0][1].aborted).toBe(true)
  finish(fixture('obsolete'))
  await flushPromises()
  expect(view.text()).toContain('chosen')
  expect(view.text()).not.toContain('obsolete')
  expect(view.text()).toContain('audit_skipped')
  await view.find('input').setValue('not-matching')
  expect(view.text()).not.toContain('chosen')
  expect(view.text()).toContain('sample-trace')
  view.unmount()
})
it('does not render unavailable data as zero events', async () => {
  get.mockRejectedValueOnce(new Error('not available'))
  const view = show()
  await flushPromises()
  expect(view.find('[role=alert]').text()).toContain('loadError')
  expect(view.find('table').exists()).toBe(false)
  view.unmount()
})
