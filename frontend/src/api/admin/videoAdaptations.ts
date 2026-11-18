import { apiClient } from '../client'

export interface VideoCapabilityProfile {
  boolean_policies?: Partial<Record<'generate_audio' | 'watermark', VideoBooleanPolicy>>
  audio_requires_visual?: boolean
	upstream_model?: string
	family?: string
	description?: string
	notes?: string
	disabled?: boolean
	rules?: VideoFieldRule[]
  model: string
  min_duration?: number
  max_duration?: number
  default_duration?: number
  durations?: number[]
  resolutions?: string[]
  default_resolution?: string
  fields: string[] | null
  modes?: string[]
  aspect_ratios?: string[]
  min_reference_images?: number
  max_reference_images?: number
  reference_mode_min_images?: number
  max_reference_videos?: number
  max_reference_audio?: number
  frame_encoding?: string
  geometry_encoding?: string
}
export interface VideoBooleanPolicy { mode: 'passthrough' | 'fixed'; value?: boolean; reason?: string }
export interface VideoAdaptationSource {
	version?: number
	disabled?: boolean
	transport?: VideoTransport
  id: string
  name: string
  base_url: string
  protocol: string
  profiles: VideoCapabilityProfile[]
}
export interface VideoFieldRule {
  from?: string; to?: string; action?: '' | 'map' | 'omit' | 'constant'
  type?: '' | 'string' | 'integer' | 'number' | 'boolean' | 'array'
  modes?: string[]; values?: Record<string, string>; value?: unknown; reason?: string
}
export interface VideoTransport {
  base_payload?: string; rules?: VideoFieldRule[]
  submit_path: string; submit_fallback_path?: string; query_path: string; content_path?: string
  task_id_path: string; status_path: string; url_path: string
  duration_path?: string; resolution_path?: string; progress_path?: string; error_path?: string
  statuses: Record<string,string>; min_duration?: number; max_duration?: number; default_duration?: number
  auth_header?: string; auth_prefix?: string
  fields?: Record<string,string>; defaults?: Record<string,unknown>; extra_fields?: string[]
}
export interface VideoFieldChange { stage: string; from: string; to: string; action: string; before?: unknown; after?: unknown; reason?: string }
export interface VideoTranslationTrace { source_id?: string; version?: number; revision?: string; request_id?: string; steps: VideoFieldChange[] }
export interface VideoPortalSettings { docs_enabled: boolean; status_enabled: boolean; plaza_link_enabled: boolean }
export interface VideoAdaptationPreview { trace: VideoTranslationTrace; payload: Record<string,unknown>; submit_path: string; upstream_request_sent: boolean }
export interface VideoAdaptationAccount {
  id: number
  name: string
  base_url: string
  protocol: string
  source_id: string
  models: string[]
  profiles: VideoCapabilityProfile[]
}
export interface VideoAdaptationCatalog {
  revision: string
  sources: VideoAdaptationSource[]
  accounts?: VideoAdaptationAccount[]
}
export const videoAdaptationsAPI = {
  async templates() { return (await apiClient.get<VideoAdaptationSource[]>('/admin/video-adaptations/templates')).data },
  async preview(source_id: string, request: Record<string,unknown>) { return (await apiClient.post<VideoAdaptationPreview>('/admin/video-adaptations/preview',{source_id,request})).data },
  async portal() { return (await apiClient.get<VideoPortalSettings>('/admin/video-adaptations/portal')).data },
  async savePortal(value: VideoPortalSettings) { return (await apiClient.put<VideoPortalSettings>('/admin/video-adaptations/portal',value)).data },
  async get(includeAccounts = false) {
    return (await apiClient.get<VideoAdaptationCatalog>('/admin/video-adaptations', { params: { include_accounts: includeAccounts } })).data
  },
  async save(catalog: VideoAdaptationCatalog) {
    return (await apiClient.put<VideoAdaptationCatalog>('/admin/video-adaptations', { revision: catalog.revision, sources: catalog.sources })).data
  }
}
