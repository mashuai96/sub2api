import {ref,watch} from 'vue'
import {nativeAction} from './bridge'
export const backHooks=new Set<()=>boolean>()
export const icon=(key:string)=>(window as any).icon(key)
function option(name:string,initial=false){
  const key='riyue.mobile.'+name
  const val=ref(localStorage.getItem(key)==null?initial:localStorage.getItem(key)==='true')
  watch(val,next=>localStorage.setItem(key,String(next)))
  return val
}
export const large=option('large')
export const dense=option('dense')
export const refresh=option('refresh',true)
export function systemBack(){
  const dialog=[...document.querySelectorAll<HTMLElement>('[role="dialog"],.modal-container')].filter(e=>e.getClientRects().length).pop()
  if(dialog){
    const btn=dialog.querySelector<HTMLButtonElement>('button[aria-label="关闭"],button[aria-label="Close"],button[aria-label="关闭弹窗"]')
    if(btn)btn.click();else document.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',bubbles:true}))
    return true
  }
  for(const handler of [...backHooks].reverse())if(handler())return true
  if(['/login','/admin/dashboard'].includes(location.pathname))return nativeAction('close')
  return false
}
