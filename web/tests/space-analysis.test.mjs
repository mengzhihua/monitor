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
