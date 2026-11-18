import { beforeEach, describe, expect, it, vi } from 'vitest'
import { getSettings, updateSettings, type SystemSettings, type UpdateSettingsRequest } from '@/api/admin/settings'

const { get, put } = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: { get, put } }))

beforeEach(() => { vi.clearAllMocks() })

describe('global usage view default settings API', () => {
  it.each(['legacy_2_19_4', 'latest'] as const)('reads %s through the administrator settings endpoint', async mode => {
    const settings: Partial<SystemSettings> = { usage_view_default: mode }
    get.mockResolvedValueOnce({ data: settings })

    expect(await getSettings()).toEqual(settings)
    expect(get).toHaveBeenCalledTimes(1)
    expect(get).toHaveBeenCalledWith('/admin/settings')
    expect(put).not.toHaveBeenCalled()
  })

  it.each(['legacy_2_19_4', 'latest'] as const)('saves %s with the normal system settings payload', async mode => {
    const payload: UpdateSettingsRequest = { usage_view_default: mode, site_name: 'Fixture site' }
    const settings: Partial<SystemSettings> = { ...payload }
    put.mockResolvedValueOnce({ data: settings })

    expect(await updateSettings(payload)).toEqual(settings)
    expect(put).toHaveBeenCalledTimes(1)
    expect(put).toHaveBeenCalledWith('/admin/settings', payload)
    expect(get).not.toHaveBeenCalled()
  })

  it('preserves omission for unrelated settings updates and older backend responses', async () => {
    const settings: Partial<SystemSettings> = { site_name: 'Older backend' }
    get.mockResolvedValueOnce({ data: settings })
    expect(await getSettings()).not.toHaveProperty('usage_view_default')
    put.mockResolvedValueOnce({ data: settings })
    await updateSettings({ site_name: settings.site_name })
    expect(put).toHaveBeenCalledTimes(1)
    expect(put).toHaveBeenCalledWith('/admin/settings', { site_name: settings.site_name })
  })
})
