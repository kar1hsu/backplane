import assert from 'node:assert/strict'
import test from 'node:test'
import axios from 'axios'
import { ApiError, createApiClient } from '../src/utils/api-client.ts'

function clientWithFetch(fetch) {
  const reported = []
  const transport = axios.create({ baseURL: 'https://backplane.test', adapter: 'fetch', env: { fetch } })
  const client = createApiClient(transport, (error, suppressToast) => {
    reported.push({ error, suppressToast })
  })
  return { client, reported }
}

function clientWithResponse(status, body) {
  return clientWithFetch(async () => new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  }))
}

test('keeps the typed client response envelope and permits null data', async () => {
  const envelope = { code: 0, message: 'success', data: null }
  const { client, reported } = clientWithResponse(200, envelope)
  assert.deepEqual(await client.get('/settings'), envelope)
  assert.deepEqual(reported, [])
})

const businessCases = [
  [409, 'conflict'],
  [10001, 'validation'],
  [403, 'forbidden'],
  [10004, 'forbidden'],
  [401, 'unauthorized'],
  [10003, 'unauthorized'],
  [30001, 'unauthorized'],
  [30002, 'unauthorized'],
  [10000, 'server'],
  [20003, 'business'],
]

for (const [code, kind] of businessCases) {
  test(`rejects business code ${code} as ${kind} even on HTTP 200`, async () => {
    const body = { code, message: '操作失败提示', data: { private: 'raw response data' } }
    const { client, reported } = clientWithResponse(200, body)
    await assert.rejects(client.put('/settings', { revision: 1 }), error => {
      assert.ok(error instanceof ApiError)
      assert.equal(error.kind, kind)
      assert.equal(error.code, code)
      assert.equal(error.status, 200)
      assert.equal(error.message, body.message)
      assert.equal(error.data, undefined)
      assert.equal(error.response, undefined)
      assert.deepEqual(reported, [{ error, suppressToast: false }])
      return true
    })
  })
}

const statusCases = [
  [401, 'unauthorized'],
  [403, 'forbidden'],
  [409, 'conflict'],
  [422, 'validation'],
  [503, 'server'],
]

for (const [status, kind] of statusCases) {
  test(`classifies a non-envelope HTTP ${status} error as ${kind}`, async () => {
    const { client, reported } = clientWithResponse(status, { message: 'raw proxy message' })
    await assert.rejects(client.get('/settings'), error => {
      assert.ok(error instanceof ApiError)
      assert.equal(error.kind, kind)
      assert.equal(error.code, undefined)
      assert.equal(error.status, status)
      assert.doesNotMatch(error.message, /raw proxy message|Request failed with status code/)
      assert.deepEqual(reported, [{ error, suppressToast: false }])
      return true
    })
  })
}

test('preserves business details and suppresses the global toast for inline errors', async () => {
  const { client, reported } = clientWithResponse(403, { code: 10004, message: '无数据字典访问权限', data: null })
  await assert.rejects(client.get('/settings', { suppressErrorToast: true }), error => {
    assert.ok(error instanceof ApiError)
    assert.equal(error.kind, 'forbidden')
    assert.equal(error.status, 403)
    assert.equal(error.code, 10004)
    assert.equal(error.message, '无数据字典访问权限')
    assert.deepEqual(reported, [{ error, suppressToast: true }])
    return true
  })
})

test('rejects malformed successful responses', async () => {
  const { client } = clientWithResponse(200, { code: 0, message: 'success' })
  await assert.rejects(client.get('/settings'), { name: 'ApiError', kind: 'invalid_response', status: 200 })
})

test('normalizes network failures without leaking Axios internals', async () => {
  const { client, reported } = clientWithFetch(async () => {
    throw new TypeError('Failed to fetch: Sensitive transport error')
  })
  await assert.rejects(client.get('/settings'), error => {
    assert.ok(error instanceof ApiError)
    assert.equal(error.kind, 'network')
    assert.equal(error.status, undefined)
    assert.equal(error.config, undefined)
    assert.doesNotMatch(error.message, /Sensitive transport error/)
    assert.deepEqual(reported, [{ error, suppressToast: false }])
    return true
  })
})

test('does not report intentionally aborted requests as network failures', async () => {
  const started = Promise.withResolvers()
  const { client, reported } = clientWithFetch(request => {
    started.resolve()
    return new Promise((_, reject) => {
      request.signal.addEventListener('abort', () => reject(request.signal.reason), { once: true })
    })
  })
  const controller = new AbortController()
  const response = client.get('/users', { signal: controller.signal })
  await started.promise
  controller.abort()
  await assert.rejects(response, { name: 'ApiError' })
  assert.deepEqual(reported, [])
})

test('CSV downloads keep the original bytes, transport interceptors and filter parameters', async () => {
  const csv = '\uFEFF账号,结果\r\nalice,成功\r\n'
  let received
  const transport = axios.create({
    adapter: 'fetch',
    baseURL: 'https://backplane.test',
    env: { fetch: async request => {
      received = request
      return new Response(csv, { headers: {
        'Content-Type': 'text/csv; charset=utf-8',
        'Content-Disposition': 'attachment; filename="login-logs-20261212-085101.csv"',
      } })
    } },
  })
  transport.interceptors.request.use(config => {
    config.headers.Authorization = 'Bearer test'
    return config
  })
  const client = createApiClient(transport, assert.fail)
  const { file, filename } = await client.getCSV('/logs/export/csv', { params: { success: 'false', username: 'alice' } })
  assert.equal(filename, 'login-logs-20261212-085101.csv')
  assert.equal(received.headers.get('Authorization'), 'Bearer test')
  assert.equal(received.url, 'https://backplane.test/logs/export/csv?success=false&username=alice')
  assert.deepEqual(new Uint8Array(await file.arrayBuffer()), new TextEncoder().encode(csv))
})

test('CSV errors use the JSON error handler for business errors and expired sign-in', async () => {
  for (const [status, code, kind] of [[200, 10001, 'validation'], [401, 10003, 'unauthorized']]) {
    const { client, reported } = clientWithResponse(status, { code, message: '导出失败', data: null })
    await assert.rejects(client.getCSV('/logs/export/csv'), { name: 'ApiError', status, code, kind, message: '导出失败' })
    assert.equal(reported.length, 1)
    assert.equal(reported[0].error.kind, kind)
  }
})

test('rejects HTML instead of downloading it as a CSV', async () => {
  const { client } = clientWithFetch(async () => new Response('<html></html>', { headers: { 'Content-Type': 'text/html' } }))
  await assert.rejects(client.getCSV('/logs/export/csv'), { name: 'ApiError', kind: 'invalid_response' })
})
