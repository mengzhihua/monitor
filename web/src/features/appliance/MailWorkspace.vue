<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="邮件" icon="mail" :load="applianceApi.mail"
    description="查看本机 SMTP/IMAP 是否监听，以及邮件域名。不显示密码，也不改配置。" v-slot="{ snap }">
    <p v-if="snap.hostname || snap.domain">{{ snap.hostname || '未配置主机名' }}{{ snap.domain ? ' · ' + snap.domain : '' }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul>
      <li v-for="item in snap.services" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.port }} 端口{{ item.listening ? '正在监听' : '未监听' }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
