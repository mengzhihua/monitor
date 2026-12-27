import assert from 'node:assert/strict'
import { test } from 'node:test'
import { changeCSV, compareSpace, importBaseline, makeBaseline, maxBaselineBytes } from '../src/features/files/spaceChanges.ts'

const scope = { origin: 'https://example.test', local: false, id: 'agent', hostname: '@nas', path: '.', filters: {} }
const folder = (name, size, count = 1) => ({ name, count, size })
const report = (folders, rest = {}) => {
  const count = folders.reduce((n, f) => n + f.count, 0)
  const size = folders.reduce((n, f) => n + f.size, 0)
  return { at: 1700000000, total: { count, size }, direct: { count: 0, size: 0 },
    kinds: { image: { count, size } }, folder_count: folders.length, folders: folders.slice(0, 20),
    files: [{ path: 'private.png' }], skipped: 0, ...rest }
}

test('baseline carries aggregates only and requires the exact scope and sane totals', () => {
  const r = report([folder('photos', 0)], { duplicates: { timed_out: 1, groups: [{ files: ['private2'] }] } })
  const b = makeBaseline(r, scope)
  const text = JSON.stringify(b)
  assert.ok(!text.includes('private'))
  assert.deepEqual(importBaseline(text, b), b)
  for (const changes of [{ origin: 'https://other.test' }, { local: true }, { id: 'another' }, { hostname: 'else' },
    { path: 'other' }, { filters: { query: 'photos' } }]) {
    assert.throws(() => importBaseline(text, { ...b, scope: { ...scope, ...changes } }), /不一致/)
  }
  assert.throws(() => importBaseline(text, { ...b, at: b.at - 1 }), /晚于/)
  for (const value of [null, [{}], { format: 'v2' }, { ...b, at: -1 }, { ...b, at: 1e20 },
    { ...b, kinds: [] }, { ...b, kinds: { unknown: b.total } }, { ...b, total: { count: 1, size: 20 } },
    { ...b, folders: [folder('../x', 0)] }, { ...b, folders: [folder('x', -1)] }, { ...b, retained: {} }]) {
    assert.throws(() => importBaseline(JSON.stringify(value), b), /无效/)
  }
  assert.throws(() => importBaseline(' '.repeat(maxBaselineBytes) + text, b))
  assert.throws(() => importBaseline('{bad', b))
  assert.equal(makeBaseline({ ...r, skipped: 1 }, scope), undefined)
  assert.equal(makeBaseline({ ...r, limit: 'time' }, scope), undefined)
  assert.equal(makeBaseline(report([folder('x', 1), folder('x', 3)]), scope), undefined)
})

test('reduced active storage and increased trash remain separate, with signed CSV and escaped names', () => {
  const a = makeBaseline(report([folder('=1', 50), folder('new', 6)], { retained: { trash: 3, versions: 7, backups: 9 } }), scope)
  const b = makeBaseline(report([folder('new', 6, 2), folder('newer', 4)], { retained: { trash: 60, versions: 4, backups: 9 } }), scope)
  const result = compareSpace(a, b)
  assert.equal(result.summary.size, -46)
  assert.equal(result.summary.count, 1)
  assert.deepEqual(result.rows.map(r => [r.name, r.size]), [['=1', -50], ['newer', 4], ['new', 0], ['图片', -46], ['回收站', 57], ['历史版本', -3]])
  const csv = changeCSV(a, b)
  assert.ok(csv.startsWith('\uFEFF'))
  assert.ok(csv.includes('"\'@nas"'))
  assert.ok(csv.includes('"\'=1",50,0,-50,-1'))
  assert.ok(!csv.includes('private.png'))
  assert.equal(compareSpace(a, a).rows.length, 0)
  assert.equal(compareSpace(a, { ...b, retained: undefined }).missingHeld, true)
})

test('falling outside a top list is not a deletion and newly ranked folders are not all growth', () => {
  const folders = Array.from({ length: 21 }, (_, i) => folder(String(i), 40 - i))
  const a = makeBaseline(report(folders), scope)
  const b = makeBaseline(report([folder('20', 70), ...folders.slice(0, 20)]), scope)
  const result = compareSpace(a, b)
  assert.equal(result.limited, true)
  assert.equal(result.summary.size, 50)
  assert.deepEqual(result.rows.map(r => r.name), ['图片'])
  assert.match(changeCSV(a, b), /未上榜/)
})
