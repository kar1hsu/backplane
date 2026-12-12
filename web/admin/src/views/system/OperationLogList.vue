<script setup lang="ts">
import AuditLogList from './AuditLogList.vue'

defineOptions({ name: 'SystemOperLog' })
</script>

<template>
  <AuditLogList kind="operation" />
</template>
