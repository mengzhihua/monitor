<script setup lang="ts">
import { computed, ref } from 'vue'
import type { DesktopApplication, DesktopCatalog, DesktopFiles, WorkspaceModuleHandle } from '../workspace/contracts'
import AppIcon from '../../components/AppIcon.vue'

const props = defineProps<{
  catalog: DesktopCatalog
  app: DesktopApplication
  visible: boolean
  files: DesktopFiles
  pinned: boolean
}>()
const emit = defineEmits<{ close: []; desktop: []; pin: []; launcher: []; analyze: []; local: [] }>()
const view = ref<WorkspaceModuleHandle>()
const remote = computed(() => props.app.id === 'backups' ? props.files.folder?.remote : undefined)
const bindings = computed(() => {
  const { id, bindings } = props.app
  if (id === 'storage') return { ...bindings, onAnalyze: () => emit('analyze') }
  if (id === 'resources') return { visible: props.visible }
  if (id === 'plugins') return { ...bindings, visible: props.visible, onOpenDesktop: () => emit('desktop') }
  if (id === 'shares' || id === 'backups') return { ...bindings, desktopFiles: props.files }
  if (['downloads', 'photos', 'media', 'containers'].includes(id)) {
    return { ...bindings, desktopFiles: props.files, visible: props.visible }
  }
  return bindings
})
defineExpose({ canLeave: () => view.value?.canLeave?.() !== false })
</script>

<template>
  <div class="desktop-application">
    <div class="tools">
      <button @click="emit('launcher')"><AppIcon name="grid" :size="16" />全部应用</button>
      <span :title="remote?.hostname || catalog.hostname">
        <AppIcon name="server" :size="16" />
        <b v-if="remote">远程 · {{ remote.hostname }}</b>
        <b v-else>{{ app.id === 'shell' ? '终端服务' : '本机' }} · {{ catalog.hostname }}</b>
      </span>
      <button v-if="remote" @click="emit('local')">切回本机</button>
      <button :aria-label="pinned ? '取消固定到桌面' : '固定应用到桌面'" :aria-pressed="pinned"
        :title="pinned ? '取消固定到桌面' : '固定应用到桌面'" @click="emit('pin')">
        <AppIcon name="pin" :size="17" /> <strong>{{ pinned ? '已固定' : '固定到桌面' }}</strong>
      </button>
    </div>
    <div class="workspace">
      <component :is="catalog.host" :key="remote?.id" ref="view" :component="app.component" v-bind="bindings" @close="emit('close')" />
    </div>
  </div>
</template>

<style scoped>
.desktop-application { flex:1; min-height:0; min-width:0; display:flex; flex-direction:column; color-scheme:dark; background:#0b1220; color:#dbeafe; container-type:inline-size; }
.tools,.tools button,.tools span { display:flex; align-items:center; gap:8px; }
.tools { padding:6px 12px; background:#132134; border-bottom:1px solid #26364a; font-size:13px; }
.tools span { min-width:0; color:#93c5fd; margin-right:auto; }
b { font-weight:500; text-overflow:ellipsis; white-space:nowrap; overflow:hidden; }
.tools button { border:0; background:none; font:inherit; color:inherit; padding:8px; cursor:pointer; flex:none; border-radius:7px; }
.tools strong { font-weight:500; }
.tools button:hover { background:#253850; }
.tools button[aria-pressed=true] { color:#67e8d4; }
.workspace { overflow:auto; flex:1; min-width:0; padding:clamp(14px,2.4vw,30px); overflow-wrap:anywhere; overscroll-behavior:contain; }
.workspace :deep(input),.workspace :deep(select) { max-width:100%; min-width:0; }
.workspace :deep(button:focus-visible),button:focus-visible { outline:2px solid #5eead4; outline-offset:1px; }
@container (max-width:540px) {
  .tools { padding:2px 4px; gap:4px; font-size:12px; }
  .tools strong { display:none; }
  .tools button { min-height:44px; }
  .workspace { padding:12px; }
}
</style>
