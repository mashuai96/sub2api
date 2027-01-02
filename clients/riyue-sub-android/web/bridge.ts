import { ref, readonly } from 'vue'

const sessionKeys = new Set(['auth_token', 'auth_user', 'refresh_token', 'token_expires_at', 'token', 'pending_auth_session'])
const persistent = ['auth_token', 'auth_user', 'refresh_token', 'token_expires_at']
const values = new Map<string, string>()
let port: MessagePort | undefined
let pending = false
const version = ref('')
export const androidVersion = readonly(version)
export const inAndroid = !!document.querySelector('meta[name="riyue-android"]')

function persist() {
  if (pending || !port) return
  pending = true
  queueMicrotask(() => {
    pending = false
    const payload: Record<string,string> = {}
    for (const k of persistent) if(values.has(k)) payload[k] = values.get(k)!
    let allowed = false
    try { allowed = JSON.parse(payload.auth_user || '{}').role === 'admin' } catch { /* drop corrupt sessions */ }
    port?.postMessage(JSON.stringify({action:'session', values:allowed && payload.auth_token ? payload : null}))
  })
}

// Used at auth storage call sites only. Unrelated UI preferences stay in normal web storage.
export const mobileStore = {
  getItem(key: string) {
    if (sessionKeys.has(key)) return values.get(key) ?? null
    return localStorage.getItem(key)
  },
  setItem(key: string, value: string) {
    if (!sessionKeys.has(key)) {localStorage.setItem(key,value);return}
    values.set(key,String(value));persist()
  },
  removeItem(key: string) {
    if (!sessionKeys.has(key)) {localStorage.removeItem(key);return}
    values.delete(key);persist()
  }
}
export function clearMobileSession() {
  values.clear()
  port?.postMessage(JSON.stringify({action:'session',values:null}))
}
export function nativeAction(action:'ready'|'update'|'close'|'theme', dark = false) {
  if (!port) return false
  port.postMessage(JSON.stringify({ action, dark }))
  return true
}
export function connectAndroid(): Promise<void> {
  if (!inAndroid) return Promise.resolve()
  return new Promise((resolve,reject)=>{
    const timeout=setTimeout(()=>reject(new Error('Android session service timed out')),15000)
    const onPort=(event: MessageEvent)=>{
      if (event.data!=='riyue.control.v1'||!event.isTrusted||event.ports.length!==1||event.source!==null||window.top!==window) return
      if (location.origin!=='https://riyuexy.cc') return
      window.removeEventListener('message',onPort)
      port=event.ports[0]
      port.onmessage=(reply:MessageEvent)=>{
        const msg=JSON.parse(reply.data)
        if(msg.type!=='bootstrap'||version.value)return
        version.value=String(msg.version)
        for(const k of persistent)if(typeof msg.session?.[k]==='string')values.set(k,msg.session[k])
        clearTimeout(timeout)
        resolve()
      }
      port.postMessage(JSON.stringify({action:'bootstrap'}))
    }
    window.addEventListener('message',onPort)
  })
}
