<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import { getRolePreview, type RolePreviewRecord, type RoleRecord } from '@/api/role'
import { useUserStore } from '@/store/user'
import { effectivePermissions, flattenMenus } from './role-permissions'

const userStore = useUserStore()
const visible = ref(false)
const loading = ref(false)
const failed = ref(false)
const showRoles = ref(false)
const title = ref('')
const userDisabled = ref(false)
const roles = shallowRef<RolePreviewRecord[]>([])
const preview = computed(() => effectivePermissions(roles.value))
const tab = ref('menus')
let pending: AbortController | undefined

async function open(assigned: RoleRecord[] | null, username?: string, userStatus = 1) {
  if (!userStore.hasPermission('system:role:query') && !userStore.hasPermission('system:role:edit')) return
  pending?.abort()
  const request = new AbortController()
  pending = request
  showRoles.value = username !== undefined
  title.value = '权限预览 · ' + (username ?? assigned?.[0]?.name ?? '')
  tab.value = 'menus'
  roles.value = []
  userDisabled.value = userStatus !== 1
  failed.value = false
  visible.value = true
  loading.value = false
  if (userDisabled.value || !assigned?.length) return

  loading.value = true
  try {
    const ids = [...new Set(assigned.map(role => role.id))]
    const results = await Promise.all(ids.map(id => getRolePreview(id, request.signal)))
    if (!request.signal.aborted) roles.value = results.map(result => result.data)
  } catch {
    if (!request.signal.aborted) failed.value = true
  } finally {
    if (request === pending) loading.value = false
  }
}

onScopeDispose(() => pending?.abort())
defineExpose({ open })
</script>

<template>
  <el-dialog v-model="visible" :title="title" width="min(740px, 94vw)" destroy-on-close @close="pending?.abort()">
    <div v-if="loading" v-loading="loading" class="loading" />
    <el-alert v-else-if="failed" title="角色权限加载失败，请重新打开预览。" type="error" :closable="false" />
    <el-empty v-else-if="userDisabled" description="用户已禁用，当前没有生效的权限" />
    <el-empty v-else-if="!roles.length" description="未分配角色" />
    <template v-else>
      <div v-if="showRoles" class="roles">
        <el-tag v-for="role in roles" :key="role.id" :type="role.status === 1 ? 'info' : 'danger'">
          {{ role.name }}{{ role.status === 1 ? '' : '（已禁用）' }}
        </el-tag>
      </div>
      <el-empty v-if="roles.every(role => role.status !== 1)" description="角色已禁用，当前没有生效的权限" />
      <template v-else>
        <el-alert v-if="preview.superAdmin" type="info" :closable="false"
          title="超级管理员拥有全部按钮和 API 权限，导航仍取决于已分配的可见菜单。" />
        <el-tabs v-model="tab">
          <el-tab-pane name="menus" :label="'导航菜单（' + flattenMenus(preview.menus).length + '）'">
            <el-table :data="preview.menus" row-key="id" default-expand-all max-height="44vh" empty-text="没有可见菜单">
              <el-table-column prop="name" label="目录 / 菜单" min-width="150" />
              <el-table-column prop="path" label="路由路径" min-width="180" />
            </el-table>
          </el-tab-pane>
          <el-tab-pane name="buttons" :label="preview.superAdmin ? '按钮（全部）' : '按钮（' + preview.buttons.length + '）'">
            <el-empty v-if="preview.superAdmin" description="可使用全部按钮" />
            <el-table v-else :data="preview.buttons" max-height="44vh" empty-text="没有生效的按钮权限">
              <el-table-column prop="name" label="按钮" min-width="120" />
              <el-table-column prop="permission" label="权限标识" min-width="190" />
            </el-table>
          </el-tab-pane>
          <el-tab-pane name="apis" :label="preview.superAdmin ? 'API（全部）' : preview.restricted.length ? 'API（受限）' : 'API（' + preview.apis.length + '）'">
            <el-empty v-if="preview.superAdmin" description="可访问全部受角色权限控制的 API" />
            <template v-else>
              <el-alert v-if="preview.restricted.length" type="info" :closable="false"
                :title="'无权查看' + preview.restricted.join('、') + '的 API 规则'" />
              <template v-if="preview.apis.length || !preview.restricted.length">
                <p class="hint">按当前生效的规则展示。直接授权会覆盖菜单规则，路径和方法与菜单相同时无法区分来源。</p>
                <el-table :data="preview.apis" max-height="44vh" empty-text="没有生效的 API 规则">
                  <el-table-column prop="method" label="方法" width="85" />
                  <el-table-column prop="path" label="路径" min-width="175" />
                  <el-table-column label="授权角色" min-width="150">
                    <template #default="{ row }">
                      <div v-if="row.menuRoles.length">菜单匹配 · {{ row.menuRoles.join('、') }}</div>
                      <div v-if="row.directRoles.length">直接授权 · {{ row.directRoles.join('、') }}</div>
                    </template>
                  </el-table-column>
                </el-table>
              </template>
            </template>
          </el-tab-pane>
        </el-tabs>
      </template>
    </template>
  </el-dialog>
</template>

<style scoped>
.loading { min-height: 160px; }
.roles { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 10px; }
.hint { color: var(--el-text-color-secondary); font-size: 13px; line-height: 1.6; }
</style>
