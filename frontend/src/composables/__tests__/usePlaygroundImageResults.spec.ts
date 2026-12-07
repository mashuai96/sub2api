import { defineComponent, ref } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { afterEach,beforeEach,describe,it,expect,vi } from 'vitest'
import type { ApiKey } from '@/types'
import { usePlaygroundImageResults } from '../usePlaygroundImageResults'
const mocks=vi.hoisted(()=>({read:vi.fn(),download:vi.fn(),save:vi.fn()}))
vi.mock('@/api/playgroundImages',async()=>({...await vi.importActual<typeof import('@/api/playgroundImages')>('@/api/playgroundImages'),readPlaygroundImageContent:mocks.read,downloadPlaygroundImage:mocks.download,savePlaygroundImageBlob:mocks.save}))
const id='imgtask_'+'a'.repeat(32),path='/v1/images/tasks/'+id+'/content/0'
const wrappers:ReturnType<typeof mount>[]=[]
beforeEach(()=>{vi.clearAllMocks();vi.stubGlobal('URL',class extends URL { static createObjectURL=vi.fn(()=> 'blob:fixture');static revokeObjectURL=vi.fn() });mocks.read.mockResolvedValue(new Blob(['fixture'],{type:'image/png'}))})
afterEach(()=>{wrappers.splice(0).forEach(w=>w.unmount());vi.unstubAllGlobals()})
function setup(){const key=ref<ApiKey|null>({id:1,key:'original-key'} as ApiKey),active=ref(true),task=ref({id,keyId:1,status:'completed' as const,image_urls:[],image_content_paths:[path]});let view!:ReturnType<typeof usePlaygroundImageResults>;const wrapper=mount(defineComponent({setup(){view=usePlaygroundImageResults(task,key,active);return()=>null}}),{global:{plugins:[createI18n({legacy:false,locale:'en',messages:{}})]}});wrappers.push(wrapper);return{key,active,task,view,wrapper}}
describe('owned image result previews',()=>{
 it('loads a stored image with its original key and downloads the same bytes without regeneration',async()=>{const s=setup();await flushPromises();expect(mocks.read).toHaveBeenCalledWith('original-key',id,path,expect.any(AbortSignal));expect(s.view.displayURLs.value).toEqual(['blob:fixture']);await s.view.downloadResult('blob:fixture','fixture');expect(mocks.save).toHaveBeenCalledTimes(1);expect(mocks.download).not.toHaveBeenCalled();s.wrapper.unmount();expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:fixture')})
 it('aborts stale reads and never displays the previous keys image',async()=>{let resolve!:(value:Blob)=>void;mocks.read.mockImplementation(()=>new Promise(r=>{resolve=r}));const s=setup();const signal=mocks.read.mock.calls[0][3];s.key.value={id:2,key:'different-key'} as ApiKey;await flushPromises();expect(signal.aborted).toBe(true);resolve(new Blob(['fixture'],{type:'image/png'}));await flushPromises();expect(s.view.displayURLs.value).toEqual([]);expect(URL.createObjectURL).not.toHaveBeenCalled()})
 it('shows a read error and retries only the stored image',async()=>{mocks.read.mockRejectedValueOnce(new Error('storage'));const s=setup();await flushPromises();expect(s.view.previewError.value).toContain('no new generation');await s.view.reloadPreview();expect(s.view.previewError.value).toBe('');expect(s.view.displayURLs.value).toEqual(['blob:fixture']);expect(mocks.read).toHaveBeenCalledTimes(2)})
})
