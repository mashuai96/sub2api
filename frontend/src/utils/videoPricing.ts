import type { VideoPriceRule } from '@/types'

export function validVideoPriceRules(rules: unknown): rules is VideoPriceRule[] {
  if (!Array.isArray(rules) || rules.length > 100 || rules.some(r => !r || typeof r !== 'object' || Array.isArray(r))) return false
  return rules.every(r => ['per_second', 'per_request'].includes(r.mode)
    && (r.input_mode === undefined || ['', 'text', 'image', 'first_last_frame', 'reference', 'reference_video'].includes(r.input_mode))
    && [r.generate_audio, r.has_reference_video].every(v => v === undefined || typeof v === 'boolean')
    && (r.price_multiplier === undefined || (typeof r.price_multiplier === 'number' && Number.isFinite(r.price_multiplier) && r.price_multiplier >= 0))
    && typeof r.unit_price === 'number' && Number.isFinite(r.unit_price) && r.unit_price >= 0
    && [r.model, r.quality, r.resolution].every(v => v === undefined || typeof v === 'string')
    && (!r.resolution || ['480p', '720p', '1080p'].includes(r.resolution))
    && [r.min_duration ?? 0, r.max_duration ?? 0].every(v => Number.isSafeInteger(v) && v >= 0)
    && (!(r.max_duration > 0) || r.max_duration >= (r.min_duration ?? 0)))
}
