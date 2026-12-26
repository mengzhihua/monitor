<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
import { bytes } from './size'
import HardwarePanel from '../../components/HardwarePanel.vue'
import { useHardwareClock } from '../../useHardwareClock'

const now = useHardwareClock()
</script>

<template>
  <InventoryPanel title="资源监视器" icon="resources" :load="applianceApi.resources"
    description="查看本机 CPU、内存、磁盘、网络和占用最高的进程。不结束进程。" v-slot="{ snap }">
    <HardwarePanel :hardware="snap.hardware" :readings="snap.readings" :interval="snap.update_every" :now="now" />
    <ul>
      <li><b>CPU</b><span>{{ snap.cpu_percent.toFixed(1) }}%</span></li>
      <li><b>内存</b><span>{{ bytes(snap.memory_used) }} / {{ bytes(snap.memory_total) }} · {{ snap.memory_percent.toFixed(1) }}%</span></li>
    </ul>
    <h3 v-if="snap.disks.length">磁盘</h3>
    <ul v-if="snap.disks.length">
      <li v-for="item in snap.disks" :key="item.name">
        <b>{{ item.name }}</b>
        <span>读取 {{ bytes(item.read) }} · 写入 {{ bytes(item.write) }}</span>
      </li>
    </ul>
    <h3 v-if="snap.networks.length">网络</h3>
    <ul v-if="snap.networks.length">
      <li v-for="item in snap.networks" :key="item.name">
        <b>{{ item.name }}</b>
        <span>接收 {{ bytes(item.recv) }} · 发送 {{ bytes(item.sent) }}</span>
      </li>
    </ul>
    <h3>进程</h3>
    <ul>
      <li v-for="item in snap.processes" :key="item.pid">
        <b>{{ item.name || '未知进程' }} · {{ item.pid }}</b>
        <span>CPU {{ item.cpu.toFixed(1) }}% · 内存 {{ bytes(item.memory) }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
