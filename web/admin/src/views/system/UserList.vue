<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { getUserList, deleteUser, type UserFilter, type UserRecord } from '@/api/user'
import { getAllRoles, type RoleRecord } from '@/api/role'
import { formatDateTime } from '@/utils/date-time'
import { useUserStore } from '@/store/user'
import { usePagedList } from '@/utils/paged-list'
import UserEditor from './UserEditor.vue'
import RolePermissionPreview from './RolePermissionPreview.vue'

defineOptions({ name: 'SystemUser' })

const userStore = useUserStore()
const filter = reactive<UserFilter>({})
let applied: UserFilter = {}
const { page, pageSize, tableData, total, loading, fetchData, changePage } = usePagedList(
  (query, signal) => getUserList({ ...query, ...applied }, signal),
)
const roles = shallowRef<RoleRecord[]>([])
const editor = shallowRef<{ user?: UserRecord; resetPassword: boolean }>()
const permissionPreview = ref<InstanceType<typeof RolePermissionPreview>>()
const mayEdit = computed(() => userStore.hasPermission('system:user:edit'))
const mayDelete = computed(() => userStore.hasPermission('system:user:delete'))
const mayPreview = computed(() => userStore.hasPermission('system:role:query') || userStore.hasPermission('system:role:edit'))

function search(reset = false) {
  if (reset) Object.assign(filter, { username: '', phone: '', role_id: undefined, status: undefined })
  applied = { ...filter }
  void fetchData(1)
}

async function fetchRoles() {
  const { data } = await getAllRoles()
  roles.value = data ?? []
}

function isAdmin(user: UserRecord) {
  return user.roles?.some(role => role.code === 'admin')
}

function canEdit(user: UserRecord) {
  return mayEdit.value && (userStore.isSuperAdmin || !isAdmin(user))
}

function canDelete(user: UserRecord) {
  return mayDelete.value && user.id !== userStore.userInfo?.id && !isAdmin(user)
}

function afterSave() {
  const created = !editor.value?.user
  editor.value = undefined
  if (created) search(true)
  else void fetchData()
}

async function remove(user: UserRecord) {
  await deleteUser(user.id)
  ElMessage.success('用户已删除')
  await fetchData(tableData.value.length === 1 && page.value > 1 ? page.value - 1 : page.value)
}

// Keep the signed-in user's row in sync after saving the personal profile.
watch(() => userStore.userInfo, user => {
  if (user) tableData.value = tableData.value.map(row => row.id === user.id ? user : row)
})
onMounted(() => fetchData())
onActivated(() => fetchRoles().catch(() => {}))
</script>

<template>
  <el-card>
    <template #header>
      <div class="header">
        <span>用户管理</span>
        <el-button v-if="userStore.hasPermission('system:user:add')" type="primary" @click="editor = { resetPassword: false }">新增用户</el-button>
      </div>
    </template>
    <el-form inline :model="filter" @submit.prevent="search()">
      <el-form-item label="用户名"><el-input v-model.trim="filter.username" clearable maxlength="64" /></el-form-item>
      <el-form-item label="手机号"><el-input v-model.trim="filter.phone" clearable maxlength="20" /></el-form-item>
      <el-form-item label="角色">
        <el-select v-model="filter.role_id" clearable filterable placeholder="全部角色">
          <el-option v-for="role in roles" :key="role.id" :value="role.id" :label="role.name" />
        </el-select>
      </el-form-item>
      <el-form-item label="状态">
        <el-select v-model="filter.status" clearable placeholder="全部状态" class="status-filter">
          <el-option label="正常" :value="1" /><el-option label="禁用" :value="0" />
        </el-select>
      </el-form-item>
      <el-form-item>
        <el-button type="primary" native-type="submit">查询</el-button>
        <el-button @click="search(true)">重置</el-button>
      </el-form-item>
    </el-form>
    <el-table :data="tableData" v-loading="loading" stripe row-key="id">
      <el-table-column prop="id" label="ID" width="68" />
      <el-table-column prop="username" label="用户名" min-width="125" show-overflow-tooltip />
      <el-table-column prop="nickname" label="昵称" min-width="110" show-overflow-tooltip />
      <el-table-column prop="phone" label="手机号" min-width="128" show-overflow-tooltip>
        <template #default="{ row }">{{ row.phone || '—' }}</template>
      </el-table-column>
      <el-table-column prop="email" label="邮箱" min-width="175" show-overflow-tooltip>
        <template #default="{ row }">{{ row.email || '—' }}</template>
      </el-table-column>
      <el-table-column label="角色" min-width="146">
        <template #default="{ row }">
          <el-space wrap :size="4">
            <el-tag v-for="role in row.roles" :key="role.id" size="small" :type="role.status ? 'primary' : 'info'">{{ role.name }}</el-tag>
          </el-space>
        </template>
      </el-table-column>
      <el-table-column label="状态" width="76">
        <template #default="{ row }">
          <el-tag :type="row.status === 1 ? 'success' : 'danger'">{{ row.status === 1 ? '正常' : '禁用' }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="最近登录" min-width="184">
        <template #default="{ row }">
          <template v-if="row.last_login_at">
            {{ formatDateTime(row.last_login_at, userStore.userInfo?.timezone) }}
            <div class="login-ip">{{ row.last_login_ip }}</div>
          </template>
          <span v-else>从未登录</span>
        </template>
      </el-table-column>
      <el-table-column v-if="mayEdit || mayDelete || mayPreview" label="操作" :width="mayEdit ? 232 : 132" fixed="right">
        <template #default="{ row }">
          <el-button v-if="canEdit(row)" link type="primary" @click="editor = { user: row, resetPassword: false }">编辑</el-button>
          <el-button v-if="mayPreview" link type="primary"
            @click="permissionPreview?.open(row.roles, row.username, row.status)">权限</el-button>
          <el-button v-if="canEdit(row) && row.id !== userStore.userInfo?.id" link type="primary"
            @click="editor = { user: row, resetPassword: true }">重置密码</el-button>
          <el-popconfirm v-if="canDelete(row)"
            :title="'确认删除用户 ' + row.username + '？'" @confirm="remove(row)">
            <template #reference><el-button link type="danger">删除</el-button></template>
          </el-popconfirm>
        </template>
      </el-table-column>
    </el-table>
    <el-pagination v-model:current-page="page" v-model:page-size="pageSize" :total="total" :page-sizes="[10, 20, 50]"
      layout="total, sizes, prev, pager, next" @change="changePage" />
    <UserEditor v-if="editor" v-bind="editor" :roles="roles" @close="editor = undefined" @saved="afterSave" />
    <RolePermissionPreview ref="permissionPreview" />
  </el-card>
</template>

<style scoped>
.header { display: flex; justify-content: space-between; align-items: center; }
.el-form-item { margin-right: 16px; }
.el-input, .el-select { width: 144px; }
.status-filter { width: 110px; }
.el-pagination { margin-top: 16px; justify-content: flex-end; overflow-x: auto; }
.login-ip { color: var(--el-text-color-secondary); font-size: 12px; }
</style>
