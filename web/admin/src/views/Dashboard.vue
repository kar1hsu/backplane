<script setup lang="ts">
import { siteName } from '@/site'
</script>

<template>
  <el-card>
    <template #header>欢迎使用 {{ siteName }}</template>
    <p>从左侧菜单进入已授权的管理功能。</p>
  </el-card>
</template>
