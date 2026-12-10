import type { ComputedRef, InjectionKey } from 'vue'

// Vue context follows teleported dialogs without changing permissions or routes.
export const managementAppearanceKey: InjectionKey<ComputedRef<boolean>> = Symbol('management-appearance')
export const customerAppearanceKey: InjectionKey<ComputedRef<boolean>> = Symbol('customer-appearance')
