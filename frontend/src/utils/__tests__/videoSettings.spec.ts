import { describe, expect, it } from 'vitest'
import { applyVideoSettings, defaultVideoProtocolConfig, videoSettingsFromAccount } from '../videoSettings'

describe('video account settings', () => {
  it('binds a reusable source and preserves the legacy rollback snapshot', () => {
    const form = videoSettingsFromAccount({ credentials: { video_protocol: 'openai_video', video_model_capabilities: [{ model: 'old' }] } })
    expect(form.sourceID).toBe('__legacy')
    form.sourceID = 'source-one'
    const saved = applyVideoSettings({ credentials: { api_key: 'private' } }, form)
    expect(saved.credentials.video_adaptation_source_id).toBe('source-one')
    expect(saved.credentials.api_key).toBe('private')
    expect(saved.credentials.video_model_capabilities).toEqual([{ model: 'old' }])
    expect(videoSettingsFromAccount(saved).sourceID).toBe('source-one')
    form.sourceID = ''; form.capabilities = '[]'
    const cleared = applyVideoSettings(saved, form)
    expect(cleared.credentials).not.toHaveProperty('video_adaptation_source_id')
    expect(cleared.credentials.video_model_capabilities).toEqual([])
  })
  it('round-trips per-model capabilities and rejects a non-array', () => {
    const profiles = [{ model: 'video-*', min_duration: 4, max_duration: 12, fields: ['generate_audio'] }]
    const saved = applyVideoSettings({}, { protocol: 'seedance_ark', concurrency: 2, config: '', capabilities: JSON.stringify(profiles) })
    expect(saved.credentials.video_model_capabilities).toEqual(profiles)
    expect(JSON.parse(videoSettingsFromAccount(saved).capabilities!)).toEqual(profiles)
    expect(() => applyVideoSettings({}, { protocol: 'seedance_ark', concurrency: 2, config: '', capabilities: '{}' })).toThrow()
  })
  it('round-trips JSON adapter settings without discarding other account fields', () => {
    const payload = { credentials: { api_key: 'secret' }, extra: { region: 'ap' } }
    const saved = applyVideoSettings(payload, {
      protocol: 'json_video', concurrency: 3,
      config: JSON.stringify(defaultVideoProtocolConfig)
    })
    expect(saved.credentials.api_key).toBe('secret')
    expect(saved.credentials.video_protocol).toBe('json_video')
    expect(saved.credentials.video_protocol_config).toEqual(defaultVideoProtocolConfig)
    expect(saved.extra).toEqual({ region: 'ap', video_concurrency: 3 })
    expect(videoSettingsFromAccount(saved).concurrency).toBe(3)
  })

  it('rejects malformed or non-object JSON before sending an account save', () => {
    const payload = { credentials: { api_key: 'secret' } }
    for (const config of ['{invalid', '[]', 'null', '42']) {
      expect(() => applyVideoSettings(payload, { protocol: 'json_video', concurrency: 1, config })).toThrow()
    }
    expect(payload.credentials).toEqual({ api_key: 'secret' })
  })

  it('removes stale JSON adapter configuration when disabled', () => {
    const saved = applyVideoSettings({ credentials: { video_protocol_config: { submit_path: '/old' } }, extra: {} },
      { protocol: '', concurrency: 0, config: '' })
    expect(saved.credentials.video_protocol).toBe('')
    expect(saved.credentials).not.toHaveProperty('video_protocol_config')
  })

  it('rejects invalid concurrency limits', () => {
    for (const concurrency of [-1, 1.5, Number.NaN]) {
      expect(() => applyVideoSettings({}, { protocol: 'grok_video', concurrency, config: '' })).toThrow()
    }
  })
})
