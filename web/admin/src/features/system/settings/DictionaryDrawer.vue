<script setup lang="ts">
import { reactive, ref } from 'vue'
import { ElMessage, type FormInstance } from 'element-plus'
import { ApiError } from '@/utils/request'
import { createDictionary, updateDictionary, type DictionaryDetail, type DictionaryItem } from './api'
import { messageOf, validateItems } from './form'

const props = defineProps<{ detail?: DictionaryDetail; writable: boolean }>()
const emit = defineEmits<{ close: []; saved: [recordId: number]; reload: [] }>()
const record = props.detail?.record
let nextKey = 0
const form = reactive({
  code: record?.code ?? '', name: record?.name ?? '',
  description: record?.description ?? '', enabled: record?.enabled ?? true,
  items: (props.detail?.items ?? []).map(item => ({ ...item, rowKey: ++nextKey })),
})
const formRef = ref<FormInstance>()
const error = ref('')
const saving = ref(false)
const versionConflict = ref(false)
const rules = {
  code: [{ required: true, max: 64, pattern: /^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$/, message: '请输入最长 64 位的小写标识，可包含数字、下划线与点分段', trigger: 'blur' }],
  name: [{ required: true, whitespace: true, max: 64, message: '请输入 1–64 字的分类名称', trigger: 'blur' }],
}
function addItem() {
  if (form.items.length >= 200) return
  const lastSort = form.items[form.items.length - 1]?.sort ?? -10
  form.items.push({ value: '', label: '', sort: Math.min(lastSort + 10, 9999), enabled: true, rowKey: ++nextKey })
}
async function save() {
  if (!props.writable || saving.value || versionConflict.value || !(await formRef.value?.validate().catch(() => false))) return
  error.value = validateItems(form.items)
  if (error.value) return
  const body = {
    name: form.name.trim(), description: form.description.trim(), enabled: form.enabled,
    items: form.items.map(({ value, label, sort, enabled }): DictionaryItem => ({ value, label: label.trim(), sort, enabled })),
  }
  saving.value = true
  try {
    const { data } = record
      ? await updateDictionary(record, body)
      : await createDictionary({ ...body, code: form.code })
    ElMessage.success('字典已保存')
    emit('saved', data.record.id)
  } catch (cause) {
    versionConflict.value = !!record && cause instanceof ApiError && cause.kind === 'conflict'
    error.value = messageOf(cause)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-drawer :model-value="true" :title="record ? '编辑字典' : '新增字典'" size="min(720px, 100vw)"
    :close-on-click-modal="false" :close-on-press-escape="!saving" :show-close="!saving" @close="emit('close')">
    <el-form ref="formRef" :model="form" :rules="rules" label-position="top" :disabled="saving || !writable">
      <div class="fields">
        <el-form-item label="分类标识" prop="code"><el-input v-model="form.code" maxlength="64" :disabled="!!record" placeholder="如 order.status" /></el-form-item>
        <el-form-item label="分类名称" prop="name"><el-input v-model="form.name" maxlength="64" /></el-form-item>
      </div>
      <el-form-item label="说明"><el-input v-model="form.description" type="textarea" :rows="2" maxlength="256" /></el-form-item>
      <el-form-item label="分类状态"><el-switch v-model="form.enabled" inline-prompt active-text="启用" inactive-text="停用" /></el-form-item>
      <div class="heading item-heading">
        <h2>字典项（{{ form.items.length }}）</h2>
        <el-button :disabled="form.items.length >= 200" @click="addItem">添加字典项</el-button>
      </div>
      <el-table :data="form.items" row-key="rowKey" empty-text="暂无字典项">
        <el-table-column label="显示标签" min-width="120">
          <template #default="{ row }"><el-input v-model="row.label" maxlength="64" aria-label="显示标签" /></template>
        </el-table-column>
        <el-table-column label="字典值" min-width="120">
          <template #default="{ row }"><el-input v-model="row.value" maxlength="64" aria-label="字典值" /></template>
        </el-table-column>
        <el-table-column label="排序" width="94">
          <template #default="{ row }"><el-input-number v-model="row.sort" :value-on-clear="0" :min="0" :max="9999" :precision="0" :controls="false" aria-label="排序" style="width: 100%" /></template>
        </el-table-column>
        <el-table-column label="启用" width="66">
          <template #default="{ row }"><el-switch v-model="row.enabled" aria-label="启用字典项" /></template>
        </el-table-column>
        <el-table-column label="操作" width="64">
          <template #default="{ $index }"><el-button link type="danger" @click="form.items.splice($index, 1)">移除</el-button></template>
        </el-table-column>
      </el-table>
    </el-form>
    <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon
      :description="versionConflict ? '当前输入已保留，可以先复制需要保留的内容。' : undefined" />
    <template #footer>
      <el-button :disabled="saving" @click="emit('close')">取消</el-button>
      <el-button v-if="versionConflict" type="primary" @click="emit('reload')">放弃修改并重新加载</el-button>
      <el-button v-else type="primary" :loading="saving" :disabled="!writable" @click="save">保存</el-button>
    </template>
  </el-drawer>
</template>

<style scoped src="./settings.css"></style>
<style scoped>
.fields { display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
.item-heading { margin: 8px 0; }
</style>
