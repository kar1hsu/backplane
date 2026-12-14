<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useRouter } from 'vue-router'
import { changePassword, updateProfile } from '@/api/auth'
import { formatDateTime } from '@/utils/date-time'
import { useUserStore } from '@/store/user'
import { useTabStore } from '@/store/tab'
import { ApiError } from '@/utils/request'

const emit = defineEmits<{ close: [] }>()
const store = useUserStore()
const tabs = useTabStore()
const router = useRouter()
const active = ref('profile')
const form = reactive({ revision: 0, avatar: '', nickname: '' })
const passwords = reactive({ current: '', next: '', confirm: '' })
const busy = ref(false)
const reloadNeeded = ref(false)

async function reload() {
  busy.value = true
  try {
    const { revision, nickname, avatar } = await store.fetchProfile()
    Object.assign(form, { revision, nickname, avatar })
    passwords.current = passwords.next = passwords.confirm = ''
    reloadNeeded.value = false
  } catch {
    reloadNeeded.value = true
  } finally {
    busy.value = false
  }
}

async function submit() {
  if (busy.value || reloadNeeded.value || !form.revision) return
  busy.value = true
  try {
    if (active.value === 'password') {
      if (!passwords.current || Array.from(passwords.next).length < 6 || new TextEncoder().encode(passwords.next).length > 72) {
        ElMessage.warning('请填写当前密码，新密码至少 6 个字符，最多 72 字节')
        return
      }
      if (passwords.next !== passwords.confirm) {
        ElMessage.warning('两次输入的新密码不一致')
        return
      }
      await changePassword({ revision: form.revision, old_password: passwords.current, new_password: passwords.next })
      store.clearAuth()
      tabs.closeAll()
      ElMessage.success('密码已修改，请重新登录')
      emit('close')
      await router.replace('/login')
      return
    }
    if (form.nickname === store.userInfo?.nickname && form.avatar === store.userInfo.avatar) {
      emit('close')
      return
    }
    await updateProfile({ ...form })
    ElMessage.success('个人资料已保存')
    emit('close')
    await store.fetchProfile()
  } catch (err) {
    reloadNeeded.value = err instanceof ApiError && err.kind === 'conflict'
  } finally {
    busy.value = false
  }
}

onMounted(reload)
</script>

<template>
  <el-dialog :model-value="true" title="个人中心" width="min(480px, 94vw)" :close-on-click-modal="false"
    :close-on-press-escape="!busy" :show-close="!busy" @close="emit('close')">
    <el-alert v-if="reloadNeeded" type="warning" :closable="false" title="请获取最新资料后再修改">
      <el-button link type="primary" :loading="busy" @click="reload">重新加载</el-button>
    </el-alert>
    <el-tabs v-model="active">
      <el-tab-pane label="基本资料" name="profile" />
      <el-tab-pane label="修改密码" name="password" />
    </el-tabs>
    <el-form label-width="90px" :disabled="busy || reloadNeeded" @submit.prevent="submit">
      <template v-if="active === 'profile'">
        <el-form-item label="用户名">{{ store.userInfo?.username }}</el-form-item>
        <el-form-item label="昵称">
          <el-input v-model.trim="form.nickname" maxlength="64" placeholder="留空时显示用户名" />
        </el-form-item>
        <el-form-item label="头像地址">
          <el-input v-model.trim="form.avatar" maxlength="255" clearable placeholder="请输入图片 URL" />
        </el-form-item>
        <el-form-item label="最近登录" v-if="store.userInfo?.last_login_at">
          {{ formatDateTime(store.userInfo.last_login_at, store.userInfo.timezone) }} · {{ store.userInfo.last_login_ip }}
        </el-form-item>
      </template>
      <template v-else>
        <el-form-item label="当前密码" required>
          <el-input v-model="passwords.current" type="password" autocomplete="current-password" show-password />
        </el-form-item>
        <el-form-item label="新密码" required>
          <el-input v-model="passwords.next" type="password" autocomplete="new-password" show-password />
        </el-form-item>
        <el-form-item label="确认新密码" required>
          <el-input v-model="passwords.confirm" type="password" autocomplete="new-password" show-password />
        </el-form-item>
      </template>
    </el-form>
    <template #footer>
      <el-button :disabled="busy" @click="emit('close')">取消</el-button>
      <el-button type="primary" :loading="busy" :disabled="reloadNeeded || !form.revision" @click="submit">
        {{ active === 'profile' ? '保存' : '修改并重新登录' }}
      </el-button>
    </template>
  </el-dialog>
</template>
