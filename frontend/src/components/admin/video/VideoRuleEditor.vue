<template>
  <div class="min-w-0 space-y-3" data-testid="video-rule-editor">
    <div class="flex items-center justify-between"><h3 class="text-sm font-semibold">{{ t('videoGateway.rules') }}</h3><button type="button" class="btn btn-secondary" :title="t('videoGateway.addRule')" @click="rules.push({from:'',to:'',action:'map'})"><Icon name="plus" size="sm" /></button></div>
    <div v-for="(rule,index) in rules" :key="index" class="grid min-w-0 grid-cols-2 gap-2 border-b border-gray-200 pb-3 md:grid-cols-[1fr_1fr_1fr_1fr_auto] dark:border-dark-700">
      <label class="min-w-0 text-xs">{{ t('videoGateway.from') }}<select v-model="rule.from" class="input mt-1"><option value="">-</option><option v-for="f in fields" :key="f" :value="f">{{ f }}</option></select></label>
      <label class="min-w-0 text-xs">{{ t('videoGateway.action') }}<select v-model="rule.action" class="input mt-1"><option value="map">{{ t('videoGateway.map') }}</option><option value="omit">{{ t('videoGateway.omit') }}</option><option value="constant">{{ t('videoGateway.constant') }}</option></select></label>
      <label v-if="rule.action!=='omit'" class="min-w-0 text-xs">{{ t('videoGateway.to') }}<input v-model="rule.to" class="input mt-1 font-mono" required /></label>
      <label v-else class="min-w-0 text-xs">{{ t('videoGateway.reason') }}<input v-model="rule.reason" class="input mt-1" required maxlength="500" /></label>
      <label class="min-w-0 text-xs">{{ t('videoGateway.type') }}<select v-model="rule.type" class="input mt-1"><option value="">{{ t('videoGateway.preserve') }}</option><option v-for="v in ['string','integer','number','boolean','array']" :key="v" :value="v">{{ v }}</option></select></label>
      <button type="button" class="self-end p-2 text-red-600" :title="t('videoGateway.remove')" @click="rules.splice(index,1)"><Icon name="trash" size="sm" /></button>
      <label v-if="rule.action==='constant'" class="col-span-2 text-xs">{{ t('videoGateway.constant') }}<input :value="rule.value ?? ''" class="input mt-1" @input="rule.value=($event.target as HTMLInputElement).value" /></label>
      <div class="col-span-2 flex flex-wrap gap-3 md:col-span-5"><label v-for="mode in modes" :key="mode" class="inline-flex items-center gap-1 text-xs"><input type="checkbox" :checked="rule.modes?.includes(mode)" @change="toggleMode(rule,mode)" />{{ mode }}</label></div>
      <details class="col-span-2 md:col-span-5"><summary class="cursor-pointer text-xs text-gray-500">{{ t('videoGateway.valueMapping') }}</summary><div v-for="([key,value]) in Object.entries(rule.values ?? {})" :key="key" class="mt-2 flex items-center gap-2"><code class="min-w-24 text-xs">{{ key }}</code><span>→</span><input :value="value" class="input" @input="rule.values![key]=($event.target as HTMLInputElement).value" /><button type="button" :title="t('videoGateway.remove')" @click="delete rule.values![key]"><Icon name="trash" size="sm" /></button></div><div class="mt-2 flex gap-2"><input v-model="enumKeys[index]" class="input" :placeholder="t('videoGateway.before')" /><button type="button" class="btn btn-secondary" :disabled="!enumKeys[index]?.trim()" :title="t('videoGateway.addRule')" @click="addValue(rule,index)"><Icon name="plus" size="sm" /></button></div></details>
    </div>
  </div>
</template>
<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { VideoFieldRule } from '@/api/admin/videoAdaptations'
import { videoFields,videoModes } from '@/utils/videoAdaptations'
const rules=defineModel<VideoFieldRule[]>({required:true})
const { t }=useI18n(),enumKeys=ref<Record<number,string>>({})
const fields=['model','prompt','duration','resolution','mode',...videoFields],modes=videoModes
function toggleMode(rule:VideoFieldRule,mode:string){rule.modes=rule.modes?.includes(mode)?rule.modes.filter(m=>m!==mode):[...(rule.modes??[]),mode]}
function addValue(rule:VideoFieldRule,index:number){const key=enumKeys.value[index]?.trim();if(key){rule.values={...rule.values,[key]:key};enumKeys.value[index]=''}}
</script>
