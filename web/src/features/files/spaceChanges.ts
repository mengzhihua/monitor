import { textCell } from '../../chartExport.ts'
import { groups, type AnalysisReport } from './analysis.ts'

export const maxBaselineBytes = 64 * 1024
type Total = AnalysisReport['total']
type Kind = keyof typeof groups
export type Scope = {
  origin: string; local: boolean; id: string; hostname: string
  path: string; filters: Record<string, string>
}
type Snapshot = Pick<AnalysisReport, 'at' | 'total' | 'direct' | 'kinds' | 'folder_count' | 'folders' | 'retained'>
export type Baseline = Snapshot & { format: 'monitor-space-v1'; scope: Scope }

const keys = Object.keys(groups) as Kind[]
const retained = { trash: '回收站', versions: '历史版本', backups: '手动备份' }
const valid = (n: number) => Number.isSafeInteger(n) && n >= 0
const total = (v: Total) => v && valid(v.size) && valid(v.count) && (v.count > 0 || v.size === 0)
const copy = ({ count, size }: Total) => ({ count, size })

// Drop file samples, duplicate paths and unrelated node fields on both export and import.
function snapshot(r: Snapshot, scope: Scope): Baseline {
  const kinds: Baseline['kinds'] = {}
  for (const k of keys) if (r.kinds[k]) kinds[k] = copy(r.kinds[k])
  const h = r.retained
  return { format: 'monitor-space-v1', scope, at: r.at, total: copy(r.total), direct: copy(r.direct), kinds,
    folder_count: r.folder_count, folders: r.folders.map(f => ({ name: f.name, ...copy(f) })),
    retained: h && { trash: h.trash, versions: h.versions, backups: h.backups } }
}

function consistent(r: Snapshot) {
  if (!valid(r.at) || !r.at || !Number.isFinite(new Date(r.at * 1000).getTime()) ||
      !total(r.total) || !total(r.direct) || !r.kinds || typeof r.kinds !== 'object' || Array.isArray(r.kinds) ||
      Object.keys(r.kinds).some(k => !Object.hasOwn(groups, k)) ||
      !valid(r.folder_count) || !Array.isArray(r.folders) || r.folders.length !== Math.min(20, r.folder_count)) return false
  if (r.retained !== undefined && (!r.retained || !valid(r.retained.trash) || !valid(r.retained.versions) || !valid(r.retained.backups))) return false
  const kinds = Object.values(r.kinds)
  const names = new Set<string>()
  if (!kinds.every(total)) return false
  for (const f of r.folders) {
    if (!total(f) || !f.count || typeof f.name !== 'string' || !f.name || /[/\\\0]/.test(f.name) ||
        f.name === '.' || f.name === '..' || names.has(f.name)) return false
    names.add(f.name)
  }
  const omitted = r.folder_count - r.folders.length
  return (['size', 'count'] as const).every(k => {
    if (kinds.reduce((n, item) => n + item[k], 0) !== r.total[k]) return false
    const rest = r.total[k] - r.folders.reduce((n, item) => n + item[k], r.direct[k])
    return omitted ? rest >= (k === 'count' ? omitted : 0) : rest === 0
  })
}

export function makeBaseline(r: AnalysisReport, scope: Scope): Baseline | undefined {
  // Duplicate content verification has its own budget, separate from metadata totals.
  if (r.limit || r.skipped || !consistent(r)) return
  return snapshot(r, scope)
}

export function importBaseline(text: string, current: Baseline) {
  const invalid = new Error('基准文件无效，请使用空间分析导出的 JSON 文件。')
  if (new Blob([text]).size > maxBaselineBytes) throw invalid
  let value: Baseline
  try { value = JSON.parse(text) } catch { throw invalid }
  if (value?.format !== current.format || !consistent(value)) throw invalid
  if (JSON.stringify(value.scope) !== JSON.stringify(current.scope)) throw new Error('基准的站点、主机、目录或筛选条件不一致。')
  if (value.at > current.at) throw new Error('基准晚于当前报告，请重新分析或核对主机时间。')
  return snapshot(value, current.scope)
}

export type Change = { category: string; name: string; before: number; after: number; size: number; count?: number; folder?: boolean }
const zero = { count: 0, size: 0 }
function change(category: string, name: string, a: Total, b: Total): Change {
  return { category, name, before: a.size, after: b.size, size: b.size - a.size, count: b.count - a.count }
}

export function compareSpace(a: Baseline, b: Baseline) {
  const summary = change('范围', '全部文件', a.total, b.total)
  const rows: Change[] = []
  const changed = (r: Change) => r.size !== 0 || !!r.count
  const order = (x: Change, y: Change) => Math.abs(y.size) - Math.abs(x.size) || Math.abs(y.count ?? 0) - Math.abs(x.count ?? 0)
  const old = new Map(a.folders.map(f => [f.name, f]))
  const now = new Map(b.folders.map(f => [f.name, f]))
  const limited = old.size < a.folder_count || now.size < b.folder_count
  for (const name of new Set([...old.keys(), ...now.keys()])) {
    // A missing top-20 entry may still be present outside that ranking.
    if ((!old.has(name) && old.size < a.folder_count) || (!now.has(name) && now.size < b.folder_count)) continue
    rows.push({ ...change('子目录', name, old.get(name) ?? zero, now.get(name) ?? zero), folder: now.has(name) })
  }
  rows.push(change('目录', '本层文件', a.direct, b.direct))
  const folders = rows.filter(changed).sort(order)
  const types = keys.map(k => change('类型', groups[k].title, a.kinds[k] ?? zero, b.kinds[k] ?? zero)).filter(changed).sort(order)
  const held: Change[] = []
  if (a.retained && b.retained) {
    for (const key of Object.keys(retained) as (keyof typeof retained)[]) {
      const before = a.retained[key], after = b.retained[key]
      if (before !== after) held.push({ category: '保留数据', name: retained[key], before, after, size: after - before })
    }
  }
  return { summary, limited, rows: [...folders, ...types, ...held], missingHeld: !!a.retained !== !!b.retained }
}

export function changeCSV(a: Baseline, b: Baseline) {
  const { summary, rows, limited, missingHeld } = compareSpace(a, b)
  const scope = b.scope
  const data: (number | string)[][] = [
    ['主机', scope.hostname, scope.id], ['相对目录', scope.path], ['筛选条件', JSON.stringify(scope.filters)],
    ['基准 (UTC)', new Date(a.at * 1000).toISOString()], ['本次 (UTC)', new Date(b.at * 1000).toISOString()],
    ['说明', '逻辑大小按不同维度统计，不可相加。仅列出有变化的明细。'],
  ]
  if (limited) data.push(['目录覆盖', '榜单只列前 20 项，未上榜且无法确定大小的目录不参与明细对比。'])
  if (missingHeld) data.push(['保留数据', '缺少一侧数据，未对比。'])
  data.push(['维度', '名称', '基准 (B)', '本次 (B)', '变化 (B)', '文件数变化'])
  for (const r of [summary, ...rows]) data.push([r.category, r.name, r.before, r.after, r.size, r.count ?? ''])
  return '\uFEFF' + data.map(row => row.map(v => typeof v === 'string' ? textCell(v) : v).join(',')).join('\r\n') + '\r\n'
}
