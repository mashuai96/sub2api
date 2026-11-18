export interface AccountSmallInputSettings {
  enabled: boolean
  threshold: number
}

export const SMALL_INPUT_DEFAULT_THRESHOLD = 500
export const SMALL_INPUT_MAX_THRESHOLD = 1_000_000
export const SMALL_INPUT_ENABLED_KEY = 'openai_small_input_guard_enabled'
export const SMALL_INPUT_THRESHOLD_KEY = 'openai_small_input_guard_threshold'

const validThreshold = (n: unknown): n is number =>
  typeof n === 'number' && Number.isSafeInteger(n) && n >= 1 && n <= SMALL_INPUT_MAX_THRESHOLD

export function smallInputSettingsFromExtra(extra?: Record<string, unknown> | null): AccountSmallInputSettings {
  const threshold = extra?.[SMALL_INPUT_THRESHOLD_KEY]
  return {
    enabled: extra?.[SMALL_INPUT_ENABLED_KEY] === true,
    threshold: validThreshold(threshold) ? threshold : SMALL_INPUT_DEFAULT_THRESHOLD
  }
}

export function smallInputSettingsError(settings: AccountSmallInputSettings): string | null {
  return settings.enabled && !validThreshold(settings.threshold) ? 'admin.accounts.smallInput.invalidThreshold' : null
}

export function applySmallInputSettings(extra: Record<string, unknown>, settings: AccountSmallInputSettings): Record<string, unknown> {
  if (smallInputSettingsError(settings)) throw new Error('Invalid small-input threshold')
  return {
    ...extra,
    [SMALL_INPUT_ENABLED_KEY]: settings.enabled,
    [SMALL_INPUT_THRESHOLD_KEY]: validThreshold(settings.threshold) ? settings.threshold : SMALL_INPUT_DEFAULT_THRESHOLD
  }
}
