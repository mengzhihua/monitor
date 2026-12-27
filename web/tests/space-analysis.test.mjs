import assert from 'node:assert/strict'
import { test } from 'node:test'
import { blankFilter, filterParams, ranked, reportCSV } from '../src/features/files/analysis.ts'

test('file size bounds round inwards and local date ranges include the full end day', () => {
  const day = '2026-03-08'
  const f = { ...blankFilter(), min: '0.1', max: '0.2', from: day, to: day, extension: ' .tar.gz ' }
  assert.deepEqual(filterParams(f), {
    min_size: '104858', max_size: '209715', since: String(new Date(2026, 2, 8).getTime() / 1000),
    until: String(new Date(2026, 2, 9).getTime() / 1000), extension: '.tar.gz',
  })
  assert.deepEqual(filterParams({ ...blankFilter(), max: '0' }), { max_size: '0' })
  for (const invalid of [{ from: 'bad' }, { from: '2026-03-09' }, { min: '3' }, { max: '-1' },
    { min: '1e100' }, { extension: 'a/b' }, { extension: '.' }]) {
    assert.throws(() => filterParams({ ...f, ...invalid }))
  }
})

test('rankings keep deterministic ties and export only the current partial snapshot as spreadsheet text', () => {
  const file = (path, size, modified) => ({ path, size, modified, kind: 'video' })
  const report = {
    at: 1772950000, visited: 24, skipped: 3, limit: 'time', total: { count: 3, size: 8 }, direct: { count: 3, size: 8 },
    top: 2, kinds: { video: { count: 3, size: 8 } }, folders: [],
    files: [file('c', 4, 2), file('b', 2, 3), file(' =1,"x"\n', 2, 1)],
  }
  const paths = rank => ranked(report, rank).map(f => f.path)
  assert.deepEqual(paths('size'), ['c', report.files[2].path])
  assert.deepEqual(paths('oldest'), [report.files[2].path, 'c'])
  assert.deepEqual(paths('newest'), ['b', 'c'])
  const csv = reportCSV(report, '@machine', '/', 'video')
  assert.ok(csv.startsWith('\uFEFF'))
  assert.ok(csv.includes('"\'@machine"'))
  assert.ok(csv.includes('"\' =1,""x""\n"'))
  assert.match(csv, /部分结果，.*时间上限.*跳过 3 项/)
  assert.equal(csv.split('"大文件"').length, 3)
})

test('duplicate groups export bounded paths, safe CSV cells and incomplete coverage', () => {
  const report = {
    at: 1700000000, visited: 13300, skipped: 0, total: { count: 13300, size: 50000 }, direct: { count: 0, size: 0 },
    top: 20, kinds: {}, folders: [], files: [],
    duplicates: { checked: 200, links: 3, overflow: 3300, over_budget: 7, unreadable: 1, timed_out: 5, count: 1, extra: 9,
      groups: [{ count: 4, extra: 9, files: [{ path: '=bad.csv', size: 3, modified: 1700000000, kind: 'document' }] }] },
  }
  const csv = reportCSV(report, 'host', '/', '')
  assert.match(csv, /部分结果，3300 个文件超出查重条目上限，7 个文件超出查重读取预算，1 个文件已变化或无法核对，5 个文件查重超时/)
  assert.ok(csv.includes('"重复组 1","\'=bad.csv"'))
  assert.ok(csv.includes('共 4 个文件，列出 1 个'))
})
