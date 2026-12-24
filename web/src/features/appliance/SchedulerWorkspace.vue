<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type SchedulerJob, type SchedulerSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<SchedulerSnapshot | null>(null)
const name = ref('')
const interval = ref(60)
const kind = ref<'function' | 'command'>('function')
const action = ref('')
const error = ref('')
const busy = ref(false)

async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.jobs() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取任务计划' }
}
async function create() {
  busy.value = true
  error.value = ''
  try {
    await applianceApi.saveJob({ name: name.value.trim(), interval: interval.value, enabled: true, action: { kind: kind.value, name: action.value } })
    name.value = ''
    await refresh()
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : '无法保存任务'
  } finally { busy.value = false }
}
async function run(job: SchedulerJob) {
  busy.value = true
  try { await applianceApi.runJob(job.id); await refresh() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '任务执行失败' }
  finally { busy.value = false }
}
async function remove(job: SchedulerJob) {
  busy.value = true
  try { await applianceApi.deleteJob(job.id); await refresh() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法删除任务' }
  finally { busy.value = false }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="任务计划">
    <header><h2><AppIcon name="scheduler" :size="22" />任务计划</h2><p>到期后只运行已注册的插件函数，或配置中的命令白名单。</p></header>
    <form class="toolbar" @submit.prevent="create">
      <label>名称<input v-model="name" required /></label>
      <label>间隔（秒）<input v-model.number="interval" type="number" min="1" max="86400" required /></label>
      <label>动作类型
        <select v-model="kind"><option value="function">插件函数</option><option value="command">白名单命令</option></select>
      </label>
      <label>动作
        <select v-model="action" required>
          <option disabled value="">请选择</option>
          <option v-for="item in (kind === 'function' ? snap?.functions : snap?.commands) || []" :key="item" :value="item">{{ item }}</option>
        </select>
      </label>
      <button :disabled="busy || !name.trim() || !action">添加任务</button>
    </form>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap && !snap.jobs.length" class="empty">还没有计划任务。</p>
    <ul v-else-if="snap">
      <li v-for="job in snap.jobs" :key="job.id">
        <div><b>{{ job.name }}</b><span>{{ job.action.kind }} · {{ job.action.name }} · 每 {{ job.interval }} 秒</span><span v-if="job.last_error" class="error">{{ job.last_error }}</span></div>
        <div class="actions"><button :disabled="busy" @click="run(job)">立即运行</button><button :disabled="busy" @click="remove(job)">删除</button></div>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
.toolbar,li,.actions { display:flex; gap:10px; align-items:flex-end; flex-wrap:wrap; } label { display:flex; flex-direction:column; gap:6px; font-size:12px; min-width:min(160px,100%); }
input,select,button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; } button { cursor:pointer; } button:disabled { opacity:.45; }
ul { list-style:none; padding:0; display:grid; gap:10px; } li { justify-content:space-between; border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
