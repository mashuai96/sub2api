<template>
  <section class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-700" data-testid="video-portal-settings">
    <h3 class="text-sm font-semibold">{{ t('videoGateway.navigation') }}</h3>
    <div v-for="key in keys" :key="key" class="flex items-center justify-between gap-4 text-sm"><label :for="`video-portal-${key}`">{{ t(`videoGateway.${key}`) }}</label><input :id="`video-portal-${key}`" v-model="settings[key]" type="checkbox" :disabled="loading || saving" @change="save" /></div>
    <p v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</p>
    <p v-if="saved" role="status" class="text-xs text-emerald-600">{{ t('videoAdaptation.saved') }}</p>
  </section>
</template>
<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { videoAdaptationsAPI, type VideoPortalSettings } from '@/api/admin/videoAdaptations'
const { t } = useI18n()
const keys = ['docs_enabled','status_enabled','plaza_link_enabled'] as const
const settings = ref<VideoPortalSettings>({docs_enabled:true,status_enabled:true,plaza_link_enabled:true})
const loading=ref(true),saving=ref(false),error=ref(''),saved=ref(false)
onMounted(async()=>{try{settings.value=await videoAdaptationsAPI.portal()}catch(e){error.value=(e as Error).message}finally{loading.value=false}})
async function save(){saving.value=true;error.value='';saved.value=false;try{settings.value=await videoAdaptationsAPI.savePortal(settings.value);saved.value=true;window.dispatchEvent(new Event('video-navigation-updated'))}catch(e){error.value=(e as Error).message;try{settings.value=await videoAdaptationsAPI.portal()}catch{/* retain visible error */}}finally{saving.value=false}}
</script>
