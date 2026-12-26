<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="UPS" icon="ups" :load="applianceApi.ups"
    description="读取本机电池、电源和 NUT/apcupsd 状态。不执行关机或校准。" v-slot="{ snap }">
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <h3 v-if="snap.supplies.length">电源</h3>
    <ul v-if="snap.supplies.length">
      <li v-for="item in snap.supplies" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.type || '未知类型' }} · {{ item.status || '未知状态' }}<template v-if="item.capacity != null"> · {{ item.capacity }}%</template><template v-if="item.model"> · {{ item.model }}</template></span>
      </li>
    </ul>
    <h3 v-if="snap.ups.length">UPS 服务</h3>
    <ul v-if="snap.ups.length">
      <li v-for="item in snap.ups" :key="item.source + item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.source }} · {{ item.status || '未知状态' }}<template v-if="item.charge"> · 电量 {{ item.charge }}</template><template v-if="item.runtime"> · 剩余 {{ item.runtime }}</template><template v-if="item.load"> · 负载 {{ item.load }}</template></span>
      </li>
    </ul>
  </InventoryPanel>
</template>
