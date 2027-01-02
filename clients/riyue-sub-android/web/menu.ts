export const mainMenu = [
  { path:'/admin/dashboard',title:'仪表盘',icon:'overview',short:'首页' },
  { path:'/admin/users',title:'用户管理',icon:'users',short:'用户' },
  { path:'/admin/accounts',title:'账号管理',icon:'accounts',short:'账号' },
  { path:'/admin/orders',title:'订单管理',icon:'orders',short:'订单' },
  { path:'/admin/usage',title:'使用记录',icon:'usage',short:'用量' },
  { path:'/monitor',title:'渠道状态',icon:'monitor',short:'监控' },
  { path:'/admin/pelican-tests',title:'鹈鹕测智',icon:'pelican',short:'测智' }
]
export const toolsMenu=[
  {path:'/mobile/updates',title:'更新中心',icon:'update',short:'更新'},
  {path:'/mobile/settings',title:'应用设置',icon:'settings',short:'设置'},
  {path:'/mobile/site',title:'站点连接',icon:'globe',short:'连接'}
]
export const bottom=[mainMenu[0],mainMenu[2],mainMenu[1],mainMenu[5],{path:'/mobile/more',title:'常用功能',short:'更多',icon:'more'}]
export const pages=[...mainMenu,...toolsMenu,bottom[4]]
