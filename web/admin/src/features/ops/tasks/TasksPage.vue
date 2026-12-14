<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, onScopeDispose, ref, shallowRef } from 'vue'
import { ApiError } from '@/utils/request'
import { getTasks, type TaskOverview, type TaskQueue } from './api'
import { formatDateTime } from '@/utils/date-time'
import { queueStatus, taskSummary } from './task-monitor'
import TaskInstances from './TaskInstances.vue'
import TaskExecutions from './TaskExecutions.vue'
import TaskFailures from './TaskFailures.vue'

defineOptions({ name: 'TaskMonitor' })

const tab = ref('overview')
const active = ref(true)
const loading = ref(false)
const error = ref('')
const overview = shallowRef<TaskOverview>()
const summary = computed(() => taskSummary(overview.value?.queues ?? [], overview.value?.workers ?? []))
let pending: AbortController | undefined

async function refresh() {
  pending?.abort()
  const request = new AbortController()
  pending = request
  loading.value = true
  error.value = ''
  try {
    const { data } = await getTasks(request.signal)
    if (!request.signal.aborted) overview.value = data
  } catch (cause) {
    if (request.signal.aborted) return
    overview.value = undefined
    error.value = cause instanceof ApiError ? cause.message : '任务状态加载失败，请刷新重试'
  } finally {
    if (request === pending) loading.value = false
  }
}

onMounted(refresh)
onDeactivated(() => {
  active.value = false
  pending?.abort()
})
onActivated(() => {
  if (active.value) return
  active.value = true
  void refresh()
})
onScopeDispose(() => pending?.abort())
</script>

<template>
  <el-card class="task-page">
    <template #header>
      <div class="toolbar">
        <h2>任务运维</h2>
        <span v-if="overview" class="secondary">数据时间 {{ formatDateTime(overview.as_of, overview.timezone) }} · {{ overview.timezone }}</span>
        <el-button :loading="loading" @click="refresh">刷新</el-button>
      </div>
    </template>
    <el-alert v-if="error" type="error" :title="error" :closable="false" />
    <div v-else v-loading="loading" class="overview">
      <template v-if="overview">
        <div class="summary">
          <span>Scheduler <strong>{{ overview.schedulers?.length ?? 0 }}</strong> 个在线</span>
          <span>最近心跳 {{ formatDateTime(overview.scheduler_heartbeat_at, overview.timezone) }}</span>
          <span>Worker <strong>{{ summary.online }}</strong> 个在线</span>
          <span>在线并发上限 <strong>{{ summary.concurrency }}</strong></span>
          <span>执行中 <strong>{{ summary.activeCount }}</strong></span>
        </div>
        <el-alert v-if="summary.unserved.length" type="warning" show-icon :closable="false"
          :title="summary.unserved.join('、') + ' 队列有积压且无消费者，请检查 Worker 监听的队列。'" />
        <el-tabs v-model="tab">
          <el-tab-pane name="overview" label="运行概览">
            <h3>队列状态</h3>
            <el-table :data="overview.queues" row-key="name" stripe empty-text="暂无队列">
              <el-table-column prop="name" label="队列" min-width="112" show-overflow-tooltip />
              <el-table-column label="状态" width="108">
                <template #default="{ row }: { row: TaskQueue }">
                  <el-tag size="small" :type="queueStatus[row.status]?.type ?? 'info'">{{ queueStatus[row.status]?.label ?? '未知' }}</el-tag>
                </template>
              </el-table-column>
              <el-table-column prop="consumers" label="消费者" width="82" />
              <el-table-column prop="pending" label="等待" width="74" />
              <el-table-column prop="latency_seconds" label="最长等待（秒）" min-width="130" />
              <el-table-column prop="active" label="执行中" width="82" />
              <el-table-column prop="scheduled" label="延迟" width="76" />
              <el-table-column prop="retry" label="待重试" width="82" />
              <el-table-column prop="archived" label="已归档" width="82" />
              <el-table-column prop="completed" label="完成保留" width="96" />
            </el-table>
            <h3>定时计划</h3>
            <el-table :data="overview.schedules" row-key="name" stripe empty-text="暂无定时计划">
              <el-table-column prop="name" label="任务" min-width="195" show-overflow-tooltip />
              <el-table-column prop="cron" label="Cron" min-width="110" />
              <el-table-column prop="queue" label="队列" min-width="90" />
              <el-table-column prop="timezone" label="时区" min-width="142" />
              <el-table-column label="上次成功投递" min-width="180">
                <template #default="{ row }">{{ formatDateTime(row.last_dispatched_at, row.timezone) }}</template>
              </el-table-column>
              <el-table-column label="下次计划" min-width="180">
                <template #default="{ row }">{{ formatDateTime(row.next_run, row.timezone) }}</template>
              </el-table-column>
            </el-table>
            <p class="secondary">时间按计划时区显示。成功投递表示任务已入队，执行结果见「最近执行」。</p>
          </el-tab-pane>
          <el-tab-pane name="instances" label="运行实例" lazy>
            <TaskInstances :timezone="overview.timezone" :workers="overview.workers ?? []" :schedulers="overview.schedulers ?? []" :running="summary.active" />
          </el-tab-pane>
          <el-tab-pane name="executions" label="最近执行" lazy>
            <TaskExecutions :timezone="overview.timezone" :records="overview.executions ?? []" />
          </el-tab-pane>
          <el-tab-pane name="failures" label="失败任务" lazy>
            <TaskFailures :timezone="overview.timezone" :queues="overview.queues" :active="active && !loading && tab === 'failures'" />
          </el-tab-pane>
        </el-tabs>
      </template>
      <el-empty v-else-if="!loading" description="暂无任务状态" />
    </div>
  </el-card>
</template>

<style scoped>
.overview { min-height: 180px; }
.toolbar, .summary {
  display: flex; flex-wrap: wrap; align-items: center; gap: 10px 20px;
}
.toolbar h2 { margin: 0 auto 0 0; font-size: 16px; font-weight: 600; }
.summary { color: var(--el-text-color-regular); font-size: 14px; margin-bottom: 14px; }
.summary strong { color: var(--el-text-color-primary); font-variant-numeric: tabular-nums; }
.secondary { color: var(--el-text-color-secondary); font-size: 13px; }
p.secondary { margin: 14px 0 0; line-height: 1.6; }
.overview :deep(h3) { margin: 4px 0 10px; font-size: 15px; font-weight: 600; }
.overview :deep(.el-table + h3) { margin-top: 24px; }
.overview :deep(.el-pagination) { margin-top: 16px; justify-content: flex-end; overflow-x: auto; }
.overview :deep(.controls) {
  display: flex; flex-wrap: wrap; align-items: center; gap: 10px 16px;
  /* Element Plus 的按钮外框和键盘焦点环会超出按钮，需避开标签页的裁剪边界。 */
  padding: 3px 3px 0;
  margin-bottom: 14px;
}
.overview :deep(.task-id) { color: var(--el-text-color-secondary); font-size: 12px; overflow-wrap: anywhere; }
@media (max-width: 680px) {
  .toolbar .secondary { order: 1; flex-basis: 100%; }
  .summary { gap: 8px 14px; }
  .overview :deep(.el-pagination) { justify-content: flex-start; }
}
</style>
