<script setup lang="ts">
import { computed } from 'vue'
import type { HistoryUsage } from '../../api/monitoring/types'
import { bytes } from '../../size'

const props = defineProps<{ history: HistoryUsage }>()
const saved = computed(() => props.history.persistence)
const raw = computed(() => props.history.tiers.find(t => t.tier === 0))
const total = computed(() => {
  const sizes = [...props.history.tiers.map(t => t.bytes), saved.value.checkpoint_bytes, saved.value.wal_bytes]
  return sizes.every(n => n != null && Number.isFinite(n) && n >= 0)
    ? sizes.reduce<number>((sum, n) => sum + n!, 0) : undefined
})

function duration(seconds: number) {
  for (const [unit, name] of [[86400, '天'], [3600, '小时'], [60, '分钟']] as const) {
    if (seconds % unit === 0) return (seconds / unit) + ' ' + name
  }
  return seconds + ' 秒'
}
</script>

<template>
  <section class="history-store" aria-label="监控历史占用">
    <div class="summary">
      <h3>监控历史</h3>
      <strong>{{ bytes(total) }}</strong>
    </div>
    <div class="tiers">
      <div v-for="t in history.tiers" :key="t.tier">
        <span>{{ t.tier === 0 ? '原始数据块' : duration(t.update_every) + '汇总' }}</span>
        <b>{{ bytes(t.bytes) }}</b>
        <small>{{ t.blocks ?? '—' }} 块<template v-if="t.retention != null"> · {{ t.retention > 0 ? '保留 ' + duration(t.retention) : '不限时长' }}</template></small>
      </div>
    </div>
    <div v-if="raw?.retention_bytes && raw.bytes != null" class="budget">
      <span>原始数据块预算</span><span>{{ bytes(raw.bytes) }} / {{ bytes(raw.retention_bytes) }}</span>
      <progress aria-label="原始数据块预算使用量" :max="raw.retention_bytes" :value="raw.bytes" />
    </div>
    <dl>
      <div><dt>检查点</dt><dd>{{ saved.checkpoint_bytes === 0 ? '尚未生成' : bytes(saved.checkpoint_bytes) }}</dd></div>
      <div><dt>预写日志</dt><dd>{{ bytes(saved.wal_bytes) }}</dd></div>
    </dl>
    <p v-if="saved.error" class="error" role="alert">保存失败，请检查磁盘容量和数据目录权限。</p>
    <p v-if="saved.checkpoints_written != null && saved.checkpoints_skipped != null">
      本次启动后写入 {{ saved.checkpoints_written }} 次检查点，数据未变时跳过 {{ saved.checkpoints_skipped }} 次。
    </p>
    <p>合计按数据块、检查点和预写日志的文件大小计算。预算只适用于原始数据块。</p>
  </section>
</template>

<style scoped>
.history-store { padding:16px; border-radius:12px; background:#0d1e2b; border:1px solid #244253; font-variant-numeric:tabular-nums; }
.summary,.budget,dl,dl div { display:flex; flex-wrap:wrap; align-items:center; justify-content:space-between; gap:6px 14px; }
.history-store .summary h3,dd,dl,p { margin:0; }
.summary strong { font-size:21px; color:#5eead4; }
.tiers { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(152px,100%),1fr)); gap:8px; margin:14px 0; }
.tiers div { background:#132938; padding:12px; border-radius:8px; }
.tiers b { display:block; margin:5px 0; font-size:17px; color:#f1f5f9; }
span,dl { font-size:13px; }
small,p { color:#a4b9cc; font-size:12px; line-height:1.6; }
progress { width:100%; height:8px; accent-color:#2dd4bf; }
dl { border-top:1px solid #244253; margin:14px 0 10px; padding-top:12px; }
dt { color:#a4b9cc; }
.error { color:#fca5a5; }
@media (max-width:560px) {
  .history-store { padding:12px; }
  .tiers { grid-template-columns:1fr; gap:6px; }
  .tiers div { display:grid; grid-template-columns:minmax(0,1fr) auto; align-items:center; padding:8px 10px; }
  .tiers b { grid-column:2; grid-row:1/3; font-size:15px; }
}
</style>
