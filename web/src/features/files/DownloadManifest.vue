<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import AppIcon from '../../components/AppIcon.vue'
import type { DownloadStatus } from './useFileDownload'

const props = defineProps<{
  task: DownloadStatus
  location: string
  amount: string
  away: boolean
  busy: boolean
}>()
defineEmits<{ toggle: []; locate: [] }>()

const dialog = ref<HTMLDialogElement>()
const visible = ref(false)
function showCurrent() {
  if (dialog.value?.open) dialog.value.querySelector('[aria-current]')?.scrollIntoView({ block: 'nearest' })
}
watch(() => props.task.ordinal, showCurrent, { flush: 'post' })
async function open() {
  visible.value = true
  await nextTick()
  dialog.value?.showModal()
  showCurrent()
}
defineExpose({ open })
</script>

<template>
  <dialog ref="dialog" aria-label="下载清单" @cancel.stop @close="visible = false">
    <template v-if="visible">
      <header>
        <h3><AppIcon name="download" />下载清单</h3>
        <button aria-label="关闭下载清单" @click="dialog?.close()"><AppIcon name="close" /></button>
      </header>
      <section>
        <div class="location" :title="location"><AppIcon name="files" :size="16" />{{ location }}</div>
        <div class="summary">
          <strong>{{ task.source.files.length > 1 ? 'ZIP · ' : '' }}{{ task.ordinal }}/{{ task.source.files.length }} 个文件</strong>
          <span>{{ amount }} · {{ task.percent }}%</span>
        </div>
        <progress max="100" :value="task.percent" aria-label="下载进度" />
        <p v-if="task.reason" role="status">{{ task.reason }}</p>
      </section>
      <ol tabindex="0" aria-label="任务文件">
        <li v-for="(file, i) in task.source.files" :key="file.name"
          :aria-current="i + 1 === task.ordinal ? 'step' : undefined">
          <span class="filename">{{ file.name }}</span>
          <span v-if="i + 1 < task.ordinal" class="complete"><AppIcon name="check" :size="14" />已接收</span>
          <span v-else-if="i + 1 === task.ordinal">{{ task.state === 'running' ? '下载中' : task.reason ? '已中断' : '已暂停' }}</span>
          <span v-else>等待中</span>
        </li>
      </ol>
      <footer>
        <button v-if="away" :disabled="busy" @click="dialog?.close(); $emit('locate')">返回来源</button>
        <button class="primary" @click="$emit('toggle')">
          <AppIcon :name="task.state === 'running' ? 'pause' : 'play'" :size="15" />
          {{ task.state === 'running' ? '暂停下载' : '继续下载' }}
        </button>
      </footer>
    </template>
  </dialog>
</template>

<style scoped>
dialog {
  width: min(500px, calc(100vw - 24px));
  max-width: none;
  max-height: calc(100dvh - 24px);
  padding: 0;
  border: 1px solid #d5e0ed;
  border-radius: 14px;
  box-shadow: 0 14px 52px #10264d38;
  background: #fff;
  color: #293c58;
  font: inherit;
}
dialog[open] { display: flex; flex-direction: column; }
dialog::backdrop { background: #0c20394d; }
header, footer, .summary, li, h3, button, .location, .complete {
  display: flex;
  align-items: center;
  gap: 8px;
}
header, footer, li { flex: none; padding: 10px 18px; }
header, li, .summary { justify-content: space-between; }
h3 { margin: 0; font-size: 16px; }
h3 svg { color: #2266cd; }
button {
  cursor: pointer;
  padding: 7px 10px;
  border: 1px solid #c9d7eb;
  background: #fff;
  color: #1d57ad;
  border-radius: 7px;
  font: inherit;
}
button:disabled { opacity: .5; }
button:hover:not(:disabled) { background: #eef4ff; }
header button { padding: 6px; color: #52627b; border-color: transparent; }
section { padding: 0 18px 14px; }
.location { max-height: 15dvh; overflow: auto; font-size: 13px; color: #506683; overflow-wrap: anywhere; }
.summary { flex-wrap: wrap; margin: 12px 0 6px; font-size: 13px; font-variant-numeric: tabular-nums; }
progress { display: block; width: 100%; height: 8px; accent-color: #2266cd; }
p { color: #85501a; margin: 8px 0 0; font-size: 13px; overflow-wrap: anywhere; }
ol { list-style: none; padding: 0; margin: 0; max-height: 42dvh; overflow: auto; border-block: 1px solid #e1e8f2; }
li + li { border-top: 1px solid #edf1f6; }
li[aria-current] { background: #edf4ff; color: #1c53a9; font-weight: 600; }
li span:last-child { flex: none; font-size: 12px; }
li:not([aria-current]) span:last-child { color: #64758b; }
li:not([aria-current]) .complete { color: #127455; gap: 4px; }
.filename { overflow-wrap: anywhere; }
footer { justify-content: flex-end; padding-block: 13px; }
.primary { background: #2266cd; color: #fff; border-color: #2266cd; }
.primary:hover:not(:disabled) { background: #1a54ac; }
</style>
