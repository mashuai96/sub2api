<template>
  <nav class="flex shrink-0 items-center gap-0.5" :aria-label="t('channelHelp.navigation')">
    <RouterLink v-if="!embedded && settings.plaza_link_enabled" to="/model-plaza" :title="t('nav.modelPlaza')" :aria-label="t('nav.modelPlaza')" class="help-link" active-class="help-link-active"><Icon name="grid" size="sm" /><span class="hidden xl:inline">{{ t('nav.modelPlaza') }}</span></RouterLink>
    <RouterLink v-for="link in links" :key="link.path" :to="{ path: link.path, query: embedded ? { embedded: '1' } : {} }" :title="t(link.label)" :aria-label="t(link.label)" class="help-link" active-class="help-link-active">
      <Icon :name="link.icon" size="sm" /><span class="hidden xl:inline">{{ t(link.label) }}</span>
    </RouterLink>
  </nav>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, onMounted, onBeforeUnmount, ref } from 'vue'
import { apiClient } from '@/api/client'
import type { VideoPortalSettings } from '@/api/admin/videoAdaptations'
import Icon from '@/components/icons/Icon.vue'
defineProps<{ embedded?: boolean }>()
const { t } = useI18n()
const settings=ref<VideoPortalSettings>({docs_enabled:false,status_enabled:false,plaza_link_enabled:false})
const links = computed(()=>([{ path: '/channel-status', label: 'nav.channelStatus', icon: 'chart', enabled:settings.value.status_enabled }, { path: '/video-docs', label: 'channelHelp.docs', icon: 'book',enabled:settings.value.docs_enabled }] as const).filter(v=>v.enabled))
let timer:ReturnType<typeof setInterval>|undefined
async function load(){try{settings.value=(await apiClient.get<VideoPortalSettings>('/model-plaza/navigation')).data}catch{settings.value={docs_enabled:false,status_enabled:false,plaza_link_enabled:false}}}
onMounted(()=>{void load();timer=setInterval(()=>{if(!document.hidden) void load()},60000);window.addEventListener('video-navigation-updated',load)})
onBeforeUnmount(()=>{clearInterval(timer);window.removeEventListener('video-navigation-updated',load)})
</script>
<style scoped>
.help-link { @apply inline-flex min-h-9 items-center gap-1.5 rounded-md px-2 py-1.5 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-100 dark:text-dark-300 dark:hover:bg-dark-800; }
.help-link-active { @apply bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300; }
</style>
