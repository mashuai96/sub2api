import apiClient from '../client'

export interface RiskLimits {
  rpm: number
  concurrency: number
  daily_requests: number
  daily_output_tokens: number
  unknown_output_reservation: number
}
export interface RiskPolicy {
  revision: number
  mode: 'off' | 'observe' | 'enforce'
  group_ids: number[]
  models: string[]
  action: 'record' | 'limit' | 'isolate' | 'isolate_limit' | 'reject' | 'pin' | 'pin_limit'
  pin_mode: 'current' | 'selected'
  pin_allow_cross_group?: boolean
  target_account_id: number
  target_group_id: number
  upstream_isolation_confirmed: boolean
  duration_minutes: number
  volume_5m: number
  volume_15m: number
  min_distinct: number
  template_ratio: number
  corroboration_ratio: number
  output_band_min: number
  output_band_max: number
  evaluation_seconds: number
  baseline: RiskLimits
  restricted: RiskLimits
  exemptions: { user_id: number; until: string; reason: string }[]
}
export interface RiskUser {
  user_id: number
  email: string
  generation: number
  evidence: { requests_5m: number; requests_15m: number; distinct: number; template_ratio: number; dataset_ratio: number; output_samples: number; output_band_ratio: number; evaluations: number; matched: boolean; measured_at: string }
  action: { id: string; kind: string; target_group_id: number; target_account_id?: number; api_key_id?: number; started_at: string; expires_at: string; review: boolean } | null
  updated_at: string
}
export interface RiskKey extends RiskUser {
  api_key_id: number
  key_name: string
  account_name: string
}
export interface RiskSnapshot {
  policy: RiskPolicy
  users: RiskUser[]
  keys: RiskKey[]
  pin_accounts: { id: number; name: string; type: string; status: string }[]
  events: { id: number; user_id: number | null; actor_id: number | null; kind: string; policy_revision: number; details: unknown; created_at: string }[]
  health: { database: boolean; evidence: boolean }
  recovery: string
  coverage: string[]
}
export const extractionRisk = {
  async get(before = 0) { return (await apiClient.get<RiskSnapshot>('/admin/extraction-risk', { params: { before } })).data },
  async save(policy: RiskPolicy) { return (await apiClient.put<RiskPolicy>('/admin/extraction-risk', policy)).data },
  async release(user: RiskUser, reason: string) { return apiClient.post(`/admin/extraction-risk/users/${user.user_id}/release`, { generation: user.generation, reason }) },
  async updatePin(key: RiskKey, minutes: number, release: boolean, reason: string) {
    return apiClient.put(`/admin/extraction-risk/keys/${key.api_key_id}`, { generation: key.generation, minutes, release, reason })
  }
}
