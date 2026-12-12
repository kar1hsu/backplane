import request, { type PageQuery, type PageResult } from '@/utils/request'
import type { RoleRecord } from './role'

interface UserFields {
  nickname: string
  email: string
  phone: string
  status: number
}

export interface UserRecord extends UserFields {
  id: number
  revision: number
  last_login_at: string | null
  last_login_ip: string
  username: string
  avatar: string
  roles: RoleRecord[] | null
  created_at: string
  updated_at: string
}

export interface CreateUserBody extends Partial<UserFields> {
  username: string
  password: string
  role_ids?: number[]
}

export interface UpdateUserBody extends Partial<UserFields> {
  revision: number
  password?: string
  avatar?: string
  role_ids?: number[]
}

export interface UserFilter {
  username?: string
  phone?: string
  status?: number
  role_id?: number
}

export function getUserList(params: PageQuery & UserFilter, signal?: AbortSignal) {
  return request.get<PageResult<UserRecord>>('/admin/users', { params, signal })
}

export function getUser(id: number) {
  return request.get<UserRecord>(`/admin/users/${id}`)
}

export function createUser(data: CreateUserBody) {
  return request.post<null>('/admin/users', data)
}

export function updateUser(id: number, data: UpdateUserBody) {
  return request.put<null>(`/admin/users/${id}`, data)
}

export function deleteUser(id: number) {
  return request.delete<null>(`/admin/users/${id}`)
}
