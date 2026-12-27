<script setup lang="ts">
import { bytes } from '../../size'
import type { DuplicateReport, Sample } from './analysis'

defineProps<{ result: DuplicateReport; disabled: boolean }>()
defineEmits<{ locate: [file: Sample] }>()
</script>

<template>
  <section aria-label="重复文件" class="duplicates">
    <header>
      <h3>重复文件 <span>{{ result.count }} 组</span></h3>
      <strong v-if="result.count" :title="result.extra + ' B'">重复逻辑大小 {{ bytes(result.extra) }}</strong>
    </header>
    <p role="status">已核对 {{ result.checked }} 个文件<span v-if="result.links">，跳过 {{ result.links }} 条指向同一文件的硬链接</span>。
      <template v-if="!result.count">本次核对范围内未发现重复文件。</template>
      <template v-else>每组扣除一份后统计，实际可释放空间可能不同。请先确认用途，再到原目录处理。</template>
    </p>
    <p v-if="result.count > result.groups.length">按重复逻辑大小列出前 {{ result.groups.length }} 组。可缩小目录或筛选范围后再查。</p>
    <details v-for="(group, i) in result.groups" :key="group.files[0]!.path" :open="i === 0">
      <summary>第 {{ i + 1 }} 组 · {{ group.count }} 个文件 · 每个 {{ bytes(group.files[0]!.size) }}
        <b>重复 {{ bytes(group.extra) }}</b>
      </summary>
      <div class="file" v-for="f in group.files" :key="f.path">
        <div><bdi>/{{ f.path }}</bdi><time :datetime="new Date(f.modified * 1000).toISOString()">修改于 {{ new Date(f.modified * 1000).toLocaleString() }}</time></div>
        <button :disabled="disabled" :aria-label="'定位重复文件 ' + f.path" @click="$emit('locate', f)">定位</button>
      </div>
      <p v-if="group.files.length < group.count">仅列出 {{ group.files.length }} 个路径，另有 {{ group.count - group.files.length }} 个文件。</p>
    </details>
  </section>
</template>

<style scoped>
.duplicates { margin-bottom:14px; padding:14px 18px; background:white; border:1px solid #d4e1f3; border-radius:12px; font-size:13px; font-variant-numeric:tabular-nums; }
header, .file { display:flex; justify-content:space-between; align-items:center; gap:8px; }
header { flex-wrap:wrap; }
h3 { margin:0; font-size:16px; }
span, strong, summary b { color:#225db3; }
h3 span { margin-left:6px; background:#eaf2ff; border-radius:6px; padding:3px 6px; font-size:13px; }
p, time { line-height:1.6; color:#536c88; font-size:12px; }
p { margin:8px 0; }
summary { border-top:1px solid #e1ebf7; padding:12px 0; cursor:pointer; line-height:1.6; }
summary b { display:inline-block; margin-left:6px; }
.file { padding:8px 10px; background:#f5f8fd; border-bottom:2px solid white; }
.file div { min-width:0; }
bdi { white-space:pre-wrap; overflow-wrap:anywhere; }
time { display:block; }
.file button { flex:none; color:#195bb4; }
</style>
