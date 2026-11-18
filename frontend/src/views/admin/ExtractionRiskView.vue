<template>
  <AppLayout>
    <div class="risk-page">
      <header class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-200 pb-4 dark:border-dark-700">
        <div><h1 class="text-xl font-semibold">防蒸馏 / Key 固定</h1><p class="mt-1 text-sm text-gray-500">疑似批量抽取</p></div>
        <div class="flex gap-2">
          <button class="btn btn-secondary" title="刷新记录" aria-label="刷新记录" :disabled="busy" @click="load"><Icon name="refresh" size="sm" /></button>
          <button class="btn btn-primary" :disabled="busy || !policy" @click="save"><Icon name="check" size="sm" class="mr-2" />保存策略</button>
        </div>
      </header>
      <p v-if="error" class="break-words text-sm text-red-600" role="alert">{{ error }}</p>
      <p v-if="notice" class="text-sm text-emerald-600" role="status">{{ notice }}</p>
      <p v-if="!policy && busy" class="py-8 text-center text-gray-500">正在加载</p>
      <template v-if="policy && snapshot">
        <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-200 pb-4 dark:border-dark-700">
          <div class="flex flex-wrap gap-1" role="group" aria-label="运行模式">
            <button v-for="mode in modes" :key="mode.value" type="button" class="rounded px-4 py-2 text-sm" :class="policy.mode === mode.value ? 'bg-primary-600 text-white' : 'bg-gray-100 text-gray-700 dark:bg-dark-800 dark:text-gray-200'" :aria-pressed="policy.mode === mode.value" @click="policy.mode = mode.value">{{ mode.label }}</button>
          </div>
          <div class="flex flex-wrap gap-4 text-xs"><span :class="snapshot.health.database ? 'text-emerald-600' : 'text-red-600'">策略存储 {{ snapshot.health.database ? '正常' : '异常' }}</span><span :class="snapshot.health.evidence ? 'text-emerald-600' : 'text-red-600'">样本统计 {{ snapshot.health.evidence ? '正常' : '异常' }}</span><span class="text-gray-500">版本 {{ policy.revision }}</span></div>
        </div>
        <nav class="flex gap-5 border-b border-gray-200 dark:border-dark-700" aria-label="防蒸馏视图"><button v-for="item in tabs" :key="item.id" class="border-b-2 pb-3 text-sm" :class="tab === item.id ? 'border-primary-600 text-primary-600' : 'border-transparent text-gray-500'" @click="tab = item.id">{{ item.label }}</button></nav>
        <form v-if="tab === 'policy'" class="space-y-6" @submit.prevent="save">
          <section class="risk-section">
            <h2>检测范围</h2>
            <div class="risk-fields">
              <fieldset class="min-w-0 lg:col-span-2" aria-label="源分组">
                <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
                  <span class="text-sm font-medium">源分组</span>
                  <span class="text-xs text-gray-500" aria-live="polite">已选 {{ policy.group_ids.length }} / {{ sourceGroups.length }}</span>
                </div>
                <div class="group-toolbar">
                  <div class="relative min-w-0 flex-1">
                    <Icon name="search" size="sm" class="pointer-events-none absolute left-3 top-3 text-gray-400" />
                    <input v-model="groupQuery" type="search" aria-label="搜索源分组" placeholder="搜索名称或 ID" class="input w-full pl-9" :disabled="busy" />
                  </div>
                  <div class="flex items-center gap-3 text-xs">
                    <label class="flex cursor-pointer items-center gap-1.5 whitespace-nowrap"><input type="checkbox" :checked="allVisibleSelected" :indeterminate="someVisibleSelected && !allVisibleSelected" :disabled="busy || !visibleGroups.length" :aria-label="groupQuery.trim() ? '全选搜索结果' : '全选源分组'" @change="selectVisible(($event.target as HTMLInputElement).checked)" />{{ groupQuery.trim() ? '全选结果' : '全选' }}</label>
                    <button type="button" class="text-primary-600 disabled:opacity-40" :disabled="busy || !visibleGroups.length" @click="invertGroups">{{ groupQuery.trim() ? '反选结果' : '反选' }}</button>
                    <button type="button" class="text-gray-500 disabled:opacity-40" :disabled="busy || !policy.group_ids.length" @click="policy.group_ids=[]">清空</button>
                  </div>
                </div>
                <div class="group-options" role="group" aria-label="可选源分组">
                  <label v-for="g in visibleGroups" :key="g.id" class="group-option" :class="{ 'group-option-selected': policy.group_ids.includes(g.id) }">
                    <input v-model="policy.group_ids" type="checkbox" :value="g.id" :disabled="busy" :data-testid="'source-group-'+g.id" />
                    <span class="min-w-0 break-words">{{ g.name }}</span><span class="text-xs text-gray-400">#{{ g.id }}</span>
                  </label>
                  <p v-if="!visibleGroups.length" class="col-span-full p-4 text-center text-sm text-gray-500">无匹配分组</p>
                </div>
                <p v-if="!policy.group_ids.length" class="risk-hint" :class="{ 'text-amber-600': explicitGroupsRequired }">{{ explicitGroupsRequired ? '请选择至少一个源分组' : '未指定范围 · 全部 OpenAI 文本分组' }}</p>
              </fieldset>
              <label>模型范围<input v-model="modelsText" class="input mt-1 w-full" placeholder="全部模型，或逗号分隔的模型 ID" /><span class="risk-hint">精确匹配模型 ID</span></label>
            </div>
          </section>
          <section class="risk-section">
            <h2>检测阈值</h2>
            <div class="risk-fields">
              <label>5 分钟请求数<input v-model.number="policy.volume_5m" type="number" min="2" max="100000" class="input" /></label>
              <label>15 分钟请求数<input v-model.number="policy.volume_15m" type="number" :min="policy.volume_5m" max="300000" class="input" /></label>
              <label>最少不同任务数<input v-model.number="policy.min_distinct" type="number" min="2" max="1000" class="input" /></label>
              <label>重复结构比例<input v-model.number="policy.template_ratio" type="number" min="0.5" max="1" step="0.05" class="input" /></label>
              <label>辅助信号比例<input v-model.number="policy.corroboration_ratio" type="number" min="0.5" max="1" step="0.05" class="input" /></label>
              <label>连续评估间隔（秒）<input v-model.number="policy.evaluation_seconds" type="number" min="30" max="300" class="input" /></label>
              <label>集中输出下限（token）<input v-model.number="policy.output_band_min" type="number" min="1" class="input" /></label>
              <label>集中输出上限（token）<input v-model.number="policy.output_band_max" type="number" :min="policy.output_band_min" class="input" /></label>
            </div>
            <p class="risk-hint">持续请求量 + 重复任务结构 + 辅助信号，连续两次满足才触发。零缓存不参与此规则；命中不等于认定训练用途。</p>
          </section>
          <section class="risk-section">
            <h2>处置与恢复</h2>
            <div class="risk-fields">
              <label>命中后动作<select v-model="policy.action" class="input" aria-label="命中后动作"><option v-for="(label, value) in actions" :key="value" :value="value">{{ label }}</option></select></label>
              <label>{{ pinning ? '固定时长（分钟）' : '处置时长（分钟）' }}<input v-model.number="policy.duration_minutes" type="number" min="1" :max="pinning ? 43200 : 1440" class="input" /><span v-if="!pinning" class="risk-hint">到期进入待复核，保留限制；由管理员解除。</span></label>
              <label v-if="pinning">固定账号方式<select v-model="policy.pin_mode" class="input" aria-label="固定账号方式"><option value="current">命中请求使用的账号</option><option value="selected">管理员指定账号</option></select></label>
              <label v-if="pinning && policy.pin_mode === 'selected'">指定账号<select v-model="policy.target_account_id" class="input" aria-label="指定账号"><option :value="0">选择账号</option><option v-for="a in snapshot.pin_accounts" :key="a.id" :value="a.id" :disabled="a.status !== 'active'">{{ a.name }} #{{ a.id }}{{ a.type === 'apikey' ? ' · 渠道级' : '' }}</option></select></label>
              <label v-if="pinning">到期处理<select class="input" disabled aria-label="到期处理"><option>自动解除 Key 固定</option></select></label>
              <label v-if="isolating">目标分组<select v-model="policy.target_group_id" class="input"><option :value="0">选择独立账号池的分组</option><option v-for="g in targets" :key="g.id" :value="g.id">{{ g.name }} #{{ g.id }}</option></select></label>
            </div>
            <p v-if="pinning && policy.pin_mode === 'selected'" class="risk-hint">跨分组指定 · 客户原分组权限与价格不变</p>
            <label v-if="isolating" class="mt-3 flex items-start gap-2 text-sm"><input v-model="policy.upstream_isolation_confirmed" type="checkbox" class="mt-1" /><span>已确认目标使用独立上游账号池，与源分组无账号重叠及回退。客户仍按原购买分组计费。</span></label>
          </section>
          <section v-for="kind in limitKinds" :key="kind.id" class="risk-section">
            <h2>{{ kind.label }}</h2>
            <div class="risk-fields">
              <label>每分钟请求上限<input v-model.number="policy[kind.id].rpm" type="number" min="0" class="input" /></label>
              <label>并发上限<input v-model.number="policy[kind.id].concurrency" type="number" min="0" class="input" /></label>
              <label>每日请求上限<input v-model.number="policy[kind.id].daily_requests" type="number" min="0" class="input" /></label>
              <label>每日输出 token 上限<input v-model.number="policy[kind.id].daily_output_tokens" type="number" min="0" class="input" /></label>
              <label>未指定输出上限的预留量<input v-model.number="policy[kind.id].unknown_output_reservation" type="number" min="1" class="input" /></label>
            </div>
            <p class="risk-hint">上限 0 为不额外限制；同一用户全部 Key 聚合。按北京时间零点重置每日额度。输出不截断，未采集用量保留预留量；上游超出预留可能造成超额。</p>
          </section>
          <section class="risk-section">
            <div class="flex items-center justify-between gap-3"><h2>用户白名单</h2><button type="button" class="btn btn-secondary" title="添加白名单用户" aria-label="添加白名单用户" @click="addExemption"><Icon name="plus" size="sm" /></button></div>
            <div v-for="(e, index) in policy.exemptions" :key="index" class="mt-3 grid min-w-0 gap-3 sm:grid-cols-[140px_220px_minmax(0,1fr)_40px]">
              <label>用户 ID<input v-model.number="e.user_id" type="number" min="1" class="input" /></label><label>有效期（UTC）<input :value="e.until.slice(0,16)" type="datetime-local" class="input" @input="setExpiry(index, $event)" /></label><label>原因<input v-model="e.reason" maxlength="200" class="input" /></label><button type="button" class="btn btn-secondary self-end" title="移除白名单" aria-label="移除白名单" @click="policy.exemptions.splice(index,1)"><Icon name="trash" size="sm" /></button>
            </div>
            <p v-if="!policy.exemptions.length" class="risk-hint">暂无白名单用户</p>
          </section>
        </form>
        <section v-else-if="tab === 'keys'" class="min-w-0">
          <div class="overflow-x-auto"><table class="risk-table"><thead><tr><th>客户 / Key</th><th>5 / 15 分钟请求</th><th>不同任务 / 重复结构</th><th>固定账号</th><th>状态</th><th>开始 / 到期时间</th><th>操作</th></tr></thead><tbody>
            <tr v-for="k in snapshot.keys" :key="k.api_key_id">
              <td>{{ k.email }}<span class="block text-gray-500">{{ k.key_name }} · Key #{{ k.api_key_id }}</span></td>
              <td>{{ k.evidence.requests_5m }} / {{ k.evidence.requests_15m }}</td>
              <td>{{ k.evidence.distinct }} / {{ percent(k.evidence.template_ratio) }}</td>
              <td>{{ k.action ? `${k.account_name || '账号'} #${k.action.target_account_id}` : '—' }}<span v-if="channelPin(k)" class="block text-xs text-gray-500">渠道级</span></td>
              <td><span :class="keyStatus(k) === '范围内固定' ? 'text-amber-600' : 'text-gray-500'">{{ keyStatus(k) }}</span></td>
              <td>{{ k.action ? time(k.action.started_at) : '—' }}<span v-if="k.action" class="block">{{ time(k.action.expires_at) }}</span><span v-if="keyActive(k)" class="block text-xs text-gray-500">剩余 {{ remaining(k) }}</span></td>
              <td><div class="flex gap-2"><button v-if="keyActive(k)" class="btn btn-secondary" :disabled="busy" @click="editPin(k, false)">调整期限</button><button v-if="k.action" class="btn btn-secondary" :disabled="busy" @click="editPin(k, true)">解除</button></div></td>
            </tr>
            <tr v-if="!snapshot.keys?.length"><td colspan="7" class="py-10 text-center text-gray-500">暂无 Key 检测记录</td></tr>
          </tbody></table></div>
        </section>
        <section v-else-if="tab === 'users'" class="min-w-0">
          <p class="mb-3 text-sm text-gray-500">最近 200 位有检测证据的用户 · 不保存原始提示词</p>
          <div class="overflow-x-auto"><table class="risk-table"><thead><tr><th>用户</th><th>5 / 15 分钟请求</th><th>不同任务</th><th>重复结构</th><th>辅助证据</th><th>状态 / 路由</th><th>复核时间</th><th>操作</th></tr></thead><tbody><tr v-for="u in snapshot.users" :key="u.user_id"><td>{{ u.email }}<span class="block text-gray-500">#{{ u.user_id }}</span></td><td>{{ u.evidence.requests_5m }} / {{ u.evidence.requests_15m }}</td><td>{{ u.evidence.distinct }}</td><td>{{ percent(u.evidence.template_ratio) }}</td><td>数据指令 {{ percent(u.evidence.dataset_ratio) }}<br />输出集中 {{ percent(u.evidence.output_band_ratio) }} · {{ u.evidence.output_samples }} 样本</td><td><span :class="u.action ? 'text-red-600' : 'text-gray-500'">{{ u.action ? actions[u.action.kind as keyof typeof actions] : u.evidence.matched ? '疑似批量抽取 · 观察' : '观察中' }}</span><span v-if="u.action?.target_group_id" class="block">→ 分组 #{{ u.action.target_group_id }}</span></td><td>{{ u.action ? time(u.action.expires_at) : '—' }}<span v-if="u.action?.review" class="block text-amber-600">到期待复核</span></td><td><button v-if="u.action" class="btn btn-secondary" @click="releaseTarget=u; releaseReason=''">解除</button></td></tr><tr v-if="!snapshot.users.length"><td colspan="8" class="py-10 text-center text-gray-500">暂无检测记录</td></tr></tbody></table></div>
        </section>
        <section v-else class="min-w-0 space-y-3">
          <div v-for="event in snapshot.events" :key="event.id" class="border-b border-gray-200 pb-3 dark:border-dark-700"><div class="flex flex-wrap justify-between gap-2 text-sm"><strong>{{ eventKinds[event.kind] || event.kind }} <span v-if="event.user_id">· 用户 #{{ event.user_id }}</span></strong><time class="text-gray-500">{{ time(event.created_at) }}</time></div><details class="mt-2 text-sm"><summary class="cursor-pointer text-primary-600">证据与动作 · 策略版本 {{ event.policy_revision }}</summary><pre class="mt-2 max-h-80 overflow-auto whitespace-pre-wrap break-all bg-gray-50 p-3 text-xs dark:bg-dark-800">{{ JSON.stringify(event.details, null, 2) }}</pre></details></div>
          <p v-if="!snapshot.events.length" class="py-8 text-center text-gray-500">暂无动作记录</p>
          <button v-if="snapshot.events.length >= 100" class="btn btn-secondary" :disabled="busy" @click="olderEvents">更早记录</button>
        </section>
      </template>
      <BaseDialog :show="!!pinTarget" :title="`${pinRelease ? '解除固定' : '调整固定期限'} · Key #${pinTarget?.api_key_id || ''}`" width="narrow" :close-on-escape="!busy" :show-close-button="!busy" @close="!busy && (pinTarget=null)">
        <form class="space-y-4" @submit.prevent="updatePin">
          <p v-if="pinError" class="break-words text-sm text-red-600" role="alert">{{ pinError }}</p>
          <label v-if="!pinRelease" class="block text-sm">从现在起固定（分钟）<input v-model.number="pinMinutes" type="number" min="1" max="43200" required class="input mt-1 w-full" /></label>
          <label class="block text-sm">操作原因<input v-model="pinReason" required maxlength="200" class="input mt-1 w-full" /></label>
          <div class="flex justify-end gap-2"><button type="button" class="btn btn-secondary" :disabled="busy" @click="pinTarget=null">取消</button><button class="btn btn-primary" :disabled="busy || !pinReason.trim()">确认</button></div>
        </form>
      </BaseDialog>
      <div v-if="releaseTarget" class="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4" @click.self="releaseTarget=null"><form class="w-full max-w-md rounded-lg bg-white p-5 shadow-xl dark:bg-dark-900" @submit.prevent="release"><h2 class="text-lg font-semibold">解除用户 #{{ releaseTarget.user_id }} 的处置</h2><label class="mt-4 block text-sm">复核原因<input v-model="releaseReason" required maxlength="200" class="input mt-1 w-full" /></label><p class="mt-2 text-xs text-gray-500">解除后 1 小时内不重新自动处置。其他禁用和额度限制继续生效。</p><div class="mt-5 flex justify-end gap-2"><button type="button" class="btn btn-secondary" @click="releaseTarget=null">取消</button><button class="btn btn-primary" :disabled="busy || !releaseReason.trim()">解除限制</button></div></form></div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import apiClient from '@/api/client'
import { extractionRisk, type RiskKey, type RiskPolicy, type RiskSnapshot, type RiskUser } from '@/api/admin/extractionRisk'
const policy=ref<RiskPolicy|null>(null), snapshot=ref<RiskSnapshot|null>(null)
const groups=ref<{id:number;name:string;platform:string}[]>([])
const groupQuery=ref('')
const busy=ref(false),error=ref(''),notice=ref(''),tab=ref('policy'),modelsText=ref('')
const releaseTarget=ref<RiskUser|null>(null),releaseReason=ref('')
const pinTarget=ref<RiskKey|null>(null),pinRelease=ref(false),pinMinutes=ref(120),pinReason=ref(''),pinError=ref(''),now=ref(Date.now())
let timer:ReturnType<typeof setInterval>|undefined
const modes=[{value:'off',label:'关闭'},{value:'observe',label:'仅观察'},{value:'enforce',label:'自动执行'}] as const
const tabs=[{id:'policy',label:'策略设置'},{id:'keys',label:'Key 固定'},{id:'users',label:'用户与证据'},{id:'events',label:'动作历史'}]
const actions={record:'只记录',limit:'限制请求',isolate:'临时切组',isolate_limit:'切组并限制',reject:'暂停请求',pin:'固定 Key 账号',pin_limit:'固定 Key 账号并限流'}
const eventKinds:Record<string,string>={policy_saved:'保存策略',candidate:'疑似批量抽取',action_created:'自动处置',released:'人工解除',pin_extended:'调整固定期限',pin_released:'解除 Key 固定',pin_expired:'Key 固定到期'}
const limitKinds=[{id:'baseline',label:'基础额度（自动执行模式）'},{id:'restricted',label:'命中后的限制'}] as const
const isolating=computed(()=>policy.value?.action.startsWith('isolate'))
const pinning=computed(()=>policy.value?.action === 'pin' || policy.value?.action === 'pin_limit')
const explicitGroupsRequired=computed(()=>isolating.value || (pinning.value && policy.value?.pin_mode==='selected'))
const sourceGroups=computed(()=>[...groups.value,...(policy.value?.group_ids || []).filter(id=>!groups.value.some(g=>g.id===id)).map(id=>({id,name:'已移除的分组',platform:'openai'}))])
const visibleGroups=computed(()=>{const q=groupQuery.value.trim().toLowerCase();return sourceGroups.value.filter(g=>!q || g.name.toLowerCase().includes(q) || String(g.id).includes(q.replace(/^#/,'')))})
const allVisibleSelected=computed(()=>visibleGroups.value.length>0 && visibleGroups.value.every(g=>policy.value?.group_ids.includes(g.id)))
const someVisibleSelected=computed(()=>visibleGroups.value.some(g=>policy.value?.group_ids.includes(g.id)))
function selectVisible(checked:boolean) {
  if(!policy.value)return
  const ids=new Set(policy.value.group_ids)
  for(const g of visibleGroups.value){if(checked)ids.add(g.id);else ids.delete(g.id)}
  policy.value.group_ids=[...ids]
}
function invertGroups() {
  if(!policy.value)return
  const ids=new Set(policy.value.group_ids)
  for(const g of visibleGroups.value){if(ids.has(g.id))ids.delete(g.id);else ids.add(g.id)}
  policy.value.group_ids=[...ids]
}
const keyActive=(k:RiskKey)=>!!k.action && new Date(k.action.expires_at).getTime()>now.value
const channelPin=(k:RiskKey)=>snapshot.value?.pin_accounts.some(a=>a.id===k.action?.target_account_id && a.type==='apikey')
const remaining=(k:RiskKey)=>`${Math.max(0,Math.ceil((new Date(k.action!.expires_at).getTime()-now.value)/60000))} 分钟`
function keyStatus(k:RiskKey) {
  if(!k.action)return k.evidence.matched ? '疑似 · 观察' : '观察中'
  if(!keyActive(k))return '已到期'
  const saved=snapshot.value!.policy
  if(saved.mode!=='enforce')return saved.mode==='off' ? '已暂停 · 关闭' : '已暂停 · 仅观察'
  if(saved.action!=='pin' && saved.action!=='pin_limit')return '已暂停 · 非固定策略'
  if(saved.exemptions.some(e=>e.user_id===k.user_id && new Date(e.until).getTime()>now.value))return '已暂停 · 白名单'
  return '范围内固定'
}
const targets=computed(()=>groups.value.filter(g=>g.platform==='openai' && !policy.value?.group_ids.includes(g.id)))
const percent=(n:number)=>`${Math.round((n||0)*100)}%`
const time=(s:string)=>s ? new Date(s).toLocaleString('zh-CN',{timeZone:'Asia/Shanghai',hour12:false}) : '—'
function message(e:unknown) { return (e as {message?:string})?.message || '操作失败，请稍后重试' }
async function load() {
  busy.value=true;error.value=''
  try { const data=await extractionRisk.get();snapshot.value=data; policy.value=structuredClone(data.policy);policy.value.pin_mode ||= 'current';modelsText.value=policy.value.models.join(', ')
    const {data: groupData}=await apiClient.get('/admin/groups/all');groups.value=(Array.isArray(groupData)?groupData:groupData.items||[]).filter((g:{platform:string})=>g.platform==='openai')
  } catch(e) { error.value=message(e) } finally { busy.value=false }
}
async function save() {
  if(policy.value && explicitGroupsRequired.value && !policy.value.group_ids.length){error.value='请选择至少一个源分组';return}
  if(policy.value && policy.value.group_ids.length>100){error.value='源分组最多可选择 100 个';return}
  if(!policy.value)return; busy.value=true;error.value='';notice.value=''
  policy.value.pin_allow_cross_group=!!pinning.value && policy.value.pin_mode==='selected'
  try { policy.value.models=modelsText.value.split(/[,，\n]/).map(s=>s.trim()).filter(Boolean);policy.value=await extractionRisk.save(policy.value);notice.value='策略已保存';snapshot.value=await extractionRisk.get() } catch(e) { error.value=message(e) } finally { busy.value=false }
}
function addExemption() { policy.value?.exemptions.push({user_id:0,until:new Date(Date.now()+7*86400000).toISOString(),reason:''}) }
function setExpiry(index:number,event:Event) { const value=(event.target as HTMLInputElement).value; if(policy.value && value)policy.value.exemptions[index].until=new Date(value+'Z').toISOString() }
async function release() { if(!releaseTarget.value)return;busy.value=true;error.value='';try { await extractionRisk.release(releaseTarget.value,releaseReason.value);releaseTarget.value=null;snapshot.value=await extractionRisk.get();notice.value='限制已解除' }catch(e){error.value=message(e)}finally{busy.value=false} }
async function olderEvents(){if(!snapshot.value?.events.length)return;busy.value=true;try{const old=await extractionRisk.get(snapshot.value.events.at(-1)!.id);snapshot.value.events=old.events}catch(e){error.value=message(e)}finally{busy.value=false}}
function editPin(k:RiskKey,release:boolean){pinTarget.value=k;pinRelease.value=release;pinMinutes.value=Math.min(43200,Math.max(1,Math.ceil((new Date(k.action!.expires_at).getTime()-now.value)/60000)));pinReason.value='';pinError.value=''}
async function updatePin(){if(!pinTarget.value)return;busy.value=true;pinError.value='';try{await extractionRisk.updatePin(pinTarget.value,pinMinutes.value,pinRelease.value,pinReason.value.trim());pinTarget.value=null;snapshot.value=await extractionRisk.get();notice.value='Key 固定已更新'}catch(e){pinError.value=message(e)}finally{busy.value=false}}
onMounted(()=>{void load();timer=setInterval(()=>{now.value=Date.now()},10000)})
onUnmounted(()=>{if(timer)clearInterval(timer)})
</script>

<style scoped>
.risk-page { max-width: 1440px; margin: 0 auto; padding: 24px; display: grid; gap: 20px; min-width: 0; }
.risk-section { border-bottom: 1px solid var(--color-border, #e5e7eb); padding-bottom: 22px; }
.risk-section h2 { font-size: 15px; font-weight: 600; margin-bottom: 14px; }
.risk-fields { display: grid; grid-template-columns: repeat(3,minmax(0,1fr)); gap: 16px; }
.risk-fields label { display: flex; flex-direction: column; gap: 6px; font-size: 13px; min-width: 0; }
.risk-fields .input { width: 100%; min-width: 0; }
.group-toolbar { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; margin-bottom: 8px; }
.group-toolbar > div:first-child { flex-basis: 180px; }
.risk-fields .group-toolbar label { flex-direction: row; align-items: center; }
.group-options { display: grid; grid-template-columns: repeat(2,minmax(0,1fr)); align-content: start; max-height: 260px; overflow-y: auto; border-top: 1px solid var(--color-border,#e5e7eb); border-bottom: 1px solid var(--color-border,#e5e7eb); }
.risk-fields label.group-option { display: grid; grid-template-columns: 16px minmax(0,1fr) auto; align-items: center; gap: 9px; min-height: 44px; padding: 9px 10px; cursor: pointer; }
.group-option:hover { background: rgb(14 165 233 / 6%); }
.group-option-selected { background: rgb(14 165 233 / 9%); }
.group-options input,.group-toolbar input[type=checkbox] { width: 16px; height: 16px; flex-shrink: 0; accent-color: var(--color-primary-600,#0284c7); }
@media(max-width:640px) { .group-options { grid-template-columns: minmax(0,1fr); } }
.risk-hint { display: block; color: #6b7280; font-size: 12px; line-height: 1.7; margin-top: 8px; }
.risk-table { width: 100%; min-width: 900px; font-size: 13px; text-align: left; }
.risk-table th,.risk-table td { padding: 12px; border-bottom: 1px solid #e5e7eb; vertical-align: top; }
.risk-table th { font-weight: 500; color: #6b7280; }
@media(max-width:768px) { .risk-page { padding: 16px; }.risk-fields { grid-template-columns: repeat(2,minmax(0,1fr)); } }
@media(max-width:480px) { .risk-fields { grid-template-columns: minmax(0,1fr); } }
</style>
