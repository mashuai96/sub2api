<template>
  <div class="page-line"><h1>{{menu.title}}</h1><div class="page-actions">
    <button class="tool-icon" title="刷新" aria-label="刷新" @click="runSearch" :disabled="loading||submitting" v-html="icon('refresh')"/>
    <button class="tool-icon" title="完整视图" aria-label="完整视图" @click="full()" v-html="icon('expand')"/>
    <button v-if="createText" class="action-primary" @click="full('create')"><i v-html="icon('plus')"/>{{createText}}</button>
  </div></div>
  <div v-if="usage||pelican" class="segmented">
    <button v-for="opt in tabs" :key="opt" :class="{active:tab===opt}" @click="tab=opt;reset()">{{opt}}</button>
  </div>
  <div class="filter-bar">
    <label v-if="!history" class="search-box"><i v-html="icon('search')"/><input type="search" :placeholder="placeholder" v-model="query" @input="search" @keydown.enter="runSearch"></label>
    <span v-else class="grow muted">最近的测试结果</span>
    <button class="tool-icon" aria-label="筛选" :class="{'is-on':extra||userId||requestId}" @click="panel='filter'" v-html="icon('filterAlt')"/>
    <button class="tool-icon" aria-label="显示列" @click="panel='columns'" v-html="icon('columns')"/>
    <button class="tool-icon" :class="{'is-on':dense}" aria-label="切换行高" @click="dense=!dense" v-html="icon('density')"/>
  </div>
  <div class="chips" v-if="filters.length"><button v-for="f in filters" :key="f" :class="['chip',{active:filter===f}]" @click="filter=f;runSearch()">{{f}}</button></div>
  <div id="data-list">
    <div class="summary-line"><span v-if="loading" role="status">更新中…</span><span v-else>共 <b>{{lower?'≥ ':''}}{{number(total)}}</b> 条</span>
      <span v-if="accounts">本页并发 <b>{{current}}</b></span>
      <span v-if="usage">{{tab}} · {{rangeText}}</span>
      <span v-if="monitor">{{coverage}}</span>
      <button v-if="extra||userId||requestId||planId||keyId" class="removable" @click="clearExtras">清除附加条件 ×</button>
      <button v-if="accounts" class="sort-toggle" @click="switchSort">{{sort==='priority'?'优先级 ↑':'名称 ↑'}}</button>
    </div>
    <div v-if="error" class="notice" role="alert">{{error}}<button class="ml-auto" @click="load()">重试</button></div>
    <section class="surface results">
      <div ref="scroll" :class="['table-scroll',{'dense':dense,'is-small':true}]" tabindex="0" @scroll="updateEdge">
        <table class="web-table" :style="{width:tableWidth+'px'}">
          <colgroup><col v-for="c in visible" :key="c.k" :style="{width:c.width+'px'}"></colgroup>
          <thead><tr><th v-for="(c,i) in visible" :key="c.k" :class="{pinned:!i}" :data-column="c.k">
            <button class="sort-by" v-if="c.sort" @click="sortClick(c.sort)">{{c.label}}<span>{{sort===c.sort?(direction==='asc'?'↑':'↓'):'↕'}}</span></button><template v-else>{{c.label}}</template>
          </th></tr></thead>
          <tbody><tr v-for="r in rows" :key="r.key" @click="details(r)">
            <td v-for="(c,i) in visible" :key="c.k" :class="{pinned:!i}" :data-column="c.k">
              <button v-if="!i" class="table-identity" @click.stop="details(r)">{{r.cells[c.k]}}</button>
              <button v-else-if="c.k==='schedulable'" class="switch" :class="{on:r.source.schedulable}" :aria-checked="r.source.schedulable" role="switch" :aria-label="'调度 '+r.cells.name" :disabled="submitting||loading" @click.stop="confirmOp('schedule',r)"><span/></button>
              <span v-else-if="c.k==='capacity'" class="concurrency-inline"><b>{{number(r.source.current_concurrency)}}</b>/ {{r.source.concurrency}}</span>
              <span v-else-if="c.k==='status'" class="tag" :class="r.tint">{{r.cells.status}}</span>
              <button v-else-if="c.k==='actions'" class="table-action" @click.stop="details(r)">管理 →</button>
              <span v-else-if="c.k==='priority'" class="priority-step"><button aria-label="优先级减一" @click.stop="confirmOp('lower',r)" :disabled="r.source.priority<=0||submitting">−</button>{{r.cells.priority}}<button aria-label="优先级加一" @click.stop="confirmOp('higher',r)" :disabled="submitting">+</button></span>
              <div v-else-if="c.k==='buckets'" class="table-timeline"><button v-for="(bucket,j) in (r.source.buckets||[]).slice(-24)" :key="j" :class="{warn:bucket.metrics.error_requests,quiet:!bucket.metrics.request_count}" @click.stop="sample=bucket;panel='sample'" :aria-label="date(bucket.bucket_start)"/></div>
              <span v-else class="cell-line" :class="{'table-number':['cost','balance','amount','spent'].includes(c.k)}">{{r.cells[c.k]??'—'}}</span>
            </td>
          </tr></tbody>
        </table>
      </div>
      <p v-if="!rows.length" class="empty">{{loading?'正在加载…':error?'未取得数据':'暂无记录'}}</p>
      <div class="table-foot"><span>{{size}} 条 / 页</span><button class="edge" @click="edge"><i v-html="icon('arrows')"/>{{atEnd?'首列':'末列'}}</button><div class="pager"><button aria-label="上一页" :disabled="page<=1||loading" @click="change(-1)" v-html="icon('back')"/><span>{{page}} / {{lower?'…':pages}}</span><button aria-label="下一页" @click="change(1)" :disabled="loading||page>=pages" v-html="icon('arrow')"/></div></div>
    </section>
    <button class="web-full" @click="full()">{{fullLabel}}<i v-html="icon('arrow')"/></button>
  </div>
  <div id="sheet-layer" v-if="panel">
    <div class="sheet-backdrop" @click="dismiss"/>
    <section class="sheet" role="dialog" aria-modal="true" :aria-label="sheetTitle">
      <div class="sheet-handle"/><div class="sheet-heading"><h2>{{sheetTitle}}</h2><button class="icon-btn" aria-label="关闭弹窗" @click="dismiss" :disabled="submitting" v-html="icon('close')"/></div>
      <div class="sheet-body">
        <form v-if="panel==='filter'" @submit.prevent="applyFilters">
          <label class="form-field" v-if="accounts||users||orders||usage">{{extraLabel}}<input v-model.trim="extraDraft" :type="usage||accounts?'number':'text'" min="1" :placeholder="extraLabel"></label>
          <template v-if="usage">
            <label class="form-field">用户 ID<input type="number" min="1" v-model="userDraft"></label>
            <label class="form-field">请求 ID<input v-model.trim="requestDraft"></label>
            <label class="form-field">API Key ID<input type="number" min="1" v-model="keyDraft"></label>
            <label class="form-field">日期<select v-model="daysDraft"><option :value="1">今日</option><option :value="7">近 7 天</option><option :value="30">近 30 天</option></select></label>
          </template>
          <label v-if="history" class="form-field">计划 ID<input type="number" min="1" v-model="planDraft"></label>
          <label class="form-field">每页条数<select v-model="sizeDraft"><option v-for="v in [10,20,50]" :key="v" :value="v">{{v}}</option></select></label>
          <div class="button-row"><button type="button" class="full-btn secondary" @click="reset">重置</button><button type="submit" class="full-btn">应用筛选</button></div>
        </form>
        <template v-else-if="panel==='columns'">
          <div class="presets"><button class="text-btn" @click="changeColumns('default')">常用列</button><button class="text-btn" @click="changeColumns('all')">全部列</button></div>
          <div class="column-options"><label v-for="(c,i) in columns" :key="c.k"><input type="checkbox" :value="c.k" :disabled="i===0" v-model="selection">{{c.label}}</label></div>
          <button class="full-btn" @click="changeColumns('save')">应用显示列</button>
        </template>
        <template v-else-if="panel==='sample'&&sample">
          <p>{{date(sample.bucket_start)}}</p><p>成功 {{sample.metrics.success_requests}} 次　失败 {{sample.metrics.error_requests}} 次</p>
          <p>平均首字 {{time(sample.metrics.ttft?.avg_ms)}}　缓存率 {{percent(sample.metrics.cache_rate)}}</p>
        </template>
        <template v-else-if="panel==='confirm'&&selected">
          <p>{{confirmation}}</p>
          <div class="button-row"><button class="full-btn secondary" :disabled="submitting" @click="dismiss">取消</button><button class="full-btn" :disabled="submitting" @click="submitOp">{{submitting?'提交中…':'确认'}}</button></div>
        </template>
        <template v-else-if="panel==='details'&&selected">
          <div class="detail-row" v-for="c in detailsCols" :key="c.k"><span>{{c.label}}</span><b>{{selected.cells[c.k]??'—'}}</b></div>
          <div class="detail-row" v-for="(v,k) in selected.more" :key="k"><span>{{k}}</span><b>{{v??'—'}}</b></div>
          <div class="button-row" v-if="accounts||users"><button class="full-btn" @click="full('edit')">编辑{{accounts?'账号':'用户'}}</button><button class="full-btn secondary" @click="related">使用记录</button></div>
          <div v-if="users" class="button-row"><button class="full-btn secondary" @click="full('deposit')">充值</button><button class="full-btn secondary" @click="full('withdraw')">扣减</button><button class="full-btn secondary" @click="confirmOp('user',selected)">{{selected.source.status==='active'?'禁用':'启用'}}</button></div>
          <template v-if="orders"><button v-if="selected.source.status==='PENDING'" class="full-btn danger" @click="confirmOp('cancel',selected)">取消这笔订单</button><button class="full-btn secondary" @click="full('order')">订单详情与退款审核</button></template>
          <template v-if="pelican">
            <div v-if="!history" class="button-row"><button class="full-btn secondary" @click="full('edit')">编辑计划</button><button class="full-btn secondary" @click="confirmOp('plan',selected)">{{selected.source.enabled?'暂停':'启用'}}</button><button class="full-btn" :disabled="!selected.source.model_id||running(selected.source)" @click="confirmOp('run',selected)">运行一次</button></div>
            <button v-if="!history" class="full-btn secondary" @click="toHistory(selected.source.id)">此计划的历史结果</button>
            <div v-else><p v-if="artLoading">读取作品中…</p><img v-if="artUrl" :src="artUrl" class="art-image" alt="测试作品"><pre v-if="artText" class="source-text">{{artText}}</pre></div>
          </template>
        </template>
      </div>
    </section>
  </div>
</template>
<script setup lang="ts">
import {ref,computed,watch,onMounted,onBeforeUnmount,nextTick,shallowRef} from 'vue'
import {useRoute,useRouter} from 'vue-router'
import * as usersApi from '@/api/admin/users'
import * as acct from '@/api/admin/accounts'
import * as dash from '@/api/admin/dashboard'
import * as usageApi from '@/api/admin/usage'
import * as groupApi from '@/api/admin/groups'
import * as monitorApi from '@/api/channelMonitorV2'
import payment from '@/api/admin/payment'
import pelicanApi, { type PelicanGroupTestPlan as Plan } from '@/api/admin/pelicanTests'
import {useAppStore} from '@/stores/app'
import {useAuthStore} from '@/stores/auth'
import {mainMenu} from './menu'
import {accountCost,number,date,dates,time,cache,money,failure} from './format'
import {backHooks,icon,dense,refresh,large} from './preferences'
import {PELICAN_PROMPT} from '@/utils/intelligenceTest'
import {formatPaymentAmount} from '@/components/payment/currency'
import DOMPurify from 'dompurify'
const app=useAppStore(),auth=useAuthStore(),route=useRoute(),router=useRouter()
const menu=mainMenu.find(x=>x.path===route.path)!
const accounts=menu.icon==='accounts',users=menu.icon==='users',orders=menu.icon==='orders',usage=menu.icon==='usage',monitor=menu.icon==='monitor',pelican=menu.icon==='pelican'
const tabs=usage?['客户计费','上游原始成本']:['测试计划','历史作品']
const tab=ref(usage&&route.query.cost==='account'?tabs[1]:tabs[0])
const history=computed(()=>pelican&&tab.value==='历史作品')
const fullLabel=orders?'完整订单管理与退款审核':usage?'完整使用记录与错误日志':monitor?'查看渠道详情与趋势':'打开完整视图'
const createText=computed(()=>accounts?'添加账号':users?'创建用户':pelican&&!history.value?'新建计划':'')
const placeholder=usage?'搜索模型，其他条件点筛选':monitor?'搜索分组或模型':users?'搜索邮箱或用户名':accounts?'搜索账号名称':orders?'搜索订单号或用户':'搜索计划或模型'
const extraLabel=users?'授权分组名称':accounts?'分组 ID':usage?'账号 ID':'支付方式代码（如 alipay）'
const filters=computed(()=>accounts?['全部','OAuth','API Key','限流','异常','停调']:users?['全部','启用','停用','管理员']:orders?['全部','待支付','已完成','失败','已取消','已退款']:monitor?['90 分钟','24 小时','7 天','30 天']:pelican&&!history.value?['全部','已启用','暂停']:[])
const filter=ref(filters.value[0]||''),query=ref(String(route.query.model||'')),extra=ref(String(route.query.account_id||'')),userId=ref(String(route.query.user_id||'')),keyId=ref(String(route.query.api_key_id||'')),requestId=ref(String(route.query.request_id||'')),planId=ref('')
const days=ref([1,7,30].includes(Number(route.query.days))?Number(route.query.days):1),rangeText=computed(()=>days.value===1?'今日':'近 '+days.value+' 天')
const daysDraft=ref(1),sizeDraft=ref(20),userDraft=ref(''),requestDraft=ref(''),extraDraft=ref(''),planDraft=ref(''),keyDraft=ref('')
const total=ref(0),page=ref(1),size=ref(20),pages=ref(1),lower=ref(false),coverage=ref('')
const sort=ref(accounts?'priority':users?'created_at':usage?'created_at':''),direction=ref<'asc'|'desc'>(accounts?'asc':'desc')
const loading=ref(false),submitting=ref(false),error=ref(''),panel=ref(''),selection=ref<string[]>([])
const scroll=ref<HTMLElement>(),atEnd=ref(false),viewport=ref(innerWidth)
const orderLabels:Record<string,string>={PENDING:'待支付',PAID:'已支付',COMPLETED:'已完成',EXPIRED:'已过期',CANCELLED:'已取消',FAILED:'失败',REFUNDED:'已退款',REFUND_PENDING:'退款中',REFUND_REQUESTED:'申请退款',REFUND_FAILED:'退款失败'}
interface Row {key:string;cells:Record<string,string|number|undefined|null>;more:Record<string,string|number|undefined|null>;tint:string;source:Record<string,any>}
const rows=shallowRef<Row[]>([]),selected=shallowRef<Row>(),sample=ref<monitorApi.MonitorMatrixBucket>()
const artUrl=ref(''),artText=ref(''),artLoading=ref(false)
const operation=ref(''),confirmation=ref('')
const sheetTitle=computed(()=>({filter:'筛选',details:menu.title+' · 详情',columns:'显示列',confirm:'确认操作',sample:'区间明细'} as Record<string,string>)[panel.value])
const current=computed(()=>rows.value.length&&rows.value.every(r=>r.source.current_concurrency!=null)?number(rows.value.reduce((s,r)=>s+r.source.current_concurrency,0)):'—')
function running(p:{running_until?:string|null}){return !!p.running_until&&Date.parse(p.running_until)>Date.now()}
function percent(n?:number|null){return n!=null&&Number.isFinite(n)?(n*100).toFixed(1)+'%':'—'}
const columns=computed(()=>{
  type Col=[string,string,number,string?]
  const all:Col[]=accounts?[
    ['name','名称',150,'name'],['capacity','并发',88,'current_concurrency'],['status','状态',80],['schedulable','调度',67],['id','ID',74,'id'],['kind','平台 / 类型',155],['spent','今日成本',105],['group','分组',158],['priority','优先级',115,'priority'],['proxy','代理',100],['rate','倍率',75],['notes','备注',178],['last','最后使用',182],['actions','操作',83]]:
    users?[['name','用户',173,'email'],['balance','余额',103,'balance'],['spent','今日用量',99],['status','状态',87],['id','ID',74,'id'],['username','用户名',130],['concurrency','并发',85],['notes','备注',165],['last','最后使用',184],['actions','操作',78]]:
    orders?[['id','ID',92],['name','用户',145],['amount','实付',99],['status','状态',87],['method','支付方式',117],['trade','订单号',220],['created','创建时间',180],['actions','操作',78]]:
    usage?[['name','用户',144],['model','模型',169,'model'],['cost',tab.value==='客户计费'?'扣费':'成本',115],['cache','计费缓存',105],['input','输入',96],['output','输出',96],['key','API Key',145],['account','账号',156],['group','分组',144],['first','首字',105],['duration','耗时',100],['created','时间',185,'created_at'],['request','请求 ID',230]]:
    monitor?[['name','分组',156],['rate','成功率',104],['ttft','首字',88],['status','状态',80],['model','模型',158],['cache','缓存',80],['rpm','RPM',84],['count','请求',92],['platform','平台',104],['buckets','近期检测',270]]:
    history.value?[['name','分组',155],['status','结果',92],['cost','费用',98],['created','时间',181],['account','账号',156],['latency','耗时',102]]:
    [['name','分组',152],['cost','今日费用',105],['status','状态',91],['model','模型',165],['last','最近执行',175],['next','下次执行',175],['actions','操作',78]]
  return all.map(([k,label,width,sort])=>({k,label,width,sort}))
})
const detailsCols=computed(()=>columns.value.filter(c=>!['actions','buckets'].includes(c.k)))
const layoutKey=computed(()=>'sub.mobile.columns.'+auth.user?.id+'.'+menu.icon+(history.value?'.history':''))
function defaults(){return columns.value.map(c=>c.k)}
function saved(){try{const x=JSON.parse(localStorage.getItem(layoutKey.value)||'null');if(Array.isArray(x))return defaults().filter(k=>x.includes(k))}catch{}return defaults()}
const shown=ref<string[]>(saved())
const visible=computed(()=>{
  const lead=accounts?[.40,.23,.20,.17]:users?[.44,.28,.28]:orders?[.19,.32,.26,.23]:usage?[.32,.4,.28]:monitor?[.34,.23,.23,.20]:history.value?[.43,.27,.3]:[.41,.32,.27]
  const width=Math.max(296,Math.min(viewport.value,490))
  return columns.value.filter((c,i)=>!i||shown.value.includes(c.k)).map((c,i)=>{
    const normal=viewport.value<=500&&shown.value.length===columns.value.length
    const field=normal&&lead[i]?Math.floor(lead[i]*width):Math.round(c.width*(large.value?1.15:1))
    return {...c,width:i?field:Math.min(field,Math.floor(viewport.value*.48))}
  })
})
const tableWidth=computed(()=>Math.max(viewport.value,visible.value.reduce((s,c)=>s+c.width,0)))
function changeColumns(mode:string){
  shown.value=mode==='save'?selection.value:mode==='all'?defaults():defaults().slice(0,accounts||orders||monitor?4:3).concat(columns.value.some(c=>c.k==='actions')?['actions']:[])
  localStorage.setItem(layoutKey.value,JSON.stringify(shown.value));dismiss();if(scroll.value)scroll.value.scrollLeft=0
}
function edge(){const el=scroll.value;if(el)el.scrollLeft=atEnd.value?0:el.scrollWidth}
function updateEdge(){const el=scroll.value;if(el)atEnd.value=el.scrollLeft>0&&el.scrollLeft+el.clientWidth>=el.scrollWidth-3}
function sortClick(key:string){direction.value=sort.value===key&&direction.value==='asc'?'desc':'asc';sort.value=key;runSearch()}
function switchSort(){sort.value=sort.value==='priority'?'name':'priority';direction.value='asc';runSearch()}
let seq=0;let active=true;let cancel:AbortController|undefined;let debounce:number,timer:number;let lastRead=0;let delay=0
const oldQuery=()=>({...(usage?dates(days.value):{}),days:days.value,api_key_id:keyId.value||undefined,model:usage?query.value:undefined,account_id:usage?extra.value:undefined,user_id:userId.value||undefined,request_id:requestId.value||undefined})
function full(action=''){
  void router.push({path:route.path,query:{...oldQuery(),full:'1',mobileAction:action||undefined,selected:selected.value?.source.id,orderNo:orders?(selected.value?.source.out_trade_no||query.value):undefined}})
}
function related(){void router.push({path:'/admin/usage',query:{[users?'user_id':'account_id']:selected.value?.source.id}})}
function change(by:number){page.value+=by;void load();if(scroll.value)scroll.value.scrollTop=0}
function runSearch(){clearTimeout(debounce);page.value=1;void load()}
function search(){clearTimeout(debounce);seq++;cancel?.abort();debounce=window.setTimeout(runSearch,340)}
function clearExtras(){extra.value='';userId.value='';requestId.value='';planId.value='';keyId.value='';runSearch()}
function reset(){query.value='';filter.value=filters.value[0]||'';days.value=1;dismiss();shown.value=saved();clearExtras()}
function applyFilters(){
  extra.value=String(extraDraft.value);userId.value=String(userDraft.value);requestId.value=requestDraft.value;keyId.value=String(keyDraft.value);planId.value=String(planDraft.value);days.value=daysDraft.value;size.value=sizeDraft.value;dismiss();runSearch()
}
watch(panel,v=>{if(v==='columns')selection.value=[...shown.value];if(v==='filter'){
  extraDraft.value=extra.value;userDraft.value=userId.value;requestDraft.value=requestId.value;keyDraft.value=keyId.value;planDraft.value=planId.value;daysDraft.value=days.value;sizeDraft.value=size.value
}})
function toHistory(id:number){tab.value=tabs[1];planId.value=String(id);query.value='';shown.value=saved();dismiss();runSearch()}
const numeric=(s:string)=>Number(s)>0?Number(s):undefined
function mapPage<T>(data:{total:number;pages:number;total_is_lower_bound?:boolean;items:T[]},map:(row:T)=>Row){
  if(!Array.isArray(data?.items))throw Error('Invalid response')
  total.value=data.total;lower.value=!!data.total_is_lower_bound;pages.value=Math.max(1,data.pages||Math.ceil(data.total/size.value),lower.value&&data.items.length>=size.value?page.value+1:page.value)
  rows.value=data.items.map(map)
}
function local(items:Row[]){
  const matched=items.filter(r=>Object.values(r.cells).some(v=>String(v??'').toLowerCase().includes(query.value.trim().toLowerCase())))
  mapPage({total:matched.length,pages:Math.ceil(matched.length/size.value),items:matched.slice((page.value-1)*size.value,page.value*size.value)},r=>r)
}
function row(source:Record<string,any>,cells:Row['cells'],more:Row['more']={},tint=''):Row{
  return {key:String(source.id??[source.platform,source.group_id,source.model].join('/')),source,cells,more,tint}
}
let groupNames=new Map<number,string>()
async function load(silent=false){
  if(!active||submitting.value||(silent&&(loading.value||document.hidden||panel.value||Date.now()<lastRead+delay)))return
  const n=++seq
  cancel?.abort();cancel=new AbortController()
  const signal=cancel.signal,stale=()=>!active||signal.aborted||seq!==n
  loading.value=true
  if(!silent){rows.value=[];total.value=0;error.value='';pages.value=1;lower.value=false}
  const params={page:page.value,page_size:size.value},order={sort_by:sort.value,sort_order:direction.value},q=query.value.trim()||undefined
  try{
    if(accounts){
      const data=await acct.list(page.value,size.value,{...order,lite:'1',type:filter.value==='OAuth'?'oauth':filter.value==='API Key'?'apikey':undefined,status:filter.value==='异常'?'error':filter.value==='停调'?'unschedulable':filter.value==='限流'?'rate_limited':undefined,group:extra.value||undefined,search:q},{signal})
      if(stale())return
      const [stats,groups]=await Promise.all([
        data.items.length?acct.getBatchTodayStats(data.items.map(a=>a.id),{signal}).catch(()=>null):null,
        groupNames.size?null:groupApi.getAll(undefined,signal).catch(()=>null)])
      if(stale())return
      if(groups)groupNames=new Map(groups.map(g=>[g.id,g.name]))
      mapPage(data,a=>{
        const blocked=(v:string|null)=>!!v&&Date.parse(v)>Date.now()
        const status=a.status==='error'?'异常':a.status==='inactive'?'禁用':blocked(a.rate_limit_reset_at)?'限流':blocked(a.overload_until)?'过载':blocked(a.temp_unschedulable_until)?'冷却':!a.schedulable?'停调':'正常'
        const today=stats?.stats?.[String(a.id)]
        return row(a,{id:a.id,name:a.name,capacity:number(a.current_concurrency)+' / '+a.concurrency,status,schedulable:a.schedulable?'开启':'暂停',kind:a.platform+' / '+a.type,spent:money(today?.cost),group:a.group_ids?.map(id=>groupNames.get(id)||'#'+id).join('、')||'—',proxy:a.proxy?.name||(a.proxy_id?'#'+a.proxy_id:'直连'),priority:a.priority,rate:a.rate_multiplier,notes:a.notes||'—',last:date(a.last_used_at)},
          {'今日请求':number(today?.requests),'今日 Token':number(today?.tokens),'累计成本':money(today?.lifetime_cost),'到期时间':date(a.expires_at),'限流重置':date(a.rate_limit_reset_at)},status==='正常'?'':status==='停调'||status==='禁用'?'gray':'orange')
      })
    }else if(users){
      const data=await usersApi.list(page.value,size.value,{...order,search:q,include_subscriptions:true,group_name:extra.value||undefined,status:filter.value==='启用'?'active':filter.value==='停用'?'disabled':undefined,role:filter.value==='管理员'?'admin':undefined},{signal})
      if(stale())return
      const stats=data.items.length?await dash.getBatchUsersUsage(data.items.map(u=>u.id)).catch(()=>null):null
      if(stale())return
      mapPage(data,u=>row(u,{name:u.email,id:u.id,username:u.username||'—',balance:money(u.balance),spent:money(stats?.stats?.[String(u.id)]?.today_actual_cost),status:u.status==='active'?'启用':'停用',notes:u.notes||'—',concurrency:(u.concurrency_available===false?'—':number(u.current_concurrency))+' / '+u.concurrency,last:date(u.last_used_at)},
        {'角色':u.role,'累计消费':money(stats?.stats?.[String(u.id)]?.total_actual_cost),'当前 RPM':number(u.current_rpm),'订阅':u.subscriptions?.map(s=>s.group?.name||'#'+s.group_id).join('、')||'—','最近活跃':date(u.last_active_at)},u.status==='active'?'':'gray'))
    }else if(orders){
      const status=Object.keys(orderLabels).find(k=>orderLabels[k]===filter.value)
      const {data}=await payment.getOrders({...params,status,keyword:q,payment_type:extra.value||undefined})
      if(stale())return
      mapPage(data,o=>row(o,{id:'#'+o.id,name:(o as typeof o&{user_email?:string}).user_email||'#'+o.user_id,amount:Number.isFinite(o.pay_amount)?formatPaymentAmount(o.pay_amount,o.currency,'zh-CN'):'—',method:o.payment_type,trade:o.out_trade_no,status:orderLabels[o.status]||o.status,created:date(o.created_at)},
        {'订单类型':o.order_type,'支付时间':date(o.paid_at),'过期时间':date(o.expires_at),'完成时间':date(o.completed_at)},['COMPLETED','PAID'].includes(o.status)?'':['PENDING','FAILED','REFUND_REQUESTED'].includes(o.status)?'orange':'gray'))
    }else if(usage){
      const data=await usageApi.list({...params,...dates(days.value),...order,model:q,account_id:numeric(extra.value),user_id:numeric(userId.value),api_key_id:numeric(keyId.value),request_id:requestId.value||undefined,exact_total:false},{signal})
      if(stale())return
      mapPage(data,u=>row(u,{name:u.user?.email||'#'+u.user_id,model:u.model,cost:money(tab.value==='客户计费'?u.actual_cost:accountCost(u),6),cache:cache(u),input:number(u.input_tokens),output:number(u.output_tokens),key:u.api_key?.name||'#'+u.api_key_id,account:u.account?.name||(u.account_id?'#'+u.account_id:'—'),group:u.group?.name,first:time(u.first_token_ms),duration:time(u.duration_ms),created:date(u.created_at),request:u.request_id},
        {'计费缓存 Token':number(u.cache_read_tokens),'上游原始缓存 Token':number(u.cache_read_billing?.original.cache_read_tokens),'实际扣费':money(u.actual_cost,6),'账号原始成本':money(accountCost(u),6),'入站':u.inbound_endpoint,'上游模型':u.upstream_model,'上游请求 ID':u.upstream_request_id}))
    }else if(monitor){
      if(!app.publicSettingsLoaded)await app.fetchPublicSettings()
      const mode=app.cachedPublicSettings?.channel_monitor_mode
      if(mode&&mode!=='v2'){
        if(!stale())error.value='本站当前使用其他监控模式，请点下方完整视图。'
        return
      }
      const range:monitorApi.MonitorRange=filter.value==='24 小时'?'24h':filter.value==='7 天'?'7d':filter.value==='30 天'?'30d':'90m'
      const data=await monitorApi.getMatrix({range,platforms:[],groupIds:[],models:[]},'platform_group_model',true,signal)
      if(stale())return
      coverage.value='统计至 '+date(data.coverage?.data_through)
      local((data.items||[]).map(r=>{
        const m=r.metrics,valid=m.has_samples!==false&&m.request_count>0
        const state=valid?r.health?.overall:'unknown'
        return row(r,{name:r.group_name||r.model||r.platform,model:r.model,platform:r.platform,rate:valid?percent(1-m.error_rate):'—',ttft:time(m.ttft?.avg_ms),status:({healthy:'正常',warning:'关注',critical:'异常',unknown:'未知'} as Record<string,string>)[state]||'未知',cache:valid?percent(m.cache_rate):'—',rpm:shortRate(m.rpm),count:number(m.request_count)},
         {'分组 ID':r.group_id,'成功':number(m.success_requests),'失败':number(m.error_requests),'窗口秒数':data.coverage?.bucket_seconds,'覆盖完整':data.coverage?.coverage_complete?'是':'否'},state==='healthy'?'':state==='unknown'?'gray':'orange')
      }))
    }else if(history.value){
      const data=await pelicanApi.listResults(page.value,size.value,numeric(planId.value)||0,signal)
      if(stale())return
      mapPage(data,r=>row(r,{name:r.group_name||'#'+r.group_id,status:r.status==='success'?'成功':'失败',cost:r.cost_incomplete?'待核算':money(r.cost_usd,5),created:date(r.started_at),account:r.account_name||'—',latency:time(r.latency_ms)},
        {'结果 ID':r.id,'测试计划 ID':r.plan_id,'模型':r.pelican_config?.model_id},r.status==='success'?'':'orange'))
    }else{
      const data=await pelicanApi.listPlans()
      if(stale())return
      local(data.filter(p=>filter.value==='全部'||(filter.value==='已启用')===p.enabled).map(p=>row(p,{name:p.group_name,cost:p.today_cost_incomplete?'待核算':money(p.today_cost_usd,4),status:running(p)?'运行中':p.enabled?'启用':'暂停',model:p.model_id,last:date(p.last_run_at),next:date(p.next_run_at)},
        {'计划 ID':p.id,'累计费用':p.total_cost_incomplete?'待核算':money(p.total_cost_usd,5),'Cron':p.cron_expression,'上次耗时':time(p.last_result?.latency_ms),'上次账号':p.last_result?.account_name},p.enabled?'':'gray')))
    }
    delay=0;error.value=''
  }catch(e){if(!stale()){error.value=failure(e)+(silent&&rows.value.length?'，显示上次结果':'');delay=Math.min(300000,Math.max(30000,delay*2))}}
  finally{if(!stale()){loading.value=false;lastRead=Date.now();await nextTick();resize()}}
}
const shortRate=(n?:number)=>n==null?'—':n.toFixed(1)
let preview=0
function dismiss(){
  if(submitting.value)return
  panel.value='';selected.value=undefined;sample.value=undefined;operation.value='';preview++
  if(artUrl.value)URL.revokeObjectURL(artUrl.value)
  artUrl.value='';artText.value='';artLoading.value=false
}
async function details(r:Row){
  if(submitting.value)return
  selected.value=r;panel.value='details'
  if(!history.value)return
  const epoch=++preview;artLoading.value=true
  try{
    const raw=(await pelicanApi.getResult(r.source.id)).response_text||''
    if(epoch!==preview||!active)return
    const svg=raw.match(/<svg\b[\s\S]*?<\/svg>/i)?.[0]
    if(svg&&svg.length<=1200000){
      const safe=DOMPurify.sanitize(svg,{USE_PROFILES:{svg:true,svgFilters:true},FORBID_TAGS:['script','foreignObject','image','use','a'],FORBID_ATTR:['href','xlink:href']})
      const doc=new DOMParser().parseFromString(safe,'image/svg+xml')
      if(doc.documentElement.localName==='svg'){
        doc.documentElement.setAttribute('xmlns','http://www.w3.org/2000/svg')
        artUrl.value=URL.createObjectURL(new Blob([new XMLSerializer().serializeToString(doc)],{type:'image/svg+xml'}))
      }
    }
    if(!artUrl.value)artText.value=raw.slice(0,16000)||'无作品内容'
  }catch(e){if(epoch===preview)artText.value=failure(e)}finally{if(epoch===preview)artLoading.value=false}
}
function confirmOp(op:string,r:Row){
  if(submitting.value||loading.value)return
  selected.value=r;operation.value=op
  const s=r.source
  const labels:Record<string,string>={schedule:s.schedulable?'暂停调度，新请求将停止分配到此账号':'开启调度',lower:'优先级改为 '+(s.priority-1),higher:'优先级改为 '+(s.priority+1),user:s.status==='active'?'禁用用户':'启用用户',cancel:'取消待支付订单 '+s.out_trade_no,plan:s.enabled?'暂停测试计划':'开启定时测试，将按计划调用上游并计费',run:'立即运行 '+s.model_id+'，并发 '+(s.pelican_config?.parallel_count||1)+'，会产生上游费用'}
  confirmation.value=(r.cells.name||'')+' · '+labels[op]+'。是否继续？';panel.value='confirm'
}
async function submitOp(){
  if(submitting.value||!selected.value)return
  const op=operation.value,s=selected.value.source
  submitting.value=true
  try{
    if(op==='schedule')await acct.setSchedulable(s.id,!s.schedulable)
    else if(op==='lower'||op==='higher')await acct.update(s.id,{priority:s.priority+(op==='lower'?-1:1)})
    else if(op==='user')await usersApi.toggleStatus(s.id,s.status==='active'?'disabled':'active')
    else if(op==='cancel'&&s.status==='PENDING')await payment.cancelOrder(s.id)
    else if(op==='run')await pelicanApi.runPlan(s.id)
    else if(op==='plan'){
      const plan=s as Plan
      const config=plan.pelican_config
      await pelicanApi.updatePlan(plan.id,{group_id:plan.group_id,model_id:plan.model_id,cron_expression:plan.cron_expression,enabled:!plan.enabled,
        prompt_mode:config?.prompt_mode||'custom',prompt:config?.prompt||PELICAN_PROMPT,reasoning_effort:config?.reasoning_effort||'medium',parallel_count:config?.parallel_count||1})
    }else throw Error('unsupported')
    app.showSuccess(op==='run'?'测试已提交，请稍后查看历史作品':'操作已提交，正在刷新')
  }catch(e){app.showError(failure(e)+'。请先核对当前状态。')}
  finally{submitting.value=false;dismiss();if(active)void load()}
}
function resize(){if(scroll.value){viewport.value=scroll.value.clientWidth;updateEdge()}}
function back(){if(!panel.value)return false;dismiss();return true}
function resume(){if(refresh.value&&active&&!document.hidden&&!panel.value&&Date.now()-lastRead>15000)void load(true)}
onMounted(()=>{backHooks.add(back);resize();window.addEventListener('resize',resize);document.addEventListener('visibilitychange',resume);void load();if(accounts||monitor||pelican)timer=window.setInterval(resume,monitor?60000:20000)})
onBeforeUnmount(()=>{active=false;seq++;cancel?.abort();clearTimeout(debounce);clearInterval(timer);window.removeEventListener('resize',resize);document.removeEventListener('visibilitychange',resume);backHooks.delete(back);dismiss()})
</script>
