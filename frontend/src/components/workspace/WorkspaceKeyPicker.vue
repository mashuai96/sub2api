<template>
  <div class="ws-key-picker">
    <div class="ws-line"><label :for="pickerId">{{ w('选择 API Key','Choose an API key') }}</label><button v-if="compact" type="button" class="btn text" @click="searchOpen=!searchOpen">{{ w('搜索密钥','Search keys') }}</button><RouterLink v-else to="/keys">{{ w('管理密钥','Manage keys') }} ↗</RouterLink></div>
    <form v-show="!compact || searchOpen" class="ws-actions" @submit.prevent="!disabled && (page=1, load())"><input v-model="query" :disabled="disabled" class="input" :placeholder="w('按名称搜索密钥','Search keys by name')" :aria-label="w('搜索密钥','Search keys')"><button class="btn btn-secondary" :disabled="loading||disabled">{{ w('搜索','Search') }}</button></form>
    <select :id="pickerId" :value="modelValue?.id || ''" class="input" :disabled="loading||disabled" @change="choose(($event.target as HTMLSelectElement).value)">
      <option value="">{{ loading ? w('正在读取…','Loading…') : w('请选择密钥','Select a key') }}</option>
      <option v-if="modelValue && !keys.some(k=>k.id===modelValue?.id)" :value="modelValue.id">{{ modelValue.name }}</option>
      <option v-for="key in keys" :key="key.id" :value="key.id" :disabled="key.status!=='active' && !(allowReadOnlyKeys && ['expired','quota_exhausted'].includes(key.status))">{{ key.name }} · {{ key.group?.name || w('未分组','No group') }} · {{ key.status }}</option>
    </select>
    <p v-if="creating" role="status" class="ws-small">{{ w('正在从有权限且倍率不低于 0.15 的分组创建体验台 Key…','Creating a playground key in an authorized group with a rate of at least 0.15…') }}</p>
    <p v-if="error" role="alert" class="ws-error">{{ defaultError || w('无法读取密钥，请重试。','Unable to load keys. Please retry.') }}</p>
    <div v-if="total>pageSize" class="ws-line ws-small"><button class="btn btn-secondary" :disabled="page===1 || loading" @click="page--;load()">←</button><span>{{ page }} / {{ Math.ceil(total/pageSize) }}</span><button class="btn btn-secondary" :disabled="page*pageSize>=total || loading" @click="page++;load()">→</button></div>
  </div>
</template>
<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { keysAPI } from '@/api/keys'
import type { ApiKey } from '@/types'
import { useWorkspaceLabels } from '@/composables/useWorkspaceLabels'
const props=withDefaults(defineProps<{modelValue:ApiKey|null; initialId?:number; allowReadOnlyKeys?:boolean; disabled?:boolean; compact?:boolean; autoSelect?:boolean; autoCreate?:boolean; active?:boolean}>(),{active:true})
const emit=defineEmits<{(e:'update:modelValue',key:ApiKey|null):void}>()
const {w}=useWorkspaceLabels(),pickerId=useId(),keys=ref<ApiKey[]>([]),loading=ref(false),error=ref(false),query=ref(''),page=ref(1),total=ref(0),pageSize=100
let controller:AbortController|undefined
let disposed=false, attemptedCreate=false, initializing=false
const creating=ref(false),defaultError=ref('')
const searchOpen=ref(false)
async function load(){controller?.abort();const c=new AbortController();controller=c;loading.value=true;error.value=false
  try{const result=await keysAPI.list(page.value,pageSize,{search:query.value},{signal:c.signal});if(c.signal.aborted)return;keys.value=result.items;total.value=result.total}
  catch{if(!c.signal.aborted)error.value=true}finally{if(controller===c)loading.value=false}}
function choose(id:string){const key=keys.value.find(k=>k.id===Number(id))||(props.modelValue?.id===Number(id)?props.modelValue:null);emit('update:modelValue',key||null)}
async function initialize(){
  if(disposed||initializing||loading.value||props.active===false||props.modelValue||props.disabled)return
  initializing=true
  try{
    if(props.initialId){try{const key=await keysAPI.getById(props.initialId);if(disposed)return;if(!keys.value.some(k=>k.id===key.id))keys.value.unshift(key);emit('update:modelValue',key);return}catch{defaultError.value=w('历史 Key 已不可用，请选择其他 Key 开始新会话。','The historical key is unavailable. Select another key to start a new conversation.');return}}
    if(!props.autoSelect)return
    const usable=keys.value.filter(k=>k.status==='active'),existing=usable.find(k=>k.name==='网页体验台')||usable[0]
    if(existing){emit('update:modelValue',existing);return}
    if(!props.autoCreate||attemptedCreate||error.value||total.value!==0||query.value||page.value!==1)return
    attemptedCreate=true;creating.value=true;defaultError.value=''
    try{const key=await keysAPI.ensurePlaygroundDefault();if(disposed)return;keys.value.unshift(key);total.value++;emit('update:modelValue',key)}
    catch{if(!disposed){error.value=true;defaultError.value=w('暂未能创建默认 Key。请确认有可用的 OpenAI 分组，倍率不低于 0.15；已有 Key 不会被改动。','Could not create a default key. An authorized OpenAI group with a rate of at least 0.15 is required. Existing keys are unchanged.')}}
    finally{creating.value=false}
  }finally{initializing=false}
}
onMounted(async()=>{await load();await initialize()})
watch(()=>[props.active,props.initialId,props.modelValue?.id,props.disabled],()=>void initialize())
onBeforeUnmount(()=>{disposed=true;controller?.abort();keys.value=[]})
</script>
