<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="快照" icon="snapshots" :load="applianceApi.snapshots"
    description="列出本机 btrfs 与 ZFS 快照。不创建、不删除、不回滚。" v-slot="{ snap }">
    <p v-if="!snap.available" class="empty">{{ snap.reason }}</p>
    <p v-else-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <p v-if="snap.available && !snap.items.length" class="empty">当前没有可显示的快照。</p>
    <ul v-else>
      <li v-for="item in snap.items" :key="item.kind + item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.kind }}<template v-if="item.source"> · {{ item.source }}</template><template v-if="item.created"> · {{ item.created }}</template></span>
      </li>
    </ul>
  </InventoryPanel>
</template>
