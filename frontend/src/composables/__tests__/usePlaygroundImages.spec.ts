import { defineComponent, ref } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { usePlaygroundImages } from '../usePlaygroundImages'
import type { ApiKey } from '@/types'
const mocks=vi.hoisted(()=>({list:vi.fn(),submit:vi.fn(),read:vi.fn()}))
vi.mock('@/api/playgroundImages',async()=>({...await vi.importActual<typeof import('@/api/playgroundImages')>('@/api/playgroundImages'),listPlaygroundImageModels:mocks.list,submitPlaygroundImage:mocks.submit,readPlaygroundImageTask:mocks.read}))
const id='imgtask_'+'a'.repeat(32),key=(id:number)=>({id,key:'key-'+id,name:'Key '+id,status:'active'} as ApiKey)
let state:ReturnType<typeof usePlaygroundImages>,visible=ref(true)
const wrappers:ReturnType<typeof mount>[]=[]
function setup(){visible=ref(true);const w=mount(defineComponent({setup(){state=usePlaygroundImages(visible);return()=>null}}),{global:{plugins:[createI18n({legacy:false,locale:'en',messages:{}})]}});wrappers.push(w);return w}
async function ready(){state.key.value=key(1);await flushPromises();state.model.value='image-a';state.prompt.value='A landscape'}
beforeEach(()=>{vi.clearAllMocks();vi.spyOn(document,'hidden','get').mockReturnValue(false);mocks.list.mockResolvedValue([{id:'image-a'}]);mocks.submit.mockResolvedValue({id,status:'processing',image_urls:[]});mocks.read.mockResolvedValue({id,status:'completed',image_urls:['https://images.example/a.png']})})
afterEach(()=>{wrappers.splice(0).forEach(w=>w.unmount());vi.useRealTimers();vi.restoreAllMocks()})
describe('image creation state',()=>{
 it('requires confirmation, prevents duplicate submissions and polls only the same task',async()=>{
  vi.useFakeTimers();setup();await ready();await state.generate();expect(mocks.submit).not.toHaveBeenCalled()
  state.askGenerate();await state.generate();await state.generate();expect(mocks.submit).toHaveBeenCalledTimes(1)
  expect(state.canGenerate.value).toBe(false)
  await vi.advanceTimersByTimeAsync(3000);expect(mocks.read).toHaveBeenCalledTimes(1)
  expect(mocks.read.mock.calls[0].slice(0,2)).toEqual(['key-1',id]);expect(state.current.value?.status).toBe('completed');expect(mocks.submit).toHaveBeenCalledTimes(1)
 })
 it('keeps ambiguous submissions blocked across mode and key switches',async()=>{
  setup();await ready();mocks.submit.mockRejectedValue(new Error('network'))
  state.askGenerate();await state.generate();expect(state.uncertain.value).toBe(true)
  visible.value=false;await flushPromises();visible.value=true;await flushPromises();state.beginNew();state.askGenerate();await state.generate();expect(mocks.submit).toHaveBeenCalledTimes(1)
  state.key.value=key(2);await flushPromises();expect(state.uncertain.value).toBe(false);state.key.value=key(1);await flushPromises();expect(state.uncertain.value).toBe(true)
 })
 it('retains per-key tasks, reads with the original key and never exposes another key’s gallery',async()=>{
  setup();await ready();state.askGenerate();await state.generate();state.key.value=key(2);await flushPromises();expect(state.tasks.value).toHaveLength(0)
  state.key.value=key(1);await flushPromises();expect(state.tasks.value).toHaveLength(1);state.selectTask(id);await state.refresh();expect(mocks.read.mock.calls[0][0]).toBe('key-1')
 })
 it('pauses when hidden and stops polling after a read failure without losing the task',async()=>{
  vi.useFakeTimers();setup();await ready();state.askGenerate();await state.generate();visible.value=false;await flushPromises();await vi.advanceTimersByTimeAsync(20000);expect(mocks.read).not.toHaveBeenCalled()
  visible.value=true;await flushPromises();mocks.read.mockRejectedValue(new Error('temporary'));await vi.advanceTimersByTimeAsync(3000);expect(mocks.read).toHaveBeenCalledTimes(1)
  await vi.advanceTimersByTimeAsync(20000);expect(mocks.read).toHaveBeenCalledTimes(1);expect(state.current.value?.id).toBe(id);expect(state.current.value?.status).toBe('processing');expect(mocks.submit).toHaveBeenCalledTimes(1)
 })
 it('can recover a completed task without generating and clears credentials on unmount',async()=>{
  const w=setup();await ready();await state.query(id);expect(state.current.value?.id).toBe(id);expect(mocks.submit).not.toHaveBeenCalled();w.unmount();expect(state.key.value).toBeNull()
 })
})
