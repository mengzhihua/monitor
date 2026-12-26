<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="反向代理" icon="proxy" :load="applianceApi.reverseProxy"
    description="读取本机 nginx 与 Caddy 的站点、监听端口和上游。不改写配置。" v-slot="{ snap }">
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="item in snap.sites" :key="item.source + item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.listen.join(', ') || '未声明监听' }} · {{ item.upstream.join(', ') || '无上游' }} · {{ item.source }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
