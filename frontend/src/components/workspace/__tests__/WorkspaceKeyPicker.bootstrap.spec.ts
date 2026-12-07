import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import WorkspaceKeyPicker from '../WorkspaceKeyPicker.vue'
const mocks=vi.hoisted(()=>({list:vi.fn(),getById:vi.fn(),ensurePlaygroundDefault:vi.fn()}))
vi.mock('@/api/keys',()=>({keysAPI:mocks}))
const key={id:4,key:'fixture-secret',name:'网页体验台',status:'active',group:{name:'0.15',rate_multiplier:.15}}
function page(props={}){return mount(WorkspaceKeyPicker,{props:{modelValue:null,autoSelect:true,autoCreate:true,...props},global:{plugins:[createI18n({legacy:false,locale:'en',messages:{}})],stubs:{RouterLink:{template:'<a><slot/></a>'}}}})}
beforeEach(()=>{vi.clearAllMocks();mocks.list.mockResolvedValue({items:[],total:0});mocks.ensurePlaygroundDefault.mockResolvedValue(key);mocks.getById.mockResolvedValue(key)})
describe('playground key bootstrap',()=>{
 it('creates once only after an unfiltered empty key list',async()=>{const w=page();await flushPromises();expect(mocks.ensurePlaygroundDefault).toHaveBeenCalledTimes(1);expect(w.emitted('update:modelValue')?.at(-1)?.[0]).toEqual(key);await w.setProps({active:true});expect(mocks.ensurePlaygroundDefault).toHaveBeenCalledTimes(1);w.unmount()})
 it('selects existing keys without creating or changing them',async()=>{mocks.list.mockResolvedValue({items:[key],total:1});const w=page();await flushPromises();expect(mocks.ensurePlaygroundDefault).not.toHaveBeenCalled();expect(w.emitted('update:modelValue')?.[0]?.[0]).toEqual(key);w.unmount()})
 it('does not create when hidden or after a list error',async()=>{const w=page({active:false});await flushPromises();expect(mocks.ensurePlaygroundDefault).not.toHaveBeenCalled();w.unmount();mocks.list.mockRejectedValue(new Error('network'));const failed=page();await flushPromises();expect(mocks.ensurePlaygroundDefault).not.toHaveBeenCalled();failed.unmount()})
 it('does not treat an empty search result as an account with no keys',async()=>{mocks.list.mockResolvedValue({items:[],total:7});const w=page();await flushPromises();expect(mocks.ensurePlaygroundDefault).not.toHaveBeenCalled();w.unmount()})
 it('restores the original key instead of selecting another one',async()=>{mocks.list.mockResolvedValue({items:[{...key,id:9}],total:1});const w=page({initialId:4});await flushPromises();expect(mocks.getById).toHaveBeenCalledWith(4);expect(w.emitted('update:modelValue')?.[0]?.[0]).toEqual(key);expect(mocks.ensurePlaygroundDefault).not.toHaveBeenCalled();w.unmount()})
})
