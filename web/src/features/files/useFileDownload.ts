import { computed, shallowRef, watch } from 'vue'
import { auth } from '../../api/auth'
import type { NodeInfo } from '../../api/hub/types'
import { HostDownload, type DownloadFile, type HostChunk } from './download'
import { downloadInterruption, fileMessage } from './fileErrors'

export type DownloadSource = {
  node: NodeInfo
  path: string[]
  files: DownloadFile[]
}
export type DownloadStatus = {
  source: DownloadSource
  state: 'running' | 'paused' | 'failed'
  reason: string
  name: string
  ordinal: number
  received: number
  size: number
  percent: number
}
type DownloadHooks = {
  read: (node: NodeInfo, args: Record<string, string>, signal: AbortSignal) => Promise<HostChunk>
  foreground: (node: NodeInfo) => boolean
  connected: (node: NodeInfo) => void
  sent: (count: number) => void
}

export function saveFile(name: string, file: Blob) {
  const url = URL.createObjectURL(file)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  try { link.click() } finally { setTimeout(() => URL.revokeObjectURL(url), 1000) }
}

// This task belongs to the file window, not to a listing or its selection.
// Keep only the display snapshot reactive. File contents never go into storage.
export function useFileDownload({ read, foreground, connected, sent }: DownloadHooks) {
  const status = shallowRef<DownloadStatus>()
  const running = computed(() => status.value?.state === 'running')
  let checkpoint: HostDownload | undefined
  let request: AbortController | undefined
  let inFlight: Promise<HostChunk> | undefined
  const paused = new DOMException('Paused', 'AbortError')

  function cancel() {
    request?.abort()
    request = undefined
    checkpoint = undefined
    inFlight = undefined
    status.value = undefined
  }

  // The host allows a single file operation at a time. Give foreground actions
  // priority between blocks, without delaying work on a different host.
  function waitForIdle(node: NodeInfo, signal: AbortSignal) {
    return new Promise<void>(resolve => {
      const stop = watch(() => foreground(node), busy => { if (!busy) done() })
      function done() {
        signal.removeEventListener('abort', done)
        stop()
        resolve()
      }
      signal.addEventListener('abort', done, { once: true })
    })
  }
  function pendingRead(node: NodeInfo) {
    if (status.value?.source.node.id === node.id) return inFlight
  }

  async function run(source: DownloadSource, download: HostDownload) {
    const controller = new AbortController()
    const { signal } = controller
    request = controller
    checkpoint = download
    const update = () => {
      status.value = {
        state: 'running', source, reason: '', name: download.file.name, ordinal: download.ordinal,
        received: download.received, size: download.size, percent: download.progress,
      }
    }
    try {
      let first = true
      const file = await download.collect(signal, async (name, offset, revision) => {
        const { node, path } = source
        while (!signal.aborted && foreground(node)) await waitForIdle(node, signal)
        // Reconcile same-window session changes even if no storage event fired.
        void auth.token
        signal.throwIfAborted()
        const block = read(node, { path: [...path, name].join('/'), offset: String(offset), revision }, signal)
        inFlight = block
        try {
          const part = await block
          if (first && !signal.aborted) connected(node)
          first = false
          return part
        } finally {
          if (inFlight === block) inFlight = undefined
          void auth.token
        }
      }, update)
      void auth.token
      signal.throwIfAborted()
      const filename = source.files.length === 1 ? source.files[0]!.name : '下载-' + source.files.length + '个文件.zip'
      saveFile(filename, file)
      cancel()
      sent(source.files.length)
    } catch (error) {
      if (controller !== request || !status.value) return
      request = undefined
      const reason = downloadInterruption(error)
      if (signal.reason === paused || reason) {
        status.value = { ...status.value, state: 'paused', reason: reason ?? '' }
      } else {
        checkpoint = undefined
        status.value = { ...status.value, state: 'failed', reason: fileMessage(error) }
      }
    }
  }

  function start(source: DownloadSource) {
    if (running.value) return
    void run(source, new HostDownload(source.files))
  }
  function resume(restart = false) {
    void auth.token
    if (!status.value || running.value) return
    const { source } = status.value
    if (restart || !checkpoint) start(source)
    else void run(source, checkpoint)
  }
  return { status, running, start, resume, pause: () => request?.abort(paused), cancel, pendingRead }
}
