<template>
  <section class="space-y-4" data-testid="video-conversion-preview">
    <form class="grid gap-3 sm:grid-cols-2" @submit.prevent="preview">
      <label class="text-sm">{{ t('videoAdaptation.model') }}<select v-model="model" class="input mt-1"><option v-for="p in source.profiles.filter(p=>!p.disabled)" :key="p.model" :value="p.model">{{ p.model }}</option></select></label>
      <label class="text-sm">{{ t('videoGateway.mode') }}<select v-model="mode" class="input mt-1"><option v-for="m in profile?.modes ?? ['text2video']" :key="m" :value="m">{{ m }}</option></select></label>
      <label class="text-sm">{{ t('videoGateway.seconds') }}<input v-model.number="seconds" type="number" class="input mt-1" min="1" max="3600" /></label>
      <label class="text-sm">{{ t('videoGateway.resolution') }}<select v-model="resolution" class="input mt-1"><option v-for="r in profile?.resolutions??['720p']" :key="r" :value="r">{{ r }}</option></select></label>
      <label class="text-sm">{{ t('videoGateway.ratio') }}<select v-model="ratio" class="input mt-1"><option value="">-</option><option v-for="r in profile?.aspect_ratios??[]" :key="r" :value="r">{{ r }}</option></select></label>
      <label class="text-sm">{{ t('videoGateway.prompt') }}<input v-model="prompt" class="input mt-1" required /></label>
      <label class="text-sm">{{ t('videoGateway.images') }}<textarea v-model="images" rows="2" class="input mt-1" /></label>
      <label class="text-sm">{{ t('videoGateway.videos') }}<textarea v-model="videos" rows="2" class="input mt-1" /></label>
      <label class="text-sm">{{ t('videoGateway.audio') }}<textarea v-model="audio" rows="2" class="input mt-1" /></label>
      <div class="self-end"><button class="btn btn-primary" type="submit" :disabled="busy || !model"><Icon name="play" size="sm" class="mr-2" />{{ t('videoGateway.preview') }}</button></div>
    </form>
    <p v-if="error" role="alert" class="break-words text-sm text-red-600">{{ error }}</p>
    <template v-if="result"><p class="text-xs text-emerald-600">{{ t('videoGateway.noUpstream') }} · {{ result.submit_path }}</p><VideoTranslationTable :trace="result.trace" /><details open><summary class="text-sm font-semibold">{{ t('videoGateway.resultPayload') }}</summary><pre class="mt-2 max-h-80 overflow-auto bg-gray-50 p-3 text-xs dark:bg-dark-800">{{ JSON.stringify(result.payload,null,2) }}</pre></details></template>
  </section>
</template>
<script setup lang="ts">
import {ref,computed,watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {videoAdaptationsAPI,type VideoAdaptationSource,type VideoAdaptationPreview} from '@/api/admin/videoAdaptations'
import Icon from '@/components/icons/Icon.vue'
import VideoTranslationTable from './VideoTranslationTable.vue'
const props=defineProps<{source:VideoAdaptationSource}>(),{t}=useI18n()
const model=ref(props.source.profiles[0]?.model??''),profile=computed(()=>props.source.profiles.find(p=>p.model===model.value))
const mode=ref('text2video'),seconds=ref(5),resolution=ref('720p'),ratio=ref('16:9'),prompt=ref('A slow camera move over the ocean')
const images=ref(''),videos=ref(''),audio=ref(''),busy=ref(false),error=ref(''),result=ref<VideoAdaptationPreview|null>(null)
watch(profile,p=>{mode.value=p?.modes?.[0]??'text2video';seconds.value=p?.default_duration??p?.min_duration??5;resolution.value=p?.default_resolution??p?.resolutions?.[0]??'720p';ratio.value=p?.aspect_ratios?.includes('16:9')?'16:9':p?.aspect_ratios?.[0]??'';result.value=null},{immediate:true})
const urls=(s:string)=>s.split(/\r?\n/).map(v=>v.trim()).filter(Boolean)
async function preview(){busy.value=true;error.value='';result.value=null;try{const request:Record<string,unknown>={model:model.value,prompt:prompt.value,seconds:seconds.value,resolution_name:resolution.value,mode:mode.value};if(ratio.value)request.ratio=ratio.value;if(images.value.trim())request.images=urls(images.value);if(videos.value.trim())request.reference_videos=urls(videos.value);if(audio.value.trim())request.reference_audio=urls(audio.value);result.value=await videoAdaptationsAPI.preview(props.source.id,request)}catch(e){error.value=(e as Error).message}finally{busy.value=false}}
</script>
