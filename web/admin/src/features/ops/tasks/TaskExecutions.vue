<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { TaskExecution } from './api'
import { formatDateTime } from '@/utils/date-time'
import { deletedCount, executionStatus } from './task-monitor'

const props = defineProps<{ timezone: string; records: TaskExecution[] }>()
const status = ref<TaskExecution['status'] | ''>('')
const page = ref(1)
const pageSize = 10
const filtered = computed(() => status.value ? props.records.filter(row => row.status === status.value) : props.records)
const rows = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize))
watch(status, () => { page.value = 1 })
watch(() => filtered.value.length, total => {
  page.value = Math.min(page.value, Math.max(1, Math.ceil(total / pageSize)))
})
</script>

<template>
  <div class="controls">
    <el-radio-group v-model="status" aria-label="执行结果">
      <el-radio-button value="">全部</el-radio-button>
      <el-radio-button v-for="(item, key) in executionStatus" :key="key" :value="key">{{ item.label }}</el-radio-button>
    </el-radio-group>
    <span class="hint">最近 100 次执行，每次重试单独记录。</span>
  </div>
  <el-table :data="rows" stripe :empty-text="status ? '没有符合条件的执行记录' : '暂无执行记录'">
    <el-table-column label="任务类型 / ID" min-width="190">
      <template #default="{ row }">{{ row.type }}<div class="task-id">{{ row.id }}</div></template>
    </el-table-column>
    <el-table-column prop="queue" label="队列" min-width="86" />
    <el-table-column label="结果" width="78">
      <template #default="{ row }: { row: TaskExecution }">
        <el-tag size="small" :type="executionStatus[row.status]?.type ?? 'info'">{{ executionStatus[row.status]?.label ?? '未知' }}</el-tag>
      </template>
    </el-table-column>
    <el-table-column label="开始 / 结束时间" min-width="178">
      <template #default="{ row }">
        <div>{{ formatDateTime(row.started_at, timezone) }}</div>
        <div>{{ formatDateTime(row.finished_at, timezone) }}</div>
      </template>
    </el-table-column>
    <el-table-column label="耗时" min-width="92">
      <template #default="{ row }">{{ row.duration_ms }} ms</template>
    </el-table-column>
    <el-table-column prop="retried" label="已重试" width="82" />
    <el-table-column label="实际删除" min-width="102">
      <template #default="{ row }">{{ deletedCount(row.deleted) }}</template>
    </el-table-column>
    <el-table-column label="原因" min-width="170">
      <template #default="{ row }">{{ row.reason || '—' }}</template>
    </el-table-column>
  </el-table>
  <el-pagination v-if="filtered.length > pageSize" v-model:current-page="page" :page-size="pageSize"
    :total="filtered.length" layout="total, prev, pager, next" />
</template>

<style scoped>
.hint { font-size: 13px; color: var(--el-text-color-secondary); }
</style>
