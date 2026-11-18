import { describe, expect, it } from 'vitest'
import { channelVideoRules, channelVideoSpecs, type ChannelVideoSpec } from '../channelVideoPricing'
import type { VideoPriceRule } from '@/types'

const base: VideoPriceRule = { mode: 'per_second', resolution: '720p', unit_price: 0.6, min_duration: 4, max_duration: 15 }
const spec: ChannelVideoSpec = { ...base, resolution: '720p', min_duration: 4, max_duration: 15,
  reference_surcharge: true, reference_multiplier: 1.5 }

describe('channel video specifications', () => {
  it('inherits the parent model and emits a reference-only surcharge before the ordinary rule', () => {
    expect(channelVideoRules([spec])).toEqual([
      { ...base, has_reference_video: true, price_multiplier: 1.5 },
      { ...base, has_reference_video: false },
    ])
    expect(channelVideoSpecs(channelVideoRules([spec])!, ['seedance2.5'])).toEqual([spec])
  })
  it.each(['reference-first', 'ordinary-first', 'reference-fallback'])('folds an equivalent adjacent pair: %s', order => {
    const reference = { ...base, model: 'seedance2.5', has_reference_video: true, price_multiplier: 1.5 }
    const ordinary = { ...base, model: 'seedance2.5', has_reference_video: false }
    const rules = order === 'ordinary-first' ? [ordinary, reference] : [reference,
      order === 'reference-fallback' ? { ...base, model: 'seedance2.5' } : ordinary]
    expect(channelVideoSpecs(rules, ['seedance2.5'])).toEqual([spec])
  })
  it('unchecking removes the surcharge for all inputs, keeping the same base price', () => {
    expect(channelVideoRules([{ ...spec, reference_surcharge: false }])).toEqual([base])
  })
  it('keeps free prices, per-request billing and unlimited duration', () => {
    const rules = channelVideoRules([{ ...spec, mode: 'per_request', unit_price: 0, min_duration: 0, max_duration: 0 }])!
    expect(rules[0]).toEqual({ mode: 'per_request', resolution: '720p', unit_price: 0,
      has_reference_video: true, price_multiplier: 1.5 })
    expect(channelVideoSpecs(rules, ['one', 'two'])?.[0]).toMatchObject({ mode: 'per_request', unit_price: 0, max_duration: 0 })
  })
  it.each([
    [{ ...base, price_multiplier: 1.5 }],
    [{ ...base, has_reference_video: true, price_multiplier: 1.5 }],
    [{ ...base, has_reference_video: false }],
    [{ ...base, quality: 'high' }],
    [{ ...base, input_mode: 'image' }],
    [{ ...base, generate_audio: false }],
    [{ ...base, model: 'other' }],
    [{ ...base, future_condition: true }],
    [base, { ...base, mode: 'per_request' }],
    [{ ...base, has_reference_video: true, price_multiplier: 1.5 }, { ...base, has_reference_video: false, price_multiplier: 2 }],
    [{ ...base, has_reference_video: true, price_multiplier: 0.5 }, { ...base, has_reference_video: false }],
  ])('preserves advanced conditions without lossy conversion: %j', rules => {
    const copy = structuredClone(rules)
    expect(channelVideoSpecs(rules as VideoPriceRule[], ['seedance2.5'])).toBeNull()
    expect(rules).toEqual(copy)
  })
  it('does not expand model-specific rules to other models in the same card', () => {
    expect(channelVideoSpecs([{ ...base, model: 'one' }], ['one', 'two'])).toBeNull()
  })
  it('does not reorder overlapping rules or join nonadjacent pairs', () => {
    const rules = [{ ...base, has_reference_video: true, price_multiplier: 1.5 },
      { ...base, unit_price: 3 }, { ...base, has_reference_video: false }]
    expect(channelVideoSpecs(rules, ['one'])).toBeNull()
    const simple = [{ ...spec, reference_surcharge: false }, { ...spec, unit_price: 2 }]
    expect(channelVideoRules(simple)?.map(r => r.unit_price)).toEqual([0.6, 2, 2])
  })
  it.each([
    { unit_price: NaN }, { unit_price: -1 }, { min_duration: -1 }, { min_duration: 1.5 },
    { max_duration: 2 }, { reference_multiplier: 1 }, { reference_multiplier: 0 },
    { reference_multiplier: Infinity }, { reference_multiplier: NaN },
  ])('rejects invalid spec %j', change => {
    expect(channelVideoRules([{ ...spec, ...change }])).toBeNull()
  })
  it('counts the expanded rules against the 100-rule backend limit', () => {
    expect(channelVideoRules(Array.from({ length: 50 }, () => spec))).toHaveLength(100)
    expect(channelVideoRules(Array.from({ length: 51 }, () => spec))).toBeNull()
  })
})
