import {mount,flushPromises} from '@vue/test-utils'
import {describe,it,expect,vi,beforeEach} from 'vitest'
import VideoPortalControls from './VideoPortalControls.vue'
import {videoAdaptationsAPI} from '@/api/admin/videoAdaptations'
vi.mock('vue-i18n',()=>({useI18n:()=>({t:(s:string)=>s})}))
vi.mock('@/api/admin/videoAdaptations',()=>({videoAdaptationsAPI:{portal:vi.fn(),savePortal:vi.fn()}}))
beforeEach(()=>{vi.clearAllMocks();vi.mocked(videoAdaptationsAPI.portal).mockImplementation(async()=>({docs_enabled:true,status_enabled:true,plaza_link_enabled:true}))})
describe('video navigation persistence',()=>{
  it('saves a switch and publishes the new navigation state',async()=>{
    vi.mocked(videoAdaptationsAPI.savePortal).mockImplementation(async v=>({...v}))
    const listener=vi.fn();window.addEventListener('video-navigation-updated',listener)
    const w=mount(VideoPortalControls);await flushPromises();await w.get('#video-portal-docs_enabled').setValue(false);await flushPromises()
    expect(videoAdaptationsAPI.savePortal).toHaveBeenCalledWith({docs_enabled:false,status_enabled:true,plaza_link_enabled:true});expect(listener).toHaveBeenCalledOnce()
    window.removeEventListener('video-navigation-updated',listener);w.unmount()
  })
  it('restores saved values if persistence fails',async()=>{
    vi.mocked(videoAdaptationsAPI.savePortal).mockRejectedValue(new Error('save failed'))
    const w=mount(VideoPortalControls);await flushPromises();await w.get('#video-portal-docs_enabled').setValue(false);await flushPromises()
    expect((w.get('#video-portal-docs_enabled').element as HTMLInputElement).checked).toBe(true);expect(w.get('[role=alert]').text()).toBe('save failed');w.unmount()
  })
})
