import { useI18n } from 'vue-i18n'

/** Product copy follows the selected locale without changing shared legacy keys. */
export function useWorkspaceLabels() {
  const { locale } = useI18n()
  const w = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
  return { w }
}
