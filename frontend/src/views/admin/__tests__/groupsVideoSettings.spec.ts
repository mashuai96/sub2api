import { describe, expect, it } from 'vitest'
import { withoutAsyncVideoPrices } from '../groupsVideoSettings'

const legacy = {
  video_pricing_mode: 'per_request', video_price_rules: [{ unit_price: 0.4 }],
  video_price_480p: 0.1, video_price_720p: 0.2, video_price_1080p: 0.3,
  video_per_request_price_480p: 1, video_per_request_price_720p: 2, video_per_request_price_1080p: 3,
  video_model_prices: { future: { '720p': 0.8 } },
}
const controls = {
  name: 'Video group', rate_multiplier: 1.2,
  video_rate_independent: true, video_rate_multiplier: 1.1, video_max_inflight_per_user: 2,
  model_pricing: [{ models: ['text-model'], billing_mode: 'token', input_price: 0.001 }],
  image_price_1k: 0.5,
}

describe('group saves leave channel-managed video prices alone', () => {
  it.each(['openai', 'anthropic', 'gemini', 'antigravity', 'composite'])('omits hidden prices for %s without mutating the form', (platform) => {
    const form = { platform, ...controls, ...legacy }
    expect(withoutAsyncVideoPrices(form)).toEqual({ platform, ...controls })
    expect(form).toEqual({ platform, ...controls, ...legacy })
  })

  it('preserves the separately editable native Grok prices', () => {
    expect(withoutAsyncVideoPrices({ platform: 'grok', ...controls, ...legacy })).toEqual({
      platform: 'grok', ...controls, video_price_480p: 0.1, video_price_720p: 0.2, video_price_1080p: 0.3,
      video_model_prices: legacy.video_model_prices,
    })
  })

  it('preserves the separately editable native MiniMax model prices', () => {
    expect(withoutAsyncVideoPrices({ platform: 'minimax', ...controls, ...legacy })).toEqual({
      platform: 'minimax', ...controls, video_model_prices: legacy.video_model_prices,
    })
  })

  it('does not invent fields for simple-mode requests', () => {
    expect(withoutAsyncVideoPrices({ name: 'Renamed' })).toEqual({ name: 'Renamed' })
  })
})
