<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { toolGroups } from '../features/workspace/modules'
import AppIcon from './AppIcon.vue'

type Tool = { id: string; label: string; title: string; description: string; active: boolean; group: string }
const props = defineProps<{ mobile: boolean; tools: Tool[] }>()
const emit = defineEmits<{ select: [id: string]; visibility: [open: boolean] }>()
const container = ref<HTMLElement>()
const query = ref('')
const search = computed(() => query.value.trim().toLowerCase())
function matches(tool: Tool) {
  return !search.value || [tool.group, tool.label, tool.title, tool.description].some(value => value.toLowerCase().includes(search.value))
}
const shortcuts = computed(() => props.tools.filter(tool => (tool.id === 'services' || tool.id === 'files') && matches(tool)))
const logout = computed(() => props.tools.find(tool => tool.id === 'logout'))
const groups = computed(() => Object.entries(toolGroups).map(([name, icon]) => ({
  name, icon, tools: props.tools.filter(tool => tool.group === name && matches(tool)),
})).filter(group => group.tools.length))
const current = computed(() => props.tools.find(tool => tool.active))
const expanded = ref('')

function resetMenu() {
  query.value = ''
  expanded.value = current.value?.group || ''
}
// Scroll only the navigation area. Opening a group must not move the workspace.
async function reveal(selector: string) {
  await nextTick()
  const root = container.value
  const scroller = props.mobile ? root?.querySelector('.sheet-body') : root?.parentElement
  const target = root?.querySelector(selector)
  if (!scroller || !target) return
  const bounds = scroller.getBoundingClientRect()
  const item = target.getBoundingClientRect()
  if (item.top < bounds.top || item.bottom > bounds.bottom) {
    scroller.scrollTop += item.top - bounds.top - 8
  }
}
function toggle(name: string) {
  expanded.value = expanded.value === name ? '' : name
  void reveal(expanded.value ? '.tool-group.expanded' : '.group-title:focus')
}
function collapse(event: KeyboardEvent) {
  if (search.value) {
    event.preventDefault()
    query.value = ''
    container.value?.querySelector('input')?.focus()
  } else if (expanded.value && (event.target as HTMLElement).closest('.expanded')) {
    event.preventDefault()
    container.value?.querySelector<HTMLButtonElement>('.expanded .group-title')?.focus()
    expanded.value = ''
  }
}
watch(() => current.value?.id, () => {
  resetMenu()
  if (!props.mobile) void reveal('.active')
}, { immediate: true })

let previousOverflow: string | undefined
let trigger: HTMLElement | null = null
function closed() {
  if (previousOverflow !== undefined) document.body.style.overflow = previousOverflow
  previousOverflow = undefined
  emit('visibility', false)
  trigger?.focus({ preventScroll: true })
  trigger = null
}
function close() {
  if (container.value instanceof HTMLDialogElement) container.value.close()
  closed()
}
async function open(source?: EventTarget | null) {
  if (!props.mobile) return
  resetMenu()
  await nextTick()
  const sheet = container.value
  if (!(sheet instanceof HTMLDialogElement) || sheet.open) return
  trigger = source instanceof HTMLElement ? source : document.activeElement instanceof HTMLElement ? document.activeElement : null
  previousOverflow = document.body.style.overflow
  sheet.showModal()
  document.body.style.overflow = 'hidden'
  emit('visibility', true)
  sheet.querySelector('.sheet-body')?.scrollTo(0, 0)
  void reveal('.active')
}
function select(id: string) {
  if (props.mobile) close()
  emit('select', id)
  resetMenu()
}
onBeforeUnmount(close)
defineExpose({ open, close })
</script>

<template>
  <component :is="mobile ? 'dialog' : 'div'" ref="container" :class="mobile ? 'tools-sheet' : 'desktop-tools'"
    :aria-label="mobile ? '更多功能' : undefined" @close="closed" @keydown.esc="collapse"
    @click="(event: MouseEvent) => { if (mobile && event.target === container) close() }">
    <div v-if="mobile" class="sheet-heading">
      <h2>更多功能</h2>
      <button class="close" autofocus @click="close" aria-label="关闭更多功能"><AppIcon name="close" :size="16" />关闭</button>
    </div>
    <div class="sheet-body">
      <button v-for="tool in shortcuts" :key="tool.id" class="tool-button" :class="{ active: tool.active }"
        :aria-current="tool.active ? 'page' : undefined" :title="tool.title" @click="select(tool.id)">
        <AppIcon :name="tool.id" :size="18" />{{ tool.label }}
      </button>
      <label class="search"><AppIcon name="search" :size="16" />
        <input v-model="query" type="search" aria-label="搜索功能" placeholder="搜索功能" autocomplete="off" />
      </label>
      <p v-if="!groups.length && !shortcuts.length && search" role="status">未找到匹配的功能</p>
      <div v-for="group in groups" :key="group.name" class="tool-group" :class="{ expanded: expanded === group.name && !search }">
        <button v-if="!search" class="group-title" :class="{ current: current?.group === group.name }"
          :aria-expanded="expanded === group.name" :aria-controls="'tools-' + group.name" @click="toggle(group.name)">
          <AppIcon :name="group.icon" :size="18" />{{ group.name }}
          <small aria-hidden="true">{{ group.tools.length }}</small><span class="chevron" aria-hidden="true"></span>
        </button>
        <h3 v-else>{{ group.name }}</h3>
        <div v-show="search || expanded === group.name" :id="'tools-' + group.name" class="children">
          <button v-for="tool in group.tools" :key="tool.id" class="tool-button" :title="tool.title"
            :aria-label="tool.label" :class="{ active: tool.active }" :aria-current="tool.active ? 'page' : undefined"
            @click="select(tool.id)">
            <AppIcon :name="tool.id" :size="17" /><span>{{ tool.label }}<small v-if="mobile">{{ tool.description }}</small></span>
          </button>
        </div>
      </div>
      <button v-if="logout" class="tool-button logout" @click="select(logout.id)"><AppIcon name="logout" :size="18" />{{ logout.label }}</button>
      <details v-if="mobile" class="homescreen"><summary>添加到手机主屏幕</summary><p>iPhone / iPad：在 Safari 的共享菜单选择“添加到主屏幕”。Android：在浏览器菜单选择“添加到主屏幕”或“安装应用”（以浏览器提供的选项为准）。</p><p>从主屏幕重新打开时可能需要再次登录。查看实时数据需要连接服务器。</p></details>
    </div>
  </component>
</template>

<style scoped>
button { font:inherit; cursor:pointer; }
.group-title,.tool-button,.search { display:flex; align-items:center; gap:10px; width:100%; padding:8px 10px; border:1px solid transparent; border-radius:8px; color:#cbd5e1; background:transparent; font-size:13px; min-height:37px; text-align:left; overflow-wrap:anywhere; }
.tool-button { color:#a5b4c8; }
.group-title small { color:#8496af; margin-left:auto; font-size:11px; }
.chevron { width:7px; height:7px; margin:0 3px; border:solid currentColor; border-width:0 1.5px 1.5px 0; transform:rotate(-45deg); }
.expanded .chevron { transform:rotate(45deg); }
.expanded .group-title,.group-title:hover,.tool-button:hover { background:#172337; color:#e2e8f0; }
.group-title.current,.tool-button.active { color:#5eead4; }
.tool-button.active { background:#123333; border-color:#1e5451; }
.children { margin:3px 0 6px 18px; padding-left:5px; border-left:1px solid #26364a; }
.children button { font-size:12px; min-height:34px; padding:7px 8px; }
.search { background:#0f1a2c; color:#94a3b8; border-color:#283b50; margin:12px 0 8px; min-height:34px; padding:6px 10px; }
.search input { color:#e2e8f0; min-width:0; width:100%; border:none; font:inherit; background:transparent; outline:none; color-scheme:dark; }
.search input::placeholder { color:#94a3b8; }
h3,p { color:#94a3b8; font-size:12px; margin:14px 10px 6px; }
.tools-sheet { padding:0; color:#e2e8f0; background:#0b1526; border:1px solid #334155; border-radius:20px 20px 0 0; margin:auto auto 0; width:100%; max-width:600px; max-height:calc(100dvh - env(safe-area-inset-top) - 16px); }
.tools-sheet[open] { display:flex; flex-direction:column; }
.tools-sheet::backdrop { background:#020617ba; }
.tools-sheet .sheet-body { overflow:auto; overscroll-behavior:contain; padding:4px max(16px,env(safe-area-inset-right)) max(16px,env(safe-area-inset-bottom)) max(16px,env(safe-area-inset-left)); }
.sheet-heading { display:flex; align-items:center; justify-content:space-between; gap:12px; padding:10px 20px; border-bottom:1px solid #233247; }
h2 { margin:0; font-size:18px; }
.close { display:inline-flex; align-items:center; justify-content:center; gap:5px; min-width:60px; min-height:44px; border:0; color:#cbd5e1; background:transparent; }
.tools-sheet .sheet-body button,.tools-sheet .search { min-height:46px; font-size:15px; }
.tools-sheet .search { margin:6px 0; font-size:16px; }
.tools-sheet .children { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:6px; margin:6px 0; border:0; padding:0; }
.tools-sheet .children button { background:#112136; color:#e2e8f0; align-items:flex-start; padding:10px; gap:6px; font-size:14px; }
.tools-sheet .children .active { color:#5eead4; background:#123333; }
.children small { display:block; margin-top:4px; font-size:12px; line-height:1.4; color:#94a3b8; }
.logout { margin-top:8px; color:#fda4af; }
.homescreen { color:#94a3b8; font-size:13px; line-height:1.7; }
.homescreen summary { min-height:44px; display:flex; align-items:center; cursor:pointer; color:#5eead4; padding-left:10px; }
button:focus-visible,summary:focus-visible,.search:focus-within { outline:2px solid #5eead4; outline-offset:1px; }
</style>
