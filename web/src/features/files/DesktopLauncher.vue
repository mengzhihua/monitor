<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import AppIcon from '../../components/AppIcon.vue'
import type { DesktopEntry } from '../workspace/contracts'
import DesktopAppIcon from './DesktopAppIcon.vue'
import { appKey } from './desktopApps'

const props = defineProps<{
  apps: DesktopEntry[]
  builtins: DesktopEntry[]
  monitor: DesktopEntry[]
  pins: string[]
  running: string[]
  error: string
  blockNavigation: boolean
}>()
const emit = defineEmits<{ open: [id: string]; pin: [id: string] }>()
const query = ref('')
const filter = ref('全部')
const grid = ref<HTMLElement>()
const search = ref<HTMLInputElement>()
defineExpose({ focus: () => search.value?.focus({ preventScroll: true }) })
const entries = computed(() => [...props.apps, ...props.builtins, ...props.monitor])
const categories = computed(() => ['全部', '已固定', ...new Set(entries.value.map(app => app.group))])
const results = computed(() => {
  const needle = query.value.trim().toLowerCase()
  return entries.value.filter(app => {
    if (needle) return [app.label, app.group, app.id, app.description].some(value => value.toLowerCase().includes(needle))
    if (filter.value === '全部') return app.shortcut !== 'monitor'
    return filter.value === '已固定' ? !app.shortcut && props.pins.includes(app.id) : app.group === filter.value
  })
})
function select(name: string) { query.value = ''; filter.value = name }
function launch(app: DesktopEntry) {
  if (app.shortcut === 'monitor' && props.blockNavigation) return
  if (app.open) app.open()
  else emit('open', app.id)
}
function launchOnlyResult(event: KeyboardEvent) {
  const [only] = results.value
  if (!event.isComposing && only && only.shortcut !== 'monitor' && results.value.length === 1) launch(only)
}
watch(categories, next => { if (!next.includes(filter.value)) filter.value = '全部' })
watch([query, filter], () => grid.value?.scrollTo(0, 0))
</script>

<template>
  <section class="launcher" aria-label="应用中心">
    <div class="head">
      <label><AppIcon name="search" :size="18" />
        <input ref="search" v-model="query" type="search" aria-label="搜索全部应用" placeholder="搜索全部应用" autocomplete="off"
          @keydown.enter="launchOnlyResult" @keydown.esc.prevent.stop="select('全部')" />
      </label>
      <span role="status">{{ results.length }} 个{{ filter === '监控工作台' || query.trim() ? '结果' : '应用' }}</span>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <div class="browser">
      <nav aria-label="应用分类">
        <button v-for="name in categories" :key="name" :aria-pressed="!query.trim() && name === filter" @click="select(name)">{{ name }}</button>
      </nav>
      <div ref="grid" class="catalog">
        <p v-if="!results.length" class="empty">
          {{ query.trim() ? '未找到匹配的应用' : '还没有固定应用。点击应用旁的图钉即可固定到桌面。' }}
          <button @click="select('全部')">查看全部</button>
        </p>
        <article v-for="app in results" :key="app.id" :aria-label="app.label">
          <button class="launch" :disabled="app.shortcut === 'monitor' && blockNavigation"
            :aria-label="(app.shortcut === 'monitor' ? '转到监控工作台 ' : '打开') + app.label" @click="launch(app)">
            <DesktopAppIcon :app="app" />
            <span class="text">
              <strong>{{ app.label }}</strong>
              <small>{{ app.description }}</small>
              <small v-if="app.shortcut === 'monitor'" class="outbound">{{ blockNavigation ? '待文件操作结束后可切换' : '转到监控工作台 ↗' }}</small>
            </span>
          </button>
          <button v-if="!app.shortcut" class="pin" :aria-label="(pins.includes(app.id) ? '取消固定' : '固定到桌面') + app.label"
            :title="pins.includes(app.id) ? '取消固定' : '固定到桌面'" :aria-pressed="pins.includes(app.id)" @click="emit('pin', app.id)">
            <AppIcon name="pin" :size="18" />
          </button>
          <span v-if="running.includes(app.shortcut ? app.id : appKey(app.id))" class="running">已打开</span>
        </article>
      </div>
    </div>
  </section>
</template>

<style scoped>
.launcher { flex:1; min-height:0; display:flex; flex-direction:column; background:#f4f7fc; color:#203952; container-type:inline-size; }
.head { display:flex; align-items:center; gap:12px; padding:16px 20px; background:white; border-bottom:1px solid #dce5ef; }
.head label { width:min(440px,100%); display:flex; align-items:center; gap:8px; background:#f1f5fb; border:1px solid #d8e2ed; padding:0 12px; border-radius:10px; color:#617898; }
.head input { width:100%; min-width:0; padding:10px 0; font:inherit; background:transparent; outline:none; border:none; }
.head span { margin-left:auto; color:#506680; font-size:13px; white-space:nowrap; }
p { margin:4px 16px; }
.browser { display:flex; flex:1; min-height:0; }
nav { overflow:auto; flex:none; width:154px; display:flex; flex-direction:column; gap:5px; padding:15px 10px; background:#eaf0f8; border-right:1px solid #dce5ef; }
button { cursor:pointer; background:none; color:inherit; font:inherit; border:0; border-radius:9px; }
button:focus-visible,.head label:focus-within { outline:2px solid #1866c7; outline-offset:-2px; }
nav button { text-align:left; padding:10px 16px; flex:none; white-space:nowrap; }
nav button:hover,.pin:hover { background:#dfeafb; }
nav button[aria-pressed=true] { background:#2866c3; color:white; }
.catalog { display:grid; align-content:start; grid-template-columns:repeat(auto-fill,minmax(min(256px,100%),1fr)); flex:1; min-width:0; overflow:auto; gap:12px; padding:20px; }
article { position:relative; min-width:0; border:1px solid #dee6f0; border-radius:13px; background:white; box-shadow:0 2px 4px #283d5206; }
article:hover { border-color:#94b7e9; box-shadow:0 4px 12px #283d5210; }
.launch { display:flex; width:100%; height:100%; gap:13px; text-align:left; min-height:110px; padding:18px 42px 16px 15px; align-items:flex-start; }
.text { display:grid; min-width:0; gap:6px; overflow-wrap:anywhere; }
small { font-size:12px; color:#61728a; line-height:1.55; }
.launch:disabled { opacity:.65; cursor:default; }
.outbound { color:#185ab2; font-weight:500; }
.pin { display:grid; place-items:center; width:36px; height:36px; position:absolute; top:4px; right:4px; color:#788ca4; }
.pin[aria-pressed=true] { background:#e8f1ff; color:#185ab2; }
.running { position:absolute; bottom:9px; left:20px; color:#08775d; font-size:11px; pointer-events:none; }
.empty { grid-column:1 / -1; text-align:center; padding:24px 0; color:#506680; }
.empty button { color:#185ab2; padding:8px; }
@container (max-width:720px) {
  .head { padding:9px 10px; gap:8px; }
  .head label { min-width:0; padding:0 8px; }
  .head input { font-size:16px; min-height:44px; }
  .head span { font-size:11px; }
  .browser { flex-direction:column; }
  nav { flex-direction:row; width:100%; padding:7px 9px; gap:3px; }
  nav button { padding:8px 12px; min-height:42px; font-size:13px; }
  .catalog { padding:10px; gap:9px; }
  .launch { padding:14px 48px 14px 12px; gap:10px; --tile-size:42px; min-height:92px; }
  .pin { width:42px; height:42px; }
  .running { left:16px; }
}
</style>
