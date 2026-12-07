/** Browser-local, account-separated records. Callers serialize only approved
 * conversation fields and key IDs; API credentials never belong in this store. */
export const PLAYGROUND_HISTORY_PREFIX = 'riyue.playground.v1.'
const MAX_RECORD = 1_500_000
const MAX_TOTAL = 4_000_000
export type HistoryKind = 'chat' | 'images'
type Stored = { version: 1; updatedAt: number; data: unknown }

function prefix(userId: number, kind: HistoryKind) {
  if (!Number.isSafeInteger(userId) || userId <= 0) throw new Error('History owner is unavailable')
  return `${PLAYGROUND_HISTORY_PREFIX}${userId}.${kind}.`
}

export function readPlaygroundHistory(userId: number, kind: HistoryKind): Array<{ id: string; updatedAt: number; data: unknown }> {
  const base = prefix(userId, kind), rows = []
  for (let i = 0; i < localStorage.length; i++) {
    const name = localStorage.key(i)
    if (!name?.startsWith(base)) continue
    const raw = localStorage.getItem(name)
    if (!raw || raw.length > MAX_RECORD) continue
    try {
      const value = JSON.parse(raw) as Stored
      if (value.version === 1 && Number.isFinite(value.updatedAt) && value.data && typeof value.data === 'object') rows.push({ id: name.slice(base.length), updatedAt: value.updatedAt, data: value.data })
    } catch { /* Do not delete or overwrite unreadable historical records. */ }
  }
  return rows.sort((a, b) => b.updatedAt - a.updatedAt).slice(0, 300)
}

export function savePlaygroundHistory(userId: number, kind: HistoryKind, id: string, data: unknown) {
  if (!/^[a-zA-Z0-9_-]{1,80}$/.test(id)) throw new Error('Invalid history ID')
  const name = prefix(userId, kind) + id, previous = localStorage.getItem(name)
  const payload = JSON.stringify(data)
  if (previous) {
    try { if (JSON.stringify((JSON.parse(previous) as Stored).data) === payload) return } catch { /* explicit update owns this ID */ }
  }
  const value = JSON.stringify({ version: 1, updatedAt: Date.now(), data })
  if (value.length > MAX_RECORD) throw new Error('History record is too large')
  let total = value.length
  for (let i = 0; i < localStorage.length; i++) {
    const key = localStorage.key(i)
    if (key?.startsWith(PLAYGROUND_HISTORY_PREFIX) && key !== name) total += localStorage.getItem(key)?.length || 0
  }
  if (total > MAX_TOTAL) throw new Error('History storage is full')
  localStorage.setItem(name, value)
}

export function deletePlaygroundHistory(userId: number, kind: HistoryKind, id: string) {
  if (!/^[a-zA-Z0-9_-]{1,80}$/.test(id)) throw new Error('Invalid history ID')
  localStorage.removeItem(prefix(userId, kind) + id)
}

export function preferredPlaygroundModel(models: string[], preferred: string, current = '') {
  return models.includes(current) ? current : models.includes(preferred) ? preferred : (models[0] || '')
}
