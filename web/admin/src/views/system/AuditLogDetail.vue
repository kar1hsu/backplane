<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import { getLogById, type LogKind, type OperationLog } from '@/api/operationLog'
import { formatDateTime } from '@/utils/date-time'
import { deviceName, logParams } from './audit-log'

const props = defineProps<{ kind: LogKind; timezone: string }>()
const login = props.kind === 'login'
const visible = ref(false)
const loading = ref(false)
const detail = shallowRef<OperationLog>()
const params = computed(() => [
  { name: '请求', value: logParams(detail.value?.req_params ?? '') },
  { name: '响应', value: logParams(detail.value?.resp_params ?? '') },
])
let pending: AbortController | undefined

async function open(id: number) {
  pending?.abort()
  const request = new AbortController()
  pending = request
  detail.value = undefined
  visible.value = true
  loading.value = true
  try {
    const { data } = await getLogById(props.kind, id, request.signal)
    if (!request.signal.aborted) detail.value = data
  } catch {
    if (!request.signal.aborted) visible.value = false
  } finally {
    if (request === pending) loading.value = false
  }
}

onScopeDispose(() => pending?.abort())
defineExpose({ open })
</script>

<template>
  <el-dialog v-model="visible" :title="login ? '登录日志详情' : '操作日志详情'"
    width="min(740px, 94vw)" top="8vh" destroy-on-close @close="pending?.abort()">
    <div v-if="loading" v-loading="loading" class="loading" />
    <template v-else-if="detail">
      <el-descriptions :column="2" border class="details">
        <el-descriptions-item :label="login ? '登录账号' : '操作人'">
          {{ detail.username || '—' }}<span v-if="detail.user_id">（ID {{ detail.user_id }}）</span>
        </el-descriptions-item>
        <el-descriptions-item label="时间">{{ formatDateTime(detail.created_at, timezone) }} · {{ timezone }}</el-descriptions-item>
        <el-descriptions-item label="行为">{{ detail.action || '—' }}</el-descriptions-item>
        <el-descriptions-item label="结果">
          <el-tag :type="detail.success ? 'success' : 'danger'" size="small">{{ detail.success ? '成功' : '失败' }}</el-tag>
        </el-descriptions-item>
        <el-descriptions-item v-if="!detail.success" label="失败原因" :span="2">{{ detail.error_msg || '—' }}</el-descriptions-item>
        <el-descriptions-item label="IP">{{ detail.client_ip || '—' }}</el-descriptions-item>
        <el-descriptions-item v-if="login" label="设备">{{ deviceName(detail.user_agent) }}</el-descriptions-item>
        <el-descriptions-item v-if="!login" label="耗时">{{ detail.latency_ms }} ms</el-descriptions-item>
        <el-descriptions-item v-if="!login" label="角色">{{ detail.role_codes || '—' }}</el-descriptions-item>
        <el-descriptions-item v-if="!login" label="模块">{{ detail.module || '—' }}</el-descriptions-item>
        <el-descriptions-item v-if="!login" label="HTTP 状态">{{ detail.status }}</el-descriptions-item>
        <el-descriptions-item v-if="!login" label="业务码">{{ detail.biz_code }}</el-descriptions-item>
        <el-descriptions-item v-if="!login" label="请求路径" :span="2">{{ detail.method }} {{ detail.path }}</el-descriptions-item>
        <el-descriptions-item label="User-Agent" :span="2">{{ detail.user_agent || '—' }}</el-descriptions-item>
        <el-descriptions-item v-if="detail.trace_id" label="跟踪 ID" :span="2">{{ detail.trace_id }}</el-descriptions-item>
      </el-descriptions>
      <template v-if="!login">
        <el-table v-if="detail.changes?.length" :data="detail.changes" border max-height="280px" class="changes">
          <el-table-column prop="field" label="变更字段" min-width="140" />
          <el-table-column v-for="column in (['before', 'after'] as const)" :key="column"
            :label="column === 'before' ? '变更前' : '变更后'" min-width="150">
            <template #default="{ row }">
              <span class="value">{{ row[column] === '' ? '（空）' : row[column] }}</span>
            </template>
          </el-table-column>
        </el-table>
        <el-collapse class="params">
          <el-collapse-item v-for="item in params" :key="item.name" :name="item.name" :disabled="!item.value">
            <template #title>
              {{ item.name }}参数<span class="summary">{{ item.value?.summary || '无' }}</span>
            </template>
            <pre v-if="item.value">{{ item.value.text }}</pre>
          </el-collapse-item>
        </el-collapse>
      </template>
    </template>
  </el-dialog>
</template>

<style scoped>
.loading { min-height: 160px; }
.details :deep(table) { table-layout: fixed; }
.details :deep(.el-descriptions__label) { width: 110px; }
.details :deep(.el-descriptions__content) { overflow-wrap: anywhere; }
.params, .changes { margin-top: 16px; }
.value, pre { white-space: pre-wrap; overflow-wrap: anywhere; }
.summary { margin-left: 12px; color: var(--el-text-color-secondary); }
pre {
  max-height: 260px; overflow: auto; margin: 0; padding: 10px 12px; border-radius: 4px;
  background: var(--el-fill-color-light); color: var(--el-text-color-regular);
}
@media (max-width: 560px) {
  .details :deep(.el-descriptions__label) { width: 64px; }
}
</style>
