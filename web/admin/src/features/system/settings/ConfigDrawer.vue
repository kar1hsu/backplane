<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { ElMessage, type FormInstance } from 'element-plus'
import { ApiError } from '@/utils/request'
import { configTypes, configTypeLabel, createConfig, type ConfigDictionary, updateConfig, type ConfigRecord, type ConfigType } from './api'
import { editorValue, messageOf, validateValue } from './form'
import ConfigValueInput from './ConfigValueInput.vue'

const props = defineProps<{ record?: ConfigRecord; writable: boolean; dictionaries: ConfigDictionary[] }>()
const emit = defineEmits<{ close: []; saved: []; reload: [] }>()
const source = props.record
const type = source?.type ?? 'string'
const form = reactive({
  key: source?.key ?? '', name: source?.name ?? '', group: source?.group ?? '',
  dictionary_id: source?.dictionary_id ?? null,
  type, value: editorValue(type, source?.value ?? ''), sort: source?.sort ?? 0,
  remark: source?.remark ?? '', enabled: source?.enabled ?? true,
})
const dictionary = computed(() => props.dictionaries.find(row => row.id === form.dictionary_id))
const validOptions = computed(() => dictionary.value?.items ?? [])
const pendingBinding = source?.type === 'select' && source.dictionary_id === null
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
async function save() {
  if (!props.writable || saving.value || versionConflict.value || !(await formRef.value?.validate().catch(() => false))) return
  error.value = ''
  const unchanged = source && form.dictionary_id === source.dictionary_id && form.value === editorValue(source.type, source.value)
  if (!(unchanged && pendingBinding) && (!unchanged || (form.type === 'select' && form.enabled))) {
    if (form.type === 'select' && !dictionary.value) {
      error.value = '请选择已启用的数据字典'
      return
    }
    error.value = validateValue(form.type, form.value, validOptions.value)
    if (error.value) return
  }
  const { key, ...fields } = form
  const body = { ...fields, value: unchanged ? source.value : form.value }
  saving.value = true
  try {
    if (source) await updateConfig(source.id, { ...body, revision: source.revision })
    else await createConfig({ ...body, key: key.trim() })
    ElMessage.success('配置已保存')
    emit('saved')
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
      <el-form-item label="配置键" prop="key">
        <el-input v-model="form.key" :disabled="!!source" maxlength="128" placeholder="如 site.name" />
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
          no-data-text="暂无启用的数据字典" :disabled="!pendingBinding && (source?.builtin || source?.editable === false)"
          @change="form.value = pendingBinding ? source?.value ?? '' : ''">
          <el-option v-if="form.dictionary_id && !dictionary" :value="form.dictionary_id" label="原字典不可选" disabled />
          <el-option v-for="dict in dictionaries" :key="dict.id" :value="dict.id" :label="dict.name + '（' + dict.code + '）'" />
        </el-select>
      </el-form-item>
      <el-alert v-if="pendingBinding && !form.dictionary_id" title="旧配置待绑定字典，原配置值已保留。请确认原选项后选择对应字典。"
        type="warning" :closable="false" show-icon />
      <el-form-item label="配置值">
        <ConfigValueInput v-model="form.value" :type="form.type" :options="validOptions" :disabled="!writable || source?.editable === false" />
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
</style>
