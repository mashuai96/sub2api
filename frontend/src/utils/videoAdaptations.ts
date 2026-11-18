import type { VideoAdaptationAccount, VideoCapabilityProfile } from '@/api/admin/videoAdaptations'

export const videoProtocols = ['openai_video', 'seedance_ark', 'wan_video', 'minimax_video', 'grok_video', 'json_video']
export const videoFields = ['aspect_ratio', 'size', 'quality', 'image', 'last_frame', 'reference_images', 'reference_videos', 'reference_audio', 'generate_audio', 'watermark', 'seed', 'negative_prompt', 'reasoning_effort']
export const videoModes = ['text2video', 'image2video', 'frames2video', 'reference']
export const videoResolutions = ['480p', '720p', '1080p']
export const videoNumericFields = ['min_duration', 'max_duration', 'default_duration', 'min_reference_images', 'max_reference_images', 'reference_mode_min_images', 'max_reference_videos', 'max_reference_audio'] as const
export const cloneVideoValue = <T>(value: T): T => JSON.parse(JSON.stringify(value))
export const newVideoSourceID = () => 'src_' + Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, '0')).join('')

export function videoSourceIdentity(baseURL: string, protocol: string) {
  const url = new URL(baseURL)
  if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password || url.search || url.hash) throw new Error('sourceURL')
  return protocol + '\n' + url.href.replace(/\/+$/, '')
}

export function normalizeVideoCapability(profile: VideoCapabilityProfile, seconds: string, ratios: string): VideoCapabilityProfile {
  const next = cloneVideoValue(profile)
  next.model = next.model.trim()
  if (!next.model) throw new Error('modelRequired')
  for (const key of videoNumericFields) {
    const value = next[key]
    if (value == null || (value as unknown) === '' || value === 0) { delete next[key]; continue }
    if (!Number.isInteger(Number(value)) || Number(value) < 0 || Number(value) > (key.includes('images') ? 100 : key.includes('reference') ? 30 : 3600)) throw new Error('invalidNumber')
    next[key] = Number(value)
  }
  const values = seconds.trim() ? seconds.trim().split(/[,\s，]+/) : []
  if (values.some(v => !/^\d+$/.test(v) || Number(v) < 1 || Number(v) > 3600)) throw new Error('invalidDuration')
  next.durations = [...new Set(values.map(Number))].sort((a, b) => a - b)
  next.aspect_ratios = ratios.trim() ? [...new Set(ratios.trim().split(/[,\s，]+/))] : []
  if (next.aspect_ratios.some(r => r !== 'adaptive' && !/^[1-9]\d{0,3}:[1-9]\d{0,3}$/.test(r))) throw new Error('invalidRatio')
  if (next.min_duration && next.max_duration && next.min_duration > next.max_duration) throw new Error('invalidDuration')
  for (const d of [...next.durations, ...(next.default_duration ? [next.default_duration] : [])]) {
    if ((next.min_duration && d < next.min_duration) || (next.max_duration && d > next.max_duration)) throw new Error('invalidDuration')
  }
  if (next.default_duration && next.durations.length && !next.durations.includes(next.default_duration)) throw new Error('invalidDuration')
  if (next.default_resolution && next.resolutions?.length && !next.resolutions.includes(next.default_resolution)) throw new Error('invalidResolution')
  if (next.max_reference_images && ((next.min_reference_images ?? 0) > next.max_reference_images || (next.reference_mode_min_images ?? 0) > next.max_reference_images)) throw new Error('invalidImages')
  next.fields ??= null
  for (const [key, policy] of Object.entries(next.boolean_policies ?? {})) {
    if (!['generate_audio', 'watermark'].includes(key) || !['fixed', 'passthrough'].includes(policy.mode) || (policy.reason?.length ?? 0) > 500) throw new Error('invalidBooleanPolicy')
    if (policy.mode === 'fixed' && (typeof policy.value !== 'boolean' || !policy.reason?.trim())) throw new Error('booleanEvidenceRequired')
    if (policy.mode === 'passthrough' && policy.value !== undefined) throw new Error('invalidBooleanPolicy')
    if (next.rules?.some(rule => rule.from === key || rule.to === key)) throw new Error('booleanRuleConflict')
  }
  return next
}

// Keep declaration order: wildcard profiles are evaluated first-match by the gateway.
export function mergeVideoProfiles(accounts: VideoAdaptationAccount[]): VideoCapabilityProfile[] {
  const result: VideoCapabilityProfile[] = []
  const canonical = (v: unknown): string => JSON.stringify(v, (_key, value) => value && typeof value === 'object' && !Array.isArray(value) ? Object.fromEntries(Object.keys(value).sort().map(k => [k, value[k]])) : value)
  for (const account of accounts) {
    for (const p of account.profiles ?? []) {
      const existing = result.find(v => v.model === p.model)
      if (existing && canonical(existing) !== canonical(p)) throw new Error('importConflict')
      if (!existing) result.push(cloneVideoValue(p))
    }
  }
  if (result.length > 100) throw new Error('tooManyModels')
  return result
}
