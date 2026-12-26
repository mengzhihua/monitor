import type { Hardware, HardwareReading } from './api/monitoring/hardware'

export const clockID = 'hardware.cpu_frequency'
export const coresID = 'hardware.core_frequency'
export const powerID = 'hardware.power'
export const tempID = 'hardware.cpu_temperature'

export const hardwareTitles: Record<string, string> = {
  [clockID]: 'CPU 动态主频',
  [coresID]: '各核心与集群频率',
  [powerID]: '分项功率',
  [tempID]: 'CPU 温度',
}

const powerDomains = [
  ['system', '整机'], ['package', 'CPU 封装'], ['cpu', 'CPU'], ['dram', '内存'],
  ['battery_discharge', '电池放电'], ['battery_charge', '电池充电'],
] as const

export function hardwareLabel(id: string, key: string) {
  if (id === powerID) return powerDomains.find(([domain]) => domain === key)?.[1]
  if (id === tempID && key === 'cpu') return 'CPU 温度'
  if (id === clockID) {
    if (key === 'average') return '平均主频'
    if (key === 'min') return '最低主频'
    if (key === 'max') return '最高主频'
  }
  if (id === coresID) {
    if (key === 'efficiency') return '能效核集群'
    if (key === 'performance') return '性能核集群'
    if (/^cpu\d+$/.test(key)) return 'CPU ' + key.slice(3)
  }
}

export function coreClocks(dimensions: string[], samples: (number | null)[][]) {
  const clocks = dimensions.map((id, i) => {
    const raw = samples[i]?.at(-1)
    const mhz = raw && raw > 0 && Number.isFinite(raw) ? raw : null
    return { id, name: hardwareLabel(coresID, id) || id, mhz }
  })
  clocks.sort((a, b) => a.id.length - b.id.length || a.id.localeCompare(b.id))
  return clocks
}

export function powerLines(values?: Record<string, number>) {
  return powerDomains.flatMap(([id, name]) => {
    const w = values?.[id]
    return w != null && Number.isFinite(w) && w >= 0 ? [{ id, name, value: w, text: w > 0 && w < .01 ? '<0.01 W' : Number(w.toFixed(2)) + ' W' }] : []
  })
}

export function clockLabel(mhz?: number) {
  if (!mhz || !Number.isFinite(mhz) || mhz < 0) return ''
  return mhz >= 1000 ? (mhz / 1000).toFixed(2) + ' GHz' : Math.round(mhz) + ' MHz'
}

export function memorySize(bytes?: number) {
  if (!bytes || !Number.isFinite(bytes) || bytes < 0) return ''
  const gib = bytes >= 2 ** 30
  return Number((bytes / (gib ? 2 ** 30 : 2 ** 20)).toFixed(2)) + (gib ? ' GiB' : ' MiB')
}

export function topology(h?: Hardware) {
  return [h?.physical_cores && h.physical_cores + ' 核', h?.logical_cpus && h.logical_cpus + ' 线程'].filter(Boolean).join(' / ')
}

export function memoryDetails(h?: Hardware) {
  const modules = h?.modules ?? []
  const types = new Set([h?.memory_type, ...modules.map(m => m.type)].filter(Boolean))
  const speeds = [...new Set(modules.map(m => m.configured_mt).filter((v): v is number => !!v && v > 0))].sort((a, b) => a - b)
  const partial = modules.some(m => !m.configured_mt)
  const configured = speeds.length ? (partial ? '部分配置 ' : '配置 ') + speeds.join(' / ') + ' MT/s' : ''
  return [[...types].join(' / '), configured].filter(Boolean).join(' · ')
}

export function hardwareSearch(h?: Hardware) {
  if (!h) return ''
  return [h.machine, h.cpu_model, topology(h), h.base_mhz, h.max_mhz, memorySize(h.memory_bytes), memoryDetails(h),
    ...(h.modules ?? []).flatMap(m => [m.slot, m.type, m.rated_mt, m.configured_mt, m.reported_mhz])].filter(Boolean).join(' ')
}

export function isFresh(r: HardwareReading | undefined, now: number, interval = 1) {
  return !!r && !r.stale && r.at > 0 && r.at <= now + 5 && now - r.at <= Math.max(15, 3 * (r.update_every ?? interval))
}
