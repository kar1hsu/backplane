<script setup lang="ts">
import { computed, onActivated, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useUserStore } from '@/store/user'
import { ApiError } from '@/utils/request'
import { deleteDictionary, getDictionary, listDictionaries, type DictionaryDetail, type DictionaryQuery, type DictionaryRecord } from './api'
import { messageOf } from './form'
import DictionaryDrawer from './DictionaryDrawer.vue'
import DictionaryReferences from './DictionaryReferences.vue'
import { dictionaryUsage } from './dictionary-references'

defineOptions({ name: 'SystemDictionary' })

const user = useUserStore()
const canRead = computed(() => user.hasPermission('system:dictionary:list'))
const canAdd = computed(() => user.hasPermission('system:dictionary:add'))
const canEdit = computed(() => user.hasPermission('system:dictionary:edit'))
const canDelete = computed(() => user.hasPermission('system:dictionary:delete'))
const filter = reactive({ keyword: '', enabled: '' as '' | boolean })
const query = reactive<DictionaryQuery>({ page: 1, page_size: 10 })
const rows = ref<DictionaryRecord[]>([])
const total = ref(0)
const activeId = ref<number>()
const detail = ref<DictionaryDetail>()
const usage = computed(() => detail.value && dictionaryUsage(detail.value))
const loading = ref(false)
const detailLoading = ref(false)
const listError = ref('')
const detailError = ref('')
const forbidden = ref(false)
let listSequence = 0
let detailSequence = 0

async function select(id: number) {
  const sequence = ++detailSequence
  activeId.value = id
  detail.value = undefined
  detailError.value = ''
  detailLoading.value = true
  try {
    const { data } = await getDictionary(id)
    if (sequence === detailSequence) detail.value = { ...data, items: data.items ?? [] }
  } catch (cause) {
    if (sequence === detailSequence) detailError.value = messageOf(cause)
  } finally {
    if (sequence === detailSequence) detailLoading.value = false
  }
}
async function load(preferredId = activeId.value) {
  const sequence = ++listSequence
  ++detailSequence
  detailLoading.value = false
  detailError.value = ''
  detail.value = undefined
  listError.value = ''
  loading.value = true
  try {
    const { data } = await listDictionaries({ ...query })
    if (sequence !== listSequence) return
    const lastPage = Math.max(1, Math.ceil(data.total / query.page_size))
    if (query.page > lastPage) {
      query.page = lastPage
      await load(preferredId)
      return
    }
    rows.value = data.list ?? []
    total.value = data.total
    forbidden.value = false
    activeId.value = rows.value.find(row => row.id === preferredId)?.id ?? rows.value[0]?.id
    if (activeId.value !== undefined) void select(activeId.value)
  } catch (cause) {
    if (sequence !== listSequence) return
    rows.value = []
    total.value = 0
    activeId.value = undefined
    forbidden.value = cause instanceof ApiError && cause.kind === 'forbidden'
    if (!forbidden.value) listError.value = messageOf(cause)
  } finally {
    if (sequence === listSequence) loading.value = false
  }
}
function search() {
  query.keyword = filter.keyword.trim() || undefined
  query.enabled = filter.enabled === '' ? undefined : filter.enabled
  query.page = 1
  void load()
}
function reset() {
  Object.assign(filter, { keyword: '', enabled: '' })
  search()
}
function setPage(next: number) {
  query.page = next
  void load()
}
function setSize(next: number) {
  query.page_size = next
  setPage(1)
}

const drawer = ref(false)
const editing = ref<DictionaryDetail>()
function open(current?: DictionaryDetail) {
  editing.value = current
  drawer.value = true
}
function saved(id: number) {
  drawer.value = false
  if (!editing.value) query.page = 1
  void load(id)
}
async function remove(record: DictionaryRecord) {
  try {
    await ElMessageBox.confirm(`删除字典“${record.name}”及其全部字典项？`, '删除字典', {
      type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消',
    })
  } catch { return }
  try {
    await deleteDictionary(record)
    ElMessage.success('字典已删除')
  } catch { /* Request interceptor shows the failure. */ }
  await load()
}
watch(canRead, allowed => {
  if (allowed) { void load(); return }
  ++listSequence
  ++detailSequence
  rows.value = []
  detail.value = undefined
  drawer.value = false
  loading.value = false
  detailLoading.value = false
}, { immediate: true })
onActivated(() => {
  if (canRead.value && activeId.value && !loading.value && !drawer.value) void select(activeId.value)
})
onBeforeUnmount(() => { ++listSequence; ++detailSequence })
</script>

<template>
  <el-card v-if="canRead && !forbidden">
    <template #header>
      <div class="heading">
        <h2>数据字典</h2>
        <div class="toolbar">
          <el-button :loading="loading" @click="load()">刷新列表</el-button>
          <el-button v-if="canAdd" type="primary" @click="open()">新增字典</el-button>
        </div>
      </div>
    </template>
    <form class="filters" @submit.prevent="search">
      <el-input v-model="filter.keyword" maxlength="64" clearable placeholder="搜索分类名称或标识" aria-label="搜索分类名称或标识" @clear="search" />
      <el-select v-model="filter.enabled" aria-label="分类状态" placeholder="全部状态" @change="search">
        <el-option label="全部状态" value="" /><el-option label="启用" :value="true" /><el-option label="停用" :value="false" />
      </el-select>
      <el-button native-type="submit">查询</el-button>
      <el-button @click="reset">重置</el-button>
    </form>
    <div v-if="listError" class="inline-error" role="alert">{{ listError }} <el-button link type="primary" @click="load()">重试</el-button></div>
    <div v-else v-loading="loading" class="browser">
      <nav class="categories" aria-label="字典分类">
        <h3>字典分类 <span class="secondary">{{ total }}</span></h3>
        <el-empty v-if="!loading && !rows.length" description="暂无匹配分类" :image-size="56" />
        <button v-for="row in rows" :key="row.id" class="category" type="button"
          :aria-pressed="activeId === row.id" :disabled="loading" @click="select(row.id)">
          <span class="category-name"><strong>{{ row.name }}</strong><small class="secondary code">{{ row.code }}</small></span>
          <span class="secondary">{{ row.item_count }} 项</span>
        </button>
      </nav>
      <section v-loading="detailLoading" class="details" aria-label="字典项">
        <div v-if="detailError" class="inline-error" role="alert">{{ detailError }}
          <el-button v-if="activeId !== undefined" link type="primary" @click="select(activeId)">重试</el-button>
        </div>
        <template v-else-if="detail">
          <div class="heading">
            <div>
              <div class="detail-title"><h2>{{ detail.record.name }}</h2>
                <el-tag size="small" :type="detail.record.enabled ? 'success' : 'info'">{{ detail.record.enabled ? '启用' : '停用' }}</el-tag>
              </div>
              <div class="secondary code">{{ detail.record.code }}</div>
            </div>
            <div class="actions">
              <el-button v-if="canEdit" link type="primary" @click="open(detail)">编辑字典</el-button>
              <el-button v-if="canDelete" link type="danger" :disabled="detail.record.enabled || !!usage"
                :title="usage ? '请先解除所有系统配置引用' : detail.record.enabled ? '停用后可删除' : '删除字典'"
                @click="remove(detail.record)">删除字典</el-button>
            </div>
          </div>
          <p v-if="detail.record.description" class="description">{{ detail.record.description }}</p>
          <el-table :data="detail.items" row-key="value" max-height="380" empty-text="此分类暂无字典项">
            <el-table-column prop="label" label="显示标签" min-width="130" show-overflow-tooltip />
            <el-table-column label="字典值" min-width="130" show-overflow-tooltip>
              <template #default="{ row }"><span class="code">{{ row.value }}</span></template>
            </el-table-column>
            <el-table-column prop="sort" label="排序" width="70" />
            <el-table-column label="状态" width="75">
              <template #default="{ row }"><el-tag size="small" :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '停用' }}</el-tag></template>
            </el-table-column>
          </el-table>
          <DictionaryReferences v-if="usage" :usage="usage" />
          <p v-if="usage && canDelete" class="secondary">删除字典前，请先解除所有配置引用。停用配置仍会保留引用。</p>
        </template>
        <el-empty v-else-if="!detailLoading && !loading" description="暂无字典项可展示" :image-size="56" />
      </section>
    </div>
    <div v-if="!listError" class="pager">
      <el-pagination :current-page="query.page" :page-size="query.page_size" :page-sizes="[10, 20, 50]"
        :total="total" layout="total, sizes, prev, pager, next" @update:page-size="setSize" @update:current-page="setPage" />
    </div>
  </el-card>
  <el-empty v-else description="暂无数据字典访问权限" />
  <DictionaryDrawer v-if="drawer" :detail="editing" :writable="editing ? canEdit : canAdd"
    @close="drawer = false" @saved="saved" @reload="drawer = false; load()" />
</template>

<style scoped src="./settings.css"></style>
<style scoped>
.browser { display: grid; grid-template-columns: minmax(180px, 26%) minmax(0, 1fr); min-height: 220px; border: 1px solid var(--el-border-color-lighter); border-radius: 4px; overflow: hidden; }
.categories { padding: 12px 8px; border-right: 1px solid var(--el-border-color-lighter); }
.categories h3 { margin: 2px 8px 10px; font-size: 14px; }
.category { display: flex; align-items: center; justify-content: space-between; gap: 8px; width: 100%; padding: 10px; border: 0; border-radius: 4px; background: transparent; color: var(--el-text-color-primary); text-align: left; cursor: pointer; }
.category:hover { background: var(--el-fill-color-light); }
.category[aria-pressed="true"] { color: var(--el-color-primary); background: var(--el-color-primary-light-9); }
.category-name { display: grid; min-width: 0; gap: 2px; overflow-wrap: anywhere; }
.category > .secondary { white-space: nowrap; }
.details { padding: 16px; min-width: 0; }
.detail-title { display: flex; align-items: center; gap: 8px; margin-bottom: 3px; }
.description { color: var(--el-text-color-regular); margin: 10px 0; white-space: pre-wrap; overflow-wrap: anywhere; }
.details .el-table { margin-top: 12px; }
@media (max-width: 720px) {
  .browser { grid-template-columns: 1fr; }
  .categories { border-right: 0; border-bottom: 1px solid var(--el-border-color-lighter); max-height: 250px; overflow-y: auto; }
}
</style>
