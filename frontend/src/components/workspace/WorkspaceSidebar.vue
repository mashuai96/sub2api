<template>
  <aside class="prototype-sidebar" :class="{ 'workspace-open': app.mobileOpen }" :aria-label="w('主导航', 'Main navigation')">
    <RouterLink class="brand" to="/dashboard" @click="navigate('/dashboard')"><img :src="siteLogo" alt=""><strong>{{ app.siteName }}</strong><span>{{ w('工作空间', 'Workspace') }}</span></RouterLink>
    <RouterLink class="workspace-switch" to="/profile" @click="navigate('/profile')"><span class="workspace-avatar">{{ app.siteName.slice(0, 1) }}</span><span><b>{{ w('个人工作空间', 'Personal workspace') }}</b><small>Developer workspace</small></span><WorkspaceGlyph name="chevrons" /></RouterLink>
    <div class="workspace-nav-search"><FeatureSearch :items="items" :button-label="w('搜索页面或模型', 'Search pages or models')" @navigate="navigate" /></div>
    <nav ref="navigation" class="workspace-navigation" :aria-label="w('账户功能', 'Account tools')" @scroll="saveScroll">
      <template v-for="section in sections" :key="section.name">
        <div class="nav-label">{{ section.name }}</div>
        <RouterLink v-for="item in section.items" :key="item.path" :to="item.path" :aria-label="item.label" :class="{ active: isActive(item.path) }" :data-tour="item.path === '/keys' ? 'sidebar-my-keys' : undefined" @click="navigate(item.path)">
          <span v-if="item.iconSvg" class="workspace-nav-svg" v-html="sanitizeSvg(item.iconSvg)" />
          <component :is="item.icon" v-else-if="item.icon" />
          <WorkspaceGlyph v-else :name="iconFor(item.path)" />
          <span>{{ item.label }}</span>
          <em v-if="item.badge?.()" class="workspace-unread">{{ badgeText(item) }}</em>
          <em v-else-if="item.path === '/connect'">{{ w('开始', 'Start') }}</em>
          <em v-else-if="['/playground', '/image-mcp'].includes(item.path)" class="new">NEW</em>
        </RouterLink>
      </template>
    </nav>
    <div class="sidebar-bottom">
      <div v-if="!auth.isSimpleMode" class="balance-mini"><span>{{ w('可用余额', 'Available balance') }}<WorkspaceGlyph name="info" /></span><b>{{ balance }}</b><small>{{ w('账户余额', 'Account balance') }}</small><RouterLink :to="billingPath" @click="navigate(billingPath)">{{ w('额度与订阅', 'Balance and subscriptions') }} <span>↗</span></RouterLink></div>
      <button type="button" class="workspace-theme-toggle" @click="toggleTheme"><Icon :name="themeDark ? 'sun' : 'moon'" /><span>{{ themeDark ? w('浅色模式', 'Light mode') : w('深色模式', 'Dark mode') }}</span></button>
      <a v-if="docUrl" class="support-link" :href="docUrl" target="_blank" rel="noopener noreferrer"><WorkspaceGlyph name="help" />{{ w('帮助与文档', 'Help and docs') }}<WorkspaceGlyph name="arrow" /></a>
      <RouterLink v-else class="support-link" to="/connect" @click="navigate('/connect')"><WorkspaceGlyph name="help" />{{ w('帮助与文档', 'Help and docs') }}<WorkspaceGlyph name="arrow" /></RouterLink>
      <div class="local-note"><span />{{ w('个人账户 · 日月AI', 'Personal account · Riyue AI') }}</div>
    </div>
  </aside>
</template>
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useAppStore, useAuthStore } from '@/stores'
import Icon from '@/components/icons/Icon.vue'
import FeatureSearch from '@/components/layout/FeatureSearch.vue'
import WorkspaceGlyph from './WorkspaceGlyph.vue'
import { useWorkspaceLabels } from '@/composables/useWorkspaceLabels'
import { sanitizeUrl } from '@/utils/url'
import { sanitizeSvg } from '@/utils/sanitize'

type Item = { path: string; label: string; icon?: unknown; iconSvg?: string; badge?: () => number }
const props = defineProps<{ items: Item[] }>()
const emit = defineEmits<{ navigate: [path: string] }>()
const app = useAppStore(), auth = useAuthStore(), route = useRoute(), { w } = useWorkspaceLabels()
const navigation = ref<HTMLElement | null>(null)
const themeDark = ref(document.documentElement.classList.contains('dark'))
const additions = ['/connect', '/model-plaza?embedded=1', '/playground', '/image-mcp']
// Keep every original entry in its original relative order. New tools are additive.
const sections = computed(() => [
  { name: w('我的账户', 'My account'), items: props.items.filter(item => !additions.includes(item.path)) },
  { name: w('探索能力', 'Explore'), items: additions.flatMap(path => props.items.filter(item => item.path === path)) },
])
const siteLogo = computed(() => sanitizeUrl(app.siteLogo || '/logo.svg', { allowRelative: true, allowDataUrl: true }))
const docUrl = computed(() => sanitizeUrl(app.cachedPublicSettings?.doc_url || '', { allowRelative: true }))
const billingPath = computed(() => props.items.find(item => item.path === '/purchase')?.path || props.items.find(item => item.path === '/subscriptions')?.path || '/profile')
const balance = computed(() => '$' + Number(auth.user?.balance || 0).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 }))
function iconFor(path: string) { return path === '/connect' ? 'plug' : path.startsWith('/model-plaza') ? 'grid' : path === '/playground' ? 'chat' : 'spark' }
function badgeText(item: Item) { const value = item.badge?.() || 0; return value > 99 ? '99+' : String(value) }
function isActive(path: string) { return route.path === path.split('?')[0] }
function saveScroll() { if (navigation.value) app.sidebarScrollTop = navigation.value.scrollTop }
function navigate(path: string) { saveScroll(); app.setMobileOpen(false); emit('navigate', path) }
function toggleTheme() {
  themeDark.value = !document.documentElement.classList.contains('dark')
  document.documentElement.classList.toggle('dark', themeDark.value)
  localStorage.setItem('theme', themeDark.value ? 'dark' : 'light')
}
onMounted(async () => { await nextTick(); if (navigation.value) navigation.value.scrollTop = app.sidebarScrollTop || 0 })
onBeforeUnmount(saveScroll)
</script>
