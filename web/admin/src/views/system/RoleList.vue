<template>
  <div>
    <el-card>
      <template #header>
        <div style="display: flex; justify-content: space-between; align-items: center">
          <span>角色管理</span>
          <el-button v-if="canAdd" type="primary" @click="openDialog()">新增角色</el-button>
        </div>
      </template>
      <el-table :data="tableData" v-loading="loading" stripe>
        <el-table-column prop="id" label="ID" width="80" />
        <el-table-column prop="name" label="角色名称" width="160" />
        <el-table-column prop="code" label="角色编码" width="160" />
        <el-table-column prop="sort" label="排序" width="80" />
        <el-table-column label="状态" width="80">
          <template #default="{ row }">
            <el-tag :type="row.status === 1 ? 'success' : 'danger'">{{ row.status === 1 ? '正常' : '禁用' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="120" />
        <el-table-column v-if="canPreview || canDelete" label="操作" :width="canEdit ? 300 : 160" fixed="right">
          <template #default="{ row }">
            <el-button v-if="canPreview" link type="primary" @click="permissionPreview?.open([row])">权限预览</el-button>
            <el-button v-if="canEdit && writable(row)" link type="primary" @click="openDialog(row)">编辑</el-button>
            <el-button v-if="canEdit && canAdd" link type="primary" @click="copyRole(row)">复制</el-button>
            <el-button v-if="canEdit && writable(row)" link type="primary" @click="menuDialog?.open(row.id)">分配菜单</el-button>
            <el-popconfirm v-if="canDelete && row.code !== 'admin' && writable(row)" title="确认删除？" @confirm="handleDelete(row.id)">
              <template #reference>
                <el-button link type="danger">删除</el-button>
              </template>
            </el-popconfirm>
          </template>
        </el-table-column>
      </el-table>
      <div style="margin-top: 16px; display: flex; justify-content: flex-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[10, 20, 50]"
          layout="total, sizes, prev, pager, next"
          @change="changePage"
        />
      </div>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="copySource ? '复制角色' : form.id ? '编辑角色' : '新增角色'" width="min(500px, 94vw)"
      :close-on-click-modal="false" :show-close="!submitLoading" :close-on-press-escape="!submitLoading" destroy-on-close @close="copyRequest?.abort()">
      <el-alert v-if="copySource && !copyLoading" type="info" :closable="false" style="margin-bottom: 16px"
        :title="'复制「' + copySource.name + '」的 ' + copyMenuIds.length + ' 项菜单和按钮'"
        description="API 权限按启用的菜单和按钮重新生成。不会复制直接授权或超级管理员身份。" />
      <el-alert v-if="conflict" type="warning" :closable="false" title="角色已变更，本次修改未保存">
        <el-button link type="primary" :loading="submitLoading" @click="reload">放弃当前输入，重新加载</el-button>
      </el-alert>
      <el-form ref="formRef" v-loading="copyLoading" :model="form" :rules="rules" label-width="auto" :disabled="submitLoading || copyLoading || conflict">
        <el-form-item label="角色名称" prop="name">
          <el-input v-model.trim="form.name" maxlength="64" />
        </el-form-item>
        <el-form-item label="角色编码" prop="code">
          <el-input v-model.trim="form.code" maxlength="64" :disabled="!!form.id" />
        </el-form-item>
        <el-form-item label="排序">
          <el-input-number v-model="form.sort" :min="0" />
        </el-form-item>
        <el-form-item label="状态">
          <el-radio-group v-model="form.status" :disabled="!!form.id && form.code === 'admin'">
            <el-radio :value="1">正常</el-radio>
            <el-radio :value="0">禁用</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" maxlength="255" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button :disabled="submitLoading" @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitLoading" :disabled="copyLoading || conflict" @click="handleSubmit">{{ copySource ? '创建副本' : '确定' }}</el-button>
      </template>
    </el-dialog>

    <RoleMenusDialog ref="menuDialog" />
    <RolePermissionPreview ref="permissionPreview" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onScopeDispose, reactive, ref, shallowRef } from 'vue'
import { ElMessage, type FormInstance } from 'element-plus'
import { createRole, deleteRole, getRoleById, getRoleList, updateRole, type RoleRecord } from '@/api/role'
import { ApiError } from '@/utils/request'
import { useUserStore } from '@/store/user'
import { usePagedList } from '@/utils/paged-list'
import RoleMenusDialog from './RoleMenusDialog.vue'
import RolePermissionPreview from './RolePermissionPreview.vue'
import { flattenMenus } from './role-permissions'

defineOptions({ name: 'SystemRole' })

const userStore = useUserStore()
const canAdd = computed(() => userStore.hasPermission('system:role:add'))
const canEdit = computed(() => userStore.hasPermission('system:role:edit'))
const canDelete = computed(() => userStore.hasPermission('system:role:delete'))
const canPreview = computed(() => canEdit.value || userStore.hasPermission('system:role:query'))

function writable(role: RoleRecord) {
  return userStore.isSuperAdmin ||
    (role.code !== 'admin' && !userStore.userInfo?.roles?.some(item => item.id === role.id && item.status === 1))
}

const { page, pageSize, tableData, total, loading, fetchData, changePage } = usePagedList(getRoleList)
const menuDialog = ref<InstanceType<typeof RoleMenusDialog>>()
const permissionPreview = ref<InstanceType<typeof RolePermissionPreview>>()
const submitLoading = ref(false)
const conflict = ref(false)
const dialogVisible = ref(false)
const formRef = ref<FormInstance>()
const copySource = shallowRef<RoleRecord>()
const copyMenuIds = computed(() => flattenMenus(copySource.value?.menus).map(menu => menu.id))
const copyLoading = ref(false)
let copyRequest: AbortController | undefined

const defaultForm = { id: 0, revision: 0, name: '', code: '', sort: 0, status: 1, remark: '' }
const form = reactive({ ...defaultForm })

const rules = {
  name: [{ required: true, message: '请输入角色名称', trigger: 'blur' }],
  code: [{ required: true, message: '请输入角色编码', trigger: 'blur' }],
}

function openDialog(row?: RoleRecord) {
  copyRequest?.abort()
  copyLoading.value = false
  copySource.value = undefined
  Object.assign(form, defaultForm)
  if (row) {
    Object.assign(form, { id: row.id, revision: row.revision, name: row.name, code: row.code, sort: row.sort, status: row.status, remark: row.remark })
  }
  conflict.value = false
  dialogVisible.value = true
}

async function copyRole(row: RoleRecord) {
  openDialog()
  const request = new AbortController()
  copyRequest = request
  copySource.value = row
  copyLoading.value = true
  try {
    const { data } = await getRoleById(row.id, request.signal)
    if (request.signal.aborted) return
    copySource.value = data
    form.status = data.status
  } catch {
    if (!request.signal.aborted) dialogVisible.value = false
  } finally {
    if (request === copyRequest) copyLoading.value = false
  }
}

async function reload() {
  if (submitLoading.value) return
  submitLoading.value = true
  try {
    const { data } = await getRoleById(form.id)
    openDialog(data)
    formRef.value?.clearValidate()
  } finally {
    submitLoading.value = false
  }
}

async function handleSubmit() {
  if (conflict.value || copyLoading.value || submitLoading.value || !await formRef.value?.validate().catch(() => false)) return
  submitLoading.value = true
  try {
    const { id, revision, code, ...fields } = form
    if (id) {
      await updateRole(id, { ...fields, revision })
    } else {
      await createRole({ ...fields, code, menu_ids: copySource.value ? copyMenuIds.value : undefined })
    }
    ElMessage.success(copySource.value ? '角色复制成功' : '操作成功')
    dialogVisible.value = false
    fetchData()
  } catch (error) {
    if (error instanceof ApiError && error.kind === 'conflict') {
      conflict.value = true
      void fetchData()
    }
  } finally {
    submitLoading.value = false
  }
}

async function handleDelete(id: number) {
  await deleteRole(id)
  ElMessage.success('删除成功')
  fetchData()
}

onScopeDispose(() => copyRequest?.abort())
onMounted(() => fetchData())
</script>
