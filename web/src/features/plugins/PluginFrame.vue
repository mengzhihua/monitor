<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { pluginsApi } from '../../api/plugins/client'

const props = defineProps<{ pluginId: string }>()
const src = ref('')
const error = ref('')

async function open() {
  error.value = ''
  src.value = ''
  try {
    const ticket = await pluginsApi.uiTicket(props.pluginId)
    src.value = ticket.url
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : '无法打开插件界面'
  }
}
onMounted(() => { void open() })
watch(() => props.pluginId, () => { void open() })
</script>

<template>
  <section class="plugin-frame" aria-label="插件界面">
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <iframe v-else-if="src" :src="src" title="插件界面" sandbox="allow-scripts allow-forms allow-same-origin" />
    <p v-else role="status">正在打开插件界面…</p>
  </section>
</template>

<style scoped>
.plugin-frame { min-height:70vh; display:flex; flex-direction:column; } iframe { flex:1; width:100%; min-height:70vh; border:1px solid #334155; border-radius:10px; background:#0b1120; }
.error { color:#fca5a5; }
</style>
