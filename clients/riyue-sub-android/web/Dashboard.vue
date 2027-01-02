<template>
  <MobileLayout>
    <div class="dashboard">
      <div class="page-line"><h1>仪表盘</h1><div class="page-actions"><span class="as-of" v-if="stamp">{{stamp}} 更新</span><button class="tool-icon" aria-label="刷新数据" :disabled="busy" @click="load" v-html="icon('refresh')"/></div></div>
      <div v-if="message" role="alert" class="notice">{{message}}<button class="ml-auto" @click="load">重试</button></div>
      <div v-if="!stats&&busy" class="loading-panel">正在读取站点数据…</div>
      <template v-if="stats">
        <section class="surface overview" aria-label="今日概览">
          <div class="metric-grid">
            <button v-for="m in metrics" :key="m[2]" class="stat" @click="go(m[5])">
              <span :class="'stat-icon tone-'+m[1]" v-html="icon(m[0])"/>
              <span class="stat-info"><span>{{m[2]}}</span><strong>{{m[3]}}<small>{{m[4]}}</small></strong></span>
            </button>
          </div>
          <div class="stats-line"><button @click="go('/admin/accounts')"><i/>正常账号 <b>{{number(stats.normal_accounts)}}</b></button><span>账号并发 <b>{{number(slots)}}</b></span><span>吞吐 <b>{{short(stats.tpm)}}</b> TPM</span></div>
        </section>
        <div class="surface cost-line">
          <button @click="go('/admin/usage')"><span>今日实际扣费</span><b>{{money(stats.today_actual_cost)}}</b></button>
          <button @click="go('/admin/usage?cost=account')"><span>账号成本</span><b>{{money(stats.today_account_cost)}}</b></button>
          <button @click="go('/admin/orders')"><span>今日收款</span><b>{{revenue}}</b></button>
        </div>
      </template>
      <div class="chart-period"><h2>用量分析</h2><div class="mini-tabs"><button v-for="d in [1,7,30]" :key="d" :aria-pressed="period===d" :disabled="busy" @click="setPeriod(d)">{{d===1?'今日':'近 '+d+' 天'}}</button></div></div>
      <div class="chart-grid">
        <section class="surface chart-panel distribution">
          <div class="panel-head"><h2>{{rank?'用户消费排行':'模型分布'}}</h2><div class="mini-tabs"><button :aria-pressed="!rank" @click="rank=false">模型分布</button><button :aria-pressed="rank" @click="rank=true">消费排行</button></div></div>
          <div class="model-stats" v-if="distribution.length">
            <div class="donut" role="img" :aria-label="rank?'用户消费排行':'模型请求分布'">
              <svg viewBox="0 0 128 128"><circle v-for="entry in distribution" :key="entry.key" cx="64" cy="64" r="54" pathLength="100" fill="none" :stroke="entry.color" stroke-width="13" :stroke-dasharray="Math.max(entry.share-.65,0)+' 100'" :stroke-dashoffset="-entry.offset" transform="rotate(-90 64 64)"/></svg>
              <div><b>{{rank?money(total):short(total)}}</b><span>{{rank?'区间消费':'请求总数'}}</span></div>
            </div>
            <table class="legend-table"><thead><tr><th>{{rank?'用户':'模型'}}</th><th>{{rank?'金额':'请求数'}}</th><th>占比</th></tr></thead>
              <tbody><tr v-for="m in distribution" :key="m.key"><td><button :disabled="!m.target" @click="go(m.target)"><i :style="{background:m.color}"/><span>{{m.label}}</span></button></td><td>{{rank?money(m.value):short(m.value)}}</td><td>{{m.share.toFixed(1)}}%</td></tr></tbody>
            </table>
          </div>
          <p v-else class="empty">{{busy?'加载中…':rank&&rankError?'排行不可用':'暂无数据'}}</p>
        </section>
        <section class="surface chart-panel trend-panel"><div class="panel-head"><h2>{{tokens?'Token 使用趋势':'请求量趋势'}}</h2><div class="mini-tabs"><button :aria-pressed="tokens" @click="tokens=true">Token</button><button :aria-pressed="!tokens" @click="tokens=false">请求</button></div></div>
          <div v-if="trend.length" class="h-48"><Line :data="chart" :options="chartOptions"/></div><p v-else class="empty">{{busy?'加载中…':'暂无数据'}}</p>
        </section>
      </div>
      <section class="surface recent-panel">
        <div class="panel-head"><h2>最近使用</h2><button class="link-chevron" @click="go('/admin/usage')">使用记录 →</button></div>
        <div class="recent-scroll" v-if="recent.length"><table><thead><tr><th>时间</th><th>模型</th><th>实际扣费</th><th>耗时</th></tr></thead><tbody>
          <tr v-for="r in recent" :key="r.id" @click="go('/admin/usage?request_id='+encodeURIComponent(r.request_id))"><td>{{new Date(r.created_at).toLocaleTimeString('zh-CN',{hour12:false})}}</td><td>{{r.model}}</td><td>{{money(r.actual_cost,4)}}</td><td>{{time(r.duration_ms)}}</td></tr>
        </tbody></table></div><p class="subtle" v-else>{{recentError?'使用记录加载失败':'暂无记录'}}</p>
      </section>
      <section class="surface watch-list"><div class="panel-head"><h2>快捷操作</h2></div>
        <button v-for="m in quick" :key="m.path" @click="go(m.path)"><i v-html="icon(m.icon)"/>{{m.title}}<span>查看 →</span></button>
      </section>
    </div>
  </MobileLayout>
</template>
<script setup lang="ts">
import {computed,ref,onMounted,onUnmounted} from 'vue'
import {Line} from 'vue-chartjs'
import {Chart as ChartJS, CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Filler} from 'chart.js'
import {useRouter} from 'vue-router'
import {getSnapshotV2,getUserSpendingRanking} from '@/api/admin/dashboard'
import {getConcurrencySummary} from '@/api/admin/accounts'
import {adminPaymentAPI} from '@/api/admin/payment'
import {list} from '@/api/admin/usage'
import type {DashboardStats,ModelStat,TrendDataPoint,UserSpendingRankingItem,AdminUsageLog} from '@/types'
import MobileLayout from '@/components/layout/AppLayout.vue'
import {number,money,time,short,dates,failure} from './format'
import {mainMenu} from './menu'
import {icon,refresh} from './preferences'
import {useSiteColorMode} from '@/composables/useSiteTheme'
ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Filler)
const router=useRouter(), {isDark}=useSiteColorMode(),quick=[mainMenu[3],mainMenu[5],mainMenu[6]]
const stats=ref<DashboardStats>(),slots=ref<number>(),revenue=ref('—'),stamp=ref('')
const models=ref<ModelStat[]>([]),trend=ref<TrendDataPoint[]>([]),ranking=ref<UserSpendingRankingItem[]>([]),recent=ref<AdminUsageLog[]>([])
const rank=ref(false),rankError=ref(false),recentError=ref(false),tokens=ref(true),busy=ref(false),period=ref(1),message=ref('')
const go=(target:string)=>{if(target)void router.push(target)}
const metrics=computed(()=>{
  const s=stats.value!
  return [['key','blue','API 密钥',short(s.total_api_keys),'个','/admin/users'],['accounts','purple','服务账号',short(s.total_accounts),'个','/admin/accounts'],
  ['usage','green','今日请求',short(s.today_requests),'次','/admin/usage'],['userPlus','teal','用户总数',short(s.total_users),'人','/admin/users'],
  ['cube','amber','今日 Token',short(s.today_tokens),'','/admin/usage'],['database','indigo','累计 Token',short(s.total_tokens),'','/admin/usage?full=1'],
  ['bolt','violet','近 5 分钟',short(s.rpm),'RPM','/monitor'],['clock','rose','平均响应',time(s.average_duration_ms),'','/admin/usage']]
})
const entries=computed(()=>{
  const query='&days='+period.value
  const items=rank.value?ranking.value.map(m=>({label:m.username||m.email||'#'+m.user_id,value:m.actual_cost,target:'/admin/usage?user_id='+m.user_id+query})):models.value.map(m=>({label:m.model,value:m.requests,target:'/admin/usage?model='+encodeURIComponent(m.model)+query}))
  return items.filter(m=>m.value>0).sort((a,b)=>b.value-a.value)
})
const total=computed(()=>entries.value.reduce((s,m)=>s+m.value,0))
const distribution=computed(()=>{
  const items=entries.value.slice(0,4)
  if(entries.value.length>4)items.push({label:'其他',value:entries.value.slice(4).reduce((v,m)=>v+m.value,0),target:''})
  let offset=0
  return items.map((m,key)=>{const share=m.value/total.value*100;offset+=share;return {...m,key,share,offset:offset-share,color:['#14b8a6','#3b82f6','#8b5cf6','#f59e0b','#94a3b8'][key]}})
})
const chart=computed(()=>({labels:trend.value.map(t=>t.date),datasets:[{data:trend.value.map(t=>tokens.value?t.total_tokens:t.requests),label:tokens.value?'Token':'请求数',borderColor:'#0dafa1',backgroundColor:'#0dafa11f',fill:true,tension:.28,pointRadius:2,borderWidth:2}]}))
const chartOptions=computed(()=>({responsive:true,maintainAspectRatio:false,animation:false as const,interaction:{intersect:false,mode:'index' as const},plugins:{legend:{display:false}},scales:{x:{grid:{display:false},ticks:{color:isDark.value?'#cbd5e1':'#64748b',maxTicksLimit:4,maxRotation:0}},y:{beginAtZero:true,ticks:{maxTicksLimit:5,callback:(n:string|number)=>short(Number(n))}}}}))
let timer:number,live=true,slotBusy=false
function setPeriod(days:number){if(busy.value||period.value===days)return;period.value=days;models.value=[];trend.value=[];ranking.value=[];void load()}
async function pollSlots(){
  if(slotBusy||!live||document.hidden)return
  slotBusy=true
  try{slots.value=(await getConcurrencySummary()).current_concurrency}catch{slots.value=undefined}finally{slotBusy=false}
}
async function load(){
  if(busy.value)return
  busy.value=true;message.value='';recentError.value=false;rankError.value=false
  const range=dates(period.value)
  void pollSlots()
  const extra=Promise.allSettled([
    getUserSpendingRanking({...range,limit:30}).then(v=>ranking.value=v.ranking||[]).catch(()=>{rankError.value=true;ranking.value=[]}),
    adminPaymentAPI.getDashboard(1).then(({data})=>{revenue.value=Object.entries(data.today_amount||{}).map(([currency,value])=>new Intl.NumberFormat('zh-CN',{style:'currency',currency}).format(value)).join(' / ')||'—'}).catch(()=>revenue.value='—'),
    list({page:1,page_size:5,exact_total:false,sort_by:'created_at',sort_order:'desc'}).then(v=>recent.value=v.items||[]).catch(()=>{recentError.value=true;recent.value=[]})
  ])
  try{
    const v=await getSnapshotV2({...range,granularity:period.value===1?'hour':'day',include_stats:true,include_trend:true,include_model_stats:true,include_group_stats:false,include_users_trend:false})
    if(!v.stats)throw Error('stats')
    stats.value=v.stats;models.value=v.models||[];trend.value=v.trend||[]
    stamp.value=new Date(v.generated_at||Date.now()).toLocaleTimeString('zh-CN',{hour12:false})
    if(v.stats.stats_stale)message.value='当前统计有延迟'
  }catch(e){message.value=failure(e)+(stats.value?'，保留上次数据':'')}
  finally{await extra;busy.value=false}
}
function resume(){if(!document.hidden&&refresh.value)void load()}
onMounted(()=>{void load();let tick=0;timer=window.setInterval(()=>{if(refresh.value&&!document.hidden&&live&&!busy.value){if(++tick%6===0)void load();else void pollSlots()}},15000);document.addEventListener('visibilitychange',resume)})
onUnmounted(()=>{live=false;clearInterval(timer);document.removeEventListener('visibilitychange',resume)})
</script>
