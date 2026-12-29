<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import AppIcon from '../../components/AppIcon.vue'
import TransferDetails from './TransferDetails.vue'
import { bytes } from '../../size'
import type { NodeInfo } from '../../api/hub/types'
import { activeTransfer, displayPath, findHost, hostLabel, percent, stateLabel, type HostTransfer } from './transfers'

const props = defineProps<{ jobs: HostTransfer[]; error: string; pending: string; nodes: NodeInfo[]; blocked: boolean }>()
const emit = defineEmits<{
  update: [action?: string, id?: string]
  locate: [node: NodeInfo, path: string[], name?: string]
  files: []
}>()
const tabs = ['全部', '进行中', '待处理', '已完成'] as const
const filter = ref<typeof tabs[number]>('全部')
const confirming = ref('')
const working = computed(() => !!props.pending && props.pending !== 'transfers')
const active = computed(() => props.jobs.filter(activeTransfer))
const grouped = computed(() => ({
  全部: props.jobs, 进行中: active.value,
  待处理: props.jobs.filter(j => !activeTransfer(j) && j.state !== 'done'),
  已完成: props.jobs.filter(j => j.state === 'done'),
}))
const visible = computed(() => grouped.value[filter.value])
const canLocate = (id: string) => {
  const node = findHost(props.nodes, id)
  return !!node && node.status !== 'offline' && !props.blocked
}
function locate(job: HostTransfer, source: boolean, override?: string) {
  const id = source ? job.from : job.to
  const node = findHost(props.nodes, id)
  if (!node || !canLocate(id)) return
  const file = override ?? (source ? job.first : job.completed ? job.output : undefined)
  const path = file ? file.split('/') : job.directory === '.' ? [] : job.directory.split('/')
  const name = file ? path.pop() : undefined
  emit('locate', node, path, name)
}
function confirm(action: string, id?: string) {
  confirming.value = ''
  if (!id || action === 'transfer-resume') filter.value = '全部'
  emit('update', action, id)
}
watch(filter, () => { confirming.value = '' })
const displayTime = (date: number) => new Date(date * 1000).toLocaleString('zh-CN', { hour12: false })
</script>

<template>
  <section class="transfers" aria-label="传输任务">
    <div class="container">
      <header>
        <div>
          <h3>跨主机复制</h3>
          <p>关闭网页后仍会复制。Hub 重启后，已保存的未完成任务需手动继续。</p>
        </div>
        <div class="actions">
          <button :disabled="!!pending" @click="emit('update')"><AppIcon name="refresh" :size="15" />刷新</button>
          <button :disabled="working || jobs.length === active.length" @click="confirming = 'clear'">清除记录</button>
        </div>
      </header>
      <div v-if="confirming === 'clear'" class="confirm">
        <span>清除所有非运行记录，包括待恢复、失败和已取消的任务。清除后不能再继续复制，已写入的文件会保留。</span>
        <div class="actions"><button @click="confirming = ''">返回</button><button class="danger" @click="confirm('transfer-clear')">确认清除</button></div>
      </div>
      <div class="tabs" role="group" aria-label="任务筛选">
        <button v-for="tab in tabs" :key="tab" :aria-pressed="filter === tab" @click="filter = tab">
          {{ tab }}<b>{{ grouped[tab].length }}</b>
        </button>
      </div>
      <p v-if="error" role="alert">{{ error }}</p>
      <div v-if="!jobs.length && !error" class="empty">
        <div class="illustration"><AppIcon name="server" :size="34" /><AppIcon name="rsync" :size="22" /><AppIcon name="server" :size="34" /></div>
        <h4>{{ pending ? '正在读取任务…' : '还没有跨主机复制任务' }}</h4>
        <p>在「我的电脑」里选中文件或文件夹并复制，进入另一台主机的目标目录，点「跨主机粘贴」。</p>
        <button class="primary" @click="emit('files')">打开文件管理</button>
      </div>
      <p v-else-if="jobs.length && !visible.length" class="empty">当前分类没有任务</p>
      <article v-for="job in visible" :key="job.id" :data-state="job.state">
        <div class="headline">
          <span class="symbol"><AppIcon name="rsync" :size="22" /></span>
          <div class="name">
            <h4 :title="job.first">{{ job.first.split('/').at(-1) }}{{ job.selected > 1 ? ' 等 ' + job.selected + ' 项' : '' }}</h4>
            <small>{{ displayTime(job.created) }} · {{ job.conflict === 'skip' ? '跳过同名项' : '保留两者' }}</small>
          </div>
          <span class="state">{{ stateLabel(job) }}</span>
        </div>
        <div class="route">
          <div><span>来源</span><strong>{{ hostLabel(nodes, job.from) }}</strong><code>{{ displayPath(job.first) }}</code></div>
          <div><span>目标</span><strong>{{ hostLabel(nodes, job.to) }}</strong><code>{{ displayPath(job.output || job.directory) }}</code></div>
        </div>
        <TransferDetails v-if="job.selected > 1" :job="job" :can-locate="canLocate(job.to)" @locate="locate(job, false, $event)" />
        <div v-if="job.total" class="progress">
          <progress :value="percent(job)" max="100" :aria-label="'传输进度 ' + job.first" />
          <span>{{ percent(job) }}%</span>
        </div>
        <p v-if="job.temporary" class="notice">当前进度无法持久保存，Hub 重启后请核对目标目录。</p>
        <p v-if="job.state === 'paused'" class="notice">Hub 已重启。核对两端路径后继续，已完成的项目会保留，未完成的文件从头复制。</p>
        <p v-if="job.current" class="current">{{ activeTransfer(job) ? '当前' : '中断于' }} {{ job.current }}</p>
        <p v-if="job.error" role="alert">{{ job.error }}</p>
        <footer>
          <p class="totals">
            <span v-if="job.total">{{ job.completed }} / {{ job.total }} 项</span>
            <span v-if="job.total">{{ bytes(job.bytes) }} / {{ bytes(job.size) }}</span>
            <span v-if="job.skipped">跳过 {{ job.skipped }} 项</span>
            <span v-if="job.renamed">已改名 {{ job.renamed }} 项</span>
          </p>
          <div class="actions">
            <button :disabled="!canLocate(job.from)" @click="locate(job, true)">查看来源</button>
            <button :disabled="!canLocate(job.to)" @click="locate(job, false)">打开目标目录</button>
            <button v-if="activeTransfer(job)" :disabled="working || job.state === 'canceling'" @click="confirming = job.id">取消任务</button>
            <template v-else>
              <button :disabled="working" @click="confirming = 'remove:' + job.id">移除记录</button>
              <button v-if="job.state !== 'done'" class="primary" :disabled="working" @click="confirm('transfer-resume', job.id)">继续复制</button>
            </template>
          </div>
        </footer>
        <div v-if="confirming === 'remove:' + job.id && !activeTransfer(job)" class="confirm">
          <span>只移除这条记录，保留已复制的文件。移除后无法从此处继续。</span>
          <div class="actions"><button @click="confirming = ''">返回</button><button class="danger" :disabled="working" @click="confirm('transfer-remove', job.id)">确认移除</button></div>
        </div>
        <div v-if="confirming === job.id && activeTransfer(job)" class="confirm">
          <span>已完成的项目会保留，当前文件下次从头复制。</span>
          <div class="actions"><button @click="confirming = ''">返回</button><button class="danger" @click="confirm('transfer-cancel', job.id)">确认取消</button></div>
        </div>
      </article>
    </div>
  </section>
</template>

<style scoped>
.transfers { flex:1; min-height:0; overflow:auto; background:#f2f5f9; color:#20364d; container-type:inline-size; }
.container { max-width:1010px; margin:auto; padding:clamp(12px, 3cqi, 32px); }
header, .actions, .tabs, footer, .headline, .progress, .illustration, .confirm, .totals { display:flex; align-items:center; gap:10px; }
header, footer, .confirm { justify-content:space-between; flex-wrap:wrap; }
header > div:first-child { flex:1 1 310px; }
h3, h4, p { margin:0; }
h3 { font-size:21px; letter-spacing:.02em; }
p, small { color:#576b81; font-size:13px; }
header p { margin-top:5px; }
button { display:inline-flex; align-items:center; justify-content:center; gap:6px; font:inherit; font-size:13px; color:#214467; background:white; padding:7px 12px; border:1px solid #d3dfeb; border-radius:6px; cursor:pointer; white-space:nowrap; }
button:disabled { opacity:.5; cursor:default; }
button:hover:enabled { background:#edf5ff; border-color:#91bbed; color:#135cb7; }
.actions { flex-wrap:wrap; gap:7px; }
.primary { background:#1a65cb; border-color:#1a65cb; color:white; }
.danger { color:#b5291e; border-color:#ecb6ad; }
.tabs { margin:22px 0 14px; border-bottom:1px solid #d9e1eb; overflow:auto; scrollbar-width:none; }
.tabs button { padding:8px 5px 11px; color:#57708a; font-weight:600; border:none; border-radius:0; background:none; }
.tabs [aria-pressed=true] { color:#125cc4; box-shadow:inset 0 -3px; }
.tabs b { padding:1px 6px; font-size:11px; border-radius:20px; background:#e5ebf3; }
.tabs [aria-pressed=true] b { background:#dae9ff; }
.empty { text-align:center; margin:8vh auto; max-width:380px; }
.illustration { justify-content:center; margin-bottom:20px; color:#4382bd; }
.empty p { margin:10px 0 18px; }
article { background:white; border-radius:12px; padding:clamp(14px, 2.4cqi, 22px); margin-top:12px; border:1px solid #dfe7f0; box-shadow:0 2px 4px #1e468405; --accent:#1764c9; --pale:#e7f1ff; overflow-wrap:anywhere; }
[data-state=paused] { --accent:#90530b; --pale:#fff0d1; }
.notice { margin-top:10px; color:#83500f; background:#fff6e4; padding:9px 12px; border-radius:7px; }
[data-state=done] { --accent:#057767; --pale:#def6ee; }
[data-state=failed] { --accent:#b03e1b; --pale:#fff0df; }
[data-state=canceled] { --accent:#566879; --pale:#ebeff3; }
.state, .symbol { background:var(--pale); color:var(--accent); }
.symbol { display:grid; place-items:center; width:42px; height:42px; border-radius:10px; flex:none; }
.name { flex:1; min-width:0; }
h4 { font-size:16px; }
.name h4 { white-space:nowrap; overflow:hidden; text-overflow:ellipsis; }
small { font-size:12px; }
.state { flex:none; font-size:12px; border-radius:20px; padding:4px 10px; font-weight:600; }
.route { margin-top:14px; padding:10px 12px; background:#f5f8fc; border-radius:8px; font-size:13px; }
.route div { display:flex; gap:8px; flex-wrap:wrap; }
.route div + div { margin-top:6px; }
.route span { color:#637991; }
code { font:inherit; color:#46647f; }
.progress { margin-top:12px; font-variant-numeric:tabular-nums; font-size:12px; color:var(--accent); font-weight:600; }
progress { flex:1; width:0; height:6px; appearance:none; border:none; border-radius:6px; overflow:hidden; background:#eaf0f6; accent-color:var(--accent); }
progress::-webkit-progress-bar { background:#eaf0f6; }
progress::-webkit-progress-value { background:var(--accent); }
.current, [role=alert] { margin-top:9px; overflow-wrap:anywhere; }
[role=alert] { color:#a53614; }
footer { margin-top:12px; }
.totals { flex-wrap:wrap; font-variant-numeric:tabular-nums; }
.totals:empty { display:none; }
.confirm { margin-top:12px; padding:12px; background:#fff5dc; border-radius:8px; font-size:13px; color:#6c4b15; }
@container (max-width: 520px) {
  .tabs { justify-content:space-between; gap:2px; }
  .tabs button { padding-inline:1px; gap:3px; font-size:12px; }
  .tabs b { padding:1px 4px; }
  .symbol { display:none; }
  button { padding:7px 9px; }
  .name small { font-size:11px; display:block; white-space:nowrap; overflow:hidden; text-overflow:ellipsis; }
}
</style>
