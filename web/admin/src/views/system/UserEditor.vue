<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { ElMessage, type FormInstance } from 'element-plus'
import { createUser, getUser, updateUser, type UserRecord } from '@/api/user'
import type { RoleRecord } from '@/api/role'
import { useUserStore } from '@/store/user'
import { ApiError } from '@/utils/request'
import { changedUserFields, userForm } from './user-form'

const props = defineProps<{ user?: UserRecord; roles: RoleRecord[]; resetPassword: boolean }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const store = useUserStore()
const original = ref(props.user)
const form = reactive(userForm(props.user))
const password = ref('')
const confirm = ref('')
const formRef = ref<FormInstance>()
const busy = ref(false)
const conflict = ref(false)
const ownAccount = computed(() => !!original.value && original.value.id === store.userInfo?.id)
const title = computed(() => props.resetPassword ? '重置密码' : original.value ? '编辑用户' : '新增用户')

async function reload() {
  if (!original.value || busy.value) return
  busy.value = true
  try {
    const { data } = await getUser(original.value.id)
    original.value = data
    Object.assign(form, userForm(data))
    password.value = confirm.value = ''
    conflict.value = false
    formRef.value?.clearValidate()
  } finally {
    busy.value = false
  }
}

async function submit() {
  if (busy.value || conflict.value) return
  if (!await formRef.value?.validate().catch(() => false)) return
  if (!original.value || props.resetPassword) {
    if (Array.from(password.value).length < 6 || new TextEncoder().encode(password.value).length > 72) {
      ElMessage.warning('密码至少 6 个字符，最多 72 字节')
      return
    }
    if (props.resetPassword && confirm.value !== password.value) {
      ElMessage.warning('两次输入的密码不一致')
      return
    }
  }
  busy.value = true
  try {
    const row = original.value
    if (!row) {
      await createUser({ ...form, password: password.value })
    } else {
      const body = props.resetPassword
        ? { revision: row.revision, password: password.value }
        : changedUserFields(row, form)
      if (!body) {
        emit('close')
        return
      }
      await updateUser(row.id, body)
      if (ownAccount.value) void store.fetchProfile().catch(() => {})
    }
    ElMessage.success(props.resetPassword ? '密码已重置，用户需重新登录' : '用户已保存')
    emit('saved')
  } catch (err) {
    conflict.value = err instanceof ApiError && err.kind === 'conflict'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <el-dialog :model-value="true" :title="title" width="min(480px, 94vw)" :close-on-click-modal="false"
    :close-on-press-escape="!busy" :show-close="!busy" @close="emit('close')">
    <el-alert v-if="conflict" type="warning" :closable="false" title="用户资料已变更，本次修改未保存">
      <el-button link type="primary" :loading="busy" @click="reload">放弃当前输入，加载最新资料</el-button>
    </el-alert>
    <el-form ref="formRef" :model="form" label-width="88px" :disabled="busy || conflict" @submit.prevent="submit">
      <el-form-item label="用户名" prop="username" :rules="{ required: true, whitespace: true, message: '请输入用户名' }">
        <el-input v-model.trim="form.username" :disabled="!!original" maxlength="64" autocomplete="off" />
      </el-form-item>
      <el-form-item v-if="!original || resetPassword" :label="resetPassword ? '新密码' : '密码'" required>
        <el-input v-model="password" type="password" show-password autocomplete="new-password" />
      </el-form-item>
      <el-form-item v-if="resetPassword" label="确认密码" required>
        <el-input v-model="confirm" type="password" show-password autocomplete="new-password" />
      </el-form-item>
      <template v-else>
        <el-form-item label="昵称"><el-input v-model="form.nickname" maxlength="64" /></el-form-item>
        <el-form-item label="邮箱"><el-input v-model.trim="form.email" maxlength="128" /></el-form-item>
        <el-form-item label="手机号"><el-input v-model.trim="form.phone" maxlength="20" /></el-form-item>
        <el-form-item label="角色">
          <el-select v-model="form.role_ids" multiple filterable :disabled="ownAccount" placeholder="选择角色">
            <el-option v-for="role in roles" :key="role.id" :value="role.id" :label="role.name"
              :disabled="role.code === 'admin' && !store.isSuperAdmin" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-radio-group v-model="form.status" :disabled="ownAccount">
            <el-radio :value="1">正常</el-radio>
            <el-radio :value="0">禁用</el-radio>
          </el-radio-group>
        </el-form-item>
      </template>
    </el-form>
    <template #footer>
      <el-button :disabled="busy" @click="emit('close')">取消</el-button>
      <el-button type="primary" :loading="busy" :disabled="conflict" @click="submit">{{ resetPassword ? '确认重置' : '保存' }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.el-alert { margin-bottom: 18px; }
</style>
