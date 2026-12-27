<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { bytes } from '../../size'
import type { AnalysisReport } from './analysis'
import { changeCSV, compareSpace, importBaseline, makeBaseline, maxBaselineBytes, type Baseline, type Scope } from './spaceChanges'
import { saveFile } from './useFileDownload'

const props = defineProps<{ report: AnalysisReport; scope: Scope; busy: boolean; blocked: boolean }>()
defineEmits<{ folder: [name: string] }>()
const open = ref(false)
const base = shallowRef<Baseline>()
const current = computed(() => makeBaseline(props.report, props.scope))
const loading = ref(false)
const error = ref('')
const picker = ref<HTMLInputElement>()
const reversed = computed(() => base.value && current.value && base.value.at > current.value.at)
const delta = computed(() => base.value && current.value && current.value !== base.value && !reversed.value
  ? compareSpace(base.value, current.value) : undefined)
const disabled = computed(() => props.busy || loading.value)
const date = (s: number) => new Date(s * 1000).toLocaleString()
const signed = (n: number, size = false) => (n > 0 ? '+' : n < 0 ? '−' : '') + (size ? bytes(Math.abs(n)) : Math.abs(n).toLocaleString())
const tone = (n: number) => n > 0 ? 'up' : n < 0 ? 'down' : ''
watch(() => props.report, () => { error.value = '' })

function pin(value?: Baseline) {
  base.value = value
  error.value = ''
}
function save() {
  if (!base.value) return
  const blob = new Blob([JSON.stringify(base.value)], { type: 'application/json' })
  if (blob.size > maxBaselineBytes) { error.value = '基准超过 64 KiB，请缩小分析范围。'; return }
  saveFile('空间基准-' + base.value.at + '.json', blob)
}
async function load(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  const snapshot = current.value
  if (!file || !snapshot || disabled.value) return
  if (file.size > maxBaselineBytes) { error.value = '请选择不超过 64 KiB 的基准文件。'; return }
  loading.value = true
  try {
    const text = await file.text()
    if (snapshot === current.value && !props.busy) pin(importBaseline(text, snapshot))
  } catch (reason) {
    if (snapshot === current.value) error.value = reason instanceof Error ? reason.message : '读取基准失败'
  } finally { loading.value = false }
}
function exportChanges() {
  if (!base.value || !current.value || !delta.value) return
  saveFile('空间变化-' + current.value.at + '.csv', new Blob([changeCSV(base.value, current.value)], { type: 'text/csv;charset=utf-8' }))
}
</script>

<template>
  <section aria-label="空间变化" class="changes">
    <div class="head">
      <button :aria-expanded="open" class="toggle" @click="open = !open"><span aria-hidden="true">{{ open ? '▾' : '▸' }}</span> 对比空间变化</button>
      <span v-if="base">基准 · {{ date(base.at) }}</span>
      <b v-if="delta" :class="tone(delta.summary.size)">净变化 {{ signed(delta.summary.size, true) }}</b>
      <span v-else-if="!current">统计不完整，暂不对比</span>
      <span v-else-if="reversed">基准晚于当前报告，请核对主机时间</span>
      <span v-else-if="base">再次分析此目录即可对比</span>
      <span v-else>查看两次分析之间的占用变化</span>
    </div>
    <div v-if="open" class="body">
      <div class="actions">
        <button v-if="!base" :disabled="disabled || !current" @click="pin(current)">设为基准</button>
        <button v-if="!base" :disabled="disabled || !current" @click="picker?.click()">导入基准</button>
        <button v-if="base" :disabled="disabled" @click="save">保存基准文件</button>
        <button v-if="delta" :disabled="disabled" @click="exportChanges">导出变化 CSV</button>
        <button v-if="base" :disabled="disabled" @click="pin()">清除基准</button>
        <input ref="picker" hidden type="file" aria-label="选择空间基准" accept=".json,application/json" @change="load">
      </div>
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-if="!current">请缩小范围或处理跳过的条目，再重新分析。不会将缺失统计当作零。</p>
      <template v-if="delta">
        <p role="status">{{ delta.summary.count ? '文件数变化 ' + signed(delta.summary.count) : '文件数不变' }}，逻辑大小从 {{ bytes(delta.summary.before) }} 变为 {{ bytes(delta.summary.after) }}。下列维度分别统计，不能相加。</p>
        <p v-if="delta.limited" class="warning">目录榜单仅列前 20 项，未上榜且无法确定大小的目录不参与明细对比。总量包含全部匹配文件。</p>
        <p v-if="delta.missingHeld" class="warning">缺少一侧的保留数据，本次未对比该部分。</p>
        <ul v-if="delta.rows.length" aria-label="占用变化明细">
          <li v-for="row in delta.rows" :key="row.category + '/' + row.name">
            <span>{{ row.category }}</span>
            <button v-if="row.folder" class="folder" :disabled="disabled || blocked" :aria-label="'打开变化目录 ' + row.name"
              @click="$emit('folder', row.name)"><bdi>{{ row.name }}</bdi> ↗</button>
            <bdi v-else>{{ row.name }}</bdi>
            <span class="values">{{ bytes(row.before) }} → {{ bytes(row.after) }}</span>
            <span class="counts">{{ row.count == null ? '' : row.count ? signed(row.count) + ' 个文件' : '文件数不变' }}</span>
            <strong :class="tone(row.size)" :title="row.size + ' B'">{{ signed(row.size, true) }}</strong>
          </li>
        </ul>
        <p v-else>可对比的统计项没有变化。</p>
      </template>
      <p>基准只保留在此窗口。切换主机、目录或筛选条件后会清除。要跨天对比，请先保存基准文件。文件含站点、主机、目录、筛选条件及汇总，导入只在浏览器内处理。</p>
    </div>
  </section>
</template>

<style scoped>
.changes { background:white; border:1px solid #dce5f1; border-radius:12px; margin-bottom:12px; font-size:13px; color:#526c87; font-variant-numeric:tabular-nums; }
.head, .actions { display:flex; flex-wrap:wrap; align-items:center; gap:6px 14px; }
.head { padding:7px 14px; }
.head button.toggle { padding-inline:0; border-color:transparent; font-weight:600; color:#215ba6; }
.head b { margin-left:auto; }
.body { padding:2px 14px 10px; }
.actions { gap:6px; }
p { margin:8px 0; line-height:1.6; }
.warning, [role=alert] { color:#885010; background:#fff6df; border-radius:6px; padding:6px; }
ul { max-height:288px; overflow:auto; margin:0; padding:0; }
li { padding:9px 4px; display:grid; grid-template-columns:62px minmax(0,1fr) auto 110px 105px; align-items:center; gap:6px; border-top:1px solid #e9eef5; }
bdi { white-space:pre-wrap; color:#173a5d; font-weight:600; }
.changes button.folder { justify-content:flex-start; justify-self:start; text-align:left; padding:3px 0; border-color:transparent; }
.folder bdi { color:#195bb4; text-decoration:underline; text-underline-offset:3px; min-width:0; }
.counts, strong { text-align:right; }
.up { color:#a44810; }
.down { color:#067355; }
@container (max-width:700px) {
  .head { gap:4px 10px; }
  .head b { margin-left:0; }
  ul { max-height:none; overflow:visible; }
  li { grid-template-columns:minmax(0,1fr) auto; gap:4px; }
  li > bdi, li > button { grid-area:2/1/3/3; }
  strong { grid-area:1/2; }
  .counts { grid-area:3/2; }
  .values, .counts { font-size:12px; }
}
</style>
