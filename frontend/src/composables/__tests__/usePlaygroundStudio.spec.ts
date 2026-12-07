import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { defineComponent } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { usePlaygroundStudio } from '../usePlaygroundStudio'
import { GatewayRequestError } from '@/api/workspaceGateway'
import type { ApiKey } from '@/types'
const mocks=vi.hoisted(()=>({list:vi.fn(),stream:vi.fn()}))
vi.mock('@/api/workspaceGateway',async()=>({...await vi.importActual<typeof import('@/api/workspaceGateway')>('@/api/workspaceGateway'),listKeyModels:mocks.list,streamResponse:mocks.stream}))
let studio:ReturnType<typeof usePlaygroundStudio>
const wrappers:ReturnType<typeof mount>[]=[]
function setup(){const component=defineComponent({setup(){studio=usePlaygroundStudio();return()=>null}});const w=mount(component,{global:{plugins:[createI18n({legacy:false,locale:'en',messages:{}})]}});wrappers.push(w);return w}
const key=(id:number)=>({id,key:'secret-fixture-'+id,name:'Key '+id,status:'active'} as ApiKey)
async function ready(){studio.selectedKey.value=key(1);await flushPromises();studio.model.value='text-a';studio.active.value.draft='First question'}
beforeEach(()=>{vi.clearAllMocks();mocks.list.mockResolvedValue(['text-a']);mocks.stream.mockImplementation(async(_key,_model,_history,delta)=>{delta('Answer');return{requestId:'fixture-r1',elapsedMs:100,usage:{inputTokens:10,outputTokens:3}}})})
afterEach(()=>wrappers.splice(0).forEach(w=>w.unmount()))
describe('playground conversations and submission',()=>{
 it('keeps sessions separate and never submits while switching or choosing a key',async()=>{
  setup();await ready();expect(mocks.stream).not.toHaveBeenCalled();await studio.send()
  const original=studio.activeId.value;expect(studio.active.value.messages[1].content).toBe('Answer')
  studio.newConversation();await flushPromises();expect(studio.active.value.messages).toHaveLength(0)
  studio.selectConversation(original);await flushPromises();expect(studio.active.value.messages).toHaveLength(2)
  studio.selectedKey.value=key(2);await flushPromises();expect(studio.active.value.messages).toHaveLength(0)
  expect(studio.conversations.value.find(c=>c.id===original)?.key?.id).toBe(1)
  expect(mocks.stream).toHaveBeenCalledTimes(1)
 })
 it('preserves partial replies and blocks another send on uncertain completion',async()=>{
  setup();await ready();mocks.stream.mockImplementation(async(_key,_model,_history,delta)=>{delta('partial');throw new GatewayRequestError('interrupted',0,'request-x',true)})
  await studio.send();expect(studio.active.value.messages[1].content).toBe('partial');expect(studio.active.value.unknown).toBe(true)
  studio.active.value.draft='Again';await studio.send();expect(mocks.stream).toHaveBeenCalledTimes(1)
  const id=studio.activeId.value;studio.newConversation();studio.selectConversation(id);await flushPromises();expect(studio.active.value.unknown).toBe(true)
 })
 it('sends explicit settings and bounded history; Enter during IME does not submit',async()=>{
  setup();await ready();studio.active.value.settings.instructions='Be brief';studio.active.value.settings.maxOutput='1024';studio.active.value.settings.effort='low'
  studio.keydown(new KeyboardEvent('keydown',{key:'Enter',ctrlKey:true,isComposing:true}));expect(mocks.stream).not.toHaveBeenCalled()
  await studio.send();expect(mocks.stream.mock.calls[0][5]).toMatchObject({instructions:'Be brief',maxOutputTokens:1024,reasoningEffort:'low'})
  expect(mocks.stream.mock.calls[0][5]).not.toHaveProperty('temperature')
  studio.active.value.settings.historyTurns=1;studio.active.value.draft='Second';await studio.send()
  expect(mocks.stream.mock.calls[1][2]).toHaveLength(3)
 })
 it('validates attachments and clears plaintext keys on unmount',async()=>{
  const w=setup();await ready()
  await studio.attach([{name:'notes.md',size:10,text:async()=> '# Notes'} as File,{name:'bad.png',size:10,text:async()=> 'binary'} as File])
  expect(studio.active.value.attachments).toHaveLength(1);await studio.send()
  expect(mocks.stream.mock.calls[0][2][0].content).toContain('# Notes')
  const retained=studio.active.value;w.unmount();expect(retained.key).toBeNull();expect(retained.messages).toEqual([])
 })
})
