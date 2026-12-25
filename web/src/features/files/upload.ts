import { auth } from '../../api/auth'
import { send } from '../../api/transport'
import { chunkSize, maxTransfer } from './transferLimits'

// Each host has a single staging slot. Keep it reserved through cancellation,
// including when the user reopens the file manager while a reply is in flight.
const pending = new Map<string, Promise<void>>()

function encodeChunk(data: Uint8Array) {
  let binary = ''
  for (let i = 0; i < data.length; i += 8192) binary += String.fromCharCode(...data.subarray(i, i + 8192))
  return btoa(binary)
}

export async function uploadHostFile(node: string, path: string, file: File, signal: AbortSignal, progress: (percent: number) => void, overwrite = false) {
  if (file.size > maxTransfer) throw new Error('单个文件上限为 128 MiB')
  const token = auth.token
  const endpoint = (action: string) => '/api/v1/files/' + action + '?node=' + encodeURIComponent(node)
  const previous = pending.get(node)
  const task = transfer()
  pending.set(node, task)
  try {
    await task
  } finally {
    if (pending.get(node) === task) pending.delete(node)
  }

  function call<T>(action: string, args: Record<string, string> = {}) {
    if (auth.token !== token) throw new Error('账号已切换，上传已停止')
    return send<T>('POST', endpoint(action), { ...args, path })
  }

  async function transfer() {
    if (previous) await previous.catch(() => {})
    signal.throwIfAborted()
    let id = ''
    let receipt = ''
    try {
      // Let each issued write return its acknowledgement before releasing the
      // slot. Aborting the start request could discard the only cancellation ID.
      if (file.size > chunkSize) {
        const started = await call<string | { id: string; receipt: string }>('upload-start', {
          size: String(file.size), cleanup_receipt: '1', ...(overwrite ? { overwrite: '1' } : {}),
        })
        if (typeof started === 'string') id = started
        else { id = started.id; receipt = started.receipt }
      }
      for (let offset = 0; offset < file.size || offset === 0; offset += chunkSize) {
        signal.throwIfAborted()
        const chunk = await file.slice(offset, offset + chunkSize).arrayBuffer()
        signal.throwIfAborted()
        const data = encodeChunk(new Uint8Array(chunk))
        if (id) await call('upload-chunk', { id, offset: String(offset), data })
        else await call('upload', { data, ...(overwrite ? { overwrite: '1' } : {}) })
        // A staged upload is not complete until upload-finish acknowledges it.
        if (!signal.aborted) progress(id ? Math.min(99, Math.round(100 * (offset + chunk.byteLength) / file.size)) : 100)
      }
      if (id) {
        signal.throwIfAborted()
        await call('upload-finish', { id })
        if (!signal.aborted) progress(100)
      }
    } catch (error) {
      if (id) {
        try {
          // The staging receipt belongs to the account that started the transfer.
          // A late start acknowledgement may arrive after a different account signs in.
          await send('POST', endpoint('upload-cancel'), { path, id, receipt }, undefined, 60_000, token)
        } catch (cleanupError) {
          // A failed finish can already have released the slot. Preserve the
          // original write error unless cleanup itself prevented a requested stop.
          if (error === signal.reason) throw cleanupError
        }
      }
      throw error
    }
  }
}
