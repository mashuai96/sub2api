<template>
  <AppLayout workspace-content>
    <WorkspaceHeading :title="greeting" :description="w('今天想从哪里开始？你的工具与模型都在这里。','Where would you like to start? Your tools and models are all here.')"><span class="date-label">{{ todayLabel }}</span><RouterLink to="/connect" class="btn btn-primary"><Icon name="plus"/>{{ w('接入新工具','Connect a tool') }}</RouterLink></WorkspaceHeading>
    <p v-if="error" class="ws-error" role="alert">{{ w('部分数据加载失败，请重试。','Some data could not be loaded. Please retry.') }} <button class="btn btn-secondary" @click="refreshAll">{{ w('刷新','Refresh') }}</button></p>
    <div class="stats-grid workspace-metrics" :aria-busy="loading">
      <div v-if="!authStore.isSimpleMode" class="stat-card featured"><div class="stat-title">{{ w('可用余额','Available balance') }}</div><div class="stat-value">{{ money(user?.balance) }}</div><div class="stat-note">{{ w('个人账户 · 当前余额','Personal account · Current balance') }}</div></div>
      <div class="stat-card"><div class="stat-title">{{ w('今日消费','Spent today') }}</div><div class="stat-value">{{ money(stats?.today_actual_cost) }}</div><div class="stat-note">{{ w('按已入账用量统计','From recorded usage') }}</div></div>
      <div class="stat-card"><div class="stat-title">{{ w('今日请求','Requests today') }}</div><div class="stat-value">{{ stats?.today_requests?.toLocaleString() ?? '—' }}</div><div class="stat-note">{{ w('累计请求','Total requests') }} {{ stats?.total_requests?.toLocaleString() ?? '—' }}</div></div>
      <div class="stat-card"><div class="stat-title">{{ w('请求完成率','Request completion rate') }}</div><div class="stat-value">—</div><div class="stat-note">{{ w('当前统计未提供完整终态数据','Complete terminal-status statistics are not available') }}</div></div>
    </div>
    <div class="section-heading"><h2>{{ w('快速开始','Quick start') }}</h2><span>{{ w('选择一条最适合你的路径','Choose the path that fits your work') }}</span></div>
    <div class="quick-grid">
      <RouterLink class="quick-card" to="/connect"><span class="quick-icon"><Icon name="terminal" /></span><div><strong>{{ w('接入编程工具','Connect your tools') }}</strong><p>{{ w('Codex、Claude Code，一步配好','Connect Codex and Claude Code') }}</p></div><Icon name="chevronRight"/></RouterLink>
      <RouterLink v-if="plazaEnabled" class="quick-card" to="/model-plaza?embedded=1"><span class="quick-icon"><Icon name="grid" /></span><div><strong>{{ w('找到合适的模型','Find a model') }}</strong><p>{{ w('按任务、能力与价格选择','Choose by task, capability and price') }}</p></div><Icon name="chevronRight"/></RouterLink>
      <RouterLink class="quick-card" to="/playground"><span class="quick-icon"><Icon name="chat" /></span><div><strong>{{ w('直接开始对话','Start a conversation') }}</strong><p>{{ w('打开浏览器，先试一个想法','Try an idea in your browser') }}</p></div><Icon name="chevronRight"/></RouterLink>
    </div>
    <section class="panel onboarding">
      <div class="onboarding-intro"><h3>{{ w('新工具接入 · 三步开始','Connect a tool in three steps') }}</h3><p>{{ w('发送第一条请求，确认实际接入结果。','Send a first request and verify the result.') }}</p></div>
      <div class="onboarding-steps">
        <RouterLink to="/keys" class="onboarding-step" :class="{waiting:!stats?.active_api_keys}"><b><Icon v-if="stats?.active_api_keys" name="check"/><template v-else>1</template></b>{{ stats?.active_api_keys?w('已创建密钥','Key created'):w('创建密钥','Create a key') }}</RouterLink><i class="step-line"/>
        <RouterLink to="/connect" class="onboarding-step waiting"><b>2</b>{{ w('复制客户端配置','Copy client configuration') }}</RouterLink><i class="step-line"/>
        <RouterLink to="/usage" class="onboarding-step pending"><b>3</b>{{ w('验证首次请求','Verify first request') }}</RouterLink>
      </div><RouterLink to="/connect" class="btn text">{{ w('查看接入步骤','Connection steps') }}<Icon name="arrowRight"/></RouterLink>
    </section>
    <WorkspaceOverviewData :trend="trendData" :models="modelStats" :rows="recentUsage" :loading="loadingCharts||loadingUsage" :days="days" :start-date="startDate" :end-date="endDate" @range="setRange" />
    <details class="ws-panel ws-section"><summary class="cursor-pointer font-semibold">{{ w('更多趋势图与日期范围','More charts and date ranges') }}</summary><UserDashboardCharts class="pt-5" v-model:startDate="startDate" v-model:endDate="endDate" v-model:granularity="granularity" :loading="loadingCharts" :trend="trendData" :models="modelStats" @dateRangeChange="loadRange" @granularityChange="loadRange" @refresh="refreshAll" /></details>
    <details class="ws-panel ws-section"><summary class="cursor-pointer font-semibold">{{ w('更多用量统计与账户操作','More usage details and account actions') }}</summary><div v-if="stats" class="space-y-5 pt-5"><UserDashboardStats :stats="stats" :balance="user?.balance || 0" :is-simple="authStore.isSimpleMode" :platform-quotas="platformQuotas"/><UserDashboardQuickActions /></div></details>
  </AppLayout>
</template>
<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import AppLayout from '@/components/layout/AppLayout.vue'
import WorkspaceHeading from '@/components/workspace/WorkspaceHeading.vue'
import Icon from '@/components/icons/Icon.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'
import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import WorkspaceOverviewData from '@/components/workspace/WorkspaceOverviewData.vue'
import UserDashboardQuickActions from '@/components/user/dashboard/UserDashboardQuickActions.vue'
import type { UsageLog, TrendDataPoint, ModelStat, PlatformQuotaItem } from '@/types'
import { getMyPlatformQuotas } from '@/api/user'
import { formatDateLocalInput } from '@/utils/format'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { useWorkspaceLabels } from '@/composables/useWorkspaceLabels'
const {w}=useWorkspaceLabels(),authStore=useAuthStore(),user=computed(()=>authStore.user),plazaEnabled=computed(()=>isFeatureFlagEnabled(FeatureFlags.modelPlaza))
const greeting=computed(()=>w((new Date().getHours()<12?'上午好':new Date().getHours()<18?'下午好':'晚上好')+'，欢迎回来','Welcome back'))
const todayLabel=computed(()=>new Date().toLocaleDateString(w('zh-CN','en-US'),{year:'numeric',month:'long',day:'numeric',weekday:'long'}))
const stats=ref<UserStatsType|null>(null),loading=ref(false),loadingUsage=ref(false),loadingCharts=ref(false),error=ref(false),trendData=ref<TrendDataPoint[]>([]),modelStats=ref<ModelStat[]>([]),recentUsage=ref<UsageLog[]>([]),platformQuotas=ref<PlatformQuotaItem[]|null>(null)
const startDate=ref(formatDateLocalInput(new Date(Date.now()-6*86400000))),endDate=ref(formatDateLocalInput(new Date())),granularity=ref('day')
let disposed=false,rangeRequest=0,refreshRequest=0
const days=ref(7)
function setRange(value:number){days.value=value;startDate.value=formatDateLocalInput(new Date(Date.now()-(value-1)*86400000));endDate.value=formatDateLocalInput(new Date());void loadRange()}
const money=(value:number|undefined)=>value==null?'—':'$'+value.toLocaleString(undefined,{minimumFractionDigits:2,maximumFractionDigits:4})
async function loadRange(){const id=++rangeRequest;loadingCharts.value=true;loadingUsage.value=true;try{const [trend,models,usage]=await Promise.all([usageAPI.getDashboardTrend({start_date:startDate.value,end_date:endDate.value,granularity:granularity.value as 'day'|'hour'}),usageAPI.getDashboardModels({start_date:startDate.value,end_date:endDate.value}),usageAPI.getByDateRange(startDate.value,endDate.value)]);if(disposed||id!==rangeRequest)return;trendData.value=trend.trend||[];modelStats.value=models.models||[];recentUsage.value=usage.items.slice(0,5)}catch{if(!disposed&&id===rangeRequest)error.value=true}finally{if(!disposed&&id===rangeRequest){loadingCharts.value=false;loadingUsage.value=false}}}
async function refreshAll(){const id=++refreshRequest;loading.value=true;error.value=false;void loadRange();const results=await Promise.allSettled([authStore.refreshUser(),usageAPI.getDashboardStats(),getMyPlatformQuotas()]);if(disposed||id!==refreshRequest)return;if(results[1].status==='fulfilled')stats.value=results[1].value;if(results[2].status==='fulfilled')platformQuotas.value=results[2].value.platform_quotas??[];if(results.some(r=>r.status==='rejected'))error.value=true;loading.value=false}
onMounted(refreshAll);onBeforeUnmount(()=>{disposed=true;rangeRequest++;refreshRequest++})
</script>
