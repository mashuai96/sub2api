import { defineComponent, ref } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { beforeEach, afterEach, describe, it, expect, vi } from 'vitest'
import { usePlaygroundStudio } from '../usePlaygroundStudio'
import { usePlaygroundImages } from '../usePlaygroundImages'
import { PLAYGROUND_HISTORY_PREFIX, savePlaygroundHistory } from '@/utils/playgroundHistory'
import type { ApiKey } from '@/types'
const mocks=vi.hoisted(()=>({list:vi.fn(),stream:vi.fn(),images:vi.fn(),submit:vi.fn(),read:vi.fn()}))
vi.mock('@/api/workspaceGateway',async()=>({...await vi.importActual<typeof import('@/api/workspaceGateway')>('@/api/workspaceGateway'),listKeyModels:mocks.list,streamResponse:mocks.stream}))
vi.mock('@/api/playgroundImages',async()=>({...await vi.importActual<typeof import('@/api/playgroundImages')>('@/api/playgroundImages'),listPlaygroundImageModels:mocks.images,submitPlaygroundImage:mocks.submit,readPlaygroundImageTask:mocks.read}))
const wrappers:ReturnType<typeof mount>[]=[]
const key={id:12,key:'fixture-secret-must-not-be-persisted',name:'My key',status:'active'} as ApiKey
function setup(user=1){const owner=ref<number|undefined>(user),visible=ref(true);let chat!:ReturnType<typeof usePlaygroundStudio>,images!:ReturnType<typeof usePlaygroundImages>;const wrapper=mount(defineComponent({setup(){chat=usePlaygroundStudio(owner);images=usePlaygroundImages(visible,owner);return()=>null}}),{global:{plugins:[createI18n({legacy:false,locale:'en',messages:{}})]}});wrappers.push(wrapper);return{chat,images,owner,wrapper}}
beforeEach(()=>{localStorage.clear();vi.clearAllMocks();mocks.list.mockResolvedValue(['another-model','gpt-6-astra']);mocks.images.mockResolvedValue([{id:'another-image'},{id:'gpt-image-2'}]);mocks.stream.mockImplementation(async(_key,_model,_history,delta)=>{delta('Saved answer');return{requestId:'fixture',elapsedMs:20}})})
afterEach(()=>{wrappers.splice(0).forEach(w=>w.unmount());vi.restoreAllMocks()})
describe('durable account-separated playground history',()=>{
 it('restores messages, settings and original key ID without persisting its credential',async()=>{
  const first=setup();first.chat.selectedKey.value=key;await flushPromises();expect(first.chat.model.value).toBe('gpt-6-astra');first.chat.active.value.draft='Remember this';first.chat.active.value.settings.instructions='Be concise';await first.chat.send();const id=first.chat.activeId.value;first.wrapper.unmount()
  const raw=Object.keys(localStorage).filter(k=>k.startsWith(PLAYGROUND_HISTORY_PREFIX)).map(k=>localStorage.getItem(k)).join('');expect(raw).not.toContain(key.key)
  const second=setup();expect(second.chat.activeId.value).toBe(id);expect(second.chat.active.value.messages).toHaveLength(2);expect(second.chat.active.value.settings.instructions).toBe('Be concise');expect(second.chat.selectedKey.value).toBeNull();expect(second.chat.active.value.keyId).toBe(12)
  second.chat.selectedKey.value=key;await flushPromises();expect(second.chat.activeId.value).toBe(id);expect(second.chat.active.value.messages[1].content).toBe('Saved answer');expect(mocks.stream).toHaveBeenCalledTimes(1)
 })
 it('isolates accounts and preserves explicit deletion across reload',async()=>{
  const first=setup();first.chat.selectedKey.value=key;await flushPromises();first.chat.active.value.draft='Account one';await first.chat.send();const id=first.chat.activeId.value;first.owner.value=2;await flushPromises();expect(first.chat.active.value.messages).toHaveLength(0);first.owner.value=1;await flushPromises();expect(first.chat.activeId.value).toBe(id);first.chat.deleteConversation(id);first.wrapper.unmount();const next=setup();expect(next.chat.conversations.value.some(c=>c.id===id)).toBe(false)
 })
 it('restores an interrupted reply as uncertain and never automatically resubmits',async()=>{
  savePlaygroundHistory(1,'chat','55',{id:55,title:'Unfinished',keyId:12,messages:[{id:1,role:'user',content:'hello'},{id:2,role:'assistant',content:'partial',state:'streaming'}],settings:{},model:'gpt-6-astra'})
  const state=setup();state.chat.selectedKey.value=key;await flushPromises();state.chat.active.value.draft='Again';await state.chat.send();expect(state.chat.active.value.unknown).toBe(true);expect(state.chat.active.value.messages[1].state).toBe('interrupted');expect(mocks.stream).not.toHaveBeenCalled()
 })
 it('restores image tasks and uses the preferred model without generating',async()=>{
  const id='imgtask_'+'a'.repeat(32);mocks.submit.mockResolvedValue({id,status:'completed',image_urls:['https://images.example/a.png']})
  const first=setup();first.images.key.value=key;await flushPromises();expect(first.images.model.value).toBe('gpt-image-2');first.images.prompt.value='Landscape';first.images.askGenerate();await first.images.generate();first.wrapper.unmount()
  const second=setup();expect(second.images.savedKeyId.value).toBe(12);second.images.key.value=key;await flushPromises();expect(second.images.tasks.value).toHaveLength(1);expect(second.images.current.value?.id).toBe(id);expect(mocks.submit).toHaveBeenCalledTimes(1);second.images.deleteTask(id);second.wrapper.unmount();expect(setup().images.tasks.value).toHaveLength(0)
 })
 it('persists the pending-submission guard before an image task ID is known',async()=>{
  let resolve!:(value:unknown)=>void;mocks.submit.mockImplementation(()=>new Promise(r=>{resolve=r}));const first=setup();first.images.key.value=key;await flushPromises();first.images.prompt.value='Pending';first.images.askGenerate();const pending=first.images.generate();first.wrapper.unmount();resolve({id:'imgtask_'+'b'.repeat(32),status:'processing',image_urls:[]});await pending
  const second=setup();second.images.key.value=key;await flushPromises();expect(second.images.uncertain.value).toBe(true);second.images.askGenerate();await second.images.generate();expect(mocks.submit).toHaveBeenCalledTimes(1)
 })
 it('reports storage failures instead of claiming the conversation was saved',async()=>{
  vi.spyOn(Storage.prototype,'setItem').mockImplementation(()=>{throw new DOMException('full','QuotaExceededError')});const state=setup();state.chat.selectedKey.value=key;await flushPromises();state.chat.active.value.draft='Important';await state.chat.send();expect(state.chat.historyError.value).toContain('not saved')
 })
})
