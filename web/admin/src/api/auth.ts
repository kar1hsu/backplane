import request from '@/utils/request'
import type { MenuNode } from './menu'
import type { UserRecord } from './user'

export interface LoginBody {
  username: string
  password: string
}

export interface LoginResult {
  token: string
  user_id: number
  username: string
  nickname: string
}

export function login(data: LoginBody) {
  return request.post<LoginResult>('/admin/login', data)
}

export function logout() {
  return request.post<null>('/admin/logout')
}

export type Profile = UserRecord & { timezone: string }

export function getProfile() {
  return request.get<Profile>('/admin/profile')
}

export function updateProfile(data: Pick<UserRecord, 'revision' | 'nickname' | 'avatar'>) {
  return request.put<null>('/admin/profile', data)
}

export function changePassword(data: { revision: number; old_password: string; new_password: string }) {
  return request.put<null>('/admin/profile/password', data)
}

export function getUserMenuTree() {
  return request.get<MenuNode[]>('/admin/menus/user')
}

export function getUserPermissions() {
  return request.get<string[]>('/admin/permissions')
}
