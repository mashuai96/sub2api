// @vitest-environment node
import { afterEach, describe, expect, it, vi } from 'vitest'
import { gatewayRequest, listKeyModels, readGatewayJSON, streamResponse, GatewayRequestError } from '../workspaceGateway'

vi.mock('../url', () => ({ buildGatewayUrl: (path: string) => 'https://gateway.example' + path }))
const encoder = new TextEncoder()
const event = (value: object) => 'data: ' + JSON.stringify(value) + '\r\n\r\n'
const done = event({ type: 'response.completed', response: { status: 'completed' } })

function response(parts: Array<string | Uint8Array>, close = true) {
  const cancel = vi.fn()
  const stream = new ReadableStream<Uint8Array>({
    start(controller) { parts.forEach(p => controller.enqueue(typeof p === 'string' ? encoder.encode(p) : p)); if (close) controller.close() },
    cancel,
  })
  return { value: new Response(stream, { headers: { 'Content-Type': 'text/event-stream', 'X-Request-ID': 'test-request' } }), cancel }
}
afterEach(() => { vi.unstubAllGlobals() })

describe('customer workspace gateway requests', () => {
  it('uses only approved paths and omits cookies, redirects and automatic retries', async () => {
    const fetch = vi.fn().mockResolvedValue(new Response('{}')); vi.stubGlobal('fetch', fetch)
    await gatewayRequest('/v1/models', 'fixture-key')
    expect(fetch).toHaveBeenCalledWith('https://gateway.example/v1/models', expect.objectContaining({ credentials: 'omit', redirect: 'error', method: 'GET', cache: 'no-store' }))
    expect(fetch.mock.calls[0][1].headers.Authorization).toBe('Bearer fixture-key')
    await expect(gatewayRequest('https://other.example/v1/models', 'fixture-key')).rejects.toThrow('Invalid')
    await expect(gatewayRequest('/api/v1/admin/users', 'fixture-key')).rejects.toThrow('Invalid')
    await expect(gatewayRequest('/v1/models', 'fixture\r\nkey')).rejects.toThrow('Invalid')
    expect(fetch).toHaveBeenCalledTimes(1)
  })
  it('deduplicates model IDs and does not return non-model objects', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({ data: [{ id: 'b' }, { id: 'a' }, { id: 'a' }, {}, null] }))))
    expect(await listKeyModels('fixture-key')).toEqual(['a', 'b'])
  })
  it.each([400, 401, 409, 429, 500, 503])('does not replay HTTP %i or expose its response body', async status => {
    const fetch = vi.fn().mockResolvedValue(new Response('PRIVATE-UPSTREAM-TEXT', { status })); vi.stubGlobal('fetch', fetch)
    await expect(gatewayRequest('/v1/responses', 'fixture-key', { body: {} })).rejects.toMatchObject({ status, uncertain: true })
    expect(fetch).toHaveBeenCalledTimes(1)
  })
  it('retains uncertainty when the connection fails after submission', async () => {
    const fetch = vi.fn().mockRejectedValue(new Error('PRIVATE')); vi.stubGlobal('fetch', fetch)
    await expect(gatewayRequest('/v1/responses', 'fixture-key', { body: {} })).rejects.toMatchObject({ uncertain: true })
    expect(fetch).toHaveBeenCalledTimes(1)
  })
  it('handles UTF-8 and CRLF split at every byte boundary', async () => {
    const wire = encoder.encode(event({ type: 'response.output_text.delta', delta: '你好 🌙' }) + done)
    const stream = response(Array.from(wire, byte => new Uint8Array([byte])))
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(stream.value))
    let output = ''
    const result = await streamResponse('fixture-key', 'model-a', [{ role: 'user', content: 'hello' }], s => { output += s }, new AbortController().signal)
    expect(output).toBe('你好 🌙'); expect(result.requestId).toBe('test-request')
  })
  it('finishes on the explicit terminal event even if the peer leaves the stream open', async () => {
    const stream = response([event({ type: 'response.output_text.delta', delta: 'ok' }), done], false)
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(stream.value))
    await streamResponse('fixture-key', 'model-a', [], vi.fn(), new AbortController().signal)
    expect(stream.cancel).toHaveBeenCalledTimes(1)
  })
  it.each(['data: [DONE]\n\n', '', event({ type: 'response.incomplete' }), event({ type: 'response.failed' }), 'data: not-json\n\n'])('does not mark a missing or failed terminal result as completed', async wire => {
    const fetch = vi.fn().mockResolvedValue(response([wire]).value); vi.stubGlobal('fetch', fetch)
    await expect(streamResponse('fixture-key', 'model-a', [], vi.fn(), new AbortController().signal)).rejects.toBeInstanceOf(GatewayRequestError)
    expect(fetch).toHaveBeenCalledTimes(1)
  })
  it('bounds JSON before materializing an oversized result', async () => {
    await expect(readGatewayJSON(new Response('x'.repeat(2_500_001)))).rejects.toThrow('display limit')
  })
  it('sends a plain-text conversation without embedding credentials in its body', async () => {
    const fetch = vi.fn().mockResolvedValue(response([done]).value); vi.stubGlobal('fetch', fetch)
    await streamResponse('fixture-key', 'model-a', [{ role: 'user', content: '<script>text</script>' }], vi.fn(), new AbortController().signal)
    const body = JSON.parse(fetch.mock.calls[0][1].body)
    expect(body).toEqual({ model: 'model-a', input: [{ role: 'user', content: '<script>text</script>' }], stream: true, store: false })
    expect(fetch.mock.calls[0][1].body).not.toContain('fixture-key')
  })
  it('sends only explicit model parameters and reads reported usage plus reasoning summary', async () => {
    const summary = vi.fn(), delta = vi.fn()
    const final = event({ type:'response.completed', response:{ id:'resp-fixture', status:'completed', usage:{ input_tokens:120, output_tokens:50, input_tokens_details:{cached_tokens:80}, output_tokens_details:{reasoning_tokens:12} } } })
    const fetch = vi.fn().mockResolvedValue(response([event({type:'response.reasoning_summary_text.delta',delta:'A short summary.'}),event({type:'response.output_text.delta',delta:'Answer'}),final]).value); vi.stubGlobal('fetch',fetch)
    const result=await streamResponse('fixture-key','model-a',[],delta,new AbortController().signal,{instructions:' Be concise. ',temperature:.6,maxOutputTokens:2048,reasoningEffort:'medium',onReasoning:summary})
    const body=JSON.parse(fetch.mock.calls[0][1].body)
    expect(body).toMatchObject({instructions:'Be concise.',temperature:.6,max_output_tokens:2048,reasoning:{effort:'medium'},store:false})
    expect(body).not.toHaveProperty('previous_response_id')
    expect(summary).toHaveBeenCalledWith('A short summary.');expect(delta).toHaveBeenCalledWith('Answer')
    expect(result).toMatchObject({responseId:'resp-fixture',usage:{inputTokens:120,outputTokens:50,cachedTokens:80,reasoningTokens:12}})
    expect(result.firstTokenMs).toBeGreaterThanOrEqual(0)
    expect(fetch).toHaveBeenCalledTimes(1)
  })
  it('does not invent missing or invalid token counts', async()=>{
    vi.stubGlobal('fetch',vi.fn().mockResolvedValue(response([event({type:'response.completed',response:{status:'completed',usage:{input_tokens:'100',output_tokens:-1}}})]).value))
    const result=await streamResponse('fixture-key','model-a',[],vi.fn(),new AbortController().signal)
    expect(result.usage?.inputTokens).toBeUndefined();expect(result.usage?.outputTokens).toBeUndefined();expect(result.firstTokenMs).toBeUndefined()
  })
  it.each([{temperature:NaN},{temperature:3},{maxOutputTokens:1},{maxOutputTokens:1.5}])('rejects invalid parameters before dispatch',async options=>{
    const fetch=vi.fn();vi.stubGlobal('fetch',fetch)
    await expect(streamResponse('fixture-key','model-a',[],vi.fn(),new AbortController().signal,options)).rejects.toThrow('Invalid')
    expect(fetch).not.toHaveBeenCalled()
  })
})
