<template>
  <div>
    <div class="overview-lower">
      <section class="panel workspace-trend">
        <div class="panel-head">
          <div><h2>{{ w('消费趋势','Spending trend') }}</h2><p>{{ w('查看你的使用节奏','Understand your usage over time') }}</p></div>
          <div class="segmented">
            <button :class="{selected:days===7}" @click="$emit('range',7)">{{ w('近7天','7 days') }}</button>
            <button :class="{selected:days===30}" @click="$emit('range',30)">{{ w('近30天','30 days') }}</button>
          </div>
        </div>
        <div class="chart-summary"><b>{{ loading?'—':money(total) }}</b><span>{{ w('当前区间消费','Spending in this period') }}</span></div>
        <div v-if="loading" class="ws-chart-empty">{{ w('正在读取…','Loading…') }}</div>
        <div v-else-if="trend.length" class="chart">
          <div class="workspace-chart-plot">
            <div class="workspace-chart-scale"><span v-for="fraction in [1,2/3,1/3,0]" :key="fraction">{{ money(ceiling*fraction) }}</span></div>
            <svg viewBox="-2 -6 564 162" preserveAspectRatio="none" role="img" :aria-label="w('区间消费趋势','Spending by date')">
              <line v-for="y in [0,50,100,150]" :key="y" x1="0" x2="560" :y1="y" :y2="y" class="workspace-grid" vector-effect="non-scaling-stroke"/>
              <path :d="area" class="area"/>
              <path :d="curve" class="line" vector-effect="non-scaling-stroke"/>
              <ellipse v-if="coordinates.length" :cx="coordinates[coordinates.length-1][0]" :cy="coordinates[coordinates.length-1][1]" rx="3.5" ry="3" fill="var(--panel)" stroke="#6280ed" stroke-width="1.8" vector-effect="non-scaling-stroke"/>
            </svg>
          </div>
          <div class="workspace-chart-dates"><span v-for="(point,index) in dateLabels" :key="index">{{ point.date.slice(5).replace('-','/') }}</span></div>
        </div>
        <div v-else class="ws-chart-empty">{{ w('暂无用量记录','No usage in this period') }}</div>
        <div class="legend"><span><i/>{{ w('实际消费','Actual spending') }}</span><span>{{ w('根据结算记录显示','From recorded charges') }} · {{ startDate }} — {{ endDate }}</span></div>
      </section>
      <section class="panel">
        <div class="panel-head"><div><h2>{{ w('常用模型','Models in use') }}</h2><p>{{ w('当前区间消费占比','Share of spending in this period') }}</p></div><RouterLink to="/usage" class="btn text">{{ w('全部','All') }}<Icon name="chevronRight"/></RouterLink></div>
        <div class="model-breakdown">
          <div v-for="(item,index) in ranked" :key="item.model" class="model-breakdown-row"><div><span>{{ item.model }}</span><b :title="money(item.actual_cost)">{{ share(item.actual_cost) }}%</b></div><div class="progress-track"><span :style="{width:share(item.actual_cost)+'%',background:['#6b82e9','#b69ada','#78b9af'][index%3]}"/></div></div>
          <p v-if="!ranked.length" class="ws-chart-empty">{{ loading?w('正在读取…','Loading…'):w('暂无模型用量','No model usage yet') }}</p>
          <div class="info-box"><Icon name="infoCircle"/><span>{{ w('不确定选哪个？从具体用途开始，比只看模型名称更容易。','Start with your task when choosing a model.') }}</span></div>
        </div>
      </section>
    </div>
    <section class="ws-panel ws-section"><div class="ws-line mb-5"><h2>{{ w('最近请求','Recent requests') }}</h2><RouterLink to="/usage" class="ws-small">{{ w('查看全部','View all') }} →</RouterLink></div><div class="overflow-auto"><table class="ws-recent-table"><thead><tr><th>{{ w('时间','Time') }}</th><th>{{ w('模型 / 分组','Model / group') }}</th><th>API Key</th><th>{{ w('实际扣费','Charge') }}</th><th>{{ w('耗时','Duration') }}</th><th /></tr></thead><tbody><tr v-for="row in rows" :key="row.id"><td>{{ formatDateTime(row.created_at) }}</td><td><strong>{{ row.model }}</strong><small>{{ row.group?.name||'—' }}</small></td><td>{{ row.api_key?.name||'—' }}</td><td>{{ money(row.actual_cost) }}</td><td>{{ row.duration_ms==null?'—':(row.duration_ms/1000).toFixed(2)+'s' }}</td><td><button class="btn btn-secondary btn-sm" @click="detail=row">{{ w('详情','Details') }}</button></td></tr></tbody></table><p v-if="!rows.length" class="ws-chart-empty">{{ loading?w('正在读取…','Loading…'):w('暂无请求','No requests yet') }}</p></div></section>
    <UsageRequestDrawer :record="detail" @close="detail=null"/>
  </div>
</template>
<script setup lang="ts">
import {computed,ref} from 'vue'
import type {TrendDataPoint,ModelStat,UsageLog} from '@/types'
import {useWorkspaceLabels} from '@/composables/useWorkspaceLabels'
import {formatDateTime} from '@/utils/format'
import Icon from '@/components/icons/Icon.vue'
import UsageRequestDrawer from './UsageRequestDrawer.vue'
const props=defineProps<{trend:TrendDataPoint[];models:ModelStat[];rows:UsageLog[];loading:boolean;days:number;startDate:string;endDate:string}>()
defineEmits<{(e:'range',days:number):void}>()
const {w}=useWorkspaceLabels(),detail=ref<UsageLog|null>(null)
const money=(n:number)=>'$'+n.toLocaleString(undefined,{minimumFractionDigits:2,maximumFractionDigits:4})
const total=computed(()=>props.trend.reduce((n,r)=>n+(Number(r.actual_cost)||0),0))
const ceiling=computed(()=>Math.max(1,...props.trend.map(r=>Math.ceil(Number(r.actual_cost)||0))))
const coordinates=computed(()=>props.trend.map((r,i)=>[(props.trend.length>1?i/(props.trend.length-1):.5)*560,150-Math.max(0,Number(r.actual_cost)||0)/ceiling.value*150]))
// Control points stay between the recorded endpoints: no invented extrema.
const curve=computed(()=>coordinates.value.map(([x,y],i)=>{if(!i)return 'M'+x+','+y;const [px,py]=coordinates.value[i-1],mid=(px+x)/2;return 'C'+mid+','+py+' '+mid+','+y+' '+x+','+y}).join(' '))
const area=computed(()=>coordinates.value.length?curve.value+' L'+coordinates.value[coordinates.value.length-1][0]+',150 L'+coordinates.value[0][0]+',150 Z':'')
const dateLabels=computed(()=>props.trend.filter((_,i)=>props.trend.length<=7||i===0||i===props.trend.length-1||i%Math.ceil(props.trend.length/6)===0))
const ranked=computed(()=>[...props.models].sort((a,b)=>b.actual_cost-a.actual_cost).slice(0,4)),modelTotal=computed(()=>props.models.reduce((n,r)=>n+(Number(r.actual_cost)||0),0))
const share=(amount:number)=>modelTotal.value>0?Math.round(amount/modelTotal.value*100):0
</script>
