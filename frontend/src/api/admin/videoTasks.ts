import { apiClient } from '../client'
import type { VideoTranslationTrace } from './videoAdaptations'

export interface VideoSpecifications {
  requested_size?: string
  requested_resolution?: string
  requested_seconds?: number
  billing_resolution?: string
  billing_seconds?: number
  file_verified: boolean
}

export interface VideoTaskRow {
  id: string; model: string; status: string; stage?: string; progress: number
  account_id: number; user_id: number; api_key_id: number; protocol: string
  provider_task_id: string; work_phase: string; retry_count: number
  next_attempt_at: string; diagnostic: string; hold_amount: number | null
  actual_cost: number | null; created_at: number; requires_review?: boolean
  has_pending_settlement?: boolean
  preview_status: VideoPreviewStatus
  specifications?: VideoSpecifications
  error?: { code: string; message: string; upstream_status?: number; upstream_code?: string; hint?: string }
}
export type VideoPreviewStatus = 'available' | 'pending' | 'expired' | 'unavailable'
export interface VideoTaskPreview {
  status: VideoPreviewStatus
  url?: string
  expires_at?: number
  specifications?: VideoSpecifications
}
export interface VideoAction {
  id: number; actor_id: number; action: string; reason: string; created_at: string
  provider_task_id?: string
}
export const videoTasksAPI = {
  async translation(id: string) { return (await apiClient.get<VideoTranslationTrace | null>(`/admin/video-tasks/${encodeURIComponent(id)}/translation`)).data },
  async list(params: { phase: string; status: string; q: string; limit: number; offset: number; account_id?: number }) {
    return (await apiClient.get<{ items: VideoTaskRow[]; total: number }>('/admin/video-tasks', { params })).data
  },
  async actions(id: string) { return (await apiClient.get<VideoAction[]>(`/admin/video-tasks/${encodeURIComponent(id)}/actions`)).data },
  async preview(id: string) { return (await apiClient.get<VideoTaskPreview>(`/admin/video-tasks/${encodeURIComponent(id)}/preview`)).data },
  async act(id: string, body: { action: string; reason: string; provider_task_id?: string }) {
    return (await apiClient.post(`/admin/video-tasks/${encodeURIComponent(id)}/actions`, body)).data
  }
}
