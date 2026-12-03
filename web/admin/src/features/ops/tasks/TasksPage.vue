<template>
  <div class="task-page">
    <div class="page-toolbar"><h2>任务运维</h2><el-button :loading="loading" @click="refresh">刷新</el-button></div>
    <el-alert v-if="overviewError" :title="overviewError" type="error" :closable="false" />
    <el-card v-loading="loading">
      <template #header>定时计划</template>
      <el-table :data="schedules" empty-text="暂无计划">
        <el-table-column prop="name" label="任务" min-width="210" />
        <el-table-column prop="cron" label="Cron" width="130" />
        <el-table-column prop="queue" label="队列" width="100" />
        <el-table-column prop="timezone" label="时区" min-width="160" />
        <el-table-column label="下一计划时间" min-width="210"><template #default="{ row }">{{ formatTime(row.next_run, row.timezone) }}</template></el-table-column>
      </el-table>
      <p class="hint">按计划定义计算下一次时间，不代表 Scheduler 当前运行状态。</p>
    </el-card>
    <el-card>
      <template #header>队列状态</template>
      <el-table :data="queues" stripe empty-text="暂无队列，任务入队后会显示状态">
        <el-table-column prop="name" label="队列" min-width="140" />
        <el-table-column prop="pending" label="等待" width="85" />
        <el-table-column prop="active" label="执行中" width="85" />
        <el-table-column prop="scheduled" label="延迟" width="85" />
        <el-table-column prop="retry" label="待重试" width="85" />
        <el-table-column prop="archived" label="已归档" width="85" />
        <el-table-column prop="completed" label="完成保留" width="100" />
        <el-table-column prop="latency_seconds" label="最长等待（秒）" width="140" />
        <el-table-column label="状态" width="100"><template #default="{ row }"><el-tag :type="row.paused ? 'warning' : 'success'">{{ row.paused ? '已暂停' : '正常' }}</el-tag></template></el-table-column>
      </el-table>
    </el-card>
    <el-card>
      <template #header>失败任务</template>
      <el-form inline>
        <el-form-item label="队列"><el-select v-model="queue" placeholder="选择队列" style="width: 180px" @change="searchFailures"><el-option v-for="item in queues" :key="item.name" :label="item.name" :value="item.name" /></el-select></el-form-item>
        <el-form-item label="状态"><el-radio-group v-model="state" @change="searchFailures"><el-radio-button value="retry">待重试</el-radio-button><el-radio-button value="archived">已归档</el-radio-button></el-radio-group></el-form-item>
      </el-form>
      <el-alert v-if="failuresError" :title="failuresError" type="error" :closable="false">
        <el-button size="small" @click="loadFailures">重试</el-button>
      </el-alert>
      <el-table v-loading="failuresLoading" :data="failures" :empty-text="failuresError ? '失败任务未能加载' : '暂无失败任务'">
        <el-table-column prop="id" label="任务 ID" min-width="220" show-overflow-tooltip />
        <el-table-column prop="type" label="类型" min-width="150" />
        <el-table-column label="重试次数" width="110"><template #default="{ row }">{{ row.retried }} / {{ row.max_retry }}</template></el-table-column>
        <el-table-column label="最后失败时间" width="200"><template #default="{ row }">{{ formatTime(row.last_failed_at) }}</template></el-table-column>
        <el-table-column label="下次重试时间" width="200"><template #default="{ row }">{{ formatTime(row.next_process_at) }}</template></el-table-column>
        <el-table-column prop="last_error" label="错误原因" min-width="250" show-overflow-tooltip />
      </el-table>
      <el-pagination v-model:current-page="page" :page-size="20" :total="total" layout="total, prev, pager, next" class="pagination" @current-change="loadFailures" />
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ApiError } from '@/utils/request'
import { getFailedTasks, getTasks, type FailedTask, type TaskQueue, type TaskSchedule } from './api'

defineOptions({ name: 'TaskMonitor' })
const schedules = ref<TaskSchedule[]>([])
const queues = ref<TaskQueue[]>([])
const failures = ref<FailedTask[]>([])
const queue = ref('')
const state = ref<'retry' | 'archived'>('retry')
const page = ref(1)
const total = ref(0)
const loading = ref(false)
const failuresLoading = ref(false)
const overviewError = ref('')
const failuresError = ref('')
const formatTime = (value: string | null, timeZone?: string) => value ? new Date(value).toLocaleString(undefined, { timeZone }) : '—'
let failuresVersion = 0
async function refresh() {
  if (loading.value) return
  loading.value = true
  try {
    const { data } = await getTasks()
    schedules.value = data.schedules
    queues.value = data.queues
    if (!data.queues.some(item => item.name === queue.value)) { queue.value = data.queues[0]?.name || ''; page.value = 1 }
    overviewError.value = ''
    await loadFailures()
  } catch (error) {
    overviewError.value = error instanceof ApiError ? error.message : '任务状态加载失败，请重试'
    schedules.value = []; queues.value = []; failures.value = []; total.value = 0; queue.value = ''
    failuresVersion++
    failuresLoading.value = false
    failuresError.value = ''
  }
  finally { loading.value = false }
}
function searchFailures() { page.value = 1; void loadFailures() }
async function loadFailures() {
  const version = ++failuresVersion
  if (!queue.value) { failures.value = []; total.value = 0; failuresError.value = ''; failuresLoading.value = false; return }
  failuresLoading.value = true
  try {
    const { data } = await getFailedTasks({ queue: queue.value, state: state.value, page: page.value, page_size: 20 })
    if (version === failuresVersion) { failures.value = data.list ?? []; total.value = data.total; failuresError.value = '' }
  } catch (error) {
    if (version === failuresVersion) { failures.value = []; total.value = 0; failuresError.value = error instanceof ApiError ? error.message : '失败任务加载失败，请重试' }
  }
  finally { if (version === failuresVersion) failuresLoading.value = false }
}
onMounted(refresh)
</script>

<style scoped>
.task-page { display: flex; flex-direction: column; gap: 20px; }
.page-toolbar { display: flex; align-items: center; justify-content: space-between; }
.page-toolbar h2 { margin: 0; font-size: 20px; font-weight: 500; }
.hint { margin: 12px 0 0; color: var(--el-text-color-secondary); font-size: 13px; }
.pagination { margin-top: 20px; justify-content: flex-end; }
</style>
