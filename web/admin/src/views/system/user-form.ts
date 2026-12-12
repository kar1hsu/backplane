import type { UserRecord, UpdateUserBody } from '@/api/user'

export function userForm(row?: UserRecord) {
  return {
    username: row?.username ?? '',
    nickname: row?.nickname ?? '',
    email: row?.email ?? '',
    phone: row?.phone ?? '',
    status: row?.status ?? 1,
    role_ids: row?.roles?.map(role => role.id) ?? [],
  }
}

export function changedUserFields(row: UserRecord, form: ReturnType<typeof userForm>): UpdateUserBody | null {
  const changed: Omit<UpdateUserBody, 'revision'> = {}
  for (const key of ['nickname', 'email', 'phone'] as const) {
    if (form[key] !== row[key]) changed[key] = form[key]
  }
  if (form.status !== row.status) changed.status = form.status
  const previous = new Set(row.roles?.map(role => role.id))
  if (previous.size !== form.role_ids.length || form.role_ids.some(id => !previous.has(id))) {
    changed.role_ids = [...form.role_ids]
  }
  return Object.keys(changed).length ? { revision: row.revision, ...changed } : null
}
