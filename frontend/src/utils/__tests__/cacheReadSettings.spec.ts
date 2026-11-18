import { describe, expect, it } from 'vitest'
import { applyCacheReadSettings, cacheReadSettingsError, cacheReadSettingsFromExtra } from '../cacheReadSettings'

describe('cache-read billing settings', () => {
  it('round-trips the user whitelist while disabled and preserves it across mode changes', () => {
    const state = cacheReadSettingsFromExtra({ cache_read_exempt_user_ids: [5, 6] })
    expect(state.exemptUserIds).toEqual([5, 6])
    for (const mode of ['cap', 'multiplier', 'subtract'] as const) {
      expect(applyCacheReadSettings({ unrelated: true }, { ...state, mode }).cache_read_exempt_user_ids).toEqual([5, 6])
    }
    expect(applyCacheReadSettings({}, { ...state, exemptUserIds: [] }).cache_read_exempt_user_ids).toEqual([])
  })

  it.each([[0], [-1], [1.5], [Number.MAX_SAFE_INTEGER + 1], [5, 5], Array.from({ length: 101 }, (_, i) => i + 1)])('rejects invalid whitelist %j even when disabled', exemptUserIds => {
    expect(() => applyCacheReadSettings({}, { ...cacheReadSettingsFromExtra(), exemptUserIds })).toThrow('cacheBilling.invalidExemptUsers')
  })
  it('is off for existing and new accounts and preserves unrelated extra', () => {
    const state = cacheReadSettingsFromExtra()
    expect(state.enabled).toBe(false)
    expect(applyCacheReadSettings({ upstream_request_id_header: 'x-request-id', runtime: { keep: true } }, state)).toMatchObject({
      cache_read_policy_enabled: false, cache_read_mode: 'cap', cache_read_ratio_percent: 100, runtime: { keep: true },
    })
    expect(cacheReadSettingsFromExtra({ cache_read_ratio_percent: 70 }).enabled).toBe(false)
  })

  it.each(['cap', 'multiplier', 'subtract'] as const)('round-trips %s without losing inactive drafts', mode => {
    const state = { ...cacheReadSettingsFromExtra(), enabled: true, mode, cap: 70, jitter: 5, multiplierMin: .9, multiplierMax: .98, subtractMin: 10, subtractMax: 30 }
    expect(cacheReadSettingsFromExtra(applyCacheReadSettings({}, state))).toEqual(state)
  })

  it('validates the active mode and normalizes invalid inactive drafts only on save', () => {
    const state = { ...cacheReadSettingsFromExtra(), enabled: true, cap: 70, multiplierMin: NaN, subtractMin: 20, subtractMax: 10 }
    expect(cacheReadSettingsError(state)).toBe('')
    const result = applyCacheReadSettings({}, state)
    expect(result.cache_read_multiplier_min).toBe(1)
    expect(result.cache_read_subtract_min_percent).toBe(0)
    expect(state.subtractMin).toBe(20)
    expect(cacheReadSettingsError({ ...state, mode: 'multiplier' })).toBe('cacheBilling.invalidMultiplier')
    expect(cacheReadSettingsError({ ...state, mode: 'subtract' })).toBe('cacheBilling.invalidSubtract')
  })

  it.each([NaN, Infinity, -1, 101])('rejects invalid caps %s', cap => {
    const state = { ...cacheReadSettingsFromExtra(), enabled: true, cap }
    expect(() => applyCacheReadSettings({}, state)).toThrow('cacheBilling.invalidCap')
  })

  it('allows disabling invalid drafts without persisting NaN', () => {
    const state = { ...cacheReadSettingsFromExtra(), cap: NaN }
    expect(applyCacheReadSettings({}, state).cache_read_ratio_percent).toBe(100)
  })

  it('requires integer percentage points and ordered pairs', () => {
    const state = { ...cacheReadSettingsFromExtra(), enabled: true, mode: 'subtract' as const, subtractMin: 10.5, subtractMax: 30 }
    expect(cacheReadSettingsError(state)).toBe('cacheBilling.invalidSubtract')
    expect(cacheReadSettingsError({ ...state, subtractMin: 10 })).toBe('')
    expect(cacheReadSettingsError({ ...state, mode: 'multiplier', multiplierMin: .98, multiplierMax: .9 })).toBe('cacheBilling.invalidMultiplier')
  })
})
