import { chunkSize, maxTransfer } from './upload'

export type HostChunk = { data: string; revision: string; size: number }
export type HostRead = {
  signal: AbortSignal
  readChunk: (offset: number, revision: string) => Promise<HostChunk>
  progress: (percent: number) => void
}

type Cursor = { offset: number; revision: string; size: number }
const start = { offset: 0, revision: '', size: 0 }

function percent(offset: number, size: number) {
  return offset === size ? 100 : Math.min(99, Math.round(100 * offset / size))
}

// Downloads and explicit comparisons must both reject mixed or incomplete revisions.
async function* chunks({ signal, readChunk, progress }: HostRead, cursor: Cursor = start) {
  let { offset, revision, size } = cursor
  do {
    signal.throwIfAborted()
    const part = await readChunk(offset, revision)
    signal.throwIfAborted()
    if (!part || !Number.isSafeInteger(part.size) || part.size < 0 || part.size > maxTransfer ||
      typeof part.revision !== 'string' || !part.revision || typeof part.data !== 'string') {
      throw Error('文件数据无效，请重试')
    }
    if (revision && (revision !== part.revision || size !== part.size)) throw Error('文件已变化，请重试')
    size = part.size
    revision = part.revision
    let binary: string
    try { binary = atob(part.data) } catch { throw Error('文件数据无效，请重试') }
    if (binary.length !== Math.min(chunkSize, size - offset)) throw Error('文件块长度异常，请重试')
    const chunk = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) chunk[i] = binary.charCodeAt(i)
    yield { chunk, offset, revision, size }
    signal.throwIfAborted()
    offset += chunk.length
    progress(percent(offset, size))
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

// One in-memory checkpoint per open explorer. Never persist host bytes or publish
// a partial file. A retry must present the original revision on its first request.
export class HostDownload {
  private cursor: Cursor = start
  private parts: Blob[] = []

  get received() { return this.cursor.offset }
  get size() { return this.cursor.size }
  get progress() { return this.received ? percent(this.received, this.size) : 0 }

  async save(name: string, read: HostRead) {
    for await (const { chunk, offset, revision, size } of chunks(read, this.cursor)) {
      read.signal.throwIfAborted()
      this.parts.push(new Blob([chunk]))
      this.cursor = { offset: offset + chunk.length, revision, size }
    }
    read.signal.throwIfAborted()
    const url = URL.createObjectURL(new Blob(this.parts))
    const a = document.createElement('a')
    a.href = url
    a.download = name
    try { a.click() } finally { setTimeout(() => URL.revokeObjectURL(url), 1000) }
  }
}
