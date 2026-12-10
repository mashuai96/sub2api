import { apiClient } from '../client'

export interface UpstreamResponsePolicy {
  enabled: boolean
  scope: 'all' | 'selected'
  group_ids: number[]
  guidance: boolean
  monitor: boolean
}
export interface ContractEvent {
  id: number; created_at: string; request_id: string; group_id: number; group_name: string
  account_id: number; model: string; protocol: string; kind: string; reason: string
  http_status: number; streaming: boolean
}
export interface ContractEvents {
  items: ContractEvent[]; total: number; page: number; page_size: number
  summary: { key: string; count: number }[]; reasons: { key: string; count: number }[]
  health: { dropped: number; write_failures: number; oversized_payloads: number; settings_available: boolean }
}
export const upstreamContractAPI = {
  async settings() { return (await apiClient.get<UpstreamResponsePolicy>('/admin/settings/upstream-response-policy')).data },
  async save(value: UpstreamResponsePolicy) { return (await apiClient.put<UpstreamResponsePolicy>('/admin/settings/upstream-response-policy', value)).data },
  async events(params: { start: string; end: string; group_id?: number; kind?: string; page: number; page_size: number }, signal?: AbortSignal) {
    return (await apiClient.get<ContractEvents>('/admin/settings/upstream-response-policy/events', { params, signal })).data
  }
}
