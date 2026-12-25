<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type TftpSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<TftpSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.tftp() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取 TFTP' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="TFTP">
    <header><h2><AppIcon name="tftp" :size="22" />TFTP</h2><p>查看本机 TFTP 是否监听，以及根目录。不改配置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap">{{ !snap.listen_available ? '无法检查 69 端口监听状态' : (snap.listening ? '69 端口正在监听' : '69 端口未监听') }}</p>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <p v-else-if="snap?.root">根目录 {{ snap.root }}</p>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
.error { color:#fca5a5; }
</style>
