<script setup lang="ts">
import { computed, ref } from 'vue'
import { bytes } from '../../size'
import AppIcon from '../../components/AppIcon.vue'
import { breakdown, groups, ranked, rankings, type AnalysisReport, type Rank, type Sample } from './analysis'

const props = defineProps<{ report: AnalysisReport; disabled: boolean; blocked: boolean }>()
defineEmits<{ folder: [name: string]; locate: [file: Sample] }>()
const rank = ref<Rank>('size')
const files = computed(() => ranked(props.report, rank.value))
const kinds = computed(() => breakdown(props.report))
function percent(value: number) {
  return props.report.total.size ? value / props.report.total.size * 100 : 0
}
const wheel = computed(() => {
  if (!props.report.total.size) return '#edf2f8'
  let end = 0
  return 'conic-gradient(' + kinds.value.map(k => {
    const start = end
    end += percent(k.size)
    return k.color + ' ' + start + '% ' + end + '%'
  }).join(',') + ')'
})
const more = computed(() => {
  const r = props.report
  return r.folders.reduce((n, f) => n - f.size, r.total.size - r.direct.size)
})
function split(file: Sample) {
  const at = file.path.lastIndexOf('/')
  return { name: file.path.slice(at + 1), parent: '/' + file.path.slice(0, at + 1) }
}
</script>

<template>
  <div v-if="report.total.count" class="report">
    <section aria-label="文件类型分布">
      <h3>文件类型</h3>
      <div class="wheel" :style="{ background: wheel }">
        <div><strong :title="report.total.size + ' B'">{{ bytes(report.total.size) }}</strong>
          <span>{{ report.total.count.toLocaleString() }} 个文件</span></div>
      </div>
      <div v-for="k in kinds" :key="k.kind" class="legend">
        <i :style="{ background: k.color }" />{{ k.title }}<small>{{ k.count.toLocaleString() }} 个</small>
        <b>{{ bytes(k.size) }}</b><span>{{ percent(k.size).toFixed(1) }}%</span>
      </div>
    </section>
    <section aria-label="子目录占用">
      <h3>目录占用 <small>{{ report.folder_count }} 个子目录</small></h3>
      <div class="folders">
        <button v-for="f in report.folders" :key="f.name" :aria-label="'分析子目录 ' + f.name" class="folder"
          :disabled="disabled" @click="$emit('folder', f.name)">
          <AppIcon name="files" :size="19" /><b>{{ f.name }}</b><small>{{ f.count.toLocaleString() }} 个文件</small>
          <strong>{{ bytes(f.size) }}</strong>
          <span class="track"><i :style="{ width: percent(f.size) + '%' }" /></span>
        </button>
      </div>
      <div v-if="report.folder_count > report.folders.length" class="foot">其余 {{ report.folder_count - report.folders.length }} 个子目录 <b>{{ bytes(more) }}</b></div>
      <div class="foot">本层文件 · {{ report.direct.count.toLocaleString() }} 个 <b>{{ bytes(report.direct.size) }}</b></div>
      <p v-if="!report.folder_count">匹配的文件均在当前目录中。</p>
    </section>
    <section class="ranking" aria-label="文件榜单">
      <div class="tabs" role="group" aria-label="榜单排序">
        <button v-for="(label, id) in rankings" :key="id" :aria-pressed="rank === id" @click="rank = id">{{ label }}</button>
      </div>
      <div v-for="f in files" :key="f.path" class="entry">
        <div class="filename"><b>{{ split(f).name }}</b><small>{{ split(f).parent }}</small></div>
        <span class="type"><i :style="{ background: groups[f.kind].color }" />{{ groups[f.kind].title }}</span>
        <strong :title="f.size + ' B'">{{ bytes(f.size) }}</strong>
        <time :datetime="new Date(f.modified * 1000).toISOString()">{{ new Date(f.modified * 1000).toLocaleString() }}</time>
        <button :aria-label="'定位 ' + f.path" :disabled="disabled || blocked" @click="$emit('locate', f)">定位</button>
      </div>
    </section>
  </div>
  <div v-else class="no-files" role="status">没有符合条件的普通文件。可更换目录或调整筛选条件。</div>
</template>

<style scoped>
.report { display:grid; grid-template-columns:minmax(270px,.85fr) minmax(0,1.45fr); gap:14px; font-variant-numeric:tabular-nums; }
section, .no-files { min-width:0; background:white; border:1px solid #e0e8f2; border-radius:13px; padding:clamp(12px,1.7cqw,22px); box-shadow:0 2px 5px #22497906; }
h3 { display:flex; justify-content:space-between; align-items:center; margin:0 0 12px; font-size:16px; }
small, time, p, .legend span, .wheel span { color:#5b7189; font-size:12px; font-weight:400; }
.wheel, .wheel div { display:grid; place-content:center; text-align:center; aspect-ratio:1; border-radius:50%; }
.wheel { width:155px; margin:18px auto; }
.wheel div { width:122px; background:white; gap:4px; }
.wheel strong { font-size:19px; }
.legend { display:grid; grid-template-columns:10px auto 1fr auto 48px; gap:6px; align-items:center; padding:5px 0; font-size:13px; }
.legend span { text-align:right; }
.legend i, .type i { display:inline-block; width:9px; height:9px; border-radius:3px; }
.folders { max-height:334px; overflow:auto; }
.report button.folder { display:grid; grid-template-columns:20px minmax(0,1fr) auto auto; width:100%; gap:6px 9px; padding:10px 6px; text-align:left; font-size:13px; border-color:transparent; }
.folder svg { color:#3376d6; }
.track { grid-column:2/-1; height:6px; background:#ebf0f7; border-radius:6px; overflow:hidden; }
.track i { display:block; background:#5085df; height:100%; border-radius:inherit; }
.foot { display:flex; justify-content:space-between; margin:10px 0 0; padding:12px 6px 0; border-top:1px solid #ebf0f7; font-size:13px; }
.ranking { grid-column:1/-1; }
.tabs { display:flex; gap:3px; margin-bottom:8px; }
.tabs button { color:#4b607b; border-color:transparent; }
.tabs button[aria-pressed=true] { color:#154eae; background:#e7f0ff; font-weight:600; }
.entry { display:grid; align-items:center; gap:8px 18px; padding:10px 0; border-top:1px solid #e7edf5; grid-template-columns:minmax(0,1fr) 55px 78px 155px auto; font-size:13px; }
.filename, .filename small { display:block; }
.filename b, .folder b { white-space:pre-wrap; }
.entry button { color:#195bb4; }
.type i { margin-right:6px; }
@container (max-width:710px) {
  .report { grid-template-columns:minmax(0,1fr); }
  .entry { grid-template-columns:minmax(0,1fr) auto; gap:5px; }
  .entry button { grid-area:1/2; }
  .entry strong { grid-area:2/2; text-align:right; }
  .type { display:none; }
  .tabs button { padding:6px; flex:1; font-size:13px; }
  .report button.folder { grid-template-columns:18px 1fr auto; }
  .folder small { grid-area:2/2; }
  .folder strong { grid-area:1/3/3; }
}
</style>
