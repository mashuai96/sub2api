import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import PlaygroundImages from '../PlaygroundImages.vue'
const mocks=vi.hoisted(()=>({list:vi.fn(),submit:vi.fn(),read:vi.fn(),download:vi.fn(),copy:vi.fn()}))
vi.mock('@/api/playgroundImages',async()=>({...await vi.importActual<typeof import('@/api/playgroundImages')>('@/api/playgroundImages'),listPlaygroundImageModels:mocks.list,submitPlaygroundImage:mocks.submit,readPlaygroundImageTask:mocks.read,downloadPlaygroundImage:mocks.download}))
vi.mock('@/composables/useClipboard',()=>({useClipboard:()=>({copyToClipboard:mocks.copy})}))
const key={id:1,key:'fixture-key',name:'Image key',status:'active'},id='imgtask_'+'b'.repeat(32)
const wrappers:ReturnType<typeof mount>[]=[]
function page(){
 const w=mount(PlaygroundImages,{
  props:{active:true},
  global:{
   plugins:[createI18n({legacy:false,locale:'en',messages:{}})],
   stubs:{
    WorkspaceKeyPicker:{props:['disabled','modelValue'],emits:['update:modelValue'],setup:()=>({key}),template:'<button data-key :disabled="disabled" @click="$emit(\'update:modelValue\',key)">Select key</button>'},
    RouterLink:{template:'<a><slot /></a>'},
    BaseDialog:{props:['show'],template:'<div role="dialog" v-if="show"><slot /><slot name="footer" /></div>'},
   },
  },
 });wrappers.push(w);return w
}
beforeEach(()=>{vi.clearAllMocks();mocks.list.mockResolvedValue([{id:'image-a'}]);mocks.submit.mockResolvedValue({id,status:'completed',image_urls:['https://images.example/a.png']});mocks.download.mockResolvedValue(undefined)})
afterEach(()=>wrappers.splice(0).forEach(w=>w.unmount()))
describe('inline playground images',()=>{
 it('selects a model directly in the composer and keeps settings synchronized without generating',async()=>{
  mocks.list.mockResolvedValue([{id:'gpt-image-2'},{id:'gpt-image-2.6-flare'}])
  const w=page();expect(w.get('select[aria-label="Switch image model"]').attributes('disabled')).toBeDefined()
  await w.get('[data-key]').trigger('click');await flushPromises()
  const footer=w.get('select[aria-label="Switch image model"]'),settings=w.get('select[aria-label="Image model"]')
  expect((footer.element as HTMLSelectElement).value).toBe('gpt-image-2')
  await footer.setValue('gpt-image-2.6-flare');expect((settings.element as HTMLSelectElement).value).toBe('gpt-image-2.6-flare')
  await settings.setValue('gpt-image-2');expect((footer.element as HTMLSelectElement).value).toBe('gpt-image-2')
  expect(mocks.submit).not.toHaveBeenCalled()
 })
 it('confirms a single generation, renders the result inline and downloads without another generation',async()=>{
  const w=page();await w.get('[data-key]').trigger('click');await flushPromises();await w.get('select[aria-label="Image model"]').setValue('image-a');await w.get('textarea').setValue('Landscape')
  await w.get('form').trigger('submit');expect(mocks.submit).not.toHaveBeenCalled();expect(w.get('[role="dialog"]').text()).toContain('Image key')
  await w.get('[role="dialog"]').findAll('button').find(b=>b.text()==='Generate · uses allowance')!.trigger('click');await flushPromises();expect(mocks.submit).toHaveBeenCalledTimes(1)
  expect(w.find('.pgi-image-button img').attributes('src')).toBe('https://images.example/a.png')
  await w.findAll('button').find(b=>b.text()==='Download image')!.trigger('click');await flushPromises();expect(mocks.download).toHaveBeenCalledTimes(1);expect(mocks.submit).toHaveBeenCalledTimes(1)
 })
 it('shows honest download fallback when a cross-origin result cannot be fetched',async()=>{
  mocks.download.mockRejectedValue(new Error('CORS'));const w=page();await w.get('[data-key]').trigger('click');await flushPromises();await w.get('select[aria-label="Image model"]').setValue('image-a');await w.get('textarea').setValue('Landscape');await w.get('form').trigger('submit');await w.get('[role="dialog"]').findAll('button').find(b=>b.text()==='Generate · uses allowance')!.trigger('click');await flushPromises();await w.findAll('button').find(b=>b.text()==='Download image')!.trigger('click');await flushPromises()
  expect(w.text()).toContain('Open the original image');expect(w.find('a[href="https://images.example/a.png"]').exists()).toBe(true)
 })
})
