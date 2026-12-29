<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import AppIcon from '../../components/AppIcon.vue'
import TransferDestination from './TransferDestination.vue'
import type { NodeInfo } from '../../api/hub/types'
import { fileMessage } from './fileErrors'
import { displayPath, findHost, transferRequest, type HostTransfer, type CopySelection } from './transfers'

const props = defineProps<{ draft: CopySelection; nodes: NodeInfo[] }>()
const emit = defineEmits<{ close: []; submitted: [job: HostTransfer] }>()
const dialog = ref<HTMLDialogElement>()
const from = computed(() => findHost(props.nodes, props.draft.from))
const initialHost = props.draft.directory === undefined ? props.draft.to : undefined
const target = ref(props.draft.directory === undefined ? undefined : props.draft.to)
const directory = ref(props.draft.directory ?? '.')
const choosing = ref(target.value === undefined)
const to = computed(() => target.value === undefined ? undefined : findHost(props.nodes, target.value))
function choose(host: string, path: string) {
  target.value = host
  directory.value = path
  choosing.value = false
  error.value = ''
}
function back() {
  if (pending.value) return
  if (choosing.value && target.value !== undefined) choosing.value = false
  else emit('close')
}
const conflict = ref<'rename' | 'skip'>('rename')
const pending = ref(false)
const error = ref('')
const unavailable = computed(() => !from.value || !to.value || from.value.status === 'offline' || to.value.status === 'offline')
const request = new AbortController()
// getRandomValues also works for a desktop explicitly opted into HTTP.
const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, '0')).join('')
onMounted(() => dialog.value?.showModal())
onBeforeUnmount(() => { request.abort(); dialog.value?.close() })
async function submit() {
  if (pending.value || choosing.value || unavailable.value) return
  pending.value = true
  error.value = ''
  try {
    const job = await transferRequest<HostTransfer>('transfer-start', { id, ...props.draft, to: target.value, directory: directory.value, conflict: conflict.value }, request.signal)
    if (!request.signal.aborted) emit('submitted', job)
  } catch (e) {
    if (!request.signal.aborted) error.value = fileMessage(e)
  } finally { pending.value = false }
}
</script>

<template>
  <dialog ref="dialog" aria-label="跨主机复制" @cancel.stop.prevent="back">
    <TransferDestination v-if="choosing" :initial="initialHost" :nodes="nodes" :from="draft.from" @choose="choose" @back="back" />
    <form v-else @submit.prevent="submit">
      <h3><AppIcon name="rsync" :size="22" />跨主机复制</h3>
      <section>
        <div class="endpoint"><span>从</span><strong>{{ from?.hostname || draft.from || '本机' }}</strong></div>
        <p v-if="draft.paths.length === 1">{{ displayPath(draft.paths[0]!) }}</p>
        <details v-else>
          <summary>已选择 {{ draft.paths.length }} 项</summary>
          <ul><li v-for="path in draft.paths" :key="path">{{ displayPath(path) }}</li></ul>
        </details>
        <div class="endpoint target"><span>到</span><strong>{{ to?.hostname || target || '本机' }}</strong>
          <button type="button" :disabled="pending" @click="choosing = true">更换目标</button>
        </div>
        <p>{{ displayPath(directory) }}</p>
      </section>
      <fieldset :disabled="pending">
        <legend>目标有同名文件或文件夹时</legend>
        <label><input v-model="conflict" type="radio" value="rename" />保留两者，给副本加上 (2) 等序号</label>
        <label><input v-model="conflict" type="radio" value="skip" />跳过同名项，文件夹整项跳过</label>
      </fieldset>
      <p class="note">由 Hub 在后台复制，保留源文件。单个文件最多 128 MiB，每次最多选择 100 项，含子目录共 2048 项、1 GiB。</p>
      <p v-if="unavailable" role="alert">来源或目标主机离线或不可见，请刷新主机列表。</p>
      <p v-else-if="error" role="alert">{{ error }}</p>
      <footer>
        <button type="button" :disabled="pending" @click="emit('close')">取消</button>
        <button class="primary" :disabled="pending || unavailable">{{ pending ? '正在提交…' : '开始复制' }}</button>
      </footer>
    </form>
  </dialog>
</template>

<style scoped>
dialog { width:min(450px, calc(100% - 24px)); max-height:94dvh; padding:0; border:0; border-radius:14px; color:#203448; box-shadow:0 20px 80px #0b23364d; }
dialog::backdrop { background:#0e253863; }
form { padding:clamp(14px, 4vw, 24px); display:grid; gap:16px; overflow-wrap:anywhere; }
h3, p { margin:0; }
h3, label, .endpoint, footer { display:flex; align-items:center; gap:9px; }
h3 { font-size:18px; }
h3 svg { color:#097983; }
form > section { background:#f2f6fa; border:1px solid #e3ebf2; padding:14px; border-radius:9px; min-width:0; }
.endpoint span { border-radius:5px; padding:2px 6px; background:#dce7f9; color:#2558a6; font-size:12px; flex:none; }
.target { margin-top:12px; padding-top:12px; border-top:1px solid #dce4ee; }
.target button { margin-left:auto; padding:3px 7px; font-size:12px; color:#145bb5; flex:none; }
.target span { color:#006b63; background:#d5efeb; }
form section p, details { margin:4px 0 0 34px; color:#476079; font-size:13px; }
summary, label { cursor:pointer; }
ul { max-height:15vh; overflow:auto; padding:0 0 0 15px; }
fieldset { padding:0; margin:0; border:none; min-inline-size:0; }
legend { padding:0; font-weight:600; }
label { margin-top:9px; }
input { margin:0; accent-color:#226cd9; }
.note { color:#52667c; font-size:13px; }
[role="alert"] { color:#ac311d; }
footer { justify-content:flex-end; }
button { font:inherit; color:inherit; cursor:pointer; border-radius:6px; border:1px solid #cfdae6; background:white; padding:7px 16px; }
.primary { color:white; background:#1964cd; border-color:#1964cd; }
button:disabled { cursor:default; opacity:.55; }
button:hover:enabled { filter:brightness(.94); }
</style>
