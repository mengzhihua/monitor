<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type UpsSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<UpsSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.ups() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取 UPS 状态' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="UPS">
    <header><h2><AppIcon name="ups" :size="22" />UPS</h2><p>读取本机电池、电源和 NUT/apcupsd 状态。不执行关机或校准。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <h3 v-if="snap?.supplies.length">电源</h3>
    <ul v-if="snap?.supplies.length">
      <li v-for="item in snap.supplies" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.type || '未知类型' }} · {{ item.status || '未知状态' }}<template v-if="item.capacity != null"> · {{ item.capacity }}%</template><template v-if="item.model"> · {{ item.model }}</template></span>
      </li>
    </ul>
    <h3 v-if="snap?.ups.length">UPS 服务</h3>
    <ul v-if="snap?.ups.length">
      <li v-for="item in snap.ups" :key="item.source + item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.source }} · {{ item.status || '未知状态' }}<template v-if="item.charge"> · 电量 {{ item.charge }}</template><template v-if="item.runtime"> · 剩余 {{ item.runtime }}</template><template v-if="item.load"> · 负载 {{ item.load }}</template></span>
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
