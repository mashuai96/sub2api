// Channel pricing owns asynchronous video prices. Do not replay hidden legacy
// group prices when saving unrelated group settings (including stale forms).
export function withoutAsyncVideoPrices<T extends Record<string, unknown>>(payload: T): T {
  const result = { ...payload }
  for (const key of [
    'video_pricing_mode',
    'video_price_rules',
    'video_per_request_price_480p',
    'video_per_request_price_720p',
    'video_per_request_price_1080p',
  ]) delete result[key]

  // These still have separate editors for the native Grok/MiniMax endpoints.
  if (payload.platform !== 'grok') {
    for (const resolution of ['480p', '720p', '1080p']) delete result[`video_price_${resolution}`]
  }
  if (payload.platform !== 'grok' && payload.platform !== 'minimax') delete result.video_model_prices
  return result
}
