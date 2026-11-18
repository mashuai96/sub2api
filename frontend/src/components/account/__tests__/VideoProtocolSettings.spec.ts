import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import VideoProtocolSettings from '../VideoProtocolSettings.vue'
import { videoAdaptationsAPI, type VideoAdaptationSource } from '@/api/admin/videoAdaptations'
import { applyVideoSettings, videoSettingsFromAccount, type VideoSettingsForm } from '@/utils/videoSettings'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/components/modelPlaza/VideoApiGuide.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@/api/admin/videoAdaptations', () => ({ videoAdaptationsAPI: { get: vi.fn() } }))
const source: VideoAdaptationSource = {
  id: 'yy2img', name: 'YY2IMG', base_url: 'https://video.invalid', protocol: 'openai_video',
  profiles: [{ model: 'video-a', fields: ['watermark'], resolutions: ['720p'] }]
}
beforeEach(() => {
  vi.resetAllMocks()
  vi.mocked(videoAdaptationsAPI.get).mockResolvedValue({ revision: '1', sources: [structuredClone(source)] })
})
function render(form = videoSettingsFromAccount(), baseUrl = 'https://old.invalid') {
  const w = mount(VideoProtocolSettings, {
    props: { modelValue: form, baseUrl, 'onUpdate:modelValue': (value: VideoSettingsForm) => w.setProps({ modelValue: value }), onSelectSource: (value: VideoAdaptationSource) => w.setProps({ baseUrl: value.base_url }) },
    global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } }
  })
  return w
}

describe('source-first video settings', () => {
  it('only shows one source selector, without protocol or JSON inputs', async () => {
    const w = render(); await flushPromises()
    expect(w.findAll('select')).toHaveLength(1)
    expect(w.find('textarea').exists()).toBe(false)
    expect(w.find('[data-testid="video-protocol"]').exists()).toBe(false)
    expect(w.emitted('update:modelValue')).toBeUndefined()
    expect(w.emitted('selectSource')).toBeUndefined()
    w.unmount()
  })
  it('explicit source choice sets protocol, URL and rules without altering other account data', async () => {
    const w = render({ ...videoSettingsFromAccount(), concurrency: 5 }); await flushPromises()
    await w.get('[data-testid="video-adaptation-source"]').setValue('yy2img'); await flushPromises()
    expect(w.props('modelValue')).toMatchObject({ protocol: 'openai_video', sourceID: 'yy2img', concurrency: 5 })
    expect(w.props('baseUrl')).toBe(source.base_url)
    expect(JSON.parse(w.props('modelValue').capabilities!)).toEqual(source.profiles)
    const payload = { credentials: { api_key: 'fixture', model_mapping: { 'public-a': 'video-a' } }, extra: { preserved: true } }
    const updated = applyVideoSettings(payload, w.props('modelValue'))
    expect(updated.credentials).toMatchObject(payload.credentials)
    expect(updated.extra).toMatchObject(payload.extra)
    expect(w.find('[role="alert"]').exists()).toBe(false)
    expect(w.text()).toContain('video-a')
    w.unmount()
  })
  it('does not overwrite existing snapshots when loading or refreshing the source', async () => {
    const form = { ...videoSettingsFromAccount(), sourceID: 'yy2img', protocol: 'openai_video', capabilities: '[{"model":"old-snapshot","fields":[]}]' }
    const before = structuredClone(form)
    const w = render(form); await flushPromises()
    await w.get('[data-testid="video-adaptation-source"]').trigger('focus'); await flushPromises()
    expect(w.props('modelValue')).toEqual(before)
    expect(w.emitted('selectSource')).toBeUndefined()
    expect(w.text()).toContain('videoAdaptation.sourceMismatch')
    w.unmount()
  })
  it('preserves an unavailable source and reports a failed library request', async () => {
    vi.mocked(videoAdaptationsAPI.get).mockRejectedValue(new Error('offline'))
    const form = { ...videoSettingsFromAccount(), sourceID: 'missing', protocol: 'openai_video' }
    const w = render(form); await flushPromises()
    expect((w.get('[data-testid="video-adaptation-source"]').element as HTMLSelectElement).value).toBe('missing')
    expect(w.text()).toContain('videoAdaptation.loadFailed')
    expect(w.text()).toContain('videoAdaptation.sourceMissing')
    expect(w.props('modelValue')).toEqual(form)
    expect(w.emitted('update:modelValue')).toBeUndefined()
    w.unmount()
  })
  it('keeps custom protocol and legacy rules intact behind advanced settings', async () => {
    const form = { ...videoSettingsFromAccount(), protocol: 'json_video', sourceID: '__legacy', config: '{"custom":"fixture"}', capabilities: '[{"model":"legacy","fields":[]}]' }
    const w = render(form); await flushPromises()
    expect(w.find('textarea').exists()).toBe(false)
    expect(w.text()).toContain('videoAdaptation.existingManual')
    await w.get('[data-testid="video-advanced"]').setValue(true)
    expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe(form.config)
    await w.get('[data-testid="video-advanced"]').setValue(false)
    expect(w.props('modelValue')).toEqual(form)
    expect(w.emitted('selectSource')).toBeUndefined()
    w.unmount()
  })
  it('rejects malformed catalog responses without breaking the account editor', async () => {
    vi.mocked(videoAdaptationsAPI.get).mockResolvedValue({ revision: '1' } as Awaited<ReturnType<typeof videoAdaptationsAPI.get>>)
    const w = render(); await flushPromises()
    expect(w.text()).toContain('videoAdaptation.loadFailed')
    expect(w.findAll('select')).toHaveLength(1)
    expect(w.emitted('update:modelValue')).toBeUndefined()
    w.unmount()
  })
  it('excludes empty and custom-JSON sources from one-step presets', async () => {
    vi.mocked(videoAdaptationsAPI.get).mockResolvedValue({ revision: '1', sources: [source, { ...source, id: 'empty', profiles: [] }, { ...source, id: 'custom', protocol: 'json_video' }] })
    const w = render(); await flushPromises()
    expect(w.find('option[value="empty"]').exists()).toBe(false)
    expect(w.find('option[value="custom"]').exists()).toBe(false)
    await w.get('[data-testid="video-adaptation-source"]').setValue('__manual')
    expect(w.find('[data-testid="video-advanced-settings"]').exists()).toBe(true)
    expect(w.props('modelValue').protocol).toBe('')
    w.unmount()
  })
  it('explicit disable removes the binding but leaves URL and advanced config intact', async () => {
    const w = render({ ...videoSettingsFromAccount(), sourceID: 'yy2img', protocol: 'openai_video' }, source.base_url); await flushPromises()
    await w.get('[data-testid="video-adaptation-source"]').setValue('')
    expect(w.props('modelValue')).toMatchObject({ protocol: '', sourceID: '', capabilities: '[]' })
    expect(w.props('baseUrl')).toBe(source.base_url)
    expect(w.emitted('selectSource')).toBeUndefined()
    w.unmount()
  })
  it('recognizes equivalent trailing-slash URLs without changing the saved URL', async () => {
    const w = render({ ...videoSettingsFromAccount(), sourceID: 'yy2img', protocol: 'openai_video' }, source.base_url + '/'); await flushPromises()
    expect(w.find('[role="alert"]').exists()).toBe(false)
    expect(w.props('baseUrl')).toBe(source.base_url + '/')
    w.unmount()
  })
})
