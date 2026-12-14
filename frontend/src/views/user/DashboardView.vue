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
    <details class="ws-panel ws-section"><summary class="cursor-pointer font-semibold">{{ w('更多趋势图与日期范围','More charts and date ranges') }}</summary><UserDashboardCharts class="pt-5" v-model:startDate="startDate" v-model:endDate="endDate" v-model:granularity="granularity" :loading="loadingCharts" :trend="trendData" :models="modelStats" @refresh="refreshAll" /></details>
    <details class="ws-panel ws-section"><summary class="cursor-pointer font-semibold">{{ w('更多用量统计与账户操作','More usage details and account actions') }}</summary><div v-if="stats" class="space-y-5 pt-5"><UserDashboardStats :stats="stats" :balance="user?.balance || 0" :is-simple="authStore.isSimpleMode" :platform-quotas="platformQuotas"/><UserDashboardQuickActions :has-yesterday-rank="yesterdayRanks.length > 0" :rank-expanded="rankExpanded" @toggle-yesterday-rank="rankExpanded = !rankExpanded" />
      <section v-if="yesterdayRanks.length" v-show="rankExpanded" id="dashboard-yesterday-rank" :aria-label="t('usageDiscount.viewYesterday')" class="space-y-2">
        <PrivateUsageRankStrip v-for="rank in yesterdayRanks" :key="`${rank.group_id}:${rank.day}`" :snapshot="rank" />
      </section></div></details>
  </AppLayout>
</template>
<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { usageAPI } from '@/api/usage'
import AppLayout from '@/components/layout/AppLayout.vue'
import PrivateUsageRankStrip from '@/components/user/dashboard/PrivateUsageRankStrip.vue'
import { useI18n } from 'vue-i18n'
import WorkspaceHeading from '@/components/workspace/WorkspaceHeading.vue'
import Icon from '@/components/icons/Icon.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'
import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import WorkspaceOverviewData from '@/components/workspace/WorkspaceOverviewData.vue'
import UserDashboardQuickActions from '@/components/user/dashboard/UserDashboardQuickActions.vue'
import { useCustomerSummary } from '@/composables/useCustomerSummary'
import { useDashboardRequest } from '@/composables/useDashboardRequest'
import { getMyPlatformQuotas } from '@/api/user'
import { formatDateLocalInput } from '@/utils/format'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { useWorkspaceLabels } from '@/composables/useWorkspaceLabels'
const {w}=useWorkspaceLabels(),authStore=useAuthStore(),user=computed(()=>authStore.user),plazaEnabled=computed(()=>isFeatureFlagEnabled(FeatureFlags.modelPlaza))
const greeting=computed(()=>w((new Date().getHours()<12?'上午好':new Date().getHours()<18?'下午好':'晚上好')+'，欢迎回来','Welcome back'))
const todayLabel=computed(()=>new Date().toLocaleDateString(w('zh-CN','en-US'),{year:'numeric',month:'long',day:'numeric',weekday:'long'}))
const {stats,loading,error:summaryError,refresh}=useCustomerSummary()
const { t } = useI18n()
const rankExpanded = ref(false)
const yesterdayRanks = computed(() => (stats.value?.usage_discount_ranks ?? []).filter(rank => Number.isSafeInteger(rank.rank) && rank.rank > 0))
watch(() => user.value?.id, () => { rankExpanded.value = false }, { flush: 'sync' })
const startDate=ref(formatDateLocalInput(new Date(Date.now()-6*86400000))),endDate=ref(formatDateLocalInput(new Date())),granularity=ref('day')
const days=ref(7)
const chartRequest=useDashboardRequest(async(signal)=>{
  const params={start_date:startDate.value,end_date:endDate.value}
  const [trend,models]=await Promise.all([
    usageAPI.getDashboardTrend({...params,granularity:granularity.value==='hour'?'hour':'day'},{signal}),
    usageAPI.getDashboardModels(params,{signal})
  ])
  return {trend:trend.trend??[],models:models.models??[]}
})
const recentRequest=useDashboardRequest(async(signal)=>(await usageAPI.query({start_date:startDate.value,end_date:endDate.value,page:1,page_size:5,sort_by:'created_at',sort_order:'desc'},{signal})).items??[])
const quotaRequest=useDashboardRequest(async()=>(await getMyPlatformQuotas()).platform_quotas??[])
const {loading:loadingCharts}=chartRequest,{loading:loadingUsage}=recentRequest
const trendData=computed(()=>chartRequest.data.value?.trend??[]),modelStats=computed(()=>chartRequest.data.value?.models??[]),recentUsage=computed(()=>recentRequest.data.value??[]),platformQuotas=computed(()=>quotaRequest.data.value)
const error=computed(()=>summaryError.value||chartRequest.error.value||recentRequest.error.value||quotaRequest.error.value)
const money=(value:number|undefined)=>value==null?'—':'$'+value.toLocaleString(undefined,{minimumFractionDigits:2,maximumFractionDigits:4})
function setRange(value:number){days.value=value;startDate.value=formatDateLocalInput(new Date(Date.now()-(value-1)*86400000));endDate.value=formatDateLocalInput(new Date())}
function loadRange(){if(!authStore.isAuthenticated)return;void chartRequest.load(true);void recentRequest.load(true)}
function refreshAll(){void refresh(true);void authStore.refreshUser().catch(()=>{});void chartRequest.load();void recentRequest.load();void quotaRequest.load()}
watch([startDate,endDate],loadRange)
watch(granularity,()=>{if(authStore.isAuthenticated)void chartRequest.load(true)})
watch([()=>user.value?.id,()=>authStore.isAuthenticated],()=>{
  chartRequest.reset();recentRequest.reset();quotaRequest.reset()
  if(!authStore.isAuthenticated)return
  void refresh();void chartRequest.load();void recentRequest.load();void quotaRequest.load()
},{immediate:true,flush:'sync'})
</script>
