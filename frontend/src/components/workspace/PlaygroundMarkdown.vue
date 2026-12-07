<template><div class="pg-markdown" @click="copyCode" v-html="html" /></template>
<script setup lang="ts">
import { ref, watch, onBeforeUnmount } from 'vue'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import { useClipboard } from '@/composables/useClipboard'
import { useWorkspaceLabels } from '@/composables/useWorkspaceLabels'
const props = defineProps<{ content: string; streaming?: boolean }>()
const { w } = useWorkspaceLabels(), { copyToClipboard } = useClipboard(), html = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
function render() {
  const clean = DOMPurify.sanitize(marked.parse(props.content.slice(0, 200000), { async: false, gfm: true, breaks: true }), {
    ALLOWED_TAGS: ['p','br','strong','em','del','code','pre','h1','h2','h3','h4','ul','ol','li','blockquote','a','hr','table','thead','tbody','tr','th','td'],
    ALLOWED_ATTR: ['href','title','class','start'], ALLOW_DATA_ATTR: false,
  })
  const doc = new DOMParser().parseFromString(clean, 'text/html')
  for (const el of doc.querySelectorAll('[class]')) {
    const value=el.getAttribute('class') || ''
    if (el.tagName!=='CODE' || !/^language-[\w-]+$/.test(value)) el.removeAttribute('class')
  }
  for (const a of doc.querySelectorAll('a')) { if (!/^https?:\/\//i.test(a.getAttribute('href') || '')) a.removeAttribute('href'); a.setAttribute('target','_blank'); a.setAttribute('rel','noopener noreferrer nofollow') }
  for (const pre of doc.querySelectorAll('pre')) {
    const block = doc.createElement('div'); block.className = 'pg-code-block'
    const bar = doc.createElement('div'); bar.className = 'pg-code-toolbar'
    const language = doc.createElement('span'); language.textContent = pre.querySelector('code')?.className.replace('language-', '').slice(0, 35) || 'text'
    const button = doc.createElement('button'); button.type = 'button'; button.dataset.copyCode = 'true'; button.textContent = w('复制代码','Copy code')
    bar.append(language, button); pre.replaceWith(block); block.append(bar, pre)
  }
  if (props.content.length > 200000) { const p = doc.createElement('p'); p.textContent = w('超长回复已收起部分显示，复制或导出可查看全文。','Long response shortened for display. Copy or export for the full text.'); doc.body.append(p) }
  html.value = doc.body.innerHTML
}
watch(() => [props.content, props.streaming], () => {
  if (!props.streaming || !html.value) { clearTimeout(timer); timer=undefined; render() }
  else if (!timer) timer=setTimeout(() => { timer=undefined; render() },80)
}, { immediate: true })
function copyCode(event: MouseEvent) { const button = (event.target as HTMLElement).closest<HTMLButtonElement>('[data-copy-code]'); const code = button?.closest('.pg-code-block')?.querySelector('pre'); if (code) void copyToClipboard(code.textContent || '') }
onBeforeUnmount(() => clearTimeout(timer))
</script>
