import { computed, nextTick, onBeforeUnmount, ref, watch, type Ref } from 'vue'
import type { ApiKey } from '@/types'
import { GatewayRequestError, listKeyModels, streamResponse, type ChatMessage, type StreamOptions, type StreamResult } from '@/api/workspaceGateway'
import { useWorkspaceLabels } from './useWorkspaceLabels'
import { readPlaygroundHistory, savePlaygroundHistory, deletePlaygroundHistory, preferredPlaygroundModel } from '@/utils/playgroundHistory'

export type StudioMessage = ChatMessage & { id: number; model?: string; reasoning?: string; state?: 'waiting' | 'streaming' | 'complete' | 'interrupted'; result?: StreamResult; attachments?: string[] }
type Attachment = { id: number; name: string; content: string; size: number }
type Settings = { instructions: string; temperatureEnabled: boolean; temperature: number; maxOutput: string; effort: '' | 'low' | 'medium' | 'high'; historyTurns: number }
type Conversation = { id: number; title: string; customTitle: boolean; createdAt: number; key: ApiKey | null; keyId: number | null; model: string; messages: StudioMessage[]; draft: string; attachments: Attachment[]; settings: Settings; unknown: boolean; error: string; requestId: string }
let sequence = 0
const defaults = (): Settings => ({ instructions: '', temperatureEnabled: false, temperature: .7, maxOutput: '', effort: '', historyTurns: 10 })

export function usePlaygroundStudio(owner?: Readonly<Ref<number | undefined>>) {
  const { w } = useWorkspaceLabels()
  function conversation(): Conversation { return { id: Number.parseInt(crypto.randomUUID().replace(/-/g,'').slice(0,13),16), title: w('新的灵感', 'New conversation'), customTitle: false, createdAt: Date.now(), key: null, keyId: null, model: '', messages: [], draft: '', attachments: [], settings: defaults(), unknown: false, error: '', requestId: '' } }
  const conversations = ref<Conversation[]>([conversation()]), activeId = ref(conversations.value[0].id)
  const active = computed(() => conversations.value.find(c => c.id === activeId.value)!)
  const busy = ref(false), modelNames = ref<string[]>([]), loadingModels = ref(false), catalogError = ref(''), notice = ref('')
  const scrollArea = ref<HTMLElement | null>(null), promptInput = ref<HTMLTextAreaElement | null>(null)
  const followOutput = ref(true), sessionQuery = ref(''), elapsedMs = ref(0)
  const historyError=ref('')
  let historyOwner=0,ownerVersion=0,restoring=false,saveTimer:ReturnType<typeof setTimeout>|undefined
  let catalogController: AbortController | undefined, requestController: AbortController | undefined, disposed = false, ticker: ReturnType<typeof setInterval> | undefined
  const filteredConversations = computed(() => conversations.value.filter(c => c.title.toLowerCase().includes(sessionQuery.value.toLowerCase())))
  const selectedKey = computed({ get: () => active.value.key, set: (key: ApiKey | null) => {
    if (busy.value) return
    // Keep previous conversations bound to their original key; never mix histories.
    if (active.value.messages.length && (active.value.key?.id ?? active.value.keyId) !== key?.id) {
      if (!newConversation(false)) return
      notice.value = w('已为新的 Key 创建独立会话，原对话仍在左侧。', 'A separate conversation was created for this key. Your previous chat remains in the sidebar.')
    }
    active.value.key = key
    active.value.keyId = key?.id ?? null
  } })
  const model = computed({ get: () => active.value.model, set: (value: string) => { if (!busy.value) active.value.model = value } })
  const outputLimitValid = computed(() => active.value.settings.maxOutput === '' || (Number.isInteger(Number(active.value.settings.maxOutput)) && Number(active.value.settings.maxOutput) >= 16 && Number(active.value.settings.maxOutput) <= 128000))
  const canSend = computed(() => !busy.value && !active.value.unknown && selectedKey.value?.status==='active' && !!model.value && modelNames.value.includes(model.value) && !!active.value.draft.trim() && outputLimitValid.value)
  const lastResult = computed(() => [...active.value.messages].reverse().find(m => m.result)?.result)
  async function refreshModels() {
    catalogController?.abort(); const c = new AbortController(); catalogController = c
    modelNames.value = []; catalogError.value = ''; loadingModels.value = false
    const item = active.value, key = item.key
    if (!key) return
    loadingModels.value = true
    try {
      const names = await listKeyModels(key.key, c.signal)
      if (!c.signal.aborted && !disposed && active.value.id === item.id) { modelNames.value = names; item.model = preferredPlaygroundModel(names,'gpt-6-astra',item.model) }
    } catch { if (!c.signal.aborted && !disposed) catalogError.value = w('模型目录暂时不可用，请重新读取。', 'Model catalog unavailable. Please reload.') }
    finally { if (catalogController === c) loadingModels.value = false }
  }
  watch(() => [active.value.id, active.value.key?.id], refreshModels)
  function newConversation(inherit = true) {
    if (busy.value) return false
    if (conversations.value.length >= 100) { notice.value = w('最多保留 100 个会话，请先导出或删除旧记录。', 'Up to 100 conversations are retained. Export or remove an older one first.'); return false }
    const item = conversation()
    if (inherit) { item.key = active.value.key; item.keyId = active.value.key?.id ?? active.value.keyId; item.model = active.value.model; item.settings = { ...active.value.settings } }
    conversations.value.unshift(item); activeId.value = item.id; notice.value = ''; followOutput.value = true
    return true
  }
  function selectConversation(id: number) { if (!busy.value) { activeId.value = id; notice.value = ''; followOutput.value = true; void scrollToBottom() } }
  function deleteConversation(id: number) {
    if (busy.value) return
    if(historyOwner){try{deletePlaygroundHistory(historyOwner,'chat',String(id))}catch{historyError.value=w('历史删除失败，请检查浏览器存储权限。','Could not delete history. Check browser storage permissions.');return}}
    const item = conversations.value.find(c => c.id === id)
    if (item) { item.key = null; item.messages = []; item.attachments = [] }
    conversations.value = conversations.value.filter(c => c.id !== id)
    if (!conversations.value.length) conversations.value = [conversation()]
    if (activeId.value === id) activeId.value = conversations.value[0].id
  }
  function rename(value: string) { const name = value.trim().slice(0, 60); if (name) { active.value.title = name; active.value.customTitle = true } }
  function usePrompt(value: string) { if (!busy.value && !active.value.unknown) { active.value.draft = value; void nextTick(() => promptInput.value?.focus()) } }
  function scrollChanged() { const el = scrollArea.value; if (el) followOutput.value = el.scrollHeight - el.scrollTop - el.clientHeight < 100 }
  async function scrollToBottom() { await nextTick(); const el = scrollArea.value; if (el && followOutput.value) el.scrollTop = el.scrollHeight }
  function jumpToBottom() { followOutput.value = true; void scrollToBottom() }
  function cancel() { requestController?.abort() }
  async function attach(files: FileList | File[]) {
    const target = active.value
    if (busy.value || target.unknown) return
    notice.value = ''
    for (const file of Array.from(files)) {
      if (target.attachments.length >= 3) { notice.value = w('每条消息最多添加 3 个文本文件。', 'Attach up to 3 text files per message.'); break }
      if (!/\.(txt|md|csv|json|js|ts|py|html|css|yaml|yml|log)$/i.test(file.name) || file.size > 100000 || target.attachments.reduce((n, f) => n + f.size, 0) + file.size > 100000) { notice.value = w('支持文本、Markdown 和代码文件，总大小不超过 100 KB。', 'Use text, Markdown or code files, up to 100 KB in total.'); continue }
      const content = await file.text()
      if (disposed || target.id !== active.value.id || busy.value) return
      if (content.includes('\0')) { notice.value = w('无法读取二进制文件，请添加文本文件。', 'Binary files are not supported.'); continue }
      target.attachments.push({ id: ++sequence, name: file.name, content, size: file.size })
    }
  }
  async function send() {
    if (!canSend.value) return
    const expectedOwner=ownerVersion
    const item = active.value, raw = item.draft.trim()
    const prompt = raw + item.attachments.map(f => '\n\n--- ' + w('附加文本', 'Attached text') + ': ' + f.name + ' ---\n' + f.content + '\n--- ' + w('文件结束', 'End of file') + ' ---').join('')
    const previous = item.messages.filter(m => m.state !== 'interrupted' && m.content).slice(-item.settings.historyTurns * 2).map(({ role, content }) => ({ role, content }))
    const history: ChatMessage[] = [...previous, { role: 'user', content: prompt }]
    if (JSON.stringify(history).length + item.settings.instructions.length > 300000) { item.error = w('上下文较长，请减少携带的轮数或文件内容。', 'Context is too long. Reduce history turns or attachments.'); return }
    item.messages.push({ id: ++sequence, role: 'user', content: prompt, attachments: item.attachments.map(f => f.name) })
    const reply: StudioMessage = { id: ++sequence, role: 'assistant', content: '', reasoning: '', model: item.model, state: 'waiting' }
    item.messages.push(reply)
    // Read the proxy stored in the array so incoming deltas remain reactive.
    const output = item.messages[item.messages.length - 1]
    if (!item.customTitle && item.messages.length === 2) item.title = raw.slice(0, 26)
    item.draft = ''; item.attachments = []; item.error = ''; item.requestId = ''; busy.value = true; notice.value = ''; followOutput.value = true; elapsedMs.value = 0
    persistHistory()
    const started = performance.now();const requestTicker=setInterval(() => { elapsedMs.value = performance.now() - started }, 100);ticker=requestTicker
    const c = new AbortController(); requestController = c; void scrollToBottom()
    const options: StreamOptions = { instructions: item.settings.instructions, ...(item.settings.temperatureEnabled ? { temperature: item.settings.temperature } : {}), ...(item.settings.maxOutput ? { maxOutputTokens: Number(item.settings.maxOutput) } : {}), ...(item.settings.effort ? { reasoningEffort: item.settings.effort } : {}), onReasoning: delta => { if (!disposed&&expectedOwner===ownerVersion) { output.reasoning += delta; void scrollToBottom() } } }
    try {
      const result = await streamResponse(item.key!.key, item.model, history, delta => { if (!disposed&&expectedOwner===ownerVersion) { output.content += delta; output.state = 'streaming'; void scrollToBottom() } }, c.signal, options)
      if (!disposed&&expectedOwner===ownerVersion) { output.state = 'complete'; output.result = result; item.requestId = result.requestId }
    } catch (e) {
      if (disposed||expectedOwner!==ownerVersion) return
      output.state = 'interrupted'; item.unknown = !(e instanceof GatewayRequestError) || e.uncertain
      item.requestId = e instanceof GatewayRequestError ? e.requestId : ''
      item.error = e instanceof GatewayRequestError && e.status ? w('请求未完成，HTTP ', 'Request did not complete, HTTP ') + e.status : w('连接中断或已停止等待。', 'Connection interrupted or waiting stopped.')
    } finally { clearInterval(requestTicker); if (!disposed&&expectedOwner===ownerVersion) { busy.value = false; elapsedMs.value = performance.now() - started; persistHistory(); void scrollToBottom() } }
  }
  function exportConversation() {
    if (!active.value.messages.length) return
    const data = '# ' + active.value.title + '\n\n' + active.value.messages.map(m => '## ' + (m.role === 'user' ? w('你', 'You') : (m.model || 'AI')) + '\n\n' + m.content + (m.state === 'interrupted' ? '\n\n> ' + w('此条回复未确认完成。', 'This response was not confirmed complete.') : '')).join('\n\n---\n\n')
    const url = URL.createObjectURL(new Blob([data], { type: 'text/markdown;charset=utf-8' }))
    const a = document.createElement('a'); a.href = url; a.download = 'riyue-chat-' + active.value.id + '.md'; a.click(); setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
  function keydown(event: KeyboardEvent) { if (event.key === 'Enter' && (event.ctrlKey || event.metaKey) && !event.isComposing && event.keyCode !== 229) { event.preventDefault(); void send() } }
  function persistHistory(){
    clearTimeout(saveTimer)
    if(!historyOwner||restoring||disposed)return
    try{
      for(const c of conversations.value){
        if(!c.messages.length&&!c.draft&&!c.keyId&&!c.key&&!c.customTitle)continue
        savePlaygroundHistory(historyOwner,'chat',String(c.id),{id:c.id,title:c.title,customTitle:c.customTitle,createdAt:c.createdAt,keyId:c.key?.id??c.keyId,model:c.model,messages:c.messages.map(m=>({id:m.id,role:m.role,content:m.content,model:m.model,reasoning:m.reasoning,state:m.state,result:m.result,attachments:m.attachments})),draft:c.draft,settings:c.settings,unknown:c.unknown||c.messages.some(m=>m.state==='waiting'||m.state==='streaming'),requestId:c.requestId})
      }
      savePlaygroundHistory(historyOwner,'chat','selected',{activeId:activeId.value})
      historyError.value=''
    }catch{historyError.value=w('历史暂未保存：浏览器存储不可用或已满。请导出重要会话，再删除旧记录。','History was not saved: browser storage is unavailable or full. Export important conversations and remove older records.')}
  }
  function restoreHistory(id:number|undefined){
    persistHistory();restoring=true;ownerVersion++;catalogController?.abort();requestController?.abort();clearInterval(ticker);busy.value=false;historyOwner=Number.isSafeInteger(id)&&Number(id)>0?Number(id):0
    const restored:Conversation[]=[];let selected=0
    try{
      for(const row of historyOwner?readPlaygroundHistory(historyOwner,'chat'):[]){
        if(row.id==='selected'){selected=Number((row.data as {activeId?:number}).activeId)||0;continue}
        const v=row.data as Partial<Conversation>
        if(!Number.isSafeInteger(v.id)||typeof v.title!=='string'||!Array.isArray(v.messages))continue
        const c=conversation();c.id=v.id!;c.title=v.title.slice(0,60);c.customTitle=!!v.customTitle;c.createdAt=Number(v.createdAt)||row.updatedAt
        c.keyId=Number.isSafeInteger(v.keyId)&&Number(v.keyId)>0?Number(v.keyId):null;c.model=typeof v.model==='string'?v.model.slice(0,256):'';c.draft=typeof v.draft==='string'?v.draft.slice(0,60000):'';c.unknown=!!v.unknown
        for(const message of v.messages){
          if(!message||!['user','assistant'].includes(message.role)||typeof message.content!=='string')continue
          const interrupted=message.state==='waiting'||message.state==='streaming'||message.state==='interrupted'
          if(interrupted)c.unknown=true
          c.messages.push({id:++sequence,role:message.role,content:message.content,model:typeof message.model==='string'?message.model:undefined,reasoning:typeof message.reasoning==='string'?message.reasoning:undefined,state:interrupted?'interrupted':message.state==='complete'?'complete':undefined,result:message.result,attachments:Array.isArray(message.attachments)?message.attachments.filter(n=>typeof n==='string'):undefined})
        }
        if(v.settings&&typeof v.settings==='object'){const s=v.settings;c.settings={instructions:typeof s.instructions==='string'?s.instructions.slice(0,20000):'',temperatureEnabled:!!s.temperatureEnabled,temperature:Number.isFinite(s.temperature)?Math.min(2,Math.max(0,s.temperature)):.7,maxOutput:typeof s.maxOutput==='string'?s.maxOutput.slice(0,12):'',effort:['low','medium','high'].includes(s.effort)?s.effort:'',historyTurns:[1,5,10,20].includes(s.historyTurns)?s.historyTurns:10}}
        c.requestId=typeof v.requestId==='string'?v.requestId.slice(0,512):'';if(c.unknown)c.error=w('上次请求未确认完成，请先核对用量，再开始新会话。','The previous request was unconfirmed. Check usage before starting a new conversation.')
        restored.push(c)
      }
      historyError.value=''
    }catch{historyError.value=w('历史读取失败，请检查浏览器存储权限。','Could not load history. Check browser storage permissions.')}
    for(const c of conversations.value)c.key=null
    conversations.value=restored.length?restored:[conversation()];activeId.value=restored.some(c=>c.id===selected)?selected:conversations.value[0].id;restoring=false
  }
  watch(conversations,()=>{if(!restoring&&!disposed){clearTimeout(saveTimer);saveTimer=setTimeout(persistHistory,400)}},{deep:true})
  watch(activeId,()=>{if(!restoring&&!disposed)persistHistory()})
  if(owner)watch(owner,restoreHistory,{immediate:true})
  window.addEventListener('pagehide',persistHistory)
  onBeforeUnmount(() => { persistHistory();disposed = true; clearTimeout(saveTimer);window.removeEventListener('pagehide',persistHistory);clearInterval(ticker); catalogController?.abort(); requestController?.abort(); for (const item of conversations.value) { item.key = null; item.messages = []; item.attachments = []; item.draft = '' } conversations.value = [] })
  return { active, activeId, conversations, filteredConversations, sessionQuery, selectedKey, model, modelNames, loadingModels, catalogError, refreshModels, historyError, busy, canSend, outputLimitValid, notice, elapsedMs, lastResult, scrollArea, promptInput, followOutput, scrollChanged, jumpToBottom, newConversation, selectConversation, deleteConversation, rename, usePrompt, cancel, attach, send, exportConversation, keydown }
}
