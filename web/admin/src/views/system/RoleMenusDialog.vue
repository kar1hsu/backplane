<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import { ElMessage, type TreeInstance } from 'element-plus'
import { getMenuTree, type MenuNode } from '@/api/menu'
import { getRolePreview, setRoleMenus, type RolePreviewRecord } from '@/api/role'
import { useUserStore } from '@/store/user'
import { ApiError } from '@/utils/request'
import { flattenMenus, menuChanges, updateSelection } from './role-permissions'

const userStore = useUserStore()
const visible = ref(false)
const loading = ref(false)
const saving = ref(false)
const conflict = ref(false)
const tree = ref<TreeInstance>()
const data = shallowRef<MenuNode[]>([])
const role = shallowRef<RolePreviewRecord>()
const selected = ref<number[]>([])
const menus = computed(() => flattenMenus(data.value))
const original = computed(() => flattenMenus(role.value?.menus).map(menu => menu.id))
const changes = computed(() => menuChanges(menus.value, original.value, selected.value))
const direct = computed(() => role.value?.api_rules?.filter(rule => !rule.menu_match) ?? [])
const changed = computed(() => changes.value.added.length + changes.value.removed.length > 0)
let pending: AbortController | undefined

async function open(id: number) {
  pending?.abort()
  const request = new AbortController()
  pending = request
  conflict.value = false
  role.value = undefined
  data.value = []
  selected.value = []
  visible.value = true
  loading.value = true
  try {
    const [treeResult, roleResult] = await Promise.all([getMenuTree(), getRolePreview(id, request.signal)])
    if (request.signal.aborted) return
    data.value = treeResult.data ?? []
    role.value = roleResult.data
    const available = new Set(menus.value.map(menu => menu.id))
    if (original.value.some(id => !available.has(id))) {
      ElMessage.error('菜单列表已变化，请重新打开后再分配')
      visible.value = false
      return
    }
    selected.value = [...original.value]
  } catch {
    if (!request.signal.aborted) visible.value = false
  } finally {
    if (request === pending) loading.value = false
  }
}

function onCheck(node: MenuNode, state: { checkedKeys: number[] }) {
  selected.value = updateSelection(menus.value, node, state.checkedKeys)
  tree.value?.setCheckedKeys(selected.value)
}

async function save() {
  if (!role.value || saving.value || conflict.value || !changed.value) return
  const id = role.value.id
  saving.value = true
  try {
    await setRoleMenus(role.value, selected.value)
  } catch (error) {
    conflict.value = error instanceof ApiError && error.kind === 'conflict'
    return
  } finally {
    saving.value = false
  }
  visible.value = false
  ElMessage.success('菜单分配成功')
  if (userStore.userInfo?.roles?.some(item => item.id === id)) {
    const results = await Promise.allSettled([userStore.fetchMenus(), userStore.fetchPermissions()])
    if (results.some(result => result.status === 'rejected')) {
      ElMessage.warning('菜单已保存，当前账号的导航或权限刷新失败，请刷新页面。')
    }
  }
}

onScopeDispose(() => pending?.abort())
defineExpose({ open })
</script>

<template>
  <el-dialog v-model="visible" :title="role ? '分配菜单 · ' + role.name : '分配菜单'" width="min(810px, 94vw)"
    :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving" destroy-on-close @close="pending?.abort()">
    <div v-if="loading" v-loading="loading" class="loading" />
    <template v-else-if="role">
      <el-alert v-if="conflict" type="warning" :closable="false"
        title="其他人已修改该角色的菜单，本次分配未保存。请重新加载后再核对。" />
      <el-alert v-else-if="role.code === 'admin'" type="info" :closable="false"
        title="菜单分配影响超级管理员的导航，不限制其按钮和 API 权限。" />
      <el-alert v-else type="warning" :closable="false" title="保存后将按启用的菜单和按钮重建 API 规则，覆盖已有的直接授权。"
        :description="role.status === 1 ? undefined : '此角色已禁用，重新启用后权限才会生效。'" />
      <div class="assignment" v-loading="saving">
        <el-tree ref="tree" :data="data" :inert="saving || conflict" show-checkbox check-strictly default-expand-all node-key="id"
          :default-checked-keys="original" :props="{ label: 'name', children: 'children' }" empty-text="暂无可分配的菜单" @check="onCheck">
          <template #default="{ data: item }">
            <span>{{ item.name }}{{ item.status === 1 ? '' : '（已禁用）' }}</span>
          </template>
        </el-tree>
        <div class="changes" aria-live="polite">
          <h4>本次变更</h4>
          <p v-if="!changed" class="hint">尚未调整菜单或按钮</p>
          <template v-for="kind in (['added', 'removed'] as const)" :key="kind">
            <div v-if="changes[kind].length">
              <strong :class="kind">{{ kind === 'added' ? '新增' : '移除' }} {{ changes[kind].length }} 项</strong>
              <ul>
                <li v-for="menu in changes[kind]" :key="menu.id">
                  {{ menu.name }}{{ menu.status === 1 ? '' : '（已禁用）' }}
                  <span class="hint">{{ menu.permission || menu.path }}</span>
                </li>
              </ul>
            </div>
          </template>
          <div v-if="changed && direct.length">
            <strong class="removed">将覆盖的直接授权</strong>
            <ul>
              <li v-for="rule in direct" :key="rule.method + rule.path">{{ rule.method }} {{ rule.path }}</li>
            </ul>
          </div>
        </div>
      </div>
    </template>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">取消</el-button>
      <el-button v-if="conflict && role" type="primary" @click="open(role.id)">放弃修改并重新加载</el-button>
      <el-button v-else type="primary" :loading="saving" :disabled="loading || !changed" @click="save">保存分配</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.loading { min-height: 160px; }
.assignment { display: grid; grid-template-columns: 1fr 1fr; gap: 20px; margin-top: 16px; }
.assignment > * { min-width: 0; max-height: 48vh; overflow: auto; }
.changes { padding-left: 18px; border-left: 1px solid var(--el-border-color); overflow-wrap: anywhere; }
h4 { margin: 0 0 14px; }
ul { margin: 6px 0 14px; padding-left: 18px; line-height: 1.8; }
.hint { color: var(--el-text-color-secondary); font-size: 13px; }
.added { color: var(--el-color-success-dark-2); }
.removed { color: var(--el-color-danger-dark-2); }
@media (max-width: 600px) {
  .assignment { grid-template-columns: 1fr; gap: 12px; }
  .assignment > * { max-height: 24vh; }
  .assignment > .changes { max-height: 32vh; border-left: none; border-top: 1px solid var(--el-border-color); padding: 12px 0 0; }
}
</style>
