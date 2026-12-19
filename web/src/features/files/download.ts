import { Zip, ZipPassThrough } from 'fflate'
import { chunkSize, maxTransfer } from './transferLimits.ts'

export type HostChunk = { data: string; revision: string; size: number }
export type HostRead = {
  signal: AbortSignal
  readChunk: (offset: number, revision: string) => Promise<HostChunk>
}
export type DownloadFile = { name: string; size: number; modified: number }

type Cursor = { offset: number; revision: string; size: number }
const start = { offset: 0, revision: '', size: 0 }

function percent(offset: number, size: number) {
  return offset === size ? 100 : Math.min(99, Math.round(100 * offset / size))
}

// Downloads and explicit comparisons must both reject mixed or incomplete revisions.
async function* chunks({ signal, readChunk }: HostRead, cursor: Cursor = start) {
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
    if (part.data.length > Math.ceil(chunkSize / 3) * 4) throw Error('文件块长度异常，请重试')
    let binary: string
    try { binary = atob(part.data) } catch { throw Error('文件数据无效，请重试') }
    if (binary.length !== Math.min(chunkSize, size - offset)) throw Error('文件块长度异常，请重试')
    const chunk = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) chunk[i] = binary.charCodeAt(i)
    yield { chunk, offset, revision, size }
    offset += chunk.length
  } while (offset < size)
}

export async function compareHostFile(file: File, read: HostRead & { progress: (percent: number) => void }) {
  for await (const { chunk, offset, size } of chunks(read)) {
    if (file.size !== size) return false
    const local = new Uint8Array(await file.slice(offset, offset + chunk.length).arrayBuffer())
    read.signal.throwIfAborted()
    if (local.length !== chunk.length || !chunk.every((byte, i) => byte === local[i])) return false
    read.progress(percent(offset + chunk.length, size))
  }
  return true
}

const overBudget = '打包下载的文件总大小不能超过 128 MiB，请分批选择'

export function downloadSize(files: readonly DownloadFile[]) {
  let size = 0
  const names = new Set<string>()
  for (const file of files) {
    // Entries come from the remote directory listing. Only allow flat members.
    if (typeof file.name !== 'string' || !file.name || file.name === '.' || file.name === '..' || /[\\/:]/.test(file.name) ||
      file.name.includes('\0') || names.has(file.name)) throw Error('文件名无效或重复，请重新读取目录')
    names.add(file.name)
    if (!Number.isSafeInteger(file.size) || file.size < 0) throw Error('文件大小无效，请重新读取目录')
    size += file.size
    if (size > maxTransfer) throw Error(files.length === 1 ? '单个文件上限为 128 MiB' : overBudget)
  }
  if (!files.length) throw Error('请选择文件')
  return size
}

// One checkpoint for the entire selection. ZipPassThrough computes the ZIP CRC
// as each verified block arrives. We never need a second buffer of file bodies.
export class HostDownload {
  private readonly files: readonly DownloadFile[]
  private readonly parts: Blob[] = []
  private readonly zip?: Zip
  private member?: ZipPassThrough
  private cursor: Cursor = start
  private completedBytes = 0
  private index = 0
  private total: number

  constructor(files: readonly DownloadFile[]) {
    this.files = files
    this.total = downloadSize(files)
    if (files.length > 1) {
      this.zip = new Zip((error, data) => {
        if (error) throw Error('生成 ZIP 失败，请重新下载')
        this.parts.push(new Blob([data]))
      })
    }
  }

  get received() { return this.completedBytes + this.cursor.offset }
  get size() { return this.total }
  get file() { return this.files[this.index]! }
  get ordinal() { return this.index + 1 }
  get progress() { return this.total ? Math.min(99, percent(this.received, this.total)) : 0 }

  async collect(signal: AbortSignal, read: (name: string, offset: number, revision: string) => Promise<HostChunk>, update: () => void) {
    while (this.index < this.files.length) {
      const file = this.file
      signal.throwIfAborted()
      update()
      const readChunk = (offset: number, revision: string) => read(file.name, offset, revision)
      for await (const { chunk, offset, revision, size } of chunks({ signal, readChunk }, this.cursor)) {
        signal.throwIfAborted()
        if (offset === 0) {
          // A file can grow between listing the folder and its first read.
          this.total += size - file.size
          if (this.total > maxTransfer) throw Error(overBudget)
          if (this.zip) {
            this.member = new ZipPassThrough(file.name)
            const date = new Date(file.modified * 1000)
            if (date.getFullYear() >= 1980 && date.getFullYear() <= 2099) this.member.mtime = date
            this.zip.add(this.member)
          }
        }
        const next = offset + chunk.length
        if (this.member) this.member.push(chunk, next === size)
        else this.parts.push(new Blob([chunk]))
        this.cursor = { offset: next, revision, size }
        update()
      }
      this.completedBytes += this.cursor.size
      this.cursor = start
      this.member = undefined
      this.index++
    }
    signal.throwIfAborted()
    this.zip?.end()
    return new Blob(this.parts, { type: this.zip ? 'application/zip' : 'application/octet-stream' })
  }
}
