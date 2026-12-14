<script setup lang="ts">
import { computed, onMounted, onScopeDispose, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { clearOperationLogs, deleteOperationLog, exportLogs, getLogList, type LogFilter, type LogKind } from '@/api/operationLog'
import { useUserStore } from '@/store/user'
import { formatDateTime } from '@/utils/date-time'
import { usePagedList } from '@/utils/paged-list'
import { deviceName, emptyLogFilter, logDateRange, logQuery } from './audit-log'
import AuditLogDetail from './AuditLogDetail.vue'
import LogRetentionPreview from './LogRetentionPreview.vue'

const props = defineProps<{ kind: LogKind }>()
const login = props.kind === 'login'
const title = login ? '登录日志' : '操作日志'
const user = useUserStore()
const canExport = computed(() => user.hasPermission(login ? 'system:loginlog:export' : 'system:operlog:export'))
const canDelete = computed(() => !login && user.hasPermission('system:operlog:delete'))
const canClear = computed(() => !login && user.hasPermission('system:operlog:clear'))
const details = ref<InstanceType<typeof AuditLogDetail>>()
const filter = reactive(emptyLogFilter())
const timezone = ref<string>()
const route = useRoute()
const router = useRouter()
const configKey = computed(() => !login && route.name === 'SystemOperLog' && typeof route.query.config_key === 'string'
  ? route.query.config_key.trim() : '')
const shortcuts = [1, 7, 30].map(days => ({
  text: days === 1 ? '今天' : `最近 ${days} 天`,
  value: () => logDateRange(days, new Date(), timezone.value),
}))
const defaultTime = logDateRange(1)
const displayedFilter = shallowRef<LogFilter>()
let applied = logQuery(filter, configKey.value)
// Keep paging and CSV export tied to the last successful query, even when
// the user edits the search form or a newer search fails.
const { page, pageSize, tableData, total, loading, fetchData, changePage } = usePagedList(async (query, signal) => {
  const current = applied
  try {
    const result = await getLogList(props.kind, { ...query, ...current }, signal)
    if (!signal.aborted) {
      displayedFilter.value = current
      timezone.value = result.data.timezone
    }
    return result
  } catch (error) {
    if (!signal.aborted && displayedFilter.value) applied = displayedFilter.value
    throw error
  }
})

function search() {
  applied = logQuery(filter, configKey.value)
  void fetchData(1)
}

// KeepAlive retains both log pages. Only update the active operation log
// and keep unsent edits in the form separate from the applied filters.
watch([() => route.name, configKey], ([name, key], [, previous]) => {
  if (login || name !== 'SystemOperLog' || (!key && !previous && !applied.config_key)) return
  // Never show or export a different key's records if this request fails.
  if ((displayedFilter.value?.config_key ?? '') !== key) {
    tableData.value = []
    total.value = 0
    displayedFilter.value = undefined
  }
  applied = { ...applied, config_key: key || undefined }
  void fetchData(1)
})

function clearConfigKey() {
  void router.replace({ query: { ...route.query, config_key: undefined } })
}

function reset() {
  Object.assign(filter, emptyLogFilter())
  if (configKey.value) {
    applied = {}
    clearConfigKey()
    return
  }
  search()
}

function filterBy(field: 'username' | 'client_ip' | 'module' | 'keyword', value: string) {
  filter[field] = value
  search()
}

const exporting = ref(false)
let download: AbortController | undefined
async function exportCSV() {
  if (!canExport.value || exporting.value || !displayedFilter.value) return
  exporting.value = true
  const request = new AbortController()
  download = request
  try {
    const { file, filename } = await exportLogs(props.kind, displayedFilter.value, request.signal)
    if (request.signal.aborted) return
    const link = document.createElement('a')
    const url = URL.createObjectURL(file)
    link.href = url
    link.download = filename || title + '.csv'
    document.body.appendChild(link)
    link.click()
    link.remove()
    setTimeout(() => URL.revokeObjectURL(url), 0)
  } catch { /* The request handler displays the export failure. */ }
  finally { exporting.value = false }
}

async function remove(id: number) {
  if (!canDelete.value) return
  try {
    await deleteOperationLog(id)
    ElMessage.success('日志已删除')
    await fetchData(tableData.value.length === 1 && page.value > 1 ? page.value - 1 : page.value)
  } catch { /* Error shown by the API client. */ }
}

async function clear() {
  if (!canClear.value) return
  try {
    await ElMessageBox.confirm('将永久删除全部操作日志，包括当前筛选范围外的记录。登录日志不受影响。', '清空操作日志', {
      type: 'warning', confirmButtonText: '确认清空', cancelButtonText: '取消',
    })
  } catch { return }
  try {
    await clearOperationLogs()
    ElMessage.success('操作日志已清空')
    await fetchData(1)
  } catch { /* Error shown by the API client. */ }
}

onMounted(() => fetchData())
onScopeDispose(() => download?.abort())
</script>

<template>
  <el-card>
    <template #header>
      <div class="header">
        <span>{{ title }} <small v-if="timezone" class="timezone">系统时区 {{ timezone }}</small></span>
        <el-space wrap>
          <LogRetentionPreview v-if="!login && timezone && user.hasPermission('system:operlog:list')" :timezone="timezone" />
          <el-button v-if="canExport" :loading="exporting" :disabled="loading || !total"
            title="导出本次查询的全部结果" @click="exportCSV">导出 CSV</el-button>
          <el-button v-if="canClear" type="danger" plain @click="clear">清空日志</el-button>
        </el-space>
      </div>
    </template>

    <el-form inline :model="filter" @submit.prevent="search">
      <el-form-item v-if="configKey" label="配置键">
        <el-tag class="config-key" closable :title="configKey" @close="clearConfigKey">{{ configKey }}</el-tag>
      </el-form-item>
      <el-form-item :label="login ? '登录账号' : '操作人'">
        <el-input v-model="filter.username" placeholder="用户名" clearable />
      </el-form-item>
      <el-form-item v-if="!login" label="模块">
        <el-input v-model="filter.module" placeholder="模块名称" clearable />
      </el-form-item>
      <el-form-item label="IP">
        <el-input v-model="filter.client_ip" placeholder="客户端 IP" clearable />
      </el-form-item>
      <el-form-item label="结果">
        <el-select v-model="filter.success" clearable placeholder="全部">
          <el-option label="成功" value="true" />
          <el-option label="失败" value="false" />
        </el-select>
      </el-form-item>
      <el-form-item label="关键词">
        <el-input v-model="filter.keyword" class="keyword" clearable
          :placeholder="login ? '登录 / 登出 / 原因 / 设备' : '操作 / 路径 / 变更内容'" />
      </el-form-item>
      <el-form-item label="时间" class="time-filter">
        <el-date-picker v-model="filter.range" type="datetimerange" :shortcuts="shortcuts" :default-time="defaultTime"
          value-format="YYYY-MM-DD HH:mm:ss" :disabled="!timezone" range-separator="至" start-placeholder="开始" end-placeholder="结束" />
      </el-form-item>
      <el-form-item>
        <el-button type="primary" native-type="submit">查询</el-button>
        <el-button @click="reset">重置</el-button>
      </el-form-item>
    </el-form>

    <el-table :data="tableData" v-loading="loading" stripe row-key="id">
      <el-table-column prop="id" label="ID" width="70" />
      <el-table-column label="时间" width="175">
        <template #default="{ row }">{{ formatDateTime(row.created_at, timezone) }}</template>
      </el-table-column>
      <el-table-column :label="login ? '登录账号' : '操作人'" min-width="100" show-overflow-tooltip>
        <template #default="{ row }">
          <button v-if="row.username" class="filter-link" type="button" title="按此账号筛选"
            @click="filterBy('username', row.username)">{{ row.username }}</button>
          <span v-else>—</span>
        </template>
      </el-table-column>
      <el-table-column v-if="!login" label="模块" min-width="100" show-overflow-tooltip>
        <template #default="{ row }">
          <button v-if="row.module" class="filter-link" type="button" title="按此模块筛选"
            @click="filterBy('module', row.module)">{{ row.module }}</button>
          <span v-else>—</span>
        </template>
      </el-table-column>
      <el-table-column label="行为" :width="login ? 76 : 116" show-overflow-tooltip>
        <template #default="{ row }">
          <button v-if="login && row.action" class="filter-link" type="button"
            title="按此行为筛选" @click="filterBy('keyword', row.action)">{{ row.action }}</button>
          <span v-else>{{ row.action || '—' }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="!login" label="请求路径" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">
          <span class="method">{{ row.method }}</span> {{ row.path }}
        </template>
      </el-table-column>
      <el-table-column label="IP" min-width="138" show-overflow-tooltip>
        <template #default="{ row }">
          <button v-if="row.client_ip" class="filter-link" type="button" title="按此 IP 筛选"
            @click="filterBy('client_ip', row.client_ip)">{{ row.client_ip }}</button>
          <span v-else>—</span>
        </template>
      </el-table-column>
      <el-table-column label="结果" width="74">
        <template #default="{ row }">
          <el-tag :type="row.success ? 'success' : 'danger'" size="small">{{ row.success ? '成功' : '失败' }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="login" label="失败原因" min-width="146" show-overflow-tooltip>
        <template #default="{ row }">{{ row.error_msg || '—' }}</template>
      </el-table-column>
      <el-table-column v-if="login" label="设备" min-width="152" show-overflow-tooltip>
        <template #default="{ row }">{{ deviceName(row.user_agent) }}</template>
      </el-table-column>
      <el-table-column v-else label="耗时" width="88">
        <template #default="{ row }">{{ row.latency_ms }} ms</template>
      </el-table-column>
      <el-table-column label="操作" :width="canDelete ? 118 : 72" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="details?.open(row.id)">详情</el-button>
          <el-popconfirm v-if="canDelete" title="确认删除该条日志？" @confirm="remove(row.id)">
            <template #reference><el-button link type="danger">删除</el-button></template>
          </el-popconfirm>
        </template>
      </el-table-column>
    </el-table>
    <el-pagination v-model:current-page="page" v-model:page-size="pageSize" :total="total" :page-sizes="[10, 20, 50, 100]"
      layout="total, sizes, prev, pager, next" @change="changePage" />
    <AuditLogDetail v-if="timezone" ref="details" :kind="kind" :timezone="timezone" />
  </el-card>
</template>

<style scoped>
.header { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 8px; }
.timezone { margin-left: 8px; color: var(--el-text-color-secondary); font-weight: normal; }
.el-form-item { margin-right: 16px; max-width: 100%; }
.config-key { max-width: min(360px, 56vw); }
.config-key :deep(.el-tag__content) { overflow: hidden; text-overflow: ellipsis; }
.el-input { width: 140px; }
.el-select { width: 102px; }
.keyword { width: 204px; }
.time-filter { width: min(410px, 100%); }
.time-filter :deep(.el-range-editor) { min-width: 0; width: 100%; }
.filter-link {
  border: 0; background: none; padding: 0; cursor: pointer;
  color: inherit; font: inherit; text-align: left; white-space: nowrap;
}
.filter-link:hover, .filter-link:focus-visible { color: var(--el-color-primary); text-decoration: underline; }
.method { font-size: 12px; color: var(--el-text-color-secondary); }
.el-pagination { margin-top: 16px; justify-content: flex-end; overflow-x: auto; }
@media (max-width: 640px) {
  .el-form-item { margin-right: 0; width: 100%; }
  .el-input, .el-select { width: 100%; }
  .el-pagination { justify-content: flex-start; }
}
</style>
