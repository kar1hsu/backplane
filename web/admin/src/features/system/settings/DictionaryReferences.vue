<script setup lang="ts">
import { useUserStore } from '@/store/user'
import type { DictionaryUsage } from './dictionary-references'

defineProps<{ usage: DictionaryUsage; confirming?: boolean }>()
const user = useUserStore()
</script>

<template>
  <section class="references">
    <div class="heading">
      <h3>{{ confirming ? '受影响的配置' : '系统配置引用' }}（{{ usage.total }}）</h3>
      <span v-if="usage.restricted" class="secondary">当前权限仅可查看引用数量</span>
    </div>
    <el-table :data="usage.rows" max-height="260">
      <template v-if="!usage.restricted">
        <el-table-column prop="name" label="配置名称" min-width="126" />
        <el-table-column label="配置键" min-width="184">
          <template #default="{ row }">
            <router-link v-if="user.hasPermission('system:config:list')" class="code" :target="confirming ? '_blank' : undefined"
              :to="{ path: '/system/config', query: { key: row.key } }">{{ row.key }}</router-link>
            <span v-else class="code">{{ row.key }}</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="70">
          <template #default="{ row }">{{ row.enabled ? '启用' : '停用' }}</template>
        </el-table-column>
      </template>
      <el-table-column prop="item" label="引用项" min-width="126" />
      <el-table-column v-if="usage.restricted" prop="count" label="引用数" width="88" />
      <el-table-column v-if="confirming" prop="reason" label="本次变更" min-width="114" />
    </el-table>
  </section>
</template>

<style scoped src="./settings.css"></style>
<style scoped>
.references { margin-top: 18px; }
h3 { font-size: 14px; margin: 0 0 4px; }
a { color: var(--el-color-primary); text-decoration: none; }
a:hover { text-decoration: underline; }
</style>
