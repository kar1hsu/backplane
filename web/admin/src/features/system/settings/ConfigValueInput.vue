<script setup lang="ts">
import type { ConfigType, ConfigOption } from './api'

defineProps<{ type: ConfigType; options: ConfigOption[]; disabled?: boolean; compact?: boolean }>()
const value = defineModel<string>({ required: true })
</script>

<template>
  <el-switch v-if="type === 'bool'" v-model="value" :disabled="disabled"
    active-value="true" inactive-value="false" aria-label="配置值" />
  <el-select v-else-if="type === 'select'" v-model="value" :disabled="disabled" placeholder="选择配置值" no-data-text="暂无启用的字典项" aria-label="配置值">
    <el-option v-if="value && !options.some(item => item.value === value)" :value="value" :label="value + '（已不可选）'" disabled />
    <el-option v-for="option in options" :key="option.value" :label="option.label" :value="option.value" />
  </el-select>
  <el-input v-else-if="type === 'text' || type === 'json'" v-model="value" :disabled="disabled"
    type="textarea" :class="{ 'code-input': type === 'json' }" aria-label="配置值"
    :autosize="{ minRows: compact ? 1 : type === 'json' ? 5 : 3, maxRows: compact ? 4 : 12 }" />
  <el-input v-else v-model="value" :disabled="disabled" aria-label="配置值"
    :inputmode="type === 'int' ? 'numeric' : type === 'float' ? 'decimal' : 'text'" />
</template>

<style scoped>
.code-input :deep(textarea) { font-family: ui-monospace, monospace; }
</style>
