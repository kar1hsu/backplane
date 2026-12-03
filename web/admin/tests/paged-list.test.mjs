import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope } from 'vue'
import { usePagedList } from '../src/utils/paged-list.ts'

function setup(t) {
  const scope = effectScope()
  t.after(() => scope.stop())
  const requests = []
  const list = scope.run(() => usePagedList((query, signal) => {
    const response = Promise.withResolvers()
    requests.push({ query, signal, resolve: response.resolve })
    return response.promise
  }))
  return { list, requests }
}

function respond(request, list, total = 60) {
  request.resolve({ code: 0, message: '', data: { list, total, ...request.query } })
}

test('fetches once for a page or page-size change and for a search reset', async t => {
  const { list, requests } = setup(t)

  const first = list.fetchData()
  respond(requests[0], [1])
  await first

  const nextPage = list.changePage(5, 10)
  respond(requests[1], [41])
  await nextPage
  assert.deepEqual(list.tableData.value, [41])

  // Changing the page size also clamps page 5 to page 3.
  const largerSize = list.changePage(3, 20)
  respond(requests[2], [41])
  await largerSize

  const search = list.fetchData(1)
  list.changePage(1, 20)
  respond(requests[3], null, 0)
  await search

  assert.deepEqual(requests.map(request => request.query), [
    { page: 1, page_size: 10 },
    { page: 5, page_size: 10 },
    { page: 3, page_size: 20 },
    { page: 1, page_size: 20 },
  ])
  assert.deepEqual(list.tableData.value, [])
  assert.equal(list.total.value, 0)
})

test('keeps the latest page and loading state when superseded requests still finish', async t => {
  const { list, requests } = setup(t)
  const first = list.fetchData()
  const second = list.changePage(2, 10)
  const latest = list.changePage(3, 10)

  assert.equal(requests[0].signal.aborted, true)
  assert.equal(requests[1].signal.aborted, true)
  respond(requests[0], [1], 70)
  await first
  assert.deepEqual(list.tableData.value, [])
  assert.equal(list.loading.value, true)

  respond(requests[2], [21], 60)
  await latest
  respond(requests[1], [11], 50)
  await second
  assert.deepEqual(list.tableData.value, [21])
  assert.equal(list.total.value, 60)
  assert.equal(list.loading.value, false)
})
