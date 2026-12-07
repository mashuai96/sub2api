<template>
  <AppLayout workspace-content>
    <WorkspaceHeading :title="w('生图 MCP','Image MCP')" :description="w('把图片能力接入你的工具，沿用当前 Key、任务与账单。','Connect image tools with your existing key, tasks and billing.')"><RouterLink to="/usage" class="btn btn-secondary">{{ w('查看用量','Usage history') }}</RouterLink></WorkspaceHeading>
    <div class="ws-columns">
      <section class="ws-panel">
        <h2>{{ w('连接配置','Connection settings') }}</h2>
        <p class="ws-small ws-section">{{ w('使用普通 API Key，不使用管理 MCP 的 OAuth 凭据。','Use an inference API key, not management MCP OAuth credentials.') }}</p>
        <pre class="ws-code"><code>{{ configuration }}</code></pre>
        <button class="btn btn-secondary" @click="copyToClipboard(configuration)">{{ w('复制 Codex 配置','Copy Codex configuration') }}</button>
        <p class="ws-note">{{ w('先在本机设置 RIYUE_API_KEY 环境变量，再把这段配置合入现有文件。配置中只引用变量名。','Set RIYUE_API_KEY locally, then merge this into your existing configuration. Only the variable name is included.') }}</p>
        <WorkspaceKeyPicker v-model="selectedKey" auto-select auto-create allow-read-only-keys :disabled="submitting || checking || querying" />
        <div class="ws-actions"><button class="btn btn-primary" :disabled="!selectedKey || checking || submitting" @click="checkConnection">{{ checking?w('检查中…','Checking…'):w('检查连接与模型','Check connection and models') }}</button><span v-if="connected" class="ws-success">{{ w('连接成功 · 未测试生成','Connected · generation not tested') }}</span></div>
        <p v-if="error" role="alert" class="ws-error">{{ error }}</p>
      </section>
      <section class="ws-panel">
        <h2>{{ w('可用工具','Available tools') }}</h2>
        <div v-for="tool in toolDescriptions" :key="tool.name" class="ws-task"><div><b>{{ tool.name }}</b><small>{{ tool.description }}</small></div><span class="ws-badge">{{ tool.write?w('生成 / 计费','Paid generation'):w('只读','Read only') }}</span></div>
        <p class="ws-note">{{ w('目录来自当前 Key 可访问的普通模型服务。生成使用已有图片任务和存储，沿用当前分组权限与计费。','The catalog comes from models visible to this key. Generation uses existing image tasks, storage, group permissions and billing.') }}</p>
      </section>
    </div>
    <section class="ws-panel ws-section">
      <div class="ws-line"><h2>{{ w('生成与查询任务','Generate and inspect tasks') }}</h2><span class="ws-small">{{ w('任务绑定当前 Key','Tasks belong to the selected key') }}</span></div>
      <div class="ws-columns ws-section"><div>
        <label class="ws-label"><span>{{ w('模型','Model') }}</span><select v-model="model" class="input" :disabled="!connected||submitting"><option value="">{{ w('检查连接后选择模型','Check connection, then select a model') }}</option><option v-for="name in models" :key="name">{{ name }}</option></select></label>
        <label class="ws-label"><span>{{ w('图片描述','Image prompt') }}</span><textarea v-model="prompt" class="input min-h-28" maxlength="16000" :disabled="submitting" /></label>
        <p class="ws-small">{{ w('每次提交一张图片，使用模型默认参数，按实际网关规则计费。','Each submission requests one image with model defaults and uses existing gateway billing.') }}</p>
        <button class="btn btn-primary ws-section" :disabled="!selectedKey||!connected||!model||!prompt.trim()||submitting||uncertain" @click="confirmGenerate=true">{{ submitting?w('正在提交…','Submitting…'):w('生成图片 · 使用账户额度','Generate image · uses allowance') }}</button>
        <p v-if="uncertain" role="alert" class="ws-note">{{ w('本次提交结果不明确。请先核对用量或已有任务，不要重复生成。刷新页面也不会取消已提交的任务。','The submission result is uncertain. Check usage or an existing task before generating again. Reloading does not cancel an accepted task.') }}</p>
      </div><div>
        <label class="ws-label"><span>{{ w('已有任务 ID','Existing task ID') }}</span><input v-model="lookupID" class="input" placeholder="imgtask_…" :disabled="querying" /></label>
        <button class="btn btn-secondary" :disabled="!selectedKey||querying||!validTaskID(lookupID)" @click="queryTask(lookupID)">{{ querying?w('查询中…','Loading…'):w('查询原任务','Read existing task') }}</button>
        <p class="ws-small ws-section">{{ w('查询不会发起新的生成。离开页面前可复制任务 ID，之后使用同一把 Key 查询。','Reading a task never starts generation. Copy its ID before leaving and query later using the same key.') }}</p>
        <div v-for="task in tasks" :key="task.id" class="ws-task"><div><b>{{ task.status }}</b><small>{{ task.id }}</small></div><div class="ws-actions"><button class="btn btn-secondary" @click="copyToClipboard(task.id)">{{ w('复制 ID','Copy ID') }}</button><button class="btn btn-secondary" :disabled="querying" @click="queryTask(task.id)">{{ w('查询','Read') }}</button></div></div>
      </div></div>
      <div v-if="currentTask" class="ws-section"><h3>{{ w('任务结果','Task result') }} · {{ currentTask.status }}</h3><p v-if="currentTask.status==='failed'" class="ws-error">{{ w('生成失败，请按任务 ID 核对用量与错误记录。','Generation failed. Review usage and errors using the task ID.') }}</p><div v-for="url in currentTask.image_urls||[]" :key="url"><a :href="url" target="_blank" rel="noopener noreferrer" class="btn btn-secondary ws-section">{{ w('打开图片结果','Open image result') }} ↗</a></div></div>
    </section>
    <BaseDialog :show="confirmGenerate" :title="w('确认生成图片','Confirm image generation')" @close="confirmGenerate=false"><p>{{ w('将使用所选 Key 提交一张图片，并按网关规则消耗额度。','Submit one image using the selected key and existing gateway billing.') }}</p><p class="ws-small mt-3">{{ model }} · {{ selectedKey?.name }}</p><template #footer><button class="btn btn-secondary" @click="confirmGenerate=false">{{ w('取消','Cancel') }}</button><button class="btn btn-primary" :disabled="submitting" @click="generate">{{ w('确认生成','Generate') }}</button></template></BaseDialog>
  </AppLayout>
</template>
<script setup lang="ts">
import {computed,onBeforeUnmount,ref,watch} from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import WorkspaceHeading from '@/components/workspace/WorkspaceHeading.vue'
import WorkspaceKeyPicker from '@/components/workspace/WorkspaceKeyPicker.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import {useWorkspaceLabels} from '@/composables/useWorkspaceLabels'
import {useClipboard} from '@/composables/useClipboard'
import {gatewayRequest,readGatewayJSON} from '@/api/workspaceGateway'
import {buildGatewayUrl} from '@/api/url'
import {escapeTomlBasicString} from '@/utils/codexQuickConfig'
import {preferredPlaygroundModel} from '@/utils/playgroundHistory'
import type {ApiKey} from '@/types'
type Task={id:string;status:string;image_urls?:string[]}
const {w}=useWorkspaceLabels(),{copyToClipboard}=useClipboard()
const selectedKey=ref<ApiKey|null>(null),connected=ref(false),checking=ref(false),submitting=ref(false),querying=ref(false),error=ref(''),models=ref<string[]>([]),model=ref(''),prompt=ref(''),lookupID=ref(''),tasks=ref<Task[]>([]),currentTask=ref<Task|null>(null),confirmGenerate=ref(false),uncertain=ref(false)
const controllers=new Set<AbortController>();let generation=0
const validTaskID=(id:string)=>/^imgtask_[a-f0-9]{32}$/.test(id)
const configuration=computed(()=>'[mcp_servers.riyue_image]\nurl = "'+escapeTomlBasicString(buildGatewayUrl('/api/mcp/image'))+'"\nbearer_token_env_var = "RIYUE_API_KEY"')
const toolDescriptions=computed(()=>[
 {name:'list_image_models',description:w('读取图片模型目录','Read image model catalog'),write:false},
 {name:'explain_image_capability',description:w('核对目录可见性，未知能力保持未知','Check catalog visibility; unknown capabilities stay unknown'),write:false},
 {name:'image_doctor',description:w('检查目录访问，不测试生成','Check catalog access without generating'),write:false},
 {name:'generate_image',description:w('提交一张图片，返回任务 ID','Submit one image and receive a task ID'),write:true},
 {name:'get_image_task',description:w('使用原 Key 查询任务状态与结果','Read a task with its original key'),write:false},
])
async function rpc(name:string,args:Record<string,unknown>={}){if(!selectedKey.value)throw new Error('No key');const key=selectedKey.value.key,c=new AbortController();controllers.add(c);try{const response=await gatewayRequest('/api/mcp/image',key,{signal:c.signal,body:{jsonrpc:'2.0',id:crypto.randomUUID(),method:'tools/call',params:{name,arguments:args}}});const result=await readGatewayJSON(response);if(result.error||result.result?.isError)throw new Error('MCP operation failed');const text=result.result?.content?.find((part:{type:string})=>part.type==='text')?.text;if(typeof text!=='string')throw new Error('Invalid result');return JSON.parse(text)}finally{controllers.delete(c)}}
async function checkConnection(){const version=generation;checking.value=true;error.value='';connected.value=false;try{const result=await rpc('list_image_models');if(version!==generation)return;if(!Array.isArray(result.data))throw new Error('Invalid catalog');models.value=result.data.map((m:{id?:string})=>m.id).filter((id:unknown):id is string=>typeof id==='string');connected.value=true;model.value=preferredPlaygroundModel(models.value,'gpt-image-2',model.value)}catch{if(version===generation)error.value=w('目录不可用。请检查 Key、图片分组和服务开关。','Catalog unavailable. Check key, image group and feature settings.')}finally{if(version===generation)checking.value=false}}
async function generate(){if(!selectedKey.value||submitting.value||uncertain.value||!models.value.includes(model.value)||!prompt.value.trim())return;const version=generation;confirmGenerate.value=false;submitting.value=true;error.value='';try{const result=await rpc('generate_image',{model:model.value,prompt:prompt.value.trim()});if(version!==generation)return;if(!validTaskID(result.id))throw new Error('Missing task identity');acceptTask(result);lookupID.value=result.id}catch{if(version===generation){uncertain.value=true;error.value=w('未能确认提交结果，请先核对记录。','Submission could not be confirmed. Check history first.')}}finally{if(version===generation)submitting.value=false}}
function acceptTask(result:Task){if(!validTaskID(result.id)||!['processing','completed','failed'].includes(result.status))throw new Error('Invalid task');const image_urls=(result.image_urls||[]).filter(url=>{try{const u=new URL(url);return u.protocol==='https:'&&!u.username&&!u.password}catch{return false}});const task={id:result.id,status:result.status,image_urls};tasks.value=[task,...tasks.value.filter(t=>t.id!==task.id)].slice(0,20);currentTask.value=task}
async function queryTask(id:string){if(!validTaskID(id)||querying.value)return;const version=generation;querying.value=true;error.value='';try{const result=await rpc('get_image_task',{task_id:id});if(version!==generation)return;if(result.id!==id)throw new Error('Task mismatch');acceptTask(result)}catch{if(version===generation)error.value=w('未能读取任务。确认 ID 与原 Key 是否匹配，或任务是否已过期。','Unable to read task. Check its ID, original key and expiry.')}finally{if(version===generation)querying.value=false}}
watch(selectedKey,()=>{generation++;for(const c of controllers)c.abort();controllers.clear();connected.value=false;checking.value=false;querying.value=false;submitting.value=false;models.value=[];model.value='';tasks.value=[];currentTask.value=null;lookupID.value='';error.value='';confirmGenerate.value=false;if(selectedKey.value)void checkConnection()})
onBeforeUnmount(()=>{generation++;for(const c of controllers)c.abort();controllers.clear();selectedKey.value=null})
</script>
