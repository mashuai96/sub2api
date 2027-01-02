import type { AdminUsageLog } from '@/types'
import { formatUsageCacheRate } from '@/utils/usageCacheRate'
export const number=(x?:number|null)=>x!=null && Number.isFinite(x)?x.toLocaleString('en-US'):'—'
export const short=(x?:number|null)=> x==null||!Number.isFinite(x)?'—':new Intl.NumberFormat('en-US',{notation:'compact', maximumFractionDigits:2}).format(x)
export function money(x?:number|null,precision=2){return x==null||!Number.isFinite(x)?'—':'$'+x.toLocaleString('en-US',{minimumFractionDigits:precision,maximumFractionDigits:precision})}
export function date(value?:string | number|null){if(!value)return '—';const d=new Date(typeof value==='number'?value*1000:value);return Number.isFinite(d.getTime())?d.toLocaleString('zh-CN',{hour12:false}):'—'}
export function dates(days:number){
  const now=new Date(), start=new Date(now)
  start.setDate(now.getDate()-days+1)
  const ymd=(d:Date)=>[String(d.getFullYear()),String(d.getMonth()+1).padStart(2,'0'),String(d.getDate()).padStart(2,'0')].join('-')
  return {start_date:ymd(start),end_date:ymd(now)}
}
export function time(ms?:number|null){return ms==null||!Number.isFinite(ms)?'—':ms<1000?Math.round(ms)+' ms':(ms/1000).toFixed(2)+' s'}
export function accountCost(row:AdminUsageLog){
  const base=row.account_stats_cost??row.total_cost
  return base==null?null:base*(row.account_rate_multiplier??1)
}
export function cache(row:AdminUsageLog){
  const bucket=row.cache_read_billing?.billed
  return formatUsageCacheRate(bucket?{...bucket,cache_creation_tokens:bucket.cache_write_tokens}:row)||'—'
}
export function failure(e:unknown){
  const r=e as {status?:number;code?:string;reason?:string}
  if(r?.reason==='SITE_REGION')return '当前网络被站点地域规则限制，请切换网络后重试'
  if(r?.status===401)return '登录已过期，请重新登录'
  if(r?.status===423)return '请先完成管理端确认'
  if(r?.status===403)return '当前操作未获授权，请检查管理员权限或二次验证'
  if(r?.status===429)return '操作过于频繁，请稍后重试'
  if(r?.status===409)return '记录状态有变化，请刷新核对后再操作'
  if(r?.status===404)return '此功能未开启或记录已不存在'
  if(r?.status===400)return '参数不符合站点要求，请核对输入'
  return r?.status?'服务响应异常（'+r.status+'）':'连接中断，请检查网络'
}
