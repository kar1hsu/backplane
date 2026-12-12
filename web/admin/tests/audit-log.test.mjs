import assert from 'node:assert/strict'
import test from 'node:test'
import { deviceName, emptyLogFilter, logDateRange, logParams, logQuery } from '../src/views/system/audit-log.ts'

test('captures applied filters without pagination and keeps failed results when the form is reset', () => {
  const form = {
    username: ' alice ', module: ' 系统配置 ', client_ip: ' 127.0.0.1 ', success: 'false',
    keyword: ' log.operation_retain_days ',
    range: [new Date('2026-01-01T00:00:00+08:00'), new Date('2026-01-31T23:59:59+08:00')],
  }
  const applied = logQuery(form, 'log.operation_retain_days')
  Object.assign(form, emptyLogFilter())
  assert.deepEqual(applied, {
    config_key: 'log.operation_retain_days',
    username: 'alice', module: '系统配置', client_ip: '127.0.0.1', success: 'false',
    keyword: 'log.operation_retain_days', start_time: '2025-12-31T16:00:00Z', end_time: '2026-01-31T15:59:59Z',
  })
  assert.ok(Object.values(logQuery(form)).every(value => value === undefined))
})

test('exact config key is independent of manual searches, including when changed or cleared', () => {
  const form = { ...emptyLogFilter(), username: 'alice', keyword: '修改' }
  const first = logQuery(form, 'site.name')
  const next = logQuery(form, 'site.name_alias')
  const cleared = logQuery(form)
  assert.equal(first.config_key, 'site.name')
  assert.equal(next.config_key, 'site.name_alias')
  assert.equal(cleared.config_key, undefined)
  assert.equal(cleared.username, 'alice')
  assert.equal(cleared.keyword, '修改')
})

test('calendar shortcuts include today and cover the last second across a month boundary', () => {
  const now = new Date(2026, 2, 3, 13, 15)
  const today = new Date(2026, 2, 3, 0, 0, 0)
  const end = new Date(2026, 2, 3, 23, 59, 59)
  assert.deepEqual(logDateRange(1, now), [today, end])
  const query = logQuery({ ...emptyLogFilter(), range: logDateRange(1, now) })
  assert.equal(Date.parse(query.start_time), today.getTime())
  assert.equal(Date.parse(query.end_time), end.getTime())
  assert.deepEqual(logDateRange(7, now), [new Date(2026, 1, 25), end])
  assert.equal(now.getHours(), 13)
})

test('details decode nested JSON once while preserving zero, false, masked and text values', () => {
  const body = { count: 0, enabled: false, password: '***' }
  const params = logParams(JSON.stringify({ body: JSON.stringify(body), query: '' }))
  assert.equal(params.summary, 'body：3 项')
  assert.deepEqual(JSON.parse(params.text), { body, query: '' })
  assert.equal(logParams('{"body":"{}"}'), null)
  assert.equal(logParams('{"body":"已省略"}').summary, 'body：1 项')
  assert.equal(logParams('已省略').text, '已省略')
})

test('device summaries distinguish common browsers and fall back to the raw agent', () => {
  assert.equal(deviceName('Mozilla/5.0 (Windows NT 10.0) Chrome/123 Safari/537 Edg/123'), 'Edge · Windows')
  assert.equal(deviceName('Mozilla/5.0 (Linux; Android 15) Chrome/125 Safari/537'), 'Chrome · Android')
  assert.equal(deviceName('Mozilla/5.0 (iPhone) Safari/605'), 'Safari · iPhone')
  assert.equal(deviceName('Example/2.0'), 'Example/2.0')
  assert.equal(deviceName(''), '—')
})
