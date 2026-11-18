import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import VideoAdaptationsView from '../VideoAdaptationsView.vue'
import { videoAdaptationsAPI, type VideoAdaptationCatalog } from '@/api/admin/videoAdaptations'

vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('@/components/common/BaseDialog.vue', () => ({ default: { props: ['show'], template: '<div v-if="show" data-testid="dialog"><slot /></div>' } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, te: () => true }) }))
vi.mock('@/api/admin/videoAdaptations', () => ({ videoAdaptationsAPI: { get: vi.fn(), save: vi.fn() } }))
const catalog: VideoAdaptationCatalog = {
  revision: 'one', sources: [{ id: 'source', name: 'Source', base_url: 'https://video.invalid', protocol: 'openai_video', profiles: [{ model: 'video-a', min_duration: 4, max_duration: 8, default_duration: 4, fields: ['generate_audio'], resolutions: ['720p'] }] }],
  accounts: [{ id: 7, name: 'A', source_id: 'source', base_url: 'https://video.invalid', protocol: 'openai_video', profiles: [], models: ['video-a'] }]
}
beforeEach(() => {
  vi.resetAllMocks()
  vi.mocked(videoAdaptationsAPI.get).mockResolvedValue(structuredClone(catalog))
  vi.mocked(videoAdaptationsAPI.save).mockImplementation(async c => ({ ...structuredClone(c), revision: 'two' }))
})
const render = () => mount(VideoAdaptationsView, { global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } } })
describe('video adaptation management', () => {
  it('opens a read-only library and specifications without technical inputs or mutations', async () => {
    const w = render(); await flushPromises()
    expect(w.find('[aria-label="videoAdaptation.editModel"]').exists()).toBe(false)
    expect(w.find('[aria-label="videoAdaptation.deleteSource"]').exists()).toBe(false)
    expect(w.find('[data-testid="video-capability-form"]').exists()).toBe(false)
    await w.get('[aria-label="videoAdaptation.viewSpecs"]').trigger('click')
    expect(w.get('[data-testid="video-model-specs"]').text()).toContain('video-a')
    expect(w.get('[data-testid="video-model-specs"]').text()).toContain('videoAdaptation.fieldNames.generate_audio')
    expect(w.get('[data-testid="dialog"]').findAll('input,select,textarea,form')).toHaveLength(0)
    expect(videoAdaptationsAPI.save).not.toHaveBeenCalled()
    w.unmount()
  })
  it('loads a source and edits model rules without JSON or credential inputs', async () => {
    const w = render(); await flushPromises()
    expect(w.text()).toContain('Source'); expect(w.text()).toContain('video-a')
    expect(w.find('textarea').exists()).toBe(false)
    await w.get('[data-testid="adaptation-maintenance"]').setValue(true)
    await w.get('[aria-label="videoAdaptation.editModel"]').trigger('click')
    const input = w.get('input[data-testid="adaptation-model"]')
    await input.setValue('video-b')
    await w.get('[data-testid="dialog"] form').trigger('submit'); await flushPromises()
    expect(videoAdaptationsAPI.save).toHaveBeenCalledWith(expect.objectContaining({ revision: 'one', sources: [expect.objectContaining({ profiles: [expect.objectContaining({ model: 'video-b', fields: ['generate_audio'], resolutions: ['720p'] })] })] }))
    expect(w.find('[data-testid="dialog"]').exists()).toBe(false)
    w.unmount()
  })
  it('retains edits and reports stale writes without silently reloading', async () => {
    vi.mocked(videoAdaptationsAPI.save).mockRejectedValue({ status: 409 })
    const w = render(); await flushPromises()
    await w.get('[data-testid="adaptation-maintenance"]').setValue(true)
    await w.get('[aria-label="videoAdaptation.editModel"]').trigger('click')
    await w.get('[data-testid="adaptation-model"]').setValue('edited')
    await w.get('[data-testid="dialog"] form').trigger('submit'); await flushPromises()
    expect(w.text()).toContain('videoAdaptation.conflict')
    expect((w.get('[data-testid="adaptation-model"]').element as HTMLInputElement).value).toBe('edited')
    expect(videoAdaptationsAPI.get).toHaveBeenCalledTimes(1)
    w.unmount()
  })
  it('saves explicit boolean policies and requires evidence before fixing a value', async () => {
    const w = render(); await flushPromises()
    await w.get('[data-testid="adaptation-maintenance"]').setValue(true)
    await w.get('[aria-label="videoAdaptation.editModel"]').trigger('click')
    await w.get('[data-testid="boolean-policy-generate_audio"]').setValue('passthrough')
    await w.get('[data-testid="boolean-policy-watermark"]').setValue('false')
    await w.get('[data-testid="dialog"] form').trigger('submit'); await flushPromises()
    expect(videoAdaptationsAPI.save).not.toHaveBeenCalled()
    await w.get('[data-testid="boolean-reason-watermark"]').setValue('Verified fixture always returns watermark-free video')
    await w.get('[data-testid="dialog"] form').trigger('submit'); await flushPromises()
    expect(videoAdaptationsAPI.save).toHaveBeenCalledWith(expect.objectContaining({ sources: [expect.objectContaining({ profiles: [expect.objectContaining({
      boolean_policies: { generate_audio: { mode: 'passthrough', reason: '' }, watermark: { mode: 'fixed', value: false, reason: 'Verified fixture always returns watermark-free video' } }
    })] })] }))
    w.unmount()
  })
  it('prevents deleting a bound source or its last model', async () => {
    const w = render(); await flushPromises()
    await w.get('[data-testid="adaptation-maintenance"]').setValue(true)
    expect(w.get('[aria-label="videoAdaptation.deleteSource"]').attributes('disabled')).toBeDefined()
    expect(w.get('[aria-label="videoAdaptation.deleteModel"]').attributes('disabled')).toBeDefined()
    expect(videoAdaptationsAPI.save).not.toHaveBeenCalled()
    w.unmount()
  })
  it('does not persist advanced maintenance across visits', async () => {
    const w = render(); await flushPromises()
    await w.get('[data-testid="adaptation-maintenance"]').setValue(true)
    w.unmount()
    const next = render(); await flushPromises()
    expect(next.find('[aria-label="videoAdaptation.editModel"]').exists()).toBe(false)
    expect(videoAdaptationsAPI.save).not.toHaveBeenCalled()
    next.unmount()
  })
})
