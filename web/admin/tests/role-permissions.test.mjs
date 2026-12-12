import assert from 'node:assert/strict'
import test from 'node:test'
import { effectivePermissions, flattenMenus, menuChanges, updateSelection } from '../src/views/system/role-permissions.ts'

const root = { id: 1, parent_id: 0, name: '数据中心', type: 0, sort: 1, status: 1, visible: 1 }
const reports = { ...root, id: 2, parent_id: 1, name: '报表', type: 1 }
const exportButton = { ...reports, id: 3, parent_id: 2, type: 2, name: '导出', permission: 'report:export' }
const detail = { ...exportButton, id: 4, name: '详情', permission: 'report:detail' }
const tree = [{ ...root, children: [{ ...reports, children: [exportButton, detail] }] }]
const read = { path: '/reports', method: 'GET', menu_match: true }
const download = { path: '/reports/export', method: 'POST', menu_match: false }
const viewer = { id: 1, name: '查看', code: 'viewer', status: 1, menus: [root, detail], api_rules: [read] }
const editor = { id: 2, name: '编辑', code: 'editor', status: 1, menus: [reports, exportButton, detail], api_rules: [read, download] }
const admin = { ...editor, id: 3, name: '超管', code: 'admin', api_rules: null }

test('menu diff includes automatic ancestors and descendants without granting sibling buttons', () => {
  const menus = flattenMenus(tree)
  const checked = updateSelection(menus, exportButton, [3])
  assert.deepEqual(checked.sort(), [1, 2, 3])
  const diff = menuChanges(menus, [4], checked)
  assert.deepEqual(diff.added.map(menu => menu.id), [1, 2, 3])
  assert.deepEqual(diff.removed, [detail])
  assert.deepEqual(updateSelection(menus, menus[1], [1, 3, 4]), [1])
  assert.deepEqual(updateSelection(menus, menus[0], [2, 3, 4]), [])
  assert.deepEqual(menuChanges(menus, [3, 2], [2, 3, 3]), { added: [], removed: [] })
})

test('role merge builds the visible path across roles and deduplicates button and actual API grants', () => {
  const merged = effectivePermissions([viewer, editor, { ...admin, status: 0 }])
  assert.equal(merged.superAdmin, false)
  assert.deepEqual(flattenMenus(merged.menus).map(menu => menu.id), [1, 2])
  assert.deepEqual(merged.buttons.map(menu => menu.permission), ['report:detail', 'report:export'])
  assert.deepEqual(merged.apis, [
    { method: 'GET', path: '/reports', menuRoles: ['查看', '编辑'], directRoles: [] },
    { method: 'POST', path: '/reports/export', menuRoles: [], directRoles: ['编辑'] },
  ])
  assert.deepEqual(merged.restricted, [])
})

test('hidden or missing ancestors suppress navigation but not independent button or direct API grants', () => {
  for (const menus of [[reports], [{ ...root, visible: 0 }, reports], [{ ...root, status: 0 }, reports]]) {
    const preview = effectivePermissions([{
      ...editor, menus: [...menus, { ...exportButton, visible: 0 }, { ...detail, status: 0 }], api_rules: [download],
    }])
    assert.deepEqual(preview.menus, [])
    assert.deepEqual(preview.buttons.map(menu => menu.id), [3])
    assert.deepEqual(preview.apis.map(api => api.path), [download.path])
  }
})

test('unreadable rules, disabled accounts, disabled roles and admin bypass have distinct semantics', () => {
  const hidden = effectivePermissions([{ ...viewer, api_rules: null }, editor])
  assert.deepEqual(hidden.restricted, [viewer.name])
  assert.equal(hidden.apis.length, 2)
  assert.deepEqual(effectivePermissions([viewer, admin], 0), effectivePermissions([]))
  assert.deepEqual(effectivePermissions([{ ...admin, status: 0 }]), effectivePermissions([]))
  const all = effectivePermissions([viewer, admin])
  assert.equal(all.superAdmin, true)
  assert.deepEqual(all.restricted, [])
  assert.deepEqual(flattenMenus(all.menus).map(menu => menu.id), [1, 2])
  assert.deepEqual(all.buttons, [])
  assert.deepEqual(all.apis, [])
})
