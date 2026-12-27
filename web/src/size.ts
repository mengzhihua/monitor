export function bytes(n?: number) {
  if (n == null || !Number.isFinite(n) || n < 0) return '未上报'
  if (n < 1024) return n + ' B'
  const units = ['KiB', 'MiB', 'GiB', 'TiB', 'PiB']
  let value = n / 1024
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) { value /= 1024; unit++ }
  return value.toFixed(value >= 10 ? 0 : 1) + ' ' + units[unit]
}
