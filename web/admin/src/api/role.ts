import request, { type PageQuery, type PageResult } from '@/utils/request'
import type { MenuNode } from './menu'

interface RoleFields {
  name: string
  code: string
  sort: number
  status: number
  remark: string
}

export interface RoleRecord extends RoleFields {
  id: number
  menus?: MenuNode[]
  created_at: string
  updated_at: string
}

export type CreateRoleBody = Pick<RoleFields, 'name' | 'code'> & Partial<Omit<RoleFields, 'name' | 'code'>>
export type UpdateRoleBody = Partial<Omit<RoleFields, 'code'>>

export interface RoleAPIItem {
  path: string
  method: string
}

export function getRoleList(params: PageQuery) {
  return request.get<PageResult<RoleRecord>>('/admin/roles', { params })
}

export function getAllRoles() {
  return request.get<RoleRecord[]>('/admin/roles/all')
}

export function getRoleById(id: number) {
  return request.get<RoleRecord>(`/admin/roles/${id}`)
}

export function createRole(data: CreateRoleBody) {
  return request.post<null>('/admin/roles', data)
}

export function updateRole(id: number, data: UpdateRoleBody) {
  return request.put<null>(`/admin/roles/${id}`, data)
}

export function deleteRole(id: number) {
  return request.delete<null>(`/admin/roles/${id}`)
}

export function setRoleMenus(id: number, menuIds: number[]) {
  return request.put<null>(`/admin/roles/${id}/menus`, { menu_ids: menuIds })
}

export function setRoleAPIs(id: number, apis: RoleAPIItem[]) {
  return request.put<null>(`/admin/roles/${id}/apis`, { apis })
}

export function getRoleAPIs(id: number) {
  return request.get<RoleAPIItem[]>(`/admin/roles/${id}/apis`)
}
