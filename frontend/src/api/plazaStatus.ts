import { apiClient } from './client'
export type ChannelState = 'unknown' | 'insufficient' | 'operational' | 'degraded' | 'failures'
export interface StatusMetrics {
  completed: number; failed: number; pending: number
  success_rate: number | null; average_seconds: number | null; last_at: string | null; state: ChannelState
}
export interface StatusGroup extends StatusMetrics {
  id: number; name: string
  models: (StatusMetrics & { name: string; platform: string })[]
  timeline: StatusMetrics[]
}
export interface PlazaStatus {
  generated_at: string; window_start: string; window_minutes: number; slot_minutes: number
  minimum_samples: number; groups: StatusGroup[]
}
export async function getPlazaStatus(window: string, signal: AbortSignal): Promise<PlazaStatus> {
  return (await apiClient.get<PlazaStatus>('/model-plaza/status', { params: { window }, signal })).data
}
