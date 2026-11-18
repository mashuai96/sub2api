import type { VideoPriceRule } from '@/types'
import { validVideoPriceRules } from './videoPricing'

export interface ChannelVideoSpec {
  resolution: string
  min_duration: number
  max_duration: number
  unit_price: number
  mode: VideoPriceRule['mode']
  reference_surcharge: boolean
  reference_multiplier: number
}

function sameSpec(a: VideoPriceRule, b: VideoPriceRule) {
  return (a.model || '').toLowerCase() === (b.model || '').toLowerCase()
    && (a.resolution || '') === (b.resolution || '')
    && (a.min_duration || 0) === (b.min_duration || 0)
    && (a.max_duration || 0) === (b.max_duration || 0)
    && a.mode === b.mode && a.unit_price === b.unit_price
}

// Only collapse adjacent equivalent rules. Reordering arbitrary rules changes
// first-match billing, so advanced conditions remain in the original editor.
export function channelVideoSpecs(rules: VideoPriceRule[], models: string[]): ChannelVideoSpec[] | null {
  if (!validVideoPriceRules(rules) || new Set(rules.map(r => r.mode)).size > 1) return null
  const known = new Set(['model', 'resolution', 'min_duration', 'max_duration', 'mode', 'unit_price',
    'has_reference_video', 'price_multiplier', 'quality', 'input_mode', 'generate_audio'])
  if (rules.some(r => Object.keys(r).some(k => !known.has(k)) || r.quality || r.input_mode || r.generate_audio != null
    || (r.model && r.model !== '*' && (models.length !== 1 || models[0].toLowerCase() !== r.model.toLowerCase())))) return null
  const specs: ChannelVideoSpec[] = []
  for (let i = 0; i < rules.length; i++) {
    const rule = rules[i]
    let multiplier = 1
    if (rule.has_reference_video != null) {
      const next = rules[i + 1]
      if (!next || !sameSpec(rule, next)) return null
      const reference = rule.has_reference_video === true ? rule : next
      const ordinary = rule.has_reference_video === true ? next : rule
      if (reference.has_reference_video !== true || ordinary.has_reference_video === true
        || (ordinary.price_multiplier ?? 1) !== 1 || (reference.price_multiplier ?? 1) < 1) return null
      // A catch-all first would hide the following reference-video rule.
      if (rule === ordinary && ordinary.has_reference_video !== false) return null
      multiplier = reference.price_multiplier ?? 1
      i++
    } else if ((rule.price_multiplier ?? 1) !== 1) {
      return null
    }
    specs.push({ resolution: rule.resolution || '', min_duration: rule.min_duration || 0,
      max_duration: rule.max_duration || 0, unit_price: rule.unit_price, mode: rule.mode,
      reference_surcharge: multiplier > 1, reference_multiplier: multiplier > 1 ? multiplier : 1.5 })
  }
  return specs
}

export function channelVideoRules(specs: ChannelVideoSpec[]): VideoPriceRule[] | null {
  const rules: VideoPriceRule[] = []
  for (const spec of specs) {
    const base: VideoPriceRule = { mode: spec.mode, unit_price: spec.unit_price,
      ...(spec.resolution ? { resolution: spec.resolution } : {}),
      ...(spec.min_duration ? { min_duration: spec.min_duration } : {}),
      ...(spec.max_duration ? { max_duration: spec.max_duration } : {}) }
    if (!Number.isSafeInteger(spec.min_duration) || spec.min_duration < 0
      || !Number.isSafeInteger(spec.max_duration) || spec.max_duration < 0) return null
    if (spec.reference_surcharge) {
      if (!Number.isFinite(spec.reference_multiplier) || spec.reference_multiplier <= 1) return null
      rules.push({ ...base, has_reference_video: true, price_multiplier: spec.reference_multiplier },
        { ...base, has_reference_video: false })
    } else {
      rules.push(base)
    }
  }
  return validVideoPriceRules(rules) ? rules : null
}
