<script setup lang="ts">
import AuditLogList from './AuditLogList.vue'

defineOptions({ name: 'SystemLoginLog' })
</script>

<template>
  <AuditLogList kind="login" />
</template>
