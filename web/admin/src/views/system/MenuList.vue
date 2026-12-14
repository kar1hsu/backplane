<template>
  <div>
    <el-card>
      <template #header>
        <div style="display: flex; justify-content: space-between; align-items: center">
          <span>菜单管理</span>
          <el-button v-if="userStore.hasPermission('system:menu:add')" type="primary" @click="openDialog()">新增菜单</el-button>
        </div>
      </template>
      <el-table :data="treeData" v-loading="loading" row-key="id" :tree-props="{ children: 'children' }" stripe>
        <el-table-column prop="name" label="菜单名称" width="200" />
        <el-table-column prop="icon" label="图标" width="80">
          <template #default="{ row }">
            <el-icon v-if="resolveIcon(row.icon)"><component :is="resolveIcon(row.icon)" /></el-icon>
          </template>
        </el-table-column>
        <el-table-column prop="path" label="路由路径" />
        <el-table-column prop="permission" label="权限标识" width="220" />
        <el-table-column label="类型" width="80">
          <template #default="{ row }">
            <el-tag v-if="row.type === 0" type="warning">目录</el-tag>
            <el-tag v-else-if="row.type === 1">菜单</el-tag>
            <el-tag v-else type="info">按钮</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="sort" label="排序" width="70" />
        <el-table-column label="状态" width="80">
          <template #default="{ row }">
            <el-tag :type="row.status === 1 ? 'success' : 'danger'">{{ row.status === 1 ? '正常' : '禁用' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.type !== 2 && userStore.hasPermission('system:menu:add')" link type="primary" @click="openDialog(undefined, row.id)">新增子项</el-button>
            <el-button v-if="userStore.hasPermission('system:menu:edit')" link type="primary" @click="openDialog(row)">编辑</el-button>
            <el-popconfirm v-if="userStore.hasPermission('system:menu:delete')" title="确认删除？" @confirm="handleDelete(row.id)">
              <template #reference>
                <el-button link type="danger">删除</el-button>
              </template>
            </el-popconfirm>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="form.id ? '编辑菜单' : '新增菜单'" width="min(580px, 94vw)" top="8vh"
      :close-on-click-modal="false" :show-close="!submitLoading" :close-on-press-escape="!submitLoading" destroy-on-close>
      <el-alert v-if="conflict" type="warning" :closable="false" title="菜单已变更，本次修改未保存">
        <el-button link type="primary" :loading="submitLoading" @click="reload">放弃当前输入，重新加载</el-button>
      </el-alert>
      <el-form ref="formRef" :model="form" :rules="rules" label-width="90px" :disabled="submitLoading || conflict">
        <el-form-item label="上级菜单">
          <el-tree-select
            v-model="form.parent_id"
            :data="parentOptions"
            :props="{ label: 'name', value: 'id', children: 'children' }"
            check-strictly
            clearable
            :value-on-clear="0"
            placeholder="留空为顶级菜单"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="菜单类型">
          <el-radio-group v-model="form.type">
            <el-radio :value="0">目录</el-radio>
            <el-radio :value="1">菜单</el-radio>
            <el-radio :value="2" :disabled="hasChildren">按钮</el-radio>
          </el-radio-group>
          <span v-if="hasChildren" class="form-hint">改为按钮前请先移走子项</span>
        </el-form-item>
        <el-form-item label="菜单名称" prop="name">
          <el-input v-model="form.name" />
        </el-form-item>
        <el-form-item label="路由路径">
          <el-autocomplete
            v-if="form.type === 1"
            v-model="form.path"
            :fetch-suggestions="suggestPages"
            :debounce="0"
            clearable
            placeholder="搜索页面名称或输入自定义路径"
            style="width: 100%"
          >
            <template #default="{ item }">
              <span>{{ item.title }}</span>
              <span class="form-hint">{{ item.value }}</span>
            </template>
          </el-autocomplete>
          <el-input v-else v-model="form.path" />
          <span v-if="unknownPage" class="path-warning">此路径尚未注册，当前访问会显示 404</span>
        </el-form-item>
        <el-form-item label="图标">
          <el-input v-model="form.icon" />
        </el-form-item>
        <el-form-item label="权限标识" v-if="form.type === 2">
          <el-input v-model="form.permission" />
        </el-form-item>
        <el-form-item v-if="userStore.isSuperAdmin" label="关联 API">
          <template v-if="!apiLoading && originalAPIIds === null && !conflict">
            <span>加载失败，保存时将保留原关联</span>
            <el-button link type="primary" @click="apiRetry++">重新加载</el-button>
          </template>
          <el-select
            v-else
            v-model="selectedAPIIds"
            multiple
            filterable
            clearable
            collapse-tags
            collapse-tags-tooltip
            :max-collapse-tags="2"
            :disabled="apiLoading"
            :placeholder="apiLoading ? '正在加载关联 API' : '按模块、操作、方法或路径搜索'"
            style="width: 100%"
          >
            <el-option
              v-for="api in apiOptions"
              :key="api.id"
              :value="api.id"
              :label="[api.group, api.description, api.method, api.path].filter(Boolean).join(' ')"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="排序">
          <el-input-number v-model="form.sort" :min="0" />
        </el-form-item>
        <el-row>
          <el-col :span="12">
            <el-form-item label="显示状态">
              <el-radio-group v-model="form.visible">
                <el-radio :value="1">显示</el-radio>
                <el-radio :value="0">隐藏</el-radio>
              </el-radio-group>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="菜单状态">
              <el-radio-group v-model="form.status">
                <el-radio :value="1">正常</el-radio>
                <el-radio :value="0">禁用</el-radio>
              </el-radio-group>
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>
      <template #footer>
        <el-button :disabled="submitLoading" @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitLoading" :disabled="apiLoading || conflict" @click="handleSubmit">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, type FormInstance } from 'element-plus'
import { getMenuTree, getMenuById, getAllMenuAPIs, createMenu, updateMenu, deleteMenu, type MenuNode, type MenuAPI } from '@/api/menu'
import { ApiError } from '@/utils/request'
import { useUserStore } from '@/store/user'
import { resolveIcon } from '@/utils/icons'
import { flattenMenus } from './role-permissions'
import { menuAPIChanges, suggestMenuPages } from './menu-editor'

defineOptions({ name: 'SystemMenu' })

const userStore = useUserStore()
const router = useRouter()

const loading = ref(false)
const submitLoading = ref(false)
const conflict = ref(false)
const dialogVisible = ref(false)
const hasChildren = ref(false)
const formRef = ref<FormInstance>()
const treeData = ref<MenuNode[]>([])
const apiOptions = ref<MenuAPI[]>([])
const selectedAPIIds = ref<number[]>([])
const originalAPIIds = ref<number[] | null>(null)
const apiLoading = ref(false)
const apiRetry = ref(0)

// A menu cannot move under itself, one of its descendants or a button; the
// backend rejects those too, this just keeps them out of the picker.
function toParentOptions(nodes: MenuNode[], selfId: number, insideSelf = false): MenuNode[] {
  return nodes.map((node) => {
    const blocked = insideSelf || (selfId !== 0 && node.id === selfId)
    return {
      ...node,
      disabled: blocked || node.type === 2,
      children: toParentOptions(node.children || [], selfId, blocked),
    }
  })
}

const parentOptions = computed(() => {
  return [{ id: 0, name: '顶级菜单', children: toParentOptions(treeData.value, form.id) }]
})

const defaultForm = {
  id: 0, revision: 0, parent_id: 0, name: '', path: '',
  icon: '', sort: 0, type: 1, permission: '', visible: 1, status: 1,
}
const form = reactive({ ...defaultForm })

function suggestPages(query: string) {
  return suggestMenuPages(router.getRoutes(), query)
}

const unknownPage = computed(() => form.type === 1 && !!form.path && router.resolve(form.path).name === 'NotFound')

watch([dialogVisible, () => userStore.isSuperAdmin, apiRetry], async ([visible, isAdmin], _, onCleanup) => {
  apiOptions.value = []
  selectedAPIIds.value = []
  originalAPIIds.value = null
  apiLoading.value = false
  if (!visible || !isAdmin) return

  // The tree omits API associations. Load the fresh detail for this dialog
  // and cancel both requests on close to avoid mixing two menus' selections.
  const request = new AbortController()
  onCleanup(() => request.abort())
  apiLoading.value = true
  try {
    const [options, detail] = await Promise.all([
      getAllMenuAPIs(request.signal),
      form.id ? getMenuById(form.id, request.signal) : undefined,
    ])
    if (request.signal.aborted) return
    if (detail && detail.data.revision !== form.revision) {
      conflict.value = true
      return
    }
    apiOptions.value = options.data || []
    originalAPIIds.value = (detail?.data.apis || []).map(api => api.id)
    selectedAPIIds.value = [...originalAPIIds.value]
  } catch {
    // The API client reports the error. Keep api_ids unset until a retry succeeds.
  } finally {
    if (!request.signal.aborted) apiLoading.value = false
  }
})

const rules = {
  name: [{ required: true, message: '请输入菜单名称', trigger: 'blur' }],
}

async function fetchData() {
  loading.value = true
  try {
    const res = await getMenuTree()
    treeData.value = res.data || []
  } finally {
    loading.value = false
  }
}

function openDialog(row?: MenuNode, parentId?: number) {
  hasChildren.value = !!row?.children?.length
  Object.assign(form, { ...defaultForm })
  if (row) {
    Object.assign(form, {
      id: row.id, revision: row.revision, parent_id: row.parent_id, name: row.name, path: row.path,
      icon: row.icon, sort: row.sort, type: row.type,
      permission: row.permission, visible: row.visible, status: row.status,
    })
  } else if (parentId !== undefined) {
    form.parent_id = parentId
  }
  conflict.value = false
  dialogVisible.value = true
}

async function refreshMenus() {
  await Promise.allSettled([fetchData(), userStore.fetchMenus(), userStore.fetchPermissions()])
}

async function reload() {
  if (submitLoading.value) return
  submitLoading.value = true
  try {
    await fetchData()
    const row = flattenMenus(treeData.value).find(node => node.id === form.id)
    if (!row) {
      ElMessage.warning('菜单已不存在，请关闭编辑窗口')
      return
    }
    openDialog(row)
    apiRetry.value++
    formRef.value?.clearValidate()
  } finally {
    submitLoading.value = false
  }
}

async function handleSubmit() {
  if (conflict.value || apiLoading.value || submitLoading.value) return
  await formRef.value?.validate()
  submitLoading.value = true
  try {
    const { id, revision, ...fields } = form
    const changes = userStore.isSuperAdmin ? menuAPIChanges(originalAPIIds.value, selectedAPIIds.value) : {}
    const body = { ...fields, ...changes }
    if (id) {
      await updateMenu(id, { ...body, revision })
    } else {
      await createMenu(body)
    }
    ElMessage.success('操作成功')
    dialogVisible.value = false
    await refreshMenus()
  } catch (error) {
    if (error instanceof ApiError && error.kind === 'conflict') {
      conflict.value = true
    }
  } finally {
    submitLoading.value = false
  }
}

async function handleDelete(id: number) {
  await deleteMenu(id)
  ElMessage.success('删除成功')
  await refreshMenus()
}

onMounted(() => fetchData())
</script>

<style scoped>
.form-hint {
  margin-left: 12px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.path-warning {
  font-size: 12px;
  color: var(--el-color-warning-dark-2);
  line-height: 20px;
}
</style>
