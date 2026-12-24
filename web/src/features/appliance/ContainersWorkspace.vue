<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type ContainerSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<ContainerSnapshot | null>(null)
const error = ref('')
const busy = ref(false)

async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.containers() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取容器列表' }
}
async function act(id: string, action: 'start' | 'stop' | 'restart') {
  busy.value = true
  error.value = ''
  try { await applianceApi.containerAction(id, action); await refresh() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '容器操作失败' }
  finally { busy.value = false }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="本机容器">
    <header><h2><AppIcon name="containers" :size="22" />容器</h2><p>通过本机 Docker 或 Podman 套接字列出并启停容器。</p></header>
    <button :disabled="busy" @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap && !snap.available" class="warning" role="status">容器运行时不可用：{{ snap.reason }}</p>
    <p v-else-if="snap && !snap.containers.length" class="empty">当前没有容器。</p>
    <ul v-else-if="snap">
      <li v-for="item in snap.containers" :key="item.id">
        <div><b>{{ item.name }}</b><span>{{ item.image }} · {{ item.state }} · {{ item.status }}</span></div>
        <div class="actions">
          <button :disabled="busy" @click="act(item.id, 'start')">启动</button>
          <button :disabled="busy" @click="act(item.id, 'stop')">停止</button>
          <button :disabled="busy" @click="act(item.id, 'restart')">重启</button>
        </div>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
li,.actions { display:flex; gap:10px; align-items:center; flex-wrap:wrap; justify-content:space-between; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; } button:disabled { opacity:.45; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; } .warning { color:#fcd34d; }
</style>
