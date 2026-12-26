<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="用户与群组" icon="accounts" :load="applianceApi.accounts"
    description="列出本机用户和群组。不创建、不修改账号。" v-slot="{ snap }">
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <h3>用户</h3>
    <ul>
      <li v-for="item in snap.users" :key="item.name">
        <b>{{ item.name }}</b>
        <span>UID {{ item.uid }} · GID {{ item.gid }}<template v-if="item.home"> · {{ item.home }}</template></span>
      </li>
    </ul>
    <h3>群组</h3>
    <ul>
      <li v-for="item in snap.groups" :key="item.name">
        <b>{{ item.name }}</b>
        <span>GID {{ item.gid }} · {{ item.members.join(', ') || '无成员' }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
