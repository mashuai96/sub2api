import { apiClient } from './client'
export type ChangeKind = 'added' | 'removed' | 'price'
export interface PriceChange { field: string; spec?: string; unit: string; before: number | null; after: number | null }
export interface CatalogueChange { id: number; kind: ChangeKind; group_id: number; group_name: string; model: string; platform: string; created_at: string; changes: PriceChange[] }
export interface CatalogueFeed { items: CatalogueChange[]; counts: Record<ChangeKind, number>; unread: Record<ChangeKind, number>; read_through: number; latest_id: number; next_cursor: number; checked_at: string | null }
export async function getCatalogueChanges(params: { kind?: ChangeKind; before?: number; limit?: number; read_through?: number }, signal?: AbortSignal) {
  return (await apiClient.get<CatalogueFeed>('/model-plaza/changes', { params, signal })).data
}
export async function readCatalogueChanges(through_id: number) {
  await apiClient.post('/model-plaza/changes/read', { through_id })
}
