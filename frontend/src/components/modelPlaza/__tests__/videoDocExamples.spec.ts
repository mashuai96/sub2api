import { describe, it, expect } from 'vitest'
import { videoModelGuide } from '../videoModelGuide'
import { exampleModes, videoPayload, videoExample, videoOptions, videoFamily } from '../videoDocExamples'

describe('video integration examples', () => {
  it.each(videoModelGuide)('$model uses the supported minimum and media', doc => {
    const modes = exampleModes(doc)
    expect(modes.length).toBeGreaterThan(0)
    for (const mode of modes) {
      const payload = videoPayload(doc, mode)
      expect(payload.seconds).toBe(Number(doc.seconds.split('-')[0]))
      expect(doc.resolutions).toContain(payload.resolution)
      expect(doc.modes).toContain(payload.mode)
      if (mode === 'reference') { expect(doc.videos).toBeGreaterThan(0); expect(payload.reference_videos).toHaveLength(1) }
      if (!doc.modes.includes('text2video')) expect(payload.reference_images).toHaveLength(1)
      for (const language of ['curl','python','node'] as const) {
        for (const action of ['request','poll','download','workflow'] as const) {
          const code = videoExample(doc, mode, language, action, 'https://site.example')
          expect(code).toContain('https://site.example/v1/videos')
          expect(code).not.toContain('/v1/videos/tasks')
          expect(code).not.toMatch(/router\.yy2img|YM2API|sk-[a-zA-Z0-9]/)
          if (action === 'workflow') {
            expect(code).toContain('failed')
            expect(code).toContain('completed')
            expect(code).toContain('do not create again')
            expect(code).toContain('Idempotency-Key')
          }
        }
      }
    }
  })
  it('does not offer reference videos to P, unsupported modes or arbitrary fields', () => {
    const doc = videoModelGuide.find(d => d.model === 'wan3.0-video-p')!
    expect(exampleModes(doc)).not.toContain('reference')
    expect(() => videoPayload(doc, 'reference')).toThrow()
    expect(videoOptions(doc)).toEqual([])
    expect(videoOptions(videoModelGuide.find(d => d.model === 'seedance2.5')!)).toEqual(['generate_audio','watermark'])
    expect(new Set(videoModelGuide.map(d => videoFamily(d.model))).size).toBe(7)
  })
})
