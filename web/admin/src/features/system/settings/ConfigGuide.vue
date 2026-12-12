<script setup lang="ts">
import type { ConfigRecord, ConfigTemplate } from './api'

defineProps<{
  templates: ConfigTemplate[]
  existing: Map<string, ConfigRecord>
  canEdit: boolean
  canAdd: boolean
}>()
const emit = defineEmits<{ close: []; open: [item: ConfigTemplate] }>()
</script>

<template>
  <el-drawer :model-value="true" title="内置键说明" size="min(680px, 100vw)" @close="emit('close')">
    <p class="intro">模板只预填表单，保存后按自定义配置管理。未配置或停用时使用默认值，缓存待同步时部分服务可能仍使用旧值。</p>
    <section v-for="item in templates" :key="item.key" class="definition">
      <div class="heading">
        <h2>{{ item.name }}</h2>
        <div class="actions">
          <span>{{ existing.has(item.key) ? (existing.get(item.key)?.enabled ? '已启用' : '已停用') : '未配置' }}</span>
          <span v-if="item.cache_status === 'pending'" class="pending">缓存待同步</span>
          <span v-else-if="item.cache_status === 'unknown'">缓存无法确认</span>
          <el-button v-if="existing.has(item.key) || canAdd" link type="primary" @click="emit('open', item)">
            {{ existing.has(item.key) ? (canEdit ? '编辑' : '查看') : '使用模板' }}
          </el-button>
        </div>
      </div>
      <div class="code">{{ item.key }} · {{ item.type }}</div>
      <p>{{ item.remark }}</p>
      <div class="detail">默认 · {{ item.fallback }}</div>
      <div class="detail">{{ item.service }} · {{ item.effective_at }}</div>
    </section>
  </el-drawer>
</template>

<style scoped src="./settings.css"></style>
<style scoped>
.intro { margin: 0 0 14px; }
.definition { border-top: 1px solid var(--el-border-color-lighter); padding: 16px 0; font-size: 14px; line-height: 1.6; }
.heading h2 { font-size: 15px; }
.actions, .code, .detail { color: var(--el-text-color-regular); font-size: 13px; }
.code { margin-top: 2px; }
.definition p { margin: 8px 0 3px; }
.pending { color: var(--el-color-warning-dark-2); }
</style>
