<template>
  <RouterLink v-if="enabled" :to="{path:'/video-docs',query:{embedded:'1'}}" class="inline-flex items-center gap-1.5 text-xs font-medium text-primary-600 hover:text-primary-800 dark:text-primary-300">
    <Icon name="book" size="sm" />{{ t('videoGuide.entry') }}
  </RouterLink>
</template>
<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import Icon from '@/components/icons/Icon.vue'
const {t}=useI18n(),enabled=ref(false)
async function load(){try{enabled.value=(await apiClient.get('/model-plaza/navigation')).data.docs_enabled}catch{enabled.value=false}}
let timer:ReturnType<typeof setInterval>|undefined
onMounted(()=>{void load();timer=setInterval(()=>{if(!document.hidden)void load()},60000);window.addEventListener('video-navigation-updated',load)})
onBeforeUnmount(()=>{clearInterval(timer);window.removeEventListener('video-navigation-updated',load)})
</script>
