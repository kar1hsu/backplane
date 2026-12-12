<script setup lang="ts">
import { computed, reactive, ref, shallowRef } from 'vue'
import { ElMessage, type FormInstance } from 'element-plus'
import { ApiError } from '@/utils/request'
import { createDictionary, getDictionary, updateDictionary, type DictionaryDetail, type DictionaryItem } from './api'
import { messageOf, validateItems } from './form'
import DictionaryReferences from './DictionaryReferences.vue'
import { dictionaryChanges, dictionaryUsage, needsDictionaryConfirmation, type DictionaryUsage } from './dictionary-references'

const props = defineProps<{ detail?: DictionaryDetail; writable: boolean }>()
const emit = defineEmits<{ close: []; saved: [recordId: number]; reload: [] }>()
const record = props.detail?.record
let nextKey = 0
const form = reactive({
  code: record?.code ?? '', name: record?.name ?? '',
  description: record?.description ?? '', enabled: record?.enabled ?? true,
  items: (props.detail?.items ?? []).map(item => ({ ...item, originalValue: item.value, rowKey: ++nextKey })),
})
const formRef = ref<FormInstance>()
const error = ref('')
const saving = ref(false)
const impact = shallowRef<DictionaryUsage>()
const impactChanged = ref(false)
const impactTitle = computed(() => {
  if (impactChanged.value) return impact.value?.total ? '引用已变化，请核对最新清单后再次确认。' : '受影响的引用已全部解除，请再次确认。'
  return record?.enabled && !form.enabled ? '停用分类后，该分类的所有选项将不可选。' : '本次变更涉及已被引用的字典项。'
})
const locked = computed(() => saving.value || !props.writable || !!impact.value)
const versionConflict = ref(false)
const rules = {
  code: [{ required: true, max: 64, pattern: /^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$/, message: '请输入最长 64 位的小写标识，可包含数字、下划线与点分段', trigger: 'blur' }],
  name: [{ required: true, whitespace: true, max: 64, message: '请输入 1–64 字的分类名称', trigger: 'blur' }],
}
function addItem() {
  if (form.items.length >= 200) return
  const lastSort = form.items[form.items.length - 1]?.sort ?? -10
  form.items.push({ value: '', originalValue: '', label: '', sort: Math.min(lastSort + 10, 9999), enabled: true, rowKey: ++nextKey })
}
async function save() {
  if (!props.writable || saving.value || versionConflict.value) return
  saving.value = true
  try {
    if (!(await formRef.value?.validate().catch(() => false))) return
    error.value = validateItems(form.items)
    if (error.value) return
    const body = {
      name: form.name.trim(), description: form.description.trim(), enabled: form.enabled,
      items: form.items.map(({ value, label, sort, enabled }): DictionaryItem => ({ value, label: label.trim(), sort, enabled })),
    }
    let referenceVersion: string | undefined
    if (props.detail) {
      const changes = dictionaryChanges(props.detail, form.enabled, form.items)
      if (changes) {
        // Config bindings may change without advancing the dictionary revision.
        const { data: latest } = await getDictionary(props.detail.record.id)
        if (latest.record.revision !== props.detail.record.revision) {
          versionConflict.value = true
          error.value = '字典已被其他人修改，请刷新后重试'
          return
        }
        const usage = dictionaryUsage(latest, changes)
        referenceVersion = latest.references?.version ?? ''
        if (needsDictionaryConfirmation(impact.value, usage)) {
          impactChanged.value = !!impact.value
          impact.value = usage ?? { total: 0, restricted: false, rows: [] }
          return
        }
      }
    }
    const { data } = record
      ? await updateDictionary(record, body, referenceVersion)
      : await createDictionary({ ...body, code: form.code })
    ElMessage.success('字典已保存')
    emit('saved', data.record.id)
  } catch (cause) {
    versionConflict.value = !!record && cause instanceof ApiError && cause.kind === 'conflict'
    error.value = messageOf(cause)
  } finally {
    if (error.value) impact.value = undefined
    saving.value = false
  }
}
</script>

<template>
  <el-drawer :model-value="true" :title="record ? '编辑字典' : '新增字典'" size="min(720px, 100vw)"
    :close-on-click-modal="false" :close-on-press-escape="!saving && !impact" :show-close="!saving" @close="emit('close')">
    <el-form ref="formRef" :model="form" :rules="rules" label-position="top" :disabled="locked">
      <div class="fields">
        <el-form-item label="分类标识" prop="code"><el-input v-model="form.code" maxlength="64" :disabled="locked || !!record" placeholder="如 order.status" /></el-form-item>
        <el-form-item label="分类名称" prop="name"><el-input v-model="form.name" maxlength="64" /></el-form-item>
      </div>
      <el-form-item label="说明"><el-input v-model="form.description" type="textarea" :rows="2" maxlength="256" /></el-form-item>
      <el-form-item label="分类状态"><el-switch v-model="form.enabled" inline-prompt active-text="启用" inactive-text="停用" /></el-form-item>
      <div class="heading item-heading">
        <h2>字典项（{{ form.items.length }}）</h2>
        <el-button :disabled="locked || form.items.length >= 200" @click="addItem">添加字典项</el-button>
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
      <el-button v-else type="primary" :loading="saving" :disabled="locked" @click="save()">保存</el-button>
    </template>
  </el-drawer>
  <el-dialog v-if="impact" :model-value="true" title="确认字典变更" width="min(760px, 94vw)" append-to-body
    :close-on-click-modal="false" :close-on-press-escape="!saving" :show-close="!saving" @close="impact = undefined">
    <el-alert type="warning" :closable="false" show-icon :title="impactTitle"
      description="保存不会修改配置值。已启用的配置仍按旧值生效，已停用的配置也会保留旧值。" />
    <DictionaryReferences v-if="impact.total" :usage="impact" confirming />
    <template #footer>
      <el-button :disabled="saving" @click="impact = undefined">返回编辑</el-button>
      <el-button type="primary" :loading="saving" :disabled="saving || !writable" @click="save()">确认并保存</el-button>
    </template>
  </el-dialog>
</template>

<style scoped src="./settings.css"></style>
<style scoped>
.fields { display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
.item-heading { margin: 8px 0; }
</style>
