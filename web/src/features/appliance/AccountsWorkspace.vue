<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type AccountSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<AccountSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.accounts() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取本机账号' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="用户与群组">
    <header><h2><AppIcon name="accounts" :size="22" />用户与群组</h2><p>列出本机用户和群组。不创建、不修改账号。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <h3 v-if="snap">用户</h3>
    <ul v-if="snap">
      <li v-for="item in snap.users" :key="item.name">
        <b>{{ item.name }}</b>
        <span>UID {{ item.uid }} · GID {{ item.gid }}<template v-if="item.home"> · {{ item.home }}</template></span>
      </li>
    </ul>
    <h3 v-if="snap">群组</h3>
    <ul v-if="snap">
      <li v-for="item in snap.groups" :key="item.name">
        <b>{{ item.name }}</b>
        <span>GID {{ item.gid }} · {{ item.members.join(', ') || '无成员' }}</span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
h3 { margin:16px 0 0; font-size:15px; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
