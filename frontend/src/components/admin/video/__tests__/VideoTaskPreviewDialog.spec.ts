import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import VideoTaskPreviewDialog from '../VideoTaskPreviewDialog.vue'
import type { VideoTaskRow } from '@/api/admin/videoTasks'

const { preview } = vi.hoisted(() => ({ preview: vi.fn() }))
vi.mock('@/api/admin/videoTasks', () => ({ videoTasksAPI: { preview } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
const row = (id: string, preview_status: VideoTaskRow['preview_status'] = 'available') => ({ id, model: id, preview_status }) as VideoTaskRow
const tasks = [row('vidtask_one'), row('vidtask_pending', 'pending'), row('vidtask_two')]
const result = (id: string) => ({ status: 'available', url: `/api/video-content/${id}?expires=9999999999&signature=test`, expires_at: 9999999999 })
const mountDialog = () => mount(VideoTaskPreviewDialog, { props: { task: tasks[0], tasks }, global: { stubs: { BaseDialog: { template: '<div><slot /></div>' } } } })
let wrapper: ReturnType<typeof mountDialog>
beforeEach(() => {
  preview.mockReset().mockImplementation(async id => result(id))
  vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(() => {})
  vi.spyOn(HTMLMediaElement.prototype, 'load').mockImplementation(() => {})
})
afterEach(() => { wrapper?.unmount(); vi.restoreAllMocks() })

describe('Video task preview', () => {
  it('loads a fresh selected-task link and navigates only playable rows', async () => {
    wrapper = mountDialog(); await flushPromises()
    expect(preview).toHaveBeenCalledWith('vidtask_one')
    expect(wrapper.get('video').attributes('src')).toBe(result('vidtask_one').url)
    expect(wrapper.get('a[download]').attributes('download')).toBe('vidtask_one')
    expect(wrapper.get('[aria-label="video.tasks.previewPrevious"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[aria-label="video.tasks.previewNext"]').trigger('click')
    expect(wrapper.emitted('select')?.[0]).toEqual([tasks[2]])
    await wrapper.setProps({ task: tasks[2] }); await flushPromises()
    expect(HTMLMediaElement.prototype.pause).toHaveBeenCalled()
    expect(wrapper.get('video').attributes('src')).toBe(result('vidtask_two').url)
    expect(wrapper.get('[aria-label="video.tasks.previewNext"]').attributes('disabled')).toBeDefined()
  })

  it('discards delayed responses after switching or closing', async () => {
    let resolveFirst!: (v: ReturnType<typeof result>) => void
    preview.mockImplementationOnce(() => new Promise(resolve => { resolveFirst = resolve }))
    wrapper = mountDialog()
    await wrapper.setProps({ task: tasks[2] }); await flushPromises()
    resolveFirst(result('vidtask_one')); await flushPromises()
    expect(wrapper.get('video').attributes('src')).toBe(result('vidtask_two').url)
    let resolveLast!: (v: ReturnType<typeof result>) => void
    preview.mockImplementationOnce(() => new Promise(resolve => { resolveLast = resolve }))
    await wrapper.get('[aria-label="video.tasks.previewRefresh"]').trigger('click')
    wrapper.unmount()
    resolveLast(result('vidtask_two')); await flushPromises()
    expect(HTMLMediaElement.prototype.pause).toHaveBeenCalled()
  })

  it.each(['pending', 'expired', 'unavailable'])('shows %s without a player or download', async status => {
    preview.mockResolvedValue({ status })
    wrapper = mountDialog(); await flushPromises()
    expect(wrapper.find('video').exists()).toBe(false)
    expect(wrapper.find('a[download]').exists()).toBe(false)
    expect(wrapper.text()).toContain(`video.tasks.previewStates.${status}`)
  })

  it('recovers from request and playback errors with a fresh link', async () => {
    preview.mockRejectedValueOnce(new Error('Unavailable'))
    wrapper = mountDialog(); await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('video.tasks.previewFailed')
    await wrapper.get('[aria-label="video.tasks.previewRefresh"]').trigger('click'); await flushPromises()
    await wrapper.get('video').trigger('error')
    expect(wrapper.find('video').exists()).toBe(false)
    expect(wrapper.get('[role="alert"]').text()).toContain('video.tasks.previewFailed')
    await wrapper.get('[aria-label="video.tasks.previewRefresh"]').trigger('click'); await flushPromises()
    expect(wrapper.find('video').exists()).toBe(true)
  })

  it.each(['javascript:alert(1)', 'https://upstream.invalid/video.mp4', '/api/video-content/vidtask_other?signature=test'])('rejects unsafe or wrong-task URL %s', async url => {
    preview.mockResolvedValue({ ...result('vidtask_one'), url })
    wrapper = mountDialog(); await flushPromises()
    expect(wrapper.find('video').exists()).toBe(false)
    expect(wrapper.find('a[download]').exists()).toBe(false)
  })

  it('uses browser-decoded dimensions and duration', async () => {
    wrapper = mountDialog(); await flushPromises()
    const video = wrapper.get('video')
    Object.defineProperties(video.element, { videoWidth: { value: 720 }, videoHeight: { value: 1280 }, duration: { value: 5.2 } })
    await video.trigger('loadedmetadata')
    expect(wrapper.get('[data-testid="video-metadata"]').text()).toContain('720 × 1280')
  })

  it('separates requested and billed specifications from decoded 720p output', async () => {
    preview.mockResolvedValue({ ...result('vidtask_one'), specifications: {
      requested_size: '1920x1080', requested_resolution: '1080p', requested_seconds: 8,
      billing_resolution: '1080p', billing_seconds: 8, file_verified: false
    } })
    wrapper = mountDialog(); await flushPromises()
    expect(wrapper.text()).toContain('video.tasks.specificationUnverified')
    const video = wrapper.get('video')
    Object.defineProperties(video.element, { videoWidth: { value: 1280 }, videoHeight: { value: 720 }, duration: { value: 7.93 } })
    await video.trigger('loadedmetadata')
    expect(wrapper.get('[data-testid="video-requested-specifications"]').text()).toContain('1920x1080')
    expect(wrapper.get('[data-testid="video-specification-mismatch"]').text()).toContain('video.tasks.specificationMismatch')
    expect(wrapper.get('[data-testid="video-metadata"]').text()).toContain('1280 × 720')
    preview.mockResolvedValue(result('vidtask_two'))
    await wrapper.setProps({ task: tasks[2] }); await flushPromises()
    expect(wrapper.find('[data-testid="video-specification-mismatch"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="video-requested-specifications"]').exists()).toBe(false)
  })
})
