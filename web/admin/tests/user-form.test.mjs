import test from 'node:test'
import assert from 'node:assert/strict'
import { changedUserFields, userForm } from '../src/views/system/user-form.ts'

const original = {
  id: 10, revision: 4, username: 'alice', nickname: 'A', phone: '12345', email: 'a@example.org',
  status: 1, roles: [{ id: 5 }, { id: 2 }],
}

test('changing a nickname excludes stale phone, status, role and password fields', () => {
  const form = userForm(original)
  form.nickname = 'Alice'
  form.role_ids.reverse()
  assert.deepEqual(changedUserFields(original, form), { revision: 4, nickname: 'Alice' })
})

test('user edits distinguish clearing fields, role removal, disabled accounts and unchanged forms', () => {
  const form = userForm(original)
  assert.equal(changedUserFields(original, form), null)
  form.phone = ''
  form.role_ids = []
  form.status = 0
  assert.deepEqual(changedUserFields(original, form), { revision: 4, phone: '', role_ids: [], status: 0 })
  assert.equal(changedUserFields({ ...original, roles: null }, userForm({ ...original, roles: null })), null)
})
