import { buildGatewayUrl } from './url'
/** Browser requests use the app gateway, never an arbitrary supplied URL. */
export class GatewayRequestError extends Error {
  constructor(message: string, public status = 0, public requestId = '', public uncertain = false) {
    super(message)
  }
}

const allowedPaths = /^(?:\/v1\/(?:models|responses|images\/batches\/models|images\/generations\/async|images\/tasks\/[A-Za-z0-9_-]+(?:\/content\/(?:[0-9]|1[0-5]))?)|\/api\/mcp\/image)$/
export async function gatewayRequest(path: string, key: string, options: { body?: unknown; signal?: AbortSignal } = {}) {
  if (!allowedPaths.test(path) || !key || /[\r\n]/.test(key)) throw new Error('Invalid gateway request')
  const write = options.body !== undefined
  let response: Response
  try {
    response = await fetch(buildGatewayUrl(path), {
      method: write ? 'POST' : 'GET', credentials: 'omit', redirect: 'error', cache: 'no-store',
      headers: { Authorization: 'Bearer ' + key, Accept: 'application/json, text/event-stream', ...(write ? { 'Content-Type': 'application/json' } : {}), ...(path === '/api/mcp/image' ? { 'MCP-Protocol-Version': '2025-06-18' } : {}) },
      body: write ? JSON.stringify(options.body) : undefined, signal: options.signal,
    })
  } catch {
    throw new GatewayRequestError('Connection interrupted. Check request history before submitting again.', 0, '', write)
  }
  if (!response.ok) {
    // Never render an upstream body that may include credentials or request content.
    await response.body?.cancel().catch(() => {})
    throw new GatewayRequestError('Gateway returned HTTP ' + response.status, response.status, response.headers.get('x-request-id') || '', write)
  }
  return response
}

export async function listKeyModels(key: string, signal?: AbortSignal): Promise<string[]> {
  const response = await gatewayRequest('/v1/models', key, { signal })
  const value = await readGatewayJSON(response)
  if (!Array.isArray(value.data)) throw new Error('Invalid model catalog')
  return [...new Set<string>(value.data.filter((m: { id?: unknown }) => typeof m?.id === 'string').map((m: { id: string }) => m.id))].sort()
}

export async function readGatewayJSON(response: Response): Promise<any> {
  if (!response.body) throw new Error('Missing JSON response')
  const reader=response.body.getReader(),decoder=new TextDecoder()
  let text='',bytes=0
  try { while(true){const chunk=await reader.read();if(chunk.done)break;bytes+=chunk.value.byteLength;if(bytes>2_500_000)throw new Error('Response exceeds the display limit');text+=decoder.decode(chunk.value,{stream:true})}return JSON.parse(text+decoder.decode()) }
  finally { await reader.cancel().catch(()=>{});reader.releaseLock() }
}

export type ChatMessage = { role: 'user' | 'assistant'; content: string }
export type ResponseUsage = { inputTokens?: number; outputTokens?: number; cachedTokens?: number; reasoningTokens?: number }
export type StreamOptions = {
  instructions?: string
  temperature?: number
  maxOutputTokens?: number
  reasoningEffort?: 'low' | 'medium' | 'high'
  onReasoning?: (delta: string) => void
}
export type StreamResult = { requestId: string; responseId?: string; usage?: ResponseUsage; elapsedMs: number; firstTokenMs?: number }
export async function streamResponse(key: string, model: string, messages: ChatMessage[], onDelta: (delta: string) => void, signal: AbortSignal, options: StreamOptions = {}): Promise<StreamResult> {
  const body: Record<string, unknown> = { model, input: messages, stream: true, store: false }
  if (options.instructions?.trim()) body.instructions = options.instructions.trim().slice(0, 20000)
  if (options.temperature != null) {
    if (!Number.isFinite(options.temperature) || options.temperature < 0 || options.temperature > 2) throw new Error('Invalid temperature')
    body.temperature = options.temperature
  }
  if (options.maxOutputTokens != null) {
    if (!Number.isInteger(options.maxOutputTokens) || options.maxOutputTokens < 16 || options.maxOutputTokens > 128000) throw new Error('Invalid output limit')
    body.max_output_tokens = options.maxOutputTokens
  }
  if (options.reasoningEffort) {
    if (!['low', 'medium', 'high'].includes(options.reasoningEffort)) throw new Error('Invalid reasoning effort')
    body.reasoning = { effort: options.reasoningEffort }
  }
  const startedAt = performance.now()
  const response = await gatewayRequest('/v1/responses', key, { body, signal })
  const requestId = response.headers.get('x-request-id') || ''
  if (!response.headers.get('content-type')?.includes('text/event-stream') || !response.body) { await response.body?.cancel().catch(()=>{});throw new GatewayRequestError('Expected an event stream. Check request history.', response.status, requestId, true) }
  const reader = response.body.getReader(), decoder = new TextDecoder()
  let buffer = '', completed = false, outputLength = 0, firstTokenMs: number | undefined
  let responseId: string | undefined, usage: ResponseUsage | undefined
  const count = (n: unknown) => typeof n === 'number' && Number.isFinite(n) && n >= 0 ? n : undefined
  const consume = (frame: string) => {
    const raw = frame.split('\n').filter(line => line.startsWith('data:')).map(line => line.slice(5).trimStart()).join('\n')
    if (!raw || raw === '[DONE]') return
    let event: { type?: string; delta?: string; response?: { id?: string; status?: string; usage?: { input_tokens?: unknown; output_tokens?: unknown; input_tokens_details?: { cached_tokens?: unknown }; output_tokens_details?: { reasoning_tokens?: unknown } } } }
    try { event = JSON.parse(raw) } catch { throw new GatewayRequestError('Invalid event stream.', 200, requestId, true) }
    if (event.type === 'response.output_text.delta' && typeof event.delta === 'string') {
      if (event.delta && firstTokenMs == null) firstTokenMs = performance.now() - startedAt
      outputLength += event.delta.length
      if (outputLength > 2_000_000) throw new GatewayRequestError('Response exceeds the display limit.', 200, requestId, true)
      onDelta(event.delta)
    }
    if (event.type === 'response.reasoning_summary_text.delta' && typeof event.delta === 'string') {
      outputLength += event.delta.length
      if (outputLength > 2_000_000) throw new GatewayRequestError('Response exceeds the display limit.', 200, requestId, true)
      options.onReasoning?.(event.delta)
    }
    if (event.type === 'response.completed' && event.response?.status === 'completed') {
      completed = true
      responseId = typeof event.response.id === 'string' ? event.response.id : undefined
      const u = event.response.usage
      if (u && typeof u === 'object') usage = { inputTokens: count(u.input_tokens), outputTokens: count(u.output_tokens), cachedTokens: count(u.input_tokens_details?.cached_tokens), reasoningTokens: count(u.output_tokens_details?.reasoning_tokens) }
    }
    if (['error', 'response.failed', 'response.incomplete'].includes(event.type || '')) throw new GatewayRequestError('The response did not complete. Check request history.', 200, requestId, true)
  }
  try {
    while (true) {
      const next = await reader.read()
      if (next.done) break
      buffer = (buffer + decoder.decode(next.value, { stream: true })).replace(/\r\n/g, '\n')
      if (buffer.length > 2_000_000) throw new GatewayRequestError('Event exceeds display limit.', 200, requestId, true)
      let boundary: number
      while ((boundary = buffer.indexOf('\n\n')) >= 0) {
        consume(buffer.slice(0, boundary)); buffer = buffer.slice(boundary + 2)
        if(completed)break
      }
      if(completed)break
    }
    buffer += decoder.decode()
    if (!completed && buffer.trim()) consume(buffer)
    if (!completed) throw new GatewayRequestError('Stream ended without a completed response.', 200, requestId, true)
    return { requestId, responseId, usage, elapsedMs: performance.now() - startedAt, firstTokenMs }
  } catch (error) {
    if (error instanceof GatewayRequestError) throw error
    throw new GatewayRequestError('Stream interrupted. Check request history before submitting again.', 0, requestId, true)
  } finally { await reader.cancel().catch(() => {}); reader.releaseLock() }
}
