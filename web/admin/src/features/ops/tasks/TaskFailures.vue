<script setup lang="ts">
import { getFailedTasks, type TaskQueue } from './api'
import { formatDateTime } from '@/utils/date-time'
import { useTaskFailures } from './use-task-failures'

const props = defineProps<{ timezone: string; queues: TaskQueue[]; active: boolean }>()
const { queue, state, page, pageSize, total, rows, error, loading, retry } =
  useTaskFailures(() => props.queues, () => props.active, getFailedTasks)
</script>

<template>
  <div class="controls">
    <el-select v-model="queue" aria-label="队列" placeholder="选择队列" :disabled="!queues.length">
      <el-option v-for="item in queues" :key="item.name" :label="item.name" :value="item.name" />
    </el-select>
    <el-radio-group v-model="state" aria-label="失败状态">
      <el-radio-button value="retry">待重试</el-radio-button>
      <el-radio-button value="archived">已归档</el-radio-button>
    </el-radio-group>
  </div>
  <el-alert v-if="error" :title="error" type="error" :closable="false">
    <el-button size="small" @click="retry">重新加载</el-button>
  </el-alert>
  <template v-else>
    <el-table v-loading="loading" :data="rows" stripe :empty-text="queues.length ? '暂无失败任务' : '暂无可查询的队列'">
      <el-table-column label="任务类型 / ID" min-width="210">
        <template #default="{ row }">{{ row.type }}<div class="task-id">{{ row.id }}</div></template>
      </el-table-column>
      <el-table-column label="重试次数" width="100">
        <template #default="{ row }">{{ row.retried }} / {{ row.max_retry }}</template>
      </el-table-column>
      <el-table-column label="最后失败时间" min-width="178">
        <template #default="{ row }">{{ formatDateTime(row.last_failed_at, timezone) }}</template>
      </el-table-column>
      <el-table-column label="下次重试时间" min-width="178">
        <template #default="{ row }">{{ formatDateTime(row.next_process_at, timezone) }}</template>
      </el-table-column>
      <el-table-column prop="last_error" label="错误原因" min-width="220" />
    </el-table>
    <el-pagination v-if="total > pageSize" v-model:current-page="page" :page-size="pageSize" :total="total"
      layout="total, prev, pager, next" />
  </template>
</template>

<style scoped>
.el-select { width: min(210px, 100%); }
</style>
