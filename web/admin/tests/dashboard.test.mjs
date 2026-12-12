import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope } from 'vue'
import { dashboardMenuPaths, dashboardSections, enabledRoleNames, serviceStatus, useDashboard } from '../src/views/dashboard/overview.ts'

const snapshot = {
  as_of: '2026-12-12T00:05:00+08:00', timezone: 'Asia/Shanghai', unavailable: [],
  dependencies: { database: 'up', redis: 'down' },
  operations: { total: 0, failed: 0 },
  tasks: { pending: 12, active: 1, retry: 3, archived: 6, workers: 0, schedulers: 1, unserved: 2 },
  logins: [{ username: 'alice', client_ip: '127.0.0.1', created_at: '2026-12-11T16:04:10Z', success: false }],
}

test('dashboard card links require visible, authorized menu pages', () => {
  const page = (path, extra = {}) => ({ path, type: 1, status: 1, visible: 1, ...extra })
  const tree = [
    page('/system', { type: 0, children: [
      page('/system/loginlog', { permission: 'system:loginlog:list' }),
      page('/btn', { type: 2 }), page('/disabled', { status: 0 }), page('/dashboard'),
    ] }),
    page('/hidden', { type: 0, visible: 0, children: [page('/hidden/item')] }),
    page('/empty', { type: 0 }), page('/login'), page('//external'),
    page('/ops/tasks', { permission: 'ops:task:read' }),
  ]
  assert.deepEqual(dashboardMenuPaths(tree, () => true), new Set(['/system/loginlog', '/ops/tasks']))
  assert.deepEqual(dashboardMenuPaths(tree, perm => perm === 'ops:task:read'), new Set(['/ops/tasks']))
  assert.equal(dashboardMenuPaths(tree, () => false).size, 0)
  assert.equal(dashboardMenuPaths([], () => true).size, 0)
})

test('dashboard hides missing or unauthorized sections and keeps zero counts and empty histories', () => {
  const hidden = { tasks: undefined, dependencies: undefined, operations: undefined, logins: undefined }
  assert.deepEqual(dashboardSections(snapshot, () => false), hidden)
  assert.deepEqual(dashboardSections({ unavailable: [] }, () => true), hidden)
  const logs = dashboardSections(snapshot, perm => perm === 'system:loginlog:list')
  assert.deepEqual(logs, { ...hidden, logins: snapshot.logins })
  const all = dashboardSections({ ...snapshot, logins: [] }, () => true)
  assert.deepEqual(all.operations, { total: 0, failed: 0 })
  assert.deepEqual(all.logins, [])
  assert.equal(all.tasks.retry, 3)
  assert.equal(all.tasks.archived, 6)
})

test('unavailable totals and service counts stay distinct from zero or down', () => {
  const data = { ...snapshot, unavailable: ['tasks', 'operations', 'logins'] }
  assert.deepEqual(dashboardSections(data, () => true), {
    dependencies: snapshot.dependencies, tasks: null, operations: null, logins: null,
  })
  assert.equal(dashboardSections(data, () => false).tasks, undefined)
  assert.equal(serviceStatus('Worker', undefined).tone, 'unknown')
  assert.equal(serviceStatus('Worker', 0).tone, 'warning')
  assert.equal(serviceStatus('Scheduler', 1).tone, 'healthy')
  assert.equal(serviceStatus('Redis', 'down').tone, 'danger')
  assert.equal(serviceStatus('数据库', 'up').tone, 'healthy')
})

test('the account summary only lists active roles and handles accounts without roles', () => {
  assert.equal(enabledRoleNames(null), '')
  assert.equal(enabledRoleNames([{ name: '停用', status: 0 }]), '')
  assert.equal(enabledRoleNames([{ name: '客服', status: 1 }, { name: '停用', status: 0 }, { name: '运营', status: 1 }]), '客服、运营')
})

function setup(t) {
  const scope = effectScope()
  t.after(() => scope.stop())
  const requests = []
  const dashboard = scope.run(() => useDashboard(signal => {
    const request = Promise.withResolvers()
    requests.push({ ...request, signal })
    return request.promise
  }))
  return { dashboard, requests }
}

test('refresh discards previous data, handles errors and accepts a later lower-privilege result', async t => {
  const { dashboard, requests } = setup(t)
  const initial = dashboard.refresh()
  requests[0].resolve({ data: snapshot })
  await initial
  assert.equal(dashboard.snapshot.value, snapshot)
  const failed = dashboard.refresh()
  assert.equal(dashboard.snapshot.value, undefined)
  requests[1].reject(new Error('network'))
  await failed
  assert.equal(dashboard.snapshot.value, undefined)
  assert.ok(dashboard.error.value)
  const retry = dashboard.refresh()
  requests[2].resolve({ data: { as_of: snapshot.as_of, timezone: snapshot.timezone, unavailable: [] } })
  await retry
  assert.equal(dashboard.snapshot.value.logins, undefined)
  assert.equal(dashboard.loading.value, false)
  assert.equal(dashboard.error.value, '')
})

test('a late response cannot restore old data after deactivation, re-entry or another refresh', async t => {
  const { dashboard, requests } = setup(t)
  const stale = dashboard.refresh()
  dashboard.clear()
  assert.ok(requests[0].signal.aborted)
  const superseded = dashboard.refresh()
  const latest = dashboard.refresh()
  assert.ok(requests[1].signal.aborted)
  requests[1].reject(new Error('cancelled'))
  await superseded
  assert.equal(dashboard.loading.value, true)
  requests[2].resolve({ data: { unavailable: [] } })
  await latest
  requests[0].resolve({ data: snapshot })
  await stale
  assert.deepEqual(dashboard.snapshot.value, { unavailable: [] })
  assert.equal(dashboard.error.value, '')
  dashboard.clear()
  assert.equal(dashboard.snapshot.value, undefined)
})
