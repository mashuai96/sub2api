<template>
  <section class="min-w-0 space-y-4 border-t border-gray-200 pt-4 dark:border-dark-700">
    <div class="grid grid-cols-1 gap-3 sm:grid-cols-2"><label v-for="field in paths" :key="field" class="min-w-0 text-xs">{{ t(`videoGateway.${field}`) }}<input v-model="transport[field]" class="input mt-1 font-mono text-xs" :required="['submit_path','query_path','task_id_path','status_path'].includes(field)" /></label></div>
    <label class="block text-xs">{{ t('videoGateway.basePayload') }}<select v-model="transport.base_payload" class="input mt-1"><option value="">{{ t('videoGateway.emptyPayload') }}</option><option value="openai_video">OpenAI Videos</option></select></label>
    <details><summary class="cursor-pointer text-sm">{{ t('videoGateway.statusMapping') }}</summary><div v-for="(value,key) in transport.statuses" :key="key" class="mt-2 grid grid-cols-[1fr_auto_1fr_auto] items-center gap-2"><code class="break-all text-xs">{{ key }}</code><span>→</span><select :value="value" class="input" @change="transport.statuses[key]=($event.target as HTMLSelectElement).value"><option v-for="status in statuses" :key="status" :value="status">{{ status }}</option></select><button type="button" :title="t('videoGateway.remove')" @click="delete transport.statuses[key]"><Icon name="trash" size="sm" /></button></div><div class="mt-2 flex gap-2"><input v-model="newStatus" class="input" :placeholder="t('videoGateway.upstreamStatus')" /><button type="button" class="btn btn-secondary" :disabled="!newStatus.trim()" @click="transport.statuses[newStatus.trim()]='processing';newStatus=''">{{ t('videoGateway.addRule') }}</button></div></details>
    <details><summary class="cursor-pointer text-sm">{{ t('videoGateway.authentication') }}</summary><div class="mt-2 grid gap-2 sm:grid-cols-2"><label class="text-xs">{{ t('videoGateway.headerName') }}<input v-model="transport.auth_header" class="input mt-1" placeholder="Authorization" /></label><label class="text-xs">{{ t('videoGateway.headerPrefix') }}<input v-model="transport.auth_prefix" class="input mt-1" placeholder="Bearer " /></label></div></details>
    <VideoRuleEditor v-model="rules" />
  </section>
</template>
<script setup lang="ts">
import { computed,ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import VideoRuleEditor from './VideoRuleEditor.vue'
import type {VideoTransport} from '@/api/admin/videoAdaptations'
const transport=defineModel<VideoTransport>({required:true}),{t}=useI18n(),newStatus=ref('')
const rules=computed({get:()=>transport.value.rules??[],set:value=>{transport.value.rules=value}})
const paths=['submit_path','query_path','content_path','task_id_path','status_path','url_path','duration_path','resolution_path','progress_path','error_path'] as const
const statuses=['queued','processing','succeeded','failed','expired','canceled']
</script>
