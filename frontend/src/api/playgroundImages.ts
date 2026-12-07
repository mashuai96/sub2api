import { gatewayRequest, readGatewayJSON } from './workspaceGateway'

export type ImageModel = { id: string; provider?: string }
export type ImageTask = { id: string; status: 'processing' | 'completed' | 'failed'; image_urls: string[]; image_content_paths?: string[]; created_at?: number; completed_at?: number; expires_at?: number }
export type ImageSubmission = { model: string; prompt: string; size?: string; quality?: string }
export class ImageOperationError extends Error {
  constructor(public operation: string, public uncertain: boolean) { super('Image operation could not be confirmed') }
}
export const isImageTaskId = (id: string): boolean => /^imgtask_[a-f0-9]{32}$/.test(id)

// Model-produced URLs never receive the user's API key or session credentials.
export function safeImageResultURL(raw: unknown): string | undefined {
  if (typeof raw !== 'string' || !raw || raw.length > 8192 || /[\r\n]/.test(raw)) return undefined
  try {
    const url = new URL(raw, window.location.origin)
    if (url.username || url.password) return undefined
    if (url.protocol === 'https:' || (url.protocol === 'http:' && url.origin === window.location.origin)) return url.href
  } catch { /* invalid URL */ }
  return undefined
}

async function callImageTool(key: string, operation: string, args: Record<string, unknown>, signal?: AbortSignal): Promise<unknown> {
  try {
    const response = await gatewayRequest('/api/mcp/image', key, { signal, body: { jsonrpc: '2.0', id: crypto.randomUUID(), method: 'tools/call', params: { name: operation, arguments: args } } })
    const value = await readGatewayJSON(response)
    if (!value || value.error || value.result?.isError) throw new Error('Tool rejected the request')
    const text = value.result?.content?.find((part: { type?: unknown; text?: unknown }) => part?.type === 'text')?.text
    if (typeof text !== 'string') throw new Error('Invalid image response')
    return JSON.parse(text)
  } catch { throw new ImageOperationError(operation, operation === 'generate_image') }
}

export async function listPlaygroundImageModels(key: string, signal?: AbortSignal): Promise<ImageModel[]> {
  const value = await callImageTool(key, 'list_image_models', {}, signal) as { data?: unknown }
  if (!value || !Array.isArray(value.data)) throw new ImageOperationError('list_image_models', false)
  const seen = new Set<string>()
  return value.data.flatMap((m: unknown) => {
    if (!m || typeof m !== 'object') return []
    const row = m as { id?: unknown; provider?: unknown }
    if (typeof row.id !== 'string' || !row.id || row.id.length > 256 || seen.has(row.id)) return []
    seen.add(row.id)
    return [{ id: row.id, provider: typeof row.provider === 'string' ? row.provider : undefined }]
  })
}

export function imageContentPaths(id: string, raw: unknown): string[] {
  if (!isImageTaskId(id) || !Array.isArray(raw)) return []
  const prefix = '/v1/images/tasks/' + id + '/content/'
  return [...new Set(raw.filter((path): path is string => typeof path === 'string' && path.startsWith(prefix) && /^(?:[0-9]|1[0-5])$/.test(path.slice(prefix.length))))].slice(0,4)
}

function parseTask(value: unknown): ImageTask {
  if (!value || typeof value !== 'object') throw new Error('Invalid task')
  const v = value as Record<string, unknown>
  if (typeof v.id !== 'string' || !isImageTaskId(v.id) || !['processing', 'completed', 'failed'].includes(String(v.status))) throw new Error('Invalid task identity or status')
  const urls = Array.isArray(v.image_urls) ? v.image_urls.map(safeImageResultURL).filter((s): s is string => !!s) : []
  const time = (n: unknown) => typeof n === 'number' && Number.isFinite(n) && n >= 0 ? n : undefined
  return { id: v.id, status: v.status as ImageTask['status'], image_urls: [...new Set(urls)].slice(0, 4), image_content_paths: imageContentPaths(v.id, v.image_content_paths), created_at: time(v.created_at), completed_at: time(v.completed_at), expires_at: time(v.expires_at) }
}
export async function submitPlaygroundImage(key: string, data: ImageSubmission, signal?: AbortSignal): Promise<ImageTask> {
  if (!data.model.trim() || data.model.length > 256 || !data.prompt.trim() || data.prompt.length > 16000 || (data.size?.length || 0) > 64 || (data.quality?.length || 0) > 32) throw new Error('Invalid image parameters')
  const args = { model: data.model, prompt: data.prompt.trim(), ...(data.size ? { size: data.size } : {}), ...(data.quality ? { quality: data.quality } : {}) }
  try { return parseTask(await callImageTool(key, 'generate_image', args, signal)) }
  catch { throw new ImageOperationError('generate_image', true) }
}
export async function readPlaygroundImageTask(key: string, id: string, signal?: AbortSignal): Promise<ImageTask> {
  if (!isImageTaskId(id)) throw new ImageOperationError('get_image_task', false)
  try {
    const task = parseTask(await callImageTool(key, 'get_image_task', { task_id: id }, signal))
    if (task.id !== id) throw new Error('Task mismatch')
    return task
  } catch { throw new ImageOperationError('get_image_task', false) }
}

const imageTypes: Record<string,string> = { 'image/png':'png', 'image/jpeg':'jpg', 'image/webp':'webp', 'image/avif':'avif', 'image/gif':'gif' }

export async function readPlaygroundImageContent(key: string, id: string, path: string, signal?: AbortSignal): Promise<Blob> {
  if (!imageContentPaths(id,[path]).includes(path)) throw new ImageOperationError('get_image_content',false)
  const response=await gatewayRequest(path,key,{signal})
  const media=(response.headers.get('content-type')||'').split(';')[0].trim().toLowerCase()
  if (!imageTypes[media] || !response.body) { await response.body?.cancel().catch(()=>{});throw new Error('Image content unavailable') }
  const chunks:Uint8Array[]=[];let size=0
  const reader=response.body.getReader()
  try {
    while(true){const chunk=await reader.read();if(chunk.done)break;size+=chunk.value.byteLength;if(size>25_000_000)throw new Error('Image content too large');chunks.push(chunk.value)}
  }finally{await reader.cancel().catch(()=>{});reader.releaseLock()}
  if(!size)throw new Error('Empty image content')
  return new Blob(chunks,{type:media})
}

export function savePlaygroundImageBlob(blob: Blob, filename: string) {
  if(!imageTypes[blob.type]||!blob.size||blob.size>25_000_000)throw new Error('Invalid image content')
  const url=URL.createObjectURL(blob)
  try{const a=document.createElement('a');a.href=url;a.download=filename.replace(/[^a-zA-Z0-9_-]/g,'-')+'.'+imageTypes[blob.type];a.click()}
  finally{setTimeout(()=>URL.revokeObjectURL(url),1000)}
}

export async function downloadPlaygroundImage(raw: string, filename: string, signal?: AbortSignal) {
  const url = safeImageResultURL(raw)
  if (!url) throw new Error('Invalid image link')
  const response = await fetch(url, { credentials: 'omit', redirect: 'error', referrerPolicy: 'no-referrer', signal })
  const media = (response.headers.get('content-type') || '').split(';')[0].trim()
  const types: Record<string, string> = { 'image/png':'png', 'image/jpeg':'jpg', 'image/webp':'webp', 'image/avif':'avif' }
  if (media === 'image/svg+xml' && new URL(url).origin === window.location.origin) types[media] = 'svg'
  if (!response.ok || !types[media] || !response.body) { await response.body?.cancel().catch(() => {}); throw new Error('Image download unavailable') }
  const chunks: Uint8Array[] = []; let bytes = 0
  const reader = response.body.getReader()
  try {
    while (true) { const chunk = await reader.read(); if (chunk.done) break; bytes += chunk.value.byteLength; if (bytes > 25_000_000) throw new Error('Image download too large'); chunks.push(chunk.value) }
  } finally { await reader.cancel().catch(() => {}); reader.releaseLock() }
  if (!bytes) throw new Error('Empty image')
  const blob = new Blob(chunks, { type: media }), local = URL.createObjectURL(blob)
  try { const a = document.createElement('a'); a.href = local; a.download = filename.replace(/[^a-zA-Z0-9_-]/g, '-') + '.' + types[media]; a.click() }
  finally { setTimeout(() => URL.revokeObjectURL(local), 1000) }
}
