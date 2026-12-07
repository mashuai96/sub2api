import { describe, expect, it } from 'vitest'
import { workspaceConfiguration } from '../workspaceConfig'
import { buildCodexQuickConfigToml } from '../codexQuickConfig'
import { buildCcSwitchImportDeeplink } from '../ccswitchImport'

const base = { os: 'unix' as const, baseUrl: 'https://gateway.example/v1/', model: 'exact-model', key: 'fixture-key' }
describe('workspace configuration uses selected settings', () => {
  it('keeps root and v1 URLs correct for each client', () => {
    expect(workspaceConfiguration({ ...base, tool: 'Codex' }).content).toContain('https://gateway.example/v1')
    expect(workspaceConfiguration({ ...base, tool: 'Codex' }).content).not.toContain('/v1/v1')
    for (const tool of ['Claude Code', 'Gemini CLI'] as const) {
      const config = workspaceConfiguration({ ...base, tool }).content
      expect(config).toContain("'https://gateway.example'")
      expect(config).not.toContain('/v1')
    }
  })
  it('uses the selected model in shell, TOML, JSON, quick setup and CC Switch', () => {
    for (const tool of ['Codex', 'Claude Code', 'Gemini CLI', 'OpenCode', 'Cursor', 'CC Switch'] as const) expect(workspaceConfiguration({ ...base, tool }).content).toContain('exact-model')
    expect(JSON.parse(workspaceConfiguration({ ...base, tool: 'OpenCode' }).content).model).toBe('riyue/exact-model')
    expect(buildCodexQuickConfigToml({ ...base, apiKey: 'fixture-key', platform: 'openai' })).toContain('model = "exact-model"')
    const link = buildCcSwitchImportDeeplink({ ...base, apiKey: 'fixture-key', platform: 'openai', clientType: 'claude', providerName: 'Riyue', usageScript: '' })
    expect(new URL(link).searchParams.get('model')).toBe('exact-model')
  })
  it('quotes shell input without executable substitution or broken apostrophes', () => {
    const model = "model'$(whoami)"
    expect(workspaceConfiguration({ ...base, tool: 'Claude Code', model }).content).toContain("'model'\\''$(whoami)'")
    expect(workspaceConfiguration({ ...base, tool: 'Claude Code', os: 'windows', model }).content).toContain("'model''$(whoami)'")
  })
  it('preserves Antigravity native paths and rejects credential-bearing URL input', () => {
    expect(workspaceConfiguration({ ...base, tool: 'Gemini CLI', platform: 'antigravity' }).content).toContain('https://gateway.example/antigravity')
    for (const baseUrl of ['javascript:alert(1)', 'https://user:pass@gateway.example', 'https://gateway.example/?secret=a']) {
      expect(() => workspaceConfiguration({ ...base, tool: 'Codex', baseUrl })).toThrow('Invalid')
    }
  })
})
