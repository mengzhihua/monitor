export interface MemoryModule {
  slot?: string
  type?: string
  bytes?: number
  rated_mt?: number
  configured_mt?: number
  reported_mhz?: number
}

export interface Hardware {
  machine?: string
  cpu_model?: string
  physical_cores?: number
  logical_cpus?: number
  base_mhz?: number
  max_mhz?: number
  memory_bytes?: number
  memory_type?: string
  memory_source?: string
  modules?: MemoryModule[]
}

export interface HardwareReading {
  at: number
  update_every?: number
  source?: string
  stale?: boolean
  values?: Record<string, number>
}

export type HardwareReadings = Partial<Record<string, HardwareReading>>
