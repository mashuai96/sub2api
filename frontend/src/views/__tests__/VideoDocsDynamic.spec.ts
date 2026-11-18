import {mount,flushPromises} from '@vue/test-utils'
import {beforeEach,afterEach,describe,it,expect,vi} from 'vitest'
import {reactive} from 'vue'
import VideoDocsView from '../VideoDocsView.vue'
import {videoPayload,exampleModes} from '@/components/modelPlaza/videoDocExamples'
import {videoCapabilityRemarks} from '@/components/modelPlaza/videoModelRemarks'
const mocks=vi.hoisted(()=>({get:vi.fn(),auth:{user:{id:1}}}))
vi.mock('@/api/modelPlaza',()=>({getVideoCatalog:mocks.get}))
vi.mock('@/stores/auth',()=>({useAuthStore:()=>mocks.auth}))
vi.mock('@/composables/useClipboard',()=>({useClipboard:()=>({copyToClipboard:vi.fn()})}))
vi.mock('@/components/modelPlaza/HelpPageLayout.vue',()=>({default:{template:'<main><slot/></main>'}}))
vi.mock('vue-router',()=>({useRoute:()=>({query:{}}),useRouter:()=>({push:vi.fn()})}))
vi.mock('vue-i18n',()=>({useI18n:()=>({t:(s:string)=>s})}))
const spec={min_duration:4,max_duration:30,default_duration:5,resolutions:['480p','720p'],default_resolution:'720p',fields:['image','reference_images','reference_audio','aspect_ratio'],modes:['text2video','image2video','reference'],aspect_ratios:['16:9'],min_reference_images:0,max_reference_images:30,reference_mode_min_images:0,max_reference_videos:0,max_reference_audio:10,audio_requires_visual:true,family:'Test manufacturer',description:'Configured description'}
const response=(model:string)=>({groups:[{id:62,name:'Videos',rate_multiplier:1,models:[{name:model,platform:'openai',pricing:{video_price_rules:[{mode:'per_second',unit_price:0.1,resolution:'720p'}]},video_capabilities:[spec]}]}]})
beforeEach(()=>{vi.useFakeTimers();vi.clearAllMocks();mocks.auth=reactive({user:{id:1}});mocks.get.mockResolvedValue(response('new-model'))})
afterEach(()=>vi.useRealTimers())
describe('dynamic video documentation',()=>{
  it('shows configured capabilities before sales pricing has been configured',async()=>{
    const data=response('unpriced-model');data.groups[0]!.models[0]!.pricing.video_price_rules=[]
    mocks.get.mockResolvedValue(data)
    const w=mount(VideoDocsView,{global:{stubs:{RouterLink:{template:'<a><slot/></a>'},Icon:true,PlazaVideoPricingTable:true}}})
    await flushPromises();expect(w.text()).toContain('unpriced-model');expect(w.text()).toContain('Configured description');w.unmount()
  })
  it('refreshes new models from the catalog and removes stale data on failure',async()=>{
    const w=mount(VideoDocsView,{global:{stubs:{HelpPageLayout:{template:'<main><slot/></main>'},RouterLink:{template:'<a><slot/></a>'},Icon:true,PlazaVideoPricingTable:true}}})
    await flushPromises();expect(w.text()).toContain('new-model');expect(w.text()).toContain('Configured description')
    mocks.get.mockResolvedValue(response('another-model'));await vi.advanceTimersByTimeAsync(30000);await flushPromises()
    expect(w.text()).toContain('another-model');expect(w.text()).not.toContain('new-model')
    mocks.get.mockRejectedValue(new Error('disabled'));await vi.advanceTimersByTimeAsync(30000);await flushPromises()
    expect(w.text()).not.toContain('another-model');w.unmount()
  })
  it('builds examples and remarks from new capabilities without hardcoded model names',()=>{
    const doc={model:'brand-new',seconds:'4-30',resolutions:'480p / 720p',modes:spec.modes.join(','),images:'0-30',videos:0,audios:10,spec}
    expect(exampleModes(doc)).toEqual(['text','image','audio'])
    expect(videoPayload(doc,'image')).toMatchObject({seconds:4,resolution:'720p',input_reference:'https://example.com/reference.png'})
    expect(videoPayload(doc,'audio').reference_images).toHaveLength(1)
    expect(videoCapabilityRemarks(spec)).toContainEqual({key:'audioLimit',values:{count:10}})
  })
})
