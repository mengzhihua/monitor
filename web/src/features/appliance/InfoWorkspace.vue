<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
import { bytes } from '../../size'

function uptime(seconds: number) {
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  return (days ? days + ' 天 ' : '') + hours + ' 小时 ' + minutes + ' 分钟'
}
</script>

<template>
  <InventoryPanel title="信息中心" icon="info" :load="applianceApi.infoCenter"
    description="查看本机主机名、系统、运行时间和时间同步状态。不修改系统设置。" v-slot="{ snap }">
    <ul>
      <li><b>主机名</b><span>{{ snap.hostname }}</span></li>
      <li><b>系统</b><span>{{ snap.platform || snap.os }} · {{ snap.arch }} · {{ snap.kernel || '未知内核' }}</span></li>
      <li><b>版本</b><span>{{ snap.version || '未知' }}</span></li>
      <li><b>运行时间</b><span>{{ uptime(snap.uptime) }}</span></li>
      <li><b>处理器</b><span>{{ snap.cpu_model || '未知型号' }} · {{ snap.cpu_cores }} 核 / {{ snap.logical_cpus || snap.cpu_cores }} 线程</span></li>
      <li><b>内存</b><span>{{ bytes(snap.memory_total) }}</span></li>
      <li><b>时间</b><span>{{ snap.timezone }} · NTP {{ snap.ntp.synchronized ? '已同步' : snap.ntp.enabled ? '已启用' : '未启用' }}</span></li>
    </ul>
  </InventoryPanel>
</template>
