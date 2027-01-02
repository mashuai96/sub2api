<template>
  <div id="device" :data-theme="isDark?'dark':'light'">
    <div class="app" :class="{'large-type':large}" :data-page="current.icon">
      <div class="shade" v-if="open" @click="open=false"></div>
      <aside id="sidebar" :class="{expanded:open}" aria-label="管理菜单">
        <button class="wordmark" @click="go('/admin/dashboard')"><img src="/logo.svg" alt=""><strong>{{site}}</strong><span class="preview-badge">管理端</span></button>
        <nav aria-label="管理控制台">
          <section v-for="(items,name) in groups" :key="name"><h3>{{name}}</h3>
            <button v-for="p in items" :key="p.path" @click="go(p.path)" :aria-current="current.path===p.path?'page':undefined"><i v-html="icon(p.icon)"/>{{p.title}}</button>
          </section>
        </nav>
        <div class="side-tail"><button @click="toggle()"><i v-html="icon(isDark?'sun':'moon')"/>{{isDark?'浅色模式':'深色模式'}}</button></div>
      </aside>
      <header id="app-header">
        <div class="head-left"><button class="header-icon menu-trigger" aria-label="展开导航" @click="open=true" v-html="icon('menu')"/>
          <button class="mobile-brand" @click="go('/admin/dashboard')"><img src="/logo.svg" alt=""><strong>{{site}}</strong></button>
          <div class="breadcrumb"><span>管理控制台</span><i v-html="icon('arrow')"/><strong>{{current.title}}</strong></div>
        </div>
        <div class="header-actions"><button class="header-icon" aria-label="切换外观" @click="toggle()" v-html="icon(isDark?'sun':'moon')"/>
          <span v-if="auth.user?.balance!=null" class="balance" title="管理账号余额"><i v-html="icon('wallet')"/>${{amount}}</span>
          <button class="profile" aria-label="应用设置" @click="go('/mobile/settings')"><b>{{initial}}</b><span>管理员</span><i v-html="icon('down')"/></button>
        </div>
      </header>
      <main id="app-content" :class="{'original-view':original}" ref="content">
        <div v-if="showHeading" class="page-line"><h1>{{current.title}}</h1><button v-if="route.path==='/admin/usage'" class="btn btn-secondary text-sm" @click="showUsageDetails">查看明细 ↓</button><button v-if="full" class="action-primary" @click="backToList">返回简表</button></div>
        <slot/>
      </main>
      <nav id="bottom-nav" aria-label="主导航"><button v-for="p in bottom" :key="p.path" :aria-current="active===p.path?'page':undefined" @click="go(p.path)"><i v-html="icon(p.path==='/admin/dashboard'?'home':p.icon)"/><span>{{p.short}}</span></button></nav>
    </div>
  </div>
</template>
<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import {useRouter,useRoute} from 'vue-router'
import {useAppStore} from '@/stores/app'
import {useAuthStore} from '@/stores/auth'
import {useSiteColorMode} from '@/composables/useSiteTheme'
import {pages, mainMenu, bottom, toolsMenu} from '@/mobile/menu'
import {nativeAction} from '@/mobile/bridge'
import {icon,large,backHooks} from '@/mobile/preferences'
const auth=useAuthStore(), app=useAppStore(), router=useRouter(), route=useRoute()
const {isDark,toggle}=useSiteColorMode()
const groups={'管理控制台':mainMenu,'应用':toolsMenu}
const site=computed(()=>app.siteName||'日月 AI')
const amount=computed(()=>Number(auth.user?.balance).toLocaleString('en-US',{minimumFractionDigits:2,maximumFractionDigits:2}))
const initial=computed(()=>Array.from(auth.user?.username||auth.user?.email||'管')[0]?.toUpperCase())
const open=ref(false),content=ref<HTMLElement>()
const current=computed(()=>pages.find(p=>p.path===route.path)||mainMenu[0])
const active=computed(()=>route.path==='/admin/pelican-tests'?'/monitor':bottom.find(p=>p.path===route.path)?.path||'/mobile/more')
const full=computed(()=>route.path==='/admin/accounts' && route.query.full==='1')
const original=computed(()=>mainMenu.some(p=>p.path===route.path) && (route.path!=='/admin/accounts'||full.value))
const showHeading=computed(()=>original.value && !['/monitor','/admin/pelican-tests'].includes(route.path))
function go(path:string){open.value=false;void router.push(path)}
function showUsageDetails(){
  content.value?.querySelector('[data-testid="usage-detail-tab"]')?.parentElement?.scrollIntoView({block:'start'})
}
function backToList(){void router.replace({path:route.path,query:{...route.query,full:undefined,mobileAction:undefined,selected:undefined}})}
function back(){if(open.value){open.value=false;return true}if(full.value){backToList();return true}return false}
watch(isDark,v=>nativeAction('theme',v),{immediate:true})
watch(()=>route.path,()=>{open.value=false;content.value?.scrollTo(0,0)})
onMounted(()=>backHooks.add(back))
onUnmounted(()=>backHooks.delete(back))
defineExpose({replayTour:()=>{}})
</script>
