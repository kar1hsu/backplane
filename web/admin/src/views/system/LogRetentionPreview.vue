<script setup lang="ts">
import { onScopeDispose, ref, shallowRef } from 'vue'
import { useRouter } from 'vue-router'
import { previewLogRetention, type RetentionPreview } from '@/api/operationLog'
import { useUserStore } from '@/store/user'
import { formatDateTime } from '@/utils/date-time'

defineProps<{ timezone: string }>()
const user = useUserStore()
const router = useRouter()
const visible = ref(false)
const loading = ref(false)
const trial = ref(false)
const days = ref<number>()
const preview = shallowRef<RetentionPreview>()
let pending: AbortController | undefined

async function load(value?: number) {
  pending?.abort()
  const request = new AbortController()
  pending = request
  visible.value = true
  loading.value = true
  trial.value = value !== undefined
  days.value = value
  preview.value = undefined
  try {
    const { data } = await previewLogRetention(value, request.signal)
    if (request.signal.aborted) return
    days.value = data.days
    preview.value = data
  } catch { /* The API client displays the error. Allow another preview. */ }
  finally { if (request === pending) loading.value = false }
}

function openSettings() {
  visible.value = false
  void router.push({ path: '/system/config', query: { key: 'log.operation_retain_days' } })
}

onScopeDispose(() => pending?.abort())
</script>

<template>
  <el-button @click="load()">清理预览</el-button>
  <el-dialog v-model="visible" title="操作日志清理预览" width="min(510px, 94vw)"
    destroy-on-close append-to-body @close="pending?.abort()">
    <el-form inline :model="{ days }" @submit.prevent="days != null && load(days)">
      <el-form-item label="保留天数">
        <el-input-number v-model="days" :min="0" :max="3650" :precision="0" :readonly="loading" />
      </el-form-item>
      <el-form-item>
        <el-button type="primary" native-type="submit" :disabled="days == null || loading">试算</el-button>
        <el-button :disabled="loading" @click="load()">按当前配置</el-button>
      </el-form-item>
    </el-form>
    <div v-loading="loading" class="preview">
      <el-descriptions v-if="preview" :column="1" border>
        <el-descriptions-item :label="trial ? '试算结果' : '当前配置'">
          {{ preview.days }} 天{{ preview.enabled ? '' : '（自动清理已关闭）' }}
        </el-descriptions-item>
        <el-descriptions-item label="截止时间">{{ formatDateTime(preview.cutoff, timezone) }} · {{ timezone }}</el-descriptions-item>
        <el-descriptions-item label="预计删除">{{ preview.count.toLocaleString() }} 条</el-descriptions-item>
      </el-descriptions>
      <el-empty v-else-if="!loading" description="预览失败，请重试" :image-size="56" />
    </div>
    <p>0 天表示关闭自动清理。试算只统计截止时间之前的操作日志，不会修改配置或删除记录。</p>
    <template #footer>
      <el-button @click="visible = false">关闭</el-button>
      <el-button v-if="user.hasPermission('system:config:list')" type="primary" @click="openSettings">设置保留天数</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.el-form-item { margin-right: 12px; }
.el-input-number { width: 142px; }
.preview { min-height: 120px; }
p { margin: 14px 0 0; font-size: 13px; line-height: 1.6; color: var(--el-text-color-secondary); }
</style>
