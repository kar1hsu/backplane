import type { DictionaryDetail, DictionaryItem } from './api'

type DraftItem = Pick<DictionaryItem, 'value' | 'enabled'> & { originalValue?: string }

export function dictionaryChanges(detail: DictionaryDetail, enabled: boolean, items: DraftItem[]) {
  const disableCategory = detail.record.enabled && !enabled
  const byOriginal = new Map(items.map(item => [item.originalValue, item]))
  const current = new Map(items.map(item => [item.value, item]))
  const reasons = new Map<string, string>()
  for (const old of detail.items) {
    const next = byOriginal.get(old.value) ?? current.get(old.value)
    if (!next) reasons.set(old.value, '移除选项')
    else if (old.value !== next.value) reasons.set(old.value, '改为 ' + next.value)
    else if (old.enabled && !next.enabled) reasons.set(old.value, '停用选项')
  }
  if (disableCategory || reasons.size) return { disableCategory, reasons }
}

interface ReferenceRow {
  item: string
  reason?: string
  count?: number
  name?: string
  key?: string
  enabled?: boolean
}

export interface DictionaryUsage {
  total: number
  restricted: boolean
  rows: ReferenceRow[]
}

// Compare the visible impact, including changes that leave the total unchanged.
// A restricted response only exposes counts per item.
export function needsDictionaryConfirmation(previous?: DictionaryUsage, latest?: DictionaryUsage) {
  if (!latest) return !!previous?.total
  if (!previous || previous.total !== latest.total || previous.restricted !== latest.restricted ||
      previous.rows.length !== latest.rows.length) return true
  return latest.rows.some((row, index) => {
    const old = previous.rows[index]
    return row.key !== old.key || row.name !== old.name || row.enabled !== old.enabled ||
      row.item !== old.item || row.count !== old.count || row.reason !== old.reason
  })
}

// With no draft changes, include every binding, including legacy values
// that no longer match an item. A category shutdown affects these too.
export function dictionaryUsage(detail: DictionaryDetail, changes?: ReturnType<typeof dictionaryChanges>): DictionaryUsage | undefined {
  const refs = detail.references
  if (!refs?.total) return
  const labels = new Map(detail.items.map(item => [item.value, item.label + '（' + item.value + '）']))
  const rows: ReferenceRow[] = []
  let total = 0
  function add(value: string, count: number, config?: { name: string; key: string; enabled: boolean }) {
    if (!count) return
    const reason = changes?.reasons.get(value) ?? (changes?.disableCategory ? '停用分类' : undefined)
    if (changes && !reason) return
    total += count
    rows.push({ ...config, item: labels.get(value) ?? '旧值（已无匹配项）', count, reason })
  }

  if (refs.configs) {
    for (const config of refs.configs) add(config.item ?? '', 1, config)
  } else {
    let unmatched = refs.total
    for (const [value, count] of Object.entries(refs.item_counts)) {
      add(value, count)
      unmatched -= count
    }
    if (unmatched > 0) add('', unmatched)
  }
  if (total) return { total, restricted: !refs.configs, rows }
}
