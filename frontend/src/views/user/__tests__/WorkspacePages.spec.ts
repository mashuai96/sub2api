import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import PlaygroundView from '../PlaygroundView.vue'
import ImageMCPView from '../ImageMCPView.vue'
import { GatewayRequestError } from '@/api/workspaceGateway'

const mocks=vi.hoisted(()=>({list:vi.fn(),stream:vi.fn(),request:vi.fn(),copy:vi.fn()}))
vi.mock('@/stores/auth',()=>({useAuthStore:()=>({user:null})}))
vi.mock('@/stores/app',()=>({useAppStore:()=>({siteName:'Test',cachedPublicSettings:{api_base_url:'https://site.example'}})}))
vi.mock('@/composables/useClipboard',()=>({useClipboard:()=>({copyToClipboard:mocks.copy})}))
vi.mock('@/components/layout/AppLayout.vue',()=>({default:{template:'<main><slot /></main>'}}))
vi.mock('vue-i18n',async()=>({...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),useI18n:()=>({locale:ref('en')})}))
vi.mock('@/api/workspaceGateway',async()=>({...await vi.importActual<typeof import('@/api/workspaceGateway')>('@/api/workspaceGateway'),listKeyModels:mocks.list,streamResponse:mocks.stream,gatewayRequest:mocks.request,readGatewayJSON:async(r:unknown)=>r}))
const key={id:1,key:'fixture-key',name:'Test key',status:'active',group:{platform:'openai'}}
const taskID='imgtask_'+'a'.repeat(32)
const result=(value:unknown)=>({result:{content:[{type:'text',text:JSON.stringify(value)}]}})
const wrappers:ReturnType<typeof mount>[]=[]
function page(component:typeof PlaygroundView|typeof ImageMCPView){
 const wrapper=mount(component,{global:{stubs:{
  WorkspaceKeyPicker:{name:'WorkspaceKeyPicker',props:['modelValue','disabled'],emits:['update:modelValue'],template:'<button data-test="pick" :disabled="disabled" @click="$emit(\'update:modelValue\', key)">Select key</button>',setup:()=>({key})},
  RouterLink:{template:'<a><slot /></a>'},
  BaseDialog:{props:['show'],emits:['close'],template:'<section v-if="show" role="dialog"><slot/><slot name="footer"/></section>'}
 }}});wrappers.push(wrapper);return wrapper
}
beforeEach(()=>{vi.clearAllMocks();mocks.list.mockResolvedValue(['model-a']);mocks.request.mockResolvedValue(result({data:[{id:'image-a'}]}))})
afterEach(()=>wrappers.splice(0).forEach(w=>w.unmount()))

describe('live customer workspace controls',()=>{
 it('never generates on mount or key selection, prevents a duplicate send, retains partial output on interruption',async()=>{
  let reject!: (e:Error)=>void
  mocks.stream.mockImplementation((_key,_model,_messages,delta)=>{delta('partial');return new Promise((_,bad)=>{reject=bad})})
  const wrapper=page(PlaygroundView);expect(mocks.stream).not.toHaveBeenCalled()
  await wrapper.get('[data-test="pick"]').trigger('click');await flushPromises();await wrapper.get('select').setValue('model-a');await wrapper.get('textarea').setValue('hello')
  expect(mocks.stream).not.toHaveBeenCalled()
  await wrapper.get('form').trigger('submit');await wrapper.get('form').trigger('submit')
  expect(mocks.stream).toHaveBeenCalledTimes(1);expect(wrapper.text()).toContain('partial')
  expect(wrapper.get('[data-test="pick"]').attributes('disabled')).toBeDefined()
  reject(new GatewayRequestError('interrupted',0,'request-x',true));await flushPromises()
  expect(wrapper.get('textarea').attributes('disabled')).toBeDefined();expect(wrapper.text()).toContain('request-x')
  expect(mocks.stream).toHaveBeenCalledTimes(1)
 })
 it('cancels a pending request when leaving without retrying it',async()=>{
  let signal:AbortSignal|undefined
  mocks.stream.mockImplementation((_a,_b,_c,_d,s)=>{signal=s;return new Promise(()=>{})})
  const wrapper=page(PlaygroundView);await wrapper.get('[data-test="pick"]').trigger('click');await flushPromises();await wrapper.get('select').setValue('model-a');await wrapper.get('textarea').setValue('hello');await wrapper.get('form').trigger('submit');wrapper.unmount()
  expect(signal?.aborted).toBe(true);expect(mocks.stream).toHaveBeenCalledTimes(1)
 })
 it('asks for confirmation before an image submission and queries the same task without resubmitting',async()=>{
  mocks.request.mockImplementation((_path,_key,options)=>{const name=options.body.params.name;return Promise.resolve(name==='list_image_models'?result({data:[{id:'image-a'}]}):result({id:taskID,status:name==='generate_image'?'processing':'completed',image_urls:['https://images.example/result.png','javascript:bad']}))})
  const wrapper=page(ImageMCPView);expect(mocks.request).not.toHaveBeenCalled();await wrapper.get('[data-test="pick"]').trigger('click');await flushPromises()
  await wrapper.findAll('button').find(b=>b.text()==='Check connection and models')!.trigger('click');await flushPromises()
  await wrapper.get('select').setValue('image-a');await wrapper.get('textarea').setValue('a landscape')
  await wrapper.findAll('button').find(b=>b.text()==='Generate image · uses allowance')!.trigger('click')
  expect(mocks.request.mock.calls.filter(c=>c[2].body.params.name==='generate_image')).toHaveLength(0)
  await wrapper.get('[role="dialog"]').findAll('button').find(b=>b.text()==='Generate')!.trigger('click');await flushPromises()
  expect(wrapper.text()).toContain(taskID)
  await wrapper.findAll('button').find(b=>b.text()==='Read existing task')!.trigger('click');await flushPromises()
  expect(mocks.request.mock.calls.filter(c=>c[2].body.params.name==='generate_image')).toHaveLength(1)
  expect(wrapper.find('a[href="https://images.example/result.png"]').exists()).toBe(true)
  expect(wrapper.find('a[href^="javascript:"]').exists()).toBe(false)
 })
 it('blocks another image submission after an uncertain network response',async()=>{
  mocks.request.mockImplementation((_path,_key,options)=>options.body.params.name==='list_image_models'?Promise.resolve(result({data:[{id:'image-a'}]})):Promise.reject(new Error('network failed')))
  const wrapper=page(ImageMCPView);await wrapper.get('[data-test="pick"]').trigger('click');await flushPromises();await wrapper.findAll('button').find(b=>b.text()==='Check connection and models')!.trigger('click');await flushPromises()
  await wrapper.get('select').setValue('image-a');await wrapper.get('textarea').setValue('a landscape');await wrapper.findAll('button').find(b=>b.text()==='Generate image · uses allowance')!.trigger('click');await wrapper.get('[role="dialog"]').findAll('button').find(b=>b.text()==='Generate')!.trigger('click');await flushPromises()
  const send=wrapper.findAll('button').find(b=>b.text()==='Generate image · uses allowance')!
  expect(send.attributes('disabled')).toBeDefined();expect(wrapper.text()).toContain('uncertain')
  expect(mocks.request.mock.calls.filter(c=>c[2].body.params.name==='generate_image')).toHaveLength(1)
 })
})
