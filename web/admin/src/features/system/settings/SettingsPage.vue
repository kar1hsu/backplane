<script setup lang="ts">
import { computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useUserStore } from '@/store/user'
import { ApiError } from '@/utils/request'
import { batchUpdateConfigs, configTypeLabel, deleteConfig, listConfigDictionaries, listConfigs, refreshConfig, type ConfigDictionary, type ConfigRecord } from './api'
import { editorValue, messageOf, validateValue } from './form'
import { formatSettingJson } from './format-json'
import ConfigDrawer from './ConfigDrawer.vue'
import ConfigValueInput from './ConfigValueInput.vue'

defineOptions({ name: 'SystemConfig' })

const user = useUserStore()
const canRead = ref(false)
const forbidden = ref(false)
const canEdit = computed(() => canRead.value && user.hasPermission('system:config:edit'))
const canAdd = computed(() => canRead.value && user.hasPermission('system:config:add'))
const canDelete = computed(() => canRead.value && user.hasPermission('system:config:delete'))
const rows = ref<ConfigRecord[]>([])
const loading = ref(false)
const error = ref('')
const filter = reactive({ keyword: '', group: '', enabled: '' as '' | boolean })
const page = ref(1)
const pageSize = ref(10)
const groups = computed(() => [...new Set(rows.value.map(row => row.group).filter(Boolean))])
const filtered = computed(() => {
  const keyword = filter.keyword.trim().toLowerCase()
  return rows.value.filter(row =>
    (!filter.group || row.group === filter.group) &&
    (filter.enabled === '' || row.enabled === filter.enabled) &&
    [row.key, row.name, row.group, row.remark].some(text => (text ?? '').toLowerCase().includes(keyword)))
})
const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize.value, page.value * pageSize.value))
watch([() => filter.keyword, () => filter.group, () => filter.enabled, pageSize], () => { page.value = 1 })
watch(() => filtered.value.length, count => { page.value = Math.min(page.value, Math.max(1, Math.ceil(count / pageSize.value))) })
let listSequence = 0
async function load() {
  const sequence = ++listSequence
  loading.value = true
  error.value = ''
  try {
    const { data } = await listConfigs()
    if (sequence !== listSequence) return
    rows.value = (data ?? []).map(row => ({ ...row, enabled: row.enabled ?? true }))
    canRead.value = true
    forbidden.value = false
  } catch (cause) {
    if (sequence !== listSequence) return
    rows.value = []
    canRead.value = false
    forbidden.value = cause instanceof ApiError && cause.kind === 'forbidden'
    drawer.value = false
    preview.value = undefined
    endBatch()
    if (!forbidden.value) error.value = messageOf(cause)
  } finally {
    if (sequence === listSequence) loading.value = false
  }
}
const drawer = ref(false)
const selected = ref<ConfigRecord>()
function open(row?: ConfigRecord) {
  selected.value = row
  drawer.value = true
}
const preview = ref<ConfigRecord>()
const jsonText = computed(() => {
  const raw = preview.value?.value ?? ''
  // Historical data may contain invalid JSON. Keep it inspectable.
  try { JSON.parse(raw); return formatSettingJson(raw) } catch { return raw }
})

const batch = ref(false)
const drafts = ref<Record<number, string>>({})
const saving = ref(false)
const batchError = ref('')
const batchConflict = ref(false)
const changes = computed(() => batch.value ? rows.value.filter(row =>
  row.editable !== false && drafts.value[row.id] !== editorValue(row.type, row.value)) : [])
const dictionaries = ref<ConfigDictionary[]>([])
const dictionaryError = ref('')
let dictionarySequence = 0
async function loadDictionaries() {
  const sequence = ++dictionarySequence
  try {
    const { data } = await listConfigDictionaries()
    if (sequence !== dictionarySequence) return
    dictionaries.value = data
    dictionaryError.value = ''
  } catch (cause) {
    if (sequence !== dictionarySequence) return
    dictionaries.value = []
    dictionaryError.value = messageOf(cause)
  }
}
const byDictionary = computed(() => new Map(dictionaries.value.map(dict => [dict.id, dict])))
function rowOptions(row: ConfigRecord) {
  return row.dictionary_id ? byDictionary.value.get(row.dictionary_id)?.items ?? [] : []
}
function displayValue(row: ConfigRecord) {
  if (row.type === 'select' && row.dictionary_id === null) return row.value + '（待绑定字典）'
  if (row.type === 'select') return rowOptions(row).find(item => item.value === row.value)?.label ?? row.value + '（已不可选）'
  return row.value || '—'
}
function startBatch() {
  drafts.value = Object.fromEntries(rows.value.map(row => [row.id, editorValue(row.type, row.value)]))
  batchError.value = ''
  batch.value = true
}
function endBatch() {
  batch.value = false
  drafts.value = {}
  batchError.value = ''
  batchConflict.value = false
}
async function cancelBatch() {
  if (changes.value.length) {
    try { await ElMessageBox.confirm('放弃本次批量编辑中的修改？', '取消批量编辑', { confirmButtonText: '放弃修改', cancelButtonText: '继续编辑' }) }
    catch { return }
  }
  endBatch()
  await load()
}
async function saveBatch() {
  if (saving.value || batchConflict.value || !canEdit.value || !changes.value.length) return
  batchError.value = ''
  for (const row of changes.value) {
    const problem = validateValue(row.type, drafts.value[row.id], rowOptions(row))
    if (problem) { batchError.value = row.key + '：' + problem; return }
  }
  saving.value = true
  try {
    await batchUpdateConfigs(changes.value.map(row => ({ key: row.key, value: drafts.value[row.id], revision: row.revision })))
    ElMessage.success('修改已保存')
    endBatch()
    await load()
  } catch (cause) {
    batchConflict.value = cause instanceof ApiError && cause.kind === 'conflict'
    batchError.value = messageOf(cause)
  } finally {
    saving.value = false
  }
}
const refreshing = ref<string | null>(null)
async function refresh(key?: string) {
  if (refreshing.value !== null) return
  refreshing.value = key ?? ''
  try {
    await refreshConfig(key)
    ElMessage.success(key ? '配置缓存已刷新' : '全部配置缓存已刷新')
  } catch { /* Request interceptor shows the failure. */ }
  finally { refreshing.value = null }
}
async function remove(row: ConfigRecord) {
  try {
    await ElMessageBox.confirm(`删除配置“${row.name}”（${row.key}）？`, '删除配置', { type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消' })
  } catch { return }
  try { await deleteConfig(row); ElMessage.success('配置已删除') }
  catch { /* Request interceptor shows the failure. */ }
  await load()
}
function resetFilter() {
  Object.assign(filter, { keyword: '', group: '', enabled: '' })
}
function refreshList() {
  void load()
  void loadDictionaries()
}
onMounted(refreshList)
let revisiting = false
onDeactivated(() => { revisiting = true })
onActivated(() => {
  if (revisiting) void loadDictionaries()
  revisiting = false
})
onBeforeUnmount(() => { ++listSequence; ++dictionarySequence })
</script>

<template>
  <el-card v-if="!forbidden">
    <template #header>
      <div class="heading">
        <h2>系统配置</h2>
        <div class="toolbar">
          <template v-if="!batch">
            <el-button :loading="loading" @click="refreshList">刷新列表</el-button>
            <el-button v-if="canEdit" :loading="refreshing === ''" :disabled="refreshing !== null" @click="refresh()">刷新全部缓存</el-button>
            <el-button v-if="canEdit" :disabled="loading || !rows.length" @click="startBatch">批量编辑</el-button>
            <el-button v-if="canAdd" type="primary" @click="open()">新增配置</el-button>
          </template>
          <template v-else>
            <el-button :disabled="saving" @click="cancelBatch">{{ batchConflict ? '放弃修改并重新加载' : '取消批量编辑' }}</el-button>
            <el-button v-if="!batchConflict" type="primary" :disabled="!changes.length || !canEdit" :loading="saving" @click="saveBatch">保存修改（{{ changes.length }}）</el-button>
          </template>
        </div>
      </div>
    </template>
    <div class="filters">
      <el-input v-model="filter.keyword" clearable placeholder="搜索名称、配置键或备注" aria-label="搜索配置" />
      <el-select v-model="filter.group" clearable placeholder="全部分组" aria-label="配置分组">
        <el-option v-for="group in groups" :key="group" :value="group" :label="group" />
      </el-select>
      <el-select v-model="filter.enabled" aria-label="配置状态">
        <el-option label="全部状态" value="" /><el-option label="启用" :value="true" /><el-option label="停用" :value="false" />
      </el-select>
      <el-button @click="resetFilter">重置</el-button>
    </div>
    <div v-if="error" class="inline-error" role="alert">{{ error }} <el-button link type="primary" @click="load">重试</el-button></div>
    <div v-if="dictionaryError" class="inline-error" role="alert">加载字典选项失败：{{ dictionaryError }}
      <el-button link type="primary" @click="loadDictionaries">重试</el-button>
    </div>
    <el-alert v-if="batchError" :title="batchError" type="error" :closable="false"
      :description="batchConflict ? '当前输入已保留，可以先复制需要保留的内容。' : undefined" />
    <el-table v-if="!error" v-loading="loading" :data="visible" row-key="id" empty-text="暂无匹配配置">
      <el-table-column label="配置名称" min-width="195">
        <template #default="{ row }"><div>{{ row.name }}</div><div class="code secondary">{{ row.key }}</div></template>
      </el-table-column>
      <el-table-column prop="group" label="分组" min-width="90" show-overflow-tooltip />
      <el-table-column label="类型" width="95"><template #default="{ row }">{{ configTypeLabel(row.type) }}</template></el-table-column>
      <el-table-column label="配置值" min-width="175">
        <template #default="{ row }">
          <ConfigValueInput v-if="batch && row.editable !== false" v-model="drafts[row.id]" compact
            :disabled="saving || !canEdit" :type="row.type" :options="rowOptions(row)" />
          <el-button v-else-if="row.type === 'json' && row.value" link type="primary" @click="preview = row">查看 JSON</el-button>
          <span v-else class="value-text">{{ displayValue(row) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="状态" width="72">
        <template #default="{ row }"><el-tag size="small" :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '停用' }}</el-tag></template>
      </el-table-column>
      <el-table-column label="来源" width="72"><template #default="{ row }">{{ row.builtin ? '内置' : '自定义' }}</template></el-table-column>
      <el-table-column v-if="!batch" label="操作" width="150" fixed="right">
        <template #default="{ row }">
          <div class="actions">
            <el-button link type="primary" @click="open(row)">{{ canEdit ? '编辑' : '查看' }}</el-button>
            <el-button v-if="canEdit" link type="primary" :loading="refreshing === row.key" :disabled="refreshing !== null" @click="refresh(row.key)">刷新</el-button>
            <el-button v-if="canDelete && !row.builtin" link type="danger" :disabled="row.enabled" :title="row.enabled ? '停用后可删除' : '删除配置'" @click="remove(row)">删除</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>
    <div class="pager">
      <el-pagination v-model:current-page="page" v-model:page-size="pageSize" :page-sizes="[10, 20, 50]"
        :total="filtered.length" layout="total, sizes, prev, pager, next" />
    </div>
  </el-card>
  <el-empty v-else description="暂无系统配置访问权限" />
  <ConfigDrawer v-if="drawer" :dictionaries="dictionaries" :record="selected" :writable="selected ? canEdit : canAdd"
    @close="drawer = false" @saved="drawer = false; load()" @reload="drawer = false; refreshList()" />
  <el-dialog :model-value="!!preview" title="查看 JSON" width="min(680px, 94vw)" @close="preview = undefined">
    <div class="code secondary">{{ preview?.key }}</div>
    <pre class="json-preview">{{ jsonText }}</pre>
  </el-dialog>
</template>

<style scoped src="./settings.css"></style>
<style scoped>
.value-text { display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; overflow-wrap: anywhere; white-space: pre-wrap; }
.json-preview { max-height: 60vh; overflow: auto; padding: 14px; background: var(--el-fill-color-light); border-radius: 4px; tab-size: 2; }
</style>
