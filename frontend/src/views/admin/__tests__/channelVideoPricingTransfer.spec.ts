import { describe, it, expect } from 'vitest'
import { channelPricingToPlatforms, parsePricingBundle, serializePricingBundle } from '../channelPricingBundle'
import type { ChannelModelPricing } from '@/api/admin/channels'

describe('channel video pricing transfer', () => {
  it('round trips USD per-second rules and conditional reference factors without token conversion', () => {
    const pricing: ChannelModelPricing = { platform: 'openai', models: ['video'], billing_mode: 'video',
      input_price: null, output_price: null, cache_write_price: null, cache_read_price: null,
      image_input_price: null, image_output_price: null, per_request_price: null, intervals: [], time_pricing: null,
      video_price_rules: [{ mode: 'per_second', unit_price: 0.1, has_reference_video: true, price_multiplier: 1.5 },
        { mode: 'per_request', unit_price: 0, resolution: '480p' }] }
    const t = (key: string) => key
    const sections = channelPricingToPlatforms([pricing])
    const serialized = serializePricingBundle('Video', sections, t)
    const result = parsePricingBundle(serialized, t)
    expect(result.platforms[0].entries[0].video_price_rules).toEqual(pricing.video_price_rules)
    expect(serialized).not.toContain('video_rules_valid')
    const invalid = serialized.replace('"unit_price": 0.1', '"unit_price": null')
    expect(() => parsePricingBundle(invalid, t)).toThrow()
  })
})
