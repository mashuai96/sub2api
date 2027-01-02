<template>
  <MobileLayout v-if="auth.isAdmin">
    <div class="tools-pane">
      <div class="page-line"><h1>{{title}}</h1></div>
      <template v-if="page==='/mobile/more'">
        <label class="search-box"><i v-html="icon('search')"/><input type="search" v-model.trim="filter" placeholder="搜索常用功能"></label>
        <section v-for="(items,section) of groups" :key="section">
          <h3 class="menu-section-title">{{section}}</h3><div class="surface web-menu">
          <button v-for="item in items.filter(x=>x.title.includes(filter))" :key="item.path" @click="router.push(item.path)"><i v-html="icon(item.icon)"/><span>{{item.title}}</span><i v-html="icon('arrow')"/></button></div>
        </section>
      </template>
      <template v-else-if="page==='/mobile/settings'">
        <section class="card list-card">
          <div class="setting-row"><div class="left"><b>{{auth.user?.email}}</b><p>管理员 · {{app.siteName}}</p></div></div>
          <button class="setting-row" v-for="entry in options" :key="entry.name" @click="entry.flip" role="switch" :aria-checked="entry.on"><div class="left"><b>{{entry.name}}</b><p>{{entry.note}}</p></div><span class="switch" :class="{on:entry.on}"><span/></span></button>
        </section>
        <section class="card list-card"><button class="setting-row" v-for="item in toolsMenu.filter(p=>p.path!==page)" :key="item.path" @click="router.push(item.path)"><span class="left">{{item.title}}</span><i v-html="icon('arrow')"/></button></section>
        <button class="full-btn danger" @click="signOut" :disabled="leaving">退出登录</button>
      </template>
      <template v-else-if="page==='/mobile/updates'">
        <section class="card update-card"><img src="/logo.svg" alt=""><h2>日月 Sub</h2><p>当前应用 {{androidVersion?'v'+androidVersion:'浏览器预览'}}</p>
          <button class="full-btn" @click="update">检查更新或选择 APK</button></section>
        <div class="card"><div class="detail-row"><span>站点</span><b>{{host}}</b></div><div class="detail-row"><span>Sub 服务端</span><b>{{app.siteVersion||'未取得版本'}}</b></div></div>
        <p class="subtle">应用更新只替换手机上的安装包。请选择相同签名的更高版本，安装前会再次确认。</p>
      </template>
      <template v-else>
        <section class="card"><div class="detail-row"><span>当前站点</span><b>{{host}}</b></div><div class="detail-row"><span>服务版本</span><b>{{app.siteVersion||'—'}}</b></div><div class="detail-row"><span>连接状态</span><b>{{status||'尚未检查'}}</b></div></section>
        <button class="full-btn" :disabled="testing" @click="probe">检查连接</button>
      </template>
    </div>
  </MobileLayout>
  <main v-else class="p-8"><h1>需要管理员账号</h1><p class="my-4">当前账户没有站点管理员权限。请切换登录账号。</p><button class="btn btn-primary" @click="signOut" :disabled="leaving">切换账号</button></main>
</template>
<script setup lang="ts">
import {computed,ref} from 'vue'
import {useRouter,useRoute} from 'vue-router'
import MobileLayout from '@/components/layout/AppLayout.vue'
import {useAppStore} from '@/stores/app'
import {useAuthStore} from '@/stores/auth'
import {useSiteColorMode} from '@/composables/useSiteTheme'
import {pages,mainMenu,toolsMenu} from './menu'
import {large,dense,refresh,icon} from './preferences'
import {androidVersion,nativeAction,clearMobileSession} from './bridge'
const auth=useAuthStore(),app=useAppStore(),route=useRoute(),router=useRouter()
const host=location.origin, filter=ref(''), status=ref(''),testing=ref(false),leaving=ref(false)
const groups={'管理控制台':mainMenu,'应用':toolsMenu},page=computed(()=>route.path)
const title=computed(()=>pages.find(p=>p.path===page.value)?.title)
const {isDark,toggle}=useSiteColorMode()
const options=computed(()=>[
  {name:'深色外观',note:'切换浅色和深色界面',on:isDark.value,flip:toggle},
  {name:'大字号',note:'放大账号简表正文',on:large.value,flip:()=>{large.value=!large.value}},
  {name:'紧凑行高',note:'在账号简表中显示更多行',on:dense.value,flip:()=>{dense.value=!dense.value}},
  {name:'前台刷新',note:'查看账号简表时自动刷新数据',on:refresh.value,flip:()=>{refresh.value=!refresh.value}}
])
async function probe(){testing.value=true;try{const settings=await app.fetchPublicSettings(true);status.value=settings?'连接正常':'站点暂时不可用'}catch{status.value='检查失败'}finally{testing.value=false}}
async function signOut(){
  if(leaving.value||!window.confirm('退出当前管理员会话？'))return
  leaving.value=true
  try {await auth.logout()} finally {clearMobileSession();location.replace('/login')}
}
function update(){if(!nativeAction('update'))app.showInfo('请在安卓应用中检查更新')}
</script>
