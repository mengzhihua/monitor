<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="AFP" icon="afp" :load="applianceApi.afp"
    description="查看本机 AFP 是否监听，并列出共享。不改写配置。" v-slot="{ snap }">
    <p>{{ snap.listening ? '548 端口正在监听' : '548 端口未监听' }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="item in snap.shares" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.path || '未配置路径' }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
