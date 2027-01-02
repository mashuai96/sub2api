"""Reproducible, stage-only overlay on the audited MS.100 Vue source."""
from pathlib import Path
import re, shutil

ROUTES = """const mobileTools=()=>import('@/mobile/Tools.vue')
const admin={requiresAuth:true,requiresAdmin:true}
const routes: RouteRecordRaw[] = [
  {path:'/',redirect:'/admin/dashboard'},
  {path:'/login',name:'Login',component:()=>import('@/views/auth/LoginView.vue'),meta:{requiresAuth:false,title:'管理员登录'}},
  {path:'/forgot-password',name:'ForgotPassword',component:()=>import('@/views/auth/ForgotPasswordView.vue'),meta:{requiresAuth:false}},
  {path:'/reset-password',name:'ResetPassword',component:()=>import('@/views/auth/ResetPasswordView.vue'),meta:{requiresAuth:false}},
  {path:'/legal/:documentId',name:'LegalDocument',component:()=>import('@/views/public/LegalDocumentView.vue'),meta:{requiresAuth:false}},
  {path:'/dashboard',redirect:'/admin/dashboard'},
  {path:'/admin/dashboard',name:'AdminDashboard',component:()=>import('@/views/admin/DashboardView.vue'),meta:{...admin,title:'仪表盘'}},
  {path:'/admin/users',name:'AdminUsers',component:()=>import('@/views/admin/UsersView.vue'),meta:{...admin,title:'用户管理'}},
  {path:'/admin/accounts',name:'AdminAccounts',component:()=>import('@/mobile/Page.vue'),meta:{...admin,title:'账号管理'}},
  {path:'/admin/orders',name:'AdminOrders',component:()=>import('@/views/admin/orders/AdminOrdersView.vue'),meta:{...admin,requiresPayment:true,title:'订单管理'}},
  {path:'/admin/usage',name:'AdminUsage',component:()=>import('@/views/admin/UsageView.vue'),meta:{...admin,title:'使用记录'}},
  {path:'/monitor',name:'ChannelStatus',component:()=>import('@/views/user/ChannelStatusView.vue'),meta:{...admin,title:'渠道状态'}},
  {path:'/admin/channels/monitor',redirect:'/monitor'},
  {path:'/admin/pelican-tests',name:'AdminPelicanTests',component:()=>import('@/views/admin/PelicanTestsView.vue'),meta:{...admin,title:'鹈鹕测智'}},
  {path:'/mobile/access',component:mobileTools,meta:{requiresAuth:true,title:'账号权限'}},
  ...['more','updates','settings','site'].map(item=>({path:'/mobile/'+item,component:mobileTools,meta:admin})),
  {path:'/:pathMatch(.*)*',redirect:'/admin/dashboard'}
]
"""

def apply(base: Path,stage: Path,root: Path):
    def original(name):return (base/name).read_text(encoding='utf-8')
    def write(name,s):
        t=stage/name
        assert t.resolve().is_relative_to(stage)
        t.parent.mkdir(exist_ok=True,parents=True)
        t.write_text(s,encoding='utf-8')
    def patch(src,old,new):
        if src.count(old)!=1:raise RuntimeError('Source changed: '+old[:72])
        return src.replace(old,new)
    assert (base/'src/views/admin/AccountsView.vue').is_file()
    for name in ['admin-compliance.zh.md','admin-compliance.en.md']:
        target=stage.parent/'docs/legal'/name
        target.parent.mkdir(exist_ok=True,parents=True)
        shutil.copyfile(base.parent/'docs/legal'/name,target)
    # Components copied into their own namespace. Prototype fixtures are never bundled.
    for file in (root/'web').iterdir():
        if file.is_file():
            write('src/components/layout/AppLayout.vue' if file.name=='MobileLayout.vue' else 'src/mobile/'+file.name,file.read_text(encoding='utf-8'))
    write('public/mobile-icons.js',original_icons(root))
    index=original('index.html').replace('<title>Sub2API - AI API Gateway</title>', '<title>日月 Sub</title>')
    index=index.replace('<div id="app"></div>', '<div id="app"><div style="padding:32px;text-align:center;color:#64748b">正在打开日月 Sub…</div></div><script src="/mobile-icons.js"></script>')
    write('index.html',index)
    main="import {connectAndroid, nativeAction} from '@/mobile/bridge'\nimport {systemBack} from '@/mobile/preferences'\n"+original('src/main.ts')
    main=patch(main,'  initIOSViewportZoomFix()',"  await connectAndroid()\n  ;(window as any).riyueBack=systemBack\n  initIOSViewportZoomFix()")
    main=patch(main,"  app.mount('#app')","  app.mount('#app')\n  nativeAction('ready')")
    main=patch(main,"import './style.css'", "import './style.css'\nimport '@/mobile/styles.css'\nimport '@/mobile/table-layout.css'\nimport '@/mobile/native.css'")
    write('src/main.ts',main)
    router=original('src/router/index.ts')
    a=router.index('const routes: RouteRecordRaw[]');b=router.index('/**\n * Create router instance',a)
    router=router[:a]+ROUTES+'\n'+router[b:]
    router=patch(router,'  // Old IP tabs',"""  if(authStore.isAuthenticated && !authStore.isAdmin && !to.path.startsWith('/legal/')) {
    if(to.path==='/mobile/access') next()
    else next('/mobile/access')
    return
  }
  if(authStore.isAdmin && to.path==='/mobile/access'){next('/admin/dashboard');return}
  // Old IP tabs""")
    write('src/router/index.ts',router.replace('isLegacyRedeemNavigation, redirectLegacyRedeem','isLegacyRedeemNavigation'))
    usage='src/views/admin/UsageView.vue'
    filter_view='src/components/admin/usage/UsageFilters.vue'
    filter_src=original(filter_view)
    for key,field,caption in [('searchAccountPlaceholder','account_id','账号'), ('searchApiKeyPlaceholder','api_key_id','Key')]:
        default=f"t('admin.usage.{key}')"
        filter_src=patch(filter_src,default,f"filters.{field} ? '{caption} #' + filters.{field} : {default}")
    write(filter_view,patch(filter_src,'<div class="flex flex-1 flex-wrap items-end gap-4">',
        '<div class="mobile-usage-filters flex flex-1 flex-wrap items-end gap-4">'))
    usage_src=patch(original(usage),"import { saveAs } from 'file-saver'", "import { saveUsageWorkbook } from '@/mobile/bridge'")
    usage_src=patch(usage_src,'      saveAs(', '      const saved = await saveUsageWorkbook(')
    usage_src=patch(usage_src,'.xlsx`\n      )', '.xlsx`, c.signal\n      )\n      if (!saved) return')
    usage_src=patch(usage_src,"appStore.showError('Export Failed')", "appStore.showError(error instanceof Error && error.message.startsWith('导出文件过大') ? error.message : '导出失败，请检查保存位置后重试')")
    usage_src=patch(usage_src,'    <div class="space-y-6">','''    <div class="space-y-6">
      <div v-if="filters.account_id" class="flex items-center gap-2 text-sm">
        <span class="text-gray-500">当前筛选</span>
        <button type="button" class="btn btn-secondary" @click="filters.account_id = undefined; applyFilters()"
          :aria-label="'清除账号 #' + filters.account_id + ' 筛选'">账号 #{{ filters.account_id }}　×</button>
      </div>''')
    write(usage,patch(usage_src,'    user_id: queryUserId,', '''    user_id: queryUserId,
    api_key_id: getNumericQueryValue(route.query.api_key_id),
    account_id: getNumericQueryValue(route.query.account_id),
    model: getSingleQueryValue(route.query.model),
    request_id: getSingleQueryValue(route.query.request_id),'''))
    write('src/App.vue',original('src/App.vue').replace('<RouterView />','<RouterView :key="route.path" />'))
    # Preserve the actual login challenge, legal prompt and second-factor flow.
    login=original('src/views/auth/LoginView.vue').replace('v-if="showPasskeyLogin || showOAuthLogin"', 'v-if="false && (showPasskeyLogin || showOAuthLogin)"')
    locale='src/i18n/index.ts'
    write(locale,patch(original(locale),"const DEFAULT_LOCALE: LocaleCode = 'en'", "const DEFAULT_LOCALE: LocaleCode = 'zh'"))
    login=patch(login,'<template v-if="!backendModeEnabled && publicSettingsLoaded && registrationEnabled" #footer>', '<template v-if="false && !backendModeEnabled && publicSettingsLoaded && registrationEnabled" #footer>')
    login=patch(login,'      <!-- Login Form -->','''      <div v-if="mobileSettingsError" role="alert" class="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-900">
        <p>{{mobileSettingsError}}</p>
        <button type="button" class="btn btn-secondary mt-3 w-full" @click="reloadMobile">重新连接</button>
      </div>
      <!-- Login Form -->''')
    login=patch(login,'const publicSettingsLoaded', '''const mobileSettingsError=ref('')
function reloadMobile(){window.location.reload()}
const publicSettingsLoaded''')
    login=patch(login,"    loginAgreementEnabled.value = false\n    agreementAccepted.value = true\n  } finally {\n    publicSettingsLoaded.value = true", """    mobileSettingsError.value = (error as {reason?:string})?.reason==='SITE_REGION'
      ? '站点地域规则限制了当前网络。请切换到能正常访问日月 AI 的网络后重试。'
      : '暂时无法读取站点登录配置，请检查网络后重试。'
  } finally {
    publicSettingsLoaded.value = !mobileSettingsError.value""")
    login=patch(login,'async function handleLogin(): Promise<void> {','async function handleLogin(): Promise<void> {\n  if(!publicSettingsLoaded.value || mobileSettingsError.value) return')
    login=patch(login,'      <!-- Title -->','''      <div class="text-center text-xs text-gray-500">日月 Sub · 管理端　<button type="button" class="text-primary-700 dark:text-primary-300" @click="mobileUpdate">检查更新</button></div>
      <!-- Title -->''')
    login=patch(login,"const mobileSettingsError=", "import {nativeAction} from '@/mobile/bridge'\nfunction mobileUpdate(){nativeAction('update')}\nconst mobileSettingsError=")
    write('src/views/auth/LoginView.vue',login)
    table=original('src/components/common/DataTable.vue')
    table=patch(table,"const desktopViewportQuery = '(min-width: 768px)'","const desktopViewportQuery = '(min-width: 0px)'")
    write('src/components/common/DataTable.vue',table)
    write('src/components/admin/operations/SmartOpsPageHeader.vue',original('src/components/admin/operations/SmartOpsPageHeader.vue').replace('    <SmartOpsNav />','').replace("import SmartOpsNav from '@/components/admin/operations/SmartOpsNav.vue'",''))
    def view(file,anchor,insert):
        name='src/views/admin/'+file+'.vue'
        write(name,patch(original(name),anchor,anchor+insert))
    view('AccountsView','  window.addEventListener(\'resize\', handleViewportResize)',"""
  if(route.query.mobileAction==='create')showCreate.value=true
  if(route.query.mobileAction==='edit' && Number(route.query.selected)>0){
    try {
      const item=await adminAPI.accounts.getById(Number(route.query.selected))
      if(!accountViewDisposed){edAcc.value=item;showEdit.value=true}
    } catch { appStore.showError('无法载入账号，请刷新后重试') }
  }""")
    # Always replace the old staged UsersView when upgrading the scratch tree.
    users='src/views/admin/UsersView.vue'
    write(users,original(users))
    # Keep the upstream dashboard, with shortcuts limited to pages available in this app.
    dashboard='src/views/admin/DashboardView.vue'
    home=original(dashboard)
    for item in ["import { useBatchImageAccess } from '@/composables/useBatchImageAccess'",
                 'const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()',
                 '  void refreshBatchImageAccess()', '              v-if="canUseBatchImage"']:
        home=patch(home,item+'\n','')
    for old,new in [('/batch-image','/admin/usage'),('/admin/groups','/monitor'),
                    ('name="sparkles"','name="chart"'),('name="grid"','name="server"'),
                    ("{{ t('admin.dashboard.batchImage') }}",'使用记录'),
                    ("{{ t('admin.dashboard.batchImageDesc') }}",'查看用量、费用和错误请求'),
                    ("{{ t('admin.dashboard.groupPricing') }}",'渠道状态'),
                    ("{{ t('admin.dashboard.groupPricingDesc') }}",'查看可用性和响应时间')]:
        home=patch(home,old,new)
    write(dashboard,home)
    pel='src/views/admin/PelicanTestsView.vue'
    s=original(pel)
    # No link to a route outside the seven-screen management client.
    start=s.index('          <RouterLink to="/pelican-showcase"')
    end=s.index('</RouterLink>',start)+len('</RouterLink>')
    s=patch(s[:start]+s[end:],"import { RouterLink } from 'vue-router'",'')
    s=patch(s,'@click="runNow(plan)"','@click="confirmRun(plan)"')
    s=patch(s,'async function runNow(','''function confirmRun(plan: PelicanGroupTestPlan){
      if(window.confirm('使用 '+plan.group_name+' / '+plan.model_id+' 测试，可能产生上游费用。确认运行？'))void runNow(plan)
    }
    async function runNow(''')
    write(pel,s)
    order='src/views/admin/orders/AdminOrdersView.vue'
    vite=original('vite.config.ts')
    vite=patch(vite,"outDir: '../backend/internal/web/dist'", "outDir: '../dist'")
    vite=patch(vite,"      checker({\n        vueTsc: true\n      }),",'')
    vite=vite.replace("import checker from 'vite-plugin-checker'",'')
    write('vite.config.ts',vite)
    orderText=original(order)
    orderText=patch(orderText,'async function handleCancelOrder(order: PaymentOrder) {', '''async function handleCancelOrder(order: PaymentOrder) {
  if(!window.confirm('确认取消待支付订单 '+order.out_trade_no+'？'))return''')
    write(order,orderText)
    # No changes to the browser's real Storage object or captcha iframes.
    files=['src/api/auth.ts','src/api/tokenRefresh.ts','src/api/sessionLifecycle.ts','src/api/client.ts','src/stores/auth.ts']
    for p in (base/'src').rglob('*'):
        if p.suffix not in ['.vue','.ts'] or '.spec.' in p.name or '__tests__' in p.parts: continue
        rel=p.relative_to(base).as_posix()
        s=original(rel)
        if 'localStorage' not in s: continue
        if rel not in files and not re.search(r"['\"](?:auth_token|refresh_token|auth_user|token_expires_at)['\"]",s):continue
        if rel not in files and '<script' not in s and p.suffix=='.vue':continue
        if rel=='src/views/auth/LoginView.vue':s=login
        if rel=='src/api/client.ts':
            s=patch(s,'      const { status, data } = error.response', """      const { status, data } = error.response
      if (status===403 && error.response.headers?.['x-riyue-geo-block']) return Promise.reject({status,reason:'SITE_REGION',message:'站点地域规则限制了当前网络'})
      // Never re-send a state-changing request after an ambiguous response.
      if (status===401 && originalRequest.method?.toLowerCase()!=='get' && !String(originalRequest.url).includes('/auth/')) {
        return Promise.reject({status,reason:'SESSION_EXPIRED',message:'登录已过期，请刷新核对当前操作状态'})
      }""")
        if rel in files:
            s=s.replace('localStorage.', 'mobileStore.')
        else:
            s=re.sub(r"(?:globalThis\.|window\.)?localStorage\??\.(getItem|setItem|removeItem)\((['\"])(auth_token|auth_user|refresh_token|token_expires_at)\2",r"mobileStore.\1(\2\3\2",s)
        if 'mobileStore.' not in s:continue
        imp="import {mobileStore} from '@/mobile/bridge'\n"
        if p.suffix=='.vue':s=re.sub(r'(<script[^>]*>)',lambda m:m[1]+'\n'+imp,s,count=1)
        else:s=imp+s
        write(rel,s)

def original_icons(root):return (root/'shared/icons.js').read_text(encoding='utf-8')
