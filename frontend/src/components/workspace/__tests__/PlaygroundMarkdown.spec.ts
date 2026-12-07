import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import PlaygroundMarkdown from '../PlaygroundMarkdown.vue'
const copy=vi.hoisted(()=>vi.fn())
vi.mock('@/composables/useClipboard',()=>({useClipboard:()=>({copyToClipboard:copy})}))
const global={plugins:[createI18n({legacy:false,locale:'zh',messages:{}})]}
beforeEach(()=>copy.mockClear())
describe('playground rich responses',()=>{
  it('renders headings, tables and code while removing active content and remote images',async()=>{
    const w=mount(PlaygroundMarkdown,{props:{content:'## 标题\n\n|A|B|\n|-|-|\n|1|2|\n\n```ts\nconst a = "<script>";\n```\n\n<script>alert(1)</script><img src="https://remote.invalid/pixel"><iframe src="https://remote.invalid"></iframe><a href="javascript:alert(1)">bad</a>\n\n[Good](https://example.invalid/page)'},global})
    expect(w.get('h2').text()).toBe('标题');expect(w.find('table').exists()).toBe(true)
    expect(w.findAll('script,img,iframe,svg')).toHaveLength(0)
    expect(w.find('a[href^="javascript:"]').exists()).toBe(false)
    expect(w.get('a[href="https://example.invalid/page"]').attributes('rel')).toContain('noopener')
    await w.get('[data-copy-code]').trigger('click');expect(copy).toHaveBeenCalledWith('const a = "<script>";\n')
    w.unmount()
  })
  it('updates a streaming block and flushes final content',async()=>{
    const w=mount(PlaygroundMarkdown,{props:{content:'Hello',streaming:true},global})
    expect(w.text()).toBe('Hello')
    await w.setProps({content:'Hello **world**',streaming:false});await flushPromises()
    expect(w.get('strong').text()).toBe('world');w.unmount()
  })
})
