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
  revision: number
  menus?: MenuNode[]
  created_at: string
  updated_at: string
}

export interface RoleDetail extends RoleRecord {
  menu_version: string
}

export interface RolePreviewRecord extends RoleDetail {
  api_rules: { method: string; path: string; menu_match: boolean }[] | null
}

export type CreateRoleBody = Pick<RoleFields, 'name' | 'code'> & Partial<Omit<RoleFields, 'name' | 'code'>> & { menu_ids?: number[] }
export type UpdateRoleBody = Partial<Omit<RoleFields, 'code'>> & { revision: number }

export function getRoleList(params: PageQuery, signal?: AbortSignal) {
  return request.get<PageResult<RoleRecord>>('/admin/roles', { params, signal })
}

export function getAllRoles() {
  return request.get<RoleRecord[]>('/admin/roles/all')
}

export function getRoleById(id: number, signal?: AbortSignal) {
  return request.get<RoleDetail>(`/admin/roles/${id}`, { signal })
}

export function getRolePreview(id: number, signal?: AbortSignal) {
  return request.get<RolePreviewRecord>(`/admin/roles/${id}`, { params: { preview: 1 }, signal })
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

export function setRoleMenus(role: RoleDetail, menuIds: number[]) {
  return request.put<null>(`/admin/roles/${role.id}/menus`, { menu_ids: menuIds, menu_version: role.menu_version })
}
