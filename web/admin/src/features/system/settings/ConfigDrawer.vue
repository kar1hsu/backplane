<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import type { FormInstance } from 'element-plus'
import { ApiError } from '@/utils/request'
import { configTypes, configTypeLabel, createConfig, updateConfig, type ConfigDictionary, type ConfigRecord, type ConfigTemplate, type ConfigType, type ConfigWriteResult } from './api'
import { messageOf, validateValue } from './form'
import ConfigValueInput from './ConfigValueInput.vue'

const props = defineProps<{
  record?: ConfigRecord
  writable: boolean
  dictionaries: ConfigDictionary[]
  templates: ConfigTemplate[]
  existing: Map<string, ConfigRecord>
  initialTemplate?: ConfigTemplate
}>()
const emit = defineEmits<{ close: []; saved: [result: ConfigWriteResult, key: string]; reload: [] }>()
const source = props.record
const type = source?.type ?? 'string'
const form = reactive({
  key: source?.key ?? '', name: source?.name ?? '', group: source?.group ?? '',
  dictionary_id: source?.dictionary_id ?? null,
  type, value: source?.value ?? '', sort: source?.sort ?? 0,
  remark: source?.remark ?? '', enabled: source?.enabled ?? true,
})
const dictionary = computed(() => props.dictionaries.find(row => row.id === form.dictionary_id))
const isRetention = computed(() => form.key === 'log.operation_retain_days')
const definition = computed(() => props.templates.find(item => item.key === form.key))
const validOptions = computed(() => dictionary.value?.items ?? [])
const formRef = ref<FormInstance>()
const saving = ref(false)
const error = ref('')
const versionConflict = ref(false)
const rules = {
  key: source ? [] : [{ required: true, max: 128, pattern: /^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$/, message: '请输入最长 128 位的小写标识，支持数字、下划线与点分段', trigger: 'blur' }],
  name: [{ required: true, whitespace: true, message: '请输入配置名称', trigger: 'blur' }],
}
function changeType(next: ConfigType) {
  const defaults = { string: '', text: '', int: '0', float: '0', json: '{}', bool: 'false', select: '' }
  form.dictionary_id = null
  form.value = defaults[next]
  error.value = ''
}
function useTemplate(key: string) {
  const item = props.templates.find(template => template.key === key)
  Object.assign(form, {
    key, name: item?.name ?? '', group: item?.group ?? '', type: item?.type ?? 'string',
    value: item?.default_value ?? '', remark: item?.remark ?? '', dictionary_id: null,
  })
  formRef.value?.clearValidate()
  error.value = ''
}
if (!source && props.initialTemplate) useTemplate(props.initialTemplate.key)

async function save() {
  if (!props.writable || saving.value || versionConflict.value || !(await formRef.value?.validate().catch(() => false))) return
  error.value = ''
  const retiring = source && !form.enabled && form.value === source.value && source.dictionary_id === form.dictionary_id &&
    (isRetention.value || (form.type === 'select' && form.dictionary_id !== null))
  if (!retiring) {
    if (form.type === 'select' && !dictionary.value) {
      error.value = '请选择已启用的数据字典'
      return
    }
    error.value = validateValue(form.type, form.value, validOptions.value)
    if (error.value) return
  }
  const { key, ...fields } = form
  saving.value = true
  try {
    const { data } = source
      ? await updateConfig(source.id, { ...fields, revision: source.revision })
      : await createConfig({ ...fields, key: key.trim() })
    emit('saved', data, key.trim())
  } catch (cause) {
    versionConflict.value = !!source && cause instanceof ApiError && cause.kind === 'conflict'
    error.value = messageOf(cause)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-drawer :model-value="true" :title="!source ? '新增配置' : writable ? '编辑配置' : '查看配置'"
    size="min(520px, 100vw)" :close-on-click-modal="false" :close-on-press-escape="!saving" :show-close="!saving" @close="emit('close')">
    <el-form ref="formRef" :model="form" :rules="rules" label-position="top" :disabled="!writable || saving">
      <el-form-item v-if="!source" label="配置模板">
        <el-select :model-value="definition?.key ?? ''" aria-label="配置模板" placeholder="自定义配置" @change="useTemplate">
          <el-option label="自定义配置" value="" />
          <el-option v-for="item in templates" :key="item.key" :value="item.key" :disabled="existing.has(item.key)"
            :label="item.name + ' · ' + item.key + (existing.has(item.key) ? '（已配置）' : '')" />
        </el-select>
      </el-form-item>
      <el-form-item label="配置键" prop="key">
        <el-input v-model="form.key" :disabled="!!source" maxlength="128" placeholder="如 site.name" />
        <div v-if="definition" class="definition">
          {{ definition.service }} · {{ definition.type }} · 默认{{ definition.fallback }}<br />
          {{ definition.effective_at }}
        </div>
      </el-form-item>
      <el-form-item label="名称" prop="name"><el-input v-model="form.name" maxlength="128" /></el-form-item>
      <div class="pair">
        <el-form-item label="分组"><el-input v-model="form.group" maxlength="64" /></el-form-item>
        <el-form-item label="类型">
          <el-select v-model="form.type" :disabled="!!source" @change="changeType">
            <el-option v-for="kind in configTypes" :key="kind" :value="kind" :label="configTypeLabel(kind)" />
          </el-select>
        </el-form-item>
      </div>
      <el-form-item v-if="form.type === 'select'" label="数据字典" required>
        <el-select v-model="form.dictionary_id" filterable placeholder="选择数据字典" aria-label="数据字典"
          no-data-text="暂无启用的数据字典" :disabled="source?.builtin || source?.editable === false"
          @change="form.value = ''">
          <el-option v-if="form.dictionary_id && !dictionary" :value="form.dictionary_id" label="原字典不可选" disabled />
          <el-option v-for="dict in dictionaries" :key="dict.id" :value="dict.id" :label="dict.name + '（' + dict.code + '）'" />
        </el-select>
      </el-form-item>
      <el-form-item label="配置值">
        <ConfigValueInput v-model="form.value" :type="form.type" :options="validOptions" :disabled="!writable || source?.editable === false" />
        <div v-if="definition && form.remark !== definition.remark" class="definition">{{ definition.remark }}</div>
      </el-form-item>
      <el-form-item label="备注"><el-input v-model="form.remark" type="textarea" :rows="2" maxlength="255" /></el-form-item>
      <div class="pair">
        <el-form-item label="排序"><el-input-number v-model="form.sort" :min="0" :precision="0" :value-on-clear="0" /></el-form-item>
        <el-form-item label="状态">
          <el-switch v-model="form.enabled" :disabled="source?.builtin" inline-prompt active-text="启用" inactive-text="停用" />
        </el-form-item>
      </div>
    </el-form>
    <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon
      :description="versionConflict ? '当前输入已保留，可以先复制需要保留的内容。' : undefined" />
    <template #footer>
      <el-button :disabled="saving" @click="emit('close')">{{ writable ? '取消' : '关闭' }}</el-button>
      <el-button v-if="versionConflict" type="primary" @click="emit('reload')">放弃修改并重新加载</el-button>
      <el-button v-else-if="writable" type="primary" :loading="saving" @click="save">保存</el-button>
    </template>
  </el-drawer>
</template>

<style scoped>
.pair { display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
.definition { margin-top: 5px; font-size: 13px; line-height: 1.6; color: var(--el-text-color-regular); }
</style>
