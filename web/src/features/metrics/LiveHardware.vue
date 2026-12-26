<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import type { Chart, Info } from '../../api/monitoring/types'
import type { NodeInfo } from '../../api/hub/types'
import type { HardwareReadings } from '../../api/monitoring/hardware'
import HardwarePanel from '../../components/HardwarePanel.vue'
import { clockID, coresID, powerID, tempID } from '../../hardware'
import { useHardwareClock } from '../../useHardwareClock'
import { live } from '../../live'
import { pageVisible } from '../../visibility'

const props = defineProps<{ node: string; info: Info | null; currentNode: NodeInfo | null; charts: Chart[]; realtime: boolean }>()
const emit = defineEmits<{ chart: [id: string] }>()
const panel = ref<HTMLElement>()
const visible = ref(false)
const now = useHardwareClock()
const remote = computed(() => props.node && props.node === props.currentNode?.id ? props.currentNode : null)
const host = computed(() => props.node ? remote.value : props.info?.host)
const snapshot = computed(() => props.node ? remote.value?.readings : props.info?.readings)
const metrics = computed(() => new Map(props.charts.filter(c => [clockID, coresID, powerID, tempID].includes(c.id)).map(c => [c.id, c])))
const samples = shallowRef<HardwareReadings>({})
const active = computed(() => !!(host.value?.hardware || snapshot.value) && (!props.node || remote.value?.status === 'live') && props.realtime && visible.value && pageVisible.value)
const readings = computed(() => {
  const result = { ...snapshot.value }
  for (const [id, reading] of Object.entries(samples.value)) {
    const saved = result[id]
    if (reading && (!saved || reading.at > saved.at)) {
      const chart = metrics.value.get(id)
      result[id] = { ...reading, source: chart?.labels?.source || saved?.source,
        update_every: chart?.update_every || saved?.update_every }
    }
  }
  return result
})

// Only the visible overview subscribes. The chart renderer owns historical and filtered views.
let observer: IntersectionObserver | undefined
onMounted(() => {
  if (!panel.value) return
  observer = new IntersectionObserver(entries => { visible.value = entries.some(entry => entry.isIntersecting) })
  observer.observe(panel.value)
})
onBeforeUnmount(() => observer?.disconnect())
watch([active, () => props.node], ([enabled, node], _, cleanup) => {
  if (!enabled) return
  const off = [clockID, powerID, tempID].map(id => live.subscribe(id, message => {
    if ((message.node ?? '') !== node || message.chart !== id || !Number.isFinite(message.t) ||
        message.t <= (samples.value[id]?.at ?? 0) || message.t > Math.floor(Date.now() / 1000) + 5) return
    samples.value = { ...samples.value, [id]: { at: message.t, values: message.v } }
  }))
  cleanup(() => off.forEach(stop => stop()))
}, { immediate: true })
watch([() => props.node, () => remote.value?.status], () => { samples.value = {} }, { flush: 'sync' })
</script>

<template>
  <div ref="panel">
    <HardwarePanel v-if="host?.hardware || snapshot" :hardware="host?.hardware" :readings="readings"
      :os="host?.os" :arch="host?.arch" :status="remote?.status" :now="now" :interval="host?.update_every" :live="active && live.connected"
      :charts="[...metrics.keys()]" @chart="emit('chart', $event)" />
  </div>
</template>
