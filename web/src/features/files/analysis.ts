import { textCell } from '../../chartExport.ts'

export const groups = {
  image: { title: '图片', color: '#0b95ad' },
  video: { title: '视频', color: '#4375e6' },
  audio: { title: '音频', color: '#a06ad3' },
  document: { title: '文档', color: '#24a47b' },
  archive: { title: '归档', color: '#dc8c27' },
  other: { title: '其他', color: '#8093aa' },
}
export const rankings = { size: '大文件', newest: '最近修改', oldest: '最久未改' }
export type Rank = keyof typeof rankings
type Kind = keyof typeof groups
type Total = { size: number; count: number }
export type Sample = { path: string; kind: Kind; size: number; modified: number }
export type DuplicateReport = {
  checked: number; links: number; overflow: number; unreadable: number; over_budget: number; timed_out: number
  count: number; extra: number; groups: { count: number; extra: number; files: Sample[] }[]
}
export type AnalysisReport = {
  duplicates?: DuplicateReport
  at: number; visited: number; skipped: number; limit?: string
  total: Total; direct: Total; kinds: Partial<Record<Kind, Total>>
  top: number; folder_count: number; folders: (Total & { name: string })[]; files: Sample[]
  root_volume?: { free: number; total: number }
  retained?: { trash: number; versions: number; backups: number }
}
export function blankFilter() {
  return { query: '', extension: '', kind: '' as Kind | '', min: '', max: '', from: '', to: '' }
}
export type Filter = ReturnType<typeof blankFilter>

function midnight(day: string, next: boolean) {
  const d = new Date(day + 'T00:00:00')
  if (next) d.setDate(d.getDate() + 1)
  if (!Number.isFinite(d.getTime())) throw new Error('请选择有效日期')
  return String(Math.floor(d.getTime() / 1000))
}

export function filterParams(f: Filter): Record<string, string> {
  const params: Record<string, string> = {}
  if (f.query.trim()) params.query = f.query.trim()
  if (f.extension.trim()) {
    if (!/^\.?[^./\\][^/\\]*$/.test(f.extension.trim())) throw new Error('请输入有效扩展名，例如 jpg 或 tar.gz')
    params.extension = f.extension.trim()
  }
  if (f.kind) params.kind = f.kind
  for (const k of ['min', 'max'] as const) {
    if (f[k] === '') continue
    const value = Number(f[k]) * 1048576
    if (value < 0 || !Number.isSafeInteger(Math.ceil(value))) throw new Error('请输入有效的文件大小')
    params[k + '_size'] = String(k === 'min' ? Math.ceil(value) : Math.floor(value))
  }
  if (Number(params.min_size) > Number(params.max_size)) throw new Error('最小文件不能大于最大文件')
  if (f.from) params.since = midnight(f.from, false)
  if (f.to) params.until = midnight(f.to, true)
  if (Number(params.since) >= Number(params.until)) throw new Error('开始日期不能晚于结束日期')
  return params
}

export function filterSummary(f: Filter) {
  return [f.query.trim() && '文件名含「' + f.query.trim() + '」', f.extension.trim() && '扩展名 ' + f.extension.trim(),
    f.kind && groups[f.kind].title, f.min !== '' && '≥ ' + f.min + ' MiB', f.max !== '' && '≤ ' + f.max + ' MiB',
    f.from && '自 ' + f.from, f.to && '至 ' + f.to].filter(Boolean).join(' · ')
}

export function ranked(report: AnalysisReport, order: Rank) {
  return [...report.files].sort((a, b) => {
    const diff = order === 'size' ? b.size - a.size : order === 'newest' ? b.modified - a.modified : a.modified - b.modified
    return diff || (a.path < b.path ? -1 : a.path > b.path ? 1 : 0)
  }).slice(0, report.top)
}

export function breakdown(report: AnalysisReport) {
  return (Object.keys(groups) as Kind[]).flatMap(kind => {
    const total = report.kinds[kind]
    return total ? [{ kind, ...groups[kind], ...total }] : []
  }).sort((a, b) => b.size - a.size || b.count - a.count)
}

export function partialNote(report: AnalysisReport) {
  const d = report.duplicates
  return [report.limit === 'time' ? '到达时间上限' : report.limit ? '到达条目上限' : '',
    report.skipped ? '跳过 ' + report.skipped + ' 项' : '',
    d?.overflow && d.overflow + ' 个文件超出查重条目上限',
    d?.over_budget && d.over_budget + ' 个文件超出查重读取预算',
    d?.unreadable && d.unreadable + ' 个文件已变化或无法核对',
    d?.timed_out && d.timed_out + ' 个文件查重超时'].filter(Boolean).join('，')
}

// Export exactly the in-memory snapshot. Never re-read paths or contents.
export function reportCSV(r: AnalysisReport, host: string, path: string, filter: string) {
  const note = partialNote(r)
  const rows: (string | number)[][] = [
    ['主机', host], ['分析范围', path], ['筛选条件', filter || '全部'], ['生成时间 (UTC)', new Date(r.at * 1000).toISOString()],
    ['结果', note ? '部分结果，' + note : '扫描完成'], ['已检查条目', r.visited], ['仅统计普通文件逻辑大小，每个榜单最多列出', r.top], [],
    ['分组', '名称或相对管理根目录的路径', '文件数', '逻辑大小 (B)', '类型', '修改时间 (UTC)'],
    ['合计', path, r.total.count, r.total.size], ['本层文件', path, r.direct.count, r.direct.size],
  ]
  if (r.root_volume) {
    rows.push(['管理根目录所在卷', '总容量', '', r.root_volume.total], ['管理根目录所在卷', '可用空间', '', r.root_volume.free])
  }
  if (r.retained) {
    rows.push(['保留数据', '回收站', '', r.retained.trash], ['保留数据', '历史版本', '', r.retained.versions],
      ['保留数据', '手动备份', '', r.retained.backups])
  }
  for (const g of breakdown(r)) rows.push(['文件类型', g.title, g.count, g.size])
  for (const d of r.folders) rows.push(['子目录', d.name, d.count, d.size])
  for (const k of Object.keys(rankings) as Rank[]) {
    for (const f of ranked(r, k)) rows.push([rankings[k], f.path, 1, f.size, groups[f.kind].title, new Date(f.modified * 1000).toISOString()])
  }
  const d = r.duplicates
  if (d) {
    rows.push([], ['查重', '已核对文件', d.checked], ['查重', '跳过的硬链接路径', d.links],
      ['重复组数', d.count], ['重复逻辑大小 (B)', d.extra], ['已列出的组数', d.groups.length])
    d.groups.forEach((group, i) => {
      const label = '重复组 ' + (i + 1)
      rows.push([label, '共 ' + group.count + ' 个文件，列出 ' + group.files.length + ' 个，重复逻辑大小 (B)', group.extra])
      for (const f of group.files) rows.push([label, f.path, 1, f.size, groups[f.kind].title, new Date(f.modified * 1000).toISOString()])
    })
  }
  return '\uFEFF' + rows.map(row => row.map(cell => typeof cell === 'number' ? String(cell) : textCell(cell)).join(',')).join('\r\n') + '\r\n'
}
