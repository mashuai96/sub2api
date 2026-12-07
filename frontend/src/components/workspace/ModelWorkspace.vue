<template>
  <section class="workspace-surface">
    <div class="ws-actions"><button v-for="item in kinds" :key="item.id" class="ws-chip" :class="{active:kind===item.id}" @click="kind=item.id;page=1">{{ item.label }}</button></div>
    <p class="ws-small ws-section">{{ w('按已配置的计费类型分类；协议、上下文和工具能力以分组说明为准。','Categories follow configured billing type. Check the group description for protocol, context and tool support.') }}</p>
    <div v-if="isAuthenticated" class="ws-line ws-section"><button class="btn btn-secondary" @click="showKey=!showKey">{{ showKey?w('收起 Key 筛选','Hide key filter'):w('按我的 Key 筛选','Filter by my key') }}</button><label class="ws-small"><input v-model="keyOnly" type="checkbox" :disabled="!selectedKey || checking || !!keyError"> {{ w('仅显示当前 Key 可见','Only visible to this key') }}</label></div>
    <WorkspaceKeyPicker v-if="showKey" v-model="selectedKey" />
    <p v-if="checking" class="ws-small">{{ w('读取当前 Key 模型目录…','Reading key model catalog…') }}</p><p v-if="keyError" class="ws-error" role="alert">{{ keyError }}</p>
    <div class="ws-grid">
      <article v-for="entry in visible" :key="entry.id" class="ws-panel ws-model">
        <div class="ws-line"><span class="ws-badge">{{ entry.group.platform }}</span><span class="ws-small">{{ modeName(entry.model) }}</span></div>
        <h3>{{ entry.model.name }}</h3><p class="ws-small">{{ entry.group.name }}</p><p v-if="entry.group.description" class="ws-small">{{ entry.group.description }}</p>
        <div v-if="entry.model.pricing?.billing_mode==='token'" class="ws-dl"><div><dt>{{ w('基础输入 / 1M tokens','Base input / 1M tokens') }}</dt><dd>{{ price(entry,'input_price') }}</dd></div><div><dt>{{ w('基础输出 / 1M tokens','Base output / 1M tokens') }}</dt><dd>{{ price(entry,'output_price') }}</dd></div></div>
        <p v-else class="ws-small">{{ w('查看完整价目中的按张、按次或视频计费规则。','See the full schedule for image, request or video pricing.') }}</p>
        <p class="ws-small">{{ w('基础生效倍率','Base effective multiplier') }} × {{ entry.group.user_rate_multiplier??entry.group.rate_multiplier }} · {{ w('分时及阶梯见完整价目','See full schedule for time and tier adjustments') }}</p>
        <div class="ws-actions"><label class="ws-small"><input type="checkbox" :checked="chosen.includes(entry.id)" @change="toggle(entry.id)"> {{ w('对比','Compare') }}</label><button class="btn btn-secondary" @click="detail=entry">{{ w('完整价格','Full pricing') }}</button><RouterLink v-if="isAuthenticated" class="btn btn-primary" :to="{path:'/connect',query:{model:entry.model.name,...(selectedKey?{key:selectedKey.id}:{})}}">{{ w('接入','Connect') }}</RouterLink></div>
      </article>
    </div>
    <p v-if="!filtered.length" class="ws-note">{{ w('没有匹配的模型，试试其他分类或筛选。','No matching models. Try another category or filter.') }}</p>
    <div v-if="filtered.length>24" class="ws-line ws-section"><button class="btn btn-secondary" :disabled="page<=1" @click="page--">←</button><span class="ws-small">{{ page }} / {{ Math.ceil(filtered.length/24) }} · {{ filtered.length }} {{ w('个模型','models') }}</span><button class="btn btn-secondary" :disabled="page*24>=filtered.length" @click="page++">→</button></div>
    <div v-if="chosen.length" class="ws-comparison"><span>{{ w('已选模型','Selected models') }} {{ chosen.length }} / 3</span><div class="ws-actions"><button class="btn btn-secondary" @click="chosen=[]">{{ w('清空','Clear') }}</button><button class="btn btn-primary" @click="compareOpen=true">{{ w('对比价格','Compare pricing') }}</button></div></div>
    <BaseDialog :show="!!detail" :title="detail?.model.name||''" width="extra-wide" @close="detail=null"><PlazaGroupSection v-if="detail" :group="{...detail.group,models:[detail.model]}" :price-display="priceDisplay" /></BaseDialog>
    <BaseDialog :show="compareOpen" :title="w('模型对比','Model comparison')" width="extra-wide" @close="compareOpen=false"><div v-for="entry in selected" :key="entry.id" class="mb-6"><h3 class="font-semibold mb-2">{{ entry.model.name }} · {{ entry.group.name }}</h3><PlazaGroupSection :group="{...entry.group,models:[entry.model]}" :price-display="priceDisplay"/></div></BaseDialog>
  </section>
</template>
<script setup lang="ts">
import {computed,onBeforeUnmount,ref,watch} from 'vue'
import type {ApiKey} from '@/types'
import type {PlazaModel,ModelPlazaGroup} from '@/api/modelPlaza'
import {formatPlazaPrice,type PlazaPriceDisplay} from '@/utils/plazaCurrency'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PlazaGroupSection from '@/components/modelPlaza/PlazaGroupSection.vue'
import WorkspaceKeyPicker from './WorkspaceKeyPicker.vue'
import {useWorkspaceLabels} from '@/composables/useWorkspaceLabels'
import {useAuthStore} from '@/stores/auth'
import {useAppStore} from '@/stores/app'
import {listKeyModels} from '@/api/workspaceGateway'
const props=defineProps<{groups:ModelPlazaGroup[];priceDisplay?:PlazaPriceDisplay}>()
type Entry={id:string;group:ModelPlazaGroup;model:PlazaModel}
const {w}=useWorkspaceLabels(),auth=useAuthStore(),app=useAppStore(),isAuthenticated=computed(()=>auth.isAuthenticated)
const kind=ref('all'),page=ref(1),chosen=ref<string[]>([]),detail=ref<Entry|null>(null),compareOpen=ref(false),showKey=ref(false),selectedKey=ref<ApiKey|null>(null),keyOnly=ref(false),keyModels=ref<string[]>([]),checking=ref(false),keyError=ref('')
let controller:AbortController|undefined
const kinds=computed(()=>[{id:'all',label:w('全部','All')},{id:'token',label:w('文本与工具','Text and tools')},{id:'image',label:w('图片','Images')},{id:'video',label:w('视频','Video')},{id:'other',label:w('其他 / 未确认','Other / unknown')}])
const entries=computed<Entry[]>(()=>props.groups.flatMap(group=>group.models.map(model=>({group,model,id:JSON.stringify([group.id,model.name])}))))
function category(m:PlazaModel){return m.video_capabilities?.length||m.pricing?.video_price_rules?.length?'video':['token','image','video'].includes(m.pricing?.billing_mode||'')?m.pricing!.billing_mode:'other'}
function modeName(m:PlazaModel){return kinds.value.find(k=>k.id===category(m))?.label}
const filtered=computed(()=>entries.value.filter(e=>(kind.value==='all'||category(e.model)===kind.value)&&(!keyOnly.value||(!checking.value&&!keyError.value&&!!selectedKey.value&&keyModels.value.includes(e.model.name)&&[selectedKey.value.group_id,...(selectedKey.value.group_ids||[])].includes(e.group.id)))))
const visible=computed(()=>filtered.value.slice((page.value-1)*24,page.value*24)),selected=computed(()=>entries.value.filter(e=>chosen.value.includes(e.id)))
function price(e:Entry,field:'input_price'|'output_price'){const value=e.model.pricing?.[field];return formatPlazaPrice(value==null?null:value*(e.group.user_rate_multiplier??e.group.rate_multiplier),1_000_000,'credit',props.priceDisplay)}
function toggle(id:string){if(chosen.value.includes(id))chosen.value=chosen.value.filter(v=>v!==id);else if(chosen.value.length<3)chosen.value.push(id);else app.showInfo(w('最多比较三个模型。','Compare up to three models.'))}
watch(entries,()=>{page.value=1;chosen.value=chosen.value.filter(id=>entries.value.some(e=>e.id===id))})
watch(keyOnly,()=>{page.value=1})
watch(selectedKey,async key=>{controller?.abort();const c=new AbortController();controller=c;keyModels.value=[];keyError.value='';checking.value=false;page.value=1;if(!key){keyOnly.value=false;return}checking.value=true;try{const names=await listKeyModels(key.key,c.signal);if(!c.signal.aborted)keyModels.value=names}catch{if(!c.signal.aborted)keyError.value=w('无法读取 Key 目录；尚不能确认可用性。','Cannot read key catalog; availability is unknown.')}finally{if(controller===c)checking.value=false}})
onBeforeUnmount(()=>{controller?.abort();selectedKey.value=null})
</script>
