<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, watch } from 'vue'
import { Refresh, UserFilled } from '@element-plus/icons-vue'
import { getDashboard } from '@/api/dashboard'
import { formatDateTime } from '@/utils/date-time'
import { useUserStore } from '@/store/user'
import { resolveIcon } from '@/utils/icons'
import { dashboardMenus, dashboardSections, enabledRoleNames, serviceStatus, useDashboard } from './dashboard/overview'

defineOptions({ name: 'Dashboard' })

const user = useUserStore()
const profile = computed(() => user.userInfo)
const roles = computed(() => enabledRoleNames(profile.value?.roles))
const menus = computed(() => dashboardMenus(user.menuTree, user.hasPermission))
const shortcuts = computed(() => [...menus.value.values()].slice(0, 8))
const { snapshot, loading, error, refresh, clear } = useDashboard(getDashboard)
const sections = computed(() => dashboardSections(snapshot.value, user.hasPermission))
const formatTime = (value: string | null) => formatDateTime(value, snapshot.value?.timezone)

const metrics = computed(() => {
  const { operations, tasks } = sections.value
  const result: { label: string; value?: number; tone?: string }[] = []
  if (operations !== undefined) {
    result.push(
      { label: '今日操作', value: operations?.total },
      { label: '今日失败', value: operations?.failed, tone: 'danger' },
    )
  }
  if (tasks !== undefined) {
    result.push(
      { label: '任务积压', value: tasks?.pending },
      { label: '执行中', value: tasks?.active },
      { label: '待重试', value: tasks?.retry, tone: 'warning' },
      { label: '已归档', value: tasks?.archived, tone: 'danger' },
    )
  }
  return result
})

const unavailable = computed(() => {
  const missing = []
  if (sections.value.operations === null) missing.push('今日操作统计')
  if (sections.value.tasks === null) missing.push('任务统计')
  return missing.join('、')
})

const services = computed(() => {
  const { dependencies, tasks } = sections.value
  if (!dependencies && tasks === undefined) return []
  return [
    serviceStatus('数据库', dependencies?.database),
    serviceStatus('Redis', dependencies?.redis),
    serviceStatus('Worker', tasks?.workers),
    serviceStatus('Scheduler', tasks?.schedulers),
  ]
})

// KeepAlive also fires onActivated on the initial mount.
let inactive = false
onMounted(refresh)
onDeactivated(() => {
  inactive = true
  clear()
})
onActivated(() => {
  if (inactive) void refresh()
  inactive = false
})
watch(() => user.token, clear, { flush: 'sync' })
</script>

<template>
  <div class="dashboard">
    <header class="toolbar">
      <h2>系统概览</h2>
      <div class="updated">
        <span v-if="snapshot">更新于 {{ formatTime(snapshot.as_of) }} · {{ snapshot.timezone }}</span>
        <el-button :icon="Refresh" :loading="loading" @click="refresh">{{ error ? '重新加载' : '刷新' }}</el-button>
      </div>
    </header>

    <el-card shadow="never" class="account-card">
      <div v-if="profile" class="account">
        <div class="identity">
          <el-avatar :size="42" :src="profile.avatar || undefined"><el-icon><UserFilled /></el-icon></el-avatar>
          <div>
            <span class="label">当前账号</span>
            <div>
              <strong>{{ profile.username }}</strong>
              <span v-if="profile.nickname && profile.nickname !== profile.username" class="nickname">{{ profile.nickname }}</span>
            </div>
          </div>
        </div>
        <div><span class="label">当前角色</span>{{ roles || '暂无启用角色' }}</div>
        <div>
          <span class="label">个人最近登录</span>
          <span>{{ profile.last_login_at ? formatTime(profile.last_login_at) : '暂无登录记录' }}</span>
          <span v-if="profile.last_login_ip" class="ip">{{ profile.last_login_ip }}</span>
        </div>
      </div>
      <div v-else class="muted">{{ loading ? '正在获取账号信息…' : '暂未获取账号信息' }}</div>
      <nav class="shortcuts" aria-label="常用入口">
        <span class="muted">常用入口</span>
        <div v-if="shortcuts.length" class="links">
          <router-link v-for="item in shortcuts" :key="item.path" :to="item.path">
            <el-icon v-if="resolveIcon(item.icon)"><component :is="resolveIcon(item.icon)" /></el-icon>
            {{ item.name }}
          </router-link>
        </div>
        <span v-else class="muted">暂无可用菜单</span>
      </nav>
    </el-card>

    <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon />
    <el-alert v-else-if="unavailable" :title="unavailable + '暂时无法获取，请稍后刷新'" type="warning" :closable="false" show-icon />
    <el-card v-if="metrics.length" shadow="never">
      <dl class="metrics">
        <div v-for="item in metrics" :key="item.label">
          <dt>{{ item.label }}</dt>
          <dd :class="item.value ? item.tone : undefined">{{ item.value?.toLocaleString('zh-CN') ?? '—' }}</dd>
        </div>
      </dl>
    </el-card>

    <div v-if="services.length || sections.logins !== undefined" class="details"
      :class="{ split: services.length && sections.logins !== undefined }">
      <el-card v-if="services.length" shadow="never">
        <template #header>
          <div class="heading">
            <h3>运行状态</h3>
            <router-link v-if="menus.has('/ops/tasks')" to="/ops/tasks">任务运维</router-link>
          </div>
        </template>
        <dl class="services">
          <div v-for="service in services" :key="service.name">
            <dt>{{ service.name }}</dt>
            <dd :class="service.tone">{{ service.text }}</dd>
          </div>
        </dl>
        <p v-if="sections.tasks?.unserved" class="unserved warning">
          {{ sections.tasks.unserved }} 个队列有积压且无消费者，请检查 Worker 监听的队列。
        </p>
      </el-card>

      <el-card v-if="sections.logins !== undefined" shadow="never">
        <template #header>
          <div class="heading">
            <h3>全站最近登录</h3>
            <router-link v-if="menus.has('/system/loginlog')" to="/system/loginlog">登录日志</router-link>
          </div>
        </template>
        <div v-if="sections.logins === null" class="empty" role="status">登录记录暂时无法获取，请稍后刷新</div>
        <div v-else-if="!sections.logins.length" class="empty">暂无登录记录</div>
        <table v-else aria-label="全站最近登录">
          <thead><tr><th>账号</th><th>来源 IP</th><th>登录时间</th><th>结果</th></tr></thead>
          <tbody>
            <tr v-for="(login, index) in sections.logins.slice(0, 5)" :key="index">
              <td>{{ login.username || '—' }}</td>
              <td>{{ login.client_ip || '—' }}</td>
              <td>{{ formatTime(login.created_at) }}</td>
              <td><el-tag size="small" :type="login.success ? 'success' : 'danger'">{{ login.success ? '成功' : '失败' }}</el-tag></td>
            </tr>
          </tbody>
        </table>
      </el-card>
    </div>
  </div>
</template>

<style scoped>
.dashboard {
  container: dashboard / inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
  color: var(--el-text-color-primary);
  font: 14px/1.5 var(--el-font-family);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}
h2, h3, dl, dd, p { margin: 0; }
h2 { font-size: 20px; font-weight: 500; }
h3 { font-size: 16px; font-weight: 600; }
.toolbar, .heading, .updated, .identity, .shortcuts, .links { display: flex; align-items: center; gap: 12px; }
.toolbar, .heading { justify-content: space-between; flex-wrap: wrap; }
.updated, .label, .muted, .empty, .nickname, .ip, .unknown { color: var(--el-text-color-regular); }
.updated, .label, .nickname, .ip { font-size: 13px; }
.updated { flex-wrap: wrap; row-gap: 6px; }
.account { display: grid; grid-template-columns: 1fr 1fr 1.45fr; gap: 20px; align-items: center; }
.identity .el-avatar { flex: none; background: var(--el-color-primary-light-9); color: var(--el-color-primary); font-size: 21px; }
.identity strong { font-size: 16px; font-weight: 600; }
.nickname, .ip { margin-left: 10px; }
.label { display: block; margin-bottom: 4px; }
.shortcuts { padding-top: 16px; margin-top: 16px; border-top: 1px solid var(--el-border-color-lighter); gap: 24px; }
.shortcuts > span:first-child { flex: none; }
.links { flex-wrap: wrap; gap: 10px 22px; }
a { color: var(--el-color-primary); text-decoration: none; }
.links a { display: inline-flex; align-items: center; gap: 6px; color: var(--el-text-color-primary); }
.links .el-icon { color: var(--el-color-primary); font-size: 16px; }
a:hover, a:focus-visible { color: var(--el-color-primary); text-decoration: underline; }
.metrics { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); }
.metrics div { padding-inline: clamp(12px, 2cqi, 36px); border-left: 1px solid var(--el-border-color-lighter); }
.metrics div:first-child { padding-left: 0; border-left: 0; }
.metrics dt { color: var(--el-text-color-regular); }
.metrics dd { margin-top: 4px; font-size: 26px; line-height: 1.25; font-weight: 600; }
.danger { color: var(--el-color-danger-dark-2); }
.warning { color: var(--el-color-warning-dark-2); }
.details { display: grid; gap: 16px; grid-template-columns: minmax(0, 1fr); }
.split { grid-template-columns: minmax(260px, 1fr) minmax(0, 2fr); }
.details :deep(.el-card__header) { padding-block: 13px; }
.details :deep(.el-card__body) { padding-block: 10px; }
.services { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr)); column-gap: 32px; }
.split .services { grid-template-columns: minmax(0, 1fr); }
.services div { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; padding: 14px 0; gap: 8px; }
.services dd { display: inline-flex; align-items: center; gap: 7px; }
.services dd::before { content: ''; width: 7px; height: 7px; border-radius: 50%; background: currentColor; }
.services .healthy::before { background: var(--el-color-success); }
.services .unknown::before { background: var(--el-color-info); }
.unserved { margin-bottom: 8px; }
.empty { padding: 34px 0; text-align: center; }
table { width: 100%; border-collapse: collapse; table-layout: fixed; text-align: left; }
th, td { padding: 9px 8px 9px 0; }
th { color: var(--el-text-color-secondary); font-weight: 500; }
th:nth-child(3) { width: 164px; }
th:last-child, td:last-child { width: 54px; padding-right: 0; text-align: center; }
td { border-top: 1px solid var(--el-border-color-lighter); }
@container dashboard (max-width: 850px) {
  .split { grid-template-columns: minmax(0, 1fr); }
  .split .services { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .account { grid-template-columns: 1fr 1fr 1.2fr; }
  .ip { display: block; margin-left: 0; }
  .metrics { grid-auto-flow: row; grid-template-columns: repeat(2, minmax(0, 1fr)); row-gap: 16px; }
  .metrics div:nth-child(odd) { padding-left: 0; border-left: 0; }
}
@container dashboard (max-width: 560px) {
  .account { grid-template-columns: minmax(0, 1fr); gap: 14px; }
  .shortcuts { align-items: flex-start; flex-direction: column; gap: 8px; }
  .links { column-gap: 14px; }
  .split .services { grid-template-columns: minmax(0, 1fr); }
  thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  table, tbody { display: block; }
  tr { display: grid; grid-template-columns: 1fr auto; gap: 4px; padding: 10px 0; }
  tr + tr { border-top: 1px solid var(--el-border-color-lighter); }
  td { border: 0; padding: 0; }
  td:nth-child(2), td:nth-child(3) { grid-column: 1 / -1; color: var(--el-text-color-regular); font-size: 13px; }
  td:last-child { grid-row: 1; grid-column: 2; width: auto; }
}
@container dashboard (max-width: 290px) {
  .metrics { grid-template-columns: minmax(0, 1fr); }
  .metrics div { padding: 0; border: 0; }
  .identity { flex-wrap: wrap; }
}
</style>
