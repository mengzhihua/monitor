import assert from 'node:assert/strict'
import { test } from 'node:test'
import { unzipSync } from 'fflate'
import { downloadSize, HostDownload } from '../src/features/files/download.ts'
import { chunkSize, maxTransfer } from '../src/features/files/transferLimits.ts'

const file = (name, size, modified = 0) => ({ name, size, modified })
const block = (data, size = data.length, revision = 'r1') => ({ size, revision, data: data.toString('base64') })
const signal = new AbortController().signal
const noop = () => {}

test('a download only accepts unique, flat file names and enforces the shared byte limit before reading', () => {
  assert.throws(() => downloadSize([]), /请选择文件/)
  for (const name of ['', '.', '..', '/root', '../x', 'x/y', 'x\\y', 'a:b', 'x\0y', 'repeated']) {
    assert.throws(() => new HostDownload([file('repeated', 0), file(name, 1)]), /文件名/)
  }
  for (const bad of [-1, 0.5, NaN, Infinity]) assert.throws(() => downloadSize([file('x', bad)]), /大小/)
  assert.equal(downloadSize([file('a', maxTransfer - 1), file('b', 1)]), maxTransfer)
  assert.throws(() => downloadSize([file('a', maxTransfer), file('b', 1)]), /打包下载.*128 MiB/)
  assert.throws(() => downloadSize([file('a', maxTransfer + 1)]), /单个文件.*128 MiB/)
})

test('growth after listing cannot bypass the total ZIP budget', async () => {
  const job = new HostDownload([file('growing', 0), file('full', maxTransfer)])
  let calls = 0
  await assert.rejects(job.collect(signal, async () => {
    calls++
    return block(Buffer.from('x'))
  }, noop), /打包下载.*128 MiB/)
  assert.equal(calls, 1)
  assert.equal(job.received, 0)
})

test('empty members and modification dates outside the ZIP range are portable', async () => {
  const files = [file('空.txt', 0), file('late', 0, 50e9), file('normal', 0, 1_700_000_000)]
  const job = new HostDownload(files)
  const archive = await job.collect(signal, async () => block(Buffer.alloc(0)), () => assert.equal(job.progress, 0))
  assert.equal(archive.type, 'application/zip')
  const decoded = unzipSync(new Uint8Array(await archive.arrayBuffer()))
  assert.deepEqual(Object.keys(decoded), files.map(entry => entry.name))
  assert.ok(Object.values(decoded).every(entry => entry.length === 0))
})

test('a failure before the next member keeps the preceding ZIP stream and resets the revision', async () => {
  const job = new HostDownload([file('a', 3), file('b', 0)])
  const calls = []
  const read = async (name, offset, revision) => {
    calls.push([name, offset, revision])
    if (calls.length === 2) throw Error('offline')
    return block(Buffer.from(name))
  }
  await assert.rejects(job.collect(signal, read, noop), /offline/)
  assert.equal(job.ordinal, 2)
  assert.equal(job.received, 1)
  assert.equal(job.progress, 99)
  const archive = await job.collect(signal, read, noop)
  assert.equal(job.size, 2)
  const decoded = unzipSync(new Uint8Array(await archive.arrayBuffer()))
  assert.deepEqual(calls, [['a', 0, ''], ['b', 0, ''], ['b', 0, '']])
  assert.deepEqual(Object.keys(decoded), ['a', 'b'])
  assert.equal(Buffer.from(decoded.a).toString(), 'a')
  assert.equal(Buffer.from(decoded.b).toString(), 'b')
})

test('a partial ZIP rejects a replacement, a changed size and a malformed block', async () => {
  const memberSize = chunkSize + 1
  for (const [last, message] of [
    [block(Buffer.from('x'), memberSize, 'r2'), /已变化/],
    [block(Buffer.from('xx'), memberSize + 1), /已变化/],
    [block(Buffer.alloc(0), memberSize), /块长度/],
    [{ data: '!', size: memberSize, revision: 'r1' }, /数据无效/],
  ]) {
    const job = new HostDownload([file('a', 0), file('b', memberSize)])
    await assert.rejects(job.collect(signal, async (name, offset, revision) => {
      if (name === 'a') return block(Buffer.alloc(0))
      if (!offset) return block(Buffer.alloc(chunkSize), memberSize)
      assert.equal(revision, 'r1')
      return last
    }, noop), message)
    assert.equal(job.received, chunkSize)
  }
})

test('aborting a late answer does not append it to the checkpoint', async () => {
  const job = new HostDownload([file('x', 2)])
  const controller = new AbortController()
  await assert.rejects(job.collect(controller.signal, async () => {
    controller.abort()
    return block(Buffer.from('xx'))
  }, noop), { name: 'AbortError' })
  assert.equal(job.received, 0)
  const saved = await job.collect(signal, async () => block(Buffer.from('yy')), noop)
  assert.equal(await saved.text(), 'yy')
})
