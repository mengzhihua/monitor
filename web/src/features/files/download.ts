import { chunkSize, maxTransfer } from './upload'

export type HostChunk = { data: string; revision: string; size: number }
export type HostRead = {
  signal: AbortSignal
  readChunk: (offset: number, revision: string) => Promise<HostChunk>
  progress: (percent: number) => void
}

// Downloads and explicit comparisons must both reject mixed or incomplete revisions.
async function* chunks({ signal, readChunk, progress }: HostRead) {
  let offset = 0
  let revision = ''
  let size = 0
  do {
    signal.throwIfAborted()
    const part = await readChunk(offset, revision)
    signal.throwIfAborted()
    if (!Number.isSafeInteger(part.size) || part.size < 0 || part.size > maxTransfer || typeof part.revision !== 'string' || !part.revision) {
      throw Error('文件数据无效，请重试')
    }
    if (revision && (revision !== part.revision || size !== part.size)) throw Error('文件已变化，请重试')
    size = part.size
    revision = part.revision
    const chunk = Uint8Array.from(atob(part.data), c => c.charCodeAt(0))
    if (chunk.length !== Math.min(chunkSize, size - offset)) throw Error('文件块长度异常，请重试')
    yield { chunk, offset, size }
    signal.throwIfAborted()
    offset += chunk.length
    progress(size ? Math.round(100 * offset / size) : 100)
  } while (offset < size)
}

export async function compareHostFile(file: File, read: HostRead) {
  for await (const { chunk, offset, size } of chunks(read)) {
    if (file.size !== size) return false
    const local = new Uint8Array(await file.slice(offset, offset + chunk.length).arrayBuffer())
    read.signal.throwIfAborted()
    if (local.length !== chunk.length || !chunk.every((byte, i) => byte === local[i])) return false
  }
  return true
}

export async function downloadHostFile(name: string, read: HostRead) {
  const parts: ArrayBuffer[] = []
  for await (const { chunk } of chunks(read)) parts.push(chunk.buffer)
  read.signal.throwIfAborted()
  const url = URL.createObjectURL(new Blob(parts))
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
