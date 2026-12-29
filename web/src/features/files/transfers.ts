import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import type { NodeInfo } from '../../api/hub/types'
import { ApiError, send } from '../../api/transport'
import { fileMessage } from './fileErrors'

export interface TransferDraft {
  from: string
  to: string
  paths: string[]
  directory: string
}
const states = {
  queued: '排队中', checking: '正在检查', copying: '正在复制', canceling: '正在取消',
  paused: '待恢复', done: '已完成', failed: '复制失败', canceled: '已取消',
}
export type CopySelection = Pick<TransferDraft, 'from' | 'paths'> & Partial<Pick<TransferDraft, 'to' | 'directory'>>
export interface HostTransfer extends Omit<TransferDraft, 'paths'> {
  id: string
  temporary?: boolean
  state: keyof typeof states
  created: number
  first: string
  selected: number
  current?: string
  output?: string
  conflict: 'rename' | 'skip'
  total: number
  completed: number
  size: number
  bytes: number
  skipped: number
  renamed: number
  error?: string
}
export const hostID = (node: NodeInfo) => node.local ? '' : node.id
export const findHost = (nodes: NodeInfo[], id: string) => nodes.find(n => hostID(n) === id)
export const hostLabel = (nodes: NodeInfo[], id: string) => findHost(nodes, id)?.hostname || id || '本机'
export const displayPath = (path: string) => path === '.' ? '/' : '/' + path
export const activeTransfer = (job: HostTransfer) => ['queued', 'checking', 'copying', 'canceling'].includes(job.state)
export const stateLabel = (job: HostTransfer) => job.state === 'done' && job.skipped === job.selected ? '全部跳过' : states[job.state]
export function percent(job: HostTransfer) {
  if (job.state === 'done') return 100
  const fraction = job.size ? job.bytes / job.size : job.total ? job.completed / job.total : 0
  return Math.min(99, Math.floor(fraction * 100))
}
export function transferRequest<T>(action: string, payload: unknown, signal: AbortSignal) {
  return send<T>('POST', '/api/v1/files/' + action, payload, signal, 15000)
}

// Fetch once on entry to recover work from a reload. Only poll while jobs
// are active and the document is visible. No transfer data is cached in the browser.
export function useHostTransfers(ready: () => boolean, opened: () => boolean) {
  const jobs = shallowRef<HostTransfer[]>([])
  const pending = ref('')
  const error = ref('')
  const active = computed(() => jobs.value.filter(activeTransfer))
  const badge = computed(() => {
    const [first] = active.value
    if (!first) return jobs.value.some(j => j.state === 'failed' || j.state === 'paused') ? '!' : ''
    return active.value.length === 1 && first.state === 'copying' ? percent(first) + '%' : String(active.value.length)
  })
  let timer: number | undefined
  let request: AbortController | undefined

  function reset() {
    clearTimeout(timer)
    request?.abort()
    request = undefined
    pending.value = error.value = ''
    jobs.value = []
  }

  async function update(action = 'transfers', id?: string) {
    if (!ready() || pending.value && pending.value !== 'transfers') return
    if (action === 'transfers' && (document.hidden || request)) return
    clearTimeout(timer)
    request?.abort()
    const current = request = new AbortController()
    pending.value = action
    try {
      const result = await transferRequest<HostTransfer[]>(action, id ? { id } : {}, current.signal)
      if (current.signal.aborted) return
      jobs.value = result
      error.value = ''
    } catch (e) {
      if (current.signal.aborted) return
      if (e instanceof ApiError && (e.status === 401 || e.status === 403)) jobs.value = []
      error.value = fileMessage(e)
    } finally {
      if (!current.signal.aborted) {
        request = undefined
        pending.value = ''
        if (active.value.length && !document.hidden) timer = window.setTimeout(refresh, error.value ? 5000 : 1100)
      }
    }
  }
  function refresh() { void update() }
  function submitted(job: HostTransfer) {
    // A list response started before this submission cannot invalidate it.
    request?.abort()
    request = undefined
    pending.value = error.value = ''
    jobs.value = [job, ...jobs.value.filter(j => j.id !== job.id)]
    refresh()
  }
  function visibility() {
    clearTimeout(timer)
    if (!document.hidden && (opened() || active.value.length)) refresh()
  }
  watch(ready, ok => { reset(); if (ok) refresh() })
  watch(opened, open => { if (open) refresh() })
  onMounted(() => { document.addEventListener('visibilitychange', visibility); refresh() })
  onBeforeUnmount(() => { document.removeEventListener('visibilitychange', visibility); reset() })
  return { jobs, pending, error, badge, reset, update, submitted }
}
