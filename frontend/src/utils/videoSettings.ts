export interface VideoSettingsForm {
  protocol: string
  concurrency: number
  config: string
  capabilities?: string
  sourceID?: string
}

export const defaultVideoProtocolConfig = {
  submit_path: '/jobs', query_path: '/jobs/{id}', task_id_path: 'data.id',
  status_path: 'data.status', url_path: 'data.video.url', duration_path: 'data.duration',
  resolution_path: 'data.resolution', progress_path: 'data.progress', error_path: 'error.message',
  statuses: { pending: 'processing', done: 'succeeded', error: 'failed' },
  fields: { model: 'model', prompt: 'prompt', duration: 'duration', resolution: 'resolution', image: 'image' },
  min_duration: 1, max_duration: 15, default_duration: 8
}

export function videoSettingsFromAccount(account?: { credentials?: Record<string, unknown>; extra?: Record<string, unknown> } | null): VideoSettingsForm {
  const config = account?.credentials?.video_protocol_config
  return {
    protocol: String(account?.credentials?.video_protocol ?? ''),
    concurrency: Number(account?.extra?.video_concurrency ?? 0),
    capabilities: JSON.stringify(account?.credentials?.video_model_capabilities ?? [], null, 2),
    sourceID: String(account?.credentials?.video_adaptation_source_id || ((account?.credentials?.video_model_capabilities as unknown[] | undefined)?.length ? '__legacy' : '')),
    config: typeof config === 'string' ? config : JSON.stringify(config ?? defaultVideoProtocolConfig, null, 2)
  }
}

export function applyVideoSettings<T extends { credentials?: Record<string, unknown>; extra?: Record<string, unknown> }>(payload: T, form: VideoSettingsForm): T {
  if (!Number.isInteger(form.concurrency) || form.concurrency < 0) throw new Error('视频在途上限必须为非负整数')
  const credentials = { ...payload.credentials, video_protocol: form.protocol } as Record<string, unknown>
  if (form.sourceID !== undefined) {
    if (form.protocol && form.sourceID && form.sourceID !== '__legacy') credentials.video_adaptation_source_id = form.sourceID
    else delete credentials.video_adaptation_source_id
  }
  if (form.capabilities !== undefined) {
    const profiles = JSON.parse(form.capabilities || '[]')
    if (!Array.isArray(profiles) || profiles.length > 100 || profiles.some(p => !p || typeof p !== 'object' || Array.isArray(p) || typeof p.model !== 'string' || !p.model.trim())) throw new Error('模型能力必须为包含 model 的 JSON 对象数组')
    credentials.video_model_capabilities = profiles
  }
  if (form.protocol === 'json_video') {
    const config = JSON.parse(form.config)
    if (!config || typeof config !== 'object' || Array.isArray(config)) throw new Error('协议配置必须为 JSON 对象')
    credentials.video_protocol_config = config
  } else {
    delete credentials.video_protocol_config
  }
  return { ...payload, credentials, extra: { ...payload.extra, video_concurrency: form.concurrency } }
}
