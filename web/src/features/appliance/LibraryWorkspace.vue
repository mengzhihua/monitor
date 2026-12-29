<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { applianceApi, type LibraryItem } from '../../api/appliance/client'
import type { DesktopFiles } from '../workspace/contracts'
import AppIcon from '../../components/AppIcon.vue'

const props = defineProps<{ kind: 'photo' | 'media'; desktopFiles?: DesktopFiles; visible?: boolean }>()
defineEmits<{ close: [] }>()
const items = ref<LibraryItem[]>([])
const error = ref('')
const preview = ref('')
const previewKind = ref('')
const chosen = ref('')
const player = ref<HTMLMediaElement>()
let request: AbortController | undefined
let content: AbortController | undefined
const thumbs = ref<Record<string, string>>({})

function clearPreview() {
  content?.abort()
  if (preview.value) URL.revokeObjectURL(preview.value)
  preview.value = previewKind.value = chosen.value = ''
}
function clearThumbs() {
  for (const url of Object.values(thumbs.value)) URL.revokeObjectURL(url)
  thumbs.value = {}
}
async function refresh() {
  request?.abort()
  const next = request = new AbortController()
  error.value = ''
  try {
    const data = await applianceApi.library(props.kind, next.signal)
    if (next.signal.aborted) return
    clearThumbs()
    items.value = data.items
    if (props.kind === 'photo') await loadThumbs(next.signal)
  } catch (reason) {
    if (!next.signal.aborted) error.value = reason instanceof Error ? reason.message : '无法读取媒体库'
  }
}
async function loadThumbs(signal: AbortSignal) {
  for (const item of items.value.slice(0, 48)) {
    if (signal.aborted) return
    if (thumbs.value[item.path]) continue
    try {
      const blob = await applianceApi.libraryThumb(item.path, signal)
      if (!signal.aborted) thumbs.value[item.path] = URL.createObjectURL(blob)
    } catch { /* Keep the filename card when a thumbnail cannot be decoded. */ }
  }
}
async function open(item: LibraryItem) {
  clearPreview()
  const next = content = new AbortController()
  error.value = ''
  try {
    const blob = await applianceApi.libraryContent(item.path, next.signal)
    if (next.signal.aborted) return
    preview.value = URL.createObjectURL(blob)
    previewKind.value = item.kind
    chosen.value = item.path
  } catch (reason) {
    if (!next.signal.aborted) error.value = reason instanceof Error ? reason.message : '无法打开文件'
  }
}
watch(() => !props.desktopFiles || props.visible, visible => {
  if (!visible) {
    request?.abort()
    content?.abort()
    player.value?.pause()
  } else if (!items.value.length) void refresh()
  else if (props.kind === 'photo') {
    request = new AbortController()
    void loadThumbs(request.signal)
  }
}, { immediate: true })
onBeforeUnmount(() => { request?.abort(); clearPreview(); clearThumbs() })
</script>

<template>
  <section class="appliance" :aria-label="kind === 'photo' ? '照片' : '影音'">
    <header>
      <h2><AppIcon :name="kind === 'photo' ? 'photos' : 'media'" :size="22" />{{ kind === 'photo' ? '照片' : '影音' }}</h2>
      <p>{{ kind === 'photo' ? '浏览文件根目录中的图片。' : '浏览并播放文件根目录中的音频和视频。' }}</p>
    </header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="!items.length" class="empty">当前没有可显示的文件。</p>
    <div v-else class="grid">
      <button v-for="item in items" :key="item.path" class="card" @click="open(item)">
        <img v-if="thumbs[item.path]" :src="thumbs[item.path]" :alt="item.name + ' 缩略图'" />
        <b>{{ item.name }}</b>
        <span>{{ item.path }}</span>
      </button>
    </div>
    <div v-if="preview" class="preview">
      <p>{{ chosen }}</p>
      <button v-if="desktopFiles" :disabled="!desktopFiles.available" @click="desktopFiles.open(chosen, true)">定位文件</button>
      <button @click="clearPreview">关闭预览</button>
      <img v-if="previewKind === 'photo'" :src="preview" alt="照片预览" />
      <audio ref="player" v-else-if="previewKind === 'audio'" :src="preview" controls />
      <video ref="player" v-else :src="preview" controls />
    </div>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,.card span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
.grid { display:grid; grid-template-columns:repeat(auto-fill,minmax(160px,1fr)); gap:10px; margin-top:12px; }
.card { text-align:left; }
.card img { width:100%; height:96px; object-fit:cover; border-radius:6px; margin-bottom:8px; display:block; }
.preview { margin-top:16px; } img,video { max-width:100%; max-height:60vh; } audio { width:100%; }
.error { color:#fca5a5; }
</style>
