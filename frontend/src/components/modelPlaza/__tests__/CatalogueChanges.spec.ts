import { mount, flushPromises } from '@vue/test-utils'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { createI18n } from 'vue-i18n'
import { reactive } from 'vue'
import CatalogueChanges from '../CatalogueChanges.vue'
import CatalogueChangeList from '../CatalogueChangeList.vue'
import zh from '@/i18n/locales/zh/catalogueChanges'
import help from '@/i18n/locales/zh/channelHelp'
const mocks = vi.hoisted(() => ({ get:vi.fn(), read:vi.fn(), navigation:vi.fn(), auth:{isAuthenticated:true,user:{id:1}} }))
vi.mock('@/api/client',()=>({apiClient:{get:mocks.navigation}}))
vi.mock('@/api/catalogueChanges', () => ({getCatalogueChanges:mocks.get,readCatalogueChanges:mocks.read}))
vi.mock('@/stores/auth', () => ({useAuthStore:()=>mocks.auth}))
const i18n = () => createI18n({legacy:false,locale:'zh',messages:{zh:{...zh,...help}}})
const feed = () => ({items:[{id:4,kind:'price',group_name:'Video',model:'seedance',created_at:'2026-11-10T06:00:00Z',changes:[{field:'video',unit:'second',before:0.6,after:0.8}]}],counts:{added:1,removed:2,price:1},unread:{added:0,removed:0,price:1},read_through:0,latest_id:4,next_cursor:0,checked_at:null})
beforeEach(()=>{vi.clearAllMocks();mocks.get.mockResolvedValue(feed());mocks.read.mockResolvedValue({});mocks.navigation.mockResolvedValue({data:{docs_enabled:true}});mocks.auth=reactive({isAuthenticated:true,user:{id:1}})})
describe('catalogue changes',()=>{
 it('renders old/new prices and direction',()=>{const w=mount(CatalogueChangeList,{props:{items:feed().items as never,readThrough:0},global:{plugins:[i18n()]}});expect(w.find('del').text()).toBe('$0.6/秒');expect(w.text()).toContain('$0.8/秒');expect(w.text()).toContain('涨价');w.unmount()})
 it('tabs query the selected type and read marker is bounded by displayed latest id',async()=>{const w=mount(CatalogueChanges,{global:{plugins:[i18n()]}});await flushPromises();await w.get('[aria-label="站内变动"]').trigger('click');await flushPromises();await w.findAll('[role="tab"]')[2]!.trigger('click');await flushPromises();expect(mocks.get.mock.lastCall?.[0].kind).toBe('price');await w.findAll('button').find(b=>b.text()==='全部标为已读')!.trigger('click');await flushPromises();expect(mocks.read).toHaveBeenCalledWith(4);w.unmount()})
 it('clears previous account data on user change',async()=>{const w=mount(CatalogueChanges,{global:{plugins:[i18n()]}});await flushPromises();mocks.get.mockImplementation(()=>new Promise(()=>{}));mocks.auth.user.id=2;await flushPromises();expect(w.text()).not.toContain('seedance');w.unmount()})
 it('does not fake successful reads on network failure',async()=>{mocks.read.mockRejectedValue(Error('offline'));const w=mount(CatalogueChanges,{global:{plugins:[i18n()]}});await flushPromises();await w.get('[aria-label="站内变动"]').trigger('click');await flushPromises();await w.findAll('button').find(b=>b.text()==='全部标为已读')!.trigger('click');await flushPromises();expect(w.text()).toContain('标记失败');w.unmount()})
})
