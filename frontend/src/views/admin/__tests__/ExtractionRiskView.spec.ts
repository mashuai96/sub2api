import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import ExtractionRiskView from '../ExtractionRiskView.vue'
import { extractionRisk, type RiskSnapshot } from '@/api/admin/extractionRisk'
import apiClient from '@/api/client'

vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('@/api/client', () => ({ default: { get: vi.fn().mockResolvedValue({ data: [{ id: 1, name: 'Source', platform: 'openai' }] }) } }))
vi.mock('@/api/admin/extractionRisk', () => ({ extractionRisk: { get: vi.fn(), save: vi.fn(), release: vi.fn(), updatePin: vi.fn() } }))

function snapshot(): RiskSnapshot {
  return {
    policy: { revision: 3, mode: 'enforce', action: 'pin', pin_mode: 'current', target_account_id: 0, target_group_id: 0,
      upstream_isolation_confirmed: false, group_ids: [1], models: [], duration_minutes: 120, volume_5m: 150,
      volume_15m: 450, min_distinct: 60, template_ratio: .8, corroboration_ratio: .8, output_band_min: 200,
      output_band_max: 400, evaluation_seconds: 30, exemptions: [],
      baseline: { rpm: 0, concurrency: 0, daily_requests: 0, daily_output_tokens: 0, unknown_output_reservation: 32768 },
      restricted: { rpm: 5, concurrency: 2, daily_requests: 0, daily_output_tokens: 0, unknown_output_reservation: 32768 } },
    keys: [{ api_key_id: 11, user_id: 1, generation: 2, email: 'mock@example.invalid', key_name: 'Mock key', account_name: 'ACX mock',
      evidence: { requests_5m: 151, requests_15m: 460, distinct: 70, template_ratio: .9, dataset_ratio: .9,
        output_samples: 70, output_band_ratio: .9, evaluations: 2, matched: true, measured_at: '' },
      action: { id: 'key:11:2', kind: 'pin', target_account_id: 9, target_group_id: 0, api_key_id: 11,
        started_at: new Date().toISOString(), expires_at: new Date(Date.now() + 3600000).toISOString(), review: false }, updated_at: '' }],
    users: [], events: [], pin_accounts: [{ id: 9, name: 'ACX mock', type: 'apikey', status: 'active' }],
    health: { database: true, evidence: true }, recovery: 'key_pins_expire', coverage: []
  }
}

describe('key pin management', () => {
  let wrapper: VueWrapper
  let data: RiskSnapshot
  const button = (name: string) => wrapper.findAll('button').find(b => b.text() === name)!
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(apiClient.get).mockResolvedValue({ data: [
      { id: 1, name: 'Source', platform: 'openai' },
      { id: 2, name: 'Special Team', platform: 'openai' },
      { id: 3, name: 'Special Business', platform: 'openai' },
      { id: 4, name: 'Other platform', platform: 'anthropic' }
    ] })
    data = snapshot()
    vi.mocked(extractionRisk.get).mockImplementation(async () => structuredClone(data))
    vi.mocked(extractionRisk.save).mockImplementation(async p => { data.policy = JSON.parse(JSON.stringify(p)); return structuredClone(data.policy) })
    vi.mocked(extractionRisk.updatePin).mockResolvedValue({} as never)
    wrapper = mount(ExtractionRiskView, { global: { stubs: { Teleport: true, Transition: false } } })
  })
  afterEach(() => wrapper.unmount())
  it('saves selected account and a custom duration', async () => {
    await flushPromises()
    await wrapper.get('select[aria-label="固定账号方式"]').setValue('selected')
    await wrapper.get('select[aria-label="指定账号"]').setValue(9)
    await wrapper.get('input[max="43200"]').setValue(1440)
    await button('保存策略').trigger('click'); await flushPromises()
    expect(extractionRisk.save).toHaveBeenCalledWith(expect.objectContaining({ action: 'pin', pin_mode: 'selected', target_account_id: 9, pin_allow_cross_group: true, duration_minutes: 1440 }))
  })
  it('selects and inverts filtered groups without dropping hidden selections', async () => {
    await flushPromises()
    expect(wrapper.find('[data-testid="source-group-4"]').exists()).toBe(false)
    await wrapper.get('[aria-label="搜索源分组"]').setValue('special')
    await wrapper.get('[aria-label="全选搜索结果"]').setValue(true)
    await button('保存策略').trigger('click'); await flushPromises()
    expect(data.policy.group_ids).toEqual([1, 2, 3])
    expect(data.policy.pin_allow_cross_group).toBe(false)
    await button('反选结果').trigger('click')
    await button('保存策略').trigger('click'); await flushPromises()
    expect(data.policy.group_ids).toEqual([1])
    await wrapper.get('[aria-label="搜索源分组"]').setValue('')
    await wrapper.get('[aria-label="全选源分组"]').setValue(true)
    await button('反选').trigger('click')
    await button('保存策略').trigger('click'); await flushPromises()
    expect(data.policy.group_ids).toEqual([])
    expect(wrapper.text()).toContain('全部 OpenAI 文本分组')
  })
  it('clears the selection but rejects an unscoped selected-account pin', async () => {
    await flushPromises()
    await wrapper.get('[aria-label="固定账号方式"]').setValue('selected')
    await wrapper.get('[aria-label="指定账号"]').setValue(9)
    await button('清空').trigger('click')
    await button('保存策略').trigger('click'); await flushPromises()
    expect(extractionRisk.save).not.toHaveBeenCalled()
    expect(wrapper.get('[role="alert"]').text()).toContain('请选择至少一个源分组')
  })
  it('keeps unavailable saved groups visible and removable', async () => {
    data.policy.group_ids = [1, 99]
    await flushPromises(); await wrapper.get('[aria-label="刷新记录"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-testid="source-group-99"]').element).toHaveProperty('checked', true)
    await wrapper.get('[data-testid="source-group-99"]').setValue(false)
    await button('保存策略').trigger('click'); await flushPromises()
    expect(data.policy.group_ids).toEqual([1])
  })
  it('shows only key metadata and accurately labels paused enforcement', async () => {
    data.policy.mode = 'observe'
    await flushPromises()
    await wrapper.get('[aria-label="刷新记录"]').trigger('click'); await flushPromises()
    await button('Key 固定').trigger('click')
    expect(wrapper.text()).toContain('已暂停 · 仅观察')
    expect(wrapper.text()).toContain('渠道级')
    expect(wrapper.text()).toContain('Mock key · Key #11')
    expect(wrapper.text()).not.toContain('sk-')
  })
  it('uses a generation-checked update and keeps error visible in the dialog', async () => {
    await flushPromises(); await button('Key 固定').trigger('click'); await button('调整期限').trigger('click')
    const form = wrapper.get('[role="dialog"] form')
    await form.get('input[type="number"]').setValue(45)
    await form.get('input[maxlength="200"]').setValue('Reviewed workload')
    vi.mocked(extractionRisk.updatePin).mockRejectedValueOnce(new Error('Binding changed; refresh before updating'))
    await form.trigger('submit'); await flushPromises()
    expect(extractionRisk.updatePin).toHaveBeenCalledWith(expect.objectContaining({ api_key_id: 11, generation: 2 }), 45, false, 'Reviewed workload')
    expect(wrapper.get('[role="dialog"] [role="alert"]').text()).toContain('Binding changed')
  })
  it('releases a binding with an audit reason', async () => {
    await flushPromises(); await button('Key 固定').trigger('click'); await button('解除').trigger('click')
    const form = wrapper.get('[role="dialog"] form')
    expect(form.find('input[type="number"]').exists()).toBe(false)
    await form.get('input[maxlength="200"]').setValue('Approved batch')
    await form.trigger('submit'); await flushPromises()
    expect(extractionRisk.updatePin).toHaveBeenCalledWith(expect.objectContaining({ api_key_id: 11 }), expect.any(Number), true, 'Approved batch')
    expect(wrapper.text()).toContain('Key 固定已更新')
  })
  it('does not offer duration extension for expired pins', async () => {
    data.keys[0].action!.expires_at = new Date(Date.now() - 1000).toISOString()
    await flushPromises(); await wrapper.get('[aria-label="刷新记录"]').trigger('click'); await flushPromises()
    await button('Key 固定').trigger('click')
    expect(wrapper.text()).toContain('已到期')
    expect(button('调整期限')).toBeUndefined()
    expect(button('解除')).toBeTruthy()
  })
})
