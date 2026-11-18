import { describe, expect, it } from 'vitest'
import { mergeVideoProfiles, normalizeVideoCapability, videoSourceIdentity } from '../videoAdaptations'
import type { VideoAdaptationAccount, VideoCapabilityProfile } from '@/api/admin/videoAdaptations'

describe('video adaptation forms', () => {
  it('preserves false and requires evidence for fixed boolean behavior', () => {
    const pass: VideoCapabilityProfile = { model: 'video', fields: [], boolean_policies: { generate_audio: { mode: 'passthrough' }, watermark: { mode: 'fixed', value: false, reason: 'Verified upstream fixed behavior' } } }
    expect(normalizeVideoCapability(pass, '', '').boolean_policies?.watermark?.value).toBe(false)
    expect(normalizeVideoCapability(pass, '', '').fields).toEqual([])
    expect(() => normalizeVideoCapability({ ...pass, boolean_policies: { watermark: { mode: 'fixed', value: false } } }, '', '')).toThrow('booleanEvidenceRequired')
    expect(() => normalizeVideoCapability({ ...pass, rules: [{ from: 'watermark', action: 'omit', reason: 'conflict' }] }, '', '')).toThrow('booleanRuleConflict')
  })
  const profile: VideoCapabilityProfile = { model: ' video ', min_duration: 4, max_duration: 8, default_duration: 4, fields: [] }
  it('preserves explicit empty fields and validates duration choices', () => {
    expect(normalizeVideoCapability(profile, '4, 8, 4', '16:9 9:16')).toMatchObject({ model: 'video', durations: [4, 8], fields: [], aspect_ratios: ['16:9', '9:16'] })
    expect(() => normalizeVideoCapability(profile, '5,8', '')).toThrow('invalidDuration')
    expect(() => normalizeVideoCapability(profile, '4.5', '')).toThrow('invalidDuration')
    expect(() => normalizeVideoCapability(profile, '4', '0:2')).toThrow('invalidRatio')
    expect(profile.model).toBe(' video ')
  })
  it('keeps protocol inheritance and frame/geometry encoding', () => {
    expect(normalizeVideoCapability({ model: 'm', fields: null, geometry_encoding: 'resolution', frame_encoding: 'first_last_frame' }, '', '')).toMatchObject({ fields: null, geometry_encoding: 'resolution', frame_encoding: 'first_last_frame' })
    expect(() => normalizeVideoCapability({ model: 'm', fields: null, resolutions: ['720p'], default_resolution: '1080p' }, '', '')).toThrow('invalidResolution')
  })
  it('preserves adaptive aspect ratio from existing Wan rules', () => {
    expect(normalizeVideoCapability(profile, '4, 8', 'adaptive, 16:9, 9:16').aspect_ratios).toEqual(['adaptive', '16:9', '9:16'])
    expect(() => normalizeVideoCapability(profile, '4, 8', 'unsupported')).toThrow('invalidRatio')
  })
  it('groups sources by protocol and URL path without accepting secrets', () => {
    expect(videoSourceIdentity('https://VIDEO.invalid/v1/', 'openai_video')).toBe(videoSourceIdentity('https://video.invalid/v1', 'openai_video'))
    expect(videoSourceIdentity('https://video.invalid/v1', 'openai_video')).not.toBe(videoSourceIdentity('https://video.invalid', 'openai_video'))
    expect(() => videoSourceIdentity('https://video.invalid?key=secret', 'openai_video')).toThrow()
  })
  it('merges legacy sources without losing rules or hiding conflicts', () => {
    const account = (profiles: VideoCapabilityProfile[]): VideoAdaptationAccount => ({ id: 1, name: 'A', source_id: '', protocol: 'openai_video', base_url: 'https://video.invalid', models: [], profiles })
    expect(mergeVideoProfiles([account([profile]), account([profile, { model: 'other', fields: null }])])).toHaveLength(2)
    expect(() => mergeVideoProfiles([account([profile]), account([{ ...profile, max_duration: 12 }])])).toThrow('importConflict')
  })
})
