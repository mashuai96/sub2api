<template>
  <AppLayout workspace-content>
    <WorkspaceHeading :title="w('接入中心','Connect your tools')" :description="w('把配置集中在一个地方，少一步来回切换。','Keep your connection settings in one place.')"><button class="btn" @click="showUse=true"><WorkspaceGlyph name="book"/>{{ w('接入文档','Connection guide') }}</button></WorkspaceHeading>
    <div class="panel stepper"><span class="current"><b>1</b>{{ w('选择你的工具','Choose your tool') }}</span><i/><span><b>2</b>{{ w('选择 Key 与模型','Choose key and model') }}</span><i/><span><b>3</b>{{ w('复制配置并验证','Copy configuration and verify') }}</span></div>
    <div class="connect-grid">
      <section class="panel">
        <div class="panel-head"><div><h2>{{ w('你准备使用哪个工具？','Which tool do you use?') }}</h2><p>{{ w('不同工具，自动匹配对应的配置格式','Configuration follows the selected tool') }}</p></div></div>
        <div class="panel-body">
          <div class="tool-grid"><button v-for="(tool,index) in tools" :key="tool" class="tool-card" :class="{selected:activeTool===tool}" :aria-label="tool" :aria-pressed="activeTool===tool" @click="activeTool=tool"><span v-if="activeTool===tool" class="selected-check"><WorkspaceGlyph name="check"/></span><span class="tool-mark">{{ ['⌘','✳','✧','>_','↗','⇄'][index] }}</span><strong>{{ tool }}</strong><small>{{ toolDescriptions[index] }}</small></button></div>
          <WorkspaceKeyPicker v-model="selectedKey" :initial-id="initialKeyId" compact />
          <p class="tiny muted">{{ w('密钥决定模型范围与生效价格，配置时无需反复粘贴。','Your key determines model access and pricing.') }}</p>
          <div class="field-grid">
            <label class="field"><span>{{ w('模型','Model') }}</span><select v-model="model" :disabled="loadingModels || !selectedKey"><option value="">{{ loadingModels?w('读取中…','Loading…'):w('选择模型','Choose model') }}</option><option v-for="name in modelNames" :key="name">{{ name }}</option></select></label>
            <label class="field"><span>{{ w('你的系统','Your operating system') }}</span><select v-model="os"><option value="windows">Windows PowerShell</option><option value="unix">macOS / Linux (Bash)</option></select></label>
          </div>
          <p v-if="catalogError" class="ws-error" role="alert">{{ catalogError }}</p>
          <div class="info-box"><WorkspaceGlyph name="info"/><div><strong>{{ w('地址已按客户端区分','Client-specific addresses') }}</strong>{{ w('OpenAI 兼容工具使用 /v1；Claude Code 与 Gemini CLI 按各自协议填写根地址。模型支持以分组说明为准。','OpenAI-compatible tools use /v1. Claude Code and Gemini CLI use their native endpoints. Check group protocol support.') }}</div></div>
        </div>
      </section>
      <section class="panel config-panel">
        <div class="panel-head"><div><h2>{{ w('你的配置预览','Your configuration') }}</h2><p>{{ activeTool }} · {{ os==='windows'?'Windows':'macOS / Linux' }}</p></div><span class="pill blue">{{ w('密钥已隐藏','Key hidden') }}</span></div>
        <div class="code-window"><div class="config-label"><span>{{ configuration.filename }}</span><button :disabled="!configReady" @click="copyConfiguration"><WorkspaceGlyph name="copy"/>{{ w('复制','Copy') }}</button></div><pre class="ws-code"><code>{{ configuration.content }}</code></pre></div>
        <div class="panel-body">
          <div class="config-buttons"><button class="btn primary" :disabled="!configReady" @click="copyConfiguration"><WorkspaceGlyph name="copy"/>{{ w('复制当前配置','Copy configuration') }}</button><button class="btn" :disabled="!configReady" @click="downloadConfiguration">{{ w('下载配置','Download configuration') }}</button><button class="btn" :disabled="!selectedKey" @click="confirmImport=true">{{ w('导入 CC Switch','Import to CC Switch') }}<WorkspaceGlyph name="right"/></button></div>
          <div class="diagnostic"><div class="diagnostic-title"><strong>{{ w('连接检查','Connection checks') }}</strong><button class="btn text" :disabled="!selectedKey||loadingModels" @click="loadModels"><WorkspaceGlyph name="shield"/>{{ loadingModels?w('检查中…','Checking…'):w('重新检查','Check again') }}</button></div>
            <div class="diagnostic-list"><div class="diagnostic-row"><WorkspaceGlyph name="info"/><span>{{ w('地址与协议','Address and protocol') }}</span><span>{{ w('按客户端区分','Client-specific') }}</span></div><div class="diagnostic-row"><WorkspaceGlyph :name="selectedKey?'check':'clock'"/><span>{{ w('密钥与分组','Key and group') }}</span><span>{{ selectedKey?.name||w('待选择','Choose a key') }}</span></div><div class="diagnostic-row"><WorkspaceGlyph :name="configReady?'check':'clock'"/><span>{{ w('模型目录','Model catalog') }}</span><span>{{ loadingModels?w('读取中','Loading'):catalogError?w('读取失败','Failed'):selectedKey?modelNames.length+w(' 个可见模型',' visible models'):w('待检查','Not checked') }}</span></div></div>
            <p class="tiny muted mt-4">{{ w('检查只读取目录，不发起生成。复制和下载包含所选密钥，请妥善保存。','Checks only read the catalog. Copied and downloaded files contain your key; keep them secure.') }}</p>
            <details v-if="quickSupported && activeTool==='Codex'" class="mt-4 tiny muted"><summary>{{ w('更多接入选项','More connection options') }}</summary><button class="btn small mt-3" :disabled="!configReady" @click="showQuick=true">{{ w('Codex 配置脚本','Codex setup script') }}</button></details>
          </div>
        </div>
      </section>
    </div>
    <section class="panel guide-strip"><WorkspaceGlyph name="book"/><div><h3>{{ w('配置好了，接下来呢？','What comes next?') }}</h3><p>{{ w('从一条简短请求开始，再去使用记录核对模型与扣费。','Start with a short request, then review its model and charge in usage history.') }}</p></div><RouterLink class="btn" :to="{path:'/usage',query:selectedKey?{api_key_id:selectedKey.id}:{}}">{{ w('查看使用记录','Open usage history') }}<WorkspaceGlyph name="right"/></RouterLink></section>
    <UseKeyModal :show="showUse" :api-key="selectedKey?.key || ''" :base-url="baseUrl" :platform="selectedKey?.group?.platform || null" :site-name="app.siteName" :allow-messages-dispatch="selectedKey?.group?.allow_messages_dispatch" @close="showUse=false" />
    <CodexQuickConfigModal :show="showQuick" :api-key="selectedKey?.key || ''" :base-url="baseUrl" :platform="quickPlatform" :model="model" :site-name="app.siteName" @close="showQuick=false" />
    <BaseDialog :show="confirmImport" :title="w('导入到 CC Switch','Import to CC Switch')" @close="confirmImport=false"><p>{{ w('继续会将所选 Key 的配置交给本机 CC Switch。请确认该应用可信。目标应用由 Key 分组决定。','Continuing shares this key configuration with local CC Switch. Confirm you trust the application. The key group determines the target client.') }}</p><template #footer><button class="btn btn-secondary" @click="confirmImport=false">{{ w('取消','Cancel') }}</button><button class="btn btn-primary" @click="importCC">{{ w('确认导入','Confirm import') }}</button></template></BaseDialog>
  </AppLayout>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { saveAs } from 'file-saver'
import AppLayout from '@/components/layout/AppLayout.vue'
import WorkspaceHeading from '@/components/workspace/WorkspaceHeading.vue'
import WorkspaceKeyPicker from '@/components/workspace/WorkspaceKeyPicker.vue'
import WorkspaceGlyph from '@/components/workspace/WorkspaceGlyph.vue'
import UseKeyModal from '@/components/keys/UseKeyModal.vue'
import CodexQuickConfigModal from '@/components/keys/CodexQuickConfigModal.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAppStore } from '@/stores/app'
import { useWorkspaceLabels } from '@/composables/useWorkspaceLabels'
import { useClipboard } from '@/composables/useClipboard'
import { listKeyModels } from '@/api/workspaceGateway'
import { buildCcSwitchImportDeeplink, CC_SWITCH_USAGE_SCRIPT } from '@/utils/ccswitchImport'
import { isCodexQuickConfigPlatform } from '@/utils/codexQuickConfig'
import { workspaceConfiguration, type WorkspaceTool, type WorkspaceOS } from '@/utils/workspaceConfig'
import type { ApiKey } from '@/types'
const {w}=useWorkspaceLabels(),app=useAppStore(),route=useRoute(),{copyToClipboard}=useClipboard()
const tools:WorkspaceTool[]=['Codex','Claude Code','Gemini CLI','OpenCode','Cursor','CC Switch']
const toolDescriptions=computed(()=>['CLI / VS Code',w('终端编程助手','Terminal coding assistant'),w('多模态命令行','Multimodal CLI'),'CLI / Desktop',w('AI 代码编辑器','AI code editor'),w('统一管理供应商','Manage providers')])
const activeTool=ref<WorkspaceTool>('Codex'),os=ref<WorkspaceOS>('windows'),selectedKey=ref<ApiKey|null>(null),model=ref(''),modelNames=ref<string[]>([]),loadingModels=ref(false),catalogError=ref(''),showUse=ref(false),showQuick=ref(false),confirmImport=ref(false)
const initialKeyId=Number(route.query.key)||undefined
const baseUrl=computed(()=>app.cachedPublicSettings?.api_base_url||window.location.origin)
const quickPlatform=computed(()=>{const platform=selectedKey.value?.group?.platform;return isCodexQuickConfigPlatform(platform)?platform:null})
const quickSupported=computed(()=>!!quickPlatform.value)
const configReady=computed(()=>!!selectedKey.value && !!model.value && modelNames.value.includes(model.value) && !loadingModels.value && !catalogError.value)
function makeConfiguration(withKey=false){return workspaceConfiguration({tool:activeTool.value,os:os.value,baseUrl:baseUrl.value,model:model.value||'YOUR_MODEL_ID',platform:selectedKey.value?.group?.platform,key:withKey?selectedKey.value?.key:undefined})}
const configuration=computed(()=>{try{return makeConfiguration()}catch{return {filename:'connection.txt',content:w('站点 API 地址无效，请联系管理员。','Invalid configured API address. Contact your administrator.')}}})
function copyConfiguration(){if(configReady.value){try{void copyToClipboard(makeConfiguration(true).content)}catch{app.showError(w('无法生成配置。','Cannot generate configuration.'))}}}
function downloadConfiguration(){if(configReady.value){try{const config=makeConfiguration(true);saveAs(new Blob([config.content],{type:'text/plain;charset=utf-8'}),config.filename)}catch{app.showError(w('无法生成配置。','Cannot generate configuration.'))}}}
let controller:AbortController|undefined
async function loadModels(){controller?.abort();const c=new AbortController();controller=c;modelNames.value=[];catalogError.value='';loadingModels.value=false;if(!selectedKey.value)return;loadingModels.value=true;try{const names=await listKeyModels(selectedKey.value.key,c.signal);if(c.signal.aborted)return;modelNames.value=names;if(!names.includes(model.value))model.value=names.includes(String(route.query.model))?String(route.query.model):''}catch{if(!c.signal.aborted)catalogError.value=w('目录读取失败，请检查 Key、分组权限及网络。','Cannot read catalog. Check key, group access and connectivity.')}finally{if(controller===c)loadingModels.value=false}}
function importCC(){if(!selectedKey.value)return;const url=buildCcSwitchImportDeeplink({baseUrl:baseUrl.value,platform:selectedKey.value.group?.platform,clientType:activeTool.value==='Gemini CLI'?'gemini':'claude',providerName:app.siteName,apiKey:selectedKey.value.key,usageScript:CC_SWITCH_USAGE_SCRIPT,model:model.value||undefined});confirmImport.value=false;window.location.assign(url)}
watch(selectedKey,()=>{model.value='';void loadModels()})
onBeforeUnmount(()=>{controller?.abort();selectedKey.value=null})
</script>
