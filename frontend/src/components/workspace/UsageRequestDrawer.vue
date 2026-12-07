<template>
  <BaseDialog :show="!!record" :title="w('请求详情','Request details')" placement="right" width="normal" @close="$emit('close')">
    <div v-if="record" class="workspace-surface">
      <h2 class="font-semibold break-all">{{ record.model }}</h2><p class="ws-small">{{ formatDateTime(record.created_at) }}</p>
      <dl class="ws-dl"><div><dt>Request ID</dt><dd>{{ record.request_id || '—' }}</dd></div><div><dt>API Key</dt><dd>{{ record.api_key?.name || '#' + record.api_key_id }}</dd></div><div><dt>{{ w('分组','Group') }}</dt><dd>{{ record.group?.name || '—' }}</dd></div><div><dt>{{ w('服务档位','Service tier') }}</dt><dd>{{ record.service_tier || w('未记录','Not recorded') }}</dd></div><div><dt>{{ w('入站接口','Inbound endpoint') }}</dt><dd>{{ record.inbound_endpoint || '—' }}</dd></div><div v-if="cacheVisible"><dt>{{ w('缓存读取比例','Cache read ratio') }}</dt><dd>{{ formatUsageCacheRate(record) || '—' }}</dd></div></dl>
      <div class="ws-panel"><div class="ws-line"><span>{{ w('实际扣费','Recorded charge') }}</span><strong class="text-2xl">{{ money(record.actual_cost) }}</strong></div></div>
      <h3 class="mt-6 font-semibold">{{ w('费用明细','Cost breakdown') }}</h3>
      <p v-if="unknown" class="ws-note">{{ w('这条历史记录缺少可验证的客户费用拆分，保留实际扣费，不推算单价。','This record lacks a verifiable customer breakdown. The recorded charge is preserved without estimating prices.') }}</p>
      <template v-else>
        <div v-for="line in lines" :key="line.key" class="ws-fee"><div>{{ line.label }}<small v-if="line.tokens!=null" class="block ws-small">{{ line.tokens.toLocaleString() }} tokens</small></div><b>{{ money(line.cost) }}</b></div>
        <div class="ws-fee"><span>{{ w('基础费用','Recorded base cost') }}</span><b>{{ money(snapshot?.total_cost ?? record.total_cost) }}</b></div>
        <div class="ws-fee"><span>{{ w('记录倍率','Recorded multiplier') }}</span><b>× {{ snapshot?.multiplier ?? record.rate_multiplier }}</b></div>
        <div v-if="snapshot?.image_minimum_charge_adjustment" class="ws-fee"><span>{{ w('图片最低收费补差','Image minimum adjustment') }}</span><b>{{ money(snapshot.image_minimum_charge_adjustment) }}</b></div>
        <div v-if="snapshot?.probe_penalty?.adjustment" class="ws-fee"><span>{{ w('记录中的最低收费补差','Recorded minimum adjustment') }}</span><b>{{ money(snapshot.probe_penalty.adjustment) }}</b></div>
      </template>
      <p class="ws-note">{{ w('费用来自当时的记录，不使用当前价格重算。缓存输入与未缓存输入分别统计；图片和附加费用以原记录为准。','Costs come from the original record, not current prices. Cached and uncached input are separate; image and additional charges follow the original record.') }}</p>
      <h3 class="mt-6 font-semibold">{{ w('请求计时','Request timing') }}</h3><dl class="ws-dl"><div><dt>{{ w('首个 Token','First token') }}</dt><dd>{{ time(record.first_token_ms) }}</dd></div><div><dt>{{ w('总耗时','Duration') }}</dt><dd>{{ time(record.duration_ms) }}</dd></div><div><dt>{{ w('可见文本首次输出','First visible text') }}</dt><dd>{{ time(record.content_timing?.visible_text_first_ms) }}</dd></div><div><dt>{{ w('排队','Queue') }}</dt><dd>{{ time(record.queue_wait_ms) }}</dd></div></dl>
      <p class="ws-small">{{ w('用量入账与服务端输出不等同于客户端确认收到；未知时间保持为空。','Recorded usage and server output do not prove client receipt. Unknown timings remain empty.') }}</p>
    </div>
    <template #footer><button class="btn btn-secondary" @click="copySummary">{{ w('复制脱敏摘要','Copy redacted summary') }}</button><RouterLink v-if="supportEnabled" to="/support-tickets" class="btn btn-primary" @click="$emit('close')">{{ w('前往工单','Open support') }}</RouterLink></template>
  </BaseDialog>
</template>
<script setup lang="ts">
import {computed} from 'vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import {useWorkspaceLabels} from '@/composables/useWorkspaceLabels'
import {useClipboard} from '@/composables/useClipboard'
import {useAppStore} from '@/stores/app'
import {useAuthStore} from '@/stores/auth'
import {formatDateTime} from '@/utils/format'
import {textInputTokens,textOutputTokens} from '@/utils/imageUsage'
import {customerCostSnapshot,customerCostsUnknown} from '@/utils/customerCostDetails'
import {formatUsageCacheRate,showUsageCacheRate} from '@/utils/usageCacheRate'
import {FeatureFlags,isFeatureFlagEnabled} from '@/utils/featureFlags'
import type {UsageLog} from '@/types'
const props=defineProps<{record:UsageLog|null}>();defineEmits<{(e:'close'):void}>()
const {w}=useWorkspaceLabels(),{copyToClipboard}=useClipboard(),app=useAppStore(),auth=useAuthStore()
const snapshot=computed(()=>customerCostSnapshot(props.record)),unknown=computed(()=>customerCostsUnknown(props.record)),cacheVisible=computed(()=>showUsageCacheRate(app.cachedPublicSettings,'user')),supportEnabled=computed(()=>!auth.isAdmin&&isFeatureFlagEnabled(FeatureFlags.supportTickets))
const money=(n:number|null|undefined)=>typeof n==='number'&&Number.isFinite(n)?'$'+n.toFixed(8):'—'
const time=(n:number|null|undefined)=>typeof n==='number'&&Number.isFinite(n)?(n/1000).toFixed(3)+'s':'—'
const lines=computed(()=>{const r=props.record;if(!r)return[];const c=snapshot.value||r;return [
  {key:'input',label:w('文字输入费用','Text input cost'),tokens:textInputTokens(r),cost:c.input_cost},
  {key:'cacheRead',label:w('缓存读取','Cache read'),tokens:r.cache_read_tokens,cost:c.cache_read_cost},
  {key:'cacheWrite',label:w('缓存写入','Cache write'),tokens:r.cache_creation_tokens,cost:c.cache_creation_cost},
  {key:'output',label:w('文字输出费用','Text output cost'),tokens:textOutputTokens(r),cost:c.output_cost},
  {key:'imageInput',label:w('图片输入费用','Image input cost'),tokens:r.image_input_tokens,cost:c.image_input_cost},
  {key:'imageOutput',label:w('图片输出费用','Image output cost'),tokens:r.image_output_tokens,cost:c.image_output_cost},
].filter(l=>l.cost>0||l.tokens>0)})
function copySummary(){const r=props.record;if(r)void copyToClipboard(['Request ID: '+r.request_id,'Time: '+r.created_at,'Model: '+r.model,'Charge: '+money(r.actual_cost),'Duration: '+time(r.duration_ms)].join('\n'))}
</script>
