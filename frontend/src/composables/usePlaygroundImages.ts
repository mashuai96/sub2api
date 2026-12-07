import { computed, onBeforeUnmount, ref, watch, type Ref } from 'vue'
import type { ApiKey } from '@/types'
import { useWorkspaceLabels } from './useWorkspaceLabels'
import { isImageTaskId, listPlaygroundImageModels, readPlaygroundImageTask, submitPlaygroundImage, safeImageResultURL, imageContentPaths, type ImageModel, type ImageTask, type ImageSubmission } from '@/api/playgroundImages'
import { readPlaygroundHistory, savePlaygroundHistory, preferredPlaygroundModel } from '@/utils/playgroundHistory'

export type StudioImageTask = ImageTask & { keyId: number; model: string; prompt: string; size: string; quality: string; receivedAt: number }
export function usePlaygroundImages(visible: Readonly<Ref<boolean>>, owner?: Readonly<Ref<number | undefined>>) {
  const { w } = useWorkspaceLabels()
  const key = ref<ApiKey|null>(null), models = ref<ImageModel[]>([]), model = ref(''), prompt = ref(''), size = ref(''), quality = ref('')
  const loading = ref(false), submitting = ref(false), querying = ref(false), error = ref(''), pollNote = ref(''), lookup = ref(''), confirmOpen = ref(false)
  const allTasks = ref<StudioImageTask[]>([]), selectedId = ref(''), uncertainKeys = ref(new Set<number>()), now = ref(Date.now())
  const historyError=ref(''),savedKeyId=ref<number>(),savedSettings=new Map<number,{model:string;prompt:string;size:string;quality:string}>()
  let historyOwner=0,restoring=false,saveTimer:ReturnType<typeof setTimeout>|undefined
  const tasks = computed(() => allTasks.value.filter(t => t.keyId === key.value?.id))
  const current = computed(() => tasks.value.find(t => t.id === selectedId.value) || null)
  const uncertain = computed(() => !!key.value && uncertainKeys.value.has(key.value.id))
  const hasPending = computed(() => tasks.value.some(t => t.status === 'processing'))
  const canGenerate = computed(() => !!key.value && key.value.status === 'active' && !!model.value && models.value.some(m => m.id === model.value) && !!prompt.value.trim() && prompt.value.length <= 16000 && size.value.length <= 64 && quality.value.length <= 32 && !loading.value && !submitting.value && !uncertain.value && !hasPending.value)
  const elapsed = computed(() => current.value ? Math.max(0, Math.floor((now.value - current.value.receivedAt)/1000)) : 0)
  const uncertainMessage = () => w('提交结果未确认。请先核对用量或用原 Key 查询任务，页面不会再次提交。', 'Submission is unconfirmed. Check usage or read the task using the original key; this page will not resubmit.')
  const controllers = new Set<AbortController>()
  let version = 0, disposed = false, catalog: AbortController | undefined, polling: ReturnType<typeof setTimeout> | undefined, polls = 0
  function stopPoll() { if (polling) clearTimeout(polling); polling = undefined }
  function armPoll() {
    stopPoll()
    if (disposed || !visible.value || document.hidden || current.value?.status !== 'processing' || querying.value) return
    if (polls >= 60) { pollNote.value = w('自动查询已暂停，任务仍可能在生成；稍后点“刷新结果”继续。', 'Automatic checks paused; the task may still be running. Refresh to continue.'); return }
    polling = setTimeout(() => { polls++; void refresh(false) }, polls < 12 ? 3000 : 5000)
  }
  async function loadModels() {
    catalog?.abort(); const selected = key.value, expected = version, c = new AbortController(); catalog = c
    models.value = []; error.value = ''; loading.value = false
    if (!selected) return
    loading.value = true
    try { const data = await listPlaygroundImageModels(selected.key,c.signal); if (disposed || c.signal.aborted || expected !== version) return; models.value = data; model.value = preferredPlaygroundModel(data.map(m=>m.id),'gpt-image-2',model.value); if (!data.length) error.value = w('此 Key 暂无可用图片模型，请切换到支持图片的分组。', 'No image models are available for this key. Choose an image-enabled group.') }
    catch { if (!disposed && !c.signal.aborted && expected === version) error.value = w('图片目录不可用，请检查 Key、图片分组与服务开关。', 'Image catalog unavailable. Check the key, group and feature settings.') }
    finally { if (catalog === c) loading.value = false }
  }
  function accept(result: ImageTask, keyId: number, params?: ImageSubmission) {
    const previous = allTasks.value.find(t => t.id === result.id && t.keyId === keyId)
    const task: StudioImageTask = { ...result, keyId, model: params?.model || previous?.model || '', prompt: params?.prompt || previous?.prompt || '', size: params?.size || previous?.size || '', quality: params?.quality || previous?.quality || '', receivedAt: previous?.receivedAt || Date.now() }
    const others=allTasks.value.filter(t => t.id !== result.id || t.keyId !== keyId)
    // History is removed explicitly by the user, never while another key is used.
    allTasks.value = [task,...others]
    selectedId.value = task.id; lookup.value = task.id; now.value = Date.now()
  }
  function askGenerate() { if (canGenerate.value) confirmOpen.value = true }
  async function generate() {
    if (!confirmOpen.value || !canGenerate.value || !key.value) return
    const selected = key.value, expected = version, data = { model:model.value,prompt:prompt.value.trim(),...(size.value.trim()?{size:size.value.trim()}:{}),...(quality.value?{quality:quality.value}:{}) }
    confirmOpen.value = false; submitting.value = true; error.value = ''; pollNote.value = ''; stopPoll()
    persistHistory()
    const c = new AbortController(); controllers.add(c)
    try { const result = await submitPlaygroundImage(selected.key,data,c.signal); if (disposed || expected !== version) return; accept(result,selected.id,data); polls = 0; armPoll() }
    catch { if (!disposed && expected === version) { uncertainKeys.value.add(selected.id); error.value = uncertainMessage() } }
    finally { controllers.delete(c); if (!disposed && expected === version) {submitting.value = false;persistHistory()} }
  }
  async function query(id: string, automatic = false) {
    if (!key.value || !isImageTaskId(id) || querying.value || submitting.value) return
    const selected = key.value, expected = version, c = new AbortController(); controllers.add(c); querying.value = true
    if (!automatic) { error.value=''; pollNote.value=''; polls=0 }
    stopPoll(); let success = false
    try { const result = await readPlaygroundImageTask(selected.key,id,c.signal); if (disposed || expected !== version) return; accept(result,selected.id); success = true }
    catch { if (!disposed && expected === version) { pollNote.value=w('暂时没有读取到任务结果，稍后可刷新；不会重新生成。', 'Could not read the task. Refresh later; no new generation will be submitted.'); if(!automatic) error.value=w('确认任务 ID、原 Key 是否匹配，或任务是否已过期。', 'Check the task ID, original key and task expiry.') } }
    finally { controllers.delete(c); if (!disposed && expected === version) { querying.value = false; if(success) armPoll() } }
  }
  const checkedMissingResults = new Set<string>()
  watch([current, visible], ([task, active]) => {
    if (!active || !task || task.status !== 'completed' || task.image_urls.length || task.image_content_paths?.length || !key.value) return
    const check = version + ':' + task.id
    if (checkedMissingResults.has(check)) return
    checkedMissingResults.add(check)
    void query(task.id, true) // recover old browser records by reading, never generating
  }, { flush: 'post' })
  function refresh(manual = true) { if (current.value) return query(current.value.id,!manual) }
  function selectTask(id: string) { if (submitting.value || querying.value || !tasks.value.some(t => t.id === id)) return; selectedId.value=id;lookup.value=id;pollNote.value='';polls=0;armPoll() }
  function reuse() { if (!current.value || submitting.value) return; prompt.value=current.value.prompt; if(models.value.some(m=>m.id===current.value!.model)) model.value=current.value.model;size.value=current.value.size;quality.value=current.value.quality }
  function beginNew() { if(submitting.value || querying.value)return; stopPoll(); selectedId.value='';lookup.value='';error.value=uncertain.value?uncertainMessage():'';pollNote.value=''; if(hasPending.value)pollNote.value=w('已有任务正在生成，请先选中该任务查看结果。','A task is already in progress. Select it to check the result.') }
  watch(key, (_next,previous) => { if(previous)savedSettings.set(previous.id,{model:model.value,prompt:prompt.value,size:size.value,quality:quality.value});version++;catalog?.abort();stopPoll();for(const c of controllers)c.abort();controllers.clear();submitting.value=false;querying.value=false;loading.value=false;selectedId.value=tasks.value[0]?.id||'';lookup.value=selectedId.value;const config=key.value?savedSettings.get(key.value.id):undefined;model.value=config?.model||'';if(config){prompt.value=config.prompt;size.value=config.size;quality.value=config.quality}models.value=[];error.value=uncertain.value?uncertainMessage():'';pollNote.value='';confirmOpen.value=false;polls=0;if(visible.value){void loadModels();armPoll()} })
  watch(visible, v => { if(v) { if(key.value && !models.value.length && !loading.value)void loadModels();armPoll() } else { stopPoll();confirmOpen.value=false } })
  function visibilityChanged() { if(document.hidden)stopPoll();else armPoll() }
  document.addEventListener('visibilitychange',visibilityChanged)
  const timer=setInterval(()=>{if(visible.value)now.value=Date.now()},1000)
  function deleteTask(id:string){if(submitting.value||querying.value||!tasks.value.some(t=>t.id===id&&t.status!=='processing'))return;allTasks.value=allTasks.value.filter(t=>t.id!==id||t.keyId!==key.value?.id);if(selectedId.value===id){selectedId.value=tasks.value[0]?.id||'';lookup.value=selectedId.value}persistHistory()}
  function persistHistory(){
    clearTimeout(saveTimer);if(!historyOwner||restoring||disposed)return
    try{
      if(key.value)savedSettings.set(key.value.id,{model:model.value,prompt:prompt.value,size:size.value,quality:quality.value})
      const ids=new Set([...allTasks.value.map(t=>t.keyId),...uncertainKeys.value,...savedSettings.keys()]);if(key.value)ids.add(key.value.id)
      for(const id of ids)savePlaygroundHistory(historyOwner,'images',String(id),{keyId:id,tasks:allTasks.value.filter(t=>t.keyId===id),uncertain:uncertainKeys.value.has(id)||(submitting.value&&key.value?.id===id),settings:savedSettings.get(id)})
      if(key.value)savePlaygroundHistory(historyOwner,'images','selected',{selectedKeyId:key.value.id})
      historyError.value=''
    }catch{historyError.value=w('图片历史暂未保存，浏览器存储不可用或已满；请复制任务 ID。','Image history was not saved: browser storage is unavailable or full. Copy the task ID.')}
  }
  function restoreHistory(id:number|undefined){
    persistHistory();restoring=true;version++;catalog?.abort();stopPoll();for(const c of controllers)c.abort();controllers.clear();key.value=null;allTasks.value=[];uncertainKeys.value.clear();savedSettings.clear();savedKeyId.value=undefined
    historyOwner=Number.isSafeInteger(id)&&Number(id)>0?Number(id):0
    try{
      for(const row of historyOwner?readPlaygroundHistory(historyOwner,'images'):[]){
        if(row.id==='selected'){const id=Number((row.data as {selectedKeyId?:number}).selectedKeyId);if(Number.isSafeInteger(id)&&id>0)savedKeyId.value=id;continue}
        const value=row.data as {keyId?:number;tasks?:StudioImageTask[];uncertain?:boolean;settings?:{model:string;prompt:string;size:string;quality:string}}
        if(!Number.isSafeInteger(value.keyId)||Number(value.keyId)<=0)continue
        const id=value.keyId!;if(!savedKeyId.value)savedKeyId.value=id;if(value.uncertain)uncertainKeys.value.add(id)
        for(const task of Array.isArray(value.tasks)?value.tasks:[]){if(!task||!isImageTaskId(task.id)||!['processing','completed','failed'].includes(task.status))continue;allTasks.value.push({id:task.id,keyId:id,status:task.status,image_urls:Array.isArray(task.image_urls)?task.image_urls.map(safeImageResultURL).filter((u):u is string=>!!u):[],image_content_paths:imageContentPaths(task.id,task.image_content_paths),model:typeof task.model==='string'?task.model:'',prompt:typeof task.prompt==='string'?task.prompt:'',size:typeof task.size==='string'?task.size:'',quality:typeof task.quality==='string'?task.quality:'',receivedAt:Number(task.receivedAt)||Date.now(),created_at:task.created_at,completed_at:task.completed_at,expires_at:task.expires_at})}
        const s=value.settings;if(s)savedSettings.set(id,{model:typeof s.model==='string'?s.model.slice(0,256):'',prompt:typeof s.prompt==='string'?s.prompt.slice(0,16000):'',size:typeof s.size==='string'?s.size.slice(0,64):'',quality:typeof s.quality==='string'?s.quality.slice(0,32):''})
      }
    }catch{historyError.value=w('无法读取图片历史，请检查浏览器存储权限。','Could not load image history. Check browser storage permissions.')}
    restoring=false
  }
  watch([allTasks,uncertainKeys,key,model,prompt,size,quality],()=>{if(!restoring&&!disposed){clearTimeout(saveTimer);saveTimer=setTimeout(persistHistory,400)}},{deep:true})
  if(owner)watch(owner,restoreHistory,{immediate:true})
  window.addEventListener('pagehide',persistHistory)
  onBeforeUnmount(()=>{persistHistory();disposed=true;version++;stopPoll();clearTimeout(saveTimer);window.removeEventListener('pagehide',persistHistory);clearInterval(timer);catalog?.abort();for(const c of controllers)c.abort();controllers.clear();document.removeEventListener('visibilitychange',visibilityChanged);key.value=null;allTasks.value=[];prompt.value='';uncertainKeys.value.clear();savedSettings.clear()})
  return { key,models,model,prompt,size,quality,loading,submitting,querying,error,pollNote,lookup,confirmOpen,tasks,current,uncertain,hasPending,canGenerate,elapsed,historyError,savedKeyId,deleteTask,loadModels,askGenerate,generate,query,refresh,selectTask,reuse,beginNew }
}
