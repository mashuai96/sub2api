export type CacheReadMode = 'cap' | 'multiplier' | 'subtract'

export interface CacheReadSettings {
  exemptUserIds: number[]
  enabled: boolean
  mode: CacheReadMode
  cap: number
  jitter: number
  multiplierMin: number
  multiplierMax: number
  subtractMin: number
  subtractMax: number
}

const valid = (n: unknown, max: number, integer = false): n is number =>
  typeof n === 'number' && Number.isFinite(n) && n >= 0 && n <= max && (!integer || Number.isInteger(n))
const pair = (a: unknown, b: unknown, max: number, integer = false) => valid(a, max, integer) && valid(b, max, integer) && a <= b
export const MAX_CACHE_READ_EXEMPT_USERS = 100
const validExemptUsers = (ids: unknown): ids is number[] => Array.isArray(ids) && ids.length <= MAX_CACHE_READ_EXEMPT_USERS &&
  ids.every(id => Number.isSafeInteger(id) && id > 0) && new Set(ids).size === ids.length

export function cacheReadSettingsFromExtra(extra?: Record<string, unknown> | null): CacheReadSettings {
  const e = extra ?? {}
  const multiplierValid = pair(e.cache_read_multiplier_min ?? 1, e.cache_read_multiplier_max ?? 1, 1)
  const subtractValid = pair(e.cache_read_subtract_min_percent ?? 0, e.cache_read_subtract_max_percent ?? 0, 100, true)
  return {
    exemptUserIds: validExemptUsers(e.cache_read_exempt_user_ids) ? [...e.cache_read_exempt_user_ids] : [],
    enabled: e.cache_read_policy_enabled === true,
    mode: e.cache_read_mode === 'multiplier' || e.cache_read_mode === 'subtract' ? e.cache_read_mode : 'cap',
    cap: valid(e.cache_read_ratio_percent, 100) ? e.cache_read_ratio_percent : 100,
    jitter: valid(e.cache_read_ratio_jitter_percent, 100) ? e.cache_read_ratio_jitter_percent : 0,
    multiplierMin: multiplierValid ? Number(e.cache_read_multiplier_min ?? 1) : 1,
    multiplierMax: multiplierValid ? Number(e.cache_read_multiplier_max ?? 1) : 1,
    subtractMin: subtractValid ? Number(e.cache_read_subtract_min_percent ?? 0) : 0,
    subtractMax: subtractValid ? Number(e.cache_read_subtract_max_percent ?? 0) : 0,
  }
}

export function cacheReadSettingsError(s: CacheReadSettings): string {
  if (!validExemptUsers(s.exemptUserIds)) return 'cacheBilling.invalidExemptUsers'
  if (!s.enabled) return ''
  if (s.mode === 'cap') return valid(s.cap, 100) && valid(s.jitter, 100) ? '' : 'cacheBilling.invalidCap'
  if (s.mode === 'multiplier') return pair(s.multiplierMin, s.multiplierMax, 1) ? '' : 'cacheBilling.invalidMultiplier'
  if (s.mode === 'subtract') return pair(s.subtractMin, s.subtractMax, 100, true) ? '' : 'cacheBilling.invalidSubtract'
  return 'cacheBilling.invalidMode'
}

export function applyCacheReadSettings(extra: Record<string, unknown> | undefined, s: CacheReadSettings): Record<string, unknown> {
  const error = cacheReadSettingsError(s)
  if (error) throw new Error(error)
  const multiplierValid = pair(s.multiplierMin, s.multiplierMax, 1)
  const subtractValid = pair(s.subtractMin, s.subtractMax, 100, true)
  return {
    ...extra,
    cache_read_exempt_user_ids: [...s.exemptUserIds],
    cache_read_policy_enabled: s.enabled,
    cache_read_mode: s.mode,
    cache_read_ratio_percent: valid(s.cap, 100) ? s.cap : 100,
    cache_read_ratio_jitter_percent: valid(s.jitter, 100) ? s.jitter : 0,
    cache_read_multiplier_min: multiplierValid ? s.multiplierMin : 1,
    cache_read_multiplier_max: multiplierValid ? s.multiplierMax : 1,
    cache_read_subtract_min_percent: subtractValid ? s.subtractMin : 0,
    cache_read_subtract_max_percent: subtractValid ? s.subtractMax : 0,
  }
}

export interface CacheReadTokenBuckets {
  input_tokens: number
  cache_read_tokens: number
  cache_write_tokens: number
  output_tokens: number
  image_input_tokens: number
  image_cache_read_tokens: number
}

export interface CacheReadBillingAudit {
  version: number
  event_id: string
  policy: {
    exempt_user_ids?: number[]
    enabled: boolean; mode: CacheReadMode; cap_percent: number; jitter_percent: number
    multiplier_min: number; multiplier_max: number; subtract_min_percent: number; subtract_max_percent: number
  }
  sample: number
  selected_value: number
  original_usage: Record<string, unknown>
  original: CacheReadTokenBuckets
  before: CacheReadTokenBuckets
  billed: CacheReadTokenBuckets
}
