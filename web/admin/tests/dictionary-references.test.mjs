import assert from 'node:assert/strict'
import test from 'node:test'
import { dictionaryChanges, dictionaryUsage } from '../src/features/system/settings/dictionary-references.ts'

const detail = {
  record: { id: 5, enabled: true, revision: 3 },
  items: [
    { value: 'A', label: '大写', enabled: true },
    { value: 'a', label: '小写', enabled: true },
    { value: 'B', label: '未引用', enabled: true },
    { value: 'old', label: '已停用', enabled: false },
  ],
  references: {
    total: 4, item_counts: { A: 1, a: 1, B: 0, old: 1 },
    configs: [
      { key: 'order.first', name: '第一项', enabled: true, item: 'A' },
      { key: 'order.second', name: '第二项', enabled: false, item: 'a' },
      { key: 'order.old', name: '旧配置', enabled: true, item: 'old' },
      { key: 'order.unknown', name: '无匹配项', enabled: false },
    ],
  },
}

const draft = () => detail.items.map(item => ({ ...item, originalValue: item.value }))

test('category shutdown includes all bindings, even disabled configs and missing historical choices', () => {
  const changes = dictionaryChanges(detail, false, draft())
  const usage = dictionaryUsage(detail, changes)
  assert.equal(usage.total, 4)
  assert.equal(usage.restricted, false)
  assert.equal(usage.rows[1].enabled, false)
  assert.equal(usage.rows[3].item, '旧值（已无匹配项）')
  assert.ok(usage.rows.every(row => row.reason === '停用分类'))
})

test('edits cover changed stored values, removed choices and disabled choices with case-sensitive matching', () => {
  const rows = draft()
  rows[0].value = 'AA'
  rows[1].enabled = false
  rows.splice(3, 1)
  const changes = dictionaryChanges(detail, true, rows)
  const usage = dictionaryUsage(detail, changes)
  assert.equal(usage.total, 3)
  assert.deepEqual(usage.rows.map(row => [row.key, row.reason]), [
    ['order.first', '改为 AA'],
    ['order.second', '停用选项'],
    ['order.old', '移除选项'],
  ])
})

test('label, sort and new choices need no preview, and unreferenced edits need no confirmation', () => {
  const rows = draft()
  rows[0].label = '说明'
  rows[1].sort = 99
  rows.push({ value: 'new', enabled: true })
  assert.equal(dictionaryChanges(detail, true, rows), undefined)
  rows[2].enabled = false
  const changes = dictionaryChanges(detail, true, rows)
  assert.ok(changes)
  assert.equal(dictionaryUsage(detail, changes), undefined)
  assert.equal(dictionaryUsage({ ...detail, references: undefined }, changes), undefined)
})

test('restricted previews count only affected bindings and fall back to totals for historical choices', () => {
  const restricted = { ...detail, references: { ...detail.references, configs: null } }
  const all = dictionaryUsage(restricted)
  assert.equal(all.total, 4)
  assert.ok(all.restricted)
  assert.ok(all.rows.every(row => !row.key && !row.name))
  assert.equal(all.rows.at(-1).item, '旧值（已无匹配项）')
  const rows = draft()
  rows[0].enabled = false
  const latest = { ...restricted, references: { total: 5, item_counts: { A: 2, a: 1, B: 0, old: 1 }, configs: null } }
  const impact = dictionaryUsage(latest, dictionaryChanges(detail, true, rows))
  assert.equal(impact.total, 2)
  assert.deepEqual(impact.rows, [{ item: '大写（A）', count: 2, reason: '停用选项' }])
})
