import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope, nextTick, ref } from 'vue'
import { formatDateTime } from '../src/utils/date-time.ts'
import { deletedCount, taskSummary, workerStatus } from '../src/features/ops/tasks/task-monitor.ts'
import { useTaskFailures } from '../src/features/ops/tasks/use-task-failures.ts'

test('only active workers contribute capacity, and stopped workers can still finish tasks', () => {
  const task = { id: 'job', type: 'cleanup', queue: 'low' }
  const workers = [
    { id: 'a', status: 'active', concurrency: 8, active: [] },
    { id: 'b', status: 'stopped', concurrency: 2, active: [task] },
    { id: 'c', status: 'closed', concurrency: 12, active: null },
  ]
  const queues = [
    { name: 'low', status: 'running' },
    { name: 'delayed', status: 'unserved', pending: 0, scheduled: 2 },
    { name: 'paused', status: 'paused', pending: 1 },
    { name: 'idle', status: 'idle', pending: 0 },
  ]
  assert.deepEqual(taskSummary(queues, workers), {
    online: 1, concurrency: 8, activeCount: 0, active: [{ ...task, worker: 'b' }], unserved: ['delayed'],
  })
  assert.deepEqual(taskSummary([], []), { online: 0, concurrency: 0, activeCount: 0, active: [], unserved: [] })
  assert.equal(workerStatus('stopped'), '已停止')
  assert.equal(workerStatus('draining'), 'draining')
})

test('the running total follows queue counts while worker heartbeats lag behind', () => {
  const queues = [{ name: 'low', active: 2 }, { name: 'default', active: 1 }]
  const summary = taskSummary(queues, [{ id: 'worker', status: 'active', concurrency: 4, active: [] }])
  assert.equal(summary.activeCount, 3)
  assert.deepEqual(summary.active, [])
})

test('schedule times honor the configured timezone and a zero deletion count is explicit', () => {
  const ts = '2026-12-12T16:30:00Z'
  assert.match(formatDateTime(ts, 'Asia/Shanghai'), /2026.12.13.*00:30:00/)
  assert.equal(formatDateTime(ts, 'Invalid/Zone'), ts)
  assert.equal(formatDateTime(null), '—')
  assert.equal(formatDateTime('invalid'), '—')
  assert.equal(deletedCount(null), '—')
  assert.equal(deletedCount(0), '0 条')
  assert.equal(deletedCount(42), '42 条')
})

function setup(t) {
  const scope = effectScope()
  t.after(() => scope.stop())
  const queues = ref([{ name: 'high', retry: 0 }, { name: 'low', retry: 5 }])
  const active = ref(false)
  const requests = []
  const list = scope.run(() => useTaskFailures(() => queues.value, () => active.value, (params, signal) => {
    const request = Promise.withResolvers()
    requests.push({ ...request, params, signal })
    return request.promise
  }))
  return { list, requests, active, queues, scope }
}

async function respond(request, total, list = []) {
  request.resolve({ data: { total, list } })
  await request.promise
  await nextTick()
}

test('failure list loads on demand, suspends on leave and ignores responses from previous views', async t => {
  const { list, requests, active, scope } = setup(t)
  await nextTick()
  assert.equal(requests.length, 0)
  active.value = true
  await nextTick()
  assert.deepEqual(requests[0].params, { queue: 'low', state: 'retry', page: 1, page_size: 20 })
  active.value = false
  await nextTick()
  assert.ok(requests[0].signal.aborted)
  active.value = true
  await nextTick()
  assert.equal(requests.length, 2)
  await respond(requests[1], 1, ['new'])
  await respond(requests[0], 5, ['stale'])
  assert.deepEqual(list.rows.value, ['new'])
  assert.equal(list.total.value, 1)
  list.retry()
  await nextTick()
  scope.stop()
  assert.ok(requests[2].signal.aborted)
})

test('state and queue changes reset pagination once, superseding an old page and a failed query', async t => {
  const { list, requests, active } = setup(t)
  active.value = true
  await nextTick()
  await respond(requests[0], 45)
  list.page.value = 3
  await nextTick()
  list.state.value = 'archived'
  await nextTick()
  assert.ok(requests[1].signal.aborted)
  assert.deepEqual(requests[2].params, { queue: 'low', state: 'archived', page: 1, page_size: 20 })
  requests[1].reject(new Error('late failure'))
  await respond(requests[2], 41)
  assert.equal(list.error.value, '')
  list.page.value = 2
  await nextTick()
  list.queue.value = 'high'
  await nextTick()
  assert.equal(requests.length, 5)
  assert.ok(requests[3].signal.aborted)
  assert.deepEqual(requests[4].params, { queue: 'high', state: 'archived', page: 1, page_size: 20 })
  requests[4].reject(new Error('查询失败'))
  await requests[4].promise.catch(() => {})
  assert.equal(list.error.value, '查询失败')
  assert.equal(list.loading.value, false)
  list.retry()
  await nextTick()
  await respond(requests[5], 1, ['recovered'])
  assert.deepEqual(list.rows.value, ['recovered'])
  assert.equal(list.error.value, '')
})

test('shrinking results, refresh and queue removal keep page and selection in range', async t => {
  const { list, requests, active, queues } = setup(t)
  active.value = true
  await nextTick()
  await respond(requests[0], 45)
  list.page.value = 3
  await nextTick()
  await respond(requests[1], 25)
  assert.equal(requests[2].params.page, 2)
  await respond(requests[2], 25, ['last'])
  queues.value = [...queues.value]
  await nextTick()
  assert.equal(requests[3].params.page, 2)
  queues.value = [{ name: 'new' }]
  await nextTick()
  assert.ok(requests[3].signal.aborted)
  assert.equal(requests[4].params.queue, 'new')
  assert.equal(requests[4].params.page, 1)
  queues.value = []
  await nextTick()
  assert.ok(requests[4].signal.aborted)
  assert.equal(requests.length, 5)
  assert.equal(list.queue.value, '')
  assert.equal(list.total.value, 0)
  assert.deepEqual(list.rows.value, [])
})

test('an execution and its schedule use the same system day across time zones', () => {
  const instant = '2026-12-13T18:00:00Z'
  assert.equal(formatDateTime(instant, 'Asia/Shanghai'), '2026/12/14 02:00:00')
  assert.equal(formatDateTime(instant, 'America/Los_Angeles'), '2026/12/13 10:00:00')
  assert.equal(formatDateTime(instant, undefined), instant)
})
