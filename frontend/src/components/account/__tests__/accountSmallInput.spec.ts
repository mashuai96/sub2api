import { describe, expect, it } from 'vitest'
import { applySmallInputSettings, smallInputSettingsError, smallInputSettingsFromExtra, SMALL_INPUT_ENABLED_KEY, SMALL_INPUT_THRESHOLD_KEY } from '../accountSmallInput'

describe('account small-input settings', () => {
  it('defaults to disabled and 500 for existing accounts', () => {
    expect(smallInputSettingsFromExtra()).toEqual({ enabled: false, threshold: 500 })
    expect(smallInputSettingsFromExtra({ [SMALL_INPUT_ENABLED_KEY]: 'true' }).enabled).toBe(false)
  })
  it('round-trips custom settings without mutating unrelated runtime keys', () => {
    const original = { unrelated: { usage: 10 } }
    const extra = applySmallInputSettings(original, { enabled: true, threshold: 800 })
    expect(smallInputSettingsFromExtra(extra)).toEqual({ enabled: true, threshold: 800 })
    expect(original).toEqual({ unrelated: { usage: 10 } })
    expect(extra.unrelated).toBe(original.unrelated)
  })
  it.each([0, -1, 1.5, NaN, Infinity, 1000001])('rejects an enabled invalid threshold %s', threshold => {
    expect(smallInputSettingsError({ enabled: true, threshold })).toBeTruthy()
    expect(() => applySmallInputSettings({}, { enabled: true, threshold })).toThrow()
  })
  it.each([1, 500, 1000000])('accepts boundary %s', threshold => {
    expect(smallInputSettingsError({ enabled: true, threshold })).toBeNull()
  })
  it('explicitly disables a merge without losing a valid threshold', () => {
    const extra = applySmallInputSettings({ [SMALL_INPUT_ENABLED_KEY]: true }, { enabled: false, threshold: 900 })
    expect(extra[SMALL_INPUT_ENABLED_KEY]).toBe(false)
    expect(extra[SMALL_INPUT_THRESHOLD_KEY]).toBe(900)
  })
  it('allows disabling a temporarily empty numeric input', () => {
    const settings = { enabled: false, threshold: NaN }
    expect(smallInputSettingsError(settings)).toBeNull()
    expect(smallInputSettingsFromExtra(applySmallInputSettings({}, settings))).toEqual({ enabled: false, threshold: 500 })
  })
})
