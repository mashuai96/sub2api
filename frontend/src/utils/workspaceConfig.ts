import { escapeTomlBasicString } from './codexQuickConfig'

export type WorkspaceTool = 'Codex' | 'Claude Code' | 'Gemini CLI' | 'OpenCode' | 'Cursor' | 'CC Switch'
export type WorkspaceOS = 'windows' | 'unix'

/** Format only; no filesystem writes or HTTP requests. */
export function workspaceConfiguration(input: {
  tool: WorkspaceTool; os: WorkspaceOS; baseUrl: string; model: string; platform?: string; key?: string
}): { filename: string; content: string } {
  const u = new URL(input.baseUrl)
  if (!['http:', 'https:'].includes(u.protocol) || u.username || u.password || u.search || u.hash) throw new Error('Invalid API address')
  const root = u.href.replace(/\/+$/, '').replace(/\/v1$/i, '')
  const nativeRoot = input.platform === 'antigravity' && !root.endsWith('/antigravity') ? root + '/antigravity' : root
  const base = root + '/v1', key = input.key || 'YOUR_RIYUE_API_KEY'
  const quote = (s: string) => input.os === 'windows' ? "'" + s.replace(/'/g, "''") + "'" : "'" + s.replace(/'/g, "'\\''") + "'"
  const env = (name: string, value: string) => (input.os === 'windows' ? '$env:' + name + ' = ' : 'export ' + name + '=') + quote(value)
  if (input.tool === 'Codex') return {
    filename: 'codex-connection.txt',
    content: '# Terminal / 终端\n' + env('RIYUE_API_KEY', key) + '\n\n# Merge into ~/.codex/config.toml / 合入现有配置\n' +
      'model_provider = "riyue"\nmodel = "' + escapeTomlBasicString(input.model) + '"\n\n[model_providers.riyue]\nname = "Riyue"\nbase_url = "' + escapeTomlBasicString(base) + '"\nenv_key = "RIYUE_API_KEY"\nwire_api = "responses"\n'
  }
  if (input.tool === 'Claude Code') return {filename: 'claude-connection.txt', content: [env('ANTHROPIC_BASE_URL', nativeRoot), env('ANTHROPIC_AUTH_TOKEN', key), env('ANTHROPIC_MODEL', input.model), 'claude'].join('\n')}
  if (input.tool === 'Gemini CLI') return {filename: 'gemini-connection.txt', content: [env('GOOGLE_GEMINI_BASE_URL', nativeRoot), env('GEMINI_API_KEY', key), env('GEMINI_MODEL', input.model), 'gemini'].join('\n')}
  if (input.tool === 'OpenCode') return {filename: 'opencode-connection.json', content: JSON.stringify({provider:{riyue:{npm:'@ai-sdk/openai-compatible', name:'Riyue', options:{baseURL:base,apiKey:key},models:{[input.model]:{name:input.model}}}},model:'riyue/'+input.model},null,2)}
  return {filename: 'connection.txt', content: ['Provider: OpenAI Compatible','Base URL: '+base,'API Key: '+key,'Model: '+input.model].join('\n')}
}
