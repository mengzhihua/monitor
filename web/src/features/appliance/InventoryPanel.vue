<script setup lang="ts" generic="T extends object">
import { onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import AppIcon from '../../components/AppIcon.vue'
import { auth } from '../../api/auth'
import { ApiError } from '../../api/transport'

const props = defineProps<{
  title: string
  icon: string
  description: string
  load: (signal: AbortSignal) => Promise<T>
}>()
defineEmits<{ close: [] }>()
defineSlots<{ default(props: { snap: T; busy: boolean; invalidate: () => void }): unknown }>()

const snap = shallowRef<T>()
const busy = ref(false)
const error = ref('')
let current: AbortController | undefined
function invalidate() {
  current?.abort()
  busy.value = false
  snap.value = undefined
  error.value = '登录状态或权限已变化，请重新验证后刷新。'
}
const unsubscribe = auth.onChange(invalidate)
async function refresh() {
  if (busy.value) return
  const token = auth.token
  current = new AbortController()
  const { signal } = current
  busy.value = true
  error.value = ''
  try {
    const next = await props.load(signal)
    if (auth.token === token && !signal.aborted) snap.value = next
  } catch (reason) {
    if (auth.token !== token || signal.aborted) return
    if (reason instanceof ApiError && [401, 403].includes(reason.status)) snap.value = undefined
    error.value = reason instanceof Error ? reason.message : '无法读取' + props.title
  } finally {
    if (!signal.aborted) busy.value = false
  }
}
onMounted(refresh)
onBeforeUnmount(() => { unsubscribe(); current?.abort() })
</script>

<template>
  <section class="appliance inventory" :aria-label="title" :aria-busy="busy">
    <header>
      <h2><AppIcon :name="icon" :size="22" />{{ title }}</h2>
      <button type="button" :disabled="busy" @click="refresh">
        <AppIcon name="refresh" :size="15" />{{ busy ? '读取中' : '刷新' }}
      </button>
      <p>{{ description }}</p>
    </header>
    <p v-if="error" class="error" role="alert">{{ error }}<template v-if="snap"> · 以下保留上次读取的结果</template></p>
    <slot v-if="snap" :snap="snap" :busy="busy" :invalidate="invalidate" />
  </section>
</template>

<style scoped>
.inventory { min-width:0; overflow-wrap:anywhere; color:#cbd5e1; }
header { display:grid; grid-template-columns:minmax(0,1fr) auto; gap:8px 12px; align-items:center; margin-bottom:16px; }
header h2,button { display:flex; align-items:center; gap:8px; margin:0; }
header p { grid-column:1/-1; margin:0; }
button { color:#e2e8f0; background:#111e30; border:1px solid #475569; border-radius:7px; padding:8px 12px; font:inherit; cursor:pointer; }
button:hover:not(:disabled) { border-color:#2dd4bf; }
button:disabled { opacity:.7; cursor:progress; }
header p,.inventory :deep(.empty),.inventory :deep(li span) { color:#94a3b8; font-size:13px; display:block; line-height:1.6; }
.inventory :deep(h3) { font-size:15px; margin:18px 0 8px; color:#e2e8f0; }
.inventory :deep(ul) { list-style:none; padding:0; display:grid; gap:10px; margin:10px 0; }
.inventory :deep(li) { min-width:0; border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.inventory :deep(.warning) { color:#fcd34d; }
.error { color:#fca5a5; }
</style>
