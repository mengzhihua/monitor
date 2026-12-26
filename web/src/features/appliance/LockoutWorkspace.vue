<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="账号保护" icon="lockout" :load="applianceApi.lockout"
    description="查看本机登录失败锁定策略。不解锁账号，也不改配置。" v-slot="{ snap }">
    <p>{{ snap.enabled ? '账号保护已启用' : '账号保护未启用' }}{{ snap.engine ? ' · ' + snap.engine : '' }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-if="snap.deny"><b>失败次数</b><span>{{ snap.deny }}</span></li>
      <li v-if="snap.unlock_time"><b>解锁时间</b><span>{{ snap.unlock_time }} 秒</span></li>
      <li v-if="snap.fail_interval"><b>统计窗口</b><span>{{ snap.fail_interval }} 秒</span></li>
    </ul>
  </InventoryPanel>
</template>
