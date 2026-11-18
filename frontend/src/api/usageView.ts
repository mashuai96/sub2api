import { apiClient } from './client'

export type UsageViewMode = 'legacy_2_19_4' | 'latest'
export type UsageViewPreferenceMode = 'default' | UsageViewMode
export interface UsageViewPreference {
  mode: UsageViewPreferenceMode
  effective_mode: UsageViewMode
  default_mode: UsageViewMode
}

export function isUsageViewMode(value: unknown): value is UsageViewMode {
  return value === 'legacy_2_19_4' || value === 'latest'
}

export function isUsageViewPreference(value: unknown): value is UsageViewPreference {
  if (!value || typeof value !== 'object') return false
  const preference = value as Partial<UsageViewPreference>
  return (preference.mode === 'default' || isUsageViewMode(preference.mode))
    && isUsageViewMode(preference.effective_mode)
    && isUsageViewMode(preference.default_mode)
    && preference.effective_mode === (preference.mode === 'default' ? preference.default_mode : preference.mode)
}

export async function getUsageView(): Promise<UsageViewPreference> {
  const { data } = await apiClient.get<UsageViewPreference>('/user/usage-view')
  return data
}

