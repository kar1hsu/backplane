<script setup lang="ts">
import type { TaskOverview } from './api'
import { formatDateTime } from '@/utils/date-time'
import { workerStatus, type taskSummary } from './task-monitor'

defineProps<{
  timezone: string
  schedulers: TaskOverview['schedulers']
  workers: TaskOverview['workers']
  running: ReturnType<typeof taskSummary>['active']
}>()
</script>

<template>
  <h3>Scheduler 实例</h3>
  <el-table :data="schedulers" row-key="id" stripe max-height="260" empty-text="暂无在线 Scheduler">
    <el-table-column prop="id" label="实例 ID" min-width="220" />
    <el-table-column label="最近心跳" min-width="180">
      <template #default="{ row }">{{ formatDateTime(row.heartbeat_at, timezone) }}</template>
    </el-table-column>
  </el-table>

  <h3>Worker 实例</h3>
  <p class="hint">实例和任务明细来自 Worker 最近一次心跳，可能晚于队列统计。</p>
  <el-table :data="workers" row-key="id" stripe max-height="320" empty-text="暂无 Worker 实例">
    <el-table-column prop="id" label="实例 ID" min-width="192" />
    <el-table-column label="主机 / PID" min-width="148">
      <template #default="{ row }">{{ row.host }} / {{ row.pid }}</template>
    </el-table-column>
    <el-table-column label="状态" width="92">
      <template #default="{ row }">
        <el-tag size="small" :type="row.status === 'active' ? 'success' : 'info'">{{ workerStatus(row.status) }}</el-tag>
      </template>
    </el-table-column>
    <el-table-column prop="concurrency" label="并发上限" width="94" />
    <el-table-column label="监听队列" min-width="172">
      <template #default="{ row }">{{ row.queues?.join('、') || '—' }}</template>
    </el-table-column>
    <el-table-column label="执行中" width="82">
      <template #default="{ row }">{{ row.active?.length ?? 0 }}</template>
    </el-table-column>
    <el-table-column label="启动时间" min-width="178">
      <template #default="{ row }">{{ formatDateTime(row.started_at, timezone) }}</template>
    </el-table-column>
  </el-table>

  <h3>正在处理的任务</h3>
  <el-table :data="running" stripe max-height="320" empty-text="最近一次心跳未上报执行中的任务">
    <el-table-column label="任务类型 / ID" min-width="214">
      <template #default="{ row }">{{ row.type }}<div class="task-id">{{ row.id }}</div></template>
    </el-table-column>
    <el-table-column prop="queue" label="队列" min-width="108" />
    <el-table-column prop="worker" label="Worker 实例" min-width="192" />
    <el-table-column label="开始时间" min-width="178">
      <template #default="{ row }">{{ formatDateTime(row.started_at, timezone) }}</template>
    </el-table-column>
  </el-table>
</template>

<style scoped>
.hint { margin: 0 0 10px; font-size: 13px; color: var(--el-text-color-secondary); }
</style>
