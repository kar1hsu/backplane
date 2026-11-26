<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { ElMessage, type FormInstance } from 'element-plus'
import { configTypes, createConfig, updateConfig, type ConfigRecord, type ConfigType } from './api'
import { configOptions, editorValue, messageOf, optionsForStoredValue, serializeConfigOptions, validateValue } from './form'
import ConfigValueInput from './ConfigValueInput.vue'

const props = defineProps<{ record?: ConfigRecord; writable: boolean }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const source = props.record
const type = source?.type ?? 'string'
const form = reactive({
  key: source?.key ?? '', name: source?.name ?? '', group: source?.group ?? '',
  type, value: editorValue(type, source?.value ?? ''), sort: source?.sort ?? 0,
  remark: source?.remark ?? '', enabled: source?.enabled ?? true,
})
const initialOptions = configOptions(source?.options ?? '')
const options = ref(initialOptions.map(option => ({ ...option })))
const validOptions = computed(() => optionsForStoredValue(
  options.value.filter(option => option.value !== ''), source?.value ?? '', initialOptions,
))
const formRef = ref<FormInstance>()
const saving = ref(false)
const error = ref('')
const rules = {
  key: source ? [] : [{ required: true, max: 128, pattern: /^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$/, message: '请输入最长 128 位的小写标识，支持数字、下划线与点分段', trigger: 'blur' }],
  name: [{ required: true, whitespace: true, message: '请输入配置名称', trigger: 'blur' }],
}
function changeType(next: ConfigType) {
  const defaults = { string: '', text: '', int: '0', float: '0', json: '{}', bool: 'false', select: '' }
  form.value = defaults[next]
  error.value = ''
}
async function save() {
  if (!props.writable || saving.value || !(await formRef.value?.validate().catch(() => false))) return
  error.value = ''
  let serializedOptions = ''
  if (source && (source.builtin || JSON.stringify(options.value) === JSON.stringify(initialOptions))) serializedOptions = source.options
  else if (form.type === 'select') {
    if (!options.value.length || options.value.some(option => option.value === '') ||
        new Set(options.value.map(option => option.value)).size !== options.value.length) {
      error.value = '请填写至少一个选项，每个存储值必填且唯一'
      return
    }
    serializedOptions = serializeConfigOptions(options.value)
  }
  // A metadata-only edit must preserve the stored spelling (legacy booleans can be "1" or "0").
  const unchanged = source && source.type === form.type && form.value === editorValue(source.type, source.value)
  if (!unchanged || (form.type === 'select' && serializedOptions !== source?.options)) {
    error.value = validateValue(form.type, form.value, validOptions.value)
    if (error.value) return
  }
  const { key, ...fields } = form
  const body = { ...fields, value: unchanged ? source.value : form.value, options: serializedOptions }
  saving.value = true
  try {
    if (source) await updateConfig(source.id, { ...body, revision: source.revision })
    else await createConfig({ ...body, key: key.trim() })
    ElMessage.success('配置已保存')
    emit('saved')
  } catch (cause) {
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
            <el-option v-for="kind in configTypes" :key="kind" :value="kind" :label="kind" />
          </el-select>
        </el-form-item>
      </div>
      <el-form-item v-if="form.type === 'select'" label="选项">
        <div class="options">
          <div v-for="(option, index) in options" :key="index" class="option-row">
            <el-input v-model="option.label" :disabled="source?.builtin" placeholder="显示文字" aria-label="选项显示文字" />
            <el-input v-model="option.value" :disabled="source?.builtin" placeholder="存储值" aria-label="选项存储值" />
            <el-button v-if="writable && !source?.builtin" link type="danger" @click="options.splice(index, 1)">移除</el-button>
          </div>
          <el-button v-if="writable && !source?.builtin" @click="options.push({ label: '', value: '' })">添加选项</el-button>
        </div>
      </el-form-item>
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
    <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon />
    <template #footer>
      <el-button :disabled="saving" @click="emit('close')">{{ writable ? '取消' : '关闭' }}</el-button>
      <el-button v-if="writable" type="primary" :loading="saving" @click="save">保存</el-button>
    </template>
  </el-drawer>
</template>

<style scoped>
.pair { display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
.options { width: 100%; }
.option-row { display: flex; align-items: center; gap: 8px; margin-bottom: 8px; }
</style>
