<template>
  <AppLayout workspace-content>
    <div class="pg-studio" :class="{ 'pg-focused': focusMode, 'pg-settings-open': settingsOpen, 'pg-history-open': historyOpen }">
      <header class="pg-page-heading">
        <div class="pg-heading-left"><span class="pg-heading-icon"><Icon name="sparkles" /></span><div><div class="pg-eyebrow">RIYUE / PLAYGROUND</div><h1>{{ w('网页体验台', 'Playground') }}<span class="pg-beta">Studio</span></h1></div></div>
        <div class="pg-heading-actions"><div class="pg-mode-tabs" role="tablist" :aria-label="w('创作模式','Creation mode')"><button role="tab" :aria-selected="mode==='chat'" :class="{active:mode==='chat'}" :disabled="busy||imageBusy" @click="mode='chat'"><Icon name="chatBubble" size="sm" />{{ w('对话','Chat') }}</button><button role="tab" :aria-selected="mode==='image'" :class="{active:mode==='image'}" :disabled="busy||imageBusy" @click="mode='image'"><Icon name="image" size="sm" />{{ w('生图','Images') }}</button></div><RouterLink to="/usage" class="pg-text-link">{{ w('用量记录', 'Usage history') }} <Icon name="arrowRight" size="sm" /></RouterLink></div>
      </header>

      <section v-show="mode==='chat'" class="pg-shell" :aria-label="w('对话工作台', 'Chat studio')">
        <aside class="pg-history" :aria-label="w('会话列表', 'Conversations')">
          <div class="pg-history-heading"><span>{{ w('我的会话', 'My conversations') }}</span><span class="pg-count">{{ conversations.length }}</span><button class="pg-icon pg-close-panel" :aria-label="w('关闭会话列表', 'Close conversations')" @click="historyOpen=false"><Icon name="x" size="sm" /></button></div>
          <button class="pg-new" :disabled="busy" @click="create"><Icon name="plus" size="sm" />{{ w('开启新对话', 'New conversation') }}<kbd>＋</kbd></button>
          <label class="pg-search"><Icon name="search" size="sm" /><input v-model="sessionQuery" :placeholder="w('搜索会话', 'Search conversations')" :aria-label="w('搜索会话', 'Search conversations')" /></label>
          <div class="pg-list-label">{{ w('历史会话', 'HISTORY') }}</div>
          <nav class="pg-conversations">
            <div v-for="item in filteredConversations" :key="item.id" class="pg-conversation" :class="{ active:item.id===activeId }">
              <button :disabled="busy" :aria-current="item.id===activeId?'page':undefined" @click="selectConversation(item.id);historyOpen=false"><Icon name="chatBubble" size="sm" /><span><b>{{ item.title }}</b><small>{{ item.messages.length ? w(Math.ceil(item.messages.length/2)+' 轮对话', Math.ceil(item.messages.length/2)+' turns') : w('还没有消息', 'Ready for your ideas') }}</small></span><i v-if="item.unknown" class="pg-uncertain-dot" /></button>
              <button class="pg-delete-session" :disabled="busy" :aria-label="w('删除会话：', 'Delete conversation: ')+item.title" @click="deleteId=item.id"><Icon name="trash" size="sm" /></button>
            </div>
            <p v-if="!filteredConversations.length" class="pg-empty-search">{{ w('没有匹配的会话', 'No matching conversations') }}</p>
          </nav>
          <div class="pg-history-footer"><span class="pg-mini-logo">日</span><div><b>{{ app.siteName }}</b><small>{{ w('灵感与创造的空间', 'A place for ideas') }}</small></div></div>
          <p class="pg-memory-note">{{ w('历史保存在此浏览器，按登录账号隔离；刷新后保留，可导出或删除。', 'History stays in this browser, separated by account. It survives refresh and can be exported or deleted.') }}</p>
        </aside>

        <div class="pg-chat">
          <div class="pg-toolbar">
            <button class="pg-icon pg-history-toggle" :aria-label="w('会话列表', 'Conversations')" @click="historyOpen=!historyOpen"><Icon name="menu" /></button>
            <div class="pg-model-control"><span class="pg-model-symbol"><Icon name="cpu" size="sm" /></span><div><span class="pg-model-label">{{ w('当前模型', 'CURRENT MODEL') }}</span><select v-model="model" :disabled="loadingModels||busy" :aria-label="w('模型', 'Model')"><option value="">{{ loadingModels?w('读取模型中…','Loading models…'):w('选择模型','Select a model') }}</option><option v-for="name in modelNames" :key="name">{{ name }}</option></select></div><button class="pg-icon pg-model-search" :disabled="!modelNames.length||busy" :aria-label="w('搜索模型', 'Search models')" @click="modelPicker=true"><Icon name="search" size="sm" /></button></div>
            <div class="pg-toolbar-actions"><span class="pg-stream-status" :class="{ active:busy }"><i />{{ busy?w('正在生成','Generating'):w('流式响应','Streaming') }}</span><button class="pg-icon pg-focus-toggle" :class="{selected:focusMode}" :aria-label="focusMode?w('退出专注模式','Leave focus mode'):w('专注模式','Focus mode')" @click="focusMode=!focusMode"><Icon :name="focusMode?'minimize':'maximize'" size="sm" /></button><button class="pg-icon" :class="{selected:settingsOpen}" :aria-label="w('模型与参数', 'Model and parameters')" :aria-expanded="settingsOpen" @click="settingsOpen=!settingsOpen"><Icon name="adjustments" /></button></div>
          </div>

          <div class="pg-chat-title"><span><i class="pg-session-dot" />{{ active.title }}</span><div><button class="pg-icon" :disabled="busy" :aria-label="w('重命名会话', 'Rename conversation')" @click="renameText=active.title;renameOpen=true"><Icon name="edit" size="sm" /></button><button class="pg-icon" :disabled="!active.messages.length||busy" :aria-label="w('导出对话', 'Export conversation')" @click="exportConversation"><Icon name="download" size="sm" /></button></div></div>

          <div ref="scrollArea" class="pg-messages" @scroll="scrollChanged">
            <div v-if="!active.messages.length" class="pg-welcome">
              <div class="pg-orbit"><span class="pg-orbit-dot"/><span class="pg-welcome-mark"><Icon name="sparkles" /></span><span class="pg-orbit-dot second" /></div>
              <span class="pg-welcome-kicker">{{ w('每一个好想法，都值得被展开', 'A little curiosity goes a long way') }}</span>
              <h2>{{ w('今天，想创造点什么？', 'What will you create today?') }}</h2>
              <p>{{ w('从一个问题开始，把灵感变成下一步。', 'Start with a question. Give your ideas room to grow.') }}</p>
              <div class="pg-prompts"><button v-for="prompt in prompts" :key="prompt.title" :disabled="busy||active.unknown" @click="usePrompt(prompt.text)"><span :class="prompt.color"><Icon :name="prompt.icon" /></span><b>{{ prompt.title }}</b><small>{{ prompt.hint }}</small><Icon name="arrowRight" size="sm" /></button></div>
              <div class="pg-welcome-note"><span>✦</span>{{ w('支持连续对话、代码与 Markdown', 'Conversations, code and Markdown') }}<span>✦</span>{{ w('按所选 Key 的额度计费', 'Uses your selected key’s allowance') }}</div>
            </div>

            <div v-else class="pg-thread">
              <article v-for="message in active.messages" :key="message.id" class="pg-message" :class="message.role">
                <div class="pg-message-avatar"><Icon :name="message.role==='user'?'user':'sparkles'" /></div>
                <div class="pg-message-main">
                  <div class="pg-message-byline"><strong>{{ message.role==='user'?w('你','You'):app.siteName }}</strong><span v-if="message.model">{{ message.model }}</span><span v-if="message.state==='streaming'" class="pg-live-label">{{ w('生成中','Generating') }}</span></div>
                  <details v-if="message.reasoning" class="pg-reasoning"><summary><Icon name="brain" size="sm" />{{ w('思考摘要', 'Reasoning summary') }}<Icon name="chevronDown" size="sm" /></summary><PlaygroundMarkdown :content="message.reasoning" :streaming="busy" /></details>
                  <div v-if="message.role==='user'" class="pg-user-text">{{ message.attachments?.length ? message.content.split('\n\n--- ')[0] : message.content }}<div v-if="message.attachments?.length" class="pg-file-tags"><span v-for="name in message.attachments" :key="name"><Icon name="document" size="sm" />{{ name }}</span></div></div>
                  <PlaygroundMarkdown v-else-if="message.content" :content="message.content" :streaming="message.state==='streaming'" />
                  <div v-else-if="busy" class="pg-waiting" role="status"><span/><span/><span/><small>{{ w('正在等待模型响应', 'Waiting for model response') }}</small></div>
                  <p v-else class="pg-no-output">{{ w('此次请求没有可显示的正文。', 'No text was returned for this request.') }}</p>
                  <div v-if="message.role==='assistant' && !busy" class="pg-message-actions"><button v-if="message.content" @click="copyToClipboard(message.content)"><Icon name="copy" size="sm" />{{ w('复制','Copy') }}</button><button v-if="message.content" class="pg-to-image" @click="sendToImage(message.content)"><Icon name="image" size="sm" />{{ w('用这段文字生图','Use as image prompt') }}</button><span v-if="message.state==='complete'"><Icon name="check" size="sm" />{{ w('已完成', 'Completed') }}</span><span v-else class="pg-interrupted">{{ w('未确认完成', 'Completion unconfirmed') }}</span><span v-if="message.result?.elapsedMs!=null">{{ seconds(message.result.elapsedMs) }}s</span><span v-if="message.result?.usage?.outputTokens!=null">{{ message.result.usage.outputTokens.toLocaleString() }} tokens</span></div>
                </div>
              </article>
            </div>
          </div>
          <button v-if="!followOutput && active.messages.length" class="pg-jump" @click="jumpToBottom"><Icon name="arrowDown" size="sm" />{{ w('回到最新消息', 'Latest message') }}</button>

          <div class="pg-compose-wrap">
            <p v-if="notice" class="pg-notice" role="status">{{ notice }}</p>
            <p v-if="historyError" class="pg-notice" role="alert">{{ historyError }}</p>
            <div v-if="active.error" class="pg-error" role="alert"><Icon name="infoCircle" size="sm" /><span>{{ active.error }}<small v-if="active.unknown">{{ w('请先核对用量记录，再开始新会话；不会自动重新发送。', 'Check usage, then start a new conversation. This request will not be resent automatically.') }}</small></span><RouterLink to="/usage">{{ w('核对用量', 'Check usage') }} ↗</RouterLink></div>
            <form class="pg-composer" :class="{blocked:active.unknown}" @submit.prevent="send">
              <div v-if="active.attachments.length" class="pg-attachments"><span v-for="file in active.attachments" :key="file.id"><Icon name="document" size="sm" /><b>{{ file.name }}</b><small>{{ (file.size/1000).toFixed(1) }} KB</small><button type="button" :disabled="busy" :aria-label="w('移除附件：','Remove attachment: ')+file.name" @click="active.attachments=active.attachments.filter(f=>f.id!==file.id)"><Icon name="x" size="sm" /></button></span></div>
              <textarea ref="promptInput" v-model="active.draft" :disabled="busy||active.unknown" :placeholder="selectedKey&&model?w('输入你的想法，或添加文本文件…','Message your model, or add a text file…'):w('先在右侧选择 Key 和模型，再开始对话…','Select a key and model to begin…')" :aria-label="w('消息','Message')" maxlength="60000" @keydown="keydown" />
              <div class="pg-composer-bottom"><div class="pg-composer-tools"><button type="button" :disabled="busy||active.unknown" :aria-label="w('添加文本文件', 'Attach text files')" :title="w('添加文本 / Markdown / 代码文件，最多100 KB','Text / Markdown / code files, up to 100 KB')" @click="fileInput?.click()"><Icon name="paperClip" /></button><input ref="fileInput" type="file" multiple accept=".txt,.md,.csv,.json,.js,.ts,.py,.html,.css,.yaml,.yml,.log" class="pg-file-input" @change="filesChanged" /><button type="button" :class="{active:!!active.settings.instructions}" @click="settingsOpen=true;instructionFocus=true"><Icon name="adjustments" size="sm" /><span>{{ w('提示词', 'Instructions') }}</span><i v-if="active.settings.instructions" /></button></div><span class="pg-shortcut">Ctrl / ⌘ + Enter</span><button v-if="busy" type="button" class="pg-send pg-stop" @click="cancel"><span class="pg-stop-square"/>{{ w('停止等待','Stop waiting') }}</button><button v-else type="submit" class="pg-send" :disabled="!canSend" :aria-label="w('发送 · 使用账户额度','Send · uses your allowance')"><span>{{ w('发送','Send') }}</span><Icon name="arrowUp" size="sm" /></button></div>
            </form>
            <div class="pg-compose-footer"><span><i :class="{ready:!!selectedKey&&!!model}" />{{ selectedKey?selectedKey.name:w('尚未选择 API Key','No API key selected') }}</span><span>{{ w('AI 回答仅供参考，请核验重要信息', 'Verify important information in AI responses') }}</span><span>{{ active.draft.length.toLocaleString() }} / 60,000</span></div>
          </div>
        </div>

        <aside class="pg-settings" :aria-label="w('模型参数面板', 'Model settings panel')">
          <div class="pg-settings-heading"><strong>{{ w('模型配置', 'Configuration') }}</strong><button class="pg-icon" :aria-label="w('关闭参数面板', 'Close settings')" @click="settingsOpen=false"><Icon name="x" size="sm" /></button></div>
          <div class="pg-settings-body">
            <div class="pg-settings-section"><div class="pg-section-label"><Icon name="key" size="sm" />{{ w('访问凭证', 'ACCESS') }}</div><WorkspaceKeyPicker v-model="selectedKey" :initial-id="active.keyId||undefined" :active="mode==='chat'" auto-select auto-create :disabled="busy" compact /><p class="pg-field-hint">{{ w('无 Key 时自动选择有权限、倍率不低于 0.15 的分组创建；历史不保存密钥内容。','Without a key, create one in an authorized group at a rate of at least 0.15. History never stores the key credential.') }}</p></div>
            <div class="pg-settings-section"><div class="pg-config-model"><span>{{ w('当前模型', 'Model') }}</span><button :disabled="!selectedKey||busy||loadingModels" @click="refreshModels"><Icon name="refresh" size="sm" /></button></div><div class="pg-model-value">{{ model||w('尚未选择','Not selected') }}</div><p v-if="catalogError" class="pg-field-error">{{ catalogError }}</p><p v-else class="pg-field-hint">{{ modelNames.length }} {{ w('个可见模型 · 需支持 Responses 文本接口','visible models · requires Responses text support') }}</p></div>
            <div class="pg-settings-section"><div class="pg-section-label"><Icon name="terminal" size="sm" />{{ w('系统提示词', 'SYSTEM INSTRUCTIONS') }}<span class="pg-optional">{{ w('可选','Optional') }}</span></div><textarea ref="instructionsInput" v-model="active.settings.instructions" :disabled="busy" :placeholder="w('定义角色、语气与回答规则…','Define a role, tone and response guidelines…')" :aria-label="w('系统提示词','System instructions')" maxlength="20000" class="pg-instructions" /><div class="pg-presets"><button v-for="preset in presets" :key="preset.label" :disabled="busy" @click="active.settings.instructions=preset.value">{{ preset.label }}</button><button v-if="active.settings.instructions" :disabled="busy" @click="active.settings.instructions=''">{{ w('清空','Clear') }}</button></div></div>
            <div class="pg-settings-section"><div class="pg-section-label"><Icon name="adjustments" size="sm" />{{ w('生成参数', 'PARAMETERS') }}</div><div class="pg-temperature-head"><label for="pg-temperature-toggle">Temperature</label><label class="pg-toggle"><input id="pg-temperature-toggle" v-model="active.settings.temperatureEnabled" type="checkbox" :disabled="busy" /><span /></label></div><div class="pg-range-row"><input v-model.number="active.settings.temperature" :disabled="busy||!active.settings.temperatureEnabled" type="range" min="0" max="2" step="0.1" :aria-label="w('温度', 'Temperature')" /><output>{{ active.settings.temperatureEnabled?active.settings.temperature.toFixed(1):w('默认','Auto') }}</output></div><p class="pg-field-hint">{{ w('默认跟随模型；部分推理模型不接受此参数。', 'Model default unless enabled; some reasoning models reject it.') }}</p><label class="pg-parameter-label">{{ w('最大输出 Tokens', 'Max output tokens') }}<input v-model="active.settings.maxOutput" type="number" min="16" max="128000" step="1" :disabled="busy" :placeholder="w('模型默认', 'Model default')" /></label><p v-if="!outputLimitValid" class="pg-field-error">{{ w('请输入16–128000之间的整数','Enter an integer from 16 to 128000') }}</p><label class="pg-parameter-label">{{ w('思考强度', 'Reasoning effort') }}<select v-model="active.settings.effort" :disabled="busy" :aria-label="w('思考强度', 'Reasoning effort')"><option value="">{{ w('模型默认','Model default') }}</option><option value="low">{{ w('低','Low') }}</option><option value="medium">{{ w('中','Medium') }}</option><option value="high">{{ w('高','High') }}</option></select></label><label class="pg-parameter-label">{{ w('携带上下文', 'Conversation context') }}<select v-model.number="active.settings.historyTurns" :disabled="busy" :aria-label="w('携带上下文', 'Conversation context')"><option :value="1">{{ w('最近 1 轮','Last turn') }}</option><option :value="5">{{ w('最近 5 轮','Last 5 turns') }}</option><option :value="10">{{ w('最近 10 轮','Last 10 turns') }}</option><option :value="20">{{ w('最近 20 轮','Last 20 turns') }}</option></select></label></div>
            <div class="pg-settings-section pg-request-stats"><div class="pg-section-label"><Icon name="chartBar" size="sm" />{{ w('最近一次请求', 'LAST REQUEST') }}</div><dl><div><dt>{{ w('总耗时','Elapsed') }}</dt><dd>{{ busy?seconds(elapsedMs)+'s':lastResult?seconds(lastResult.elapsedMs)+'s':'—' }}</dd></div><div><dt>{{ w('首字延迟','First text') }}</dt><dd>{{ lastResult?.firstTokenMs!=null?seconds(lastResult.firstTokenMs)+'s':'—' }}</dd></div><div><dt>{{ w('输入 / 输出','In / Out') }}</dt><dd>{{ lastResult?.usage?.inputTokens??'—' }} / {{ lastResult?.usage?.outputTokens??'—' }}</dd></div><div><dt>{{ w('缓存命中','Cached tokens') }}</dt><dd>{{ lastResult?.usage?.cachedTokens??'—' }}</dd></div></dl><p v-if="active.requestId" class="pg-request-id">{{ active.requestId }}</p><p class="pg-field-hint">{{ w('Tokens 来自模型回执；实际扣费请查看用量记录。','Tokens are reported by the model; review usage for actual charges.') }}</p></div>
          </div>
        </aside>
        <button v-if="historyOpen||settingsOpen" class="pg-panel-backdrop" :aria-label="w('关闭面板', 'Close panels')" @click="historyOpen=false;settingsOpen=false" />
      </section>

      <PlaygroundImages v-show="mode==='image'" :active="mode==='image'" :owner-id="auth.user?.id" :initial-key="selectedKey" :seed-prompt="imagePrompt" :seed-version="imageSeedVersion" @busy="imageBusy=$event" />

      <BaseDialog :show="modelPicker" :title="w('选择模型', 'Choose a model')" width="wide" @close="modelPicker=false"><div class="pg-model-dialog"><label class="pg-search"><Icon name="search" size="sm" /><input v-model="modelQuery" :placeholder="w('搜索模型名称…','Search model names…')" :aria-label="w('搜索模型名称','Search model names')" /></label><p>{{ filteredModels.length }} {{ w('个可见模型', 'visible models') }}</p><div><button v-for="name in filteredModels.slice(0,100)" :key="name" :class="{active:model===name}" @click="model=name;modelPicker=false"><Icon name="cpu" size="sm" /><span>{{ name }}</span><Icon v-if="model===name" name="check" size="sm" /></button></div><small v-if="filteredModels.length>100">{{ w('请输入更具体的名称继续筛选。','Narrow your search to see more models.') }}</small></div></BaseDialog>
      <BaseDialog :show="renameOpen" :title="w('重命名会话', 'Rename conversation')" @close="renameOpen=false"><label class="pg-rename-field">{{ w('会话名称','Conversation name') }}<input v-model="renameText" class="input" maxlength="60" @keydown.enter="rename(renameText);renameOpen=false" /></label><template #footer><button class="btn btn-secondary" @click="renameOpen=false">{{ w('取消','Cancel') }}</button><button class="btn btn-primary" @click="rename(renameText);renameOpen=false">{{ w('保存','Save') }}</button></template></BaseDialog>
      <BaseDialog :show="deleteId!==null" :title="w('删除当前会话？', 'Delete this conversation?')" @close="deleteId=null"><p>{{ w('此操作会清除本页内的对话内容。需要保留时请先导出。','This removes the conversation from this page. Export it first if you want to keep it.') }}</p><template #footer><button class="btn btn-secondary" @click="deleteId=null">{{ w('取消','Cancel') }}</button><button class="btn btn-primary" @click="confirmDelete">{{ w('删除','Delete') }}</button></template></BaseDialog>
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import WorkspaceKeyPicker from '@/components/workspace/WorkspaceKeyPicker.vue'
import PlaygroundMarkdown from '@/components/workspace/PlaygroundMarkdown.vue'
import PlaygroundImages from '@/components/workspace/PlaygroundImages.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { useWorkspaceLabels } from '@/composables/useWorkspaceLabels'
import { useClipboard } from '@/composables/useClipboard'
import { usePlaygroundStudio } from '@/composables/usePlaygroundStudio'
import { useAuthStore } from '@/stores/auth'
import '@/styles/playground-studio.css'
const { w } = useWorkspaceLabels(), app = useAppStore(), { copyToClipboard } = useClipboard()
const mode=ref<'chat'|'image'>(new URLSearchParams(window.location.search).get('mode')==='image'?'image':'chat'),imageBusy=ref(false),imagePrompt=ref(''),imageSeedVersion=ref(0)
const auth=useAuthStore()
const { active, activeId, conversations, filteredConversations, sessionQuery, selectedKey, model, modelNames, loadingModels, catalogError, refreshModels, historyError, busy, canSend, outputLimitValid, notice, elapsedMs, lastResult, scrollArea, promptInput, followOutput, scrollChanged, jumpToBottom, newConversation, selectConversation, deleteConversation, rename, usePrompt, cancel, attach, send, exportConversation, keydown } = usePlaygroundStudio(computed(()=>auth.user?.id))
const focusMode=ref(false),settingsOpen=ref(window.innerWidth>1180),historyOpen=ref(false),modelPicker=ref(false),modelQuery=ref(''),renameOpen=ref(false),renameText=ref(''),deleteId=ref<number|null>(null),fileInput=ref<HTMLInputElement|null>(null),instructionsInput=ref<HTMLTextAreaElement|null>(null),instructionFocus=ref(false)
const filteredModels=computed(()=>modelNames.value.filter(name=>name.toLowerCase().includes(modelQuery.value.toLowerCase())))
const prompts=computed(()=>[
  { title:w('把代码写得更好','Build something useful'),hint:w('解释、调试，或者从零实现','Explain, debug or start from scratch'),icon:'terminal' as const,color:'blue',text:w('帮我写一个健壮的 TypeScript 请求重试函数，并解释如何处理幂等性与超时。','Write a robust TypeScript request retry function and explain idempotency and timeouts.') },
  { title:w('让文字更有表达力','Find the right words'),hint:w('写作、润色与内容创作','Write, refine and create'),icon:'edit' as const,color:'violet',text:w('我想写一篇产品发布介绍，请先帮我搭建结构，并列出你需要了解的信息。','Help outline a product announcement and list the information you need from me.') },
  { title:w('理清复杂的问题','Make sense of a topic'),hint:w('拆解思路，找到关键线索','Break it down and find what matters'),icon:'brain' as const,color:'teal',text:w('帮我建立一个学习新领域的研究框架，包括问题清单、信息来源与验证步骤。','Build a research framework for a new field, including questions, sources and verification steps.') },
  { title:w('打开新的灵感','Explore a fresh idea'),hint:w('头脑风暴，让想法走远一点','Brainstorm a different direction'),icon:'sparkles' as const,color:'amber',text:w('为一款个人效率工具构思五个有区别的产品方向，说明各自的用户与核心体验。','Brainstorm five distinct directions for a personal productivity tool, with users and core experiences.') },
])
const presets=computed(()=>[{label:w('编程助手','Coding'),value:w('你是一位严谨的编程助手。先确认需求与约束，再给出可运行的实现，说明关键取舍与测试方法。','You are a careful coding assistant. Clarify requirements, provide runnable implementations, and explain tradeoffs and testing.')},{label:w('写作伙伴','Writing'),value:w('你是一位写作伙伴。用清楚、自然的表达帮助我完善内容，保留我的意图和语气。','You are a writing partner. Improve clarity and flow while preserving my intent and voice.')},{label:w('研究助理','Research'),value:w('你是一位研究助理。区分事实、推断与未知，清楚说明证据和需要进一步核查的信息。','You are a research assistant. Distinguish facts, inferences and unknowns, and state what needs verification.')}])
const seconds=(value:number)=>Number.isFinite(value)?(value/1000).toFixed(1):'—'
function create(){if(newConversation())historyOpen.value=false}
function confirmDelete(){if(deleteId.value!==null)deleteConversation(deleteId.value);deleteId.value=null}
function sendToImage(value:string){if(busy.value||imageBusy.value)return;imagePrompt.value=value.slice(0,16000);imageSeedVersion.value++;mode.value='image'}
async function filesChanged(event:Event){const el=event.target as HTMLInputElement;if(el.files)await attach(el.files);el.value=''}
watch(instructionFocus,async value=>{if(value){focusMode.value=false;await nextTick();instructionsInput.value?.focus();instructionFocus.value=false}})
watch(settingsOpen,value=>{if(value)focusMode.value=false})
</script>
